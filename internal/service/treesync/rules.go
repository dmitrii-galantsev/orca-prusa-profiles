package treesync

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

// These fields identify a profile or describe a printer model. They are not options of the slicer.
var profileFields = map[string]bool{
	"type": true, domain.FieldName: true, domain.FieldInherits: true, domain.FieldInclude: true, "from": true,
	"setting_id": true, "filament_id": true, domain.FieldInstance: true, "description": true, domain.FieldRenamed: true, "url": true,
	"print_settings_id": true, "printer_settings_id": true, "filament_settings_id": true, "filament_extruder_id": true,
}

var modelFields = map[string]bool{
	"machine_tech": true, "family": true, "bed_model": true, "bed_texture": true, "bottom_texture_end_name": true,
	"use_double_extruder_default_texture": true, "bottom_texture_rect": true, "bottom_texture_rect_longer": true,
	"middle_texture_rect": true, "hotend_model": true, "default_materials": true, "not_support_bed_type": true, "model_id": true,
	"default_bed_type": true, "nozzle_diameter": true,
}

var (
	placeholderBlock = regexp.MustCompile(`\{([^{}]*)\}|\[([A-Za-z_][\w\[\]]*)\]`)
	placeholderName  = regexp.MustCompile(`"[^"]*"|[A-Za-z_]\w*`)
)

const gcodeSuffix = "gcode"

type resolver struct {
	domain.Resolution
	names *regexp.Regexp
}

type rules struct {
	profile          domain.SyncProfile
	unsupported      map[string]string
	used             map[string]int
	resolvers        []resolver
	excludedPrinters map[string]bool
	placeholders     map[string]bool
	knownValues      map[string]map[string]bool
	unknown          map[string]bool
	problems         []error
}

func newRules(profile domain.SyncProfile, target domain.Tree) (*rules, error) {
	r := &rules{
		profile: profile, unsupported: map[string]string{}, used: map[string]int{}, excludedPrinters: map[string]bool{},
		placeholders: map[string]bool{}, knownValues: map[string]map[string]bool{}, unknown: map[string]bool{},
	}
	for _, group := range profile.Unsupported {
		for _, setting := range group.Settings {
			if _, supported := schema.OrcaSlicer[setting]; supported {
				r.problems = append(r.problems, fmt.Errorf("unsupported_settings: OrcaSlicer has %s now", setting))
			}
			r.unsupported[setting] = group.Reason
		}
	}
	for old, current := range profile.Renamed {
		if _, supported := schema.OrcaSlicer[current]; !supported {
			return nil, fmt.Errorf("renamed_settings: %s becomes %s, but OrcaSlicer has no such setting", old, current)
		}
	}
	for _, resolution := range profile.Resolutions {
		names, err := regexp.Compile(resolution.Names)
		if err != nil {
			return nil, err
		}
		if resolution.Take != domain.SideSource && resolution.Take != domain.SideTarget {
			return nil, fmt.Errorf("resolution for %s: unknown side %q", resolution.Setting, resolution.Take)
		}
		r.resolvers = append(r.resolvers, resolver{resolution, names})
	}
	for _, name := range profile.Placeholders {
		r.placeholders[name] = true
	}
	for _, document := range target.Documents {
		for _, key := range document.Fields.Keys() {
			for _, text := range document.Fields.Texts(key) {
				if strings.HasSuffix(key, gcodeSuffix) {
					for _, name := range placeholders(text) {
						r.placeholders[name] = true
					}
				} else if len(schema.OrcaSlicer[key].Values) > 0 {
					if r.knownValues[key] == nil {
						r.knownValues[key] = map[string]bool{}
					}
					r.knownValues[key][text] = true
				}
			}
		}
	}
	return r, nil
}

func (r *rules) supported(section domain.Section, key string) bool {
	if _, option := schema.OrcaSlicer[key]; option && section != domain.SectionModels {
		return true
	}
	_, renamed := r.profile.Renamed[key]
	return renamed || profileFields[key] || section == domain.SectionModels && modelFields[key]
}

// translate removes everything that OrcaSlicer cannot read. It treats the base and the source equally,
// so the merge does not see these settings as changes.
func (r *rules) translate(tree domain.Tree) domain.Tree {
	documents := make([]domain.Document, len(tree.Documents))
	clear(r.used)
	for i, document := range tree.Documents {
		fields := document.Fields.Clone()
		for _, key := range document.Fields.Keys() {
			if _, skip := r.unsupported[key]; skip {
				r.used[key]++
				fields.Delete(key)
				continue
			}
			if !r.supported(document.Section, key) && !r.unknown[key] {
				r.unknown[key] = true
				r.problems = append(r.problems, fmt.Errorf("%q: no rule for %s = %s", document.Name, key, short(fields.Get(key))))
			}
			fields.Set(key, r.withoutRemovedItems(key, fields.Get(key)))
		}
		document.Fields = fields
		documents[i] = document
	}
	tree.Documents = documents
	return tree
}

func (r *rules) withoutRemovedItems(key string, value any) any {
	switch typed := value.(type) {
	case []any:
		if !slices.ContainsFunc(typed, r.isExcludedPrinter) {
			return value
		}
		return slices.DeleteFunc(slices.Clone(typed), r.isExcludedPrinter)
	case string:
		for _, rule := range r.profile.RemovedItems {
			if rule.Setting == key {
				items := strings.Split(typed, nameSeparator)
				typed = strings.Join(slices.DeleteFunc(items, func(item string) bool { return item == rule.Item }), nameSeparator)
			}
		}
		return typed
	}
	return value
}

func (r *rules) isExcludedPrinter(value any) bool {
	name, ok := value.(string)
	return ok && r.excludedPrinters[name]
}

func (r *rules) skipped() []Skipped {
	var skipped []Skipped
	for _, setting := range slices.Sorted(maps.Keys(r.used)) {
		skipped = append(skipped, Skipped{Setting: setting, Reason: r.unsupported[setting], Presets: r.used[setting]})
	}
	return skipped
}

func (r *rules) resolution(name, setting string) (domain.Resolution, bool) {
	for _, resolver := range r.resolvers {
		if resolver.Setting == setting && resolver.names.MatchString(name) {
			return resolver.Resolution, true
		}
	}
	return domain.Resolution{}, false
}

func (r *rules) removal(name string) (domain.RemovedPreset, bool) {
	index := slices.IndexFunc(r.profile.Removed, func(removed domain.RemovedPreset) bool { return removed.Name == name })
	if index < 0 {
		return domain.RemovedPreset{}, false
	}
	return r.profile.Removed[index], true
}

func (r *rules) checkAdded(document domain.Document) {
	for _, key := range document.Fields.Keys() {
		r.checkValue(document, key, document.Fields.Get(key))
	}
}

// checkValue finds a value that OrcaSlicer would replace silently, and G-code that it cannot expand.
func (r *rules) checkValue(document domain.Document, key string, value any) {
	values := schema.OrcaSlicer[key].Values
	for _, item := range list(value) {
		text, _ := item.(string)
		if strings.HasSuffix(key, gcodeSuffix) {
			for _, name := range placeholders(text) {
				if _, option := schema.OrcaSlicer[name]; !option && !r.placeholders[name] {
					r.problems = append(r.problems, fmt.Errorf("%q: %s uses the unknown placeholder %s", document.Name, key, name))
				}
			}
			continue
		}
		if len(values) > 0 && text != domain.Nil && !slices.Contains(values, text) && !r.knownValues[key][text] {
			r.problems = append(r.problems, fmt.Errorf("%q: OrcaSlicer has no value %q for %s", document.Name, text, key))
		}
	}
}

func (r *rules) takeProblems() []error {
	problems := r.problems
	r.problems = nil
	return problems
}

func placeholders(text string) []string {
	var names []string
	for _, block := range placeholderBlock.FindAllStringSubmatch(text, -1) {
		for _, name := range placeholderName.FindAllString(block[1]+block[2], -1) {
			if !strings.HasPrefix(name, `"`) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}
