package config

import (
	"strings"

	"github.com/pokatomnik/tasker/internal/entities/apperrors"
	"go.yaml.in/yaml/v4"
)

func parseConfig(source string) (*config, error) {
	config := &config{}

	decoder := yaml.NewDecoder(strings.NewReader(source))
	decoder.KnownFields(true)

	err := decoder.Decode(config)
	if err != nil {
		return nil, err
	}

	if len(config.Tasks) == 0 {
		return nil, apperrors.ErrNoTasks
	}

	return config, nil
}

func New() *Config {
	return &Config{}
}
