package engine

import (
	"slices"
	"unicode/utf8"

	"govi/engine/buffer"
)

// noOrig marks an overtyped slot that had no original character (R-mode typing
// past the original end of line, i.e. an append); backspace there deletes rather
// than restores.
const noOrig = rune(-1)

// Insert and replace mode. Entered from command-mode commands (i I a A o O c R
// s S), exited with ESC. Buffer edits happen through the screen primitives
// inside the change bracket opened when insert began, so the whole insertion is
// one undo unit.

// enterInsert opens a change and starts insert/replace mode at pos.
func (e *Engine) enterInsert(m *vimode, pos Pos, replace bool, cmd rune) {
	e.beginChange()
	m.startInsert(e, pos, replace, cmd)
}

// startInsert begins insert/replace mode without opening a change bracket; the
// caller (e.g. the c operator) has already opened one.
func (m *vimode) startInsert(e *Engine, pos Pos, replace bool, cmd rune) {
	s := e.scr
	m.inserting = true
	m.replaceMode = replace
	m.insertText = m.insertText[:0]
	m.overtyped = m.overtyped[:0]
	m.insBreaks = m.insBreaks[:0]
	m.insKeys = m.insKeys[:0]
	m.abState, m.abSkipRecord = e.abStart(), false
	m.bsQuote, m.wmSkip, m.phLen, s.phOn = false, false, 0, 0
	m.insertCmd = cmd
	m.insertCount = effCount(m.count)
	m.count, m.haveCount = 0, false
	s.cursor = pos
	s.mode = ModeInsert
	if replace {
		s.mode = ModeReplace
	}
	s.showModeLabel = insertShowMode(cmd, replace)
	s.insDirty = s.dirty()
	s.ghost.clear()
	s.clampCursor()
	// v_txt paints as text input starts, and that first paint is
	// forced, so a message kept for one command is consumed here.
	e.viPaintOnly(true)
	if s.cursor.Col >= s.lineLen(s.cursor.Line) {
		// nvi puts CH_CURSOR at the end of the line and redraws it.
		s.smSet = s.cursor.Line
	}
	m.insertEnter = s.cursor // where this insertion began (bounds ^U)
	// Autoindent-erase (^D) state. A plain insert on an existing line has no
	// autoindent characters (nvi: tp->ai is 0 unless the line was auto-opened),
	// so ^D there is a literal; o/O and insert-<CR> set aiCount afterward.
	m.aiCount, m.aiCarat, m.aiRestore = 0, 0, nil
	m.aiAbove = m.aiAbove[:0]
}

func (m *vimode) insertKey(e *Engine, ev KeyEvent) {
	if ev.Mods&modPaste != 0 {
		m.insertPaste(e, []KeyEvent{ev})
		return
	}
	if m.insMsg != "" {
		if e.scr.msg == m.insMsg {
			e.scr.msg, e.scr.msgKind = "", MsgNone
		}
		m.insMsg = ""
	}
	// v_txt.c refreshes when the input is about to wait for a character
	// (!KEYS_WAITING). The forced paint at entry left the status row up
	// and cleared VIP_S_MODELINE, so this paint replaces the row. A key
	// still queued does not: that refresh is skipped and the row stays
	// until a later one.
	defer func() {
		if m.inserting {
			// Every key redraws the line, one that leaves it the same too.
			e.scr.smSet = e.scr.cursor.Line
		}
		if !e.keysWaiting() {
			e.viPaintOnly(false)
		}
	}()
	defer m.aiTrack(e, e.scr.cursor.Line)
	if e.scr.ghost.text != nil {
		defer m.trackChangeGhost(e, ev)
	}
	if !m.insReplay {
		defer m.recordInsKey(ev)
	}

	// After a <blank> made wrapmargin break the line, a <space> typed next
	// is discarded (nvi v_txt.c wm_skip, checked before anything else).
	if m.wmSkip {
		m.wmSkip = false
		if ev.Key == KeyNone && ev.Mods == 0 && ev.Rune == ' ' {
			return
		}
	}

	// ^V quotes the next key: insert it literally with no special handling.
	if m.literalNext {
		m.literalNext = false
		m.phClear(e)
		// Even a quoted <newline> ends the line (nvi v_txt.c applies Q_VTHIS
		// to every key but K_NL): a buffer line cannot contain one. A quoted
		// <Enter> stays a literal carriage return.
		if isLinefeedEvent(ev) {
			// Fed back after an expansion the <newline> goes in
			// unquoted, which does the same: drop the recorded ^V.
			if m.abbrevKeyRec(e, ev, true, 1) {
				return
			}
			m.abState = abResolve(m.abState)
			m.insertNewline(e)
			m.insertText = append(m.insertText, '\n')
			return
		}
		if r, ok := literalRune(ev); ok {
			m.insertRune(e, r)
			m.insertText = append(m.insertText, r)
		}
		return
	}

	// ^X collects up to 6 hex digits -- enough for any Unicode code point -- and
	// inserts that character; with nounicode, as in nvi, it takes at most 2
	// digits and enters that byte (see hexEntryRune). It ends at the
	// most digits or on the first non-hex key.
	// While it is pending the line shows ^X and the digits (nvi puts them in
	// the line). An erase key erases the ^X when no digit follows it, else
	// the character the digits make (nvi converts them first).
	if m.hexMode {
		if ev.Key == KeyNone && ev.Mods&(ModCtrl|ModAlt) == 0 && isHexDigit(ev.Rune) {
			m.hexBuf = append(m.hexBuf, ev.Rune)
			if len(m.hexBuf) >= hexEntryMax(e.scr.opts) {
				m.finishHex(e)
			} else {
				m.phShow(e, append([]rune{0x18}, m.hexBuf...), false)
			}
			return
		}
		if isEraseKey(ev) && len(m.hexBuf) == 0 {
			m.phClear(e)
			m.hexMode = false
			return
		}
		m.finishHex(e)
		// fall through to process the terminating key normally
	}

	// An erase or kill key just after a '\\' replaces the backslash with
	// itself, taken literally (nvi v_txt.c K_BACKSLASH: "Quote next
	// erase/kill"). ^W is not quoted.
	bsQuote := m.bsQuote
	m.bsQuote = false
	if bsQuote && (isEraseKey(ev) || isKillKey(ev)) {
		if r, ok := literalRune(ev); ok {
			m.replaceBackslash(e, r)
		}
		return
	}

	// The ^^D / 0^D autoindent-erase forms require the '^' or '0' to be the key
	// immediately before ^D (nvi keys off carat state and cursor position). Clear
	// it for this key up front; the normal-char branch re-arms it, and ^D reads
	// the captured value.
	prevCarat := m.aiCarat
	m.aiCarat = 0

	// Insert-mode control commands.
	if ev.Mods&ModCtrl != 0 && ev.Key == KeyNone {
		switch ev.Rune {
		case 'j': // ^J <newline>: ends the line, same as <Enter> (nvi K_NL)
			if m.abbrevKey(e, ev, true) {
				return
			}
			m.abState = abResolve(m.abState)
			m.insertNewline(e)
			m.insertText = append(m.insertText, '\n')
		case 'v', 'q': // literal next (^V or ^Q, D366): nvi shows a '^' under the cursor meanwhile
			m.literalNext = true
			m.phShow(e, []rune{'^'}, true)
		case 'c': // ^C, the interrupt character: end the insert
			m.interruptInsert(e)
		case 'w': // erase the word before the cursor
			m.insertWordErase(e)
		case 'u': // erase back to the start of the inserted text on this line
			m.insertLineErase(e)
		case 't': // indent to the next shiftwidth boundary at the cursor
			m.insertIndent(e)
		case 'd': // erase autoindent (^D), or a literal ^D past the indent
			m.insertCtrlD(e, prevCarat)
		case 'h': // erase the previous character
			m.insertBackspace(e)
		case 'x': // begin a hexadecimal character entry
			if m.abbrevKey(e, ev, true) { // nvi K_HEXCHAR: goto insq_ch
				return
			}
			m.abState = abNext(m.abState, 0x18)
			m.hexMode = true
			m.hexBuf = m.hexBuf[:0]
			m.phShow(e, []rune{0x18}, false)
		case '@': // NUL
			// Typed first, ^@ replays the previous input and ends the
			// insert (nvi v_txt.c: "If the first character of the input
			// is a nul, replay the previous input"). Anywhere else it is
			// an ordinary control character: a NUL goes in the line.
			if len(m.insKeys) == 0 && !m.insReplay {
				m.replayPrevInsert(e)
				return
			}
			if m.beautifyDrops(e, 0) {
				return
			}
			if m.abbrevKey(e, ev, true) {
				return
			}
			m.abState = abNext(m.abState, 0)
			m.insertRune(e, 0)
			m.insertText = append(m.insertText, 0)
		default:
			// An unhandled control key (^A ^B ^G ^K ^P ^Z ^_ ...) is inserted
			// literally, rendered in caret notation (nvi vi/v_txt.c: a control
			// with no insert binding lands in the buffer; ^Z is K_CNTRLZ, which
			// text input does not handle, and the tty's suspend character is
			// off while vi runs), instead of being discarded.
			if r, ok := ctrlRune(ev); ok && r != 0 {
				if m.beautifyDrops(e, r) {
					return
				}
				if m.abbrevKey(e, ev, true) {
					return
				}
				m.abState = abNext(m.abState, r)
				m.insertRune(e, r)
				m.insertText = append(m.insertText, r)
			}
		}
		return
	}

	switch {
	case ev.Key == KeyEscape:
		// With a count nvi goes straight to the repeat, and the repeat runs
		// with abbreviations off (v_txt.c K_ESCAPE: "goto replay" comes
		// before LINE_RESOLVE), so a word ended by this <Esc> is not
		// expanded.
		if m.insertCount <= 1 && m.abbrevKey(e, ev, true) {
			return
		}
		m.finishInsert(e)
	case ev.Key == KeyEnter || ev.Rune == '\r' || ev.Rune == '\n':
		if m.abbrevKey(e, ev, true) {
			return
		}
		m.abState = abResolve(m.abState)
		m.insertNewline(e)
		m.insertText = append(m.insertText, '\n')
	case ev.Key == KeyBackspace || ev.Rune == 0x7f || ev.Rune == '\b':
		m.insertBackspace(e)
	case ev.Key == KeyLeft, ev.Key == KeyRight, ev.Key == KeyUp, ev.Key == KeyDown:
		// nvi's arrows are input maps to <Esc><motion>a, so the <Esc>
		// checks for an abbreviation and the motion starts a new input.
		if m.abbrevKey(e, ev, true) {
			return
		}
		m.abState = e.abStart()
		switch ev.Key {
		case KeyLeft:
			m.insertArrowHoriz(e, -1)
		case KeyRight:
			m.insertArrowHoriz(e, +1)
		case KeyUp:
			m.insertArrowVert(e, -1)
		case KeyDown:
			m.insertArrowVert(e, +1)
		}
	case ev.Rune != 0:
		if m.beautifyDrops(e, ev.Rune) {
			return
		}
		// A non-word character ends a word that may be an abbreviation.
		if !isWordRune(ev.Rune) && m.abbrevKey(e, ev, true) {
			return
		}
		m.abState = abNext(m.abState, ev.Rune)
		// Arm the ^^D / 0^D forms: a '^' or '0' typed within the autoindent makes
		// the next key, if ^D, erase all the indent (nvi K_CARAT / K_ZERO).
		if (ev.Rune == '^' || ev.Rune == '0') && e.scr.opts.Bool("autoindent") &&
			e.scr.cursor.Col <= m.aiCount {
			m.aiCarat = ev.Rune
		}
		m.insertRune(e, ev.Rune)
		m.insertText = append(m.insertText, ev.Rune)
		m.bsQuote = ev.Rune == '\\'
		m.maybeWrapMargin(e, ev.Rune)
	}
}

// isEraseKey reports the erase keys of text input: <Backspace>, ^H and DEL
// (nvi K_VERASE: ^H and the tty's erase character).
func isEraseKey(ev KeyEvent) bool {
	switch {
	case ev.Key == KeyBackspace:
		return true
	case ev.Key != KeyNone:
		return false
	case ev.Mods&ModCtrl != 0:
		return ev.Rune == 'h'
	}
	return ev.Rune == '\b' || ev.Rune == 0x7f
}

// isKillKey reports the line kill key of text input, ^U (nvi K_VKILL).
func isKillKey(ev KeyEvent) bool {
	return ev.Key == KeyNone && ev.Mods&ModCtrl != 0 && ev.Rune == 'u'
}

// replaceBackslash puts r in place of the '\\' just before the cursor (nvi
// v_txt.c Q_BTHIS: the cursor backs over the backslash and r is entered
// over it). In R mode the backslash's overtyped original stays remembered.
func (m *vimode) replaceBackslash(e *Engine, r rune) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	if col == 0 || line[col-1] != '\\' {
		return
	}
	nl := cloneR(line)
	nl[col-1] = r
	s.setLine(s.cursor.Line, nl)
	if n := len(m.insertText); n > 0 && m.insertText[n-1] == '\\' {
		m.insertText[n-1] = r
	}
}

// phShow shows text at the cursor as the placeholder of a pending ^V or ^X,
// replacing any placeholder already shown: nvi enters the '^' of ^V, and the
// ^X and the hex digits after it, into the line until the key that resolves
// them (v_txt.c K_VLNEXT, K_HEXCHAR). In R mode the placeholder covers the
// characters it lands on, as nvi's overwrite does. The cursor goes on the
// placeholder with onIt (^V), else after it.
func (m *vimode) phShow(e *Engine, text []rune, onIt bool) {
	m.phClear(e)
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	n := 0
	if m.replaceMode {
		n = min(len(text), len(line)-col)
	}
	m.phSaved = append(m.phSaved[:0], line[col:col+n]...)
	nl := make([]rune, 0, len(line)+len(text))
	nl = append(nl, line[:col]...)
	nl = append(nl, text...)
	nl = append(nl, line[col+n:]...)
	s.setLine(s.cursor.Line, nl)
	m.phCol, m.phLen = col, len(text)
	s.cursor.Col = col
	switch {
	case !onIt:
		s.cursor.Col += len(text)
	case n == 0 && s.ghost.text == nil: // not over a character of the line
		s.phOn = len(text)
	}
}

// phClear takes the placeholder phShow put in the line out again, giving
// back what it covered, and leaves the cursor where it was shown.
func (m *vimode) phClear(e *Engine) {
	if m.phLen == 0 {
		return
	}
	s := e.scr
	line := s.lineView(s.cursor.Line)
	end := min(m.phCol+m.phLen, len(line))
	nl := make([]rune, 0, len(line))
	nl = append(nl, line[:m.phCol]...)
	nl = append(nl, m.phSaved...)
	nl = append(nl, line[end:]...)
	s.setLine(s.cursor.Line, nl)
	s.cursor.Col = m.phCol
	m.phLen, s.phOn = 0, 0
}

// beautifyDrops reports whether the beautify option drops the unquoted
// character r: a control character other than <tab> and <ff> is not
// inserted, and rings the bell, or with verbose shows a message (nvi v_txt.c
// ins_ch, "Illegal character; quote to enter", M_BERR).
func (m *vimode) beautifyDrops(e *Engine, r rune) bool {
	if !e.scr.opts.Bool("beautify") || !beautifyBad(r) {
		return false
	}
	m.eraseBell(e, "Illegal character; quote to enter")
	return true
}

// beautifyBad reports whether r is a character the beautify option drops.
func beautifyBad(r rune) bool {
	return (r < 0x20 || r == 0x7f) && r != '\t' && r != '\f'
}

// wrapColumn returns the column past which typed text is broken, or 0 for
// never. wrapmargin (nvi O_WRAPMARGIN) sets it relative to the right edge
// (cols - wrapmargin); wraplen (O_WRAPLEN) sets it absolutely. If both are set
// wrapmargin wins, matching nvi. A wrapmargin as wide as the screen or wider
// leaves no column to break at, and nothing is broken (D534): nvi's margin is
// 0 then, or wraps around to a huge unsigned number (vi/v_txt.c v_txt).
func (s *screen) wrapColumn() int {
	if wm := s.opts.Int("wrapmargin"); wm > 0 && s.cols > 0 {
		return max(s.cols-wm, 0)
	}
	return s.opts.Int("wraplen")
}

// maybeWrapMargin implements automatic line breaking during insert: once the
// cursor passes the break column (wrapColumn) it breaks the line at the last
// blank before the current word, moving that word to a new line. r is the
// character just typed.
//
// As in nvi (vi/v_txt.c txt_margin, then k_cr): the blank is looked for only
// back to the autoindent or the start of the insert, the <blank>s before the
// word are deleted from the end of the line, and the new line gets the
// autoindent like a typed <CR>. A <blank> that causes the break makes a
// <space> typed next be discarded (wm_skip).
func (m *vimode) maybeWrapMargin(e *Engine, r rune) {
	s := e.scr
	breakCol := s.wrapColumn()
	if breakCol <= 0 {
		return
	}
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	dl := makeDisplayLineP(line, s.opts.Int("tabstop"), s.opts.Bool("list"), s.printSet())
	if col == 0 || DisplayColumn(dl, col) <= breakCol {
		return
	}
	blank := func(r rune) bool { return r == ' ' || r == '\t' }
	// Break at the last blank before the current word; a word with no blank
	// before it is left long (nvi does not split a single over-long word).
	lo := max(m.aiCount, m.insertLo(e))
	i := col - 1
	for !blank(line[i]) {
		if i <= lo {
			return
		}
		i--
	}
	// Delete the <blank>s before the word, down to the autoindent or the
	// start of the insert.
	h := i
	for h > 0 && blank(line[h-1]) && h > lo {
		h--
	}
	head := cloneR(line[:h])
	var indent []rune
	if s.opts.Bool("autoindent") {
		if m.aiRestore != nil {
			indent = m.aiRestore // a ^^D asked for the indent back (nvi nochange)
		} else {
			indent = leadingWhitespace(head) // v_txt_auto(sp, OOBLNO, tp, tp->cno, ntp)
		}
	}
	m.aiRestore = nil
	moved := col - (i + 1)
	m.noteBreak(e, s.cursor.Line, append(cloneR(head), line[col:]...), len(head), moved)
	s.setLine(s.cursor.Line, head)
	s.appendLineTyped(s.cursor.Line, append(cloneR(indent), line[i+1:]...))
	s.cursor = Pos{Line: s.cursor.Line + 1, Col: len(indent) + moved}
	m.aiAbove = append(m.aiAbove, m.aiCount)
	m.aiCount = len(indent)
	m.abState = abResolve(m.abState) // nvi goes through k_cr: LINE_RESOLVE
	m.wmSkip = blank(r)
}

func (m *vimode) insertRune(e *Engine, r rune) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	if m.replaceMode && col < len(line) {
		m.overtyped = append(m.overtyped, line[col]) // remember the original for backspace
		nl := cloneR(line)
		nl[col] = r
		s.setLine(s.cursor.Line, nl)
	} else {
		if m.replaceMode {
			m.overtyped = append(m.overtyped, noOrig) // appended past EOL: nothing to restore
		}
		if col == len(line) {
			// Typing at the end of the line (the common case, and every
			// paste): let the store append in place instead of copying the
			// whole line per keystroke.
			s.extendLine(s.cursor.Line, []rune{r})
		} else {
			nl := make([]rune, 0, len(line)+1)
			nl = append(nl, line[:col]...)
			nl = append(nl, r)
			nl = append(nl, line[col:]...)
			s.setLine(s.cursor.Line, nl)
		}
	}
	s.cursor.Col = col + 1

	// showmatch: briefly flash the matching open bracket. nvi flashes only
	// for ')' and '}' (v_txt.c K_RIGHTPAREN/K_RIGHTBRACE); including ']' is
	// vim's set. Replayed input -- the repeats of a counted insert and '.'
	// -- does not flash (v_txt.c resolve: "goto replay" comes before
	// txt_showmatch), or the cursor would be left on the match.
	if (r == ')' || r == '}') && s.opts.Bool("showmatch") && !m.insReplay && !m.replaying && !m.pasting {
		e.showMatch(Pos{Line: s.cursor.Line, Col: col}, r)
	}
}

// showMatch is nvi's txt_showmatch (vi/v_txt.c) for the close bracket r
// just typed at p. It does nothing while more keys are waiting (v_txt.c
// "if there aren't keys waiting"). A bracket with no match before it is an
// M_BERR "Unmatched )": the bell, or the message with verbose (D371). A
// match before the first character on the screen is not shown (D372).
// Otherwise the cursor is shown on the match until matchtime passes or the
// next key comes (the host's timer; matchtime 0 has none, D370).
func (e *Engine) showMatch(p Pos, r rune) {
	if e.keysWaiting() {
		return
	}
	if ta, ok := e.host.(TypeaheadReporter); ok && ta.KeysTypedAhead() {
		return
	}
	s := e.scr
	mp, ok := e.findOpenMatch(p)
	if !ok {
		if s.opts.Bool("verbose") {
			s.msg, s.msgKind = "Unmatched "+string(r), MsgError
			e.vi.insMsg = s.msg
		} else {
			e.fe.Bell()
		}
		return
	}
	// nvi refreshes the screen first and compares with its top (vs_sm_position
	// P_TOP): the first character on the screen.
	s.scrollToCursor()
	if mp.Line < s.top || mp.Line == s.top && mp.Col < s.rowStartCol(rowAddr{s.top, s.topSub}) {
		return
	}
	s.matchActive = true
	s.matchPos = mp
}

// insertRunes inserts text at the cursor exactly as calling insertRune for
// each rune in turn does, but splices the line once: O(len(line)+len(text))
// rather than a copy of the line per rune. It is used where a run of runes is
// inserted with no per-key processing in between -- the repeats of a counted
// insert, ^@, and the plain-key runs of a '.' replay (typeRuns) -- so
// insertRune's only effects are the splice and the cursor advance. The two
// cases where insertRune does more fall back to it rune by rune: replace mode
// (each rune overtypes and is remembered for backspace) and showmatch with a
// ')' or '}' in the text (each one moves the match flash).
func (m *vimode) insertRunes(e *Engine, text []rune) {
	s := e.scr
	if insertRuneByRune || m.replaceMode || !m.pasting && s.opts.Bool("showmatch") && slices.ContainsFunc(text, isShowmatchRune) {
		for _, r := range text {
			m.insertRune(e, r)
		}
		return
	}
	if len(text) == 0 {
		return
	}
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	if col == len(line) {
		s.extendLine(s.cursor.Line, text)
	} else {
		nl := make([]rune, 0, len(line)+len(text))
		nl = append(nl, line[:col]...)
		nl = append(nl, text...)
		nl = append(nl, line[col:]...)
		s.setLine(s.cursor.Line, nl)
	}
	s.cursor.Col = col + len(text)
}

// insertRuneByRune disables insertRunes' splice and plainKeyRun's batching,
// restoring the rune-at-a-time path they replace. Tests set it to compare the
// two; it is never set otherwise.
var insertRuneByRune bool

// isShowmatchRune reports the runes insertRune flashes a match for.
func isShowmatchRune(r rune) bool { return r == ')' || r == '}' }

// plainKeyRun returns how many leading events of evs insertKey would handle
// purely by inserting their rune (the "ev.Rune != 0" branch), with nothing
// else happening: no abbreviation can expand, no wrapmargin break, no ^D
// arming that a later key in the run could see, no showmatch flash. It
// returns 0 when the insert state itself rules batching out (not inserting,
// replace mode, a pending ^V or ^X). The events it counts can go to typeRuns
// instead of one insertKey each.
func (m *vimode) plainKeyRun(e *Engine, evs []KeyEvent) int {
	s := e.scr
	if insertRuneByRune || !m.inserting || m.replaceMode || m.literalNext || m.hexMode || len(s.maps.abbrev) > 0 {
		return 0
	}
	// maybeWrapMargin returns at once in exactly this case.
	if s.wrapColumn() > 0 {
		return 0
	}
	showmatch := s.opts.Bool("showmatch")
	n := 0
	for _, ev := range evs {
		r := ev.Rune
		if ev.Key != KeyNone || ev.Mods&(ModCtrl|modPaste) != 0 || r < 0x20 && r != '\t' ||
			r == 0x7f || showmatch && isShowmatchRune(r) {
			break
		}
		n++
	}
	return n
}

// typeRuns is insertKey applied to each of evs, which plainKeyRun has
// vetted: the runes go in as one splice (insertRunes) and are recorded in the
// insert text. The only per-key state insertKey leaves behind is the ^^D/0^D
// arming, which each key resets and only the last key's can survive; it is
// computed for the last key at the column insertKey would see.
func (m *vimode) typeRuns(e *Engine, evs []KeyEvent) {
	s := e.scr
	text := make([]rune, len(evs))
	for i, ev := range evs {
		text[i] = ev.Rune
	}
	col0 := clampIdx(s.cursor.Col, s.lineLen(s.cursor.Line))
	lastCol := s.cursor.Col // the cursor column insertKey sees for the last key
	if len(evs) > 1 {
		lastCol = col0 + len(evs) - 1
	}
	m.aiCarat = 0
	if last := text[len(text)-1]; (last == '^' || last == '0') && s.opts.Bool("autoindent") && lastCol <= m.aiCount {
		m.aiCarat = last
	}
	m.insertRunes(e, text)
	m.insertText = append(m.insertText, text...)
	m.bsQuote = text[len(text)-1] == '\\'
	if !m.insReplay {
		m.insKeys = append(m.insKeys, evs...)
	}
	m.trackChangeGhost(e, evs[len(evs)-1])
}

// insertArrowHoriz and insertArrowVert move the cursor during insert mode when
// an arrow key is pressed, staying in insert. This is a deliberate improvement
// over nvi, which input-maps the arrows to "ESC <motion> a" (cl_term.c); govi
// instead moves the cursor cleanly and keeps one continuous insertion (matching
// vim's visible behavior). Each move starts a fresh insert segment: it re-bounds
// ^U/^W to the new position and cancels any pending autoindent-erase state, so
// those keys never reach across a cursor jump.
func (m *vimode) insertArrowHoriz(e *Engine, dir int) {
	m.repeatInsert(e)
	s := e.scr
	col := s.cursor.Col + dir
	if col < 0 {
		col = 0 // at column 0 a left arrow stays put (no line wrap, like vi default)
	}
	if max := s.lineLen(s.cursor.Line); col > max {
		col = max // in insert the cursor may sit one past the last rune
	}
	s.cursor.Col = col
	m.insertArrowReset(e, false)
}

func (m *vimode) insertArrowVert(e *Engine, dir int) {
	m.repeatInsert(e)
	s := e.scr
	target := s.cursor.Line + int64(dir)
	if target < 1 || target > s.lineCount() {
		return // at the first/last line the arrow is a no-op
	}
	// Leaving the line ends its autoindent as <Esc> would (nvi maps the
	// arrows to <Esc><motion>a).
	m.aiResolve(e)
	col := s.cursor.Col
	if max := s.lineLen(target); col > max {
		col = max
	}
	s.cursor = Pos{Line: target, Col: col}
	m.insertArrowReset(e, true)
}

// insertArrowReset re-anchors the insert session after an arrow move.
func (m *vimode) insertArrowReset(e *Engine, changedLine bool) {
	// nvi's arrows end the input (<Esc>), which writes the text to the
	// file, and start a new one.
	e.scr.insDirty = e.scr.dirty()
	m.insertEnter = e.scr.cursor
	m.insBreaks = m.insBreaks[:0] // erasing never backs up across the jump
	m.saveInsKeys()               // nvi's arrow is <Esc><motion>a: a new input
	m.insKeys = m.insKeys[:0]     // the count was applied before the move
	m.aiCarat = 0
	if changedLine {
		m.aiCount = 0 // the autoindent count is specific to the line we left
	}
}

// insertNewline ends the line at the cursor, as a typed <CR> does.
func (m *vimode) insertNewline(e *Engine) {
	m.breakLine(e, e.scr.opts.Bool("autoindent"))
}

// breakLine ends the line at the cursor; ai tells whether the new line gets
// an autoindent (not in a paste).
func (m *vimode) breakLine(e *Engine, ai bool) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	m.noteBreak(e, s.cursor.Line, cloneR(line), col, 0)
	head := cloneR(line[:col])
	tail := cloneR(line[col:])
	s.setLine(s.cursor.Line, head)

	// The <blank>s after the split are dropped: in R mode always (they are
	// overwrite characters), otherwise with autoindent (nvi v_txt.c K_CR,
	// "Historic practice ... was to delete <blank> characters following the
	// inserted newline").
	if m.replaceMode || ai {
		tail = trimLeftBlanks(tail)
	}

	var indent []rune
	if ai {
		if m.aiRestore != nil {
			// A preceding ^^D erased this line's indent but asked to reinstate it
			// on the next autoindented line (nvi nochange).
			indent = m.aiRestore
		} else {
			// The indent comes from the part of the line before the cursor
			// (nvi v_txt_auto(sp, OOBLNO, tp, tp->cno, ntp)).
			indent = leadingWhitespace(head)
		}
	}
	m.aiRestore = nil
	newContent := append(cloneR(indent), tail...)
	s.appendLineTyped(s.cursor.Line, newContent)
	s.cursor = Pos{Line: s.cursor.Line + 1, Col: len(indent)}
	m.aiAbove = append(m.aiAbove, m.aiCount) // the line just ended keeps its ai count
	m.aiCount = len(indent)                  // the copied indent is autoindent for ^D
}

// aiTrack keeps aiCount in step after an insert-mode key (deferred by
// insertKey). An erase that joined back onto an earlier line of this insertion
// takes up that line's count again (nvi txt_backup restores its TEXT), and an
// erase into the autoindent shrinks the count (nvi K_VERASE "--tp->ai", and
// K_VWERASE / K_VKILL reset tp->ai to 0 when they erase it all).
func (m *vimode) aiTrack(e *Engine, line0 int64) {
	if !m.inserting {
		return
	}
	s := e.scr
	if s.cursor.Line > line0 {
		return
	}
	for l := line0; l > s.cursor.Line; l-- {
		m.aiCount = 0
		if n := len(m.aiAbove); n > 0 {
			m.aiCount = m.aiAbove[n-1]
			m.aiAbove = m.aiAbove[:n-1]
		}
	}
	if m.aiCount > s.cursor.Col {
		m.aiCount = s.cursor.Col
	}
}

// aiResolve resolves the autoindent of every line of this insertion, as nvi's
// txt_resolve does when <Esc> ends the input: the cursor line, then the lines
// above it that the insertion opened.
func (m *vimode) aiResolve(e *Engine) {
	s := e.scr
	if s.opts.Bool("autoindent") {
		ln := s.cursor.Line
		m.aiResolveLine(e, ln, m.aiCount, true)
		for i := len(m.aiAbove) - 1; i >= 0 && ln > 1; i-- {
			ln--
			m.aiResolveLine(e, ln, m.aiAbove[i], false)
		}
	}
	m.aiAbove = m.aiAbove[:0]
	m.aiCount = 0
}

// aiResolveLine is nvi's txt_ai_resolve for one line with ai autoindent
// characters: a line holding nothing but its autoindent is emptied, otherwise
// its leading <blank>s are rewritten as the fewest tabs and spaces when that is
// shorter ("historic practice"). isCursor says the cursor is on the line and
// must follow the change.
func (m *vimode) aiResolveLine(e *Engine, ln int64, ai int, isCursor bool) {
	s := e.scr
	line := s.lineView(ln)
	lead := len(line) - len(trimLeftBlanks(line))
	ai = min(ai, lead)
	if len(line) == 0 || ai == 0 {
		return
	}
	if len(line) <= ai {
		s.setLine(ln, []rune{})
		if isCursor {
			s.cursor.Col = 0
		}
		return
	}
	ts := s.opts.Int("tabstop")
	scno, spaces, tabAfterSp := 0, 0, false
	for _, r := range line[:lead] {
		if r == '\t' {
			tabAfterSp = tabAfterSp || spaces > 0
			scno += ts - scno%ts
		} else {
			spaces++
			scno++
		}
	}
	if spaces == 0 || !tabAfterSp && spaces < ts {
		return // already minimal
	}
	indent := makeIndent(scno, ts)
	if len(indent) == lead {
		return
	}
	s.setLine(ln, append(indent, line[lead:]...))
	if isCursor {
		s.cursor.Col = max(s.cursor.Col-(lead-len(indent)), 0)
	}
}

// insBreak is one line break made during the current insert: the line as it
// was just before the break, the cursor column there, its autoindent count,
// how many R-mode overtyped entries belonged to it, and whether it was a last
// line without a newline. nvi keeps the same
// state in the previous TEXT (sv_len, sv_cno, ai) and restores it when an
// erase key backs up over the break (v_txt.c txt_backup).
type insBreak struct {
	line  int64
	full  []rune
	col   int
	ai    int
	nOver int
	noEOL bool // undo.Log.NoEOL before the break
}

// noteBreak records a line break about to be made at col on line ln, whose
// content is then full. moved is the count of runes before the cursor that
// the break carries to the new line (a wrapmargin break moves the current
// word); their R-mode overtyped entries go with them.
func (m *vimode) noteBreak(e *Engine, ln int64, full []rune, col, moved int) {
	n := len(m.overtyped) - moved
	if n < 0 {
		n = 0
	}
	m.insBreaks = append(m.insBreaks, insBreak{line: ln, full: full, col: col, ai: m.aiCount, nOver: n, noEOL: e.scr.log.NoEOL})
}

// insertLo is the column the erase keys stop at on the cursor's line: where
// the insert began on its first line, column 0 on a line the insert opened
// (nvi tp->offset). Text before it predates the insert and is never erased.
func (m *vimode) insertLo(e *Engine) int {
	if len(m.insBreaks) > 0 || e.scr.cursor.Line != m.insertEnter.Line {
		return 0
	}
	return m.insertEnter.Col
}

// insertBackup handles an erase key at column 0: when this insert broke the
// line above, rejoin it, restoring the line as it was when the break was
// typed with the cursor where it was (nvi txt_backup). It reports false, with
// the bell, at the line the insert began on.
func (m *vimode) insertBackup(e *Engine) bool {
	s := e.scr
	n := len(m.insBreaks)
	if n == 0 || m.insBreaks[n-1].line != s.cursor.Line-1 {
		m.eraseBell(e, "Already at the beginning of the insert")
		return false
	}
	b := m.insBreaks[n-1]
	m.insBreaks = m.insBreaks[:n-1]
	s.setLine(b.line, b.full)
	s.deleteLine(s.cursor.Line)
	s.log.NoEOL = b.noEOL
	s.cursor = Pos{Line: b.line, Col: b.col}
	m.aiCount = b.ai
	if len(m.overtyped) > b.nOver {
		m.overtyped = m.overtyped[:b.nOver]
	}
	return true
}

// noMoreErase is nvi's txt_nomorech message.
const noMoreErase = "No more characters to erase"

// eraseBell reports an erase key with nothing to erase: nvi M_BERR, the bell
// unless verbose is set. A '.' replay and the repeats of a counted insert are
// silent (nvi TXT_REPLAY). The message, like showmatch's, goes at the next
// key (insMsg, D410).
func (m *vimode) eraseBell(e *Engine, msg string) {
	if m.replaying || m.insReplay {
		return
	}
	if e.scr.opts.Bool("verbose") {
		e.scr.msg, e.scr.msgKind = msg, MsgError
		m.insMsg = msg
	} else {
		e.fe.Bell()
	}
}

// eraseBellNoMore is eraseBell for ^W and ^U at the beginning of the insert.
// nvi tries to back up over the line's start and then finds nothing to erase:
// with verbose it says both (D410).
func (m *vimode) eraseBellNoMore(e *Engine) {
	s := e.scr
	first := m.insMsg
	if first == "" {
		return // the bell has rung
	}
	a := e.newScreenArea(s)
	a.message(MsgError, first)
	a.message(MsgError, noMoreErase)
	if a.totalcount < 2 {
		s.marea = a
		e.areaToStatusRow(s)
	} else {
		// Text input does not wait at a prompt.
		s.msg = joinMsg(first, noMoreErase)
	}
	m.insMsg = s.msg
}

// insertEraseTo erases the cursor's line from column to up to the cursor and
// leaves the cursor at to. In R mode each erased character that was overtyped
// gets its original back (nvi txt_Rresolve); the overtyped entries of the
// current line belong to the characters just before the cursor, so anything
// erased below them (autoindent) is simply deleted. Erasing into the
// autoindent shrinks it (nvi: --tp->ai).
func (m *vimode) insertEraseTo(e *Engine, to int) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	if to >= col {
		return
	}
	var restored []rune
	if m.replaceMode {
		base := 0
		if n := len(m.insBreaks); n > 0 {
			base = m.insBreaks[n-1].nOver
		}
		for i := col - 1; i >= to && len(m.overtyped) > base; i-- {
			orig := m.overtyped[len(m.overtyped)-1]
			m.overtyped = m.overtyped[:len(m.overtyped)-1]
			if orig != noOrig {
				restored = append(restored, orig)
			}
		}
		slices.Reverse(restored)
	}
	nl := cloneR(line[:to])
	nl = append(nl, restored...)
	nl = append(nl, line[col:]...)
	s.setLine(s.cursor.Line, nl)
	s.cursor.Col = to
	if to < m.aiCount {
		m.aiCount = to
	}
}

// insertBackspace implements ^H / Backspace in insert mode (nvi v_txt.c
// K_VERASE): erase the character before the cursor, or in R mode restore the
// character it overtyped. Text that predates the insert is never erased: at
// the insert start it rings the bell. At column 0 of a line this insert
// opened it rejoins the previous line, erasing nothing more.
func (m *vimode) insertBackspace(e *Engine) {
	s := e.scr
	if s.cursor.Col == 0 {
		m.insertBackup(e)
		return
	}
	col := clampIdx(s.cursor.Col, s.lineLen(s.cursor.Line))
	if col <= m.insertLo(e) {
		m.eraseBell(e, noMoreErase)
		return
	}
	m.insertEraseTo(e, col-1)
}

// insertEraseStart is the shared start of ^W and ^U (nvi K_VWERASE and
// K_VKILL): at column 0 back up onto the previous line first, then find the
// limit of the erase -- the end of the autoindent if the cursor is past it,
// else the insert start, dropping the autoindent. ok is false (after the
// bell) when there is nothing to erase.
func (m *vimode) insertEraseStart(e *Engine) (line []rune, col, limit int, ok bool) {
	s := e.scr
	if s.cursor.Col == 0 && !m.insertBackup(e) {
		m.eraseBellNoMore(e)
		return nil, 0, 0, false
	}
	line = s.lineView(s.cursor.Line)
	col = clampIdx(s.cursor.Col, len(line))
	limit = m.insertLo(e)
	if col <= limit {
		m.eraseBell(e, noMoreErase)
		return nil, 0, 0, false
	}
	if m.aiCount > limit && col > m.aiCount {
		limit = m.aiCount
	} else {
		m.aiCount = 0
	}
	return line, col, limit, true
}

// insertWordErase implements ^W: delete the whitespace and word before the
// cursor. nvi (v_txt.c K_VWERASE) offers three word definitions, selected by the
// altwerase and ttywerase options and demonstrated by how "/a/b/c" is erased:
//   - default (historic vi): two character classes plus <blank>s delimit words,
//     so ^W erases just "c";
//   - ttywerase: only <blank>s delimit, so ^W erases the whole "/a/b/c";
//   - altwerase: like the default but the first erased character's class is
//     ignored, so ^W erases "/c".
//
// The erase stops at the insertion start (nvi bounds it at tp->offset), so it
// cannot delete text that predates the insertion; at column 0 of a line the
// insert opened it first rejoins the previous line.
func (m *vimode) insertWordErase(e *Engine) {
	s := e.scr
	line, col, lo, ok := m.insertEraseStart(e)
	if !ok {
		return
	}
	blank := func(r rune) bool { return r == ' ' || r == '\t' }
	i := col
	// Skip trailing <blank>s first (all three modes do this).
	for i > lo && blank(line[i-1]) {
		i--
	}
	switch {
	case s.opts.Bool("ttywerase"):
		for i > lo && !blank(line[i-1]) {
			i--
		}
	case s.opts.Bool("altwerase"):
		// Erase one character regardless of class, then stay within its class.
		if i > lo {
			i--
			if i > lo && !blank(line[i-1]) {
				cls := isWordRune(line[i-1])
				for i > lo && !blank(line[i-1]) && isWordRune(line[i-1]) == cls {
					i--
				}
			}
		}
	default:
		if i > lo {
			cls := isWordRune(line[i-1])
			for i > lo && !blank(line[i-1]) && isWordRune(line[i-1]) == cls {
				i--
			}
		}
	}
	m.insertEraseTo(e, i)
}

// insertLineErase implements insert-mode ^U (nvi K_VKILL): erase back to the
// end of the autoindent if the cursor is past it, else to the insert start on
// this line (column 0 on a line the insert opened). At column 0 it first
// rejoins the previous line, so repeated ^U erase back through the lines this
// insert typed, but never past where it began.
func (m *vimode) insertLineErase(e *Engine) {
	_, _, lo, ok := m.insertEraseStart(e)
	if !ok {
		return
	}
	m.insertEraseTo(e, lo)
}

// insertIndent implements insert-mode ^T (nvi v_txt.c txt_dent, isindent=1):
// advance the cursor's screen column to the next shiftwidth boundary. Any
// <blank>s immediately before the cursor, back to the start of the insert,
// are first consumed, then the gap from the remaining text to the target
// column is filled with <tab>s (each worth a full tabstop) and trailing
// <space>s, inserted AT THE CURSOR -- in R mode they overwrite, like any
// typed character. This differs from vim, which shifts the line's leading
// indent regardless of the cursor.
func (m *vimode) insertIndent(e *Engine) {
	s := e.scr
	col := clampIdx(s.cursor.Col, s.lineLen(s.cursor.Line))
	target := m.dentColumn(e, col)
	target += s.opts.Int("shiftwidth") - target%s.opts.Int("shiftwidth")
	m.dentTo(e, target, true)
}

// dentColumn is the screen column of col on the cursor line as txt_dent
// counts it: <tab>s to the next tabstop, everything else as wide as it is
// drawn, so ^D takes two columns (nvi KEY_COL; D588).
func (m *vimode) dentColumn(e *Engine, col int) int {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	ts := s.opts.Int("tabstop")
	c := 0
	for i := 0; i < col && i < len(line); i++ {
		c += runeWidth(line[i], c, ts, false)
	}
	return c
}

// aiEnd is the column where the cursor line's autoindent ends: nvi's
// tp->ai + tp->offset, the insert start on its first line when it has no
// autoindent.
func (m *vimode) aiEnd(e *Engine) int {
	return max(m.aiCount, m.insertLo(e))
}

// dentTo is the rest of nvi's txt_dent: back up over the <blank>s before
// the cursor, no further than the start of the insert, then fill with
// <tab>s and <space>s up to screen column target (none if the text left is
// already there). The autoindent becomes what the fill leaves before the
// cursor for ^D (isindent false) and for a ^T at the end of the autoindent
// (nvi ai_reset).
func (m *vimode) dentTo(e *Engine, target int, isindent bool) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	ts := s.opts.Int("tabstop")
	aiReset := !isindent || col == m.aiEnd(e)
	lo := m.insertLo(e)
	b := col
	for b > lo && (line[b-1] == ' ' || line[b-1] == '\t') {
		b--
	}
	var fill []rune
	for cno := m.dentColumn(e, b); cno < target; {
		if step := ts - cno%ts; cno+step <= target {
			fill = append(fill, '\t')
			cno += step
		} else {
			fill = append(fill, ' ')
			cno++
		}
	}
	nl := cloneR(line[:b])
	nl = append(nl, fill...)
	if m.replaceMode {
		// The fill overwrites from b on: the backed-over <blank>s, then
		// the characters after the cursor (remembered for <BS>).
		for i := col; i < b+len(fill); i++ {
			if i < len(line) {
				m.overtyped = append(m.overtyped, line[i])
			} else {
				m.overtyped = append(m.overtyped, noOrig)
			}
		}
		if drop := col - (b + len(fill)); drop > 0 {
			m.overtyped = m.overtyped[:max(len(m.overtyped)-drop, 0)]
		}
		nl = append(nl, line[min(max(col, b+len(fill)), len(line)):]...)
	} else {
		nl = append(nl, line[col:]...)
	}
	s.setLine(s.cursor.Line, nl)
	s.cursor.Col = b + len(fill)
	if aiReset {
		m.aiCount = s.cursor.Col
	}
}

// insertCtrlD implements insert-mode ^D (nvi v_txt.c, K_CNTRLD): it erases
// autoindent characters, and is otherwise a literal control character. carat is
// the '^' or '0' typed immediately before, selecting the ^^D / 0^D forms:
//   - plain ^D erases back to the previous shiftwidth column within the indent;
//   - 0^D erases all the autoindent;
//   - ^^D erases all the autoindent but restores it on the next opened line.
//
// With no autoindent option, at column 0, or once the cursor has moved past the
// autoindent, ^D falls through to a literal ^D, matching historic vi. The
// autoindent can start at the start of the insert: "A^T^D" on "foo" takes
// back what the ^T added (nvi tests tp->cno against tp->ai + tp->offset).
func (m *vimode) insertCtrlD(e *Engine, carat rune) {
	s := e.scr
	literal := func() {
		if m.abbrevKey(e, KeyEvent{Rune: 'd', Mods: ModCtrl}, true) {
			return
		}
		m.abState = abNext(m.abState, 0x04)
		m.insertRune(e, 0x04)
		m.insertText = append(m.insertText, 0x04)
	}
	if !s.opts.Bool("autoindent") {
		literal()
		return
	}
	if s.cursor.Col == 0 {
		return // first column, nothing to erase: ignore (historic practice)
	}
	noAI := m.aiCount <= m.insertLo(e)
	switch carat {
	case '^': // ^^D: erase all the indent, restore it on the next line.
		if noAI || s.cursor.Col > m.aiCount+1 {
			literal()
			return
		}
		m.aiRestore = cloneR(s.lineView(s.cursor.Line)[:m.aiCount])
		m.eraseToLeftMargin(e)
	case '0': // 0^D: erase all the indent.
		if noAI || s.cursor.Col > m.aiCount+1 {
			literal()
			return
		}
		m.eraseToLeftMargin(e)
	default: // ^D: erase back one shiftwidth.
		if noAI || s.cursor.Col > m.aiCount {
			literal()
			return
		}
		m.insertDedent(e)
	}
}

// eraseToLeftMargin removes the leading whitespace up to the cursor (the
// autoindent plus the triggering '^' or '0'), leaving the cursor at column 0.
// This is nvi's txt() "leftmargin" step for the 0^D / ^^D forms.
func (m *vimode) eraseToLeftMargin(e *Engine) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	s.setLine(s.cursor.Line, cloneR(line[col:]))
	s.cursor.Col = 0
	m.aiCount = 0
}

// insertDedent moves the cursor back to the previous shiftwidth column (nvi
// txt_dent with isindent=0): the <blank>s before it are replaced by the fill
// that reaches that column.
func (m *vimode) insertDedent(e *Engine) {
	s := e.scr
	current := m.dentColumn(e, clampIdx(s.cursor.Col, s.lineLen(s.cursor.Line)))
	if current == 0 {
		return
	}
	sw := s.opts.Int("shiftwidth")
	if sw <= 0 {
		sw = s.opts.Int("tabstop")
	}
	m.dentTo(e, ((current-1)/sw)*sw, false)
}

func isHexDigit(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F'
}

// hexEntryMax is the most hex digits a ^X entry takes: 6 by default, enough
// for any Unicode code point, or 2 with nounicode (nvi v_txt.c ends
// the entry after sizeof(CHAR_T) * 2 digits, 2 in its 8-bit build).
func hexEntryMax(o options) int {
	if !o.Bool("unicode") {
		return 2
	}
	return 6
}

// hexEntryRune is the character a ^X entry of the hex digits makes (there is
// at least one).
//
// By default the value is a Unicode code point: a deliberate modern extension
// of nvi's ^X -- 2 digits for Latin-1, 4 for the BMP, 6 for astral planes. An
// out-of-range or surrogate value gives U+FFFD.
//
// With nounicode the value is a byte, as in nvi (txt_hex stores it in the line
// as one CHAR_T): below 0x80 that ASCII character, else the raw-byte rune
// buffer.RawByteBase+b, which is written to the file as the single byte b and
// displayed as \xNN like any byte that is not valid UTF-8.
func hexEntryRune(digits []rune, unicode bool) rune {
	v := 0
	for _, r := range digits {
		v = v*16 + hexVal(r)
	}
	if !unicode {
		if v < utf8.RuneSelf {
			return rune(v)
		}
		return buffer.RawByteBase + rune(v&0xff)
	}
	r := rune(v)
	if !utf8.ValidRune(r) {
		r = utf8.RuneError
	}
	return r
}

// finishHex inserts the character whose hex code was collected after ^X (see
// hexEntryRune). With no digits the ^X itself stays, a literal character (nvi
// v_txt.c: txt_hex runs only once a digit follows the ^X).
func (m *vimode) finishHex(e *Engine) {
	m.hexMode = false
	m.phClear(e)
	if len(m.hexBuf) == 0 {
		m.insertRune(e, 0x18)
		m.insertText = append(m.insertText, 0x18)
		return
	}
	r := hexEntryRune(m.hexBuf, e.scr.opts.Bool("unicode"))
	m.hexBuf = m.hexBuf[:0]
	m.insertRune(e, r)
	m.insertText = append(m.insertText, r)
}

func hexVal(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10
	case r >= 'A' && r <= 'F':
		return int(r-'A') + 10
	}
	return 0
}

func (m *vimode) finishInsert(e *Engine) {
	s := e.scr

	// A pending ^X hex entry is completed by ESC.
	if m.hexMode {
		m.finishHex(e)
	}

	m.repeatInsert(e)

	// A line left holding only its autoindent is emptied (nvi txt_ai_resolve).
	m.aiResolve(e)

	m.saveInsKeys()

	// The first line of an input of several is stored, and so redrawn, now
	// (nvi txt_resolve: db_set for it, db_append without a screen update
	// for the others).
	if len(m.insBreaks) > 0 {
		s.smSet = m.insBreaks[0].line
	}

	m.inserting = false
	m.replaceMode = false
	s.mode = ModeCommand
	s.showModeLabel = "Command"
	if s.cursor.Col > 0 {
		s.cursor.Col--
	}
	// nvi writes the input's line back however it ends (vi/v_txt.c
	// txt_resolve), so an input that changed nothing is still a change
	// for u and U (D316). In an empty file that write makes line 1, empty
	// (D324).
	if s.store.Lines() == 0 {
		s.setFirstLine(nil)
	} else if !s.log.Pending() {
		s.touchLine(s.cursor.Line)
	}
	e.endChange()
	s.clampCursor()
	// Every input that ends sets dot, one that typed nothing too: nvi's
	// vi loop makes any command with V_DOT that succeeded the dot command
	// (vi/vi.c), and an empty i, a, A, I or R succeeds. Its '.' repeats
	// the empty input, a change for u (D499).
	m.changed = true
}

// saveInsKeys keeps the keys of the input just ended for a later ^@, even
// when there are none: nvi records every text input (TXT_RECORD), so after
// an empty one ^@ replays nothing. A '.' replay records nothing (nvi clears
// TXT_RECORD when it sets TXT_REPLAY).
func (m *vimode) saveInsKeys() {
	if m.replaying {
		return
	}
	m.savedKeys = append(m.savedKeys[:0], m.insKeys...)
}

// replayPrevInsert is ^@ typed as the first key of an insert: the keys of
// the previous input go in again, as typed (erase keys, <CR>, ^W ... act as
// they did), and the insert ends as if by <Esc>, its count repeating the
// replayed keys. With no previous input it just ends (nvi v_txt.c "goto
// done", which skips the count).
func (m *vimode) replayPrevInsert(e *Engine) {
	keys := slices.Clone(m.savedKeys)
	if len(keys) == 0 {
		m.insertCount = 1
	} else {
		m.insReplay = true
		m.replayInsKeys(e, keys)
		m.insReplay = false
		m.insKeys = append(m.insKeys, keys...)
	}
	if m.inserting {
		m.finishInsert(e)
	}
}

// recordInsKey records a key typed in this insert, for a count to repeat
// (deferred by insertKey). The keys that end the insert (<Esc>, ^C, ^Z) are
// not recorded, nor are the arrow keys, which apply the count at once (see
// repeatInsert) and re-anchor the insert.
func (m *vimode) recordInsKey(ev KeyEvent) {
	if m.abSkipRecord {
		m.abSkipRecord = false
		return
	}
	if !m.inserting {
		return
	}
	switch ev.Key {
	case KeyLeft, KeyRight, KeyUp, KeyDown:
		return
	}
	m.insKeys = append(m.insKeys, ev)
}

// replayInsKeys runs the recorded keys of this insert again, for a count.
// Runs of plain keys go in as one splice (see plainKeyRun).
func (m *vimode) replayInsKeys(e *Engine, keys []KeyEvent) {
	for i := 0; i < len(keys) && m.inserting; {
		if n := m.plainKeyRun(e, keys[i:]); n > 0 {
			m.typeRuns(e, keys[i:i+n])
			i += n
			continue
		}
		if n := pasteRun(keys[i:]); n > 0 {
			m.insertPaste(e, keys[i:i+n])
			i += n
			continue
		}
		m.insertKey(e, keys[i])
		i++
	}
}

// abbrevKey is nvi's abbreviation check (vi/v_txt.c txt_abbrev), made
// before the key ev -- a non-word character, <CR>, <NL>, <Esc> or an arrow
// -- is entered. When the word before the cursor (see abbrevWord) is an
// abbreviation, the word is erased (in R mode its overwritten characters
// come back) and its expansion is fed back as input, followed by ev when
// trigger is set; abbrevKey then reports true and ev is handled there.
// The keys recorded for '.', for a count and for ^@ get the expansion in
// place of the word, and they replay with abbreviations off (TXT_REPLAY),
// so a later '.' inserts what was inserted (D167, D272).
func (m *vimode) abbrevKey(e *Engine, ev KeyEvent, trigger bool) bool {
	return m.abbrevKeyRec(e, ev, trigger, 0)
}

// abbrevKeyRec is abbrevKey, also dropping the drop recorded keys before
// ev when the abbreviation expands.
func (m *vimode) abbrevKeyRec(e *Engine, ev KeyEvent, trigger bool, drop int) bool {
	s := e.scr
	if m.abState != abInWord || m.replaying || m.insReplay {
		return false
	}
	line := s.lineView(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	start, rhs, ok := e.abbrevWord(line, col, m.insertLo(e))
	if !ok {
		return false
	}
	word := cloneR(line[start:col])
	m.insertEraseTo(e, start)
	// ev is the last recorded key: take it off while the expansion goes in
	// (it is recorded again when fed back), and the word with it.
	var last []KeyEvent
	if n := len(m.rec); n > 0 {
		last = append(last, m.rec[n-1])
		m.rec = m.rec[:max(n-1-drop, 0)]
	}
	m.rec = unrecordWord(m.rec, word)
	m.insKeys = unrecordWord(m.insKeys, word)
	if n := len(m.insertText) - len(word); n >= 0 && slices.Equal(m.insertText[n:], word) {
		m.insertText = m.insertText[:n]
	}
	if trigger {
		e.pushAbbrev(rhs, &ev)
		m.abSkipRecord = true
	} else {
		e.pushAbbrev(rhs, nil)
		m.rec = append(m.rec, last...)
	}
	return true
}

// unrecordWord takes the keys of an abbreviated word off the end of a key
// record: the word's own keys when they end it, else (the word was edited
// while typed) erase keys that remove it again when the record replays.
func unrecordWord(keys []KeyEvent, word []rune) []KeyEvent {
	if n := len(keys) - len(word); n >= 0 {
		match := true
		for i, r := range word {
			if k := keys[n+i]; k.Key != KeyNone || k.Mods != 0 || k.Rune != r {
				match = false
				break
			}
		}
		if match {
			return keys[:n]
		}
	}
	for range word {
		keys = append(keys, KeyEvent{Key: KeyBackspace})
	}
	return keys
}

// interruptInsert ends the insert for ^C, the interrupt character. nvi
// (v_txt.c E_INTERRUPT, "goto k_escape") ends it as <Esc> does but without
// the count repeat, and reports "Interrupted". A '.' of such an insert also
// inserts the text once: the recorded command ends with this ^C.
func (m *vimode) interruptInsert(e *Engine) {
	m.abbrevKey(e, KeyEvent{}, false)
	m.insertCount = 1
	m.finishInsert(e)
	if !m.replaying {
		e.scr.msg, e.scr.msgKind = e.intrMsg(), MsgError
	}
}

// maxInsertRepeat bounds the keys a counted insert replays in all (count-1
// passes of the typed keys): far more than any real use needs, and small
// enough that the repeated text fits in memory.
const maxInsertRepeat = 100_000_000

// repeatInsert repeats the insert for its count (3ifoo<Esc>, 3o<Esc>,
// 2ia<CR>b<Esc>) and drops the count. nvi (v_txt.c K_ESCAPE, rcount) runs
// the keys typed again, rcount-1 times, as one continuous insert: <CR>s,
// erase keys, ^T/^D and wrapmargin breaks act in each repetition as they did
// when typed. o and O start each repetition on a new line (TXT_ADDNEWLINE:
// "goto k_cr"), and R inserts rather than overtypes after the first pass.
// An arrow key applies the count too: nvi's arrows are <Esc><motion>a.
func (m *vimode) repeatInsert(e *Engine) {
	if m.insertCount <= 1 {
		return
	}
	keys := slices.Clone(m.insKeys)
	passes := m.insertCount - 1
	if passes > maxInsertRepeat/max(1, len(keys)) {
		// A count this large cannot be carried out: the repeated text
		// would not fit in memory (nvi spends hours in its loop). Keep the
		// typed text once and report it rather than crash or hang.
		e.scr.msg, e.scr.msgKind = "Count too large; the text was inserted once", MsgError
		e.fe.Bell()
		m.insertCount = 1
		return
	}
	nText := len(m.insertText)
	replace := m.replaceMode
	m.insReplay = true
	m.replaceMode = false
	openEach := m.insertCmd == 'o' || m.insertCmd == 'O'
	if !openEach && len(keys) > 0 && (m.plainKeyRun(e, keys) == len(keys) || pasteRun(keys) == len(keys)) {
		// Plain or pasted keys only: the repetitions go in one after another at
		// the cursor, so splice them in as one run, not a line copy
		// per repetition.
		keys = slices.Repeat(keys, passes)
		passes = 1
	}
	for range passes {
		if openEach {
			m.insertNewline(e)
		}
		m.replayInsKeys(e, keys)
		if m.hexMode {
			m.finishHex(e) // the replayed <Esc> ends a ^X entry (nvi txt_hex)
		}
	}
	m.insReplay = false
	m.replaceMode = replace // an arrow key goes on in R mode (D223)
	m.insertText = m.insertText[:nText]
	m.insertCount = 1
}
