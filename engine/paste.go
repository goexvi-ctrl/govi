package engine

// Pasted text. A host brackets what it knows to be a paste with PasteEvents
// (the terminal's bracketed paste) or gives it whole as a StringEvent
// (GoVi.app's Paste).
//
// A paste that starts in text input (insert or replace mode) goes into the
// buffer as it is: autoindent, wrapmargin, wraplen, showmatch, abbreviations
// and :map! do not act on it, and a control character in it is text, as if
// quoted with ^V, except that a <newline> ends the line and a <tab> is a tab.
// So a paste never ends the input, and none of it can run as a command. nvi
// has no notion of a paste and reads one as typed keys (D594).
//
// Anywhere else a paste is typed keys, so that pasted vi and ex commands run;
// only a <tab> pasted on the : line never starts file name completion.

// pasteState is what the engine does with the keys that arrive.
type pasteState uint8

const (
	pasteOff  pasteState = iota // the keys are typed
	pasteKeys                   // pasted, and read as typed keys
	pasteText                   // pasted into text input: literal text
)

// modPaste marks a KeyEvent as a character pasted into text input. The keys
// recorded for '.', a count and ^@ keep it, so a repeat is as literal as the
// paste was. Hosts never set it.
const modPaste Mod = 1 << 7

// setPaste starts or ends a paste. What the paste does is settled here, by
// the mode it starts in, and holds to its end.
func (e *Engine) setPaste(on bool) {
	e.pasteCR = false
	if !on {
		e.paste = pasteOff
		return
	}
	// A typed key held for a map cannot go on into the paste.
	for len(e.mapPending) > 0 && !e.Paused() {
		e.Input(TimeoutEvent{})
	}
	s := e.scr
	e.paste = pasteKeys
	if e.vi.inserting && (s.mode == ModeInsert || s.mode == ModeReplace) &&
		s.exInput == nil && s.subConfirm == nil {
		e.paste = pasteText
	}
}

// pasteRunes enters pasted characters as text. <CR>, <NL> and the pair of
// them each end one line. Once the input has ended (an interrupt), the rest
// of the paste is dropped: it must not run as commands.
func (e *Engine) pasteRunes(rs []rune) {
	m := e.vi
	if !m.inserting {
		return
	}
	evs := make([]KeyEvent, 0, len(rs))
	for _, r := range rs {
		pair := e.pasteCR && r == '\n'
		e.pasteCR = r == '\r'
		if pair {
			continue
		}
		if r == '\r' {
			r = '\n'
		}
		evs = append(evs, KeyEvent{Rune: r, Mods: modPaste})
	}
	if len(evs) == 0 {
		return
	}
	m.rec = append(m.rec, evs...)
	m.insertPaste(e, evs)
}

// pasteRun is how many events at the start of evs are pasted characters.
func pasteRun(evs []KeyEvent) int {
	n := 0
	for n < len(evs) && evs[n].Mods&modPaste != 0 {
		n++
	}
	return n
}

// insertPaste is insertKey for a run of pasted characters: each line of them
// goes in as one splice, with none of the processing of typed keys.
func (m *vimode) insertPaste(e *Engine, evs []KeyEvent) {
	s := e.scr
	if m.insMsg != "" {
		if s.msg == m.insMsg {
			s.msg, s.msgKind = "", MsgNone
		}
		m.insMsg = ""
	}
	// A pending ^V has nothing left to quote, and a ^X entry ends.
	if m.literalNext {
		m.literalNext = false
		m.phClear(e)
	}
	if m.hexMode {
		m.finishHex(e)
	}
	m.wmSkip, m.bsQuote, m.aiCarat = false, false, 0

	m.pasting = true
	for i := 0; i < len(evs); {
		if evs[i].Rune == '\n' {
			m.breakLine(e, false)
			m.insertText = append(m.insertText, '\n')
			i++
			continue
		}
		var text []rune
		for ; i < len(evs) && evs[i].Rune != '\n'; i++ {
			// beautify is there to keep control characters out.
			if r := evs[i].Rune; !m.beautifyDrops(e, r) {
				text = append(text, r)
			}
		}
		if len(text) == 0 {
			continue
		}
		// Blanks pasted onto an autoindent make one indent of the two,
		// which must stay as pasted when the input ends (aiResolve).
		if line := s.lineView(s.cursor.Line); m.aiCount > 0 && (text[0] == ' ' || text[0] == '\t') &&
			len(trimLeftBlanks(line[:clampIdx(s.cursor.Col, len(line))])) == 0 {
			m.aiCount = 0
		}
		m.insertRunes(e, text)
		m.insertText = append(m.insertText, text...)
	}
	m.pasting = false

	// A word pasted, in whole or in part, is not an abbreviation.
	if m.abState != abNotSet {
		m.abState = abNotWord
	}
	if !m.insReplay {
		m.insKeys = append(m.insKeys, evs...)
	}
	m.trackChangeGhost(e, evs[len(evs)-1])
	if !e.keysWaiting() {
		e.viPaintOnly(false)
	}
}
