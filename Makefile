# Makefile for tasker — terminal multi-panel task runner
#
# References consulted (makefile-generator skill):
#   docs/patterns-guide.md   (Pattern 5: Go Project)
#   docs/security-guide.md   (quoting, no hardcoded credentials)
#
# Override anything on the command line, e.g.:
#   make GO=/opt/go/bin/go PREFIX=/opt/local
#   make LDFLAGS="-X main.version=1.2.3"

SHELL := bash
.ONESHELL:
.SHELLFLAGS := -eu -o pipefail -c
.DELETE_ON_ERROR:
.SUFFIXES:
MAKEFLAGS += --warn-undefined-variables
MAKEFLAGS += --no-builtin-rules

# --- Project -----------------------------------------------------------------

PROJECT := tasker
CMD := ./cmd/tasker
BUILDDIR := bin
TARGET := $(BUILDDIR)/$(PROJECT)

# --- Toolchain (user-overridable) --------------------------------------------

GO ?= go
GOFLAGS ?=

# --- Binary requirements -----------------------------------------------------

# CGO is forbidden: every command run through this Makefile produces static,
# dependency-free binaries. Command-line overrides (make CGO_ENABLED=1) are
# possible but are never needed for release artifacts.
export CGO_ENABLED := 0

# Size optimizations applied to build and install artifacts:
#   -trimpath        strip local filesystem paths from the binary
#   -buildvcs=false  omit VCS metadata
#   -s -w            strip the symbol table and DWARF debug info
BUILD_FLAGS ?= -trimpath -buildvcs=false
STRIP_FLAGS ?= -s -w

# Extra user-supplied linker flags, appended after STRIP_FLAGS
LDFLAGS ?=

# := is required here: GNU make predefines LINT=lint as a builtin variable,
# which would make "LINT ?=" a no-op. Command-line overrides still win.
LINT := golangci-lint

# --- Installation (user-overridable) -----------------------------------------

# Default install root: ~/go, so the binary lands in ~/go/bin (GOPATH/bin).
# Override with e.g. make install PREFIX=/usr/local or INSTALLBIN=/some/bin
PREFIX ?= $(HOME)/go
DESTDIR ?=
INSTALLBIN ?= $(PREFIX)/bin

# --- Sources -----------------------------------------------------------------

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
SOURCES := $(shell find . -name '*.go' -not -path './vendor/*' -not -path './$(BUILDDIR)/*')
# go.sum is optional for modules without external dependencies
GO_SUM := $(wildcard go.sum)

.PHONY: all build run install uninstall test test-race fmt vet lint tidy check clean help version

all: build ## Build the CLI binary (default)

build: $(TARGET) ## Build the CLI binary from ./cmd/tasker

$(TARGET): $(SOURCES) go.mod $(GO_SUM) | $(BUILDDIR)
	$(GO) build $(BUILD_FLAGS) $(GOFLAGS) -ldflags "$(STRIP_FLAGS) $(LDFLAGS)" -o $@ $(CMD)

$(BUILDDIR):
	@mkdir -p $@

run: ## Run the CLI from source
	$(GO) run $(GOFLAGS) $(CMD)

# Installs the artifact produced by $(TARGET), so the installed binary is
# guaranteed to be CGO-free and size-optimized.
install: $(TARGET) ## Install the binary into PREFIX/bin
	install -d "$(DESTDIR)$(INSTALLBIN)" || exit 1
	install -m 755 "$(TARGET)" "$(DESTDIR)$(INSTALLBIN)/$(PROJECT)" || exit 1

uninstall: ## Remove the installed binary
	$(RM) "$(DESTDIR)$(INSTALLBIN)/$(PROJECT)"

test: ## Run the test suite
	$(GO) test $(GOFLAGS) ./...

test-race: ## Run the test suite with the race detector (needs cgo)
	CGO_ENABLED=1 $(GO) test $(GOFLAGS) -race ./...

fmt: ## Format Go sources
	$(GO) fmt ./...

vet: ## Run go vet
	$(GO) vet $(GOFLAGS) ./...

lint: ## Run golangci-lint
	command -v $(LINT) >/dev/null 2>&1 || { echo "$(LINT) not found in PATH" >&2; exit 1; }
	$(LINT) run

tidy: ## Tidy go.mod/go.sum
	$(GO) mod tidy

check: fmt vet lint test ## Format, vet, lint and test

clean: ## Remove build artifacts
	$(RM) -r "$(BUILDDIR)"
	$(GO) clean

version: ## Print the derived version
	@printf '%s\n' '$(VERSION)'

help: ## Show this help
	@printf '%s\n\n' '$(PROJECT) $(VERSION)'; printf '%s\n' 'Usage: make <target>' ''; awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
