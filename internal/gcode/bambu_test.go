package gcode

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const bambuSample = `; HEADER_BLOCK_START
; BambuStudio 02.09.02.65
; model printing time: 26m 47s; total estimated time: 32m 12s
; HEADER_BLOCK_END
; EXECUTABLE_BLOCK_START
; FEATURE: Custom
M83
T1000
; CHANGE_LAYER
; Z_HEIGHT: 0.2
; LAYER_HEIGHT: 0.2
G1 X0 Y0 F21000
; FEATURE: Floating vertical shell
; LINE_WIDTH: 0.45
G1 F3000
G1 X10 Y0 E.5
; EXECUTABLE_BLOCK_END
`

func TestAnalyzeBambuStudio(t *testing.T) {
	report, err := Analyze(strings.NewReader(bambuSample))
	require.NoError(t, err)
	assert.Equal(t, SlicerBambu, report.Slicer)
	assert.InDelta(t, 1607, report.Reported.NormalSeconds, tolerance)
	assert.Empty(t, report.ToolChanges, "T1000 is a command of the AMS")
}

func TestCompareSkipsUnreportedFirstLayerTime(t *testing.T) {
	var candidate Report
	candidate.Reported.FirstLayerSeconds = 420
	for _, difference := range Compare(Report{}, candidate, Tolerance{}).Differences {
		assert.NotEqual(t, MetricFirstLayerTime, difference.Metric)
	}
}
