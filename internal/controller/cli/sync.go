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
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/repository/orcatree"
	"github.com/bwees/orca-prusa-profiles/internal/repository/slicer"
	"github.com/bwees/orca-prusa-profiles/internal/service/treesync"
	"github.com/bwees/orca-prusa-profiles/internal/service/verify"
)

func (c *Controller) sync(arguments []string) error {
	flags := flag.NewFlagSet("sync", flag.ContinueOnError)
	config := flags.String("config", "bundles/bambu.yaml", "synchronization configuration")
	base := flags.String("base", "", "BambuStudio resources/profiles directory at the last synchronization")
	source := flags.String("source", "", "BambuStudio resources/profiles directory")
	profiles := flags.String("profiles", "", "OrcaSlicer resources/profiles directory")
	report := flags.String("report", "", "directory for the Markdown report")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	profile, err := c.configs.ReadSync(*config)
	if err != nil {
		return err
	}
	request := treesync.Request{Profile: profile}
	for _, input := range []struct {
		directory string
		tree      *domain.Tree
	}{{*base, &request.Base}, {*source, &request.Source}, {*profiles, &request.Target}} {
		if *input.tree, err = c.profileTrees.Read(input.directory, profile.Vendor); err != nil {
			return err
		}
	}
	result, err := c.syncer.Sync(request)
	if err != nil {
		return err
	}
	if result.Tree.Version, err = orcatree.NextVersion(request.Target.Version); err != nil {
		return err
	}
	if err := c.profileTrees.Write(request.Target, result.Tree); err != nil {
		return err
	}
	if err := c.syncAssets(request, result); err != nil {
		return err
	}
	if *report != "" {
		files, err := result.Markdown()
		if err != nil {
			return err
		}
		if err := c.reports.WriteFiles(*report, files); err != nil {
			return err
		}
	}
	fmt.Printf("%s %s: %d new, %d changed and %d removed presets, %d values kept from OrcaSlicer\n", profile.Vendor, result.Tree.Version,
		result.Count(treesync.StatusNew), result.Count(treesync.StatusChanged), len(result.Removed), result.KeptValues())
	return nil
}

// syncAssets copies the covers, bed models and data files that only BambuStudio changed.
func (c *Controller) syncAssets(request treesync.Request, result treesync.Result) error {
	wanted := result.Assets()
	var copied, kept []string
	for _, asset := range request.Source.Assets {
		if !slices.Contains(request.Base.Assets, asset) && !slices.Contains(wanted, asset) {
			continue
		}
		unchanged, err := c.profileTrees.SameAsset(request.Base, request.Source, asset, result.IsExcluded)
		if err != nil {
			return err
		}
		untouched, err := c.profileTrees.SameAsset(request.Base, request.Target, asset, result.IsExcluded)
		if err != nil {
			return err
		}
		switch {
		case unchanged:
		case untouched:
			copied = append(copied, asset)
			if err := c.profileTrees.CopyAsset(request.Source, request.Target, asset); err != nil {
				return err
			}
		default:
			kept = append(kept, asset)
		}
	}
	fmt.Printf("other files copied: %s\n", strings.Join(copied, ", "))
	fmt.Printf("other files changed in the two slicers, kept from OrcaSlicer: %s\n", strings.Join(kept, ", "))
	return nil
}

func (c *Controller) verifySync(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("verify-sync", flag.ContinueOnError)
	config := flags.String("config", "bundles/bambu.yaml", "synchronization configuration")
	source := flags.String("source", "", "BambuStudio resources/profiles directory")
	profiles := flags.String("profiles", "", "OrcaSlicer resources/profiles directory")
	bambuStudio := flags.String("bambu-studio", "bambu-studio", "BambuStudio binary")
	orcaSlicer := flags.String("orca-slicer", "orca-slicer", "OrcaSlicer binary")
	model := flags.String("model", "models/features.stl", "model to slice")
	output := flags.String("output", "verification", "output directory")
	focus := flags.String("focus", string(domain.KindPrinter), "presets to verify: printer, print or filament")
	names := flags.String("names", "", "pattern for the preset names")
	keep := flags.Bool("keep-gcode", false, "keep the G-code files")
	jobs := flags.Int("jobs", runtime.NumCPU()/2, "parallel slices")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	pattern, err := regexp.Compile(*names)
	if err != nil {
		return err
	}
	profile, err := c.configs.ReadSync(*config)
	if err != nil {
		return err
	}
	request := verify.TreeRequest{
		Model: *model, Directory: *output, Focus: domain.Kind(*focus), Names: pattern, Jobs: max(1, *jobs), KeepGCode: *keep,
		Reference: slicer.NewTreeSlicer(*bambuStudio, c.profileTrees), Candidate: slicer.NewTreeSlicer(*orcaSlicer, c.profileTrees),
	}
	if request.Source, err = c.profileTrees.Read(*source, profile.Vendor); err != nil {
		return err
	}
	if request.Target, err = c.profileTrees.Read(*profiles, profile.Vendor); err != nil {
		return err
	}
	results, err := c.verifier.VerifyTrees(ctx, request)
	if err != nil {
		return err
	}
	return errors.Join(c.reports.Write(filepath.Join(*output, *focus+".json"), results), verify.WriteSummary(os.Stdout, results))
}
