package terminal

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
)

// cursorFake is a test session that reports the cursor position to the emulator.
type cursorFake struct {
	*fakeSession
	pos     uv.Position
	visible bool
}

func (c *cursorFake) cursor() (uv.Position, bool) {
	return c.pos, c.visible
}

func newCursorTerminals(t *testing.T, n int) (*Terminals, []*cursorFake) {
	t.Helper()

	m := New(GoldenRatio)
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})

	sessions := make([]*cursorFake, 0, n)
	for i := 0; i < n; i++ {
		s := &cursorFake{
			fakeSession: newFake(string(rune('A' + i))),
			visible:     true,
		}
		m.addSession(s)
		sessions = append(sessions, s)
	}

	return m, sessions
}

// setPaneCursor captures a cursor snapshot the way view would.
func setPaneCursor(p *pane, pos uv.Position, visible bool) {
	p.cursorPos = pos
	p.cursorOK = visible
}

func hasReverse(scr *uv.ScreenBuffer, r rect) bool {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if c := scr.CellAt(x, y); c != nil && c.Style.Attrs&uv.AttrReverse != 0 {
				return true
			}
		}
	}
	return false
}

func TestCursorTargetOnlyActivePane(t *testing.T) {
	m, _ := newCursorTerminals(t, 2)
	tab := currentTab(m)

	setPaneCursor(tab.panes[0], uv.Pos(0, 0), true)
	setPaneCursor(tab.panes[1], uv.Pos(0, 0), true)

	tab.focus = 0
	if p, _, ok := m.cursorTarget(tab); !ok || p != tab.panes[0] {
		t.Fatal("cursor target is not the first pane")
	}

	tab.focus = 1
	if p, _, ok := m.cursorTarget(tab); !ok || p != tab.panes[1] {
		t.Fatal("cursor target is not the second pane")
	}
}

func TestCursorTargetHiddenByApp(t *testing.T) {
	m, _ := newCursorTerminals(t, 1)
	tab := currentTab(m)
	setPaneCursor(tab.panes[0], uv.Pos(0, 0), false)

	if _, _, ok := m.cursorTarget(tab); ok {
		t.Fatal("cursor target returned although the emulator hides it")
	}
}

func TestCursorTargetNotExitedPane(t *testing.T) {
	m, _ := newCursorTerminals(t, 1)
	tab := currentTab(m)
	setPaneCursor(tab.panes[0], uv.Pos(0, 0), true)
	tab.panes[0].exited = true

	if _, _, ok := m.cursorTarget(tab); ok {
		t.Fatal("cursor target returned for an exited pane")
	}
}

func TestCursorDrawnOnlyOnActivePane(t *testing.T) {
	m, _ := newCursorTerminals(t, 2)
	m.cursorOn = true

	tab := currentTab(m)
	setPaneCursor(tab.panes[0], uv.Pos(0, 0), true)
	setPaneCursor(tab.panes[1], uv.Pos(0, 0), true)

	scr := uv.NewScreenBuffer(m.width, m.height)
	p, pos, ok := m.cursorTarget(tab)
	m.drawCursor(p, pos, ok, &scr)

	if !hasReverse(&scr, tab.panes[0].content) {
		t.Fatal("active pane has no cursor")
	}
	if hasReverse(&scr, tab.panes[1].content) {
		t.Fatal("inactive pane must not have cursor")
	}

	tab.focus = 1
	scr = uv.NewScreenBuffer(m.width, m.height)
	p, pos, ok = m.cursorTarget(tab)
	m.drawCursor(p, pos, ok, &scr)

	if hasReverse(&scr, tab.panes[0].content) {
		t.Fatal("previously active pane still has cursor")
	}
	if !hasReverse(&scr, tab.panes[1].content) {
		t.Fatal("new active pane has no cursor")
	}
}

func TestCursorHiddenWhenOffPhase(t *testing.T) {
	m, _ := newCursorTerminals(t, 1)
	m.cursorOn = false

	tab := currentTab(m)
	setPaneCursor(tab.panes[0], uv.Pos(0, 0), true)

	scr := uv.NewScreenBuffer(m.width, m.height)
	p, pos, ok := m.cursorTarget(tab)
	m.drawCursor(p, pos, ok, &scr)

	if hasReverse(&scr, tab.panes[0].content) {
		t.Fatal("cursor drawn during off blink phase")
	}
}

func TestCursorOutsideContentIsSkipped(t *testing.T) {
	m, _ := newCursorTerminals(t, 1)
	m.cursorOn = true

	tab := currentTab(m)
	setPaneCursor(tab.panes[0], uv.Pos(1000, 1000), true)

	scr := uv.NewScreenBuffer(m.width, m.height)
	p, pos, ok := m.cursorTarget(tab)
	m.drawCursor(p, pos, ok, &scr)

	if hasReverse(&scr, tab.panes[0].content) {
		t.Fatal("cursor drawn outside the pane content")
	}
}

func TestCursorKeepsWideGlyph(t *testing.T) {
	m, _ := newCursorTerminals(t, 1)
	m.cursorOn = true

	tab := currentTab(m)
	// The cursor landed in the second cell of a wide glyph (its continuation).
	setPaneCursor(tab.panes[0], uv.Pos(1, 0), true)

	x, y := tab.panes[0].content.X, tab.panes[0].content.Y
	scr := uv.NewScreenBuffer(m.width, m.height)
	glyph := uv.Cell{Content: "漢", Width: 2}
	scr.SetCell(x, y, &glyph)

	p, pos, ok := m.cursorTarget(tab)
	m.drawCursor(p, pos, ok, &scr)

	got := scr.CellAt(x, y)
	if got == nil || got.Content != "漢" {
		t.Fatalf("wide glyph was destroyed: %+v", got)
	}
	if got.Style.Attrs&uv.AttrReverse == 0 {
		t.Fatal("lead cell of the wide glyph is not inverted")
	}
}

func TestCursorInvertsAlreadyReversedCell(t *testing.T) {
	m, _ := newCursorTerminals(t, 1)
	m.cursorOn = true

	tab := currentTab(m)
	setPaneCursor(tab.panes[0], uv.Pos(0, 0), true)

	x, y := tab.panes[0].content.X, tab.panes[0].content.Y
	scr := uv.NewScreenBuffer(m.width, m.height)
	cell := uv.Cell{Content: "X", Width: 1, Style: uv.Style{Attrs: uv.AttrReverse}}
	scr.SetCell(x, y, &cell)

	p, pos, ok := m.cursorTarget(tab)
	m.drawCursor(p, pos, ok, &scr)

	got := scr.CellAt(x, y)
	if got == nil || got.Style.Attrs&uv.AttrReverse != 0 {
		t.Fatal("cursor must invert an already reversed cell")
	}
}

func TestCursorBlinkLifecycle(t *testing.T) {
	m, sessions := newCursorTerminals(t, 1)
	currentTab(m).focus = 0

	m.update(outputMsg{})
	if !m.blinking || !m.cursorOn {
		t.Fatalf("blink not started: blinking=%v on=%v", m.blinking, m.cursorOn)
	}

	m.update(blinkMsg{})
	if !m.blinking || m.cursorOn {
		t.Fatalf("blink not toggled: blinking=%v on=%v", m.blinking, m.cursorOn)
	}

	// As soon as the emulator hides the cursor, the blink loop stops.
	sessions[0].visible = false
	m.update(blinkMsg{})
	if m.blinking || m.cursorOn {
		t.Fatalf("blink not stopped: blinking=%v on=%v", m.blinking, m.cursorOn)
	}
}

func TestCursorBlinkIgnoredWithoutCursorProvider(t *testing.T) {
	m, _ := newTestTerminals(t, GoldenRatio, 1)

	m.update(outputMsg{})
	if m.blinking {
		t.Fatal("blink started without a cursor provider")
	}
}
