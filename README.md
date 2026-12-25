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

Build tasks are defined in [`Taskfile.yml`](Taskfile.yml) and use
[Task](https://taskfile.dev/). Run `task --list` to see everything available.

```bash
# Build
task build

# Run (discovers .tasker, else ~/.config/tasker/config.yaml)
./bin/tasker

# Or install to ~/go/bin
task install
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

tasker resolves the YAML config path in this order:

1. The path passed with `-p` / `--profile`.
2. A `.tasker` file in the current directory or the nearest parent directory
   that contains one. tasker walks up from the current working directory to
   the filesystem root and uses the first `.tasker` file it finds (a directory
   named `.tasker` is ignored).
3. `~/.config/tasker/config.yaml` (on Windows:
   `%USERPROFILE%\.config\tasker\config.yaml`).

Because the search walks up the directory tree, a project can keep its own
`.tasker` file at the repository root and tasker will find it no matter which
subdirectory it is started from. The global config is only used when no
`.tasker` exists in the current directory or any of its parents. A `.tasker`
file and the global config use the same YAML format.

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
| `tasks[].name`        | string           | —              | Display name shown in the panel header.                                                                                           |
| `tasks[].cmd`         | object           | —              | **Required.** Command definition (`command` + `args`).                                                                            |
| `tasks[].cmd.command` | string           | —              | Executable name or path. Not a command line; pass arguments via `args`.                                                           |
| `tasks[].cmd.args`    | array of strings | `[]`           | Arguments passed to the executable verbatim, one argv entry per item.                                                             |
| `tasks[].env`         | object           | `{}`           | Extra environment variables, merged into the inherited environment (same-named variables are overridden).                         |

### Editor autocompletion

The repository ships `tasker.schema.json` — a JSON Schema generated from the
config structs. Point your editor's YAML language server at it to get
autocompletion and validation.

Editors that use the Red Hat `yaml-language-server` (VS Code with the YAML
extension, Zed, Neovim's `yamlls`, Helix, …) recognise an in-file modeline
comment:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/pokatomnik/tasker/dungeon-master/tasker.schema.json
tasks:
  - name: api
    cmd:
      command: go
      args: ["run", "./cmd/api"]
```

Other editors can map the schema to the config file in their settings instead
(e.g. `yaml.schemas` in VS Code/Zed, or _JSON Schema Mappings_ in JetBrains
IDEs). The modeline above works in a `.tasker` file as well. A `$schema:` key
in the config body is not an option: tasker rejects unknown fields, and the
schema itself sets `additionalProperties: false`.

The schema is derived from the Go types in `cmd/tasker/config/types.go`
(including struct tags and the `LayoutStrategy` constants). Regenerate it with
`go generate ./...` or `task schema` after changing those types; the generator
is declared as a module tool and can also be run directly via
`go tool schemagen -out tasker.schema.json`.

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

| Flag              | Description                                                                                                                                               |
| ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `-p`, `--profile` | Path to the config file. Defaults to the nearest `.tasker` found by walking up from the current directory, or `~/.config/tasker/config.yaml` if none exists. |
| `--help`          | Show help and exit.                                                                                                                                       |

If the config file is missing or contains no tasks, tasker exits with an
error.

## Controls

| Input                             | Action                                                                                                                 |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Mouse click on the tab bar        | Switch tab.                                                                                                            |
| Mouse wheel over the tab bar      | Scroll the tab list.                                                                                                   |
| Mouse wheel over the focused pane | Scroll the pane output history. The wheel over any other pane is ignored.                                              |
| Mouse click on a pane             | Focus that pane (finished panes too); when the window is too small to show every pane, a click cycles the visible one. |
| Keyboard                          | Sent to the focused running task.                                                                                      |
| `Ctrl+PageUp` / `Ctrl+PageDown`   | Scroll the focused pane by a page, for running and finished panes.                                                     |
| `PageUp` / `PageDown`             | Scroll the focused finished pane by a page.                                                                            |
| `r` / `R`                         | Restart the focused finished panel.                                                                                    |
| `Ctrl+C`                          | Forwarded to the focused running task; once no tasks are running, exits tasker.                                        |
| `Ctrl+Q`                          | Open quit confirmation, regardless of which tasks are running or finished.                                             |

## Quitting

Press `Ctrl+Q` to open a confirmation dialog over the terminals. `Cancel` is
selected initially; use `Left` / `Right` to choose between `Cancel` and the
primary `Quit` button, then press `Enter`. The buttons can also be clicked.
`Cancel` or `Esc` closes the dialog and returns input to the focused task.
Confirming `Quit` stops all running tasks and exits tasker.

While the dialog is open, keyboard and mouse input do not reach the panes or
tabs, but task output continues to update. Plain `q` remains ordinary task
input.

## Scrolling output

Every pane keeps its own output history (scrollback). Only the focused pane
reacts to scrolling: one mouse wheel notch scrolls three lines, and
`Ctrl+PageUp` / `Ctrl+PageDown` scroll by almost a full page. A finished pane
can be scrolled the same way; because it receives no input, plain
`PageUp` / `PageDown` work there as well.

A running pane receives `PageUp` / `PageDown` as ordinary input, so `Ctrl` is
required to scroll it instead of stealing keys from the task. Typing anything
returns the view to the live output. Full-screen applications use the
terminal's alternate screen, which has no scrollback, so scrolling does
nothing while they are active.

Restarting a finished pane with `r` / `R` starts a fresh terminal: its
scrollback and scroll position are discarded.

## Build tasks

| Task                | Description                                            |
| ------------------- | ------------------------------------------------------ |
| `task` / `task all` | Same as `task build` (default).                        |
| `task build`        | Compile the binary to `bin/tasker`.                    |
| `task run`          | Run directly from source without building.             |
| `task install`      | Install to `~/go/bin/tasker` (override with `PREFIX`). |
| `task uninstall`    | Remove the installed binary.                           |
| `task test`         | Run the test suite.                                    |
| `task test-race`    | Run tests with the race detector (needs cgo).          |
| `task fmt`          | Format Go sources.                                     |
| `task vet`          | Run `go vet`.                                          |
| `task lint`         | Run golangci-lint.                                     |
| `task schema`       | Regenerate `tasker.schema.json` from the config types. |
| `task tidy`         | Tidy `go.mod` / `go.sum`.                              |
| `task check`        | fmt + vet + lint + test.                               |
| `task clean`        | Remove `bin/` and Go build cache.                      |
| `task version`      | Print the version derived from git.                    |
| `task help`         | Show all tasks (same as `task --list`).                |

### Overriding defaults

```bash
# Custom Go binary
task build GO=/opt/go/bin/go

# Custom install prefix
task install PREFIX=/usr/local

# Custom ldflags (e.g. embed version)
task build LDFLAGS="-X main.version=1.2.3"
```

The same values can be supplied through the environment, e.g.
`GO=/opt/go/bin/go task build`.

## Architecture (brief)

```
cmd/tasker/
  main.go          — entrypoint: builds config and the root command, executes it
  scaffold.go      — wires config → runner → root cobra command
  config/
    config.go      — YAML parsing and constructor (New, parseConfig)
    methods.go     — Init(path) and config getters (GetTasks, GetPanelsPerTab, …)
    types.go       — schema types: config, task, cmd, env
  schemagen/       — JSON Schema generator for tasker.schema.json

internal/
  controllers/root/controller.go  — cobra root command: resolves the config path
                                    (-p/--profile), loads tasks, runs them
  entities/
    task/task.go                  — Task (Name, Cmd{Command, Args}, Env)
    layout/layout_strategy.go     — LayoutStrategy type (golden_ratio / max_fit)
    runconfig/runconfig.go        — RunConfig (PanelsPerTab, LayoutStrategy)
    apperrors/                    — sentinel errors (e.g. ErrNoTasks)
  lib/paths/config_path.go        — config discovery: nearest `.tasker` walking up, else default path
  lib/terminal/                   — Bubble Tea TUI: layout, rendering, input, scrolling, restart,
                                    quit dialog, tabs (sys_unix.go / sys_windows.go: platform backends)
  use_case/runner/runner.go       — orchestrates terminal.Terminals, adds tasks
```

The TUI layer (`internal/lib/terminal`) is built on
[charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) and
handles all the terminal rendering, tab-bar navigation, panel tiling, input
routing and scrollback.

## Restarting a finished task

When the focused panel finishes, its header shows `(Active, Finished)`,
and the tab bar gains an extra shortcut to the left of the exit shortcuts:

```
r -> Restart   Ctrl+C - Exit   Ctrl+Q - Quit
```

Press `r` (or `R`) to run exactly the same command with the same arguments
and environment again in that panel. The panel keeps its position and title,
and it starts with a clean screen. While the panel is running, `r` is sent to
the task as ordinary input.

A finished panel can be focused with a mouse click; the restart hint appears
only when the focused panel is finished.

## Platform support

| Platform            | Backend | Notes                                                                                                                                                                                                                                                                                                                                                                                                            |
| ------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Linux, macOS, \*BSD | PTY     | Full support: the task runs on a real pseudo-terminal, resize is propagated, Ctrl+C is delivered as SIGINT, and processes left in the task's process group are killed on completion.                                                                                                                                                                                                                             |
| Windows             | Pipes   | Degraded mode: there is no ConPTY, so programs see redirected stdio — TTY-only/full-screen tools may not render, resize is applied to the layout but not to the child, and Ctrl+C is delivered as a console break event (or as an ETX byte when no console is attached). The task runs in a Job Object, so its process tree is terminated on completion (best effort if the environment forbids the assignment). |

Layout, output rendering, keyboard input, scrollback, restart and exit
handling work on every supported platform. tasker never uses a platform shell
by itself; see [Commands and shell](#commands-and-shell).

## Requirements

- Go 1.27.3+
- Linux, macOS, \*BSD, or Windows (see [Platform support](#platform-support)).

## License

MIT — see [LICENSE](LICENSE).
