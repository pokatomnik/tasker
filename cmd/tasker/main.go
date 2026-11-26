package main

import (
	"context"
	"log"

	"github.com/pokatomnik/tasker/cmd/tasker/config"
)

func main() {
	config := config.New()

	cmd, err := scaffold(config)
	if err != nil {
		log.Fatalf("Failed to start app: %s", err.Error())
	}

	ctx := context.Background()

	if err := cmd.ExecuteContext(ctx); err != nil {
		log.Fatalf("Finished with error: %s", err.Error())
	}
}
