# tasker

> Terminal multi-panel task runner — run multiple CLI services side-by-side in a tiled layout.

[![MIT License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.27.3-00ADD8.svg)](go.mod)

---

## What is it?

**tasker** reads a simple YAML config and launches every defined task as a
live terminal panel inside a single window. Panels are automatically tiled
using a layout strategy you choose (golden ratio or max-fit). Think of it as
a lightweight, config-driven alternative to manually splitting your terminal
tmux-style — but entirely self-contained in one binary.

Typical use cases:

- Run a backend server, a frontend dev server, a database log tailer, and a
  background worker — all visible at once.
- Monitor multiple microservices during local development.
- Keep an eye on long-running processes (queues, cron-like jobs) without
  switching tabs.

## Quick start

```bash
# Build
make build

# Run (looks for ~/.config/tasker/config.yaml)
./bin/tasker

# Or install to ~/go/bin
make install
tasker
```

### Install with `go install`

You can also install tasker directly from the repository without cloning.
Note: the `main` package lives in `cmd/tasker`, so the full import path is
required:

```bash
go install github.com/pokatomnik/tasker/cmd/tasker@latest
```

This places the `tasker` binary in `$GOPATH/bin` (typically `~/go/bin`).
Make sure that directory is in your `PATH`:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
```

Then run it:

```bash
tasker
```

> **Tip:** Pin a specific version with `@v1.2.3` instead of `@latest`.

## Configuration

tasker looks for a YAML config at:

```
~/.config/tasker/config.yaml
```

### Example config

```yaml
# Layout strategy: "golden_ratio" (default) or "max_fit"
layout: golden_ratio

# How many panels per tab (1–5, default 1)
panelsPerTab: 3

# The tasks to run
tasks:
  - name: api
    cmd: go run ./cmd/api
    env:
      LOG_LEVEL: debug

  - name: worker
    cmd: go run ./cmd/worker
    env:
      QUEUE: redis

  - name: logs
    cmd: tail -f /var/log/app.log
```

### Config fields

| Field          | Type   | Default        | Description                                                                                                                       |
| -------------- | ------ | -------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `layout`       | string | `golden_ratio` | Tiling strategy. `golden_ratio` uses the golden ratio for pleasant proportions. `max_fit` maximises the number of visible panels. |
| `panelsPerTab` | int    | `1`            | Maximum panels shown per tab (clamped to 1–5).                                                                                    |
| `tasks`        | array  | —              | **Required.** List of tasks to run. Each task needs:                                                                              |
| `tasks[].name` | string | —              | Display name shown in the panel tab bar.                                                                                          |
| `tasks[].cmd`  | string | —              | Shell command to execute.                                                                                                         |
| `tasks[].env`  | object | `{}`           | Environment variables injected into the command.                                                                                  |

### Minimal config

At minimum you need one task:

```yaml
tasks:
  - name: hello
    cmd: echo "hello world"
```

## CLI usage

```
tasker [FLAGS]
```

The root command reads the config, starts all tasks, and opens the TUI.
There are no subcommands yet — the runner is the primary (and only) command.

### Flags

| Flag     | Description         |
| -------- | ------------------- |
| `--help` | Show help and exit. |

> **Note:** The config path is hardcoded to `~/.config/tasker/config.yaml`.
> If the file is missing or contains no tasks, tasker exits with an error.

## Build targets

| Target           | Description                                            |
| ---------------- | ------------------------------------------------------ |
| `make build`     | Compile the binary to `bin/tasker` (default).          |
| `make run`       | Run directly from source without building.             |
| `make install`   | Install to `~/go/bin/tasker` (override with `PREFIX`). |
| `make uninstall` | Remove the installed binary.                           |
| `make test`      | Run the test suite.                                    |
| `make test-race` | Run tests with the race detector.                      |
| `make lint`      | Run golangci-lint.                                     |
| `make check`     | fmt + vet + lint + test.                               |
| `make clean`     | Remove `bin/` and Go build cache.                      |
| `make help`      | Show all targets.                                      |

### Overriding defaults

```bash
# Custom Go binary
make GO=/opt/go/bin/go

# Custom install prefix
make install PREFIX=/usr/local

# Custom ldflags (e.g. embed version)
make LDFLAGS="-X main.version=1.2.3"
```

## Architecture (brief)

```
cmd/tasker/
  main.go          — entrypoint, resolves config path, calls scaffold
  scaffold.go      — wires config → runner → root cobra command
  config/
    config.go      — YAML parsing, lazy-loaded via sync.OnceValues
    methods.go     — config getters (GetTasks, GetPanelsPerTab, …)

internal/
  controllers/root/controller.go  — cobra root command definition
  entities/
    task/task.go                  — Task struct (Name, Cmd, Env)
    layout/layout_strategy.go     — LayoutStrategy type (golden_ratio / max_fit)
    runconfig/runconfig.go        — RunConfig (PanelsPerTab, LayoutStrategy)
    apperrors/                    — sentinel errors (e.g. ErrNoTasks)
  use_case/runner/runner.go       — orchestrates terminal.TermUI, adds tasks
  lib/terminal/                   — Bubble Tea TUI: layout, rendering, input, tabs
```

The TUI layer (`internal/lib/terminal`) is built on
[charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) and
handles all the terminal rendering, tab-bar navigation, and panel tiling.

## Requirements

- Go 1.27.3+
- Linux or macOS (the `termios_*` and `sys_unix` files indicate Unix-only
  terminal handling; Windows is not supported).

## License

MIT — see [LICENSE](LICENSE).
