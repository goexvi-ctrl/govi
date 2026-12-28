package tcell

import (
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// The terminal's bracketed paste. The terminal sends pasteBegin, the text and
// pasteEnd, and tcell gives an EventPaste for each of the two and key events
// for the text. tcell reads the text as it reads typed input, though: an
// <escape> in it may start a key sequence or a report, which can swallow the
// end of the paste too, and a ^C is taken for the interrupt key. So pasteFilter
// hides the control characters of a paste from tcell, and handleEvent brings
// them back (D594).
const (
	pasteBegin = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// pasteIdle is how long the terminal must have sent nothing inside a paste
// for an <escape> or a ^C on its own to be a typed key.
const pasteIdle = time.Second

// pasteCtrlBase and pasteDel stand for the control characters of a paste, on
// the way through tcell: U+FDD0 to U+FDEF for 0x00 to 0x1f, and U+FFFE for
// 0x7f. Unicode keeps these for use inside a program; no text has them.
const (
	pasteCtrlBase = 0xfdd0
	pasteDel      = 0xfffe
)

// pasteChar returns the character r stands for, itself unless it is one that
// pasteFilter put in the place of a control character.
func pasteChar(r rune) rune {
	switch {
	case r >= pasteCtrlBase && r < pasteCtrlBase+0x20:
		return r - pasteCtrlBase
	case r == pasteDel:
		return 0x7f
	}
	return r
}

// pasteFilter follows the terminal's input for pastes.
type pasteFilter struct {
	on    bool // inside a paste
	match int  // how much of the next pasteBegin or pasteEnd has been read
}

// feed appends the input b to dst as tcell is to see it. The start of what
// may be a pasteEnd is held until the rest comes. Outside a paste nothing is
// changed or held.
func (p *pasteFilter) feed(dst, b []byte) []byte {
	for _, c := range b {
		if p.on {
			if c == pasteEnd[p.match] {
				if p.match++; p.match == len(pasteEnd) {
					p.on, p.match = false, 0
					dst = append(dst, pasteEnd...)
				}
				continue
			}
			dst = p.release(dst)
			if c == pasteEnd[0] {
				p.match = 1
				continue
			}
			dst = appendPasted(dst, c)
			continue
		}
		dst = append(dst, c)
		if c != pasteBegin[p.match] {
			p.match = 0
			if c != pasteBegin[0] {
				continue
			}
		}
		if p.match++; p.match == len(pasteBegin) {
			p.on, p.match = true, 0
		}
	}
	return dst
}

// release appends what was held as a possible pasteEnd: it is pasted text.
func (p *pasteFilter) release(dst []byte) []byte {
	for i := range p.match {
		dst = appendPasted(dst, pasteEnd[i])
	}
	p.match = 0
	return dst
}

// end ends a paste whose pasteEnd has not come, if there is one.
func (p *pasteFilter) end(dst []byte) []byte {
	if !p.on {
		p.match = 0
		return dst
	}
	dst = append(p.release(dst), pasteEnd...)
	p.on = false
	return dst
}

// typed reports whether b, read after the terminal had sent nothing for
// idle, is a key typed in a paste that never ended: an <escape> or a ^C on
// its own. Without this a lost pasteEnd would leave the user in text input
// with no key that ends it.
func (p *pasteFilter) typed(b []byte, idle time.Duration) bool {
	return p.on && idle >= pasteIdle && len(b) == 1 && (b[0] == 0x1b || b[0] == 0x03)
}

// appendPasted appends the pasted byte c. <tab>, <newline> and <return> are
// single keys to tcell, and stay.
func appendPasted(dst []byte, c byte) []byte {
	switch {
	case c == 0x7f:
		return append(dst, string(rune(pasteDel))...)
	case c < 0x20 && c != '\t' && c != '\n' && c != '\r':
		return append(dst, string(rune(pasteCtrlBase+int(c)))...)
	}
	return append(dst, c)
}

// syncPaste tells the engine that a paste has started or ended. It is called
// before each key too: readAheadBytes may have read the end of a paste while
// the engine was running a command.
func (f *Frontend) syncPaste() {
	if f.pasting != f.engPasting {
		f.engPasting = f.pasting
		f.eng.Input(engine.PasteEvent{Start: f.pasting})
	}
}

// lostPasteEnd is the event to keep when evs, input the editor has not seen,
// is dropped: the end of a paste, if evs had
// its start or its end.
func lostPasteEnd(evs []tc.Event) []tc.Event {
	for _, ev := range evs {
		if _, ok := ev.(*tc.EventPaste); ok {
			return []tc.Event{tc.NewEventPaste(false)}
		}
	}
	return nil
}
