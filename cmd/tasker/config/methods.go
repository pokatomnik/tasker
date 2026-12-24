package config

import (
	"os"

	"github.com/pokatomnik/tasker/internal/entities/apperrors"
	"github.com/pokatomnik/tasker/internal/entities/layout"
	"github.com/pokatomnik/tasker/internal/entities/task"
)

func (c *Config) Init(path string) error {
	if c.config != nil {
		return nil
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	config, err := parseConfig(string(contents))
	if err != nil {
		return err
	}

	c.config = config

	return nil
}

func (c *Config) GetTasks() ([]task.Task, error) {
	if c.config == nil {
		return []task.Task{}, apperrors.ErrConfigNotInitialized
	}

	result := make([]task.Task, 0, len(c.config.Tasks))

	for _, t := range c.config.Tasks {
		cmd := task.Cmd{
			Command: t.Cmd.Command,
			Args:    t.Cmd.Args,
		}
		result = append(result, task.Task{
			Name: t.Name,
			Cmd:  cmd,
			Env:  t.Cmd.Env,
		})
	}

	return result, nil
}

func (c *Config) GetPanelsPerTab() (res int, err error) {
	if c.config == nil {
		return 0, apperrors.ErrConfigNotInitialized
	}

	return c.config.PanelsPerTab, nil
}

func (c *Config) GetLayoutStrategy() (strategy layout.LayoutStrategy, err error) {
	if c.config == nil {
		return strategy, apperrors.ErrConfigNotInitialized
	}

	return c.config.Layout, nil
}
