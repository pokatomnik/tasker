package terminal

import (
	"context"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
)

// Terminals lays out terminals on the screen, switches focus with the mouse,
// and routes the keyboard to the active terminal. The pane area is outlined
// by an outer frame, separators are drawn between panes, and exited
// terminals remain on screen with their last contents. A finished pane can
// stay focused and be restarted. Panes are grouped into tabs that are created
// automatically once Config.MaxPanelsPerTab is reached.
//
// Lifecycle: New -> Add -> Run. Run creates the bubbletea program itself
// with mouse support enabled.
type Terminals struct {
	cfg           Config
	width, height int
	tabs          []*tab
	active        int
	tabScroll     int
	nextID        int

	mu      sync.Mutex
	send    func(tea.Msg)
	pending []tea.Msg

	// redraw is the "redraw the screen" signal. It does not block PTY readers:
	// the buffer holds one signal, and extra identical ones are dropped.
	redraw chan struct{}

	stateMu sync.Mutex
	wg      sync.WaitGroup

	// blinking is whether the cursor blink loop is running, cursorOn is the current phase.
	// Both fields are protected by stateMu.
	blinking bool
	cursorOn bool

	// Quit confirmation state, protected by stateMu. Cancel is selected by default.
	quitDialog   bool
	quitSelected bool

	lastWidth, lastHeight int
}

// New creates a terminals model with the given layout strategy
// and no limit on the number of panes per tab.
func New(str Strategy) *Terminals {
	return NewWithConfig(Config{Strategy: str})
}

// NewWithConfig creates a terminals model with the given configuration.
func NewWithConfig(cfg Config) *Terminals {
	return &Terminals{
		cfg:    cfg,
		active: 0,
		redraw: make(chan struct{}, 1),
	}
}

// Add adds a terminal and starts it. The pane goes into the last tab;
// if it is full (Config.MaxPanelsPerTab), a new one is created. The active
// tab is not changed, so adding does not hijack the view.
func (t *Terminals) Add(ctx context.Context, terminal *Terminal) *Terminals {
	p := t.addSession(terminal)

	t.stateMu.Lock()
	p.ctx = ctx
	t.launchLocked(p, terminal)
	t.stateMu.Unlock()

	// If Run is already started, the signal will make the model redraw.
	t.signalRedraw()

	return t
}

// launchLocked starts s for pane p. The exit message carries the run
// generation so a stale exit from a previous run cannot mark a restarted pane
// as finished. Called with stateMu held.
func (t *Terminals) launchLocked(p *pane, s session) {
	p.runID++
	runID := p.runID
	ctx := p.ctx

	t.wg.Go(func() {
		code, err := s.run(ctx, nil, outputWriter{t: t})
		t.emit(exitMsg{id: p.id, runID: runID, code: code, err: err})
	})
}

// Wait blocks until all running terminals finish.
func (t *Terminals) Wait() {
	t.wg.Wait()
}

// addSession adds an already prepared session. Used in tests to avoid
// starting a real process. Panes go into the last tab; when it is full,
// a new one is created. The active tab is not changed, so after starting
// with several panes the first tab is shown.
func (t *Terminals) addSession(s session) *pane {
	t.stateMu.Lock()
	defer t.stateMu.Unlock()

	t.syncExited()

	t.nextID++
	p := &pane{id: t.nextID, session: s, ctx: context.Background()}
	if tp, ok := s.(titleProvider); ok {
		p.title = tp.terminalTitle()
	}

	tab := t.lastTabLocked()
	if tab == nil || t.tabFullLocked(tab) {
		tab = t.newTabLocked()
	}

	hadRunning := false
	for _, existing := range tab.panes {
		if !existing.exited {
			hadRunning = true
			break
		}
	}

	idx := len(tab.panes)
	tab.panes = append(tab.panes, p)
	if !hadRunning || tab.focus < 0 || tab.focus >= idx {
		tab.focus = idx
		// In full-screen mode, the new active pane must also become
		// the viewed one.
		tab.viewIndex = idx
	}
	t.scrollToActive()
	t.relayout()

	return p
}

func (t *Terminals) newTabLocked() *tab {
	tab := &tab{focus: -1}
	t.tabs = append(t.tabs, tab)
	return tab
}

// lastTabLocked returns the last tab, or nil if there are no tabs.
func (t *Terminals) lastTabLocked() *tab {
	if len(t.tabs) == 0 {
		return nil
	}
	return t.tabs[len(t.tabs)-1]
}

// tabFullLocked reports whether the tab is filled up to MaxPanelsPerTab.
func (t *Terminals) tabFullLocked(tab *tab) bool {
	return t.cfg.MaxPanelsPerTab > 0 && len(tab.panes) >= t.cfg.MaxPanelsPerTab
}

// Focused returns the index of the focused terminal on the active tab,
// or -1 if the tab has no panes. The focused pane may have finished; in that
// case it stays focused so it can be restarted.
func (t *Terminals) Focused() int {
	t.stateMu.Lock()
	defer t.stateMu.Unlock()

	t.syncExited()
	if tab := t.activeTabLocked(); tab != nil {
		return tab.focus
	}
	return -1
}

func (t *Terminals) activeTabLocked() *tab {
	if t.active < 0 || t.active >= len(t.tabs) {
		return nil
	}
	return t.tabs[t.active]
}
