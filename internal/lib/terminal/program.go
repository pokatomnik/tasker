package terminal

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Run starts the bubbletea application and blocks until exit.
// Mouse support is enabled automatically so clicks switch focus
// and tabs.
func (t *Terminals) Run(ctx context.Context) error {
	p := tea.NewProgram(
		&model{terms: t},
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
		tea.WithContext(ctx),
	)
	t.setSender(p.Send)

	// Redraws are sent from a separate goroutine so a slow UI does not
	// block PTY output reading (Program.Send blocks until the event loop
	// picks up the message).
	stopRedraw := make(chan struct{})
	defer close(stopRedraw)
	go t.forwardRedraw(stopRedraw, p, t.ensureRedraw())

	_, err := p.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

// forwardRedraw turns non-blocking redraw signals into messages that
// bubbletea picks up. The goroutine may block in Send without interfering
// with PTY read loops.
func (t *Terminals) forwardRedraw(stop <-chan struct{}, p *tea.Program, redraw <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-redraw:
			p.Send(outputMsg{})
		}
	}
}

// signalRedraw requests a screen redraw without blocking. If a signal is
// already pending, repeated calls add nothing.
func (t *Terminals) signalRedraw() {
	ch := t.ensureRedraw()
	select {
	case ch <- struct{}{}:
	default:
	}
}

// ensureRedraw returns the redraw signal channel, creating it if
// necessary. Constructors initialize it in advance; lazy initialization
// protects a zero-value Terminals from losing signals.
func (t *Terminals) ensureRedraw() chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.redraw == nil {
		t.redraw = make(chan struct{}, 1)
	}
	return t.redraw
}

// setSender sets the message delivery function for the bubbletea program.
func (t *Terminals) setSender(send func(tea.Msg)) {
	t.mu.Lock()
	t.send = send
	t.mu.Unlock()
}
func (t *Terminals) init() tea.Cmd {
	t.mu.Lock()
	pending := t.pending
	t.pending = nil
	t.mu.Unlock()

	if len(pending) == 0 {
		return nil
	}

	cmds := make([]tea.Cmd, 0, len(pending))
	for _, msg := range pending {
		msg := msg
		cmds = append(cmds, func() tea.Msg { return msg })
	}

	return tea.Batch(cmds...)
}

func (t *Terminals) update(msg tea.Msg) tea.Cmd {
	t.stateMu.Lock()
	defer t.stateMu.Unlock()

	t.syncExited()

	if _, ok := msg.(blinkMsg); ok {
		return t.blinkTick()
	}

	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		t.width, t.height = msg.Width, msg.Height
		t.scrollToActive()
		t.relayout()
	case tea.MouseMsg:
		if t.quitDialog {
			cmd = t.handleQuitMouse(tea.MouseEvent(msg))
		} else {
			t.handleMouse(tea.MouseEvent(msg))
		}
	case tea.KeyMsg:
		cmd = t.handleKey(msg)
	case outputMsg:
		// The output has already been parsed by the emulator in Terminal.pump;
		// the message is needed so bubbletea redraws the screen.
	case exitMsg:
		t.markExited(msg.id, msg.runID)
	}

	// Output or a focus change may have made the cursor visible: start
	// blinking if it is not already running.
	return tea.Batch(cmd, t.startBlink())
}

// blinkInterval is the blink period for the active pane's cursor.
const blinkInterval = 500 * time.Millisecond

// blinkMsg toggles the visible phase of the blinking cursor.
type blinkMsg struct{}

// startBlink starts the cursor blink loop if it is needed and not yet running.
// Called with stateMu held.
func (t *Terminals) startBlink() tea.Cmd {
	if t.blinking {
		return nil
	}
	if _, _, ok := t.activeCursor(); !ok {
		return nil
	}
	t.blinking = true
	t.cursorOn = true
	return blinkTickCmd()
}

// blinkTick toggles the blink phase and schedules the next tick. If the cursor
// has become invisible (focus left the active pane or the application hid it),
// the loop stops. Called with stateMu held.
func (t *Terminals) blinkTick() tea.Cmd {
	if _, _, ok := t.activeCursor(); !ok {
		t.blinking = false
		t.cursorOn = false
		return nil
	}
	t.cursorOn = !t.cursorOn
	return blinkTickCmd()
}

func blinkTickCmd() tea.Cmd {
	return tea.Tick(blinkInterval, func(time.Time) tea.Msg { return blinkMsg{} })
}

// model hides tea.Model inside the package: Terminals does not expose
// bubbletea types externally.
type model struct {
	terms *Terminals
}

func (m *model) Init() tea.Cmd {
	return m.terms.init()
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, m.terms.update(msg)
}

func (m *model) View() string {
	return m.terms.view()
}
func (t *Terminals) emit(msg tea.Msg) {
	t.mu.Lock()
	send := t.send
	if send == nil {
		// The terminal may exit before the program starts: save the message
		// so the pane can be marked exited after Run starts.
		if _, ok := msg.(exitMsg); ok {
			t.pending = append(t.pending, msg)
		}
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()

	send(msg)
}

// outputWriter requests a screen redraw when new PTY output appears.
type outputWriter struct {
	t *Terminals
}

func (w outputWriter) Write(p []byte) (int, error) {
	w.t.signalRedraw()
	return len(p), nil
}

type outputMsg struct{}

type exitMsg struct {
	id    int
	runID int
	code  int
	err   error
}
