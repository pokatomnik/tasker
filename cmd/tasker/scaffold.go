package main

import (
	"github.com/pokatomnik/tasker/cmd/tasker/config"
	"github.com/pokatomnik/tasker/internal/controllers/root"
	"github.com/pokatomnik/tasker/internal/use_case/runner"
	"github.com/spf13/cobra"
)

func scaffold(config *config.Config) (*cobra.Command, error) {
	runner := runner.New(config)
	cmd := root.RootController(config, runner)

	return cmd, nil
}
