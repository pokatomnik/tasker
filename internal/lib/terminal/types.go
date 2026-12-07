package terminal

import (
	"context"
	"io"

	uv "github.com/charmbracelet/ultraviolet"
)

// rect is a rectangle allocated to a terminal.
type rect struct {
	X, Y, W, H int
}

// contains reports whether the point (x, y) lies inside the rectangle.
// Coordinates are half-open: the right and bottom edges are not included.
func (r rect) contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// session is a running terminal managed by the model.
// The interface allows substituting a real PTY in tests.
type session interface {
	// write sends input to the running command.
	write(p []byte) (int, error)
	// resize reports the new terminal size.
	resize(width, height int)
	// draw renders the contents within the area rectangle without exceeding its bounds.
	draw(scr uv.Screen, area uv.Rectangle)
	// done is closed after the command finishes.
	done() <-chan struct{}
	// run starts the command and blocks until it finishes.
	run(ctx context.Context, rd io.Reader, wr io.Writer) (int, error)
	// restart returns a fresh session for the same command, or nil if the
	// session cannot be restarted.
	restart() session
}

// titleProvider is an optional session capability to report the title
// shown in the pane header. Implemented by Terminal; test sessions may
// implement it to exercise title rendering.
type titleProvider interface {
	terminalTitle() string
}

// cursorProvider is an optional session capability to report the emulator
// cursor position and whether it is visible. Implemented by Terminal; test
// sessions may not implement it, in which case the cursor is simply not
// drawn. Used to decide whether the blink loop should run.
type cursorProvider interface {
	cursor() (uv.Position, bool)
}

// cursorDrawer is an optional session capability to draw the contents and
// return the cursor from the same emulator frame, so the cursor is not
// overlaid on stale contents.
type cursorDrawer interface {
	drawWithCursor(scr uv.Screen, area uv.Rectangle) (uv.Position, bool)
}

// scroller is an optional session capability to scroll the visible pane
// content through the terminal's scrollback history. Positive line counts
// scroll up towards older output, negative ones scroll down; scrollToBottom
// returns to the live view.
type scroller interface {
	scrollBy(lines int)
	scrollToBottom()
}

type pane struct {
	id       int
	title    string
	session  session
	ctx      context.Context
	runID    int
	rect     rect
	header   rect
	content  rect
	ptyW     int
	ptyH     int
	exited   bool
	writeErr bool

	// Cursor snapshot from the last frame (filled in by view).
	cursorPos uv.Position
	cursorOK  bool
}

// tab is a group of panes on a single tab. Tabs are created automatically
// and never removed.
type tab struct {
	panes []*pane
	focus int

	viewIndex int

	compactMode bool
	singlePane  bool
	framed      bool
	layoutCount int
}

const (
	tabBarHeight = 1
	// outerInset is the frame (1) + its padding (1).
	outerInset = 2

	// Minimum usable pane content size at which the outer-frame mode
	// is enabled. Otherwise we stay in compact mode so as not to
	// shrink the PTY when the window grows.
	minPaneContentWidth  = 8
	minPaneContentHeight = 2
)
