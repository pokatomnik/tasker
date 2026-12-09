package terminal

import (
	tea "github.com/charmbracelet/bubbletea"
)

// handleMouse switches tabs and focus on a left-button click and scrolls the
// focused pane on a wheel event.
func (t *Terminals) handleMouse(m tea.MouseEvent) {
	if m.Y < tabBarHeight && m.IsWheel() {
		switch m.Button {
		case tea.MouseButtonWheelDown, tea.MouseButtonWheelRight:
			t.tabScroll++
		case tea.MouseButtonWheelUp, tea.MouseButtonWheelLeft:
			t.tabScroll--
		}
		t.clampTabScroll()
		return
	}

	if m.IsWheel() {
		t.scrollFocused(m)
		return
	}

	if m.Action != tea.MouseActionPress || m.Button != tea.MouseButtonLeft {
		return
	}

	t.syncExited()

	if m.Y < tabBarHeight {
		if idx := t.tabAt(m.X); idx >= 0 {
			t.active = idx
			t.scrollToActive()
		}
		return
	}

	tab := t.activeTabLocked()
	if tab == nil {
		return
	}

	// In full-screen mode a single pane is visible; a click switches the view.
	if tab.singlePane {
		tab.viewIndex = t.nextPane(tab, tab.viewIndex)
		t.setSingleFocus(tab)
		t.relayout()
		return
	}

	if i := t.paneAt(tab, m.X, m.Y); i >= 0 {
		tab.focus = i
	}
}

// wheelScrollLines is how many lines one mouse wheel notch scrolls.
const wheelScrollLines = 3

// scrollFocused scrolls the focused pane when the wheel event happened over
// it. Events over other panes are ignored: only the active terminal scrolls.
func (t *Terminals) scrollFocused(m tea.MouseEvent) {
	tab := t.activeTabLocked()
	if tab == nil || tab.focus < 0 || tab.focus >= len(tab.panes) {
		return
	}

	p := tab.panes[tab.focus]
	if !p.rect.contains(m.X, m.Y) {
		return
	}

	switch m.Button {
	case tea.MouseButtonWheelUp:
		t.scrollPane(p, wheelScrollLines)
	case tea.MouseButtonWheelDown:
		t.scrollPane(p, -wheelScrollLines)
	}
}

// scrollPane scrolls the pane contents if the session supports it and the
// pane is visible.
func (t *Terminals) scrollPane(p *pane, lines int) {
	s, ok := p.session.(scroller)
	if !ok || lines == 0 || p.content.W <= 0 || p.content.H <= 0 {
		return
	}

	s.scrollBy(lines)
}

// scrollPage scrolls the pane by a page in the given direction: 1 is up
// (older output), -1 is down. One line is kept for context.
func (t *Terminals) scrollPage(p *pane, direction int) {
	t.scrollPane(p, direction*max(1, p.content.H-1))
}

// scrollDirection returns the scroll direction for a key that scrolls the
// pane instead of being sent to the task, or 0 if the key is not a scroll key.
// Ctrl+PgUp/Ctrl+PgDn always scroll. Plain PgUp/PgDn do it only for a finished
// pane, because a running task may use them; it receives no input when
// finished anyway.
func scrollDirection(msg tea.KeyMsg, finished bool) int {
	if msg.Alt {
		return 0
	}

	switch msg.Type {
	case tea.KeyCtrlPgUp:
		return 1
	case tea.KeyCtrlPgDown:
		return -1
	case tea.KeyPgUp:
		if finished {
			return 1
		}
	case tea.KeyPgDown:
		if finished {
			return -1
		}
	}

	return 0
}

// restartKey reports whether msg is the r/R restart shortcut. Alt and paste
// input are not treated as shortcuts.
func restartKey(msg tea.KeyMsg) bool {
	if msg.Alt || msg.Paste || msg.Type != tea.KeyRunes || len(msg.Runes) != 1 {
		return false
	}

	return msg.Runes[0] == 'r' || msg.Runes[0] == 'R'
}

// handleKey handles global quit confirmation before routing input to the
// active terminal. A finished pane reacts to restart and scroll keys; if no
// running terminals remain, the application handles Ctrl+C itself.
func (t *Terminals) handleKey(msg tea.KeyMsg) tea.Cmd {
	if t.quitDialog {
		return t.handleQuitKey(msg)
	}
	if msg.Type == tea.KeyCtrlQ && !msg.Alt && !msg.Paste {
		t.quitDialog = true
		t.quitSelected = false
		return nil
	}

	t.syncExited()

	if t.runningCount() == 0 && msg.Type == tea.KeyCtrlC {
		return tea.Quit
	}

	tab := t.activeTabLocked()
	if tab == nil {
		return nil
	}

	if tab.focus < 0 || tab.focus >= len(tab.panes) {
		return nil
	}

	p := tab.panes[tab.focus]
	if p.exited {
		if restartKey(msg) {
			t.restartPane(p)
			return nil
		}
		if dir := scrollDirection(msg, true); dir != 0 {
			t.scrollPage(p, dir)
		}
		return nil
	}

	if dir := scrollDirection(msg, false); dir != 0 {
		t.scrollPage(p, dir)
		return nil
	}

	if p.content.W <= 0 || p.content.H <= 0 {
		// The pane is not visible (e.g. a window one line tall): don't
		// send input to an invisible PTY.
		return nil
	}

	if b := keyBytes(msg); len(b) > 0 {
		// Typing returns the view to the live output, as terminal
		// emulators do, so the task's reaction is visible.
		if s, ok := p.session.(scroller); ok {
			s.scrollToBottom()
		}

		_, err := p.session.write(b)
		p.writeErr = err != nil
	}

	return nil
}
