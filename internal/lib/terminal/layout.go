package terminal

import (
	"math"
)

func (t *Terminals) paneAt(tab *tab, x, y int) int {
	for i, p := range tab.panes {
		if p.rect.contains(x, y) {
			return i
		}
	}
	return -1
}
func (t *Terminals) relayout() {
	grew := t.width >= t.lastWidth && t.height >= t.lastHeight

	for _, tab := range t.tabs {
		t.relayoutTab(tab, grew)
	}

	t.lastWidth, t.lastHeight = t.width, t.height
}

func (t *Terminals) relayoutTab(tab *tab, grew bool) {
	panelHeight := t.height - tabBarHeight
	if t.width <= 0 || panelHeight <= 0 {
		for _, p := range tab.panes {
			p.rect = rect{}
			p.header = rect{}
			p.content = rect{}
		}
		tab.compactMode = true
		tab.singlePane = false
		tab.framed = false
		tab.layoutCount = len(tab.panes)
		return
	}

	prevPTY := make([]rect, len(tab.panes))
	for i, p := range tab.panes {
		prevPTY[i] = rect{X: 0, Y: 0, W: p.ptyW, H: p.ptyH}
	}

	sameCount := tab.layoutCount == len(tab.panes)
	wasFramed := tab.framed

	framed := t.framedArea()
	useFrame := framed.W > 0 && framed.H > 0
	tab.framed = useFrame

	compact := t.width < 12 || panelHeight < 5
	var rects []rect

	if useFrame {
		rects = layoutIn(t.cfg.Strategy, framed, len(tab.panes))
		t.assignRects(tab, rects)

		if !compact {
			for i := range tab.panes {
				inner := t.decoratedRect(tab, i)
				// inner includes the header line, so the content
				// must be 1 smaller.
				if inner.W < minPaneContentWidth || inner.H < minPaneContentHeight+1 {
					compact = true
					break
				}

				// When the window grows, don't enable the frame if it would
				// shrink the content area already given to the PTY.
				if grew && sameCount && !wasFramed {
					cand := rect{X: inner.X, Y: inner.Y + 1, W: inner.W, H: inner.H - 1}
					prev := prevPTY[i]
					if prev.W > 0 && prev.H > 0 && (cand.W < prev.W || cand.H < prev.H) {
						compact = true
						break
					}
				}
			}
		}
	}

	if !useFrame || compact {
		area := t.panelArea()
		rects = layoutIn(t.cfg.Strategy, area, len(tab.panes))
		t.assignRects(tab, rects)
		tab.framed = false
		compact = true
	}

	tab.compactMode = compact

	// If a pane got no space at all, show the active one
	// full-screen under the tabs: a click switches the view, the input
	// focus stays unchanged.
	wasSingle := tab.singlePane
	tab.singlePane = false
	for i := range tab.panes {
		if i >= len(rects) {
			break
		}
		if rects[i].W <= 0 || rects[i].H <= 0 {
			tab.singlePane = true
			break
		}
	}

	if tab.singlePane {
		tab.framed = false
		if !wasSingle || tab.viewIndex < 0 || tab.viewIndex >= len(tab.panes) {
			tab.viewIndex = t.singleIndex(tab)
		}
		t.setSingleFocus(tab)

		area := t.panelArea()
		idx := tab.viewIndex
		for i, p := range tab.panes {
			if i == idx {
				p.rect = area
			} else {
				p.rect = rect{}
			}
		}
		tab.compactMode = panelHeight <= 1
	} else if tab.focus < 0 || tab.focus >= len(tab.panes) || tab.panes[tab.focus].exited {
		// Left full-screen mode: if the focus pointed to an exited
		// (viewed) pane, return it to a running one so that the indicator
		// and input reception match before the next key.
		tab.focus = t.firstRunning(tab)
		tab.viewOnly = false
	}

	for i := range tab.panes {
		inner := t.innerRect(tab, i)

		p := tab.panes[i]
		headerHeight := 0
		if !tab.compactMode && inner.H > 0 {
			headerHeight = 1
		}

		p.header = rect{X: inner.X, Y: inner.Y, W: inner.W, H: headerHeight}
		p.content = rect{X: inner.X, Y: inner.Y + headerHeight, W: inner.W, H: inner.H - headerHeight}
		// Don't resize exited panes: otherwise their last screen
		// would be irreversibly truncated when the window shrinks.
		if !p.exited && p.content.W > 0 && p.content.H > 0 {
			p.session.resize(p.content.W, p.content.H)
			p.ptyW, p.ptyH = p.content.W, p.content.H
		}
	}

	tab.layoutCount = len(tab.panes)
}

func (t *Terminals) panelArea() rect {
	return rect{X: 0, Y: tabBarHeight, W: t.width, H: t.height - tabBarHeight}
}

func (t *Terminals) framedArea() rect {
	return rect{
		X: outerInset,
		Y: tabBarHeight + outerInset,
		W: t.width - 2*outerInset,
		H: t.height - tabBarHeight - 2*outerInset,
	}
}

func (t *Terminals) layoutArea(tab *tab) rect {
	if tab.framed {
		return t.framedArea()
	}
	return t.panelArea()
}

func layoutIn(str Strategy, area rect, n int) []rect {
	rects := layout(str, area.W, area.H, n)
	for i := range rects {
		rects[i].X += area.X
		rects[i].Y += area.Y
	}
	return rects
}

func (t *Terminals) assignRects(tab *tab, rects []rect) {
	for i, p := range tab.panes {
		if i >= len(rects) {
			break
		}
		p.rect = rects[i]
	}
}

// innerRect computes the pane area with 1 cell of padding from the separators.
// A separator is drawn on the border and belongs to the right (bottom) pane,
// so the padding differs slightly between sides.
func (t *Terminals) innerRect(tab *tab, i int) rect {
	if tab.compactMode {
		return tab.panes[i].rect
	}

	return t.decoratedRect(tab, i)
}

// decoratedRect computes the pane area with padding from the separators and
// the header, ignoring compact mode.
func (t *Terminals) decoratedRect(tab *tab, i int) rect {
	r := tab.panes[i].rect
	x, y, w, h := r.X, r.Y, r.W, r.H

	if t.hasNeighborLeft(tab, i) {
		x += 2
		w -= 2
	}
	if t.hasNeighborRight(tab, i) {
		w--
	}
	if t.hasNeighborTop(tab, i) {
		y += 2
		h -= 2
	}
	if t.hasNeighborBottom(tab, i) {
		h--
	}

	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}

	return rect{X: x, Y: y, W: w, H: h}
}

func (t *Terminals) hasNeighborLeft(tab *tab, i int) bool {
	r := tab.panes[i].rect
	area := t.layoutArea(tab)
	if r.X <= area.X {
		return false
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		if t.paneAt(tab, r.X-1, y) != i {
			return true
		}
	}
	return false
}

func (t *Terminals) hasNeighborRight(tab *tab, i int) bool {
	r := tab.panes[i].rect
	area := t.layoutArea(tab)
	if r.X+r.W >= area.X+area.W {
		return false
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		if t.paneAt(tab, r.X+r.W, y) != i {
			return true
		}
	}
	return false
}

func (t *Terminals) hasNeighborTop(tab *tab, i int) bool {
	r := tab.panes[i].rect
	area := t.layoutArea(tab)
	if r.Y <= area.Y {
		return false
	}
	for x := r.X; x < r.X+r.W; x++ {
		if t.paneAt(tab, x, r.Y-1) != i {
			return true
		}
	}
	return false
}

func (t *Terminals) hasNeighborBottom(tab *tab, i int) bool {
	r := tab.panes[i].rect
	area := t.layoutArea(tab)
	if r.Y+r.H >= area.Y+area.H {
		return false
	}
	for x := r.X; x < r.X+r.W; x++ {
		if t.paneAt(tab, x, r.Y+r.H) != i {
			return true
		}
	}
	return false
}

// layout computes rectangles for n terminals.
func layout(str Strategy, width, height, n int) []rect {
	if n <= 0 || width <= 0 || height <= 0 {
		return nil
	}

	if str == MaxFit {
		return maxFit(width, height, n)
	}

	return halvesLayout(width, height, n)
}

// halvesLayout successively splits the last added terminal
// exactly in half, alternating vertical and horizontal splits.
func halvesLayout(width, height, n int) []rect {
	rects := make([]rect, 0, n)
	rects = append(rects, rect{X: 0, Y: 0, W: width, H: height})

	for i := 1; i < n; i++ {
		last := rects[len(rects)-1]

		if i%2 == 1 {
			keep, rest := splitSize(last.W)
			rects[len(rects)-1] = rect{X: last.X, Y: last.Y, W: keep, H: last.H}
			rects = append(rects, rect{X: last.X + keep, Y: last.Y, W: rest, H: last.H})
		} else {
			keep, rest := splitSize(last.H)
			rects[len(rects)-1] = rect{X: last.X, Y: last.Y, W: last.W, H: keep}
			rects = append(rects, rect{X: last.X, Y: last.Y + keep, W: last.W, H: rest})
		}
	}

	return rects
}

// splitSize divides size in half. For an odd size the larger part
// goes to the existing terminal.
func splitSize(size int) (keep, rest int) {
	if size < 2 {
		return size, 0
	}

	keep = (size + 1) / 2
	return keep, size - keep
}

// maxFit lays out terminals in a grid, stretching an incomplete last row
// across the full screen width.
func maxFit(width, height, n int) []rect {
	cols := int(math.Ceil(math.Sqrt(float64(n))))
	if cols < 1 {
		cols = 1
	}
	rows := (n + cols - 1) / cols

	heights := splitEvenly(height, rows)
	rects := make([]rect, 0, n)

	y := 0
	for r := 0; r < rows; r++ {
		count := min(cols, n-r*cols)
		widths := splitEvenly(width, count)

		x := 0
		for c := range count {
			rects = append(rects, rect{X: x, Y: y, W: widths[c], H: heights[r]})
			x += widths[c]
		}

		y += heights[r]
	}

	return rects
}

func splitEvenly(total, parts int) []int {
	if parts <= 0 {
		return nil
	}

	base := total / parts
	rem := total % parts
	out := make([]int, parts)
	for i := range out {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}

	return out
}
