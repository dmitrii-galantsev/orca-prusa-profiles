package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/repository/bundleconfig"
	"github.com/bwees/orca-prusa-profiles/internal/repository/orcatree"
	"github.com/bwees/orca-prusa-profiles/internal/repository/profiletree"
	"github.com/bwees/orca-prusa-profiles/internal/repository/report"
	"github.com/bwees/orca-prusa-profiles/internal/repository/slicer"
	"github.com/bwees/orca-prusa-profiles/internal/service/compare"
	"github.com/bwees/orca-prusa-profiles/internal/service/convert"
	"github.com/bwees/orca-prusa-profiles/internal/service/treesync"
	"github.com/bwees/orca-prusa-profiles/internal/service/verify"
)

type BundleReader interface {
	Extension() string
	Read(path string, scope domain.Scope) (domain.Bundle, error)
}

type Controller struct {
	readers   map[string]BundleReader
	configs   *bundleconfig.Repository
	trees     *orcatree.Repository
	reports   *report.Repository
	converter *convert.Service
	comparer  *compare.Service
	verifier  *verify.Service

	profileTrees *profiletree.Repository
	syncer       *treesync.Service
}

func New(readers []BundleReader, configs *bundleconfig.Repository, trees *orcatree.Repository, reports *report.Repository,
	converter *convert.Service, comparer *compare.Service, verifier *verify.Service,
	profileTrees *profiletree.Repository, syncer *treesync.Service,
) *Controller {
	byExtension := map[string]BundleReader{}
	for _, reader := range readers {
		byExtension[reader.Extension()] = reader
	}
	return &Controller{
		readers: byExtension, configs: configs, trees: trees, reports: reports, converter: converter, comparer: comparer, verifier: verifier,
		profileTrees: profileTrees, syncer: syncer,
	}
}

const usage = "usage: orca-profiles convert|verify|sync|verify-sync [flags]"

func (c *Controller) Run(ctx context.Context, arguments []string) error {
	if len(arguments) == 0 {
		return errors.New(usage)
	}
	switch arguments[0] {
	case "convert":
		return c.convert(arguments[1:])
	case "verify":
		return c.verify(ctx, arguments[1:])
	case "sync":
		return c.sync(arguments[1:])
	case "verify-sync":
		return c.verifySync(ctx, arguments[1:])
	default:
		return fmt.Errorf("unknown command %q\n%s", arguments[0], usage)
	}
}

type inputs struct {
	config   *string
	source   *string
	profiles *string
	links    *string
}

func addInputs(flags *flag.FlagSet) inputs {
	return inputs{
		config:   flags.String("config", "bundles/prusa.yaml", "bundle configuration"),
		source:   flags.String("source", "", "PrusaSlicer bundle (.ini or .yaml)"),
		profiles: flags.String("profiles", "", "OrcaSlicer resources/profiles directory"),
		links:    flags.String("links", "links.json", "file with the source and target names"),
	}
}

func (c *Controller) read(in inputs) (domain.Profile, domain.Bundle, domain.Library, error) {
	profile, err := c.configs.Read(*in.config)
	if err != nil {
		return profile, domain.Bundle{}, domain.Library{}, err
	}
	reader, found := c.readers[filepath.Ext(*in.source)]
	if !found {
		return profile, domain.Bundle{}, domain.Library{}, fmt.Errorf("%s: unknown bundle format", *in.source)
	}
	bundle, err := reader.Read(*in.source, profile.Scope)
	if err != nil {
		return profile, bundle, domain.Library{}, err
	}
	library, err := c.trees.Read(*in.profiles, profile.Vendor)
	return profile, bundle, library, err
}

func (c *Controller) convert(arguments []string) error {
	flags := flag.NewFlagSet("convert", flag.ContinueOnError)
	in := addInputs(flags)
	comparison := flags.String("report", "", "directory for the Markdown report")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	profile, bundle, existing, err := c.read(in)
	if err != nil {
		return err
	}
	library, err := c.converter.Convert(bundle, profile, existing)
	if err != nil {
		return err
	}
	if library.Version, err = orcatree.NextVersion(existing.Version); err != nil {
		return err
	}
	if err := c.trees.Write(*in.profiles, library); err != nil {
		return err
	}
	if err := c.reports.Write(*in.links, library.Links()); err != nil {
		return err
	}
	if *comparison != "" {
		files, err := c.comparer.Compare(compare.Request{Bundle: bundle, Profile: profile, Before: existing, After: library, Rules: convert.SettingRules()}).Markdown()
		if err != nil {
			return err
		}
		if err := c.reports.WriteFiles(*comparison, files); err != nil {
			return err
		}
	}
	fmt.Printf("%s %s: %d models, %d printers, %d processes, %d filaments\n", library.Vendor, library.Version,
		len(library.Models), len(library.Printers), len(library.Prints), len(library.Filaments))
	return nil
}

func (c *Controller) verify(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	in := addInputs(flags)
	prusaSlicer := flags.String("prusa-slicer", "prusa-slicer", "PrusaSlicer binary")
	orcaSlicer := flags.String("orca-slicer", "orca-slicer", "OrcaSlicer binary")
	model := flags.String("model", "models/features.stl", "model to slice")
	output := flags.String("output", "verification", "output directory")
	focus := flags.String("focus", string(domain.KindPrinter), "presets to verify: printer, print or filament")
	names := flags.String("names", "", "pattern for the source preset names")
	keep := flags.Bool("keep-gcode", false, "keep the G-code files")
	supports := flags.Bool("supports", false, "slice with automatic supports")
	jobs := flags.Int("jobs", runtime.NumCPU(), "parallel slices")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	pattern, err := regexp.Compile(*names)
	if err != nil {
		return err
	}
	_, bundle, library, err := c.read(in)
	if err != nil {
		return err
	}
	links, err := c.reports.ReadLinks(*in.links)
	if err != nil {
		return err
	}
	results, err := c.verifier.Verify(ctx, verify.Request{
		Bundle: bundle, Library: library, Links: links, Model: *model, Directory: *output, Names: pattern,
		Focus: domain.Kind(*focus), Jobs: *jobs, KeepGCode: *keep, Supports: *supports,
		Reference: slicer.NewPrusaSlicer(*prusaSlicer), Candidate: slicer.NewOrcaSlicer(*orcaSlicer, c.trees),
	})
	if err != nil {
		return err
	}
	return errors.Join(c.reports.Write(filepath.Join(*output, *focus+".json"), results), verify.WriteSummary(os.Stdout, results))
}
