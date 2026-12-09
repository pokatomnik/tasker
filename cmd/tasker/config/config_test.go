package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pokatomnik/tasker/internal/entities/apperrors"
)

func writeConfig(t *testing.T, source string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestInitLoadsTaskEnv(t *testing.T) {
	path := writeConfig(t, `
tasks:
  - name: api
    cmd:
      command: sh
      args: ["-c", "true"]
    env:
      TOP_K: 10
      USERS_JSON: '[{"id":"user"}]'
`)

	cfg := New()
	if err := cfg.Init(path); err != nil {
		t.Fatalf("Init: %v", err)
	}

	tasks, err := cfg.GetTasks()
	if err != nil {
		t.Fatalf("GetTasks: %v", err)
	}

	want := map[string]string{
		"TOP_K":      "10",
		"USERS_JSON": `[{"id":"user"}]`,
	}
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
	for key, value := range want {
		if got := tasks[0].Env[key]; got != value {
			t.Errorf("env[%q] = %q, want %q", key, got, value)
		}
	}
}

func TestInitRejectsUnknownFields(t *testing.T) {
	path := writeConfig(t, `
tasks:
  - name: api
    cmd:
      command: sh
      env:
        TOP_K: 10
`)

	err := New().Init(path)
	if err == nil {
		t.Fatal("Init returned nil, want unknown field error")
	}
	if !strings.Contains(err.Error(), "field env not found") {
		t.Fatalf("Init error = %v, want mention of unknown env field", err)
	}
}

func TestInitReturnsParseError(t *testing.T) {
	path := writeConfig(t, `
tasks:
  - name: api
    cmd:
      command: sh
    env:
      USERS_JSON: [{"id":"user"}]
`)

	cfg := New()
	err := cfg.Init(path)
	if err == nil {
		t.Fatal("Init returned nil, want parse error")
	}
	if _, err := cfg.GetTasks(); !strings.Contains(err.Error(), apperrors.ErrConfigNotInitialized.Error()) {
		t.Fatalf("GetTasks error = %v, want ErrConfigNotInitialized", err)
	}
}
