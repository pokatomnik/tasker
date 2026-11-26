package config

import (
	"os"

	"github.com/pokatomnik/tasker/internal/entities/apperrors"
	"github.com/pokatomnik/tasker/internal/entities/layout"
	"go.yaml.in/yaml/v4"
)

type Config struct {
	Tasks        []Task                `yaml:"tasks"`
	Layout       layout.LayoutStrategy `yaml:"layout"`
	PanelsPerTab int                   `yaml:"panelsPerTab"`
}

type Task struct {
	Name string            `yaml:"name"`
	Cmd  string            `yaml:"cmd"`
	Env  map[string]string `yaml:"env"`
}

func ParseConfig(source string) (*Config, error) {
	config := &Config{}

	err := yaml.Unmarshal([]byte(source), &config)
	if err != nil {
		return nil, err
	}

	if len(config.Tasks) == 0 {
		return nil, apperrors.ErrNoTasks
	}

	return config, nil
}

func ReadConfig(path string) (*Config, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return ParseConfig(string(contents))
}
