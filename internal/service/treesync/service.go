package treesync

import (
	"errors"
	"fmt"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

type Service struct{}

func New() *Service { return &Service{} }

// Request has the three trees of the merge. Base is the source at the time of the last synchronization.
type Request struct {
	Base    domain.Tree
	Source  domain.Tree
	Target  domain.Tree
	Profile domain.SyncProfile
}

type Result struct {
	Tree      domain.Tree
	Profile   domain.SyncProfile
	Source    string
	Previous  string
	Added     []domain.Document
	Removed   []domain.RemovedPreset
	Excluded  []Excluded
	Decisions []Decision
	Pinned    []Decision
	Skipped   []Skipped
	Presets   []PresetChange
}

type Excluded struct {
	domain.Exclusion
	Documents int
}

type Skipped struct {
	Setting string
	Reason  string
	Presets int
}

type merger struct {
	Request
	rules      *rules
	result     Result
	problems   []error
	unresolved map[string]bool
}

func (s *Service) Sync(request Request) (Result, error) {
	rules, err := newRules(request.Profile, request.Target)
	if err != nil {
		return Result{}, err
	}
	m := &merger{Request: request, rules: rules, unresolved: map[string]bool{}}
	m.result = Result{Profile: request.Profile, Source: request.Source.Version, Previous: request.Target.Version}
	if err := m.limitScope(); err != nil {
		return m.result, err
	}
	m.Base, m.Source = m.rules.translate(m.Base), m.rules.translate(m.Source)
	m.result.Skipped = m.rules.skipped()
	m.problems = append(m.problems, m.rules.takeProblems()...)

	before, err := compose(m.Target)
	if err != nil {
		return m.result, err
	}
	m.mergeDocuments()
	m.keepOrder()
	if err := m.pin(before); err != nil {
		return m.result, err
	}
	after, err := compose(m.result.Tree)
	if err != nil {
		return m.result, err
	}
	m.result.Presets = presetChanges(m.Target, m.result.Tree, before, after)
	return m.result, errors.Join(m.problems...)
}

func (m *merger) mergeDocuments() {
	base, source := m.Base.Index(), m.Source.Index()
	tree := domain.Tree{Directory: m.Target.Directory, Vendor: m.Target.Vendor, Version: m.Target.Version, Assets: m.Target.Assets}
	replaced := map[string][]string{}
	for _, document := range m.Target.Documents {
		original, inBase := base[document.Key()]
		latest, inSource := source[document.Key()]
		switch {
		case inSource:
			document.Fields = m.mergeFields(document, original.Fields, latest.Fields)
		case inBase:
			if removed, found := m.rules.removal(document.Name); found {
				m.result.Removed = append(m.result.Removed, removed)
				replaced[removed.Replacement] = append(append(replaced[removed.Replacement], document.Name), document.Fields.Texts(domain.FieldRenamed)...)
				continue
			}
			m.problems = append(m.problems, fmt.Errorf("%q does not exist in the source now: add it to removed_presets", document.Name))
		}
		tree.Documents = append(tree.Documents, document)
	}
	existing := m.Target.Index()
	for _, document := range m.Source.Documents {
		if _, found := existing[document.Key()]; found {
			continue
		}
		if _, found := base[document.Key()]; found {
			continue
		}
		document.Fields = document.Fields.Clone()
		m.rules.checkAdded(document)
		tree.Documents = append(tree.Documents, document)
		m.result.Added = append(m.result.Added, document)
	}
	m.result.Tree = tree
	m.rename(replaced)
	m.problems = append(m.problems, m.rules.takeProblems()...)
}

func (m *merger) mergeFields(document domain.Document, base, source domain.Fields) domain.Fields {
	merged := document.Fields.Clone()
	keys := slices.Clone(merged.Keys())
	for _, key := range source.Keys() {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	for _, key := range keys {
		value, decision, changed := m.decide(document.Key(), key, base.Get(key), merged.Get(key), source.Get(key))
		if changed {
			m.result.Decisions = append(m.result.Decisions, decision)
		}
		switch {
		case value == nil:
			merged.Delete(key)
		case decision.Outcome == Taken || decision.Outcome == ResolvedSource:
			m.rules.checkValue(document, key, value)
			merged.Set(key, value)
		}
	}
	return merged
}

func (m *merger) decide(key domain.DocumentKey, setting string, base, target, source any) (any, Decision, bool) {
	value, outcome := threeWay(setting, base, target, source)
	decision := Decision{Preset: key, Setting: setting, Outcome: outcome, Base: base, Target: target, Source: source}
	if outcome != Conflict {
		return value, decision, outcome != Unchanged
	}
	resolution, found := m.rules.resolution(key.Name, setting)
	if !found {
		if conflict := setting + display(target) + display(source); !m.unresolved[conflict] {
			m.unresolved[conflict] = true
			m.problems = append(m.problems, fmt.Errorf("%q: %s changed in OrcaSlicer (%s) and in the source (%s): add a resolution",
				key.Name, setting, short(target), short(source)))
		}
		return target, decision, true
	}
	decision.Reason = resolution.Reason
	if resolution.Take == domain.SideSource {
		decision.Outcome = ResolvedSource
		return source, decision, true
	}
	decision.Outcome = ResolvedTarget
	return target, decision, true
}

func (m *merger) rename(replaced map[string][]string) {
	for i := range m.result.Tree.Documents {
		document := &m.result.Tree.Documents[i]
		names := replaced[document.Name]
		if len(names) == 0 {
			continue
		}
		document.Fields = document.Fields.Clone()
		document.Fields.SetAfter(domain.FieldName, domain.FieldRenamed, joinNames(append(document.Fields.Texts(domain.FieldRenamed), names...)))
		delete(replaced, document.Name)
	}
	for name := range replaced {
		m.problems = append(m.problems, fmt.Errorf("the replacement %q does not exist", name))
	}
}

// keepOrder puts each preset after its parents, because the loader reads the index in order.
func (m *merger) keepOrder() {
	documents := m.result.Tree.Documents
	index := m.result.Tree.Index()
	ordered := make([]domain.Document, 0, len(documents))
	placed := map[domain.DocumentKey]bool{}
	var place func(domain.Document)
	place = func(document domain.Document) {
		if placed[document.Key()] {
			return
		}
		placed[document.Key()] = true
		for _, parent := range document.Parents() {
			if found, ok := index[domain.DocumentKey{Section: document.Section, Name: parent}]; ok {
				place(found)
			}
		}
		ordered = append(ordered, document)
	}
	for _, document := range documents {
		place(document)
	}
	m.result.Tree.Documents = ordered
}

// pin compares the resolved value of each setting with a merge of the resolved values. The two can
// be different when one side moved a setting between a preset and its parent.
func (m *merger) pin(target map[domain.DocumentKey]domain.Fields) error {
	base, err := compose(m.Base)
	if err != nil {
		return err
	}
	source, err := compose(m.Source)
	if err != nil {
		return err
	}
	composer := newComposer()
	for i := range m.result.Tree.Documents {
		document := &m.result.Tree.Documents[i]
		key := document.Key()
		actual, err := composer.add(*document)
		if err != nil {
			return err
		}
		latest, inSource := source[key]
		current, inTarget := target[key]
		if !document.Instantiated() || !inSource || !inTarget {
			continue
		}
		pinned := false
		for _, setting := range settingsOf(base[key], current, latest) {
			expected, decision, _ := m.decide(key, setting, base[key].Get(setting), current.Get(setting), latest.Get(setting))
			if same(setting, expected, actual.Get(setting)) {
				continue
			}
			if expected == nil {
				m.problems = append(m.problems, fmt.Errorf("%q inherits %s = %s, but neither side has it", key.Name, setting, short(actual.Get(setting))))
				continue
			}
			if !pinned {
				document.Fields = document.Fields.Clone()
				pinned = true
			}
			document.Fields.Set(setting, expected)
			m.result.Pinned = append(m.result.Pinned, decision)
		}
		if pinned {
			if _, err := composer.add(*document); err != nil {
				return err
			}
		}
	}
	return nil
}
