package treesync

import (
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

type PresetStatus string

const (
	StatusNew     PresetStatus = "new"
	StatusChanged PresetStatus = "changed"
)

// PresetChange has the changed values that the user of a preset sees, with the inherited ones.
type PresetChange struct {
	Preset  domain.DocumentKey
	Model   []string
	Status  PresetStatus
	Changes []domain.Change
}

func presetChanges(before, after domain.Tree, old, current map[domain.DocumentKey]domain.Fields) []PresetChange {
	existing := before.Index()
	var changes []PresetChange
	for _, document := range after.Documents {
		if !document.Instantiated() {
			continue
		}
		key := document.Key()
		change := PresetChange{Preset: key, Model: modelsOf(document, current), Status: StatusChanged}
		if _, found := existing[key]; !found {
			change.Status = StatusNew
			changes = append(changes, change)
			continue
		}
		for _, setting := range settingsOf(old[key], current[key]) {
			previous, value := old[key].Get(setting), current[key].Get(setting)
			if !same(setting, previous, value) {
				change.Changes = append(change.Changes, domain.Change{Setting: setting, Before: display(previous), After: display(value)})
			}
		}
		if len(change.Changes) > 0 {
			changes = append(changes, change)
		}
	}
	return changes
}

func modelsOf(document domain.Document, resolved map[domain.DocumentKey]domain.Fields) []string {
	names := resolved[document.Key()].Texts(domain.FieldPrinters)
	if document.Section == domain.SectionMachines {
		names = []string{document.Name}
	}
	var models []string
	for _, name := range names {
		model := resolved[domain.DocumentKey{Section: domain.SectionMachines, Name: name}].Text(domain.FieldModel)
		if model != "" && !slices.Contains(models, model) {
			models = append(models, model)
		}
	}
	return models
}

func (r Result) Count(status PresetStatus) int {
	count := 0
	for _, preset := range r.Presets {
		if preset.Status == status {
			count++
		}
	}
	return count
}

func (r Result) KeptValues() int {
	count := 0
	for _, decision := range r.Decisions {
		if decision.Outcome == Kept || decision.Outcome == ResolvedTarget {
			count++
		}
	}
	return count
}

// Assets gives the files that the printer models use.
func (r Result) Assets() []string {
	var assets []string
	for _, document := range r.Tree.Documents {
		if document.Section == domain.SectionModels {
			assets = append(assets, document.Name+"_cover.png")
			assets = append(assets, document.Fields.Texts("bed_model")...)
			assets = append(assets, document.Fields.Texts("bed_texture")...)
		}
	}
	return assets
}

// IsExcluded finds the name of an excluded printer, with or without its nozzle.
func (r Result) IsExcluded(name string) bool {
	return slices.ContainsFunc(r.Profile.Exclusions, func(exclusion domain.Exclusion) bool {
		return name == exclusion.Model || strings.HasPrefix(name, exclusion.Model+" ")
	})
}
