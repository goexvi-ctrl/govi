package engine

import (
	"strconv"
	"strings"
)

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

// keyMap returns the map whose left side is the keys held for a map and then
// the key ev, a key that is no character. nvi reads such a key as the string
// the terminal sends, so ":map ^V<PgUp> ..." maps it (D608). The host gives
// the key, not its string: the end of a left side is taken as a string for ev
// in any of the forms terminals use, so a startup file's maps work in a
// terminal of another type and in a GUI, too.
func (e *Engine) keyMap(ev KeyEvent) (lhs, rhs string, ok bool) {
	table := e.activeMapTable()
	if len(table) == 0 || e.mapSuppressed() {
		return "", "", false
	}
	held := pendingString(e.mapPending)
	for l, r := range table {
		// Of two forms of one key take the first, not a random one.
		seq, begins := strings.CutPrefix(l, held)
		if !begins || ok && l > lhs {
			continue
		}
		if k, isKey := parseKeyString(seq); isKey && k == ev {
			lhs, rhs, ok = l, r, true
		}
	}
	return lhs, rhs, ok
}

// mappedCommand returns the vi command that the key ev, typed in command mode,
// is to be read as, because there are maps it may begin: nvi's keys are maps
// to those commands, which are mapped again with remap, so ":map k 0jj" is
// for <Up> as well (D609). A map of the key itself comes first (keyMap). In
// text input nvi's arrows are maps as well, to <escape>, the motion and "a",
// but govi's move within the input (D223), whatever those are mapped to.
func (e *Engine) mappedCommand(ev KeyEvent) (KeyEvent, bool) {
	cmd := keyCommands[ev.Key]
	if cmd == "" || e.scr.mode != ModeCommand || e.mapSuppressed() || !e.scr.opts.Bool("remap") ||
		!beginsMap(e.scr.maps.command, cmd) {
		return ev, false
	}
	if _, _, ok := e.keyMap(ev); ok {
		return ev, false
	}
	if r := rune(cmd[0]); r < ' ' {
		return KeyEvent{Rune: r + 0x60, Mods: ModCtrl}, true
	} else {
		return KeyEvent{Rune: r}, true
	}
}

// beginsMap reports whether s begins a left side in table.
func beginsMap(table map[string]string, s string) bool {
	for lhs := range table {
		if strings.HasPrefix(lhs, s) {
			return true
		}
	}
	return false
}

var (
	// ss3Keys end <escape> O, and <escape> [ 1 ; m.
	ss3Keys = map[byte]KeyEvent{
		'A': {Key: KeyUp}, 'B': {Key: KeyDown}, 'C': {Key: KeyRight}, 'D': {Key: KeyLeft},
		'H': {Key: KeyHome}, 'F': {Key: KeyEnd},
		'P': {Key: KeyFunc, FuncN: 1}, 'Q': {Key: KeyFunc, FuncN: 2},
		'R': {Key: KeyFunc, FuncN: 3}, 'S': {Key: KeyFunc, FuncN: 4},
	}
	// csiKeys end <escape> [, in addition to those.
	csiKeys = map[byte]KeyEvent{
		'L': {Key: KeyInsert}, 'Z': {Key: KeyBacktab},
		'a': {Key: KeyUp, Mods: ModShift}, 'b': {Key: KeyDown, Mods: ModShift},
		'c': {Key: KeyRight, Mods: ModShift}, 'd': {Key: KeyLeft, Mods: ModShift},
	}
	// tildeKeys are the numbers in <escape> [ n ~.
	tildeKeys = map[int]KeyEvent{
		1: {Key: KeyHome}, 2: {Key: KeyInsert}, 3: {Key: KeyDelete}, 4: {Key: KeyEnd},
		5: {Key: KeyPageUp}, 6: {Key: KeyPageDown}, 7: {Key: KeyHome}, 8: {Key: KeyEnd},
	}
)

// tildeFuncKeys are the numbers of <F1>, <F2>, ... in <escape> [ n ~.
var tildeFuncKeys = []int{11, 12, 13, 14, 15, 17, 18, 19, 20, 21, 23, 24, 25, 26, 28, 29, 31, 32, 33, 34}

func init() {
	for i, n := range tildeFuncKeys {
		tildeKeys[n] = KeyEvent{Key: KeyFunc, FuncN: i + 1}
	}
}

// parseKeyString returns the key for which a terminal sends s: a cursor,
// editing or function key, in the forms of xterm and VT220, with the
// modifiers of xterm ("^[[1;2A" is Shift-Up).
func parseKeyString(s string) (KeyEvent, bool) {
	if len(s) < 3 || s[0] != 0x1b {
		return KeyEvent{}, false
	}
	final := s[len(s)-1]
	if s[1] == 'O' {
		k, ok := ss3Keys[final]
		return k, ok && len(s) == 3
	}
	if s[1] != '[' {
		return KeyEvent{}, false
	}
	params := s[2 : len(s)-1]
	if params == "" {
		if k, ok := csiKeys[final]; ok {
			return k, true
		}
		k, ok := ss3Keys[final]
		return k, ok
	}
	num, mod, modified := strings.Cut(params, ";")
	n, err := strconv.Atoi(num)
	if err != nil {
		return KeyEvent{}, false
	}
	var k KeyEvent
	var ok bool
	if final == '~' {
		k, ok = tildeKeys[n]
	} else if k, ok = ss3Keys[final]; n != 1 || !modified {
		ok = false
	}
	if modified {
		m, err := strconv.Atoi(mod)
		if err != nil || m < 1 || m > 16 {
			return KeyEvent{}, false
		}
		for bit, km := range []Mod{ModShift, ModAlt, ModCtrl} {
			if (m-1)>>bit&1 != 0 {
				k.Mods |= km
			}
		}
	}
	return k, ok
}
