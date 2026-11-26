//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package terminal

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/creack/pty"
)

type ptyHandle struct {
	file *os.File
}

// startCommand starts cmd on a PTY and returns a handle for its I/O.
func startCommand(cmd *exec.Cmd, cols, rows int) (*ptyHandle, error) {
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Cols: uint16(cols),
		Rows: uint16(rows),
	})
	if err != nil {
		return nil, err
	}

	handle, err := newPTYHandle(ptmx)
	if err != nil {
		killProcessGroup(cmd.Process)
		_ = ptmx.Close()
		_ = cmd.Wait()
		return nil, fmt.Errorf("pty: %w", err)
	}

	return handle, nil
}

func newPTYHandle(f *os.File) (*ptyHandle, error) {
	return &ptyHandle{file: f}, nil
}

func (h *ptyHandle) Read(p []byte, stop <-chan struct{}) (int, error) {
	return h.file.Read(p)
}

func (h *ptyHandle) Write(p []byte, stop <-chan struct{}, urgent func() []byte) (int, error) {
	// Unsupported platforms have no non-blocking I/O.
	return h.file.Write(p)
}

func (h *ptyHandle) tryInterrupt([]byte) bool {
	return false
}

func (h *ptyHandle) interrupt(p []byte, _ <-chan struct{}) error {
	_, err := h.file.Write(p)
	return err
}

func (h *ptyHandle) setSize(cols, rows int) error {
	return pty.Setsize(h.file, &pty.Winsize{
		Cols: uint16(cols),
		Rows: uint16(rows),
	})
}

func (h *ptyHandle) Close() error {
	return h.file.Close()
}

func killProcessGroup(p *os.Process) {}
