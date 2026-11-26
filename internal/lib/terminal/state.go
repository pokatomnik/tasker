package terminal

// syncExited syncs state with exited sessions so that Ctrl+C and mouse
// clicks don't rely on stale data before exitMsg is delivered.
func (t *Terminals) syncExited() {
	for _, tab := range t.tabs {
		changed := false
		for _, p := range tab.panes {
			if p.exited {
				continue
			}
			select {
			case <-p.session.done():
				p.exited = true
				changed = true
			default:
			}
		}

		if !changed {
			continue
		}

		if tab.singlePane {
			t.setSingleFocus(tab)
		} else if tab.focus >= 0 && tab.focus < len(tab.panes) && tab.panes[tab.focus].exited {
			tab.focus = t.nextRunning(tab, tab.focus)
		}
	}
}

// markExited marks a terminal as exited but keeps the pane with its last
// contents. If the active terminal exited, focus moves to any still
// running one.
func (t *Terminals) markExited(id int) {
	for _, tab := range t.tabs {
		for i, p := range tab.panes {
			if p.id != id {
				continue
			}

			p.exited = true
			if tab.singlePane {
				t.setSingleFocus(tab)
			} else if tab.focus == i {
				tab.focus = t.nextRunning(tab, i)
			}
			return
		}
	}
}

func (t *Terminals) runningCount() int {
	n := 0
	for _, tab := range t.tabs {
		for _, p := range tab.panes {
			if !p.exited {
				n++
			}
		}
	}
	return n
}

func (t *Terminals) nextRunning(tab *tab, from int) int {
	n := len(tab.panes)
	for k := 1; k <= n; k++ {
		i := (from + k) % n
		if !tab.panes[i].exited {
			return i
		}
	}
	return -1
}

// nextPane returns the index of the next pane for full-screen mode.
func (t *Terminals) nextPane(tab *tab, from int) int {
	if len(tab.panes) == 0 {
		return -1
	}
	if from < 0 || from >= len(tab.panes) {
		return 0
	}
	return (from + 1) % len(tab.panes)
}

// setSingleFocus syncs the input focus with the viewed pane.
// If the pane has exited, read-only mode is enabled.
func (t *Terminals) setSingleFocus(tab *tab) {
	if tab.viewIndex >= 0 && tab.viewIndex < len(tab.panes) && !tab.panes[tab.viewIndex].exited {
		tab.focus = tab.viewIndex
		tab.viewOnly = false
		return
	}

	tab.focus = -1
	tab.viewOnly = true
}

// singleIndex chooses the pane for full-screen mode.
func (t *Terminals) singleIndex(tab *tab) int {
	if tab.focus >= 0 && tab.focus < len(tab.panes) {
		return tab.focus
	}
	if i := t.firstRunning(tab); i >= 0 {
		return i
	}
	if len(tab.panes) > 0 {
		return 0
	}
	return -1
}

func (t *Terminals) firstRunning(tab *tab) int {
	for i, p := range tab.panes {
		if !p.exited {
			return i
		}
	}
	return -1
}
