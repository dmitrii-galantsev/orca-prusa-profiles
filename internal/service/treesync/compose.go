package treesync

import (
	"fmt"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

var ownFields = []string{domain.FieldRenamed}

type composer struct {
	resolved map[domain.DocumentKey]domain.Fields
}

func newComposer() *composer { return &composer{resolved: map[domain.DocumentKey]domain.Fields{}} }

func (c *composer) add(document domain.Document) (domain.Fields, error) {
	var values domain.Fields
	for _, parent := range document.Parents() {
		inherited, found := c.resolved[domain.DocumentKey{Section: document.Section, Name: parent}]
		if !found {
			return values, fmt.Errorf("%q: the parent %q does not exist", document.Name, parent)
		}
		for _, key := range inherited.Keys() {
			if !slices.Contains(ownFields, key) {
				values.Set(key, inherited.Get(key))
			}
		}
	}
	for _, key := range document.Fields.Keys() {
		values.Set(key, document.Fields.Get(key))
	}
	c.resolved[document.Key()] = values
	return values, nil
}

// Compose gives all the settings of each preset, with those of its parents.
func Compose(tree domain.Tree) (map[domain.DocumentKey]domain.Fields, error) { return compose(tree) }

func compose(tree domain.Tree) (map[domain.DocumentKey]domain.Fields, error) {
	composer := newComposer()
	for _, document := range tree.Documents {
		if _, err := composer.add(document); err != nil {
			return nil, err
		}
	}
	return composer.resolved, nil
}

func isSetting(key string) bool {
	_, known := schema.OrcaSlicer[key]
	return known && key != domain.FieldInherits && key != domain.FieldInclude
}

func settingsOf(all ...domain.Fields) []string {
	var settings []string
	seen := map[string]bool{}
	for _, fields := range all {
		for _, key := range fields.Keys() {
			if !seen[key] && isSetting(key) {
				settings = append(settings, key)
			}
			seen[key] = true
		}
	}
	return settings
}
