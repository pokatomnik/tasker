package runconfig

import "github.com/pokatomnik/tasker/internal/entities/layout"

type RunConfig struct {
	PanelsPerTab   int
	LayoutStrategy layout.LayoutStrategy
}
