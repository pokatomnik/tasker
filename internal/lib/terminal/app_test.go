package terminal

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// fakeSession is a test session that records input and draws
// the given character over its entire area.
type fakeSession struct {
	fill  string
	title string

	mu            sync.Mutex
	written       []byte
	width, height int
	doneCh        chan struct{}
}

func newFake(fill string) *fakeSession {
	return &fakeSession{fill: fill, doneCh: make(chan struct{})}
}

func newFakeTitled(title, fill string) *fakeSession {
	return &fakeSession{fill: fill, title: title, doneCh: make(chan struct{})}
}

// scrollFake is a test session that records scroll requests. It embeds
// fakeSession so it can be used wherever a regular session is expected.
type scrollFake struct {
	*fakeSession

	mu     sync.Mutex
	scroll int
}

func newScrollFake(fill string) *scrollFake {
	return &scrollFake{fakeSession: newFake(fill)}
}

func (f *scrollFake) scrollBy(lines int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scroll = max(f.scroll+lines, 0)
}

func (f *scrollFake) scrollToBottom() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scroll = 0
}

func (f *scrollFake) scrollLines() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.scroll
}

func (f *scrollFake) restart() session {
	return newScrollFake(f.fill)
}

func (f *fakeSession) terminalTitle() string {
	return f.title
}

func currentTab(m *Terminals) *tab {
	return m.tabs[m.active]
}

type errorSession struct {
	*fakeSession
}

func (e *errorSession) write([]byte) (int, error) {
	return 0, errors.New("rejected")
}

func (f *fakeSession) write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.written = append(f.written, p...)
	return len(p), nil
}

func (f *fakeSession) resize(width, height int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.width, f.height = width, height
}

func (f *fakeSession) draw(scr uv.Screen, area uv.Rectangle) {
	cell := uv.Cell{Content: f.fill, Width: 1}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			scr.SetCell(x, y, &cell)
		}
	}
}

func (f *fakeSession) done() <-chan struct{} {
	return f.doneCh
}

func (f *fakeSession) run(ctx context.Context, _ io.Reader, _ io.Writer) (int, error) {
	select {
	case <-f.doneCh:
		return 0, nil
	case <-ctx.Done():
		return -1, ctx.Err()
	}
}

func (f *fakeSession) restart() session {
	return newFakeTitled(f.title, f.fill)
}

func (f *fakeSession) input() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.written)
}

func (f *fakeSession) size() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.width, f.height
}

func newTestTerminals(t *testing.T, str Strategy, n int) (*Terminals, []*fakeSession) {
	t.Helper()

	m := New(str)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})

	sessions := make([]*fakeSession, 0, n)
	for i := range n {
		s := newFake(string(rune('A' + i)))
		m.addSession(s)
		sessions = append(sessions, s)
	}

	return m, sessions
}

func TestAddFocusesFirstTerminal(t *testing.T) {
	m, _ := newTestTerminals(t, GoldenRatio, 2)

	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("focused = %d, want %d", got, want)
	}

	// Subsequent terminals do not steal focus.
	third := newFake("C")
	m.addSession(third)
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("focused after adding third terminal = %d, want %d", got, want)
	}
}

func TestMouseClickSwitchesFocus(t *testing.T) {
	m, _ := newTestTerminals(t, GoldenRatio, 2)

	// After adding, the first terminal is active (left half).
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("initial focus = %d, want %d", got, want)
	}

	click := func(x, y int) tea.MouseMsg {
		return tea.MouseMsg{
			Action: tea.MouseActionPress,
			Button: tea.MouseButtonLeft,
			X:      x,
			Y:      y,
		}
	}

	m.update(click(60, 5))
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("after click on second pane focus = %d, want %d", got, want)
	}

	m.update(click(10, 5))
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("after click on first pane focus = %d, want %d", got, want)
	}
}

func TestMouseClickNestedGoldenRatioPanes(t *testing.T) {
	m, _ := newTestTerminals(t, GoldenRatio, 3)

	// The third terminal occupies the lower part of the right half.
	click := func(x, y int) {
		t.Helper()
		m.update(tea.MouseMsg{
			Action: tea.MouseActionPress,
			Button: tea.MouseButtonLeft,
			X:      x,
			Y:      y,
		})
	}

	click(60, 5)
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("after click on top-right pane focus = %d, want %d", got, want)
	}

	click(60, 20)
	if got, want := m.Focused(), 2; got != want {
		t.Fatalf("after click on bottom-right pane focus = %d, want %d", got, want)
	}

	click(10, 20)
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("after click on left pane focus = %d, want %d", got, want)
	}
}

func TestMouseClickMaxFitPanes(t *testing.T) {
	m, _ := newTestTerminals(t, MaxFit, 3)

	// The third terminal occupies the entire lower half.
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      60,
		Y:      20,
	})
	if got, want := m.Focused(), 2; got != want {
		t.Fatalf("after click on bottom pane focus = %d, want %d", got, want)
	}

	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      60,
		Y:      5,
	})
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("after click on top-right pane focus = %d, want %d", got, want)
	}
}

func TestMouseIgnoresNonLeftClickAndOutside(t *testing.T) {
	m, _ := newTestTerminals(t, GoldenRatio, 2)

	click := func(x, y int) tea.MouseMsg {
		return tea.MouseMsg{
			Action: tea.MouseActionPress,
			Button: tea.MouseButtonLeft,
			X:      x,
			Y:      y,
		}
	}

	// Switch to the second terminal.
	m.update(click(60, 5))
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("initial focus = %d, want %d", got, want)
	}

	events := []tea.MouseMsg{
		// Right button inside the first terminal.
		{Action: tea.MouseActionPress, Button: tea.MouseButtonRight, X: 10, Y: 5},
		// Moving and releasing the left button inside the first terminal.
		{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: 10, Y: 5},
		{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: 10, Y: 5},
		// Clicks outside the screen.
		{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: -1, Y: 0},
		{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 80, Y: 0},
		{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 24},
	}

	for _, msg := range events {
		m.update(msg)
		if got, want := m.Focused(), 1; got != want {
			t.Fatalf("%s changed focus to %d, want %d", msg, got, want)
		}
	}
}

func TestMouseWheelScrollsOnlyFocusedPane(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	first := newScrollFake("A")
	second := newScrollFake("B")
	m.addSession(first)
	m.addSession(second)

	wheel := func(button tea.MouseButton, x, y int) tea.MouseMsg {
		return tea.MouseMsg{Action: tea.MouseActionPress, Button: button, X: x, Y: y}
	}

	// The wheel over the focused pane scrolls it.
	m.update(wheel(tea.MouseButtonWheelUp, 10, 5))
	if got, want := first.scrollLines(), wheelScrollLines; got != want {
		t.Fatalf("focused pane scroll = %d, want %d", got, want)
	}

	// The wheel over an inactive pane must not scroll it or the focused one.
	m.update(wheel(tea.MouseButtonWheelUp, 60, 5))
	if got := second.scrollLines(); got != 0 {
		t.Fatalf("inactive pane scroll = %d, want 0", got)
	}
	if got, want := first.scrollLines(), wheelScrollLines; got != want {
		t.Fatalf("focused pane scroll changed to %d, want %d", got, want)
	}

	// The wheel down returns to the live view and stops there.
	m.update(wheel(tea.MouseButtonWheelDown, 10, 5))
	m.update(wheel(tea.MouseButtonWheelDown, 10, 5))
	if got := first.scrollLines(); got != 0 {
		t.Fatalf("scroll after wheel down = %d, want 0", got)
	}

	// After switching focus, the wheel over the second pane scrolls it and
	// leaves the first one alone.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 60, Y: 5})
	m.update(wheel(tea.MouseButtonWheelUp, 60, 5))
	if got, want := second.scrollLines(), wheelScrollLines; got != want {
		t.Fatalf("scroll of the newly focused pane = %d, want %d", got, want)
	}
	if got := first.scrollLines(); got != 0 {
		t.Fatalf("unfocused pane scroll = %d, want 0", got)
	}
}

func TestMouseWheelScrollsFinishedPane(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	first := newScrollFake("A")
	second := newScrollFake("B")
	m.addSession(first)
	p := m.addSession(second)

	m.update(exitMsg{id: p.id})
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 60, Y: 5})

	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("focus = %d, want %d", got, want)
	}

	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, X: 60, Y: 5})
	if got, want := second.scrollLines(), wheelScrollLines; got != want {
		t.Fatalf("finished pane scroll = %d, want %d", got, want)
	}
	if got := first.scrollLines(); got != 0 {
		t.Fatalf("other pane scroll = %d, want 0", got)
	}
}

func TestScrollKeysRunningPane(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s := newScrollFake("A")
	m.addSession(s)

	page := max(1, currentTab(m).panes[0].content.H-1)

	// A plain PgUp is meant for the running task.
	m.update(tea.KeyMsg{Type: tea.KeyPgUp})
	if got, want := s.input(), "\x1b[5~"; got != want {
		t.Fatalf("running pane received %q, want %q", got, want)
	}
	if got := s.scrollLines(); got != 0 {
		t.Fatalf("plain PgUp scrolled the running pane to %d", got)
	}

	// Ctrl+PgUp scrolls one page and is not forwarded to the task.
	m.update(tea.KeyMsg{Type: tea.KeyCtrlPgUp})
	if got, want := s.scrollLines(), page; got != want {
		t.Fatalf("scroll after ctrl+pgup = %d, want %d", got, want)
	}
	if got, want := s.input(), "\x1b[5~"; got != want {
		t.Fatalf("running pane received %q, want %q", got, want)
	}

	// Typing returns the view to the live output.
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if got := s.scrollLines(); got != 0 {
		t.Fatalf("scroll after typing = %d, want 0", got)
	}
	if got, want := s.input(), "\x1b[5~x"; got != want {
		t.Fatalf("running pane received %q, want %q", got, want)
	}
}

func TestScrollKeysFinishedPane(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s := newScrollFake("A")
	p := m.addSession(s)
	m.update(exitMsg{id: p.id})

	page := max(1, p.content.H-1)

	m.update(tea.KeyMsg{Type: tea.KeyPgUp})
	if got, want := s.scrollLines(), page; got != want {
		t.Fatalf("scroll after PgUp = %d, want %d", got, want)
	}

	m.update(tea.KeyMsg{Type: tea.KeyPgDown})
	if got := s.scrollLines(); got != 0 {
		t.Fatalf("scroll after PgDown = %d, want 0", got)
	}

	// Scrolling down from the live view does nothing.
	m.update(tea.KeyMsg{Type: tea.KeyPgDown})
	if got := s.scrollLines(); got != 0 {
		t.Fatalf("scroll below the live view = %d, want 0", got)
	}
	if got := s.input(); got != "" {
		t.Fatalf("finished pane received %q, want nothing", got)
	}
}

func TestRestartResetsPaneScroll(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s := newScrollFake("A")
	p := m.addSession(s)
	m.update(exitMsg{id: p.id})
	s.scrollBy(7)

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	if p.exited {
		t.Fatal("pane was not restarted")
	}

	fresh, ok := p.session.(*scrollFake)
	if !ok {
		t.Fatalf("restarted session is %T, want *scrollFake", p.session)
	}
	if got := fresh.scrollLines(); got != 0 {
		t.Fatalf("scroll of the restarted pane = %d, want 0", got)
	}
}

func TestKeyboardGoesToFocusedTerminal(t *testing.T) {
	m, sessions := newTestTerminals(t, GoldenRatio, 2)

	// The first terminal is active.
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})

	if got, want := sessions[0].input(), "a"; got != want {
		t.Fatalf("first terminal received %q, want %q", got, want)
	}
	if got := sessions[1].input(); got != "" {
		t.Fatalf("second terminal received %q, want nothing", got)
	}

	// Switch to the second terminal and send control keys.
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      60,
		Y:      5,
	})
	m.update(tea.KeyMsg{Type: tea.KeyCtrlC})
	m.update(tea.KeyMsg{Type: tea.KeyEnter})
	m.update(tea.KeyMsg{Type: tea.KeyUp})

	if got, want := sessions[1].input(), "\x03\r\x1b[A"; got != want {
		t.Fatalf("second terminal received %q, want %q", got, want)
	}
	if got, want := sessions[0].input(), "a"; got != want {
		t.Fatalf("first terminal received %q, want %q", got, want)
	}
}

func TestKeyF10QuitsLikeAFunctionKey(t *testing.T) {
	m, sessions := newTestTerminals(t, MaxFit, 1)

	// htop and similar full-screen applications listen for the F10 sequence.
	m.update(tea.KeyMsg{Type: tea.KeyF10})

	if got, want := sessions[0].input(), "\x1b[21~"; got != want {
		t.Fatalf("terminal received %q, want %q", got, want)
	}
}

func TestCtrlCQuitsOnlyWithoutRunningTerminals(t *testing.T) {
	m := New(GoldenRatio)

	// Without terminals, Ctrl+C closes the application.
	cmd := m.update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c without terminals returned nil command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("ctrl+c without terminals returned %T, want tea.QuitMsg", cmd())
	}

	// Other keys without terminals are ignored.
	if cmd := m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}); cmd != nil {
		t.Fatalf("key without terminals returned %T, want nil", cmd())
	}

	// With running terminals, Ctrl+C goes to the active terminal.
	session := newFake("A")
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	p := m.addSession(session)

	cmd = m.update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd != nil {
		t.Fatalf("ctrl+c with running terminals returned %T, want nil", cmd())
	}
	if got, want := session.input(), "\x03"; got != want {
		t.Fatalf("terminal received %q, want %q", got, want)
	}

	// When all terminals have exited, the panes remain, but Ctrl+C again
	// closes the application.
	m.update(exitMsg{id: p.id})
	if len(currentTab(m).panes) != 1 {
		t.Fatalf("got %d panes, want 1", len(currentTab(m).panes))
	}

	cmd = m.update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c after all terminals exited returned nil command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("got %T, want tea.QuitMsg", cmd())
	}
}

func TestExitKeepsPaneAndFocus(t *testing.T) {
	m, _ := newTestTerminals(t, MaxFit, 3)

	// The first terminal is active.
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("initial focus = %d, want %d", got, want)
	}

	// Finish the second terminal: the pane remains, focus does not change.
	m.update(exitMsg{id: currentTab(m).panes[1].id})
	if len(currentTab(m).panes) != 3 {
		t.Fatalf("got %d panes, want 3", len(currentTab(m).panes))
	}
	if !currentTab(m).panes[1].exited {
		t.Fatal("second pane is not marked as exited")
	}
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("after second pane exited focus = %d, want %d", got, want)
	}

	// Finish the active terminal: it stays active and finished so it can be
	// restarted.
	m.update(exitMsg{id: currentTab(m).panes[0].id})
	if len(currentTab(m).panes) != 3 {
		t.Fatalf("got %d panes, want 3", len(currentTab(m).panes))
	}
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("after focused pane exited focus = %d, want %d", got, want)
	}

	// Finish the last running terminal.
	m.update(exitMsg{id: currentTab(m).panes[2].id})
	if len(currentTab(m).panes) != 3 {
		t.Fatalf("got %d panes, want 3", len(currentTab(m).panes))
	}
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("after all panes exited focus = %d, want %d", got, want)
	}

	// The pane contents were not lost.
	view := ansi.Strip(m.view())
	for _, want := range []string{"A", "B", "C"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view lost pane content %q:\n%s", want, view)
		}
	}

	// Now Ctrl+C closes the application again.
	cmd := m.update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c after all terminals exited returned nil command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("got %T, want tea.QuitMsg", cmd())
	}
}

func TestExitBeforeRunIsNotLost(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	p := m.addSession(newFake("A"))

	// The terminal exited before Run created the bubbletea program.
	m.emit(exitMsg{id: p.id})

	cmd := m.init()
	if cmd == nil {
		t.Fatal("init returned nil, want pending exit message")
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		if len(batch) != 1 {
			t.Fatalf("got %d pending messages, want 1", len(batch))
		}
		msg = batch[0]()
	}

	exit, ok := msg.(exitMsg)
	if !ok {
		t.Fatalf("pending message is %T, want exitMsg", msg)
	}

	m.update(exit)
	if len(currentTab(m).panes) != 1 {
		t.Fatalf("got %d panes, want 1", len(currentTab(m).panes))
	}
	if !currentTab(m).panes[0].exited {
		t.Fatal("pane is not marked as exited")
	}
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("focus after exit = %d, want %d", got, want)
	}
}

func TestExitKeepsFocusOnRunningPane(t *testing.T) {
	m, sessions := newTestTerminals(t, MaxFit, 3)

	// Switch to the first terminal.
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      5,
		Y:      5,
	})
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("focus = %d, want %d", got, want)
	}

	// Finish the second terminal; focus must stay on the first.
	m.update(exitMsg{id: currentTab(m).panes[1].id})
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("focus = %d, want %d", got, want)
	}

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if got, want := sessions[0].input(), "x"; got != want {
		t.Fatalf("first terminal received %q, want %q", got, want)
	}
}

func TestWindowResizeRelayoutsTerminals(t *testing.T) {
	m, sessions := newTestTerminals(t, GoldenRatio, 2)

	if w, h := sessions[0].size(); w != 37 || h != 18 {
		t.Fatalf("first terminal size = %dx%d, want 37x18", w, h)
	}
	if w, h := sessions[1].size(); w != 36 || h != 18 {
		t.Fatalf("second terminal size = %dx%d, want 36x18", w, h)
	}

	m.update(tea.WindowSizeMsg{Width: 40, Height: 10})

	if w, h := sessions[0].size(); w != 17 || h != 4 {
		t.Fatalf("first terminal size after resize = %dx%d, want 17x4", w, h)
	}
	if w, h := sessions[1].size(); w != 16 || h != 4 {
		t.Fatalf("second terminal size after resize = %dx%d, want 16x4", w, h)
	}

	// A click on the right half still lands in the second terminal.
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      30,
		Y:      5,
	})
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("focus = %d, want %d", got, want)
	}
}

func TestContentRectsLeaveSeparatorPadding(t *testing.T) {
	t.Run("max fit", func(t *testing.T) {
		m, _ := newTestTerminals(t, MaxFit, 2)

		// Outer frame at {0,1}, padding 1, then the pane area at {2,3}.
		if got, want := currentTab(m).panes[0].header, (rect{X: 2, Y: 3, W: 37, H: 1}); got != want {
			t.Fatalf("first header = %+v, want %+v", got, want)
		}
		if got, want := currentTab(m).panes[0].content, (rect{X: 2, Y: 4, W: 37, H: 18}); got != want {
			t.Fatalf("first content = %+v, want %+v", got, want)
		}
		if got, want := currentTab(m).panes[1].header, (rect{X: 42, Y: 3, W: 36, H: 1}); got != want {
			t.Fatalf("second header = %+v, want %+v", got, want)
		}
		if got, want := currentTab(m).panes[1].content, (rect{X: 42, Y: 4, W: 36, H: 18}); got != want {
			t.Fatalf("second content = %+v, want %+v", got, want)
		}
	})

	t.Run("golden ratio", func(t *testing.T) {
		m, _ := newTestTerminals(t, GoldenRatio, 3)

		// Pane area: {2,3,76,19}; panes 38/38.
		if got, want := currentTab(m).panes[0].content, (rect{X: 2, Y: 4, W: 37, H: 18}); got != want {
			t.Fatalf("first content = %+v, want %+v", got, want)
		}
		if got, want := currentTab(m).panes[1].content, (rect{X: 42, Y: 4, W: 36, H: 8}); got != want {
			t.Fatalf("second content = %+v, want %+v", got, want)
		}
		if got, want := currentTab(m).panes[2].header, (rect{X: 42, Y: 15, W: 36, H: 1}); got != want {
			t.Fatalf("third header = %+v, want %+v", got, want)
		}
		if got, want := currentTab(m).panes[2].content, (rect{X: 42, Y: 16, W: 36, H: 6}); got != want {
			t.Fatalf("third content = %+v, want %+v", got, want)
		}
	})
}

func TestMouseClickFocusesExitedPane(t *testing.T) {
	m, _ := newTestTerminals(t, MaxFit, 2)

	// The first terminal is active.
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("initial focus = %d, want %d", got, want)
	}

	// Finish the second terminal; focus stays on the first.
	m.update(exitMsg{id: currentTab(m).panes[1].id})
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      45,
		Y:      5,
	})

	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("click on exited pane changed focus to %d, want %d", got, want)
	}
	if view := ansi.Strip(m.view()); !strings.Contains(view, "(Active, Finished)") {
		t.Fatalf("exited focused pane is not labeled as active and finished:\n%s", view)
	}
}

func TestViewRendersEachTerminalInItsRect(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 24, Height: 12})
	m.addSession(newFake("A"))
	m.addSession(newFake("B"))

	raw := m.view()
	if !strings.Contains(raw, "\x1b[38;2;") {
		t.Fatal("separators are not colored")
	}

	lines := strings.Split(ansi.Strip(raw), "\n")
	if len(lines) != 12 {
		t.Fatalf("got %d lines, want 12", len(lines))
	}

	if !strings.HasPrefix(lines[0], "[1]") {
		t.Fatalf("tab bar = %q, want prefix %q", lines[0], "[1]")
	}
	// The internal separator is extended through the padding up to the outer frame,
	// so the junction characters ┬ and ┴ appear on the frame.
	if want := "┌" + strings.Repeat("─", 11) + "┬" + strings.Repeat("─", 10) + "┐"; lines[1] != want {
		t.Fatalf("top frame = %q, want %q", lines[1], want)
	}
	if want := "└" + strings.Repeat("─", 11) + "┴" + strings.Repeat("─", 10) + "┘"; lines[11] != want {
		t.Fatalf("bottom frame = %q, want %q", lines[11], want)
	}
	gap := "│" + strings.Repeat(" ", 11) + "│" + strings.Repeat(" ", 10) + "│"
	if lines[2] != gap {
		t.Fatalf("top gap line = %q, want %q", lines[2], gap)
	}
	if lines[10] != gap {
		t.Fatalf("bottom gap line = %q, want %q", lines[10], gap)
	}

	if want := "│ (Active)  │" + strings.Repeat(" ", 10) + "│"; lines[3] != want {
		t.Fatalf("header line = %q, want %q", lines[3], want)
	}
	for i := 4; i < 10; i++ {
		if want := "│ AAAAAAAAA │ BBBBBBBB │"; lines[i] != want {
			t.Fatalf("line %d = %q, want %q", i, lines[i], want)
		}
	}
}

func TestActiveLabelMovesWithFocus(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 24, Height: 12})
	m.addSession(newFake("A"))
	m.addSession(newFake("B"))

	lines := strings.Split(ansi.Strip(m.view()), "\n")
	if want := "│ (Active)  │" + strings.Repeat(" ", 10) + "│"; lines[3] != want {
		t.Fatalf("header line with first pane active = %q, want %q", lines[3], want)
	}

	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      15,
		Y:      5,
	})

	lines = strings.Split(ansi.Strip(m.view()), "\n")
	if want := "│" + strings.Repeat(" ", 11) + "│ (Active) │"; lines[3] != want {
		t.Fatalf("header line with second pane active = %q, want %q", lines[3], want)
	}
}

func TestFinishedPaneShowsLabel(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 60, Height: 16})
	m.addSession(newFake("A"))
	m.addSession(newFake("B"))

	m.update(exitMsg{id: currentTab(m).panes[1].id})

	view := ansi.Strip(m.view())
	if !strings.Contains(view, "(Finished)") {
		t.Fatalf("finished pane is not labeled:\n%s", view)
	}
	if !strings.Contains(view, "(Active)") {
		t.Fatalf("running focused pane is not labeled:\n%s", view)
	}
}

func TestFinishedPaneLabelUsesMarkerWhenNarrow(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 24, Height: 12})
	m.addSession(newFake("A"))
	m.addSession(newFake("B"))

	m.update(exitMsg{id: currentTab(m).panes[1].id})

	view := ansi.Strip(m.view())
	if strings.Contains(view, "(Finished)") {
		t.Fatalf("narrow header should use a short marker:\n%s", view)
	}
	if !strings.Contains(view, "*") {
		t.Fatalf("narrow finished pane marker is missing:\n%s", view)
	}
}

func TestPaneTitleShownBeforeLabel(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 60, Height: 16})
	m.addSession(newFakeTitled("Build", "A"))

	lines := strings.Split(ansi.Strip(m.view()), "\n")
	// The title and the label are centered together in the header line.
	want := "│" + strings.Repeat(" ", 22) + "Build (Active)" + strings.Repeat(" ", 22) + "│"
	if lines[3] != want {
		t.Fatalf("header line = %q, want %q", lines[3], want)
	}
}

func TestPaneTitleShownBeforeFinishedLabel(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 60, Height: 16})
	m.addSession(newFakeTitled("Build", "A"))

	m.update(exitMsg{id: currentTab(m).panes[0].id})

	view := ansi.Strip(m.view())
	if !strings.Contains(view, "Build (Active, Finished)") {
		t.Fatalf("finished pane header lacks title and labels:\n%s", view)
	}
}

func TestPaneTitleDroppedWhenHeaderNarrow(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 24, Height: 12})
	m.addSession(newFakeTitled("Build", "A"))
	m.addSession(newFake("B"))

	view := ansi.Strip(m.view())
	if strings.Contains(view, "Build") {
		t.Fatalf("narrow header should not show the title:\n%s", view)
	}
	if !strings.Contains(view, "(Active)") {
		t.Fatalf("narrow header lost the label:\n%s", view)
	}
}

func TestPaneTitleShownForInactiveRunningPane(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 60, Height: 16})
	m.addSession(newFakeTitled("Alpha", "A"))
	m.addSession(newFakeTitled("Beta", "B"))

	lines := strings.Split(ansi.Strip(m.view()), "\n")
	// The inactive running pane shows only its title, centered in the header.
	want := "│ " +
		strings.Repeat(" ", 6) + "Alpha (Active)" + strings.Repeat(" ", 7) +
		" │ " +
		strings.Repeat(" ", 11) + "Beta" + strings.Repeat(" ", 11) +
		" │"
	if lines[3] != want {
		t.Fatalf("header line = %q, want %q", lines[3], want)
	}
}

func TestPaneTitleDroppedForInactiveNarrowPane(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 24, Height: 12})
	m.addSession(newFake("A"))
	m.addSession(newFakeTitled("Very Long Title", "B"))

	view := ansi.Strip(m.view())
	if strings.Contains(view, "Very Lo") {
		t.Fatalf("narrow header should not show the title:\n%s", view)
	}
	if strings.Contains(view, "*") {
		t.Fatalf("title-only header must not show the marker:\n%s", view)
	}
}

func TestPaneTitleCenteredWithWideRunes(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 60, Height: 16})
	m.addSession(newFakeTitled("世界", "A"))

	lines := strings.Split(ansi.Strip(m.view()), "\n")
	// "世界" occupies 4 columns, so the whole header is 13 columns wide.
	want := "│" + strings.Repeat(" ", 22) + "世界 (Active)" + strings.Repeat(" ", 23) + "│"
	if lines[3] != want {
		t.Fatalf("header line = %q, want %q", lines[3], want)
	}
}

func TestPaneTitleWithEmojiGrapheme(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 60, Height: 16})
	m.addSession(newFakeTitled("👩‍💻", "A"))

	lines := strings.Split(ansi.Strip(m.view()), "\n")
	// The emoji ZWJ sequence is one grapheme 2 columns wide, so the header
	// "👩‍💻 (Active)" occupies 11 columns and stays intact.
	want := "│" + strings.Repeat(" ", 23) + "👩‍💻 (Active)" + strings.Repeat(" ", 24) + "│"
	if lines[3] != want {
		t.Fatalf("header line = %q, want %q", lines[3], want)
	}
}

func TestSanitizeTitle(t *testing.T) {
	if got, want := sanitizeTitle("a\nb\tc"), "a b c"; got != want {
		t.Fatalf("sanitizeTitle = %q, want %q", got, want)
	}
	if got, want := sanitizeTitle("plain title"), "plain title"; got != want {
		t.Fatalf("sanitizeTitle = %q, want %q", got, want)
	}
}

func TestTruncateTitle(t *testing.T) {
	tests := []struct {
		name  string
		title string
		want  string
	}{
		{name: "empty", title: "", want: ""},
		{name: "fits", title: "Short", want: "Short"},
		{name: "at limit", title: "1234567", want: "1234567"},
		{name: "too long", title: "12345678", want: "1234567..."},
		{name: "long", title: "Very Long Title", want: "Very Lo..."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateTitle(tt.title); got != tt.want {
				t.Fatalf("truncateTitle(%q) = %q, want %q", tt.title, got, tt.want)
			}
		})
	}
}

func TestShortcutHelpText(t *testing.T) {
	m := New(MaxFit)
	if got, want := m.shortcutHelp(), "Ctrl+C - Exit   Ctrl+Q - Quit"; got != want {
		t.Fatalf("shortcut help = %q, want %q", got, want)
	}
}

func TestRestartShortcutShownOnlyForFinishedActivePane(t *testing.T) {
	m, _ := newTestTerminals(t, MaxFit, 2)

	if got, want := m.shortcutHelp(), "Ctrl+C - Exit   Ctrl+Q - Quit"; got != want {
		t.Fatalf("running pane shortcut help = %q, want %q", got, want)
	}

	// A finished pane that is not active does not affect the shortcut hint.
	m.update(exitMsg{id: currentTab(m).panes[1].id})
	if got, want := m.shortcutHelp(), "Ctrl+C - Exit   Ctrl+Q - Quit"; got != want {
		t.Fatalf("finished inactive pane shortcut help = %q, want %q", got, want)
	}

	// Focus the finished pane: it is now both active and finished.
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      45,
		Y:      5,
	})

	want := "r -> Restart   Ctrl+C - Exit   Ctrl+Q - Quit"
	if got := m.shortcutHelp(); got != want {
		t.Fatalf("finished active pane shortcut help = %q, want %q", got, want)
	}
	row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n")
	if !strings.HasSuffix(row, want) {
		t.Fatalf("tab bar = %q, want suffix %q", row, want)
	}
	if view := ansi.Strip(m.view()); !strings.Contains(view, "(Active, Finished)") {
		t.Fatalf("finished active pane lacks labels:\n%s", view)
	}

	// R works as well and restarts the pane, hiding the hint.
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")})
	if currentTab(m).panes[1].exited {
		t.Fatal("pane was not restarted")
	}
	if got, want := m.shortcutHelp(), "Ctrl+C - Exit   Ctrl+Q - Quit"; got != want {
		t.Fatalf("shortcut help after restart = %q, want %q", got, want)
	}
}

func TestRestartKeyForwardedToRunningPane(t *testing.T) {
	m, sessions := newTestTerminals(t, MaxFit, 1)

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")})

	if got, want := sessions[0].input(), "rR"; got != want {
		t.Fatalf("running pane received %q, want %q", got, want)
	}
}

func TestStaleExitDoesNotFinishRestartedPane(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	p := m.addSession(newFake("A"))

	m.stateMu.Lock()
	p.runID = 2
	m.markExited(p.id, 1) // exit from the previous run
	stale := p.exited
	m.markExited(p.id, 2) // exit from the current run
	current := p.exited
	m.stateMu.Unlock()

	if stale {
		t.Fatal("stale exit message marked the restarted pane as finished")
	}
	if !current {
		t.Fatal("current exit message did not mark the pane as finished")
	}
}

func TestShortcutHelpRightAligned(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 40, Height: 10})
	m.addSession(newFake("A"))

	raw := m.view()
	row, _, _ := strings.Cut(ansi.Strip(raw), "\n")
	if !strings.HasSuffix(row, "Ctrl+C - Exit   Ctrl+Q - Quit") {
		t.Fatalf("tab bar = %q, want suffix %q", row, "Ctrl+C - Exit   Ctrl+Q - Quit")
	}
	if !strings.Contains(raw, "38;2;102;102;102") {
		t.Fatalf("shortcut help is not rendered dark gray")
	}
}

func TestShortcutHelpHiddenWhenNarrow(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 12, Height: 6})
	m.addSession(newFake("A"))

	row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n")
	if strings.Contains(row, "Ctrl+C") {
		t.Fatalf("help should be hidden in a narrow bar: %q", row)
	}
}

func TestShortcutHelpDoesNotHideFittingTabs(t *testing.T) {
	// Two short tabs fit entirely in 15 columns. Showing the hint
	// must not push them into the scroll.
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 1})
	m.update(tea.WindowSizeMsg{Width: 15, Height: 6})
	m.addSession(newFake("A"))
	m.addSession(newFake("B"))

	row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n")
	if !strings.Contains(row, " 2") {
		t.Fatalf("second tab should stay visible: %q", row)
	}
	if strings.Contains(row, "Ctrl+C") {
		t.Fatalf("help should be hidden to keep tabs visible: %q", row)
	}
}

func TestInputErrorDoesNotClobberStatusLabel(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 24, Height: 12})
	m.addSession(&errorSession{fakeSession: newFake("A")})
	m.addSession(newFake("B"))

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})

	view := ansi.Strip(m.view())
	if !strings.Contains(view, "!") {
		t.Fatalf("input error marker is missing:\n%s", view)
	}
	if strings.Contains(view, "!Active") || strings.Contains(view, "!Finished") {
		t.Fatalf("input error marker clobbers the status label:\n%s", view)
	}
}

func TestViewDrawsHorizontalSeparator(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 26, Height: 18})
	m.addSession(newFake("A"))
	m.addSession(newFake("B"))
	m.addSession(newFake("C"))

	lines := strings.Split(ansi.Strip(m.view()), "\n")
	if len(lines) != 18 {
		t.Fatalf("got %d lines, want 18", len(lines))
	}

	if !strings.HasPrefix(lines[0], "[1]") {
		t.Fatalf("tab bar = %q, want prefix %q", lines[0], "[1]")
	}
	// The internal vertical separator reaches the top frame (┬).
	if want := "┌" + strings.Repeat("─", 12) + "┬" + strings.Repeat("─", 11) + "┐"; lines[1] != want {
		t.Fatalf("top frame = %q, want %q", lines[1], want)
	}
	if want := "└" + strings.Repeat("─", 24) + "┘"; lines[17] != want {
		t.Fatalf("bottom frame = %q, want %q", lines[17], want)
	}

	// The horizontal separator is extended left and right to the frame,
	// forming the ├ and ┤ junctions, while the one above vertically gives ┴.
	if want := "├" + strings.Repeat("─", 12) + "┴" + strings.Repeat("─", 11) + "┤"; lines[10] != want {
		t.Fatalf("horizontal separator = %q, want %q", lines[10], want)
	}
	if want := "│ AAAAAAAAAA │ BBBBBBBBB │"; lines[4] != want {
		t.Fatalf("content line = %q, want %q", lines[4], want)
	}
	if want := "│ " + strings.Repeat("C", 22) + " │"; lines[13] != want {
		t.Fatalf("bottom pane content = %q, want %q", lines[13], want)
	}
}

func TestCompactLayoutKeepsPanesVisible(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 3, Height: 3})

	a := newFake("A")
	b := newFake("B")
	m.addSession(a)
	m.addSession(b)

	if w, h := a.size(); w != 2 || h != 2 {
		t.Fatalf("first terminal size = %dx%d, want 2x2", w, h)
	}
	if w, h := b.size(); w != 1 || h != 2 {
		t.Fatalf("second terminal size = %dx%d, want 1x2", w, h)
	}

	view := ansi.Strip(m.view())
	if strings.Contains(view, "│") || strings.Contains(view, "(Active)") {
		t.Fatalf("compact view should not contain separators or labels:\n%s", view)
	}
	lines := strings.Split(view, "\n")
	if lines[0] != "[1]" {
		t.Fatalf("tab bar = %q, want %q", lines[0], "[1]")
	}
	for _, line := range lines[1:] {
		if line != "AAB" {
			t.Fatalf("line = %q, want %q", line, "AAB")
		}
	}
}

func TestResizeDoesNotShrinkExitedPane(t *testing.T) {
	m, sessions := newTestTerminals(t, MaxFit, 2)

	m.update(exitMsg{id: currentTab(m).panes[0].id})
	beforeW, beforeH := sessions[0].size()

	m.update(tea.WindowSizeMsg{Width: 20, Height: 8})

	if w, h := sessions[0].size(); w != beforeW || h != beforeH {
		t.Fatalf("exited terminal was resized to %dx%d, want %dx%d", w, h, beforeW, beforeH)
	}
	if w, h := sessions[1].size(); w != 10 || h != 7 {
		t.Fatalf("running terminal size = %dx%d, want 10x7", w, h)
	}
}

func TestAddConcurrentWithView(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		for range 20 {
			m.addSession(newFake("X"))
		}
	}()

	go func() {
		defer wg.Done()
		for range 20 {
			_ = m.view()
			_ = m.Focused()
		}
	}()

	wg.Wait()
}

func TestCompactLayoutByActualPaneSize(t *testing.T) {
	m := New(GoldenRatio)
	m.update(tea.WindowSizeMsg{Width: 12, Height: 6})

	sessions := []*fakeSession{
		newFake("A"),
		newFake("B"),
		newFake("C"),
		newFake("D"),
	}
	for _, s := range sessions {
		m.addSession(s)
	}

	if !currentTab(m).compactMode {
		t.Fatal("expected compact mode for 12x6 with four golden-ratio panes")
	}

	for i, s := range sessions {
		if w, h := s.size(); w <= 0 || h <= 0 {
			t.Fatalf("pane %d has empty content size %dx%d", i, w, h)
		}
	}

	view := ansi.Strip(m.view())
	for _, want := range []string{"A", "B", "C", "D"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view lost pane content %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "│") {
		t.Fatalf("compact view should not contain separators:\n%s", view)
	}
}

func TestSinglePaneFallbackForTinyWindow(t *testing.T) {
	m := New(GoldenRatio)
	m.update(tea.WindowSizeMsg{Width: 3, Height: 3})

	sessions := []*fakeSession{
		newFake("x"),
		newFake("y"),
		newFake("z"),
		newFake("w"),
	}
	for _, s := range sessions {
		m.addSession(s)
	}

	if !currentTab(m).singlePane {
		t.Fatal("expected single-pane fallback for 3x3 with four panes")
	}

	// The active (first) pane fills the whole screen under the tabs and has a label line.
	if got, want := currentTab(m).panes[0].content, (rect{X: 0, Y: 2, W: 3, H: 1}); got != want {
		t.Fatalf("active content = %+v, want %+v", got, want)
	}
	for i := 1; i < len(currentTab(m).panes); i++ {
		if got := currentTab(m).panes[i].content; got != (rect{}) {
			t.Fatalf("hidden pane %d content = %+v, want empty", i, got)
		}
	}

	view := ansi.Strip(m.view())
	if !strings.Contains(view, "x") || strings.Contains(view, "y") {
		t.Fatalf("view should show only the first pane:\n%s", view)
	}

	// A click in full-screen mode switches to the next pane.
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      0,
		Y:      1,
	})

	view = ansi.Strip(m.view())
	if !strings.Contains(view, "y") || strings.Contains(view, "x") {
		t.Fatalf("view should show the second pane after click:\n%s", view)
	}

	// The input focus follows the viewed running pane.
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("focus after view cycling = %d, want %d", got, want)
	}
}

func TestSinglePaneFocusesExitedPane(t *testing.T) {
	m := New(GoldenRatio)
	m.update(tea.WindowSizeMsg{Width: 3, Height: 3})

	sessions := []*fakeSession{
		newFake("1"),
		newFake("2"),
		newFake("3"),
		newFake("4"),
	}
	for _, s := range sessions {
		m.addSession(s)
	}

	m.update(exitMsg{id: currentTab(m).panes[1].id})

	// Switch to the exited pane.
	m.update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      0,
		Y:      1,
	})

	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("focus while viewing exited pane = %d, want %d", got, want)
	}

	// The finished pane is active, but other keys are not sent to a hidden
	// running pane.
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if got := sessions[0].input(); got != "" {
		t.Fatalf("hidden running pane received %q", got)
	}
}

func TestLeavingSinglePaneKeepsFinishedFocus(t *testing.T) {
	m := New(GoldenRatio)
	m.update(tea.WindowSizeMsg{Width: 3, Height: 3})

	sessions := []*fakeSession{
		newFake("1"),
		newFake("2"),
		newFake("3"),
		newFake("4"),
	}
	for _, s := range sessions {
		m.addSession(s)
	}
	if !currentTab(m).singlePane {
		t.Fatal("expected single-pane fallback")
	}

	// Finish the second pane and switch to it in full-screen mode.
	m.update(exitMsg{id: currentTab(m).panes[1].id})
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 1})
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("focus while viewing exited pane = %d, want %d", got, want)
	}

	// Grow the window and leave full-screen mode. The finished pane stays
	// focused so it can still be restarted.
	m.update(tea.WindowSizeMsg{Width: 40, Height: 20})
	if currentTab(m).singlePane {
		t.Fatal("still in single-pane mode after resize")
	}
	if got, want := m.Focused(), 1; got != want {
		t.Fatalf("focus after leaving single-pane = %d, want %d", got, want)
	}

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if got := sessions[0].input(); got != "" {
		t.Fatalf("finished focused pane forwarded %q to a running pane", got)
	}

	// Clicking a running pane makes it active and input flows there again.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 5, Y: 5})
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if got, want := sessions[0].input(), "q"; got != want {
		t.Fatalf("running pane received %q, want %q", got, want)
	}
}

func TestOutputWriterDoesNotBlock(t *testing.T) {
	m := New(MaxFit)

	// Without a running UI and with no reader of the redraw signal, writing to the PTY output
	// must not block the reader: extra signals are dropped.
	done := make(chan struct{})
	go func() {
		defer close(done)
		w := outputWriter{t: m}
		for range 1000 {
			if _, err := w.Write([]byte("x")); err != nil {
				return
			}
		}
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("outputWriter.Write blocked")
	}
}

func TestSignalRedrawInitializesZeroValue(t *testing.T) {
	var m Terminals
	if m.redraw != nil {
		t.Fatal("redraw channel must start nil for zero value")
	}

	m.signalRedraw() // must not panic or block
	if m.redraw == nil {
		t.Fatal("signalRedraw did not initialize redraw channel")
	}
}

func TestInputErrorShownInHeader(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 60, Height: 10})
	m.addSession(&errorSession{fakeSession: newFake("A")})

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})

	view := ansi.Strip(m.view())
	if !strings.Contains(view, "!") {
		t.Fatalf("view does not show rejected input marker:\n%s", view)
	}
	if !strings.Contains(view, "(Active)") {
		t.Fatalf("view does not show focus label:\n%s", view)
	}
}

func TestSinglePaneAddAfterAllExited(t *testing.T) {
	m := New(GoldenRatio)
	m.update(tea.WindowSizeMsg{Width: 3, Height: 3})

	for _, s := range []*fakeSession{newFake("1"), newFake("2"), newFake("3"), newFake("4")} {
		m.addSession(s)
	}
	for _, p := range currentTab(m).panes {
		m.update(exitMsg{id: p.id})
	}
	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("focus after all exits = %d, want %d", got, want)
	}

	fresh := newFake("N")
	m.addSession(fresh)

	if got, want := m.Focused(), 4; got != want {
		t.Fatalf("focus after add = %d, want %d", got, want)
	}
	if got, want := currentTab(m).viewIndex, 4; got != want {
		t.Fatalf("view index after add = %d, want %d", got, want)
	}
	if view := ansi.Strip(m.view()); !strings.Contains(view, "N") {
		t.Fatalf("view does not show new pane:\n%s", view)
	}
}

func TestAutoTabsCreateAndSwitch(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 2})
	m.update(tea.WindowSizeMsg{Width: 60, Height: 12})

	fills := []string{"A", "B", "C", "D", "E"}
	for _, fill := range fills {
		m.addSession(newFake(fill))
	}

	if got, want := len(m.tabs), 3; got != want {
		t.Fatalf("got %d tabs, want %d", got, want)
	}
	// A new tab does not take over activity: the first one is shown.
	if got, want := m.active, 0; got != want {
		t.Fatalf("active tab = %d, want %d", got, want)
	}

	wantCounts := []int{2, 2, 1}
	for i, want := range wantCounts {
		if got := len(m.tabs[i].panes); got != want {
			t.Fatalf("tab %d has %d panes, want %d", i, got, want)
		}
		if got := m.tabs[i].focus; got != 0 {
			t.Fatalf("tab %d focus = %d, want 0", i, got)
		}
	}

	if row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n"); !strings.HasPrefix(row, "[1] 2  3") {
		t.Fatalf("tab bar = %q, want prefix %q", row, "[1] 2  3")
	}

	// A click on the third tab switches to it.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 6, Y: 0})
	if got, want := m.active, 2; got != want {
		t.Fatalf("active tab after click = %d, want %d", got, want)
	}
	if row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n"); !strings.HasPrefix(row, " 1  2 [3]") {
		t.Fatalf("tab bar = %q, want prefix %q", row, " 1  2 [3]")
	}
}

func TestTabKeyboardRouting(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 2})
	m.update(tea.WindowSizeMsg{Width: 60, Height: 12})

	sessions := []*fakeSession{newFake("A"), newFake("B"), newFake("C"), newFake("D")}
	for _, s := range sessions {
		m.addSession(s)
	}

	if got, want := len(m.tabs), 2; got != want {
		t.Fatalf("got %d tabs, want %d", got, want)
	}

	// By default the first tab is active, with focus on its first pane.
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if got, want := sessions[0].input(), "a"; got != want {
		t.Fatalf("pane on first tab received %q, want %q", got, want)
	}
	if got := sessions[2].input(); got != "" {
		t.Fatalf("pane on second tab received %q", got)
	}

	// Switch to the second tab and type into its first pane.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 3, Y: 0})
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	if got, want := sessions[2].input(), "b"; got != want {
		t.Fatalf("pane on second tab received %q, want %q", got, want)
	}
}

func TestTabsNotRemovedOnExit(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 1})
	m.update(tea.WindowSizeMsg{Width: 60, Height: 12})

	for _, fill := range []string{"A", "B", "C"} {
		m.addSession(newFake(fill))
	}

	for _, tab := range m.tabs {
		for _, p := range tab.panes {
			m.update(exitMsg{id: p.id})
		}
	}

	if got, want := len(m.tabs), 3; got != want {
		t.Fatalf("got %d tabs, want %d", got, want)
	}
	if got := m.runningCount(); got != 0 {
		t.Fatalf("running count = %d, want 0", got)
	}
	if row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n"); !strings.HasPrefix(row, "[1] 2  3") {
		t.Fatalf("tab bar = %q, want prefix %q", row, "[1] 2  3")
	}

	cmd := m.update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c after all tabs exited returned nil command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("got %T, want tea.QuitMsg", cmd())
	}
}

func TestTabBarKeepsActiveTabVisible(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 1})
	m.update(tea.WindowSizeMsg{Width: 10, Height: 6})

	for range 10 {
		m.addSession(newFake("A"))
	}

	// By default the first tab is active.
	if got, want := m.active, 0; got != want {
		t.Fatalf("active tab = %d, want %d", got, want)
	}

	// When switching to the last tab and resizing, the scroll bar shifts
	// so the active tab remains visible.
	m.active = 9
	m.update(tea.WindowSizeMsg{Width: 10, Height: 6})

	row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n")
	if !strings.Contains(row, "[10]") {
		t.Fatalf("active tab is not visible in %q", row)
	}
}

func TestTabBarOverflowAllowsReachingAllTabs(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 1})
	m.update(tea.WindowSizeMsg{Width: 6, Height: 6})

	for _, fill := range []string{"A", "B", "C"} {
		m.addSession(newFake(fill))
	}

	if got, want := m.active, 0; got != want {
		t.Fatalf("active tab = %d, want %d", got, want)
	}
	if row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n"); !strings.Contains(row, "[1]") {
		t.Fatalf("active tab is not visible in %q", row)
	}

	// Scroll to the end and activate the third tab with a click.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 0, Y: 0})
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 3, Y: 0})
	if got, want := m.active, 2; got != want {
		t.Fatalf("active tab after click = %d, want %d", got, want)
	}
	if row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n"); !strings.Contains(row, "[3]") {
		t.Fatalf("active tab is not visible in %q", row)
	}

	// Use the wheel to return to the start and switch to the first tab.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, X: 0, Y: 0})
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	if got, want := m.active, 0; got != want {
		t.Fatalf("active tab after scrolling back = %d, want %d", got, want)
	}
}

func TestNoInputWhenPanelAreaEmpty(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 20, Height: 1})

	s := newFake("A")
	m.addSession(s)

	if got := currentTab(m).panes[0].content; got != (rect{}) {
		t.Fatalf("content rect = %+v, want empty", got)
	}

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if got := s.input(); got != "" {
		t.Fatalf("invisible pane received %q", got)
	}
}

func TestTruncatedTabShowsDigitAndIsClickable(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 1})
	m.update(tea.WindowSizeMsg{Width: 7, Height: 6})

	for _, fill := range []string{"A", "B", "C"} {
		m.addSession(newFake(fill))
	}

	// Return to the first tab.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, X: 0, Y: 0})
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	if got, want := m.active, 0; got != want {
		t.Fatalf("active tab = %d, want %d", got, want)
	}

	row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n")
	if want := "[1] 2 3"; row != want {
		t.Fatalf("tab bar = %q, want %q", row, want)
	}

	// A tab truncated to a single column shows a digit and is clickable.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 6, Y: 0})
	if got, want := m.active, 2; got != want {
		t.Fatalf("click on truncated tab changed active to %d, want %d", got, want)
	}
}

func TestSingleColumnTabBarShowsDigit(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 1})
	m.update(tea.WindowSizeMsg{Width: 1, Height: 6})
	m.addSession(newFake("A"))

	row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n")
	if row != "1" {
		t.Fatalf("single-column tab bar = %q, want %q", row, "1")
	}
}

func TestSingleColumnTabBarScrollAndClick(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 1})
	m.update(tea.WindowSizeMsg{Width: 1, Height: 6})
	m.addSession(newFake("A"))
	m.addSession(newFake("B"))

	// By default the first tab is active.
	if got, want := m.active, 0; got != want {
		t.Fatalf("active tab = %d, want %d", got, want)
	}
	if row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n"); row != "1" {
		t.Fatalf("tab bar = %q, want %q", row, "1")
	}

	// Scroll to the second tab and activate it with a click.
	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 0, Y: 0})
	if row, _, _ := strings.Cut(ansi.Strip(m.view()), "\n"); row != "2" {
		t.Fatalf("tab bar after wheel down = %q, want %q", row, "2")
	}

	m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	if got, want := m.active, 1; got != want {
		t.Fatalf("active tab after click = %d, want %d", got, want)
	}
}

func TestResizeGrowthDoesNotShrinkContent(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 12, Height: 6})

	s := newFake("A")
	m.addSession(s)

	if !currentTab(m).compactMode {
		t.Fatal("expected compact mode at 12x6")
	}
	if got, want := currentTab(m).panes[0].content, (rect{X: 0, Y: 1, W: 12, H: 5}); got != want {
		t.Fatalf("content at 12x6 = %+v, want %+v", got, want)
	}

	// One extra row must not enable the frame and shrink the content.
	m.update(tea.WindowSizeMsg{Width: 12, Height: 7})

	if !currentTab(m).compactMode {
		t.Fatal("expected compact mode at 12x7: framed content would be too small")
	}
	if got, want := currentTab(m).panes[0].content, (rect{X: 0, Y: 1, W: 12, H: 6}); got != want {
		t.Fatalf("content at 12x7 = %+v, want %+v", got, want)
	}

	// At 12x8 the frame must not shrink the content either.
	m.update(tea.WindowSizeMsg{Width: 12, Height: 8})

	if !currentTab(m).compactMode {
		t.Fatal("expected compact mode at 12x8: frame would shrink content")
	}
	if got, want := currentTab(m).panes[0].content, (rect{X: 0, Y: 1, W: 12, H: 7}); got != want {
		t.Fatalf("content at 12x8 = %+v, want %+v", got, want)
	}
}

func TestZeroSizeClearsGeometryAndInput(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 24, Height: 12})

	s := newFake("A")
	m.addSession(s)

	m.update(tea.WindowSizeMsg{Width: 0, Height: 0})

	if got := currentTab(m).panes[0].content; got != (rect{}) {
		t.Fatalf("content rect at 0x0 = %+v, want empty", got)
	}

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if got := s.input(); got != "" {
		t.Fatalf("hidden pane received %q", got)
	}
}

func TestZeroHeightBetweenGrowthDoesNotShrinkPTY(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 12, Height: 7})

	s := newFake("A")
	m.addSession(s)

	if w, h := s.size(); w != 12 || h != 6 {
		t.Fatalf("pty size at 12x7 = %dx%d, want 12x6", w, h)
	}

	// An intermediate size without a pane area must not reset
	// the knowledge of the actual PTY size.
	m.update(tea.WindowSizeMsg{Width: 12, Height: 1})
	m.update(tea.WindowSizeMsg{Width: 12, Height: 8})

	if !currentTab(m).compactMode {
		t.Fatal("expected compact mode at 12x8: frame would shrink pty")
	}
	if w, h := s.size(); w != 12 || h != 7 {
		t.Fatalf("pty size at 12x8 = %dx%d, want 12x7", w, h)
	}
}

func TestViewEmpty(t *testing.T) {
	m := New(MaxFit)
	if got := m.view(); got != "" {
		t.Fatalf("empty layout view = %q, want empty string", got)
	}

	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := m.view(); got != "" {
		t.Fatalf("view without terminals = %q, want empty string", got)
	}
}

func TestWaitReturnsAfterTerminalsExit(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	m.Add(ctx, helperTerminal("", "hi", nil))

	done := make(chan struct{})
	go func() {
		m.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return after terminal exit")
	}

	if got, want := m.Focused(), 0; got != want {
		t.Fatalf("focus after Wait = %d, want %d", got, want)
	}
}

func TestAddRunsTerminalAndKeepsPaneOnExit(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})

	msgs := make(chan tea.Msg, 32)
	m.setSender(func(msg tea.Msg) {
		msgs <- msg
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	m.Add(ctx, helperTerminal("", "hi", nil))
	if len(currentTab(m).panes) != 1 {
		t.Fatalf("got %d panes, want 1", len(currentTab(m).panes))
	}

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-msgs:
			if exit, ok := msg.(exitMsg); ok {
				if exit.err != nil {
					t.Fatalf("terminal exited with error: %v", exit.err)
				}
				m.update(exit)
				if len(currentTab(m).panes) != 1 {
					t.Fatalf("got %d panes after exit, want 1", len(currentTab(m).panes))
				}
				if !currentTab(m).panes[0].exited {
					t.Fatal("pane is not marked as exited")
				}
				if got, want := m.Focused(), 0; got != want {
					t.Fatalf("focus after exit = %d, want %d", got, want)
				}
				if view := ansi.Strip(m.view()); !strings.Contains(view, "hi") {
					t.Fatalf("view lost terminal output:\n%s", view)
				}
				return
			}
		case <-timeout:
			t.Fatal("timed out waiting for terminal to exit")
		}
	}
}

func TestAddKeepsTerminalTitle(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	m.Add(ctx, helperTerminal("Build", "hi", nil))
	if got, want := currentTab(m).panes[0].title, "Build"; got != want {
		t.Fatalf("pane title = %q, want %q", got, want)
	}
	m.Wait()

	if view := ansi.Strip(m.view()); !strings.Contains(view, "Build (Active, Finished)") {
		t.Fatalf("view lost the terminal title:\n%s", view)
	}
}

func TestRestartRunsSameCommand(t *testing.T) {
	m := New(MaxFit)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})

	msgs := make(chan tea.Msg, 64)
	m.setSender(func(msg tea.Msg) {
		msgs <- msg
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	waitExit := func() exitMsg {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case msg := <-msgs:
				if exit, ok := msg.(exitMsg); ok {
					return exit
				}
			case <-timeout:
				t.Fatal("timed out waiting for terminal to exit")
			}
		}
	}

	m.Add(ctx, helperTerminal("Build", "hello", nil))
	first := waitExit()
	if first.err != nil || first.code != 0 {
		t.Fatalf("first run exited with code %d, err %v", first.code, first.err)
	}

	// The session is done, but its exit message has not been delivered yet.
	// Syncing the state is enough to enable the restart shortcut.
	_ = m.Focused()

	p := currentTab(m).panes[0]
	if !p.exited {
		t.Fatal("pane is not marked as exited")
	}
	oldSession := p.session
	if got, want := p.runID, 1; got != want {
		t.Fatalf("first run generation = %d, want %d", got, want)
	}
	if got, want := m.shortcutHelp(), "r -> Restart   Ctrl+C - Exit   Ctrl+Q - Quit"; got != want {
		t.Fatalf("shortcut help = %q, want %q", got, want)
	}

	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})

	if p.session == oldSession {
		t.Fatal("restart reused the finished session")
	}
	if p.exited {
		t.Fatal("restarted pane is still marked as exited")
	}
	if got, want := p.runID, 2; got != want {
		t.Fatalf("second run generation = %d, want %d", got, want)
	}

	// A late exit message from the first run must not finish the restarted pane.
	m.update(first)
	if p.exited {
		t.Fatal("stale exit message finished the restarted pane")
	}

	second := waitExit()
	if second.err != nil || second.code != 0 {
		t.Fatalf("second run exited with code %d, err %v", second.code, second.err)
	}
	m.update(second)

	if !p.exited {
		t.Fatal("pane is not marked as exited after the second run")
	}
	view := ansi.Strip(m.view())
	if !strings.Contains(view, "hello") {
		t.Fatalf("restarted run produced no output:\n%s", view)
	}
	if !strings.Contains(view, "Build (Active, Finished)") {
		t.Fatalf("restarted pane lost its title or labels:\n%s", view)
	}
}
