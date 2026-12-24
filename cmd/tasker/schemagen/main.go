// Command schemagen generates the JSON Schema for the tasker YAML config
// from the structs in package config.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"reflect"

	"github.com/invopop/jsonschema"
	"github.com/pokatomnik/tasker/cmd/tasker/config"
	"github.com/pokatomnik/tasker/internal/entities/layout"
)

func main() {
	out := flag.String("out", "tasker.schema.json", "path of the schema file to write")
	flag.Parse()

	data, err := render()
	if err != nil {
		fmt.Fprintf(os.Stderr, "schemagen: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "schemagen: %v\n", err)
		os.Exit(1)
	}
}

func render() ([]byte, error) {
	schema, err := generate()
	if err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return nil, err
	}

	return append(data, '\n'), nil
}

func generate() (*jsonschema.Schema, error) {
	root, err := rootType()
	if err != nil {
		return nil, err
	}

	r := &jsonschema.Reflector{
		Anonymous:                  true,
		ExpandedStruct:             true,
		FieldNameTag:               "yaml",
		RequiredFromJSONSchemaTags: true,
		Mapper: func(t reflect.Type) *jsonschema.Schema {
			if t == reflect.TypeOf(layout.LayoutStrategy("")) {
				return &jsonschema.Schema{
					Type: "string",
					Enum: []any{string(layout.GoldenRatio), string(layout.MaxFit)},
				}
			}
			return nil
		},
	}

	schema := r.Reflect(reflect.New(root).Interface())
	schema.Title = "tasker config"

	return schema, nil
}

// rootType digs the YAML root struct out of the exported config.Config
// wrapper. The wrapper keeps it unexported, so it is reached through
// reflection: only the type is needed, not values.
func rootType() (reflect.Type, error) {
	wrapper := reflect.TypeOf(config.New()).Elem()
	field, ok := wrapper.FieldByName("config")
	if !ok || field.Type.Kind() != reflect.Pointer {
		return nil, errors.New("config.Config has no *config field")
	}

	return field.Type.Elem(), nil
}
