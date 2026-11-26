package config

import (
	"github.com/pokatomnik/tasker/internal/entities/layout"
	"github.com/pokatomnik/tasker/internal/entities/task"
)

func (c *Config) GetTasks() ([]task.Task, error) {
	config, err := c.cfgFn()
	if err != nil {
		return []task.Task{}, err
	}
	result := make([]task.Task, 0, len(config.Tasks))

	for _, t := range config.Tasks {
		result = append(result, task.Task{
			Name: t.Name,
			Cmd:  t.Cmd,
			Env:  t.Env,
		})
	}

	return result, nil
}

func (c *Config) GetPanelsPerTab() (res int) {
	config, err := c.cfgFn()
	if err != nil {
		return res
	}

	return config.PanelsPerTab
}

func (c *Config) GetLayoutStrategy() layout.LayoutStrategy {
	config, err := c.cfgFn()
	if err != nil {
		return layout.GoldenRatio
	}

	return config.Layout
}
