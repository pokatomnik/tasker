package terminal

import "strings"

// shortcut describes a single key combination supported by the application
// and its action. sep overrides the default " - " separator between the keys
// and the action.
type shortcut struct {
	keys   string
	action string
	sep    string
}

// shortcuts returns the list of supported combinations. This is the single
// source of truth for the hint in the tab bar, so the text does not diverge
// from actual behavior. The restart hint is shown only when the focused pane
// has finished, because that is the only state in which it works.
func (t *Terminals) shortcuts() []shortcut {
	items := make([]shortcut, 0, 3)
	if t.activePaneFinished() {
		items = append(items, shortcut{keys: "r", action: "Restart", sep: " -> "})
	}

	return append(items,
		shortcut{keys: "Ctrl+C", action: "Exit"},
		shortcut{keys: "Ctrl+Q", action: "Quit"},
	)
}

// activePaneFinished reports whether the focused pane on the active tab has
// finished. Called from the UI goroutine or with stateMu held.
func (t *Terminals) activePaneFinished() bool {
	tab := t.activeTabLocked()
	if tab == nil || tab.focus < 0 || tab.focus >= len(tab.panes) {
		return false
	}

	return tab.panes[tab.focus].exited
}

// shortcutHelp builds the hint string from the supported combinations.
func (t *Terminals) shortcutHelp() string {
	items := t.shortcuts()
	parts := make([]string, 0, len(items))
	for _, s := range items {
		sep := s.sep
		if sep == "" {
			sep = " - "
		}
		parts = append(parts, s.keys+sep+s.action)
	}
	return strings.Join(parts, "   ")
}
