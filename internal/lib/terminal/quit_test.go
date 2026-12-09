package terminal

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func TestQuitShortcutOpensGlobally(t *testing.T) {
	tests := []struct {
		name          string
		panes, perTab int
		active, focus int
		finished      []int
		size          tea.WindowSizeMsg
	}{
		{name: "empty"},
		{name: "running", panes: 2},
		{name: "finished focus", panes: 2, finished: []int{0}},
		{name: "all finished", panes: 2, finished: []int{0, 1}},
		{name: "no focus", panes: 2, focus: -1},
		{name: "invalid focus", panes: 2, focus: 2},
		{name: "invisible", panes: 1, size: tea.WindowSizeMsg{Width: 80, Height: 1}},
		{name: "hidden panes", panes: 4, size: tea.WindowSizeMsg{Width: 3, Height: 3}},
		{name: "running on another tab", panes: 2, perTab: 1, active: 1, finished: []int{1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewWithConfig(Config{Strategy: GoldenRatio, MaxPanelsPerTab: tt.perTab})
			m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
			sessions := make([]*fakeSession, 0, tt.panes)
			panes := make([]*pane, 0, tt.panes)
			for range tt.panes {
				s := newFake("A")
				sessions = append(sessions, s)
				panes = append(panes, m.addSession(s))
			}
			for _, i := range tt.finished {
				m.update(exitMsg{id: panes[i].id})
			}
			if tt.size != (tea.WindowSizeMsg{}) {
				m.update(tt.size)
			}
			m.active = tt.active
			if len(m.tabs) > 0 {
				currentTab(m).focus = tt.focus
			}

			if cmd := m.update(tea.KeyMsg{Type: tea.KeyCtrlQ}); cmd != nil {
				t.Fatal("Ctrl+Q returned a command instead of opening confirmation")
			}
			if !m.quitDialog || m.quitSelected {
				t.Fatalf("dialog=%v selected=%v, want open with Cancel selected", m.quitDialog, m.quitSelected)
			}
			if m.active != tt.active || (len(m.tabs) > 0 && currentTab(m).focus != tt.focus) {
				t.Fatal("opening confirmation changed the active tab or pane")
			}
			for i, s := range sessions {
				if got := s.input(); got != "" {
					t.Fatalf("pane %d received Ctrl+Q: %q", i, got)
				}
			}
		})
	}
}

func TestQuitShortcutLeavesTaskInputAlone(t *testing.T) {
	for _, tt := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "plain q", key: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}},
		{name: "Alt+Ctrl+Q", key: tea.KeyMsg{Type: tea.KeyCtrlQ, Alt: true}},
		{name: "pasted Ctrl+Q", key: tea.KeyMsg{Type: tea.KeyCtrlQ, Paste: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, sessions := newTestTerminals(t, MaxFit, 1)
			if cmd := m.update(tt.key); cmd != nil || m.quitDialog {
				t.Fatal("task input triggered quit confirmation")
			}
			if tt.key.Type == tea.KeyRunes && sessions[0].input() != "q" {
				t.Fatalf("plain q input = %q, want q", sessions[0].input())
			}
		})
	}
}

func TestQuitDialogCancelAndReopen(t *testing.T) {
	for _, tt := range []struct {
		name     string
		key      tea.KeyType
		selected bool
	}{
		{name: "Enter on Cancel", key: tea.KeyEnter},
		{name: "Escape on Cancel", key: tea.KeyEsc},
		{name: "Escape on Quit", key: tea.KeyEsc, selected: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, sessions := newTestTerminals(t, MaxFit, 1)
			m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
			if tt.selected {
				m.update(tea.KeyMsg{Type: tea.KeyRight})
			}
			if cmd := m.update(tea.KeyMsg{Type: tt.key}); cmd != nil || m.quitDialog {
				t.Fatal("cancel did not dismiss confirmation without quitting")
			}
			if got := sessions[0].input(); got != "" {
				t.Fatalf("cancel key reached the task: %q", got)
			}
			m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
			if got := sessions[0].input(); got != "q" {
				t.Fatalf("input after cancel = %q, want q", got)
			}
			m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
			if !m.quitDialog || m.quitSelected {
				t.Fatal("reopened confirmation must select Cancel")
			}
		})
	}
}

func TestQuitDialogNavigationAndConfirmation(t *testing.T) {
	m, sessions := newTestTerminals(t, MaxFit, 2)
	m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})

	for _, tt := range []struct {
		key      tea.KeyType
		selected bool
	}{
		{tea.KeyCtrlQ, false},
		{tea.KeyRight, true},
		{tea.KeyRight, true},
		{tea.KeyCtrlQ, true},
		{tea.KeyLeft, false},
		{tea.KeyLeft, false},
		{tea.KeyRight, true},
	} {
		if cmd := m.update(tea.KeyMsg{Type: tt.key}); cmd != nil {
			t.Fatalf("%v returned a command before confirmation", tt.key)
		}
		if !m.quitDialog || m.quitSelected != tt.selected {
			t.Fatalf("%v: dialog=%v selected=%v, want open, selected=%v", tt.key, m.quitDialog, m.quitSelected, tt.selected)
		}
	}

	assertQuitCommand(t, m.update(tea.KeyMsg{Type: tea.KeyEnter}))
	for i, s := range sessions {
		if got := s.input(); got != "" {
			t.Fatalf("pane %d received dialog navigation: %q", i, got)
		}
	}
}

func TestQuitDialogShieldsPaneKeys(t *testing.T) {
	keys := []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("q")},
		{Type: tea.KeyRunes, Runes: []rune("r")},
		{Type: tea.KeyRunes, Runes: []rune("R")},
		{Type: tea.KeyRunes, Runes: []rune("pasted input"), Paste: true},
		{Type: tea.KeyCtrlC}, {Type: tea.KeyTab}, {Type: tea.KeyUp}, {Type: tea.KeyDown},
		{Type: tea.KeyF10}, {Type: tea.KeyPgUp}, {Type: tea.KeyPgDown},
		{Type: tea.KeyCtrlPgUp}, {Type: tea.KeyCtrlPgDown},
	}
	for _, typ := range []tea.KeyType{tea.KeyCtrlQ, tea.KeyLeft, tea.KeyRight, tea.KeyEnter, tea.KeyEsc} {
		keys = append(keys, tea.KeyMsg{Type: typ, Alt: true}, tea.KeyMsg{Type: typ, Paste: true})
	}

	for _, finished := range []bool{false, true} {
		for _, selected := range []bool{false, true} {
			t.Run(fmt.Sprintf("finished=%v/selected=%v", finished, selected), func(t *testing.T) {
				m := New(MaxFit)
				m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
				s := newScrollFake("A")
				p := m.addSession(s)
				if finished {
					m.update(exitMsg{id: p.id})
				}
				s.scrollBy(7)
				m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
				if selected {
					m.update(tea.KeyMsg{Type: tea.KeyRight})
				}
				runID := p.runID

				for _, key := range keys {
					if cmd := m.update(key); cmd != nil {
						t.Fatalf("shielded key %+v returned a command", key)
					}
					if !m.quitDialog || m.quitSelected != selected {
						t.Fatalf("shielded key %+v changed confirmation state", key)
					}
					if p.session != s || p.runID != runID || p.exited != finished {
						t.Fatalf("shielded key %+v restarted or changed the pane", key)
					}
					if got := s.input(); got != "" {
						t.Fatalf("shielded key %+v reached the task: %q", key, got)
					}
					if got := s.scrollLines(); got != 7 {
						t.Fatalf("shielded key %+v changed scroll to %d, want 7", key, got)
					}
				}
			})
		}
	}
}

func TestQuitDialogMouseButtons(t *testing.T) {
	for _, quit := range []bool{false, true} {
		t.Run(fmt.Sprintf("quit=%v", quit), func(t *testing.T) {
			m, sessions := newTestTerminals(t, MaxFit, 2)
			m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
			if !quit {
				m.update(tea.KeyMsg{Type: tea.KeyRight})
			}
			_, cancelButton, quitButton := m.quitDialogLayout()
			button := cancelButton
			if quit {
				button = quitButton
			}
			if button.W <= 0 || button.H <= 0 {
				t.Fatalf("button has no click target: %+v", button)
			}
			cmd := m.update(tea.MouseMsg{
				Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
				X: button.X + button.W/2, Y: button.Y + button.H/2,
			})
			if quit {
				assertQuitCommand(t, cmd)
			} else if cmd != nil || m.quitDialog {
				t.Fatal("Cancel click did not dismiss confirmation")
			}
			if currentTab(m).focus != 0 {
				t.Fatal("button click changed pane focus")
			}
			for _, s := range sessions {
				if got := s.input(); got != "" {
					t.Fatalf("button click caused task input: %q", got)
				}
			}
		})
	}
}

func TestQuitDialogShieldsMouse(t *testing.T) {
	m := NewWithConfig(Config{Strategy: MaxFit, MaxPanelsPerTab: 2})
	m.update(tea.WindowSizeMsg{Width: 40, Height: 24})
	first, second := newScrollFake("A"), newScrollFake("B")
	m.addSession(first)
	m.addSession(second)
	for range 26 {
		m.addSession(newFake("C"))
	}
	if m.totalTabWidth() <= m.tabBarWidth() {
		t.Fatal("test requires overflowing tabs")
	}
	m.tabScroll = 1
	first.scrollBy(7)
	second.scrollBy(9)
	m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	tab := currentTab(m)
	_, cancelButton, quitButton := m.quitDialogLayout()
	label := m.tabLabels()[1]
	events := []tea.MouseMsg{
		{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: label.x, Y: 0},
		{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: tab.panes[1].content.X, Y: tab.panes[1].content.Y},
	}
	for _, button := range []tea.MouseButton{tea.MouseButtonWheelUp, tea.MouseButtonWheelDown, tea.MouseButtonWheelLeft, tea.MouseButtonWheelRight} {
		events = append(events, tea.MouseMsg{Action: tea.MouseActionPress, Button: button, X: 0, Y: 0})
		events = append(events, tea.MouseMsg{Action: tea.MouseActionPress, Button: button, X: tab.panes[0].content.X, Y: tab.panes[0].content.Y})
	}
	for _, button := range []rect{cancelButton, quitButton} {
		x, y := button.X+button.W/2, button.Y+button.H/2
		events = append(events,
			tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: x, Y: y},
			tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x, Y: y},
			tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonRight, X: x, Y: y},
		)
	}
	for _, event := range events {
		if cmd := m.update(event); cmd != nil || !m.quitDialog || m.quitSelected {
			t.Fatalf("mouse event %+v changed confirmation state or returned a command", event)
		}
		if m.active != 0 || m.tabScroll != 1 || tab.focus != 0 || tab.viewIndex != 0 {
			t.Fatalf("mouse event %+v reached underlying tab or pane navigation", event)
		}
		if first.scrollLines() != 7 || second.scrollLines() != 9 {
			t.Fatalf("mouse event %+v scrolled an underlying pane", event)
		}
	}
}

func TestQuitDialogMouseDoesNotCycleSinglePane(t *testing.T) {
	m, _ := newTestTerminals(t, GoldenRatio, 4)
	m.update(tea.WindowSizeMsg{Width: 3, Height: 3})
	m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	tab := currentTab(m)
	if !tab.singlePane {
		t.Fatal("test requires single-pane fallback")
	}
	_, cancelButton, quitButton := m.quitDialogLayout()
	for y := tabBarHeight; y < m.height; y++ {
		for x := 0; x < m.width; x++ {
			if cancelButton.contains(x, y) || quitButton.contains(x, y) {
				continue
			}
			if cmd := m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y}); cmd != nil {
				t.Fatal("click outside dialog buttons returned a command")
			}
			if !m.quitDialog || tab.focus != 0 || tab.viewIndex != 0 {
				t.Fatal("modal click cycled the underlying single pane")
			}
			return
		}
	}
	t.Fatal("test requires a pane-area point outside the dialog buttons")
}

func TestQuitDialogDraw(t *testing.T) {
	m, _ := newTestTerminals(t, MaxFit, 0)
	m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	area, cancelButton, quitButton := m.quitDialogLayout()
	checkQuitRect(t, area, rect{W: m.width, H: m.height})
	for _, button := range []rect{cancelButton, quitButton} {
		checkQuitRect(t, button, area)
		if button.W <= 0 || button.H <= 0 {
			t.Fatalf("button has no area: %+v", button)
		}
	}
	if dx, dy := m.width-area.W-2*area.X, m.height-area.H-2*area.Y; dx < -1 || dx > 1 || dy < -1 || dy > 1 {
		t.Fatalf("dialog is not centered: %+v in %dx%d", area, m.width, m.height)
	}
	if cancelButton.X+cancelButton.W > quitButton.X {
		t.Fatal("Cancel must be left of Quit without overlap")
	}

	for _, selected := range []bool{false, true} {
		if selected {
			m.update(tea.KeyMsg{Type: tea.KeyRight})
		}
		scr := uv.NewScreenBuffer(m.width, m.height)
		newFake("X").draw(&scr, uv.Rect(0, 0, m.width, m.height))
		m.drawQuitDialog(&scr)
		text := quitScreenText(&scr, area)
		if !strings.Contains(text, "Quit tasker?") {
			t.Fatalf("dialog title missing:\n%s", text)
		}
		cancelText, quitText := quitScreenText(&scr, cancelButton), quitScreenText(&scr, quitButton)
		if !strings.Contains(cancelText, "Cancel") || !strings.Contains(quitText, "Quit") || strings.Contains(cancelText, "> Cancel <") == selected || strings.Contains(quitText, "> Quit <") != selected {
			t.Fatalf("selected=%v: Cancel=%q Quit=%q", selected, cancelText, quitText)
		}
		for y := 0; y < m.height; y++ {
			for x := 0; x < m.width; x++ {
				cell := scr.CellAt(x, y)
				if cell == nil || (cell.Content == "X") == area.contains(x, y) {
					t.Fatalf("overlay did not replace only its own area at (%d,%d)", x, y)
				}
			}
		}
		for _, pos := range []uv.Position{uv.Pos(area.X, area.Y), uv.Pos(area.X+area.W-1, area.Y), uv.Pos(area.X, area.Y+area.H-1), uv.Pos(area.X+area.W-1, area.Y+area.H-1)} {
			if c := scr.CellAt(pos.X, pos.Y); c.Content == "" || c.Content == " " {
				t.Fatalf("dialog border missing at %+v", pos)
			}
		}
		bg := scr.CellAt(area.X+1, area.Y+1).Style.Bg
		if bg == nil {
			t.Fatal("dialog has no background")
		}
		r, g, b, _ := bg.RGBA()
		if r >= 0x8000 || g >= 0x8000 || b >= 0x8000 {
			t.Fatal("dialog background is not dark")
		}
		cancelBG := scr.CellAt(cancelButton.X+cancelButton.W/2, cancelButton.Y+cancelButton.H/2).Style.Bg
		quitBG := scr.CellAt(quitButton.X+quitButton.W/2, quitButton.Y+quitButton.H/2).Style.Bg
		if cancelBG != nil && color.RGBAModel.Convert(cancelBG) != color.RGBAModel.Convert(bg) {
			t.Fatal("secondary Cancel button must be unfilled")
		}
		if quitBG == nil || color.RGBAModel.Convert(quitBG) == color.RGBAModel.Convert(bg) {
			t.Fatal("primary Quit button must stay filled regardless of focus")
		}
	}
}

func TestQuitDialogViewAndResize(t *testing.T) {
	for _, panes := range []int{0, 2} {
		t.Run(fmt.Sprintf("panes=%d", panes), func(t *testing.T) {
			m, _ := newTestTerminals(t, MaxFit, panes)
			m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
			m.update(tea.KeyMsg{Type: tea.KeyRight})
			for _, size := range []tea.WindowSizeMsg{
				{Width: 80, Height: 24}, {Width: 100, Height: 30}, {Width: 42, Height: 12},
				{Width: 12, Height: 5}, {Width: 3, Height: 3}, {Width: 1, Height: 1},
				{Width: 0, Height: 0}, {Width: 0, Height: 6}, {Width: 6, Height: 0},
				{Width: 80, Height: 24},
			} {
				m.update(size)
				if !m.quitDialog || !m.quitSelected || m.width != size.Width || m.height != size.Height {
					t.Fatalf("resize %+v was blocked or changed confirmation state", size)
				}
				view := ansi.Strip(m.view())
				if size.Width == 0 || size.Height == 0 {
					if view != "" {
						t.Fatalf("zero-size view = %q, want empty", view)
					}
					continue
				}
				lines := strings.Split(view, "\n")
				if len(lines) > size.Height {
					t.Fatalf("%dx%d view has %d lines", size.Width, size.Height, len(lines))
				}
				for i, line := range lines {
					if ansi.StringWidth(line) > size.Width {
						t.Fatalf("%dx%d view line %d exceeds window width: %q", size.Width, size.Height, i, line)
					}
				}
				if size.Width >= 42 && size.Height >= 12 {
					area, cancelButton, quitButton := m.quitDialogLayout()
					checkQuitRect(t, area, rect{W: size.Width, H: size.Height})
					checkQuitRect(t, cancelButton, area)
					checkQuitRect(t, quitButton, area)
					if !strings.Contains(view, "Quit tasker?") || !strings.Contains(view, "Cancel") || !strings.Contains(view, "> Quit <") {
						t.Fatalf("confirmation missing after resize to %+v:\n%s", size, view)
					}
				}
			}
		})
	}
}

func TestQuitDialogKeepsProcessingMessages(t *testing.T) {
	m, sessions := newTestTerminals(t, MaxFit, 2)
	tab := currentTab(m)
	m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	m.update(tea.KeyMsg{Type: tea.KeyRight})

	sessions[0].fill = "Z"
	m.update(outputMsg{})
	if view := ansi.Strip(m.view()); !strings.Contains(view, "ZZZ") || !strings.Contains(view, "Quit tasker?") {
		t.Fatalf("task output or confirmation missing:\n%s", view)
	}
	width, height := sessions[0].size()
	m.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if w, h := sessions[0].size(); w <= width || h <= height {
		t.Fatalf("pane resize was blocked: %dx%d -> %dx%d", width, height, w, h)
	}
	m.update(exitMsg{id: tab.panes[1].id})
	if !tab.panes[1].exited || m.runningCount() != 1 {
		t.Fatal("exit message was blocked by confirmation")
	}
	close(sessions[0].doneCh)
	m.update(outputMsg{})
	if !tab.panes[0].exited || m.runningCount() != 0 {
		t.Fatal("session exit was not synchronized while confirmation was open")
	}
	if !m.quitDialog || !m.quitSelected || len(tab.panes) != 2 || tab.focus != 0 {
		t.Fatal("output, resize, or exit changed confirmation state or removed panes")
	}
}

func TestQuitDialogSuppressesCursor(t *testing.T) {
	m, sessions := newCursorTerminals(t, 1)
	tab := currentTab(m)
	p := tab.panes[0]
	setPaneCursor(p, uv.Pos(0, 0), true)
	m.cursorOn = true
	if _, _, ok := m.activeCursor(); !ok {
		t.Fatal("test requires a visible active cursor")
	}

	drawCursor := func() bool {
		scr := uv.NewScreenBuffer(m.width, m.height)
		sessions[0].draw(&scr, uv.Rect(p.content.X, p.content.Y, p.content.W, p.content.H))
		cursorPane, pos, ok := m.cursorTarget(tab)
		m.drawCursor(cursorPane, pos, ok, &scr)
		return hasReverse(&scr, p.content)
	}
	if !drawCursor() {
		t.Fatal("cursor was not drawn before confirmation")
	}
	m.update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	if _, _, ok := m.activeCursor(); ok {
		t.Fatal("active cursor remains available behind confirmation")
	}
	m.cursorOn = true
	if drawCursor() {
		t.Fatal("cursor was drawn behind confirmation")
	}
	m.update(tea.KeyMsg{Type: tea.KeyEsc})
	if _, _, ok := m.activeCursor(); !ok {
		t.Fatal("active cursor was not restored after cancel")
	}
	m.cursorOn = true
	if !drawCursor() {
		t.Fatal("cursor was not restored after cancel")
	}
}

func assertQuitCommand(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("confirmation returned no quit command")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Fatalf("confirmation returned %T, want tea.QuitMsg", msg)
	}
}

func checkQuitRect(t *testing.T, r, bounds rect) {
	t.Helper()
	if r.W < 0 || r.H < 0 {
		t.Fatalf("negative dialog geometry: %+v", r)
	}
	if r.W == 0 || r.H == 0 {
		return
	}
	if r.X < bounds.X || r.Y < bounds.Y || r.X+r.W > bounds.X+bounds.W || r.Y+r.H > bounds.Y+bounds.H {
		t.Fatalf("dialog geometry %+v exceeds bounds %+v", r, bounds)
	}
}

func quitScreenText(scr *uv.ScreenBuffer, r rect) string {
	var text strings.Builder
	for y := r.Y; y < r.Y+r.H; y++ {
		if y > r.Y {
			text.WriteByte('\n')
		}
		for x := r.X; x < r.X+r.W; x++ {
			if cell := scr.CellAt(x, y); cell != nil && cell.Content != "" {
				text.WriteString(cell.Content)
			} else {
				text.WriteByte(' ')
			}
		}
	}
	return text.String()
}
