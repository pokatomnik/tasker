package main

import (
	"context"
	"log"
	"os"
	"path"

	"github.com/pokatomnik/tasker/cmd/tasker/config"
)

func main() {
	homePath, err := os.UserHomeDir()
	if err != nil {
		log.Fatalf("No home directory: %s", err.Error())
	}

	configPath := path.Join(homePath, ".config", "tasker", "config.yaml")

	config := config.ReadConfig(configPath)

	cmd, err := scaffold(config)
	if err != nil {
		log.Fatalf("Failed to start app: %s", err.Error())
	}

	ctx := context.Background()

	if err := cmd.ExecuteContext(ctx); err != nil {
		log.Fatalf("Finished with error: %s", err.Error())
	}
}
