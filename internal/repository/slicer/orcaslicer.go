package slicer

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/repository/orcatree"
)

const (
	orcaOutput = "plate_1.gcode"
	orcaData   = "orca-data"
)

type OrcaSlicer struct {
	binary string
	trees  *orcatree.Repository
}

func NewOrcaSlicer(binary string, trees *orcatree.Repository) *OrcaSlicer {
	return &OrcaSlicer{binary: binary, trees: trees}
}

func (s *OrcaSlicer) Slice(ctx context.Context, presets map[domain.Kind]domain.TargetPreset, filamentCount int, model, directory string) (string, error) {
	paths := map[domain.Kind]string{}
	for kind, preset := range presets {
		paths[kind] = filepath.Join(directory, string(kind)+".json")
		if err := s.trees.WriteFlat(paths[kind], kind, preset); err != nil {
			return "", err
		}
	}
	return sliceFiles(ctx, s.binary, paths, filamentCount, model, directory)
}

// sliceFiles uses the command line that OrcaSlicer has from BambuStudio.
func sliceFiles(ctx context.Context, binary string, paths map[domain.Kind]string, filamentCount int, model, directory string, options ...string) (string, error) {
	filaments := strings.TrimSuffix(strings.Repeat(paths[domain.KindFilament]+";", filamentCount), ";")
	data := filepath.Join(directory, orcaData)
	if err := os.MkdirAll(data, folderPermission); err != nil {
		return "", err
	}
	arguments := append([]string{"--datadir", data, "--debug", "2", "--slice", "0", "--arrange", "1",
		"--load-settings", paths[domain.KindPrinter] + ";" + paths[domain.KindPrint], "--load-filaments", filaments, "--outputdir", directory}, options...)
	return filepath.Join(directory, orcaOutput), run(ctx, binary, append(arguments, model)...)
}
