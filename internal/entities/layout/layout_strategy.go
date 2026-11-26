package layout

type LayoutStrategy string

const (
	// default
	GoldenRatio LayoutStrategy = "golden_ratio"
	MaxFit      LayoutStrategy = "max_fit"
)
