package runner

import (
	"context"

	"github.com/pokatomnik/tasker/internal/entities/layout"
	"github.com/pokatomnik/tasker/internal/entities/task"
	"github.com/pokatomnik/tasker/internal/lib/terminal"
)

const (
	defaultLayoutStrategy = terminal.GoldenRatio
	minPanelsPerTab       = 1
	maxPanelsPerTab       = 5
)

type (
	config interface {
		GetPanelsPerTab() int
		GetLayoutStrategy() layout.LayoutStrategy
	}

	Runner struct {
		config config
	}
)

func New(config config) *Runner {
	return &Runner{
		config: config,
	}
}

func (c *Runner) getStrategy() terminal.Strategy {
	switch c.config.GetLayoutStrategy() {
	case layout.GoldenRatio:
		return terminal.GoldenRatio
	case layout.MaxFit:
		return terminal.MaxFit
	default:
		return defaultLayoutStrategy
	}
}

func (c *Runner) getPanelsPerTab() int {
	return min(maxPanelsPerTab, max(minPanelsPerTab, c.config.GetPanelsPerTab()))
}

func (c *Runner) Run(ctx context.Context, tasks []task.Task) error {
	m := terminal.NewWithConfig(terminal.Config{
		Strategy:        c.getStrategy(),
		MaxPanelsPerTab: c.getPanelsPerTab(),
	})

	for _, task := range tasks {
		m.Add(ctx, terminal.NewTerminal(
			task.Name,
			task.Cmd.Command,
			task.Cmd.Args,
			task.Env,
		))
	}

	err := m.Run(ctx)
	m.Wait()

	if err != nil {
		return err
	}

	return nil
}
