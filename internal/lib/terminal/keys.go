package terminal

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
)

const escByte = 0x1b

// specialKey describes the xterm encoding of a key that does not come from a
// rune or an ASCII control code.
//
// bubbletea v1 exposes modifiers in two ways: some key types already carry
// Shift/Ctrl (KeyShiftUp, KeyCtrlHome, ...), while Alt is reported separately.
// The xterm modifier parameter is 1 + shift + 2*alt + 4*ctrl.
type specialKey struct {
	final byte // final byte of a CSI sequence: 'A' for Up, '~' for numbered keys
	num   int  // numeric parameter for final '~'
	ss3   byte // final byte of the unmodified SS3 form (F1-F4)
	shift bool
	ctrl  bool
}

func csiKey(final byte, shift, ctrl bool) specialKey {
	return specialKey{final: final, shift: shift, ctrl: ctrl}
}

func tildeKey(num int, shift, ctrl bool) specialKey {
	return specialKey{final: '~', num: num, shift: shift, ctrl: ctrl}
}

// functionKey describes F1-F4: xterm uses the SS3 form without modifiers and
// the CSI form with the same final byte when a modifier is pressed.
func functionKey(final byte, shift, ctrl bool) specialKey {
	return specialKey{final: final, ss3: final, shift: shift, ctrl: ctrl}
}

// bytes returns the xterm sequence for the key with the given Alt state.
func (k specialKey) bytes(alt bool) []byte {
	mod := 1
	if k.shift {
		mod++
	}
	if alt {
		mod += 2
	}
	if k.ctrl {
		mod += 4
	}

	if k.final == '~' {
		seq := "\x1b[" + strconv.Itoa(k.num)
		if mod > 1 {
			seq += ";" + strconv.Itoa(mod)
		}
		return []byte(seq + "~")
	}

	if mod == 1 {
		if k.ss3 != 0 {
			return []byte{escByte, 'O', k.ss3}
		}
		return []byte{escByte, '[', k.final}
	}
	return []byte("\x1b[1;" + strconv.Itoa(mod) + string(k.final))
}

// specialKeys maps the key types bubbletea reports for non-control keys to
// their xterm encodings. Only these types can be produced by bubbletea v1;
// combinations it does not decode never reach the application.
var specialKeys = map[tea.KeyType]specialKey{
	// Arrows.
	tea.KeyUp:             csiKey('A', false, false),
	tea.KeyShiftUp:        csiKey('A', true, false),
	tea.KeyCtrlUp:         csiKey('A', false, true),
	tea.KeyCtrlShiftUp:    csiKey('A', true, true),
	tea.KeyDown:           csiKey('B', false, false),
	tea.KeyShiftDown:      csiKey('B', true, false),
	tea.KeyCtrlDown:       csiKey('B', false, true),
	tea.KeyCtrlShiftDown:  csiKey('B', true, true),
	tea.KeyRight:          csiKey('C', false, false),
	tea.KeyShiftRight:     csiKey('C', true, false),
	tea.KeyCtrlRight:      csiKey('C', false, true),
	tea.KeyCtrlShiftRight: csiKey('C', true, true),
	tea.KeyLeft:           csiKey('D', false, false),
	tea.KeyShiftLeft:      csiKey('D', true, false),
	tea.KeyCtrlLeft:       csiKey('D', false, true),
	tea.KeyCtrlShiftLeft:  csiKey('D', true, true),

	// Home and End.
	tea.KeyHome:          csiKey('H', false, false),
	tea.KeyShiftHome:     csiKey('H', true, false),
	tea.KeyCtrlHome:      csiKey('H', false, true),
	tea.KeyCtrlShiftHome: csiKey('H', true, true),
	tea.KeyEnd:           csiKey('F', false, false),
	tea.KeyShiftEnd:      csiKey('F', true, false),
	tea.KeyCtrlEnd:       csiKey('F', false, true),
	tea.KeyCtrlShiftEnd:  csiKey('F', true, true),

	// Page Up and Page Down.
	tea.KeyPgUp:       tildeKey(5, false, false),
	tea.KeyCtrlPgUp:   tildeKey(5, false, true),
	tea.KeyPgDown:     tildeKey(6, false, false),
	tea.KeyCtrlPgDown: tildeKey(6, false, true),

	// Insert and Delete. Bubble Tea v1 decodes Shift+Delete (CSI 3;2~) as
	// Alt+Insert, so such a key press is forwarded as the canonical Alt+Insert
	// (CSI 2;3~); the original sequence cannot be recovered from KeyMsg.
	tea.KeyInsert: tildeKey(2, false, false),
	tea.KeyDelete: tildeKey(3, false, false),

	// F1-F12.
	tea.KeyF1:  functionKey('P', false, false),
	tea.KeyF2:  functionKey('Q', false, false),
	tea.KeyF3:  functionKey('R', false, false),
	tea.KeyF4:  functionKey('S', false, false),
	tea.KeyF5:  tildeKey(15, false, false),
	tea.KeyF6:  tildeKey(17, false, false),
	tea.KeyF7:  tildeKey(18, false, false),
	tea.KeyF8:  tildeKey(19, false, false),
	tea.KeyF9:  tildeKey(20, false, false),
	tea.KeyF10: tildeKey(21, false, false),
	tea.KeyF11: tildeKey(23, false, false),
	tea.KeyF12: tildeKey(24, false, false),

	// F13-F20 are Shift+F1-F8 on xterm-compatible terminals.
	tea.KeyF13: functionKey('P', true, false),
	tea.KeyF14: functionKey('Q', true, false),
	tea.KeyF15: functionKey('R', true, false),
	tea.KeyF16: functionKey('S', true, false),
	tea.KeyF17: tildeKey(15, true, false),
	tea.KeyF18: tildeKey(17, true, false),
	tea.KeyF19: tildeKey(18, true, false),
	tea.KeyF20: tildeKey(19, true, false),
}

// keyBytes converts a bubbletea key into the byte sequence
// a regular terminal expects.
func keyBytes(k tea.KeyMsg) []byte {
	if len(k.Runes) > 0 {
		s := string(k.Runes)
		if k.Alt {
			s = "\x1b" + s
		}
		return []byte(s)
	}

	if spec, ok := specialKeys[k.Type]; ok {
		return spec.bytes(k.Alt)
	}

	switch k.Type {
	case tea.KeySpace:
		return altPrefix(k.Alt, []byte(" "))
	case tea.KeyEnter:
		return altPrefix(k.Alt, []byte("\r"))
	case tea.KeyTab:
		return altPrefix(k.Alt, []byte("\t"))
	case tea.KeyBackspace:
		return altPrefix(k.Alt, []byte{0x7f})
	case tea.KeyEsc:
		return altPrefix(k.Alt, []byte{escByte})
	case tea.KeyShiftTab:
		return altPrefix(k.Alt, []byte("\x1b[Z"))
	}

	// Control keys (Ctrl+A..Ctrl+Z, Ctrl+@, Ctrl+[, ...) are represented
	// by their ASCII code in bubbletea. Alt is sent as an ESC prefix, as
	// xterm does in 7-bit mode.
	if k.Type >= 0 && k.Type <= 31 {
		return altPrefix(k.Alt, []byte{byte(k.Type)})
	}

	return nil
}

// altPrefix prepends ESC when the Alt modifier is set.
func altPrefix(alt bool, b []byte) []byte {
	if !alt {
		return b
	}
	return append([]byte{escByte}, b...)
}
