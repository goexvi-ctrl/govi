package engine

import "strings"

// The strings the terminal's cursor and editing keys send. nvi installs them
// as maps (cl/cl_term.c cl_term_init): in command mode each key's string is
// the vi command that does its work, and in text input the four arrows leave
// input, move and go back. They so act wherever maps do: also on keys that
// were not typed, such as an arrow in the right side of a map or in an @
// buffer (D517). Typed keys come from the host as events; the table here is
// for the rest.

// keyCommands is the vi command for each key (cl_term.c c_tklist).
var keyCommands = map[SpecialKey]string{
	KeyUp: "k", KeyDown: "j", KeyLeft: "h", KeyRight: "l",
	KeyHome: "^", KeyEnd: "$", KeyInsert: "i", KeyDelete: "x",
	KeyPageUp: "\x02", KeyPageDown: "\x06",
}

// xtermKeyStrings are the strings of an xterm, for a host that sets none: a
// GUI, where the maps come from a startup file made in a terminal.
var xtermKeyStrings = map[string]SpecialKey{
	"\x1bOA": KeyUp, "\x1bOB": KeyDown, "\x1bOC": KeyRight, "\x1bOD": KeyLeft,
	"\x1bOH": KeyHome, "\x1bOF": KeyEnd, "\x1b[2~": KeyInsert, "\x1b[3~": KeyDelete,
	"\x1b[5~": KeyPageUp, "\x1b[6~": KeyPageDown,
}

// SetKeyStrings gives the engine the strings that the terminal's description
// has for the cursor and editing keys (terminfo's kcuu1, khome and so on).
// Unlike SetTermKeys it must hold no other forms of a key: "^[OHello^[" in a
// map opens a line, unless ^[OH is the terminal's <Home>.
func (e *Engine) SetKeyStrings(keys map[string]SpecialKey) { e.keyStrings = keys }

// queuedKeyString returns the key string the queued keys rs begin with and
// the key it stands for, if keys are read mapped here.
func (e *Engine) queuedKeyString(rs []rune) (string, SpecialKey, bool) {
	if len(rs) < 2 || rs[0] != 0x1b || e.mapSuppressed() {
		return "", KeyNone, false
	}
	input := false
	switch e.scr.mode {
	case ModeCommand:
	case ModeInsert, ModeReplace, ModeExColon:
		input = true
	default:
		return "", KeyNone, false
	}
	keys := e.keyStrings
	if keys == nil {
		keys = xtermKeyStrings
	}
	const longest = 20 // cl_term.c: ts[20]
	s := string(rs[:min(len(rs), longest)])
	for seq, k := range keys {
		if !strings.HasPrefix(s, seq) {
			continue
		}
		switch k {
		case KeyUp, KeyDown, KeyLeft, KeyRight:
			return seq, k, true
		}
		return seq, k, !input // the others are no maps in text input
	}
	return "", KeyNone, false
}
