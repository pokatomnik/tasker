package terminal

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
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
			name: "shift+up",
			key:  tea.KeyMsg{Type: tea.KeyShiftUp},
			want: "\x1b[1;2A",
		},
		{
			name: "ctrl+up",
			key:  tea.KeyMsg{Type: tea.KeyCtrlUp},
			want: "\x1b[1;5A",
		},
		{
			name: "ctrl+shift+right",
			key:  tea.KeyMsg{Type: tea.KeyCtrlShiftRight},
			want: "\x1b[1;6C",
		},
		{
			name: "alt+up",
			key:  tea.KeyMsg{Type: tea.KeyUp, Alt: true},
			want: "\x1b[1;3A",
		},
		{
			name: "alt+shift+left",
			key:  tea.KeyMsg{Type: tea.KeyShiftLeft, Alt: true},
			want: "\x1b[1;4D",
		},
		{
			name: "ctrl+home",
			key:  tea.KeyMsg{Type: tea.KeyCtrlHome},
			want: "\x1b[1;5H",
		},
		{
			name: "shift+end",
			key:  tea.KeyMsg{Type: tea.KeyShiftEnd},
			want: "\x1b[1;2F",
		},
		{
			name: "ctrl+pgdown",
			key:  tea.KeyMsg{Type: tea.KeyCtrlPgDown},
			want: "\x1b[6;5~",
		},
		{
			name: "alt+delete",
			key:  tea.KeyMsg{Type: tea.KeyDelete, Alt: true},
			want: "\x1b[3;3~",
		},
		{
			name: "alt+insert from shift+delete",
			key:  tea.KeyMsg{Type: tea.KeyInsert, Alt: true},
			want: "\x1b[2;3~",
		},
		{
			name: "alt+ctrl+shift+up",
			key:  tea.KeyMsg{Type: tea.KeyCtrlShiftUp, Alt: true},
			want: "\x1b[1;8A",
		},
		{
			name: "alt+ctrl+pgup",
			key:  tea.KeyMsg{Type: tea.KeyCtrlPgUp, Alt: true},
			want: "\x1b[5;7~",
		},
		{
			name: "alt+ctrl+pgdown",
			key:  tea.KeyMsg{Type: tea.KeyCtrlPgDown, Alt: true},
			want: "\x1b[6;7~",
		},
		{
			name: "f13",
			key:  tea.KeyMsg{Type: tea.KeyF13},
			want: "\x1b[1;2P",
		},
		{
			name: "alt+f13",
			key:  tea.KeyMsg{Type: tea.KeyF13, Alt: true},
			want: "\x1b[1;4P",
		},
		{
			name: "f17",
			key:  tea.KeyMsg{Type: tea.KeyF17},
			want: "\x1b[15;2~",
		},
		{
			name: "alt+f17",
			key:  tea.KeyMsg{Type: tea.KeyF17, Alt: true},
			want: "\x1b[15;4~",
		},
		{
			name: "alt+f20",
			key:  tea.KeyMsg{Type: tea.KeyF20, Alt: true},
			want: "\x1b[19;4~",
		},
		{
			name: "alt+ctrl+a",
			key:  tea.KeyMsg{Type: tea.KeyCtrlA, Alt: true},
			want: "\x1b\x01",
		},
		{
			name: "alt+enter",
			key:  tea.KeyMsg{Type: tea.KeyEnter, Alt: true},
			want: "\x1b\r",
		},
		{
			name: "alt+escape",
			key:  tea.KeyMsg{Type: tea.KeyEsc, Alt: true},
			want: "\x1b\x1b",
		},
		{
			name: "alt+tab",
			key:  tea.KeyMsg{Type: tea.KeyTab, Alt: true},
			want: "\x1b\t",
		},
		{
			name: "f1",
			key:  tea.KeyMsg{Type: tea.KeyF1},
			want: "\x1bOP",
		},
		{
			name: "f5",
			key:  tea.KeyMsg{Type: tea.KeyF5},
			want: "\x1b[15~",
		},
		{
			name: "f10",
			key:  tea.KeyMsg{Type: tea.KeyF10},
			want: "\x1b[21~",
		},
		{
			name: "alt+f10",
			key:  tea.KeyMsg{Type: tea.KeyF10, Alt: true},
			want: "\x1b[21;3~",
		},
		{
			name: "f12",
			key:  tea.KeyMsg{Type: tea.KeyF12},
			want: "\x1b[24~",
		},
		{
			name: "alt+space",
			key:  tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" "), Alt: true},
			want: "\x1b ",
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

func TestShiftDeleteDecodesAsAltInsert(t *testing.T) {
	// Bubble Tea v1 decodes both the Shift+Delete sequence and the ESC-prefixed
	// Insert alias to the same Alt+Insert event. Lock that behavior in: if a
	// dependency update makes them distinguishable, this test will notice.
	for _, seq := range []string{"\x1b[3;2~", "\x1b\x1b[2~"} {
		got := bubbleTeaKey(t, seq)
		if got.Type != tea.KeyInsert || !got.Alt || len(got.Runes) != 0 {
			t.Fatalf("bubbletea decoded %q as %+v, want Alt+Insert", seq, got)
		}
		if b := string(keyBytes(got)); b != "\x1b[2;3~" {
			t.Fatalf("keyBytes for %q = %q, want %q", seq, b, "\x1b[2;3~")
		}
	}
}

// captureModel records every message for tests that exercise the real
// bubbletea input decoder.
type captureModel struct {
	msgs chan tea.Msg
}

func (m *captureModel) Init() tea.Cmd { return nil }

func (m *captureModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	select {
	case m.msgs <- msg:
	default:
	}
	return m, nil
}

func (m *captureModel) View() string { return "" }

// bubbleTeaKey feeds seq to bubbletea's decoder and returns the first KeyMsg.
func bubbleTeaKey(t *testing.T, seq string) tea.KeyMsg {
	t.Helper()

	pr, pw := io.Pipe()
	defer pr.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	msgs := make(chan tea.Msg, 8)
	p := tea.NewProgram(&captureModel{msgs: msgs},
		tea.WithInput(pr),
		tea.WithOutput(io.Discard),
		tea.WithContext(ctx),
	)

	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()

	go func() {
		_, _ = pw.Write([]byte(seq))
	}()

	timeout := time.After(2 * time.Second)
	for {
		select {
		case msg := <-msgs:
			if k, ok := msg.(tea.KeyMsg); ok {
				cancel()
				_ = pw.Close()
				<-done
				return k
			}
		case err := <-done:
			t.Fatalf("bubbletea finished before decoding %q: %v", seq, err)
		case <-timeout:
			cancel()
			_ = pw.Close()
			<-done
			t.Fatalf("bubbletea did not decode %q", seq)
		}
	}
}

func TestTerminalRestartPreservesCommand(t *testing.T) {
	term := NewTerminal("Build", "go", []string{"run", "./cmd/api"}, map[string]string{
		"LOG_LEVEL": "debug",
	})

	fresh, ok := term.restart().(*Terminal)
	if !ok {
		t.Fatalf("restart returned %T, want *Terminal", term.restart())
	}
	if fresh == term {
		t.Fatal("restart returned the same terminal")
	}
	if fresh.title != term.title {
		t.Fatalf("title = %q, want %q", fresh.title, term.title)
	}
	if fresh.command != term.command {
		t.Fatalf("command = %q, want %q", fresh.command, term.command)
	}
	if len(fresh.args) != 2 || fresh.args[0] != "run" || fresh.args[1] != "./cmd/api" {
		t.Fatalf("args = %q, want %q", fresh.args, term.args)
	}
	if got := fresh.env["LOG_LEVEL"]; got != "debug" {
		t.Fatalf("env LOG_LEVEL = %q, want %q", got, "debug")
	}
	if fresh.done() == term.done() {
		t.Fatal("restarted terminal shares the done channel")
	}
}

func TestTerminalRunOutput(t *testing.T) {
	term := helperTerminal("", "hello", nil)
	term.resize(40, 10)

	var out bytes.Buffer
	code, err := term.run(testContext(t), nil, &out)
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

func TestTerminalPassesArgsVerbatim(t *testing.T) {
	term := NewTerminal("", os.Args[0], []string{"one", "two words", "", "a|b"}, map[string]string{
		helperEnv:     helperValue,
		helperPayload: "args",
	})
	term.resize(80, 10)

	var out bytes.Buffer
	if _, err := term.run(testContext(t), nil, &out); err != nil {
		t.Fatalf("run: %v", err)
	}

	want := `ARGS:["one" "two words" "" "a|b"]:END`
	if got := out.String(); !strings.Contains(got, want) {
		t.Fatalf("output = %q, want it to contain %q", got, want)
	}
}

func TestTerminalRunInput(t *testing.T) {
	term := helperTerminal("", "stdin", nil)
	term.resize(40, 10)

	ctx := testContext(t)
	out := newReadyWriter()
	rd := &waitReader{ready: out.ready, stop: ctx.Done(), r: strings.NewReader("hello\n")}

	code, err := term.run(ctx, rd, out)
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
	term := helperTerminal("", "sleep", nil)
	term.resize(40, 10)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	out := newReadyWriter()
	errs := make(chan error, 1)
	go func() {
		_, err := term.run(ctx, nil, out)
		errs <- err
	}()

	select {
	case <-out.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("helper did not become ready")
	}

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
	term := NewTerminal("", "", nil, nil)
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
	term := NewTerminal("", "", nil, nil)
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
	term := NewTerminal("", "", nil, nil)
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
	term := NewTerminal("", "", nil, nil)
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
	term := NewTerminal("", "", nil, nil)
	term.resize(20, 5)

	if _, err := term.screen.Write([]byte("hi\x1b[?25l")); err != nil {
		t.Fatalf("write to screen: %v", err)
	}

	scr := uv.NewScreenBuffer(20, 5)
	if _, visible := term.drawWithCursor(&scr, uv.Rect(0, 0, 20, 5)); visible {
		t.Fatal("cursor must be hidden after DECSET 25l")
	}
}

// writeScrollback fills a 10x3 terminal so that its two oldest lines ("one",
// "two") are in the scrollback and the live screen shows "three", "four",
// "five".
func writeScrollback(t *testing.T, term *Terminal) {
	t.Helper()

	term.resize(10, 3)
	if _, err := term.screen.Write([]byte("one\r\ntwo\r\nthree\r\nfour\r\nfive")); err != nil {
		t.Fatalf("write to screen: %v", err)
	}
}

func drawLines(term *Terminal, width, height int) []string {
	scr := uv.NewScreenBuffer(width, height)
	term.draw(&scr, uv.Rect(0, 0, width, height))
	return strings.Split(scr.String(), "\n")
}

func TestTerminalScrollShowsScrollback(t *testing.T) {
	term := NewTerminal("", "", nil, nil)
	writeScrollback(t, term)

	if got, want := drawLines(term, 10, 3), []string{"three", "four", "five"}; !slices.Equal(got, want) {
		t.Fatalf("live view = %q, want %q", got, want)
	}

	term.scrollBy(1)
	if got, want := drawLines(term, 10, 3), []string{"two", "three", "four"}; !slices.Equal(got, want) {
		t.Fatalf("after scrolling one line = %q, want %q", got, want)
	}

	term.scrollBy(1)
	if got, want := drawLines(term, 10, 3), []string{"one", "two", "three"}; !slices.Equal(got, want) {
		t.Fatalf("after scrolling two lines = %q, want %q", got, want)
	}

	// The view cannot go above the oldest scrollback line.
	term.scrollBy(100)
	if got, want := term.scrollLines(), 2; got != want {
		t.Fatalf("scroll offset = %d, want %d", got, want)
	}
	if got, want := drawLines(term, 10, 3), []string{"one", "two", "three"}; !slices.Equal(got, want) {
		t.Fatalf("at the top = %q, want %q", got, want)
	}

	term.scrollBy(-100)
	if got, want := drawLines(term, 10, 3), []string{"three", "four", "five"}; !slices.Equal(got, want) {
		t.Fatalf("after scrolling back = %q, want %q", got, want)
	}
}

func TestTerminalScrollHidesCursor(t *testing.T) {
	term := NewTerminal("", "", nil, nil)
	writeScrollback(t, term)
	term.scrollBy(1)

	scr := uv.NewScreenBuffer(10, 3)
	if _, visible := term.drawWithCursor(&scr, uv.Rect(0, 0, 10, 3)); visible {
		t.Fatal("cursor must be hidden in a scrolled view")
	}
	if _, visible := term.cursor(); visible {
		t.Fatal("cursor() must report hidden in a scrolled view")
	}

	term.scrollToBottom()
	if _, visible := term.cursor(); !visible {
		t.Fatal("cursor() must be visible at the live view")
	}
}

func TestTerminalScrollStaysAnchoredOnOutput(t *testing.T) {
	term := NewTerminal("", "", nil, nil)
	writeScrollback(t, term)
	term.scrollBy(1)

	// New output pushes the top live line into the scrollback. The view must
	// stay on the same content instead of following the live screen.
	term.emuMu.Lock()
	before := term.screen.ScrollbackLen()
	_, _ = term.screen.Write([]byte("\r\nsix"))
	term.anchorScrollLocked(before)
	term.emuMu.Unlock()

	if got, want := term.scrollLines(), 2; got != want {
		t.Fatalf("scroll offset = %d, want %d", got, want)
	}
	if got, want := drawLines(term, 10, 3), []string{"two", "three", "four"}; !slices.Equal(got, want) {
		t.Fatalf("anchored view = %q, want %q", got, want)
	}
}

func TestTerminalAltScreenDisablesScrolling(t *testing.T) {
	term := NewTerminal("", "", nil, nil)
	writeScrollback(t, term)
	term.scrollBy(2)

	// A full-screen application enters the alternate screen and must stay
	// live: its screen has no scrollback.
	term.emuMu.Lock()
	before := term.screen.ScrollbackLen()
	_, _ = term.screen.Write([]byte("\x1b[?1049h"))
	term.anchorScrollLocked(before)
	term.emuMu.Unlock()

	if got := term.scrollLines(); got != 0 {
		t.Fatalf("scroll offset in the alternate screen = %d, want 0", got)
	}

	term.scrollBy(1)
	if got := term.scrollLines(); got != 0 {
		t.Fatalf("scroll offset after scrolling the alternate screen = %d, want 0", got)
	}
}

func TestTerminalRestartResetsScrollback(t *testing.T) {
	term := NewTerminal("", "", nil, nil)
	writeScrollback(t, term)
	term.scrollBy(2)

	fresh, ok := term.restart().(*Terminal)
	if !ok {
		t.Fatalf("restart returned %T, want *Terminal", term.restart())
	}
	if got := fresh.scrollLines(); got != 0 {
		t.Fatalf("scroll offset after restart = %d, want 0", got)
	}
	if got := fresh.screen.ScrollbackLen(); got != 0 {
		t.Fatalf("scrollback after restart = %d lines, want 0", got)
	}
	if got := strings.TrimSpace(strings.Join(drawLines(fresh, 10, 3), "")); got != "" {
		t.Fatalf("restarted terminal is not blank: %q", got)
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
	term := helperTerminal("", "hi", nil)
	rd := newBlockingReadCloser()

	done := make(chan error, 1)
	go func() {
		_, err := term.run(testContext(t), rd, nil)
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
	term := NewTerminal("", "", nil, nil)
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
	term := NewTerminal("", "", nil, nil)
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
	t.Setenv("TASKER_PARENT", "parent-value")

	term := helperTerminal("", "env", map[string]string{
		"TASKER_CHILD": "child-value",
	})
	term.resize(80, 10)

	var out bytes.Buffer
	if _, err := term.run(testContext(t), nil, &out); err != nil {
		t.Fatalf("run: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "parent-value|child-value") {
		t.Fatalf("output = %q, want parent-value|child-value", got)
	}
}

func TestTerminalEnvOverridesParent(t *testing.T) {
	t.Setenv("TASKER_OVERRIDE", "parent")

	term := helperTerminal("", "env-override", map[string]string{
		"TASKER_OVERRIDE": "child",
	})
	term.resize(80, 10)

	var out bytes.Buffer
	if _, err := term.run(testContext(t), nil, &out); err != nil {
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
