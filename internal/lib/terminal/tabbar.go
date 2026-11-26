package terminal

import (
	"image/color"
	"strconv"

	uv "github.com/charmbracelet/ultraviolet"
)

type tabLabel struct {
	index int
	x     int
	width int
}

// helpColor is the dark-gray color of the keyboard shortcut hint.
var helpColor = color.RGBA{R: 0x66, G: 0x66, B: 0x66, A: 0xFF}

// showHelp reports whether the keyboard shortcut hint fits in the tab bar
// line. The help must not displace tabs that fit entirely without it, so in
// that case it is hidden.
func (t *Terminals) showHelp() bool {
	n := len([]rune(t.shortcutHelp()))
	if n <= 0 || n+1 >= t.width {
		return false
	}

	if total := t.totalTabWidth(); total <= t.width && total > t.width-n-1 {
		return false
	}

	return true
}

// tabBarWidth is the line width available to tabs, accounting for the hint on the right.
func (t *Terminals) tabBarWidth() int {
	if t.showHelp() {
		return t.width - len([]rune(t.shortcutHelp())) - 1
	}
	return t.width
}

// drawShortcutHelp draws the keyboard shortcut hint aligned to the right
// edge of the tab bar.
func (t *Terminals) drawShortcutHelp(scr *uv.ScreenBuffer) {
	if !t.showHelp() {
		return
	}

	runes := []rune(t.shortcutHelp())
	x := t.width - len(runes)
	if x < 0 {
		return
	}

	for i, r := range runes {
		cell := uv.Cell{Content: string(r), Width: 1, Style: uv.Style{Fg: helpColor}}
		scr.SetCell(x+i, 0, &cell)
	}
}

// tabLabels computes the positions of tabs in the top line. The window
// position is set by tabScroll; when overflowing, it can be changed with the mouse wheel.
func (t *Terminals) tabText(index int) string {
	if index == t.active {
		return "[" + strconv.Itoa(index+1) + "]"
	}
	return " " + strconv.Itoa(index+1) + " "
}

func (t *Terminals) tabLabels() []tabLabel {
	barW := t.tabBarWidth()
	if barW <= 0 || t.height <= 0 || len(t.tabs) == 0 {
		return nil
	}

	total := t.totalTabWidth()
	start := 0
	if total > barW && t.tabScroll > 0 {
		start = min(t.tabScroll, len(t.tabs)-1)
	}

	labels := make([]tabLabel, 0, len(t.tabs))
	x := 0
	for i := start; i < len(t.tabs); i++ {
		if x >= barW {
			break
		}

		text := []rune(t.tabText(i))
		w := len(text)
		if x+w > barW {
			w = barW - x
		}
		if w <= 0 {
			break
		}

		labels = append(labels, tabLabel{index: i, x: x, width: w})
		x += len(text)
	}

	return labels
}

func (t *Terminals) totalTabWidth() int {
	total := 0
	for i := range t.tabs {
		total += len(strconv.Itoa(i+1)) + 2
	}
	return total
}

func (t *Terminals) clampTabScroll() {
	if t.tabScroll < 0 {
		t.tabScroll = 0
	}
	if t.tabScroll >= len(t.tabs) {
		t.tabScroll = len(t.tabs) - 1
	}
	if t.totalTabWidth() <= t.tabBarWidth() {
		t.tabScroll = 0
	}
	if t.tabScroll < 0 {
		t.tabScroll = 0
	}
}

// scrollToActive shifts the tab window so the active tab is visible.
func (t *Terminals) scrollToActive() {
	if len(t.tabs) == 0 {
		t.tabScroll = 0
		return
	}

	if t.totalTabWidth() <= t.tabBarWidth() {
		t.tabScroll = 0
		return
	}

	if t.tabScroll > t.active {
		t.tabScroll = t.active
	}

	for t.tabScroll < t.active && !t.tabVisible(t.active) {
		t.tabScroll++
	}

	t.clampTabScroll()
}

func (t *Terminals) tabVisible(index int) bool {
	full := len(strconv.Itoa(index+1)) + 2
	need := min(full, t.tabBarWidth())

	for _, label := range t.tabLabels() {
		if label.index == index {
			return label.width >= need
		}
	}
	return false
}

func (t *Terminals) tabAt(x int) int {
	for _, label := range t.tabLabels() {
		if x >= label.x && x < label.x+label.width {
			return label.index
		}
	}
	return -1
}

func (t *Terminals) drawTabBar(scr *uv.ScreenBuffer) {
	for _, label := range t.tabLabels() {
		text := t.tabText(label.index)
		runes := []rune(text)

		// If the label takes a single column, show the last digit of the
		// tab number (for both the active and inactive tab).
		if label.width == 1 {
			digits := strconv.Itoa(label.index + 1)
			runes = []rune(digits[len(digits)-1:])
		}

		for i, r := range runes {
			if i >= label.width {
				break
			}
			cell := uv.Cell{Content: string(r), Width: 1}
			scr.SetCell(label.x+i, 0, &cell)
		}
	}
}
