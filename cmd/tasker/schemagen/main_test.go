package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCommittedSchemaIsUpToDate(t *testing.T) {
	want, err := render()
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	got, err := os.ReadFile(filepath.Join("..", "..", "..", "tasker.schema.json"))
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}

	if string(got) != string(want) {
		t.Fatal("tasker.schema.json is out of date; run `go generate ./...` to regenerate it")
	}
}
