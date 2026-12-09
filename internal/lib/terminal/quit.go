package terminal

import (
	"image/color"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
)

func (t *Terminals) handleQuitKey(msg tea.KeyMsg) tea.Cmd {
	if msg.Alt || msg.Paste {
		return nil
	}

	switch msg.Type {
	case tea.KeyLeft:
		t.quitSelected = false
	case tea.KeyRight:
		t.quitSelected = true
	case tea.KeyEsc:
		t.quitDialog = false
	case tea.KeyEnter:
		if t.quitSelected {
			return tea.Quit
		}
		t.quitDialog = false
	}
	return nil
}

func (t *Terminals) handleQuitMouse(msg tea.MouseEvent) tea.Cmd {
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return nil
	}

	_, cancel, quit := t.quitDialogLayout()
	switch {
	case cancel.contains(msg.X, msg.Y):
		t.quitDialog = false
	case quit.contains(msg.X, msg.Y):
		return tea.Quit
	}
	return nil
}

// quitDialogLayout is shared by drawing and hit testing. Small windows omit
// nonessential text and clip buttons without changing the underlying PTY size.
func (t *Terminals) quitDialogLayout() (area, cancel, quit rect) {
	w, h := min(44, max(0, t.width)), min(9, max(0, t.height))
	area = rect{X: (t.width - w) / 2, Y: (t.height - h) / 2, W: w, H: h}
	if w < 6 || h < 3 {
		return area, cancel, quit
	}

	buttonWidth := (w - 4) / 2
	cancelW, quitW := min(10, buttonWidth), min(8, buttonWidth)
	x := area.X + (w-cancelW-quitW-2)/2
	y := area.Y + min(5, h-2)
	cancel = rect{X: x, Y: y, W: cancelW, H: 1}
	quit = rect{X: x + cancelW + 2, Y: y, W: quitW, H: 1}
	return area, cancel, quit
}

var (
	quitBackground = color.RGBA{R: 0x20, G: 0x20, B: 0x28, A: 0xFF}
	quitForeground = color.RGBA{R: 0xEE, G: 0xEE, B: 0xEE, A: 0xFF}
)

func (t *Terminals) drawQuitDialog(scr *uv.ScreenBuffer) {
	area, cancel, quit := t.quitDialogLayout()
	if area.W <= 0 || area.H <= 0 {
		return
	}

	base := uv.Style{Fg: quitForeground, Bg: quitBackground}
	border := uv.Style{Fg: separatorColor, Bg: quitBackground}
	set := func(x, y int, ch string, style uv.Style) {
		if !area.contains(x, y) {
			return
		}
		cell := uv.Cell{Content: ch, Width: 1, Style: style}
		scr.SetCell(x, y, &cell)
	}

	for y := area.Y; y < area.Y+area.H; y++ {
		for x := area.X; x < area.X+area.W; x++ {
			set(x, y, " ", base)
		}
	}

	x0, y0 := area.X, area.Y
	x1, y1 := x0+area.W-1, y0+area.H-1
	for x := x0; x <= x1; x++ {
		set(x, y0, "─", border)
		set(x, y1, "─", border)
	}
	for y := y0; y <= y1; y++ {
		set(x0, y, "│", border)
		set(x1, y, "│", border)
	}
	set(x0, y0, "┌", border)
	set(x1, y0, "┐", border)
	set(x0, y1, "└", border)
	set(x1, y1, "┘", border)

	// All dialog labels use single-column glyphs and stay inside their bounds.
	text := func(bounds rect, label string, style uv.Style) {
		x := bounds.X
		for _, r := range label {
			if x >= bounds.X+bounds.W {
				break
			}
			set(x, bounds.Y, string(r), style)
			x++
		}
	}
	center := func(y int, label string, style uv.Style) {
		x := x0 + max(1, (area.W-len([]rune(label)))/2)
		text(rect{X: x, Y: y, W: max(0, x1-x), H: 1}, label, style)
	}

	if area.H >= 4 {
		title := base
		title.Attrs = uv.AttrBold
		center(y0+1, "Quit tasker?", title)
	}
	if area.H >= 7 {
		center(y0+3, "Running tasks will be stopped.", base)
	}
	if area.H >= 9 {
		center(y0+7, "←/→ Select   Enter Confirm   Esc Cancel", base)
	}

	button := func(bounds rect, label string, primary, selected bool) {
		if bounds.W <= 0 || bounds.H <= 0 {
			return
		}
		style := base
		if primary {
			style.Bg = separatorColor
			style.Attrs = uv.AttrBold
		}
		label = " " + label + " "
		if selected {
			label = ">" + label + "<"
			style.Attrs |= uv.AttrBold
		} else {
			label = " " + label + " "
		}
		text(bounds, label, style)
	}
	button(cancel, "Cancel", false, !t.quitSelected)
	button(quit, "Quit", true, t.quitSelected)
}
