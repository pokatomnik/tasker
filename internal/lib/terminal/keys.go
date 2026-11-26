package terminal

import tea "github.com/charmbracelet/bubbletea"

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

	switch k.Type {
	case tea.KeySpace:
		return []byte(" ")
	case tea.KeyEnter:
		return []byte("\r")
	case tea.KeyTab:
		return []byte("\t")
	case tea.KeyBackspace:
		return []byte{0x7f}
	case tea.KeyEsc:
		return []byte{0x1b}
	case tea.KeyShiftTab:
		return []byte("\x1b[Z")
	case tea.KeyUp:
		return []byte("\x1b[A")
	case tea.KeyDown:
		return []byte("\x1b[B")
	case tea.KeyRight:
		return []byte("\x1b[C")
	case tea.KeyLeft:
		return []byte("\x1b[D")
	case tea.KeyHome:
		return []byte("\x1b[H")
	case tea.KeyEnd:
		return []byte("\x1b[F")
	case tea.KeyPgUp:
		return []byte("\x1b[5~")
	case tea.KeyPgDown:
		return []byte("\x1b[6~")
	case tea.KeyDelete:
		return []byte("\x1b[3~")
	case tea.KeyInsert:
		return []byte("\x1b[2~")
	}

	// Control keys (Ctrl+A..Ctrl+Z, Ctrl+@, Ctrl+[, ...) are represented
	// by their ASCII code in bubbletea.
	if k.Type >= 0 && k.Type <= 31 {
		return []byte{byte(k.Type)}
	}
	if k.Type == tea.KeyCtrlQuestionMark {
		return []byte{0x7f}
	}

	return nil
}
