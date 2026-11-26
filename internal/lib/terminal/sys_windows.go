//go:build windows

package terminal

import (
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

const ctrlCByte = 0x03

// readChunk is a piece of the child's output or a read error.
type readChunk struct {
	data []byte
	err  error
}

// ptyHandle emulates the PTY I/O contract with plain pipes on Windows, where
// ConPTY is not available through creack/pty. The child gets no terminal, so
// TTY-dependent behaviour (full-screen programs, colours, line editing)
// degrades, but output, input and process lifecycle keep working.
type ptyHandle struct {
	out *os.File
	in  *os.File
	pid int

	chunks chan readChunk
	done   chan struct{}

	closeOnce sync.Once

	// pending is the remainder of a chunk that did not fit into a Read
	// buffer. It is only touched by the single reader goroutine (pump).
	pending []byte
}

// startCommand starts cmd without a PTY: stdin/stdout/stderr are connected to
// pipes. The returned handle reads the combined output and writes input.
func startCommand(cmd *exec.Cmd, _, _ int) (*ptyHandle, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, err
	}

	cmd.Stdin = inR
	cmd.Stdout = outW
	cmd.Stderr = outW
	// A new process group is required for Ctrl+Break delivery via
	// GenerateConsoleCtrlEvent and keeps console Ctrl+C away from the child.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}

	if err := cmd.Start(); err != nil {
		_ = inR.Close()
		_ = inW.Close()
		_ = outR.Close()
		_ = outW.Close()
		return nil, err
	}

	// The child has inherited its own copies; close the parent ones so reads
	// see EOF when every process holding the write end exits.
	_ = inR.Close()
	_ = outW.Close()

	h := &ptyHandle{
		out:    outR,
		in:     inW,
		pid:    cmd.Process.Pid,
		chunks: make(chan readChunk),
		done:   make(chan struct{}),
	}
	go h.readLoop()

	return h, nil
}

// readLoop publishes pipe output as chunks so Read can honour stop.
func (h *ptyHandle) readLoop() {
	buf := make([]byte, 32*1024)
	for {
		n, err := h.out.Read(buf)
		if n > 0 {
			data := append([]byte(nil), buf[:n]...)
			select {
			case h.chunks <- readChunk{data: data}:
			case <-h.done:
				return
			}
		}
		if err != nil {
			select {
			case h.chunks <- readChunk{err: err}:
			case <-h.done:
			}
			return
		}
	}
}

func (h *ptyHandle) Read(p []byte, stop <-chan struct{}) (int, error) {
	for {
		if len(h.pending) > 0 {
			n := copy(p, h.pending)
			h.pending = h.pending[n:]
			return n, nil
		}

		select {
		case <-stop:
			return 0, io.EOF
		case chunk := <-h.chunks:
			if chunk.err != nil {
				return 0, chunk.err
			}
			if len(chunk.data) == 0 {
				continue
			}

			n := copy(p, chunk.data)
			if n < len(chunk.data) {
				h.pending = chunk.data[n:]
			}
			return n, nil
		}
	}
}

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

		n, err := h.in.Write(p[written:])
		written += n
		if err != nil {
			return written, err
		}
	}

	return written, nil
}

// tryInterrupt delivers Ctrl+C as a console break event. The child runs
// without a console line discipline, so writing the ETX byte to its stdin
// would be treated as ordinary input. It reports false when the event cannot
// be delivered, in which case the caller falls back to the input queue.
func (h *ptyHandle) tryInterrupt(p []byte) bool {
	if h.pid <= 0 || len(p) != 1 || p[0] != ctrlCByte {
		return false
	}

	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(h.pid)) == nil
}

func (h *ptyHandle) interrupt(p []byte, stop <-chan struct{}) error {
	if isStopped(stop) {
		return io.EOF
	}

	if h.tryInterrupt(p) {
		return nil
	}

	_, err := h.in.Write(p)
	return err
}

// setSize is a no-op: a child started without a PTY cannot be resized.
func (h *ptyHandle) setSize(_, _ int) error {
	return nil
}

func (h *ptyHandle) Close() error {
	h.closeOnce.Do(func() {
		close(h.done)
		// Closing out cancels an in-flight ReadFile (Go calls CancelIoEx for
		// pipes). A read that starts in the tiny window after cancellation but
		// before the handle is closed is not covered; this can only stall if a
		// detached descendant keeps stdout open without writing.
		_ = h.out.Close()
		_ = h.in.Close()
	})
	return nil
}

// killProcessGroup is a no-op on Windows: there are no Unix process groups.
func killProcessGroup(*os.Process) {}
