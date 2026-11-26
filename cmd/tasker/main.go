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

	config, err := config.ReadConfig(configPath)
	if err != nil {
		log.Fatalf("Cannot read config file (%s): %s", configPath, err.Error())
	}

	cmd, err := scaffold(config)

	ctx := context.Background()

	if err := cmd.ExecuteContext(ctx); err != nil {
		log.Fatalf("Finished with error: %s", err.Error())
	}
}
