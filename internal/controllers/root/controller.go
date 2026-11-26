package root

import (
	"cmp"
	"context"
	"fmt"

	"github.com/pokatomnik/tasker/internal/entities/task"
	"github.com/pokatomnik/tasker/internal/lib/paths"
	"github.com/spf13/cobra"
)

type (
	config interface {
		Init(path string) error
		GetTasks() ([]task.Task, error)
	}

	tasksRunner interface {
		Run(ctx context.Context, tasks []task.Task) error
	}
)

func RootController(
	config config,
	tr tasksRunner,
	nested ...*cobra.Command,
) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "tasker [FLAGS]",
		SilenceErrors: true,
		SilenceUsage:  true,
		Short:         "Run all configured CLI services",
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			defaultProfilePath, dppErr := paths.DefaultConfigPath()
			customProfilePath, cppErr := cmd.Flags().GetString("profile")

			var pp string
			if cppErr == nil && customProfilePath != "" {
				pp = customProfilePath
			} else if dppErr == nil && defaultProfilePath != "" {
				pp = defaultProfilePath
			} else {
				return cmp.Or(cppErr, dppErr, fmt.Errorf("Failed to get profile path"))
			}

			err := config.Init(pp)
			if err != nil {
				return err
			}

			tasks, err := config.GetTasks()
			if err != nil {
				return err
			}

			return tr.Run(cmd.Context(), tasks)
		},
	}

	dpp, err := paths.DefaultConfigPath()
	if err == nil {
		rootCmd.Flags().StringP("profile", "p", dpp, "Default profile path")
	}

	rootCmd.AddCommand(nested...)

	return rootCmd
}
