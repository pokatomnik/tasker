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

# The tasks to run.
# Commands are executed directly, without a shell: use command + args.
tasks:
  - name: api
    cmd:
      command: go
      args: ["run", "./cmd/api"]
    env:
      LOG_LEVEL: debug

  - name: worker
    cmd:
      command: go
      args: ["run", "./cmd/worker"]
    env:
      QUEUE: redis

  - name: logs
    cmd:
      command: tail
      args: ["-f", "/var/log/app.log"]
```

### Config fields

| Field                 | Type             | Default        | Description                                                                                                                       |
| --------------------- | ---------------- | -------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `layout`              | string           | `golden_ratio` | Tiling strategy. `golden_ratio` uses the golden ratio for pleasant proportions. `max_fit` maximises the number of visible panels. |
| `panelsPerTab`        | int              | `1`            | Maximum panels shown per tab (clamped to 1–5).                                                                                    |
| `tasks`               | array            | —              | **Required.** List of tasks to run. Each task needs:                                                                              |
| `tasks[].name`        | string           | —              | Display name shown in the panel tab bar.                                                                                          |
| `tasks[].cmd`         | object           | —              | **Required.** Command definition (`command` + `args`).                                                                            |
| `tasks[].cmd.command` | string           | —              | Executable name or path. Not a command line; pass arguments via `args`.                                                           |
| `tasks[].cmd.args`    | array of strings | `[]`           | Arguments passed to the executable verbatim, one argv entry per item.                                                             |
| `tasks[].env`         | object           | `{}`           | Environment variables injected into the command.                                                                                  |

### Commands and shell

tasker does **not** invoke a shell. `cmd.command` is resolved as an
executable (the system `PATH` is honoured) and `cmd.args` is passed as
separate `argv` entries, so shell syntax — pipes, redirections, globbing,
`$VAR` expansion — is not interpreted. If you need shell features, invoke a
shell explicitly:

```yaml
tasks:
  - name: build
    cmd:
      command: sh
      args: ["-c", "go build ./... | tee build.log"]
```

On Windows use `cmd.exe` with `["/C", ...]` or PowerShell with
`["-NoProfile", "-Command", ...]` instead of `sh`.

### Minimal config

At minimum you need one task:

```yaml
tasks:
  - name: go-version
    cmd:
      command: go
      args: ["version"]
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

> **Note:** The config path is hardcoded to `~/.config/tasker/config.yaml`
> (`%USERPROFILE%\.config\tasker\config.yaml` on Windows). If the file is
> missing or contains no tasks, tasker exits with an error.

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
    task/task.go                  — Task (Name, Cmd{Command, Args}, Env)
    layout/layout_strategy.go     — LayoutStrategy type (golden_ratio / max_fit)
    runconfig/runconfig.go        — RunConfig (PanelsPerTab, LayoutStrategy)
    apperrors/                    — sentinel errors (e.g. ErrNoTasks)
  use_case/runner/runner.go       — orchestrates terminal.Terminals, adds tasks
  lib/terminal/                   — Bubble Tea TUI: layout, rendering, input, restart, tabs
```

The TUI layer (`internal/lib/terminal`) is built on
[charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) and
handles all the terminal rendering, tab-bar navigation, and panel tiling.

## Restarting a finished task

When the focused panel finishes, its header shows `(Active, Finished)`,
and the tab bar gains an extra shortcut to the left of
`Ctrl+C - Exit`:

```
r -> Restart   Ctrl+C - Exit
```

Press `r` (or `R`) to run exactly the same command with the same arguments
and environment again in that panel. The panel keeps its position and title.
While the panel is running, `r` is sent to the task as ordinary input.

A finished panel can be focused with a mouse click; the restart hint appears
only when the focused panel is finished.

## Platform support

| Platform            | Backend | Notes                                                                                                                                                                                                                                                                   |
| ------------------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Linux, macOS, \*BSD | PTY     | Full support: the task runs on a real pseudo-terminal, resize is propagated, and Ctrl+C is delivered as SIGINT.                                                                                                                                                         |
| Windows             | Pipes   | Degraded mode. There is no ConPTY: programs see redirected stdio, so TTY-only/full-screen tools may not render, resize is applied to the layout but not to the child, and Ctrl+C is delivered as a console break event (or as an ETX byte when no console is attached). |

Layout, output rendering, keyboard input, restart and exit handling work on
every supported platform. tasker never uses a platform shell by itself; see
[Commands and shell](#commands-and-shell).

## Requirements

- Go 1.27.3+
- Linux, macOS, or Windows (see [Platform support](#platform-support)).

## License

MIT — see [LICENSE](LICENSE).
