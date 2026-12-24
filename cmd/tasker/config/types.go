package config

import (
	"github.com/pokatomnik/tasker/internal/entities/layout"
)

//go:generate go tool schemagen -out ../../../tasker.schema.json

type (
	config struct {
		Tasks        []Task                `yaml:"tasks" jsonschema:"required,minItems=1"`
		Layout       layout.LayoutStrategy `yaml:"layout" jsonschema:"default=golden_ratio"`
		PanelsPerTab int                   `yaml:"panelsPerTab" jsonschema:"minimum=1,maximum=5,default=1"`
	}

	Config struct {
		config *config
	}

	Cmd struct {
		Command string            `yaml:"command" jsonschema:"required"`
		Args    []string          `yaml:"args"`
		Env     map[string]string `yaml:"env"`
	}

	Task struct {
		Name string `yaml:"name" jsonschema:"required"`
		Cmd  Cmd    `yaml:"cmd" jsonschema:"required"`
	}
)
