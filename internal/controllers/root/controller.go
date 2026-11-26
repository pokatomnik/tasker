package root

import (
	"context"

	"github.com/pokatomnik/tasker/internal/entities/task"
	"github.com/spf13/cobra"
)

type (
	tasks interface {
		GetTasks() []task.Task
	}

	tasksRunner interface {
		Run(ctx context.Context, tasks []task.Task) error
	}
)

func RootController(
	tasks tasks,
	tr tasksRunner,
	nested ...*cobra.Command,
) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "tasker",
		SilenceErrors: true,
		SilenceUsage:  true,
		Short:         "Run all configured CLI services",
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			tasks := tasks.GetTasks()

			return tr.Run(cmd.Context(), tasks)
		},
	}

	rootCmd.AddCommand(nested...)

	return rootCmd
}
