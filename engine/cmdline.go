package engine

import (
	"golang.org/x/text/unicode/norm"
)

// colonEditOpts configures shared colon/ex command-line editing (nvi v_tcmd).
type colonEditOpts struct {
	leaveOnEmptyBackspace bool   // vi colon: backspace past start cancels the line
	onBackspaceOut        func() // called after a backspace past the start left the line
	onEnter               func(line string)
	onEscape              func()

	// onEscapeLine, when set, makes <escape> end the line the way <CR>
	// does: nvi v_tcmd gives every vi prompt (: / ? !) TXT_ESCAPE, so an
	// <escape> runs the line ("historic vi"). line is the text typed. When
	// nil, <escape> cancels the line through onEscape.
	onEscapeLine func(line string)
	// filec reports that the prompt does file-name completion (nvi
	// TXT_FILEC: the : and ! prompts; govi's own ex screen does too). With filec set to <escape>, the key
	// completes and never ends the line (nvi v_txt.c txt_fc).
	filec bool

	// onCedit, when set, enables the cedit trigger (nvi TXT_CEDIT): typing
	// the cedit character ends the input and opens the history window.
	// The vi ':' prompt sets it, and in govi the / and ? prompts. line is any text already typed.
	onCedit func(line string)

	// prompt marks the vi : / ? ! prompt, which nvi reads as text input
	// with abbreviations and input maps (v_tcmd TXT_MAPINPUT): an ex a/i/c
	// text line or an ex-mode command line has neither (ex/ex_txt.c).
	prompt bool
}

// colonEditKey handles one key on a colon-style input line: control characters
// (^V quote, ^U kill, ^W word erase, ^H erase, ^X hex) and plain text.
func (e *Engine) colonEditKey(ev KeyEvent, opts colonEditOpts) {
	s := e.scr

	quoted := s.cmdLiteralNext
	if quoted {
		s.cmdLiteralNext = false
		// A quoted <newline> still ends the line (nvi v_txt.c applies
		// Q_VTHIS to every key but K_NL), so ":map ^V^J dd" runs ":map"
		// and leaves " dd" to vi (D161). A quoted <Enter> stays literal.
		if !isLinefeedEvent(ev) {
			if r, ok := literalRune(ev); ok {
				s.colon = appendColonRune(s.colon, r)
			}
			return
		}
	}

	// ^X hex entry works as in insert mode (nvi v_txt K_HEXCHAR, txt_hex):
	// the ^X and its digits show on the line; up to 6 digits (2 with
	// nounicode) make one character, and the first other key ends it. With no
	// digits the ^X stays, a literal character, and an erase key erases it.
	if s.cmdHexMode {
		if ev.Key == KeyNone && ev.Mods&(ModCtrl|ModAlt) == 0 && isHexDigit(ev.Rune) {
			s.cmdHexBuf = append(s.cmdHexBuf, ev.Rune)
			if len(s.cmdHexBuf) >= hexEntryMax(s.opts) {
				s.colon = appendColonRune(s.colon, s.cmdlineFinishHex())
			}
			return
		}
		if isEraseKey(ev) && len(s.cmdHexBuf) == 0 {
			s.cmdHexMode = false
			return
		}
		s.colon = appendColonRune(s.colon, s.cmdlineFinishHex())
	}

	// On the vi prompt, as in insert mode, an erase or kill key just after
	// a '\\' replaces it with itself (nvi v_txt.c K_BACKSLASH).
	bsQuote := s.cmdBsQuote
	s.cmdBsQuote = false
	if bsQuote && (isEraseKey(ev) || isKillKey(ev) || ev.Rune == 0x15) {
		if n := len(s.colon); n > 0 && s.colon[n-1] == '\\' {
			if r, ok := literalRune(ev); ok {
				s.colon[n-1] = r
				return
			}
		}
	}

	if colonInterrupt(ev) {
		s.resetColonEdit()
		if opts.onEscape != nil {
			opts.onEscape()
		}
		// On a vi prompt (: / ? !) the interrupt cancels the line and is
		// reported, as nvi's vi loop reports it ("236|Interrupted"). nvi
		// goes on to run the line, as <escape> would (TXT_ESCAPE), which
		// govi does not copy (D204, D291).
		if opts.prompt {
			s.msg, s.msgKind = "Interrupted", MsgError
		}
		return
	}

	// cedit trigger (nvi v_txt.c: checked when not quoted, before the special
	// character handling, so a cedit of <escape> or a control character wins
	// over the cancel/edit-key meanings). When cedit and filec share the same
	// character, cedit wins only at the first input column (govi's colon
	// editor is append-only, so that degenerates to "the line is empty");
	// otherwise fall through to file completion.
	// A pasted <tab> is only a tab, whatever a typed one would do.
	pastedTab := e.paste != pasteOff && (ev.Rune == '\t' || ev.Key == KeyTab)
	if pastedTab {
		ev = KeyEvent{Rune: '\t'}
	}
	if opts.onCedit != nil && !pastedTab && !quoted && !bsQuote && e.ceditTriggerKey(ev) {
		fc := s.opts.Str("filec")
		ce := s.opts.Str("cedit")
		if fc == "" || fc[0] != ce[0] || len(s.colon) == 0 {
			line := string(s.colon)
			s.resetColonEdit()
			opts.onCedit(line)
			return
		}
	}

	// The filec character too comes before the meaning a control character
	// has here: with filec ^W, ^W completes a name (nvi v_txt.c; D595).
	// After a '\\' or a ^V both are ordinary characters.
	if opts.filec && !pastedTab && !quoted && !bsQuote && e.colonFilecKey(ev) {
		if kind, from := e.colonCompleteAt(); kind != completeNone {
			e.colonComplete(kind, from)
			return
		}
	}

	if colonControlKey(ev, s) {
		return
	}

	// A non-word character, <CR>, <NL> or <Esc> ends a word that may be
	// an abbreviation (D168).
	if opts.prompt && colonAbbrevTrigger(ev) && e.colonAbbrevKey(ev) {
		return
	}

	switch {
	case isNewlineEvent(ev):
		line := string(s.colon)
		s.resetColonEdit()
		opts.onEnter(line)
	case ev.Key == KeyEscape && opts.onEscapeLine != nil:
		if fc := s.opts.Str("filec"); opts.filec && !bsQuote && fc != "" && fc[0] == 0x1b {
			e.colonComplete(completeFile, 0)
			return
		}
		line := string(s.colon)
		s.resetColonEdit()
		opts.onEscapeLine(line)
	case ev.Key == KeyEscape:
		s.resetColonEdit()
		if opts.onEscape != nil {
			opts.onEscape()
		}
	case ev.Key == KeyBackspace || ev.Rune == '\b' || ev.Rune == 0x7f:
		if len(s.colon) == 0 && opts.leaveOnEmptyBackspace {
			s.mode = ModeCommand
			s.filterL1, s.filterL2 = 0, 0
			if opts.onBackspaceOut != nil {
				opts.onBackspaceOut()
			}
		} else {
			s.colonBackspace()
		}
	default:
		if ev.Rune != 0 && ev.Rune != 0x1b {
			if opts.prompt {
				if ev.Rune == ' ' || ev.Rune == '\t' {
					e.colonUnmapCheck()
				}
				s.cmdAbState = abNext(s.cmdAbState, ev.Rune)
			}
			s.colon = appendColonRune(s.colon, ev.Rune)
			s.cmdBsQuote = opts.prompt && ev.Rune == '\\'
		}
	}
}

// colonAbbrevTrigger reports whether ev, reaching the prompt's text
// handling, is a key that ends a word for the abbreviation check: <CR>,
// <NL>, <Esc>, or a non-word character entered as text.
func colonAbbrevTrigger(ev KeyEvent) bool {
	switch {
	case isNewlineEvent(ev), ev.Key == KeyEscape:
		return true
	case ev.Key != KeyNone || ev.Mods&(ModCtrl|ModAlt) != 0:
		return false
	}
	r := ev.Rune
	return r != 0 && r != 0x1b && r != '\b' && r != 0x7f && !isWordRune(r)
}

func appendColonRune(colon []rune, r rune) []rune {
	return []rune(norm.NFC.String(string(append(colon, r))))
}

func colonInterrupt(ev KeyEvent) bool {
	if ev.Rune == 0x03 {
		return true
	}
	return ev.Mods&ModCtrl != 0 && ev.Key == KeyNone && (ev.Rune == 'c' || ev.Rune == 'C')
}

func colonControlKey(ev KeyEvent, s *screen) bool {
	if ev.Mods&ModCtrl != 0 && ev.Key == KeyNone {
		switch ev.Rune {
		case 'j':
			// ^J <newline> executes the line like <Enter> (nvi K_NL): leave
			// it for the caller's newline case, not the literal default.
			return false
		case 'v', 'q': // literal next: ^V or ^Q (D366)
			s.cmdLiteralNext = true
			return true
		case 'u':
			s.colonKill()
			return true
		case 'w':
			s.colonWordErase()
			return true
		case 'h':
			s.colonBackspace()
			return true
		case 'x':
			s.cmdHexMode = true
			s.cmdHexBuf = s.cmdHexBuf[:0]
			return true
		default:
			if r, ok := ctrlRune(ev); ok {
				s.colon = appendColonRune(s.colon, r)
				return true
			}
		}
	}
	switch ev.Rune {
	case 0x15: // ^U VKILL
		s.colonKill()
		return true
	case 0x16, 0x11: // ^V ^Q VLNEXT (D366)
		s.cmdLiteralNext = true
		return true
	case 0x17: // ^W VWERASE
		s.colonWordErase()
		return true
	case 0x18: // ^X hex entry
		s.cmdHexMode = true
		s.cmdHexBuf = s.cmdHexBuf[:0]
		return true
	}
	return false
}

func (s *screen) colonBackspace() {
	if len(s.colon) > 0 {
		s.colon = s.colon[:len(s.colon)-1]
	}
}

func (s *screen) colonKill() {
	s.colon = nil
}

func (s *screen) colonWordErase() {
	col := len(s.colon)
	i := col
	for i > 0 && (s.colon[i-1] == ' ' || s.colon[i-1] == '\t') {
		i--
	}
	if i > 0 {
		if isWordRune(s.colon[i-1]) {
			for i > 0 && isWordRune(s.colon[i-1]) {
				i--
			}
		} else {
			for i > 0 && !isWordRune(s.colon[i-1]) && s.colon[i-1] != ' ' && s.colon[i-1] != '\t' {
				i--
			}
		}
	}
	s.colon = s.colon[:i]
}

func (s *screen) cmdlineFinishHex() rune {
	s.cmdHexMode = false
	if len(s.cmdHexBuf) == 0 {
		return 0x18
	}
	r := hexEntryRune(s.cmdHexBuf, s.opts.Bool("unicode"))
	s.cmdHexBuf = s.cmdHexBuf[:0]
	return r
}

func (s *screen) resetColonEdit() {
	s.cmdLiteralNext = false
	s.cmdBsQuote = false
	s.cmdHexMode = false
	s.cmdHexBuf = s.cmdHexBuf[:0]
}

// colonDisplayMessage formats the in-progress colon/ex command line for the
// status line.
func (v view) colonDisplayMessage() string {
	if v.s.colonShifts() {
		return v.s.colonLeftRight()
	}
	text := FormatColonLine(v.s.colonLineRunes(), v.s.opts.Int("tabstop"), v.s.opts.Bool("list"), v.s.statusCols())
	if v.s.cmdLiteralNext {
		text += "^"
	}
	return text
}

// colonLineRunes is the colon line being typed: the prompt and the text.
func (s *screen) colonLineRunes() []rune {
	line := s.colon
	if sc := s.subConfirm; sc != nil && sc.line {
		// An ex-mode :s///c answer, typed after the ^ line's "[ynq]".
		line = append([]rune(sc.prompt), line...)
	} else if s.exInput == nil && s.exCont == "" {
		prefix := s.cmdPrefix
		if prefix == 0 {
			prefix = ':'
		}
		line = append([]rune{prefix}, line...)
	}
	if s.cmdHexMode {
		// A pending ^X and its digits are shown (nvi keeps them in the line).
		line = append(append(append([]rune(nil), line...), 0x18), s.cmdHexBuf...)
	}
	return line
}

// colonDisplayLine is the colon line laid out as one unfolded line, for a
// leftright screen (nvi draws the line being typed on the info line as a
// text row: list shows its tabs as ^I but adds no $). A pending literal
// ^V shows as a ^ after it.
func (s *screen) colonDisplayLine() DisplayLine {
	line := s.colonLineRunes()
	if s.cmdLiteralNext {
		line = append(append([]rune(nil), line...), '^')
	}
	return makeDisplayLine(line, s.opts.Int("tabstop"), s.opts.Bool("list"))
}

// colonShifts reports whether the line being typed on the bottom row
// scrolls sideways: the vi colon line (and the search and ! prompts) of a
// leftright screen, which nvi types on its info line. The ex a/i/c text
// lines and an ex-mode :s///c answer are ex input, which does not.
func (s *screen) colonShifts() bool {
	if !s.leftright() || s.exInput != nil {
		return false
	}
	sc := s.subConfirm
	return sc == nil || !sc.line
}

// colonLeftRight is the colon line as a leftright screen shows it: one row,
// shifted s.colonLeft columns (see leftright.go), which keeps the cursor at
// its end on the screen.
func (s *screen) colonLeftRight() string {
	dl := s.colonDisplayLine()
	var out []rune
	for _, g := range LeftRightLayout(dl, s.colonLeft, s.opts.Int("tabstop"), s.statusCols(), false) {
		for _, c := range g.Cells {
			if c.Rune != 0 {
				out = append(out, c.Rune)
				out = append(out, c.Comb...)
			}
		}
	}
	return string(out)
}
