package slicer

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/repository/profiletree"
)

const (
	colourOption = "--filament-colour"
	plateOption  = "--curr-bed-type"
	towerXOption = "--wipe-tower-x"
	towerYOption = "--wipe-tower-y"

	// All the printers have this plate, and most filaments permit it.
	plate = "Textured PEI Plate"
	// OrcaSlicer's command line puts the prime tower outside the area that two nozzles can reach.
	towerX, towerY = "165", "200"
	nozzleAreas    = "extruder_printable_area"
)

// BambuStudio stops with a segmentation fault when two filaments have no colors, because it has no flush volumes then.
var colours = []string{"#FF0000", "#00FF00"}

// TreeSlicer is BambuStudio or OrcaSlicer with complete presets of a profile tree.
type TreeSlicer struct {
	binary string
	trees  *profiletree.Repository
}

func NewTreeSlicer(binary string, trees *profiletree.Repository) *TreeSlicer {
	return &TreeSlicer{binary: binary, trees: trees}
}

func (s *TreeSlicer) Slice(ctx context.Context, presets map[domain.Kind]domain.Fields, filamentCount int, model, directory string) (string, error) {
	if err := os.MkdirAll(directory, folderPermission); err != nil {
		return "", err
	}
	paths := map[domain.Kind]string{}
	for kind, preset := range presets {
		paths[kind] = filepath.Join(directory, string(kind)+".json")
		if err := s.trees.WriteFlat(paths[kind], preset); err != nil {
			return "", err
		}
	}
	options := []string{colourOption, strings.Join(colours[:filamentCount], ";"), plateOption, plate}
	if len(presets[domain.KindPrinter].Texts(nozzleAreas)) > 1 {
		options = append(options, towerXOption, towerX, towerYOption, towerY)
	}
	return sliceFiles(ctx, s.binary, paths, filamentCount, model, directory, options...)
}
