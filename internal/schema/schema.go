package schema

import (
	_ "embed"
	"encoding/json"
	"strings"
)

type Option struct {
	Type    string  `json:"type"`
	Default *string `json:"default,omitempty"`
}

func (o Option) IsText() bool {
	return strings.HasPrefix(o.Type, "String") || strings.HasPrefix(o.Type, "Enum")
}

func (o Option) IsList() bool {
	return strings.HasSuffix(o.Type, "s")
}

//go:embed prusaslicer.json
var prusaSlicerJSON []byte

var PrusaSlicer = decode[Option](prusaSlicerJSON)

func decode[T any](content []byte) map[string]T {
	options := map[string]T{}
	if err := json.Unmarshal(content, &options); err != nil {
		panic(err)
	}
	return options
}

type OrcaOption struct {
	Type              string   `json:"type"`
	Scope             string   `json:"scope"`
	Nullable          bool     `json:"nullable"`
	ValuesPerExtruder int      `json:"values_per_extruder"`
	Values            []string `json:"values"`
}

func (o OrcaOption) IsList() bool { return Option{Type: o.Type}.IsList() }

func (o OrcaOption) IsText() bool { return Option{Type: o.Type}.IsText() }

//go:embed orcaslicer.json
var orcaSlicerJSON []byte

var OrcaSlicer = decode[OrcaOption](orcaSlicerJSON)
