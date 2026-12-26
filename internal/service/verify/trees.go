package verify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/gcode"
	"github.com/bwees/orca-prusa-profiles/internal/service/treesync"
	"golang.org/x/sync/errgroup"
)

type TreeSlicer interface {
	Slice(ctx context.Context, presets map[domain.Kind]domain.Fields, filamentCount int, model, directory string) (string, error)
}

// TreeRequest compares two trees that have the same preset names.
type TreeRequest struct {
	Source, Target       domain.Tree
	Reference, Candidate TreeSlicer
	Model, Directory     string
	Focus                domain.Kind
	Names                *regexp.Regexp
	Jobs                 int
	KeepGCode            bool
}

const (
	defaultPrint    = "default_print_profile"
	defaultFilament = "default_filament_profile"
	infillFilament  = "sparse_infill_filament"
	singleFilament  = 1
)

// The preset names of the two trees are equal, so these fields are not necessary in a complete preset.
var treeFields = []string{domain.FieldInherits, domain.FieldInclude, domain.FieldRenamed}

type presets map[domain.DocumentKey]domain.Fields

func (s *Service) VerifyTrees(ctx context.Context, request TreeRequest) ([]Result, error) {
	source, err := treesync.Compose(request.Source)
	if err != nil {
		return nil, err
	}
	target, err := treesync.Compose(request.Target)
	if err != nil {
		return nil, err
	}
	cases := treeCases(request, source, target)
	results := make([]Result, len(cases))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(request.Jobs)
	for i, entry := range cases {
		group.Go(func() error {
			results[i] = Result{Case: entry}
			comparison, err := runTreeCase(ctx, request, entry, source, target)
			if err != nil {
				results[i].Error = err.Error()
				return ctx.Err()
			}
			results[i].Comparison = &comparison
			return nil
		})
	}
	return results, group.Wait()
}

func treeCases(request TreeRequest, source, target presets) []Case {
	var cases []Case
	add := func(entry Case) {
		if request.Names.MatchString(entry.Name) {
			cases = append(cases, entry)
		}
	}
	complete := func(printer string) Case {
		values := target[domain.DocumentKey{Section: domain.SectionMachines, Name: printer}]
		return Case{Name: printer, Printer: printer, Print: values.Text(defaultPrint), Filament: values.Text(defaultFilament)}
	}
	for _, document := range request.Target.Documents {
		values, inSource := source[document.Key()]
		if !document.Instantiated() || !inSource {
			continue
		}
		printers := values.Texts(domain.FieldPrinters)
		switch {
		case document.Section == domain.SectionMachines && request.Focus == domain.KindPrinter:
			entry := complete(document.Name)
			add(entry)
			entry.Name += " two filaments"
			entry.TwoTools = true
			add(entry)
		case document.Section == domain.SectionProcesses && request.Focus == domain.KindPrint && len(printers) > 0:
			entry := complete(printers[0])
			entry.Name, entry.Print = document.Name, document.Name
			add(entry)
		case document.Section == domain.SectionFilaments && request.Focus == domain.KindFilament && len(printers) > 0:
			entry := complete(printers[0])
			entry.Name, entry.Filament = document.Name, document.Name
			add(entry)
		}
	}
	return cases
}

func runTreeCase(ctx context.Context, request TreeRequest, entry Case, source, target presets) (gcode.Comparison, error) {
	directory, err := filepath.Abs(filepath.Join(request.Directory, string(request.Focus), entry.Name))
	if err != nil {
		return gcode.Comparison{}, err
	}
	model, err := filepath.Abs(request.Model)
	if err != nil {
		return gcode.Comparison{}, err
	}
	if err := os.RemoveAll(directory); err != nil {
		return gcode.Comparison{}, err
	}
	filaments := singleFilament
	if entry.TwoTools {
		filaments = multiTool
	}
	var outputs [2]string
	for i, side := range []struct {
		name   string
		tree   presets
		slicer TreeSlicer
	}{{"reference", source, request.Reference}, {"candidate", target, request.Candidate}} {
		files, err := completePresets(side.tree, entry)
		if err != nil {
			return gcode.Comparison{}, fmt.Errorf("%s: %w", side.name, err)
		}
		if outputs[i], err = side.slicer.Slice(ctx, files, filaments, model, filepath.Join(directory, side.name)); err != nil {
			return gcode.Comparison{}, err
		}
	}
	comparison, err := compare(outputs[0], outputs[1])
	if err != nil {
		return comparison, err
	}
	if !request.KeepGCode {
		if err := errors.Join(os.Remove(outputs[0]), os.Remove(outputs[1])); err != nil {
			return comparison, err
		}
	}
	content, err := json.MarshalIndent(comparison, "", " ")
	if err != nil {
		return comparison, err
	}
	return comparison, errors.Join(
		os.WriteFile(filepath.Join(directory, "comparison.json"), content, filePermission),
		os.WriteFile(filepath.Join(directory, "comparison.txt"), []byte(comparison.String()), filePermission),
	)
}

func completePresets(tree presets, entry Case) (map[domain.Kind]domain.Fields, error) {
	files := map[domain.Kind]domain.Fields{}
	for _, choice := range []struct {
		kind    domain.Kind
		section domain.Section
		name    string
	}{
		{domain.KindPrinter, domain.SectionMachines, entry.Printer},
		{domain.KindPrint, domain.SectionProcesses, entry.Print},
		{domain.KindFilament, domain.SectionFilaments, entry.Filament},
	} {
		values, found := tree[domain.DocumentKey{Section: choice.section, Name: choice.name}]
		if !found {
			return nil, fmt.Errorf("%s %q does not exist", choice.kind, choice.name)
		}
		var preset domain.Fields
		for _, key := range values.Keys() {
			if !slices.Contains(treeFields, key) {
				preset.Set(key, values.Get(key))
			}
		}
		files[choice.kind] = preset
	}
	if entry.TwoTools {
		print := files[domain.KindPrint]
		print.Set(infillFilament, secondTool)
		files[domain.KindPrint] = print
	}
	return files, nil
}
