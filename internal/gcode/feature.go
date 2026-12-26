package gcode

type Feature string

const (
	FeatureUndefined        Feature = "undefined"
	FeatureOuterWall        Feature = "outer wall"
	FeatureInnerWall        Feature = "inner wall"
	FeatureOverhangWall     Feature = "overhang wall"
	FeatureSparseInfill     Feature = "sparse infill"
	FeatureSolidInfill      Feature = "solid infill"
	FeatureBottomSurface    Feature = "bottom surface"
	FeatureTopSurface       Feature = "top surface"
	FeatureIroning          Feature = "ironing"
	FeatureBridge           Feature = "bridge"
	FeatureInternalBridge   Feature = "internal bridge"
	FeatureGapFill          Feature = "gap fill"
	FeatureSkirtBrim        Feature = "skirt/brim"
	FeatureSupport          Feature = "support"
	FeatureSupportInterface Feature = "support interface"
	FeatureWipeTower        Feature = "wipe tower"
	FeatureCustom           Feature = "custom"
	FeatureSolidAndBottom   Feature = "solid + bottom"
	FeatureAllBridges       Feature = "all bridges"
	FeatureAll              Feature = "all features"
)

var featuresByLabel = map[string]Feature{
	"External perimeter":         FeatureOuterWall,
	"Outer wall":                 FeatureOuterWall,
	"Perimeter":                  FeatureInnerWall,
	"Inner wall":                 FeatureInnerWall,
	"Overhang perimeter":         FeatureOverhangWall,
	"Overhang wall":              FeatureOverhangWall,
	"Internal infill":            FeatureSparseInfill,
	"Sparse infill":              FeatureSparseInfill,
	"Solid infill":               FeatureSolidInfill,
	"Internal solid infill":      FeatureSolidInfill,
	"Floating vertical shell":    FeatureSolidInfill,
	"Bottom surface":             FeatureBottomSurface,
	"Top solid infill":           FeatureTopSurface,
	"Top surface":                FeatureTopSurface,
	"Ironing":                    FeatureIroning,
	"Support ironing":            FeatureIroning,
	"Bridge infill":              FeatureBridge,
	"Bridge":                     FeatureBridge,
	"Internal bridge infill":     FeatureInternalBridge,
	"Internal Bridge":            FeatureInternalBridge,
	"Gap fill":                   FeatureGapFill,
	"Gap infill":                 FeatureGapFill,
	"Skirt/Brim":                 FeatureSkirtBrim,
	"Skirt":                      FeatureSkirtBrim,
	"Brim":                       FeatureSkirtBrim,
	"Support material":           FeatureSupport,
	"Support":                    FeatureSupport,
	"Support transition":         FeatureSupport,
	"Support material interface": FeatureSupportInterface,
	"Support interface":          FeatureSupportInterface,
	"Wipe tower":                 FeatureWipeTower,
	"Prime tower":                FeatureWipeTower,
	"Custom":                     FeatureCustom,
}

var combinedFeatures = map[Feature]Feature{
	FeatureSolidInfill:    FeatureSolidAndBottom,
	FeatureBottomSurface:  FeatureSolidAndBottom,
	FeatureBridge:         FeatureAllBridges,
	FeatureInternalBridge: FeatureAllBridges,
}

var comparedFeatures = []Feature{
	FeatureAll,
	FeatureOuterWall,
	FeatureInnerWall,
	FeatureOverhangWall,
	FeatureSparseInfill,
	FeatureSolidAndBottom,
	FeatureTopSurface,
	FeatureAllBridges,
	FeatureGapFill,
	FeatureIroning,
	FeatureSkirtBrim,
	FeatureSupport,
	FeatureSupportInterface,
	FeatureWipeTower,
	FeatureUndefined,
}

func featureFromLabel(label string) Feature {
	if feature, known := featuresByLabel[label]; known {
		return feature
	}
	return FeatureUndefined
}

func (f Feature) views() []Feature {
	if f == FeatureCustom {
		return []Feature{f}
	}
	views := []Feature{f, FeatureAll}
	if combined, ok := combinedFeatures[f]; ok {
		views = append(views, combined)
	}
	return views
}
