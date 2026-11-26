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

	if i := t.paneAt(tab, m.X, m.Y); i >= 0 && !tab.panes[i].exited {
		tab.focus = i
	}
}

// handleKey sends the key to the active terminal. If no running
// terminals remain across all tabs, the application handles Ctrl+C itself.
func (t *Terminals) handleKey(msg tea.KeyMsg) tea.Cmd {
	t.syncExited()

	if t.runningCount() == 0 {
		if msg.Type == tea.KeyCtrlC {
			return tea.Quit
		}
		return nil
	}

	tab := t.activeTabLocked()
	if tab == nil {
		return nil
	}

	// View-only pane (exited process): don't send keys to the hidden
	// process.
	if tab.singlePane && tab.viewOnly {
		return nil
	}

	if tab.focus < 0 || tab.focus >= len(tab.panes) || tab.panes[tab.focus].exited {
		tab.focus = t.firstRunning(tab)
		if tab.singlePane {
			t.relayout()
		}
	}

	if tab.focus < 0 {
		return nil
	}

	p := tab.panes[tab.focus]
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
