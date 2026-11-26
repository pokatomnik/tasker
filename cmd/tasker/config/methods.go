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
		cmd := task.Cmd{
			Command: t.Cmd.Command,
			Args:    t.Cmd.Args,
		}
		result = append(result, task.Task{
			Name: t.Name,
			Cmd:  cmd,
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
