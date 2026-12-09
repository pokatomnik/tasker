package terminal

import (
	"image/color"
	"strings"
	"unicode"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func (t *Terminals) view() string {
	t.stateMu.Lock()
	defer t.stateMu.Unlock()

	t.syncExited()

	if t.width <= 0 || t.height <= 0 || (len(t.tabs) == 0 && !t.quitDialog) {
		return ""
	}

	scr := uv.NewScreenBuffer(t.width, t.height)
	t.drawTabBar(&scr)
	t.drawShortcutHelp(&scr)

	tab := t.activeTabLocked()
	if tab != nil {
		for _, p := range tab.panes {
			if p.content.W <= 0 || p.content.H <= 0 {
				continue
			}

			area := uv.Rect(p.content.X, p.content.Y, p.content.W, p.content.H)
			if drawer, ok := p.session.(cursorDrawer); ok {
				// The contents and cursor are taken from the same emulator frame.
				p.cursorPos, p.cursorOK = drawer.drawWithCursor(&scr, area)
			} else {
				p.session.draw(&scr, area)
				p.cursorOK = false
			}
		}

		cursorPane, cursorPos, cursorOK := t.cursorTarget(tab)
		t.drawPaneStatus(tab, &scr)
		t.drawCursor(cursorPane, cursorPos, cursorOK, &scr)
		t.drawInputError(tab, &scr)
		t.drawOuterFrame(tab, &scr)
		t.drawSeparators(tab, &scr)
	}

	if t.quitDialog {
		t.drawQuitDialog(&scr)
	}

	return scr.Render()
}

// separatorColor is the purple color of the separators.
var separatorColor = color.RGBA{R: 0x9D, G: 0x4E, B: 0xFF, A: 0xFF}

// maxTitleLength is the maximum number of characters of a pane title shown
// in the header. Longer titles are shortened to maxTitleLength-3 characters
// followed by "...".
const maxTitleLength = 10

// drawPaneStatus labels panes: exited ones as (Finished), the active one as
// (Active). A pane can be both: when the focused pane has finished it keeps
// the focus so it can be restarted, and the combined status (Active, Finished)
// is shown. The pane title,
// if any, is shown before the labels and also on a running inactive pane that
// has no label. If the header is too narrow, the title is dropped and then a
// short marker * is drawn instead of the labels.
func (t *Terminals) drawPaneStatus(tab *tab, scr *uv.ScreenBuffer) {
	for i, p := range tab.panes {
		if p.header.W <= 0 || p.header.H <= 0 {
			continue
		}

		var label string
		switch {
		case i == tab.focus && p.exited:
			label = "(Active, Finished)"
		case i == tab.focus:
			label = "(Active)"
		case p.exited:
			label = "(Finished)"
		}

		text := paneHeaderText(p.title, label)
		if text == "" {
			continue
		}

		// The lost-input marker (!) is drawn in the first cell of the active
		// pane's header, so leave room for it.
		x0 := p.header.X
		if i == tab.focus && p.writeErr {
			x0++
		}
		w := p.header.X + p.header.W - x0

		// Narrow header: drop the title first, then fall back to a short marker.
		// A pane without a label (a running inactive one) is left empty.
		textWidth := ansi.StringWidth(text)
		if textWidth > w {
			text = label
			textWidth = ansi.StringWidth(text)
		}
		if textWidth > w {
			text = "*"
			textWidth = 1
		}
		if text == "" || textWidth > w {
			continue
		}

		// Center by display columns, not runes: wide glyphs occupy two columns
		// and combining marks occupy none.
		start := x0 + (w-textWidth)/2
		drawHeaderText(scr, start, p.header.Y, p.header.X+p.header.W, text)
	}
}

// drawHeaderText writes text starting at column x, clipped to end. Iteration is
// done by grapheme clusters so that measuring with ansi.StringWidth and drawing
// advance by the same number of columns, including wide and combining glyphs.
func drawHeaderText(scr *uv.ScreenBuffer, x, y, end int, text string) {
	prevX := -1
	for len(text) > 0 {
		cluster, cw := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		text = text[len(cluster):]

		if cw == 0 {
			// Attach a zero-width cluster (e.g. a combining mark) to the previous cell.
			if prevX >= 0 {
				if c := scr.CellAt(prevX, y); c != nil {
					c = c.Clone()
					c.Content += cluster
					scr.SetCell(prevX, y, c)
				}
			}
			continue
		}

		if x+cw > end {
			return
		}
		cell := uv.Cell{Content: cluster, Width: cw}
		scr.SetCell(x, y, &cell)
		prevX = x
		x += cw
	}
}

// paneHeaderText builds the header text from the title and the status label.
// An empty title leaves just the label; an empty label leaves just the title.
func paneHeaderText(title, label string) string {
	title = truncateTitle(sanitizeTitle(title))
	switch {
	case title == "":
		return label
	case label == "":
		return title
	default:
		return title + " " + label
	}
}

// sanitizeTitle makes the title safe for a single header line: control
// characters (including newlines and tabs) are replaced with spaces.
func sanitizeTitle(title string) string {
	if !strings.ContainsFunc(title, unicode.IsControl) {
		return title
	}

	var b strings.Builder
	b.Grow(len(title))
	for _, r := range title {
		if unicode.IsControl(r) {
			r = ' '
		}
		b.WriteRune(r)
	}
	return b.String()
}

// truncateTitle shortens the title to maxTitleLength characters: it keeps the
// first maxTitleLength-3 characters and appends "...".
func truncateTitle(title string) string {
	runes := []rune(title)
	if len(runes) <= maxTitleLength-3 {
		return title
	}
	return string(runes[:maxTitleLength-3]) + "..."
}

// activeCursor returns the active pane and the position of a cursor that can
// be drawn. The cursor is not shown for exited panes, for a cursor hidden by
// the application, or for a position outside the pane content. The check is
// shared by drawing and blink scheduling. Called with stateMu held.
func (t *Terminals) activeCursor() (*pane, uv.Position, bool) {
	if t.quitDialog {
		return nil, uv.Position{}, false
	}

	tab := t.activeTabLocked()
	if tab == nil || tab.focus < 0 || tab.focus >= len(tab.panes) {
		return nil, uv.Position{}, false
	}

	p := tab.panes[tab.focus]
	if p.exited || p.content.W <= 0 || p.content.H <= 0 {
		return nil, uv.Position{}, false
	}

	provider, ok := p.session.(cursorProvider)
	if !ok {
		return nil, uv.Position{}, false
	}

	pos, visible := provider.cursor()
	if !visible || pos.X < 0 || pos.Y < 0 || pos.X >= p.content.W || pos.Y >= p.content.H {
		return nil, uv.Position{}, false
	}

	return p, pos, true
}

// cursorTarget selects the pane and the cursor snapshot to draw:
// only an active non-exited pane with a visible cursor from the current frame.
// Called with stateMu held.
func (t *Terminals) cursorTarget(tab *tab) (*pane, uv.Position, bool) {
	if tab.focus < 0 || tab.focus >= len(tab.panes) {
		return nil, uv.Position{}, false
	}

	p := tab.panes[tab.focus]
	if p.exited || p.content.W <= 0 || p.content.H <= 0 || !p.cursorOK {
		return nil, uv.Position{}, false
	}

	return p, p.cursorPos, true
}

// drawCursor draws the blinking cursor on the active pane using the current
// frame snapshot. The cursor is visible only when the emulator shows it:
// full-screen applications hide it, while those awaiting input leave it
// visible. The cursor is drawn in reverse video over the pane content and
// does not go beyond its bounds.
func (t *Terminals) drawCursor(p *pane, pos uv.Position, ok bool, scr *uv.ScreenBuffer) {
	if t.quitDialog || !t.cursorOn || !ok || p == nil {
		return
	}
	if p.exited || pos.X < 0 || pos.Y < 0 || pos.X >= p.content.W || pos.Y >= p.content.H {
		return
	}

	x, y := p.content.X+pos.X, p.content.Y+pos.Y

	// If the position landed in the second cell of a wide glyph, invert
	// the lead cell: otherwise SetCell would destroy the glyph.
	cell := scr.CellAt(x, y)
	if cell != nil && cell.Width == 0 {
		for lead := x - 1; lead >= p.content.X; lead-- {
			c := scr.CellAt(lead, y)
			if c != nil && c.Width > 1 && lead+c.Width > x {
				x = lead
				break
			}
		}
		cell = scr.CellAt(x, y)
	}

	if cell == nil || cell.Width <= 0 {
		return
	}

	// XOR, not OR: the cursor must also be visible on an already inverted cell
	// (e.g. on the application's selected text).
	cell = cell.Clone()
	cell.Style.Attrs ^= uv.AttrReverse
	scr.SetCell(x, y, cell)
}

// drawInputError shows a short marker for lost input. In normal mode it is
// placed at the start of the header line; in compact mode, in the first
// cell of the content, so it is visible without a header.
func (t *Terminals) drawInputError(tab *tab, scr *uv.ScreenBuffer) {
	if tab.focus < 0 || tab.focus >= len(tab.panes) {
		return
	}

	p := tab.panes[tab.focus]
	if !p.writeErr {
		return
	}

	x, y := p.content.X, p.content.Y
	if p.header.H > 0 {
		x, y = p.header.X, p.header.Y
	}

	if x < 0 || x >= t.width || y < 0 || y >= t.height {
		return
	}

	cell := uv.Cell{Content: "!", Width: 1}
	scr.SetCell(x, y, &cell)
}

// drawSeparators draws lines on the boundaries between adjacent terminals.
func (t *Terminals) drawSeparators(tab *tab, scr *uv.ScreenBuffer) {
	if tab.compactMode {
		return
	}

	area := t.layoutArea(tab)

	sep := make([][]bool, t.height)
	for y := range sep {
		sep[y] = make([]bool, t.width)
	}

	for y := area.Y; y < area.Y+area.H; y++ {
		for x := area.X; x < area.X+area.W; x++ {
			cur := t.paneAt(tab, x, y)
			if x > area.X && t.paneAt(tab, x-1, y) != cur {
				sep[y][x] = true
			}
			if y > area.Y && t.paneAt(tab, x, y-1) != cur {
				sep[y][x] = true
			}
		}
	}

	// Internal separators that reach the edge of the pane area
	// are continued through the padding up to the outer frame.
	topJ := make([]bool, t.width)
	bottomJ := make([]bool, t.width)
	leftJ := make([]bool, t.height)
	rightJ := make([]bool, t.height)

	if tab.framed {
		lastY := area.Y + area.H - 1
		lastX := area.X + area.W - 1

		for x := area.X; x < area.X+area.W; x++ {
			if sep[area.Y][x] {
				for y := tabBarHeight + 1; y < area.Y; y++ {
					sep[y][x] = true
				}
				topJ[x] = true
			}
			if sep[lastY][x] {
				for y := lastY + 1; y < t.height-1; y++ {
					sep[y][x] = true
				}
				bottomJ[x] = true
			}
		}

		for y := area.Y; y < area.Y+area.H; y++ {
			if sep[y][area.X] {
				for x := 1; x < area.X; x++ {
					sep[y][x] = true
				}
				leftJ[y] = true
			}
			if sep[y][lastX] {
				for x := lastX + 1; x < t.width-1; x++ {
					sep[y][x] = true
				}
				rightJ[y] = true
			}
		}
	}

	minX, maxX := area.X, area.X+area.W-1
	minY, maxY := area.Y, area.Y+area.H-1
	if tab.framed {
		// Include the padding between the pane area and the outer frame.
		minX, maxX = 0, t.width-1
		minY, maxY = tabBarHeight+1, t.height-2
	}

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if !sep[y][x] {
				continue
			}

			left := x > 0 && sep[y][x-1]
			right := x+1 < t.width && sep[y][x+1]
			up := y > 0 && sep[y-1][x]
			down := y+1 < t.height && sep[y+1][x]

			cell := uv.Cell{
				Content: separatorChar(left, right, up, down),
				Width:   1,
				Style:   uv.Style{Fg: separatorColor},
			}
			scr.SetCell(x, y, &cell)
		}
	}

	set := func(x, y int, ch string) {
		if x < 0 || x >= t.width || y < 0 || y >= t.height {
			return
		}
		cell := uv.Cell{Content: ch, Width: 1, Style: uv.Style{Fg: separatorColor}}
		scr.SetCell(x, y, &cell)
	}

	for x, ok := range topJ {
		if ok {
			set(x, tabBarHeight, "┬")
		}
	}
	for x, ok := range bottomJ {
		if ok {
			set(x, t.height-1, "┴")
		}
	}
	for y, ok := range leftJ {
		if ok {
			set(0, y, "├")
		}
	}
	for y, ok := range rightJ {
		if ok {
			set(t.width-1, y, "┤")
		}
	}
}

// drawOuterFrame draws the outer frame around the pane area.
func (t *Terminals) drawOuterFrame(tab *tab, scr *uv.ScreenBuffer) {
	if !tab.framed {
		return
	}

	area := t.panelArea()
	if area.W < 2 || area.H < 2 {
		return
	}

	set := func(x, y int, ch string) {
		if x < 0 || x >= t.width || y < 0 || y >= t.height {
			return
		}
		cell := uv.Cell{Content: ch, Width: 1, Style: uv.Style{Fg: separatorColor}}
		scr.SetCell(x, y, &cell)
	}

	x0, y0 := area.X, area.Y
	x1, y1 := area.X+area.W-1, area.Y+area.H-1

	for x := x0; x <= x1; x++ {
		set(x, y0, "─")
		set(x, y1, "─")
	}
	for y := y0; y <= y1; y++ {
		set(x0, y, "│")
		set(x1, y, "│")
	}

	set(x0, y0, "┌")
	set(x1, y0, "┐")
	set(x0, y1, "└")
	set(x1, y1, "┘")
}

func separatorChar(left, right, up, down bool) string {
	switch {
	case left && right && up && down:
		return "┼"
	case left && right && up:
		return "┴"
	case left && right && down:
		return "┬"
	case left && up && down:
		return "┤"
	case right && up && down:
		return "├"
	case left && right:
		return "─"
	case up && down:
		return "│"
	case left && down:
		return "┐"
	case left && up:
		return "┘"
	case right && down:
		return "┌"
	case right && up:
		return "└"
	case left || right:
		return "─"
	case up || down:
		return "│"
	default:
		return "│"
	}
}
