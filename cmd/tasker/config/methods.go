package config

import (
	"github.com/pokatomnik/tasker/internal/entities/layout"
	"github.com/pokatomnik/tasker/internal/entities/task"
)

func (c *Config) GetTasks() []task.Task {
	result := make([]task.Task, 0, len(c.Tasks))

	for _, t := range c.Tasks {
		result = append(result, task.Task{
			Name: t.Name,
			Cmd:  t.Cmd,
			Env:  t.Env,
		})
	}

	return result
}

func (c *Config) GetPanelsPerTab() int {
	return c.PanelsPerTab
}

func (c *Config) GetLayoutStrategy() layout.LayoutStrategy {
	return c.Layout
}
