package terminal

import (
	tea "github.com/charmbracelet/bubbletea"
)

// handleMouse switches tabs and focus on a left-button click.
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

// restartKey reports whether msg is the r/R restart shortcut. Alt and paste
// input are not treated as shortcuts.
func restartKey(msg tea.KeyMsg) bool {
	if msg.Alt || msg.Paste || msg.Type != tea.KeyRunes || len(msg.Runes) != 1 {
		return false
	}

	return msg.Runes[0] == 'r' || msg.Runes[0] == 'R'
}

// handleKey sends the key to the active terminal. A finished active pane
// reacts to the restart shortcut; if no running terminals remain, the
// application handles Ctrl+C itself.
func (t *Terminals) handleKey(msg tea.KeyMsg) tea.Cmd {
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
		}
		return nil
	}

	if p.content.W <= 0 || p.content.H <= 0 {
		// The pane is not visible (e.g. a window one line tall): don't
		// send input to an invisible PTY.
		return nil
	}

	if b := keyBytes(msg); len(b) > 0 {
		_, err := p.session.write(b)
		p.writeErr = err != nil
	}

	return nil
}
