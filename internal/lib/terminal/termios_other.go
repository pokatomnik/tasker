//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package terminal

// Platforms without a non-blocking PTY use sys_other.go.
