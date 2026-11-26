package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
)

const (
	defaultWidth  = 80
	defaultHeight = 24
)

// Terminal is a single terminal. The command is started on a platform-specific
// backend (a PTY on Unix, plain pipes on Windows) and its output is parsed by a
// virtual emulator so it can be drawn inside the rectangle allocated to the
// terminal.
type Terminal struct {
	title   string
	command string
	args    []string
	env     map[string]string

	mu      sync.Mutex
	width   int
	height  int
	handle  *ptyHandle
	input   *inputQueue
	running bool

	screen *vt.SafeEmulator
	doneCh chan struct{}

	// emuMu makes the cursor snapshot (position + visibility) consistent with
	// writing output to the emulator. SafeEmulator protects individual calls
	// but not the pair of them.
	emuMu sync.Mutex

	inputPipeOnce sync.Once
}

// NewTerminal creates a terminal for command with the given title and args.
// The title is shown in the pane header together with the status labels.
// command is executed directly, without a shell; args are passed verbatim.
// env extends the parent process environment: same-named variables are
// overridden, new ones are added, and the rest are inherited. nil may be passed.
func NewTerminal(title, command string, args []string, env map[string]string) *Terminal {
	var copied map[string]string
	if len(env) > 0 {
		copied = make(map[string]string, len(env))
		maps.Copy(copied, env)
	}

	return &Terminal{
		title:   title,
		command: command,
		args:    slices.Clone(args),
		env:     copied,
		width:   defaultWidth,
		height:  defaultHeight,
		screen:  vt.NewSafeEmulator(defaultWidth, defaultHeight),
		doneCh:  make(chan struct{}),
	}
}

// terminalTitle returns the title shown in the pane header.
func (t *Terminal) terminalTitle() string {
	return t.title
}

// restart returns a fresh terminal for the same command, arguments and
// environment. The new terminal has its own emulator and done channel.
func (t *Terminal) restart() session {
	return NewTerminal(t.title, t.command, t.args, t.env)
}

// run starts the configured command inside the terminal and returns an error.
// rd and wr are streams similar to stdin/stdout; wr receives all output.
// The terminal runs only within its allotted rectangle and cannot go beyond its bounds.
//
// The command is executed directly with its arguments (no shell), so shell
// metacharacters are not interpreted.
// stdout and stderr are merged, so all output arrives in wr.
// If rd is nil, input can be sent via Write.
// If rd implements io.Closer, Run closes it on completion to
// unblock reading; to retain ownership, pass io.NopCloser.
func (t *Terminal) run(ctx context.Context, rd io.Reader, wr io.Writer) (code int, err error) {
	t.mu.Lock()
	if t.running {
		t.mu.Unlock()
		return -1, errors.New("terminal: already running")
	}
	t.running = true
	width, height := clampSize(t.width), clampSize(t.height)
	t.mu.Unlock()

	defer close(t.doneCh)

	if closer, ok := rd.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}

	cmd := exec.CommandContext(ctx, t.command, t.args...)
	cmd.Env = buildEnv(t.env)

	handle, err := startCommand(cmd, width, height)
	if err != nil {
		return -1, fmt.Errorf("terminal: start %q: %w", strings.Join(cmd.Args, " "), err)
	}

	// Input and emulator responses go through a single queue and a single writer.
	// Reads honour stop so shutdown does not depend on the child closing its
	// side of the PTY/pipe.
	writeStop := make(chan struct{})
	readStop := make(chan struct{})
	input := newInputQueue()

	// The emulator may respond to terminal queries (DA, DSR, etc.).
	// Without reading InputPipe, its Write blocks.
	responsesDone := make(chan struct{})
	go func() {
		defer close(responsesDone)
		t.forwardResponses(input)
	}()

	t.mu.Lock()
	t.input = input
	t.handle = handle
	// Apply the current size: a Resize could have happened while starting.
	t.resizeLocked(t.width, t.height)
	t.mu.Unlock()

	inputDone := make(chan struct{})
	go func() {
		defer close(inputDone)
		t.writeInput(handle, input, writeStop)
	}()

	if rd != nil {
		go t.readInput(rd, input, writeStop)
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		t.pump(handle, wr, readStop)
	}()

	waitErr := cmd.Wait()

	// Terminate the session's background processes (Unix) to free the slave PTY.
	killProcessGroup(cmd.Process)

	// Stop receiving input and detach the emulator from InputPipe before
	// waiting for pump: otherwise a full response pipe may block it.
	t.mu.Lock()
	t.input = nil
	t.mu.Unlock()
	input.close()
	t.closeInputPipe()
	close(writeStop)

	// First let pump finish reading the remaining output, and only then
	// stop reading.
	select {
	case <-readDone:
	case <-time.After(250 * time.Millisecond):
	}
	close(readStop)
	select {
	case <-readDone:
	case <-time.After(250 * time.Millisecond):
	}

	select {
	case <-inputDone:
	case <-time.After(250 * time.Millisecond):
	}
	_ = handle.Close()
	select {
	case <-responsesDone:
	case <-time.After(250 * time.Millisecond):
	}

	if ps := cmd.ProcessState; ps != nil {
		code = ps.ExitCode()
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return code, ctxErr
	}

	var exitErr *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exitErr) {
		return code, waitErr
	}

	return code, nil
}

// forwardResponses moves emulator responses (e.g. to a cursor position query)
// into the PTY input queue. On overflow the response is dropped, but
// reading continues so the emulator is not blocked.
func (t *Terminal) forwardResponses(input *inputQueue) {
	buf := make([]byte, 1024)
	for {
		n, err := t.screen.Read(buf)
		if n > 0 {
			switch input.push(append([]byte(nil), buf[:n]...)) {
			case queueClosed:
				return
			case queueFull:
				// The response is lost, but InputPipe keeps being drained.
			}
		}
		if err != nil {
			return
		}
	}
}

// readInput reads rd and puts the data into the input queue, waiting for space
// if the queue is full.
func (t *Terminal) readInput(rd io.Reader, input *inputQueue, stop <-chan struct{}) {
	buf := make([]byte, 4096)
	for {
		n, err := rd.Read(buf)
		if n > 0 {
			if !input.pushWait(append([]byte(nil), buf[:n]...), stop) {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// writeInput sequentially writes accumulated input to the PTY.
func (t *Terminal) writeInput(handle *ptyHandle, input *inputQueue, stop <-chan struct{}) {
	for {
		data, urgent, ok := input.pop()
		if !ok {
			return
		}

		var err error
		if urgent {
			err = handle.interrupt(data, stop)
		} else {
			_, err = handle.Write(data, stop, input.takeUrgent)
		}
		if err != nil {
			input.close()
			t.closeInputPipe()
			return
		}
	}
}

// pump reads PTY output, feeds it into the screen emulator, and passes it to wr.
func (t *Terminal) pump(handle *ptyHandle, wr io.Writer, stop <-chan struct{}) {
	buf := make([]byte, 32*1024)
	for {
		n, err := handle.Read(buf, stop)
		if n > 0 {
			t.emuMu.Lock()
			_, _ = t.screen.Write(buf[:n])
			t.emuMu.Unlock()
			if wr != nil {
				_, _ = wr.Write(buf[:n])
			}
		}
		if err != nil {
			return
		}
	}
}

// closeInputPipe closes the emulator's InputPipe so forwardResponses
// finishes. We don't use screen.Close(): it races with Emulator.Read.
func (t *Terminal) closeInputPipe() {
	t.inputPipeOnce.Do(func() {
		if closer, ok := t.screen.InputPipe().(io.Closer); ok {
			_ = closer.Close()
		}
	})
}

const maxInputQueueBytes = 4 << 20 // 4 MiB

type queueResult int

const (
	queueOK queueResult = iota
	queueFull
	queueClosed
)

// inputQueue is an input fragment queue with a memory limit.
type inputQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	items  [][]byte
	urgent []byte
	size   int
	closed bool
}

func newInputQueue() *inputQueue {
	q := &inputQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *inputQueue) push(p []byte) queueResult {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return queueClosed
	}

	if q.size+len(p) > maxInputQueueBytes {
		return queueFull
	}

	q.items = append(q.items, p)
	q.size += len(p)
	q.cond.Signal()
	return queueOK
}

// interrupt puts the control sequence ahead of the queue without losing
// regular input already typed.
func (q *inputQueue) interrupt(p []byte) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return false
	}

	q.urgent = append([]byte(nil), p...)
	q.cond.Signal()
	return true
}

func (q *inputQueue) takeUrgent() []byte {
	q.mu.Lock()
	defer q.mu.Unlock()

	p := q.urgent
	q.urgent = nil
	return p
}

func (q *inputQueue) pushWait(p []byte, stop <-chan struct{}) bool {
	for {
		switch q.push(p) {
		case queueOK:
			return true
		case queueClosed:
			return false
		case queueFull:
			select {
			case <-stop:
				return false
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
}

func (q *inputQueue) pop() (p []byte, urgent bool, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	for len(q.items) == 0 && len(q.urgent) == 0 && !q.closed {
		q.cond.Wait()
	}

	if len(q.urgent) > 0 {
		p := q.urgent
		q.urgent = nil
		return p, true, true
	}

	if len(q.items) == 0 {
		return nil, false, false
	}

	p = q.items[0]
	q.items = q.items[1:]
	q.size -= len(p)
	return p, false, true
}

func (q *inputQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.items = nil
	q.urgent = nil
	q.size = 0
	q.cond.Broadcast()
	q.mu.Unlock()
}

// write sends data to the running command's stdin. The data is queued
// and written by a separate goroutine so input does not block bubbletea.
// Ctrl+C is delivered with priority.
func (t *Terminal) write(p []byte) (int, error) {
	t.mu.Lock()
	input := t.input
	handle := t.handle
	t.mu.Unlock()

	if input == nil {
		return 0, errors.New("terminal: not running")
	}

	data := append([]byte(nil), p...)

	if len(data) == 1 && data[0] == 0x03 {
		// Some backends can deliver Ctrl+C out of band, without waiting for
		// the input writer (which may be blocked on a full stdin pipe).
		if handle != nil && handle.tryInterrupt(data) {
			return len(p), nil
		}

		if !input.interrupt(data) {
			return 0, errors.New("terminal: not running")
		}
		return len(p), nil
	}

	switch input.push(data) {
	case queueFull:
		return 0, errors.New("terminal: input queue is full")
	case queueClosed:
		return 0, errors.New("terminal: not running")
	}

	return len(p), nil
}

// resize changes the terminal size (and the PTY if the command is already running).
func (t *Terminal) resize(width, height int) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.resizeLocked(width, height)
}

// resizeLocked applies the size to the emulator and PTY. Called with t.mu held.
func (t *Terminal) resizeLocked(width, height int) {
	width, height = clampSize(width), clampSize(height)
	t.width, t.height = width, height
	t.emuMu.Lock()
	t.screen.Resize(width, height)
	t.emuMu.Unlock()

	if t.handle != nil {
		_ = t.handle.setSize(width, height)
	}
}

// draw renders the terminal screen within the given rectangle. The contents
// are clipped to area, so the terminal cannot go beyond its bounds.
func (t *Terminal) draw(scr uv.Screen, area uv.Rectangle) {
	t.drawWithCursor(scr, area)
}

// drawWithCursor renders the screen and returns the cursor position and its visibility from
// the same emulator snapshot. The contents are clipped to area, so the terminal
// cannot go beyond its bounds.
func (t *Terminal) drawWithCursor(scr uv.Screen, area uv.Rectangle) (uv.Position, bool) {
	width, height := area.Dx(), area.Dy()
	if width <= 0 || height <= 0 {
		return uv.Position{}, false
	}

	// The snapshot is taken under emuMu so the contents and cursor belong to
	// the same PTY output frame.
	t.emuMu.Lock()
	defer t.emuMu.Unlock()

	// Draw into a temporary buffer the size of area: anything that does not fit
	// is discarded, even if the emulator has not resized yet.
	tmp := uv.NewScreenBuffer(width, height)
	t.screen.Draw(&tmp, uv.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; {
			cell := tmp.CellAt(x, y)
			if cell == nil || cell.Width <= 0 {
				x++
				continue
			}

			scr.SetCell(area.Min.X+x, area.Min.Y+y, cell)
			if cell.Width > 1 {
				x += cell.Width
			} else {
				x++
			}
		}
	}

	if t.screen.CursorHidden() {
		return uv.Position{}, false
	}
	return t.screen.CursorPosition(), true
}

// render returns the current terminal screen contents as a string with ANSI.
func (t *Terminal) render() string {
	return t.screen.Render()
}

// cursor reports the emulator cursor position and whether it is visible. Applications
// that hide the cursor (full-screen TUIs) get visible=false, while those awaiting
// input get true, and then the pane can show a blinking cursor. Both values
// are read under a single lock so two output frames are not mixed.
func (t *Terminal) cursor() (uv.Position, bool) {
	t.emuMu.Lock()
	defer t.emuMu.Unlock()

	if t.screen.CursorHidden() {
		return uv.Position{}, false
	}
	return t.screen.CursorPosition(), true
}

// done is closed when the running command has finished.
func (t *Terminal) done() <-chan struct{} {
	return t.doneCh
}

func clampSize(v int) int {
	if v < 1 {
		return 1
	}
	if v > 65535 {
		return 65535
	}
	return v
}

// isStopped reports whether the stop channel has been closed.
func isStopped(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

// buildEnv merges the parent process environment with the terminal's env.
// Same-named variables from extra override the parent ones, new ones are
// added; if TERM is still unset, a default value is substituted.
// Invalid variable names (empty or containing '=') are skipped.
func buildEnv(extra map[string]string) []string {
	env := os.Environ()
	index := make(map[string]int, len(env)+len(extra))
	for i, e := range env {
		key, _, _ := strings.Cut(e, "=")
		index[key] = i
	}

	for key, value := range extra {
		if key == "" || strings.Contains(key, "=") {
			continue
		}
		entry := key + "=" + value
		if i, ok := index[key]; ok {
			env[i] = entry
			continue
		}
		index[key] = len(env)
		env = append(env, entry)
	}

	if _, ok := index["TERM"]; !ok {
		env = append(env, "TERM=xterm-256color")
	}

	return env
}
