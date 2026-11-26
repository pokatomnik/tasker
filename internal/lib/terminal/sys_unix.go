//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package terminal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

const ptyPollTimeout = int(100 * time.Millisecond / time.Millisecond)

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

// ptyHandle is non-blocking PTY I/O. Thanks to poll, the read and
// write loops can be stopped via stop even if the child keeps the slave open.
type ptyHandle struct {
	fd   int
	file *os.File
}

func newPTYHandle(f *os.File) (*ptyHandle, error) {
	fd := int(f.Fd())
	if err := unix.SetNonblock(fd, true); err != nil {
		return nil, err
	}
	return &ptyHandle{fd: fd, file: f}, nil
}

func (h *ptyHandle) Read(p []byte, stop <-chan struct{}) (int, error) {
	for {
		if isStopped(stop) {
			return 0, io.EOF
		}

		n, err := unix.Read(h.fd, p)
		if n > 0 {
			return n, nil
		}
		if n == 0 && err == nil {
			// On macOS closing the slave can yield (0, nil).
			return 0, io.EOF
		}
		if err == nil {
			continue
		}
		if err == unix.EINTR {
			continue
		}
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EWOULDBLOCK) {
			if err := waitFD(h.fd, unix.POLLIN, stop); err != nil {
				return 0, err
			}
			continue
		}
		return 0, err
	}
}

// Write writes data, periodically checking urgent: this way Ctrl+C is delivered
// before the remainder of a large paste.
func (h *ptyHandle) Write(p []byte, stop <-chan struct{}, urgent func() []byte) (int, error) {
	written := 0
	for written < len(p) {
		if u := urgent(); len(u) > 0 {
			if err := h.interrupt(u, stop); err != nil {
				return written, err
			}
		}
		if isStopped(stop) {
			return written, io.EOF
		}

		n, err := unix.Write(h.fd, p[written:])
		if n > 0 {
			written += n
		}
		if err == nil {
			continue
		}
		if err == unix.EINTR {
			continue
		}
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EWOULDBLOCK) {
			if err := waitFD(h.fd, unix.POLLOUT, stop); err != nil {
				return written, err
			}
			continue
		}
		return written, err
	}

	return written, nil
}

// tryInterrupt reports whether Ctrl+C can be delivered out of band. Unix
// delivers it by writing to the PTY, so the input queue is used instead.
func (h *ptyHandle) tryInterrupt([]byte) bool {
	return false
}

// interrupt tries to deliver the control sequence (Ctrl+C) as early as
// possible. If the PTY buffer is full but ISIG is enabled, send SIGINT
// to the foreground group directly.
func (h *ptyHandle) interrupt(p []byte, stop <-chan struct{}) error {
	for {
		if isStopped(stop) {
			return io.EOF
		}

		n, err := unix.Write(h.fd, p)
		if err == nil && n == len(p) {
			return nil
		}
		if n > 0 && err == nil {
			return nil
		}
		if err == unix.EINTR {
			continue
		}
		if err != nil && !errors.Is(err, unix.EAGAIN) && !errors.Is(err, unix.EWOULDBLOCK) {
			return err
		}

		// On every retry, re-check whether SIGINT can be sent: the application
		// may have re-enabled ISIG while the PTY buffer was full.
		if canSignal(h.fd, p) {
			if pgrp, err := unix.IoctlGetInt(h.fd, unix.TIOCGPGRP); err == nil && pgrp > 1 {
				if err := syscall.Kill(-pgrp, syscall.SIGINT); err == nil {
					return nil
				}
			}
		}

		if err := waitFD(h.fd, unix.POLLOUT, stop); err != nil {
			return err
		}
	}
}

func canSignal(fd int, p []byte) bool {
	if termiosGetReq == 0 || len(p) != 1 {
		return false
	}

	termios, err := unix.IoctlGetTermios(fd, termiosGetReq)
	if err != nil || termios.Lflag&unix.ISIG == 0 {
		return false
	}

	return termios.Cc[unix.VINTR] == p[0]
}

func waitFD(fd int, events int16, stop <-chan struct{}) error {
	if isStopped(stop) {
		return io.EOF
	}

	_, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: events}}, ptyPollTimeout)
	if err == unix.EINTR {
		return nil
	}
	return err
}

// setSize changes the PTY size via SyscallConn without switching the file
// to blocking mode by calling File.Fd().
func (h *ptyHandle) setSize(cols, rows int) error {
	f := h.file
	conn, err := f.SyscallConn()
	if err != nil {
		return err
	}

	var ioctlErr error
	if err := conn.Control(func(fd uintptr) {
		ioctlErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{
			Col: uint16(cols),
			Row: uint16(rows),
		})
	}); err != nil {
		return err
	}

	return ioctlErr
}

// Close closes the PTY master.
func (h *ptyHandle) Close() error {
	return h.file.Close()
}

// killProcessGroup kills the processes remaining in the terminal's group.
func killProcessGroup(p *os.Process) {
	if p == nil {
		return
	}
	_ = syscall.Kill(-p.Pid, syscall.SIGKILL)
}
