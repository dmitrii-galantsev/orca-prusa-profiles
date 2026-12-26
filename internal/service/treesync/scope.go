package treesync

import (
	"fmt"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

// limitScope removes the excluded printers, the presets only for them, and the parents that then have no use.
func (m *merger) limitScope() error {
	resolved, err := compose(m.Source)
	if err != nil {
		return err
	}
	owner := map[string]string{}
	for key, values := range resolved {
		if key.Section == domain.SectionMachines {
			owner[key.Name] = values.Text(domain.FieldModel)
		}
	}
	excludedModels := map[string]int{}
	for i, exclusion := range m.Profile.Exclusions {
		excludedModels[exclusion.Model] = i
		m.result.Excluded = append(m.result.Excluded, Excluded{Exclusion: exclusion})
		if _, found := m.Source.Index()[domain.DocumentKey{Section: domain.SectionModels, Name: exclusion.Model}]; !found {
			return fmt.Errorf("excluded model %q does not exist in the source", exclusion.Model)
		}
	}
	model := func(document domain.Document) (string, bool) {
		if document.Section == domain.SectionModels {
			return document.Name, true
		}
		if document.Section == domain.SectionMachines {
			return owner[document.Name], owner[document.Name] != ""
		}
		printers := resolved[document.Key()].Texts(domain.FieldPrinters)
		if len(printers) == 0 {
			return "", false
		}
		first := owner[printers[0]]
		for _, printer := range printers {
			if _, excluded := excludedModels[owner[printer]]; !excluded {
				return "", false
			}
		}
		return first, true
	}
	isExcluded := func(document domain.Document) bool {
		name, found := model(document)
		position, excluded := excludedModels[name]
		if found && excluded {
			m.result.Excluded[position].Documents++
		}
		return found && excluded
	}
	index, known := m.Source.Index(), m.Target.Index()
	used := map[domain.DocumentKey]bool{}
	var use func(domain.Document)
	use = func(document domain.Document) {
		if used[document.Key()] {
			return
		}
		used[document.Key()] = true
		for _, parent := range document.Parents() {
			use(index[domain.DocumentKey{Section: document.Section, Name: parent}])
		}
	}
	for _, document := range m.Source.Documents {
		_, exists := known[document.Key()]
		if (document.Instantiated() || document.Section == domain.SectionModels || exists) && !isExcluded(document) {
			use(document)
		}
	}
	m.Source.Documents = slices.DeleteFunc(slices.Clone(m.Source.Documents), func(document domain.Document) bool { return !used[document.Key()] })
	for name, printerModel := range owner {
		if _, excluded := excludedModels[printerModel]; excluded {
			m.rules.excludedPrinters[name] = true
		}
	}
	return nil
}
