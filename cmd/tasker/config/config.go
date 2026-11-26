package config

import (
	"os"
	"sync"

	"github.com/pokatomnik/tasker/internal/entities/apperrors"
	"go.yaml.in/yaml/v4"
)

func parseConfig(source string) (*config, error) {
	config := &config{}

	err := yaml.Unmarshal([]byte(source), &config)
	if err != nil {
		return nil, err
	}

	if len(config.Tasks) == 0 {
		return nil, apperrors.ErrNoTasks
	}

	return config, nil
}

func ReadConfig(path string) *Config {
	return &Config{
		cfgFn: sync.OnceValues(func() (*config, error) {
			contents, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}

			return parseConfig(string(contents))
		}),
	}
}
