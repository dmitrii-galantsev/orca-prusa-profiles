package treesync

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

type Outcome string

const (
	Unchanged      Outcome = "unchanged"
	Taken          Outcome = "taken from the source"
	Kept           Outcome = "kept from OrcaSlicer"
	Conflict       Outcome = "conflict"
	ResolvedSource Outcome = "conflict, source used"
	ResolvedTarget Outcome = "conflict, OrcaSlicer used"
)

type Decision struct {
	Preset  domain.DocumentKey
	Setting string
	Outcome Outcome
	Base    any
	Target  any
	Source  any
	Reason  string
}

const (
	nameSeparator = ";"
	shortLength   = 60
	emptyValue    = `""`
)

func threeWay(setting string, base, target, source any) (any, Outcome) {
	switch {
	case same(setting, target, source):
		return target, Unchanged
	case same(setting, source, base):
		return target, Kept
	case same(setting, target, base):
		return source, Taken
	default:
		return target, Conflict
	}
}

// same ignores the length of a list with equal values. OrcaSlicer repeats a value for each nozzle
// variant and BambuStudio writes it once, but the two mean the same.
func same(setting string, a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	first, second := list(a), list(b)
	if !schema.OrcaSlicer[setting].IsList() || len(first) == 0 || len(second) == 0 {
		return false
	}
	return uniform(first) && uniform(second) && first[0] == second[0]
}

func uniform(values []any) bool {
	return !slices.ContainsFunc(values, func(value any) bool { return value != values[0] })
}

func list(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	case string:
		return []any{typed}
	}
	return nil
}

func short(value any) string {
	text := display(value)
	if characters := []rune(text); len(characters) > shortLength {
		return string(characters[:shortLength]) + "..."
	}
	return text
}

// display gives an empty text only for a setting that a preset does not have.
func display(value any) string {
	if value == nil {
		return ""
	}
	if text := join(value); text != "" {
		return text
	}
	return emptyValue
}

func join(value any) string {
	switch typed := value.(type) {
	case []any:
		texts := make([]string, len(typed))
		for i, item := range typed {
			texts[i] = fmt.Sprint(item)
		}
		if len(texts) > 1 && uniform(typed) {
			return texts[0]
		}
		return strings.Join(texts, ", ")
	default:
		return fmt.Sprint(typed)
	}
}

func joinNames(names []string) string {
	var unique []string
	for _, name := range names {
		if !slices.Contains(unique, name) {
			unique = append(unique, name)
		}
	}
	return strings.Join(unique, nameSeparator)
}
