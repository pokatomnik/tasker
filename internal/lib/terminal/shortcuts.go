package terminal

import "strings"

// shortcut describes a single key combination supported by the application
// and its action.
type shortcut struct {
	keys   string
	action string
}

// shortcuts returns the list of supported combinations. This is the single
// source of truth for the hint in the tab bar, so the text does not diverge
// from actual behavior. The method is declared on Terminals so the hint can
// be made context-dependent in the future (e.g. separately for a running and
// an exited pane).
func (t *Terminals) shortcuts() []shortcut {
	return []shortcut{
		{keys: "Ctrl+C", action: "Exit"},
	}
}

// shortcutHelp builds the hint string from the supported combinations.
func (t *Terminals) shortcutHelp() string {
	items := t.shortcuts()
	parts := make([]string, 0, len(items))
	for _, s := range items {
		parts = append(parts, s.keys+" - "+s.action)
	}
	return strings.Join(parts, "   ")
}
