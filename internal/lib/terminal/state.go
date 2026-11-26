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

		if changed && tab.singlePane {
			t.setSingleFocus(tab)
		}
	}
}

// markExited marks a terminal as exited but keeps the pane with its last
// contents. The focused pane stays focused even after finishing, so it can
// be restarted. A runID from an older run is ignored: the pane may already
// have been restarted. A zero runID means the pane was not started by launch
// (tests and directly added sessions) and is always accepted.
func (t *Terminals) markExited(id, runID int) {
	for _, tab := range t.tabs {
		for _, p := range tab.panes {
			if p.id != id {
				continue
			}
			if runID != 0 && p.runID != runID {
				return
			}

			p.exited = true
			if tab.singlePane {
				t.setSingleFocus(tab)
			}
			return
		}
	}
}

// restartPane replaces a finished session with a fresh one and starts it in
// the same pane. Called with stateMu held.
func (t *Terminals) restartPane(p *pane) {
	fresh := p.session.restart()
	if fresh == nil {
		return
	}

	p.session = fresh
	p.exited = false
	p.writeErr = false
	p.cursorOK = false
	if tp, ok := fresh.(titleProvider); ok {
		p.title = tp.terminalTitle()
	}

	t.relayout()
	t.launchLocked(p, fresh)
	t.signalRedraw()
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

// setSingleFocus syncs the input focus with the viewed pane. A finished pane
// stays focused so it can be restarted.
func (t *Terminals) setSingleFocus(tab *tab) {
	if tab.viewIndex >= 0 && tab.viewIndex < len(tab.panes) {
		tab.focus = tab.viewIndex
		return
	}

	tab.focus = -1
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
