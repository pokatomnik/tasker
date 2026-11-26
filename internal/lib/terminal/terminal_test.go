package terminal

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
)

func TestKeyBytes(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyMsg
		want string
	}{
		{
			name: "runes",
			key:  tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("abc")},
			want: "abc",
		},
		{
			name: "alt+runes",
			key:  tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a"), Alt: true},
			want: "\x1ba",
		},
		{
			name: "ctrl+c",
			key:  tea.KeyMsg{Type: tea.KeyCtrlC},
			want: "\x03",
		},
		{
			name: "ctrl+a",
			key:  tea.KeyMsg{Type: tea.KeyCtrlA},
			want: "\x01",
		},
		{
			name: "ctrl+z",
			key:  tea.KeyMsg{Type: tea.KeyCtrlZ},
			want: "\x1a",
		},
		{
			name: "enter",
			key:  tea.KeyMsg{Type: tea.KeyEnter},
			want: "\r",
		},
		{
			name: "tab",
			key:  tea.KeyMsg{Type: tea.KeyTab},
			want: "\t",
		},
		{
			name: "backspace",
			key:  tea.KeyMsg{Type: tea.KeyBackspace},
			want: "\x7f",
		},
		{
			name: "escape",
			key:  tea.KeyMsg{Type: tea.KeyEsc},
			want: "\x1b",
		},
		{
			name: "shift+tab",
			key:  tea.KeyMsg{Type: tea.KeyShiftTab},
			want: "\x1b[Z",
		},
		{
			name: "up",
			key:  tea.KeyMsg{Type: tea.KeyUp},
			want: "\x1b[A",
		},
		{
			name: "down",
			key:  tea.KeyMsg{Type: tea.KeyDown},
			want: "\x1b[B",
		},
		{
			name: "right",
			key:  tea.KeyMsg{Type: tea.KeyRight},
			want: "\x1b[C",
		},
		{
			name: "left",
			key:  tea.KeyMsg{Type: tea.KeyLeft},
			want: "\x1b[D",
		},
		{
			name: "home",
			key:  tea.KeyMsg{Type: tea.KeyHome},
			want: "\x1b[H",
		},
		{
			name: "end",
			key:  tea.KeyMsg{Type: tea.KeyEnd},
			want: "\x1b[F",
		},
		{
			name: "pgup",
			key:  tea.KeyMsg{Type: tea.KeyPgUp},
			want: "\x1b[5~",
		},
		{
			name: "pgdown",
			key:  tea.KeyMsg{Type: tea.KeyPgDown},
			want: "\x1b[6~",
		},
		{
			name: "delete",
			key:  tea.KeyMsg{Type: tea.KeyDelete},
			want: "\x1b[3~",
		},
		{
			name: "insert",
			key:  tea.KeyMsg{Type: tea.KeyInsert},
			want: "\x1b[2~",
		},
		{
			name: "space type",
			key:  tea.KeyMsg{Type: tea.KeySpace},
			want: " ",
		},
		{
			name: "space rune",
			key:  tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")},
			want: " ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(keyBytes(tt.key)); got != tt.want {
				t.Fatalf("keyBytes(%v) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestTerminalRunOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pty is not supported on windows")
	}

	term := NewTerminal("printf hello", nil)
	term.resize(40, 10)

	var out bytes.Buffer
	code, err := term.run(testContext(t), nil, &out, nil)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "hello") {
		t.Fatalf("output = %q, want it to contain %q", out.String(), "hello")
	}
	if !strings.Contains(term.render(), "hello") {
		t.Fatalf("screen = %q, want it to contain %q", term.render(), "hello")
	}

	select {
	case <-term.done():
	default:
		t.Fatal("Done channel is not closed after Run returned")
	}
}

func TestTerminalRunInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pty is not supported on windows")
	}

	term := NewTerminal("head -n 1", nil)
	term.resize(40, 10)

	var out bytes.Buffer
	code, err := term.run(testContext(t), strings.NewReader("hello\n"), &out, nil)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "hello") {
		t.Fatalf("output = %q, want it to contain %q", out.String(), "hello")
	}
}

func TestTerminalRunContextCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pty is not supported on windows")
	}

	term := NewTerminal("sleep 30", nil)
	term.resize(40, 10)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errs := make(chan error, 1)
	go func() {
		_, err := term.run(ctx, nil, nil, nil)
		errs <- err
	}()

	cancel()

	select {
	case err := <-errs:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}

func TestTerminalDrawClipsToArea(t *testing.T) {
	term := NewTerminal("", nil)
	term.resize(20, 5)

	const content = "01234567890123456789\r\nABCDEFGHIJKLMNOPQRST\r\n"
	if _, err := term.screen.Write([]byte(content)); err != nil {
		t.Fatalf("write to screen: %v", err)
	}

	// Draw into a 10x2 area - anything that doesn't fit must be discarded.
	scr := uv.NewScreenBuffer(10, 2)
	term.draw(&scr, uv.Rect(0, 0, 10, 2))

	lines := strings.Split(scr.String(), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2", len(lines))
	}
	if want := "0123456789"; lines[0] != want {
		t.Fatalf("line 0 = %q, want %q", lines[0], want)
	}
	if want := "ABCDEFGHIJ"; lines[1] != want {
		t.Fatalf("line 1 = %q, want %q", lines[1], want)
	}
}

func TestTerminalDrawClipsToOffsetArea(t *testing.T) {
	term := NewTerminal("", nil)
	term.resize(20, 5)

	const content = "01234567890123456789\r\nABCDEFGHIJKLMNOPQRST\r\n"
	if _, err := term.screen.Write([]byte(content)); err != nil {
		t.Fatalf("write to screen: %v", err)
	}

	scr := uv.NewScreenBuffer(20, 5)
	term.draw(&scr, uv.Rect(5, 1, 10, 2))

	lines := strings.Split(scr.String(), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5", len(lines))
	}
	if lines[0] != "" {
		t.Fatalf("line 0 = %q, want empty", lines[0])
	}
	if want := "     0123456789"; lines[1] != want {
		t.Fatalf("line 1 = %q, want %q", lines[1], want)
	}
	if want := "     ABCDEFGHIJ"; lines[2] != want {
		t.Fatalf("line 2 = %q, want %q", lines[2], want)
	}
	if lines[3] != "" || lines[4] != "" {
		t.Fatalf("content leaked outside the area: %q", lines)
	}
}

func TestTerminalDrawKeepsWideCells(t *testing.T) {
	term := NewTerminal("", nil)
	term.resize(10, 2)

	if _, err := term.screen.Write([]byte("世界")); err != nil {
		t.Fatalf("write to screen: %v", err)
	}

	scr := uv.NewScreenBuffer(10, 2)
	term.draw(&scr, uv.Rect(0, 0, 10, 2))

	if got := scr.String(); !strings.Contains(got, "世界") {
		t.Fatalf("wide characters were lost: %q", got)
	}
}

func TestTerminalDrawWithCursorSnapshot(t *testing.T) {
	term := NewTerminal("", nil)
	term.resize(20, 5)

	if _, err := term.screen.Write([]byte("hi")); err != nil {
		t.Fatalf("write to screen: %v", err)
	}

	scr := uv.NewScreenBuffer(20, 5)
	pos, visible := term.drawWithCursor(&scr, uv.Rect(0, 0, 20, 5))

	if !visible {
		t.Fatal("cursor reported as hidden")
	}
	if want := uv.Pos(2, 0); pos != want {
		t.Fatalf("cursor position = %v, want %v", pos, want)
	}
	if line := strings.Split(scr.String(), "\n")[0]; !strings.HasPrefix(line, "hi") {
		t.Fatalf("first line = %q, want prefix %q", line, "hi")
	}
}

func TestTerminalDrawWithCursorHidden(t *testing.T) {
	term := NewTerminal("", nil)
	term.resize(20, 5)

	if _, err := term.screen.Write([]byte("hi\x1b[?25l")); err != nil {
		t.Fatalf("write to screen: %v", err)
	}

	scr := uv.NewScreenBuffer(20, 5)
	if _, visible := term.drawWithCursor(&scr, uv.Rect(0, 0, 20, 5)); visible {
		t.Fatal("cursor must be hidden after DECSET 25l")
	}
}

type blockingReadCloser struct {
	closed chan struct{}
}

func newBlockingReadCloser() *blockingReadCloser {
	return &blockingReadCloser{closed: make(chan struct{})}
}

func (b *blockingReadCloser) Read([]byte) (int, error) {
	<-b.closed
	return 0, io.EOF
}

func (b *blockingReadCloser) Close() error {
	close(b.closed)
	return nil
}

func TestTerminalRunClosesInputReader(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pty is not supported on windows")
	}

	term := NewTerminal("printf hi", nil)
	rd := newBlockingReadCloser()

	done := make(chan error, 1)
	go func() {
		_, err := term.run(testContext(t), rd, nil, nil)
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return while rd was blocked")
	}

	select {
	case <-rd.closed:
	default:
		t.Fatal("Run did not close rd")
	}
}

func TestInputQueueInterruptGoesFirst(t *testing.T) {
	q := newInputQueue()

	if got := q.push([]byte("paste-1")); got != queueOK {
		t.Fatalf("push returned %v", got)
	}
	if got := q.push([]byte("paste-2")); got != queueOK {
		t.Fatalf("push returned %v", got)
	}
	if !q.interrupt([]byte{0x03}) {
		t.Fatal("interrupt failed")
	}

	got, urgent, ok := q.pop()
	if !ok || !urgent || string(got) != "\x03" {
		t.Fatalf("first pop = %q urgent=%v, want urgent ctrl+c", got, urgent)
	}

	got, urgent, ok = q.pop()
	if !ok || urgent || string(got) != "paste-1" {
		t.Fatalf("second pop = %q urgent=%v, want paste-1", got, urgent)
	}

	got, urgent, ok = q.pop()
	if !ok || urgent || string(got) != "paste-2" {
		t.Fatalf("third pop = %q urgent=%v, want paste-2", got, urgent)
	}

	q.close()
	if _, _, ok := q.pop(); ok {
		t.Fatal("queue is not empty after close")
	}
}

func TestInputQueueLimit(t *testing.T) {
	q := newInputQueue()
	defer q.close()

	if got := q.push(make([]byte, maxInputQueueBytes)); got != queueOK {
		t.Fatalf("push up to limit returned %v", got)
	}
	if got := q.push([]byte("x")); got != queueFull {
		t.Fatalf("push over limit returned %v, want queueFull", got)
	}
}

func TestTerminalResize(t *testing.T) {
	term := NewTerminal("", nil)
	term.resize(10, 5)

	term.mu.Lock()
	width, height := term.width, term.height
	term.mu.Unlock()

	if width != 10 || height != 5 {
		t.Fatalf("terminal size = %dx%d, want 10x5", width, height)
	}
	if w, h := term.screen.Width(), term.screen.Height(); w != 10 || h != 5 {
		t.Fatalf("screen size = %dx%d, want 10x5", w, h)
	}
	if got := strings.Count(term.render(), "\n"); got != 4 {
		t.Fatalf("rendered %d newlines, want 4", got)
	}
}

func TestTerminalWriteBeforeRun(t *testing.T) {
	term := NewTerminal("", nil)
	if _, err := term.write([]byte("x")); err == nil {
		t.Fatal("Write before Run returned nil error")
	}
}

func TestBuildEnvMergesParent(t *testing.T) {
	t.Setenv("TASKER_BASE", "parent")
	t.Setenv("TERM", "xterm-256color")

	env := buildEnv(map[string]string{
		"TASKER_BASE":  "overridden",
		"TASKER_EXTRA": "added",
	})

	got := make(map[string]string, len(env))
	for _, e := range env {
		key, value, _ := strings.Cut(e, "=")
		got[key] = value
	}

	if got["TASKER_BASE"] != "overridden" {
		t.Fatalf("TASKER_BASE = %q, want %q", got["TASKER_BASE"], "overridden")
	}
	if got["TASKER_EXTRA"] != "added" {
		t.Fatalf("TASKER_EXTRA = %q, want %q", got["TASKER_EXTRA"], "added")
	}
	if _, ok := got["PATH"]; !ok {
		t.Fatal("parent PATH was not inherited")
	}
}

func TestBuildEnvSetsDefaultTerm(t *testing.T) {
	t.Setenv("TERM", "")
	os.Unsetenv("TERM")

	env := buildEnv(nil)

	for _, e := range env {
		if e == "TERM=xterm-256color" {
			return
		}
	}
	t.Fatalf("TERM default missing in env: %v", env)
}

func TestBuildEnvSkipsInvalidKeys(t *testing.T) {
	env := buildEnv(map[string]string{
		"FOO=bar": "baz",
		"":        "empty",
	})

	for _, e := range env {
		if strings.HasPrefix(e, "FOO=bar=") {
			t.Fatalf("key containing '=' was injected: %q", e)
		}
		if strings.HasPrefix(e, "=") {
			t.Fatalf("empty key was injected: %q", e)
		}
	}
}

func TestTerminalUsesEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pty is not supported on windows")
	}

	t.Setenv("TASKER_PARENT", "parent-value")

	term := NewTerminal(`printf '%s|%s' "$TASKER_PARENT" "$TASKER_CHILD"`, map[string]string{
		"TASKER_CHILD": "child-value",
	})
	term.resize(80, 10)

	var out bytes.Buffer
	if _, err := term.run(testContext(t), nil, &out, nil); err != nil {
		t.Fatalf("run: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "parent-value|child-value") {
		t.Fatalf("output = %q, want parent-value|child-value", got)
	}
}

func TestTerminalEnvOverridesParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pty is not supported on windows")
	}

	t.Setenv("TASKER_OVERRIDE", "parent")

	term := NewTerminal(`printf '%s' "$TASKER_OVERRIDE"`, map[string]string{
		"TASKER_OVERRIDE": "child",
	})
	term.resize(80, 10)

	var out bytes.Buffer
	if _, err := term.run(testContext(t), nil, &out, nil); err != nil {
		t.Fatalf("run: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "child") || strings.Contains(got, "parent") {
		t.Fatalf("output = %q, want overridden value", got)
	}
}

func testContext(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}
