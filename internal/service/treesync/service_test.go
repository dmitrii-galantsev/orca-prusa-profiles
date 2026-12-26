package treesync

import (
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	parentProcess = "fdm_process_example"
	process       = "0.20mm Standard @EX One"
	machine       = "Example One 0.4 nozzle"
	otherMachine  = "Example Two 0.4 nozzle"
	speed         = "outer_wall_speed"
	wallLoops     = "wall_loops"
)

type values map[string]any

func document(section domain.Section, name string, fields values) domain.Document {
	result := domain.Document{Section: section, Name: name, Path: name + ".json"}
	result.Fields.Set(domain.FieldName, name)
	for key, value := range fields {
		result.Fields.Set(key, value)
	}
	return result
}

func texts(items ...string) []any {
	result := make([]any, len(items))
	for i, item := range items {
		result[i] = item
	}
	return result
}

// example has a process with one parent. The arguments are the values of the parent and of the process.
func example(parent, child values, more ...domain.Document) domain.Tree {
	fields := values{domain.FieldInherits: parentProcess, domain.FieldInstance: "true", domain.FieldPrinters: texts(machine)}
	for key, value := range child {
		fields[key] = value
	}
	return domain.Tree{Vendor: "EX", Version: "01.00.00.00", Documents: append([]domain.Document{
		document(domain.SectionModels, "Example One", values{}),
		document(domain.SectionMachines, machine, values{domain.FieldInstance: "true", domain.FieldModel: "Example One"}),
		document(domain.SectionProcesses, parentProcess, parent),
		document(domain.SectionProcesses, process, fields),
	}, more...)}
}

func resolvedProcess(t *testing.T, tree domain.Tree, name string) domain.Fields {
	t.Helper()
	resolved, err := compose(tree)
	require.NoError(t, err)
	return resolved[domain.DocumentKey{Section: domain.SectionProcesses, Name: name}]
}

func sync(t *testing.T, request Request) Result {
	t.Helper()
	result, err := New().Sync(request)
	require.NoError(t, err)
	return result
}

func TestSyncTakesSourceChangesAndKeepsTargetEdits(t *testing.T) {
	result := sync(t, Request{
		Base:   example(nil, values{speed: texts("100"), wallLoops: "2"}),
		Source: example(nil, values{speed: texts("150"), wallLoops: "2"}),
		Target: example(nil, values{speed: texts("100"), wallLoops: "3"}),
	})
	preset := resolvedProcess(t, result.Tree, process)
	assert.Equal(t, texts("150"), preset.Get(speed))
	assert.Equal(t, "3", preset.Get(wallLoops))
	assert.Equal(t, 1, result.KeptValues())
	assert.Equal(t, 1, result.Count(StatusChanged))
}

func TestSyncIgnoresRepeatedValues(t *testing.T) {
	result := sync(t, Request{
		Base:   example(nil, values{speed: texts("100")}),
		Source: example(nil, values{speed: texts("100")}),
		Target: example(nil, values{speed: texts("100", "100")}),
	})
	assert.Empty(t, result.Decisions)
	assert.Equal(t, texts("100", "100"), resolvedProcess(t, result.Tree, process).Get(speed))
}

func TestSyncStopsAtConflictWithoutResolution(t *testing.T) {
	request := Request{
		Base:   example(nil, values{wallLoops: "2"}),
		Source: example(nil, values{wallLoops: "4"}),
		Target: example(nil, values{wallLoops: "3"}),
	}
	_, err := New().Sync(request)
	require.ErrorContains(t, err, "add a resolution")

	for side, expected := range map[domain.Side]string{domain.SideSource: "4", domain.SideTarget: "3"} {
		request.Profile.Resolutions = []domain.Resolution{{Names: ".*", Setting: wallLoops, Take: side}}
		assert.Equal(t, expected, resolvedProcess(t, sync(t, request).Tree, process).Get(wallLoops), side)
	}
}

func TestSyncPinsValueThatMovedToTheParent(t *testing.T) {
	// The source moved its value into the parent. The target has a different value there.
	result := sync(t, Request{
		Base:   example(nil, values{wallLoops: "2"}),
		Source: example(values{wallLoops: "2"}, nil),
		Target: example(nil, values{wallLoops: "2"}, document(domain.SectionProcesses, "0.30mm Draft @EX One", values{
			domain.FieldInherits: parentProcess, domain.FieldInstance: "true", wallLoops: "5",
		})),
	})
	assert.Equal(t, "2", resolvedProcess(t, result.Tree, process).Get(wallLoops))
	assert.Equal(t, "5", resolvedProcess(t, result.Tree, "0.30mm Draft @EX One").Get(wallLoops))

	result = sync(t, Request{
		Base:   example(values{wallLoops: "2"}, nil),
		Source: example(values{wallLoops: "4"}, nil),
		Target: example(values{wallLoops: "2"}, values{wallLoops: "2"}),
	})
	assert.Equal(t, "4", resolvedProcess(t, result.Tree, process).Get(wallLoops))
	assert.Len(t, result.Pinned, 1)
}

func TestSyncStopsAtUnknownNamesAndValues(t *testing.T) {
	for name, test := range map[string]struct {
		change  values
		message string
	}{
		"setting":     {values{"setting_of_the_future": "1"}, "no rule for setting_of_the_future"},
		"value":       {values{"wall_generator": "future"}, `no value "future" for wall_generator`},
		"placeholder": {values{"time_lapse_gcode": "M1 S{future_value + layer_z}"}, "unknown placeholder future_value"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := New().Sync(Request{Base: example(nil, nil), Source: example(nil, test.change), Target: example(nil, nil)})
			assert.ErrorContains(t, err, test.message)
		})
	}
}

func TestSyncReportsUnsupportedSettings(t *testing.T) {
	result := sync(t, Request{
		Base: example(nil, nil), Source: example(nil, values{"setting_of_the_future": "1"}), Target: example(nil, nil),
		Profile: domain.SyncProfile{Unsupported: []domain.SettingGroup{{Settings: []string{"setting_of_the_future"}, Reason: "Not available."}}},
	})
	assert.Equal(t, []Skipped{{Setting: "setting_of_the_future", Reason: "Not available.", Presets: 1}}, result.Skipped)
	assert.Nil(t, resolvedProcess(t, result.Tree, process).Get("setting_of_the_future"))
}

func TestSyncLeavesOutExcludedModels(t *testing.T) {
	source := example(nil, values{domain.FieldPrinters: texts(machine, otherMachine)},
		document(domain.SectionModels, "Example Two", nil),
		document(domain.SectionMachines, otherMachine, values{domain.FieldInstance: "true", domain.FieldModel: "Example Two"}),
		document(domain.SectionProcesses, "0.20mm Standard @EX Two", values{
			domain.FieldInherits: parentProcess, domain.FieldInstance: "true", domain.FieldPrinters: texts(otherMachine),
		}),
		document(domain.SectionProcesses, "0.10mm Fine @EX One", values{
			domain.FieldInherits: parentProcess, domain.FieldInstance: "true", domain.FieldPrinters: texts(machine),
		}),
	)
	result := sync(t, Request{
		Base: example(nil, nil), Source: source, Target: example(nil, nil),
		Profile: domain.SyncProfile{Exclusions: []domain.Exclusion{{Model: "Example Two"}}},
	})
	require.Len(t, result.Added, 1)
	assert.Equal(t, "0.10mm Fine @EX One", result.Added[0].Name)
	assert.Equal(t, texts(machine), resolvedProcess(t, result.Tree, process).Get(domain.FieldPrinters))
	assert.Equal(t, 3, result.Excluded[0].Documents)
	assert.True(t, result.IsExcluded(otherMachine))
	assert.False(t, result.IsExcluded(machine))
}

func TestSyncReplacesRemovedPreset(t *testing.T) {
	old := document(domain.SectionProcesses, "0.30mm Draft @EX One", values{
		domain.FieldInherits: parentProcess, domain.FieldInstance: "true", domain.FieldRenamed: "0.30mm Old @EX One",
	})
	request := Request{Base: example(nil, nil, old), Source: example(nil, nil), Target: example(nil, nil, old)}
	_, err := New().Sync(request)
	require.ErrorContains(t, err, "add it to removed_presets")

	request.Profile.Removed = []domain.RemovedPreset{{Name: old.Name, Replacement: process}}
	result := sync(t, request)
	assert.Equal(t, "0.30mm Draft @EX One;0.30mm Old @EX One", resolvedProcess(t, result.Tree, process).Get(domain.FieldRenamed))
	assert.NotContains(t, result.Tree.Index(), old.Key())
}

func TestMarkdownShowsConflictsAndChanges(t *testing.T) {
	result := sync(t, Request{
		Base:   example(nil, values{speed: texts("100"), wallLoops: "2"}),
		Source: example(nil, values{speed: texts("150"), wallLoops: "4"}),
		Target: example(nil, values{speed: texts("100"), wallLoops: "3"}),
		Profile: domain.SyncProfile{Resolutions: []domain.Resolution{
			{Names: ".*", Setting: wallLoops, Take: domain.SideTarget, Reason: "Tested on a printer."},
		}},
	})
	files, err := result.Markdown()
	require.NoError(t, err)
	assert.Contains(t, files["summary.md"], "Tested on a printer.")
	assert.Contains(t, files["example-one.md"], "| `outer_wall_speed` | `100` | `150` | "+process+" |")
}
