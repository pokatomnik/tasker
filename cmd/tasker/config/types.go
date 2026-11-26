package config

import "github.com/pokatomnik/tasker/internal/entities/layout"

type (
	config struct {
		Tasks        []Task                `yaml:"tasks"`
		Layout       layout.LayoutStrategy `yaml:"layout"`
		PanelsPerTab int                   `yaml:"panelsPerTab"`
	}

	Config struct {
		cfgFn func() (*config, error)
	}

	Cmd struct {
		Command string   `yaml:"command"`
		Args    []string `yaml:"args"`
	}

	Task struct {
		Name string            `yaml:"name"`
		Cmd  Cmd               `yaml:"cmd"`
		Env  map[string]string `yaml:"env"`
	}
)
