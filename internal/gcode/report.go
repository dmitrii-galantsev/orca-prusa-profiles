package gcode

type Slicer string

const (
	SlicerUnknown Slicer = "unknown"
	SlicerPrusa   Slicer = "PrusaSlicer"
	SlicerOrca    Slicer = "OrcaSlicer"
	SlicerBambu   Slicer = "BambuStudio"
)

type Report struct {
	Slicer      Slicer          `json:"slicer"`
	Version     string          `json:"version"`
	LayerZ      []float64       `json:"layer_z"`
	FirstLayer  Phase           `json:"first_layer"`
	OtherLayers Phase           `json:"other_layers"`
	FilamentMM  map[int]float64 `json:"filament_mm"`
	Events      []Event         `json:"events"`
	Start       []string        `json:"start"`
	End         []string        `json:"end"`
	ToolChanges []ToolChange    `json:"tool_changes"`
	Reported    Reported        `json:"reported"`
}

type Phase struct {
	Features    map[Feature]FeatureStats `json:"features"`
	Travel      TravelStats              `json:"travel"`
	Retractions RetractionStats          `json:"retractions"`
}

type FeatureStats struct {
	PathMM          float64      `json:"path_mm"`
	FilamentMM      float64      `json:"filament_mm"`
	WidthMM         float64      `json:"width_mm"`
	DeclaredWidthMM Distribution `json:"declared_width_mm"`
	Speed           Distribution `json:"speed_mm_s"`
	Acceleration    Distribution `json:"acceleration_mm_s2"`
	FanPercent      Distribution `json:"fan_percent"`

	filamentPerHeight, heightPath float64
}

type TravelStats struct {
	Count        int          `json:"count"`
	PathMM       float64      `json:"path_mm"`
	Speed        Distribution `json:"speed_mm_s"`
	Acceleration Distribution `json:"acceleration_mm_s2"`
}

type RetractionStats struct {
	Count             int          `json:"count"`
	LengthMM          Distribution `json:"length_mm"`
	Speed             Distribution `json:"speed_mm_s"`
	DeretractLengthMM Distribution `json:"deretract_length_mm"`
	DeretractSpeed    Distribution `json:"deretract_speed_mm_s"`
	LiftMM            Distribution `json:"lift_mm"`
}

type EventKind string

const (
	EventNozzle          EventKind = "nozzle"
	EventBed             EventKind = "bed"
	EventChamber         EventKind = "chamber"
	EventPressureAdvance EventKind = "pressure advance"
	EventFlow            EventKind = "flow"
	EventLimit           EventKind = "limit"
)

type Event struct {
	Layer   int       `json:"layer"`
	Tool    int       `json:"tool"`
	Kind    EventKind `json:"kind"`
	Command string    `json:"command"`
}

type ToolChange struct {
	Layer int      `json:"layer"`
	From  int      `json:"from"`
	To    int      `json:"to"`
	Lines []string `json:"lines"`
}

type Reported struct {
	FilamentMM           []float64 `json:"filament_mm"`
	FilamentCompensation float64   `json:"filament_compensation"`
	FilamentG            []float64 `json:"filament_g"`
	Layers               int       `json:"layers"`
	NormalSeconds        float64   `json:"normal_seconds"`
	SilentSeconds        float64   `json:"silent_seconds"`
	FirstLayerSeconds    float64   `json:"first_layer_seconds"`
}

func (r Reported) CommandedFilamentMM() float64 {
	var total float64
	for _, length := range r.FilamentMM {
		total += length
	}
	return total / r.FilamentCompensation
}
