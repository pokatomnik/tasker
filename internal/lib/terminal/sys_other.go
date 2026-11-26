//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package terminal

import (
	"os"

	"github.com/creack/pty"
)

type ptyHandle struct {
	file *os.File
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

func (h *ptyHandle) interrupt(p []byte, stop <-chan struct{}) error {
	_, err := h.file.Write(p)
	return err
}

func setSize(f *os.File, cols, rows int) error {
	return pty.Setsize(f, &pty.Winsize{
		Cols: uint16(cols),
		Rows: uint16(rows),
	})
}

func killProcessGroup(p *os.Process) {}
