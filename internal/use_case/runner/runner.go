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
		GetPanelsPerTab() (int, error)
		GetLayoutStrategy() (layout.LayoutStrategy, error)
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

func (c *Runner) getStrategy() (s terminal.Strategy, err error) {
	strategy, err := c.config.GetLayoutStrategy()
	if err != nil {
		return s, err
	}
	switch strategy {
	case layout.GoldenRatio:
		return terminal.GoldenRatio, nil
	case layout.MaxFit:
		return terminal.MaxFit, nil
	default:
		return defaultLayoutStrategy, nil
	}
}

func (c *Runner) getPanelsPerTab() (int, error) {
	v, err := c.config.GetPanelsPerTab()
	if err != nil {
		return 0, err
	}
	return min(maxPanelsPerTab, max(minPanelsPerTab, v)), nil
}

func (c *Runner) Run(ctx context.Context, tasks []task.Task) error {
	s, err := c.getStrategy()
	if err != nil {
		return err
	}

	p, err := c.getPanelsPerTab()
	if err != nil {
		return err
	}

	m := terminal.NewWithConfig(terminal.Config{
		Strategy:        s,
		MaxPanelsPerTab: p,
	})

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	for _, task := range tasks {
		m.Add(ctx, terminal.NewTerminal(
			task.Name,
			task.Cmd.Command,
			task.Cmd.Args,
			task.Env,
		))
	}

	err = m.Run(ctx)
	// The UI can quit while tasks are still running; stop them before waiting.
	cancel()
	m.Wait()

	if err != nil {
		return err
	}

	return nil
}
