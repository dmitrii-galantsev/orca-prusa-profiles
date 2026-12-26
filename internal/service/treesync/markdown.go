package treesync

import (
	"embed"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/gcode"
)

const (
	longestValue = 160
	namedPresets = 6
	omittedLines = " ...\n"
	unset        = "not set"
)

//go:embed templates/*.md.tmpl
var templateFiles embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"value":  cell,
	"any":    func(value any) string { return cell(display(value)) },
	"names":  names,
	"diff":   diff,
	"isText": func(before, after string) bool { return strings.Contains(before+after, "\n") },
	"text":   display,
	"file":   fileName,
}).ParseFS(templateFiles, "templates/*.md.tmpl"))

type modelReport struct {
	Model    string
	New      []string
	Changes  []groupedChange
	Machines int
	Prints   int
	Filament int
}

type groupedChange struct {
	domain.Change
	Section domain.Section
	Presets []string
}

type groupedDecision struct {
	Decision
	Presets []string
}

type summary struct {
	Result
	Models    []modelReport
	Conflicts []groupedDecision
	KeptEdits []groupedDecision
}

// Markdown gives a summary, one file for each printer model, and the edits kept from OrcaSlicer.
func (r Result) Markdown() (map[string]string, error) {
	files := map[string]string{}
	render := func(file, name string, data any) error {
		var content strings.Builder
		err := templates.ExecuteTemplate(&content, name+".md.tmpl", data)
		files[file+".md"] = content.String()
		return err
	}
	report := summary{Result: r, Models: r.models()}
	report.Conflicts = groupDecisions(r.Decisions, func(outcome Outcome) bool {
		return outcome == ResolvedSource || outcome == ResolvedTarget || outcome == Conflict
	})
	report.KeptEdits = groupDecisions(r.Decisions, func(outcome Outcome) bool { return outcome == Kept })
	if err := render("summary", "sync-summary", report); err != nil {
		return nil, err
	}
	for _, model := range report.Models {
		if err := render(fileName(model.Model), "sync-model", model); err != nil {
			return nil, err
		}
	}
	return files, render("kept", "sync-kept", report)
}

func fileName(model string) string { return strings.ToLower(strings.ReplaceAll(model, " ", "-")) }

func (r Result) models() []modelReport {
	reports := map[string]*modelReport{}
	var order []string
	for _, preset := range r.Presets {
		for _, model := range preset.Model {
			report, found := reports[model]
			if !found {
				report = &modelReport{Model: model}
				reports[model] = report
				order = append(order, model)
			}
			report.add(preset)
		}
	}
	slices.Sort(order)
	result := make([]modelReport, len(order))
	for i, model := range order {
		result[i] = *reports[model]
	}
	return result
}

func (m *modelReport) add(preset PresetChange) {
	if preset.Status == StatusNew {
		m.New = append(m.New, preset.Preset.Name)
		return
	}
	switch preset.Preset.Section {
	case domain.SectionMachines:
		m.Machines++
	case domain.SectionProcesses:
		m.Prints++
	default:
		m.Filament++
	}
	for _, change := range preset.Changes {
		index := slices.IndexFunc(m.Changes, func(other groupedChange) bool {
			return other.Section == preset.Preset.Section && other.Change == change
		})
		if index < 0 {
			m.Changes = append(m.Changes, groupedChange{Change: change, Section: preset.Preset.Section})
			index = len(m.Changes) - 1
		}
		m.Changes[index].Presets = append(m.Changes[index].Presets, preset.Preset.Name)
	}
}

func groupDecisions(decisions []Decision, wanted func(Outcome) bool) []groupedDecision {
	var groups []groupedDecision
	for _, decision := range decisions {
		if !wanted(decision.Outcome) {
			continue
		}
		index := slices.IndexFunc(groups, func(other groupedDecision) bool {
			return other.Setting == decision.Setting && other.Outcome == decision.Outcome &&
				display(other.Base) == display(decision.Base) && display(other.Target) == display(decision.Target) && display(other.Source) == display(decision.Source)
		})
		if index < 0 {
			groups = append(groups, groupedDecision{Decision: decision})
			index = len(groups) - 1
		}
		groups[index].Presets = append(groups[index].Presets, decision.Preset.Name)
	}
	return groups
}

func cell(text string) string {
	if text == "" {
		return "*" + unset + "*"
	}
	if characters := []rune(text); len(characters) > longestValue {
		text = string(characters[:longestValue]) + "..."
	}
	return "`" + strings.NewReplacer("|", `\|`, "\n", " ", "`", "'").Replace(text) + "`"
}

func names(presets []string) string {
	if len(presets) > namedPresets {
		return fmt.Sprintf("%s and %d more", strings.Join(presets[:namedPresets], "<br>"), len(presets)-namedPresets)
	}
	return strings.Join(presets, "<br>")
}

func diff(before, after string) string {
	var result strings.Builder
	omitted := false
	for _, line := range gcode.DiffLines(strings.Split(before, "\n"), strings.Split(after, "\n")) {
		if line.Operation == gcode.DiffKeep {
			omitted = true
			continue
		}
		if omitted {
			result.WriteString(omittedLines)
			omitted = false
		}
		result.WriteString(string(line.Operation) + line.Text + "\n")
	}
	return result.String()
}
