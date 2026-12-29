package tcell

import (
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// escDecodeDelay is how long the tcell decoder holds a lone <escape> before
// it gives up on a key sequence and reports the key (tcell input.go: the
// seqTimeout timer). The engine's escapetime wait for the rest of a split
// sequence starts that much later, so it is taken off (D373).
const escDecodeDelay = 60 * time.Millisecond

// termKeySeqs are the key sequences the tcell decoder turns into cursor,
// editing and function keys when their bytes arrive together (tcell
// input.go csiAllKeys, ss3Keys and the CSI ~ keys). They are given to the
// engine (SetTermKeys) for a sequence whose bytes come apart, after the
// decoder has already reported the <escape>: nvi matches its terminal's key
// strings as maps, timed by escapetime (cl/cl_term.c, common/key.c), D373.
var termKeySeqs = map[string]tc.Key{
	"\x1b[A": tc.KeyUp, "\x1b[B": tc.KeyDown, "\x1b[C": tc.KeyRight, "\x1b[D": tc.KeyLeft,
	"\x1b[H": tc.KeyHome, "\x1b[F": tc.KeyEnd, "\x1b[L": tc.KeyInsert,
	"\x1bOA": tc.KeyUp, "\x1bOB": tc.KeyDown, "\x1bOC": tc.KeyRight, "\x1bOD": tc.KeyLeft,
	"\x1bOH": tc.KeyHome, "\x1bOF": tc.KeyEnd,
	"\x1bOP": tc.KeyF1, "\x1bOQ": tc.KeyF2, "\x1bOR": tc.KeyF3, "\x1bOS": tc.KeyF4,
	"\x1b[1~": tc.KeyHome, "\x1b[2~": tc.KeyInsert, "\x1b[3~": tc.KeyDelete,
	"\x1b[4~": tc.KeyEnd, "\x1b[5~": tc.KeyPgUp, "\x1b[6~": tc.KeyPgDn,
	"\x1b[7~": tc.KeyHome, "\x1b[8~": tc.KeyEnd,
	"\x1b[11~": tc.KeyF1, "\x1b[12~": tc.KeyF2, "\x1b[13~": tc.KeyF3, "\x1b[14~": tc.KeyF4,
	"\x1b[15~": tc.KeyF5, "\x1b[17~": tc.KeyF6, "\x1b[18~": tc.KeyF7, "\x1b[19~": tc.KeyF8,
	"\x1b[20~": tc.KeyF9, "\x1b[21~": tc.KeyF10, "\x1b[23~": tc.KeyF11, "\x1b[24~": tc.KeyF12,
}

// termKeys is termKeySeqs as engine key events.
func termKeys() map[string]engine.KeyEvent {
	m := make(map[string]engine.KeyEvent, len(termKeySeqs))
	for seq, k := range termKeySeqs {
		if ev, ok := translateKey(tc.NewEventKey(k, 0, tc.ModNone)).(engine.KeyEvent); ok {
			m[seq] = ev
		}
	}
	return m
}

// terminfoKeys are the indexes among terminfo's strings (term.h) of the keys
// nvi looks up there (cl/cl_term.c).
var terminfoKeys = map[int]engine.SpecialKey{
	59: engine.KeyDelete, 61: engine.KeyDown, 76: engine.KeyHome, 77: engine.KeyInsert,
	79: engine.KeyLeft, 81: engine.KeyPageDown, 82: engine.KeyPageUp, 83: engine.KeyRight,
	87: engine.KeyUp, 164: engine.KeyEnd,
}

// keyStrings is what terminal type term sends for those keys, in the mode the
// screen puts it in; nil if the type is not known. Unlike termKeySeqs it has
// one form of each key (D517).
func keyStrings(term string) map[string]engine.SpecialKey {
	data := terminfoEntry(term)
	if data == nil {
		return nil
	}
	m := map[string]engine.SpecialKey{}
	for n, k := range terminfoKeys {
		if s := terminfoString(data, n); len(s) > 1 && s[0] == 0x1b {
			m[s] = k
		}
	}
	return m
}

// mapWait is how long to wait for another key while the engine holds keys
// for a possible map or terminal key sequence: MapTimeout, less the time the
// decoder already held the <escape> when that is the only key held
// (escDecodeDelay). 0 means wait for the next key however long it takes.
func mapWait(e *engine.Engine) time.Duration {
	d := e.MapTimeout()
	if d > 0 && e.MapPendingEscape() {
		d = max(d-escDecodeDelay, time.Millisecond)
	}
	return d
}

// matchWait is how long a showmatch flash lasts: matchtime tenths of a
// second. 0 means it lasts until the next key (nvi v_txt.c txt_showmatch
// waits matchtime*100 ms, and cl_read takes a 0 timeout as none, D370).
func matchWait(e *engine.Engine) time.Duration {
	return time.Duration(e.MatchTime()) * 100 * time.Millisecond
}

// KeysTypedAhead reports whether keys the terminal sent are already read
// and waiting behind the one the engine is handling (engine
// TypeaheadReporter; nvi KEYS_WAITING).
func (f *Frontend) KeysTypedAhead() bool {
	if f.batchPos < len(f.batch) {
		for _, ev := range f.batch[f.batchPos:] {
			if _, ok := ev.(*tc.EventKey); ok {
				return true
			}
		}
	}
	return len(f.events) > 0
}
