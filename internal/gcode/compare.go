package gcode

import (
	"fmt"
	"maps"
	"math"
	"slices"
)

type Scope string

const (
	ScopeTotal       Scope = "total"
	ScopeFirstLayer  Scope = "first layer"
	ScopeOtherLayers Scope = "other layers"
)

type Metric string

const (
	MetricPath             Metric = "path mm"
	MetricFilament         Metric = "filament mm"
	MetricWidth            Metric = "width mm"
	MetricSpeed            Metric = "mean speed"
	MetricMaxSpeed         Metric = "max speed"
	MetricMainSpeed        Metric = "main speed"
	MetricMainAcceleration Metric = "main acceleration"
	MetricAcceleration     Metric = "mean acceleration"
	MetricFan              Metric = "mean fan %"
	MetricCount            Metric = "count"
	MetricLength           Metric = "main length mm"
	MetricDeretractSpeed   Metric = "main deretract speed"
	MetricDeretractLength  Metric = "main deretract length mm"
	MetricLift             Metric = "mean lift mm"
	MetricLayerHeights     Metric = "different z"
	MetricNormalTime       Metric = "estimated time s"
	MetricFirstLayerTime   Metric = "estimated first layer time s"
)

const (
	subjectPrint       = "print"
	subjectLayers      = "layers"
	subjectToolChanges = "tool changes"
	subjectTravel      = "travel"
	subjectRetractions = "retractions"
	blockStart         = "start"
	blockEnd           = "end"
	blockSettings      = "settings after start"
	layerZResolution   = 0.001
)

type Tolerance struct {
	Default float64            `json:"default"`
	Metrics map[Metric]float64 `json:"metrics"`
}

type Comparison struct {
	Reference   Slicer       `json:"reference"`
	Candidate   Slicer       `json:"candidate"`
	Differences []Difference `json:"differences"`
	Blocks      []BlockDiff  `json:"blocks"`
}

type Difference struct {
	Scope     Scope   `json:"scope"`
	Subject   string  `json:"subject"`
	Metric    Metric  `json:"metric"`
	Reference float64 `json:"reference"`
	Candidate float64 `json:"candidate"`
	Relative  float64 `json:"relative"`
	Outside   bool    `json:"outside"`
}

type BlockDiff struct {
	Block string     `json:"block"`
	Lines []DiffLine `json:"lines"`
}

type measurement struct {
	scope   Scope
	subject string
	metric  Metric
	value   float64
}

func Compare(reference, candidate Report, tolerance Tolerance) Comparison {
	return Comparison{
		Reference:   reference.Slicer,
		Candidate:   candidate.Slicer,
		Differences: tolerance.differences(reference, candidate),
		Blocks: append([]BlockDiff{
			{blockStart, DiffLines(reference.Start, candidate.Start)},
			{blockEnd, DiffLines(reference.End, candidate.End)},
			{blockSettings, DiffLines(reference.settingsAfterStart(), candidate.settingsAfterStart())},
		}, diffToolChanges(reference.ToolChanges, candidate.ToolChanges)...),
	}
}

func (c Comparison) Outside() []Difference {
	return slices.DeleteFunc(slices.Clone(c.Differences), func(d Difference) bool { return !d.Outside })
}

func (t Tolerance) differences(reference, candidate Report) []Difference {
	references, candidates := reference.measurements(), candidate.measurements()
	references = append(references, measurement{ScopeTotal, subjectLayers, MetricLayerHeights, 0})
	candidates = append(candidates, measurement{ScopeTotal, subjectLayers, MetricLayerHeights, differentLayers(reference.LayerZ, candidate.LayerZ)})
	var differences []Difference
	for i, expected := range references {
		actual := candidates[i].value
		if expected.value == 0 && actual == 0 {
			continue
		}
		// BambuStudio does not report this time.
		if expected.metric == MetricFirstLayerTime && (expected.value == 0 || actual == 0) {
			continue
		}
		relative := relativeDifference(expected.value, actual)
		differences = append(differences, Difference{
			Scope: expected.scope, Subject: expected.subject, Metric: expected.metric,
			Reference: expected.value, Candidate: actual,
			Relative: relative, Outside: math.Abs(relative) > t.limit(expected.metric),
		})
	}
	return differences
}

func (t Tolerance) limit(metric Metric) float64 {
	if limit, ok := t.Metrics[metric]; ok {
		return limit
	}
	return t.Default
}

func relativeDifference(reference, candidate float64) float64 {
	if reference == 0 {
		return 1
	}
	return (candidate - reference) / math.Abs(reference)
}

func differentLayers(reference, candidate []float64) float64 {
	shared := min(len(reference), len(candidate))
	count := max(len(reference), len(candidate)) - shared
	for i := range shared {
		if math.Abs(reference[i]-candidate[i]) > layerZResolution {
			count++
		}
	}
	return float64(count)
}

func (r Report) measurements() []measurement {
	var filament float64
	for _, length := range r.FilamentMM {
		filament += length
	}
	result := []measurement{
		{ScopeTotal, subjectLayers, MetricCount, float64(len(r.LayerZ))},
		{ScopeTotal, subjectToolChanges, MetricCount, float64(len(r.ToolChanges))},
		{ScopeTotal, subjectPrint, MetricFilament, filament},
		{ScopeTotal, subjectPrint, MetricNormalTime, r.Reported.NormalSeconds},
		{ScopeTotal, subjectPrint, MetricFirstLayerTime, r.Reported.FirstLayerSeconds},
	}
	result = append(result, r.FirstLayer.measurements(ScopeFirstLayer)...)
	return append(result, r.OtherLayers.measurements(ScopeOtherLayers)...)
}

func (p Phase) measurements(scope Scope) []measurement {
	var result []measurement
	for _, feature := range comparedFeatures {
		stats, subject := p.Features[feature], string(feature)
		result = append(result,
			measurement{scope, subject, MetricPath, stats.PathMM},
			measurement{scope, subject, MetricFilament, stats.FilamentMM},
			measurement{scope, subject, MetricWidth, stats.WidthMM},
			measurement{scope, subject, MetricSpeed, stats.Speed.Mean()},
			measurement{scope, subject, MetricMaxSpeed, stats.Speed.Max()},
			measurement{scope, subject, MetricMainSpeed, stats.Speed.Main()},
			measurement{scope, subject, MetricAcceleration, stats.Acceleration.Mean()},
			measurement{scope, subject, MetricMainAcceleration, stats.Acceleration.Main()},
			measurement{scope, subject, MetricFan, stats.FanPercent.Mean()},
		)
	}
	travel, retractions := p.Travel, p.Retractions
	return append(result,
		measurement{scope, subjectTravel, MetricCount, float64(travel.Count)},
		measurement{scope, subjectTravel, MetricPath, travel.PathMM},
		measurement{scope, subjectTravel, MetricSpeed, travel.Speed.Mean()},
		measurement{scope, subjectTravel, MetricMainSpeed, travel.Speed.Main()},
		measurement{scope, subjectTravel, MetricAcceleration, travel.Acceleration.Mean()},
		measurement{scope, subjectTravel, MetricMainAcceleration, travel.Acceleration.Main()},
		measurement{scope, subjectRetractions, MetricCount, float64(retractions.Count)},
		measurement{scope, subjectRetractions, MetricLength, retractions.LengthMM.Main()},
		measurement{scope, subjectRetractions, MetricMainSpeed, retractions.Speed.Main()},
		measurement{scope, subjectRetractions, MetricDeretractLength, retractions.DeretractLengthMM.Main()},
		measurement{scope, subjectRetractions, MetricDeretractSpeed, retractions.DeretractSpeed.Main()},
		measurement{scope, subjectRetractions, MetricLift, retractions.LiftMM.Mean()},
	)
}

func (r Report) settingsAfterStart() []string {
	var lines []string
	for _, event := range r.Events {
		scope := ScopeOtherLayers
		if event.Layer <= firstPrintedLayer {
			scope = ScopeFirstLayer
		}
		line := fmt.Sprintf("%s, tool %d, %s: %s", scope, event.Tool, event.Kind, event.Command)
		if event.Layer > 0 && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return lines
}

func diffToolChanges(reference, candidate []ToolChange) []BlockDiff {
	references, candidates := byDirection(reference), byDirection(candidate)
	blocks := maps.Clone(references)
	maps.Copy(blocks, candidates)
	var diffs []BlockDiff
	for _, block := range slices.Sorted(maps.Keys(blocks)) {
		before, after := references[block], candidates[block]
		if len(before) == 0 || len(after) == 0 {
			diffs = append(diffs, BlockDiff{block, DiffLines(slices.Concat(before...), slices.Concat(after...))})
			continue
		}
		var known [][]DiffLine
		for i := range min(len(before), len(after)) {
			lines := DiffLines(before[i], after[i])
			if !slices.ContainsFunc(known, func(other []DiffLine) bool { return slices.Equal(other, lines) }) {
				known = append(known, lines)
				diffs = append(diffs, BlockDiff{block, lines})
			}
		}
	}
	return diffs
}

func byDirection(changes []ToolChange) map[string][][]string {
	result := map[string][][]string{}
	for _, change := range changes {
		block := fmt.Sprintf("tool change %d to %d", change.From, change.To)
		result[block] = append(result[block], change.Lines)
	}
	return result
}
