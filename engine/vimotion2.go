package engine

// Additional motions: % (match), sentences ( ), paragraphs { }, sections
// [[ ]], and _ . These mirror nvi's vi/v_match.c, v_sentence.c, v_paragraph.c,
// and v_section.c.

// Synthetic motion keys for the two-character section commands.
const (
	sectionFwdMotion  = rune(0xE002) // ]]
	sectionBackMotion = rune(0xE003) // [[
)

func (s *screen) runeAtPos(p Pos) rune {
	ln := s.lineView(p.Line)
	if p.Col >= len(ln) {
		return '\n'
	}
	return ln[p.Col]
}

func isBracket(r rune) rune {
	switch r {
	case '(':
		return ')'
	case ')':
		return '('
	case '[':
		return ']'
	case ']':
		return '['
	case '{':
		return '}'
	case '}':
		return '{'
	case '<':
		return '>'
	case '>':
		return '<'
	}
	return 0
}

func isOpenBracket(r rune) bool { return r == '(' || r == '[' || r == '{' || r == '<' }

// matchMotion implements %: find the next bracket on the line and jump to its
// match, tracking nesting across lines. Inclusive for operators.
func (e *Engine) matchMotion() (motion, bool) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	start := -1
	var ch rune
	for i := s.cursor.Col; i < len(line); i++ {
		if isBracket(line[i]) != 0 {
			start = i
			ch = line[i]
			break
		}
	}
	if start < 0 {
		e.markBerr("No match character on this line")
		return motion{}, false
	}
	want := isBracket(ch)
	forward := isOpenBracket(ch)
	p, ok := s.matchBracket(Pos{Line: s.cursor.Line, Col: start}, ch, want, forward)
	if !ok {
		e.markBerr("Matching character not found")
		return motion{}, false
	}
	return motion{to: p, inclusive: true, wholeLines: true}, true
}

// matchBracket finds the bracket want that matches the bracket ch at p,
// scanning forward or backward with nesting. It works a line at a time: the
// match can be the whole file away.
func (s *screen) matchBracket(p Pos, ch, want rune, forward bool) (Pos, bool) {
	depth := 0
	found := func(r rune) bool {
		switch r {
		case ch:
			depth++
		case want:
			depth--
			return depth == 0
		}
		return false
	}
	line := s.lineView(p.Line)
	if forward {
		n := s.lineCount()
		for col := p.Col; ; col = 0 {
			for i := col; i < len(line); i++ {
				if found(line[i]) {
					return Pos{Line: p.Line, Col: i}, true
				}
			}
			if p.Line++; p.Line > n {
				return Pos{}, false
			}
			line = s.lineView(p.Line)
		}
	}
	for col := p.Col; ; col = len(line) - 1 {
		for i := col; i >= 0; i-- {
			if found(line[i]) {
				return Pos{Line: p.Line, Col: i}, true
			}
		}
		if p.Line--; p.Line < 1 {
			return Pos{}, false
		}
		line = s.lineView(p.Line)
	}
}

// findOpenMatch returns the position of the open bracket matching the close
// bracket at p, scanning backward with nesting. ok is false if p is not a close
// bracket or no match is found.
func (e *Engine) findOpenMatch(p Pos) (Pos, bool) {
	s := e.scr
	ch := s.runeAtPos(p)
	want := isBracket(ch)
	if want == 0 || isOpenBracket(ch) {
		return Pos{}, false
	}
	return s.matchBracket(p, ch, want, false)
}

// isBlankLine reports whether a line ends a paragraph: empty, or holding only
// spaces and tabs (nvi v_paragraph.c: len == 0 || v_isempty()).
func (s *screen) isBlankLine(lno int64) bool {
	return vcsLineEmpty(s.lineView(lno))
}

// macroHits counts the two-character groups of an nroff macro list (the
// paragraphs or sections option) that name the macro on line ln: the line
// starts with '.', its next character is the group's first, and either the
// character after it is the group's second, or the group's second is a space
// and the line is just the two characters (".H" matches "H "; so does
// ".H text"). nvi tests every group and counts each match, so a line named by
// two groups counts twice (vi/v_paragraph.c INTEXT_CHECK, vi/v_section.c).
// nvi compares the option's chars with the line's wide chars, so a byte of
// 0x80 or more (a negative char) never matches.
func macroHits(list string, ln []rune) int {
	if len(ln) < 2 || ln[0] != '.' {
		return 0
	}
	n := 0
	for i := 0; i+1 < len(list); i += 2 {
		a, b := list[i], list[i+1]
		if a >= 0x80 || rune(a) != ln[1] {
			continue
		}
		if b == ' ' && len(ln) == 2 || len(ln) > 2 && b < 0x80 && rune(b) == ln[2] {
			n++
		}
	}
	return n
}

// paraHits reports how many paragraph boundaries a text line is for { and }
// while the scan is in text (nvi INTEXT_CHECK): one for a line starting with
// a form feed (^L), which counts whatever the options hold, else the macro
// matches against the paragraphs and sections options together (nvi's
// v_buildps list). Such a line does not switch the scan to blank lines.
func (s *screen) paraHits(lno int64) int {
	ln := s.lineView(lno)
	if len(ln) > 0 && ln[0] == '\f' {
		return 1
	}
	return macroHits(s.opts.s["paragraphs"]+s.opts.s["sections"], ln)
}

// paraNonblank is nvi's nonblank() (common/util.c): the first non-blank
// column, or the last column of a line holding only blanks.
func (s *screen) paraNonblank(lno int64) int {
	ln := s.lineView(lno)
	for i, r := range ln {
		if !isCsBlank(r) {
			return i
		}
	}
	return max(0, len(ln)-1)
}

// paragraphFwd implements }, after nvi v_paragraphf. Starting in text it
// crosses 2*count-1 text/blank transitions, starting on a blank line 2*count,
// and lands on the blank line where the last one happens. Running off the end
// of the file goes to the end of the last line.
//
// As an operator target the range ends on the line before that blank line,
// and is whole lines when the cursor is at or before the line's first
// non-blank (VM_LMODE).
func (e *Engine) paragraphFwd(count int) (motion, bool) {
	s := e.scr
	cur := s.cursor
	last := s.lineCount()
	if s.store.Lines() == 0 {
		// An empty file: } historically worked there.
		return motion{to: Pos{Line: 1, Col: 0}, promote: true}, true
	}
	isOp := e.vi.op != 0
	lmode := cur.Col == 0 || cur.Col <= s.paraNonblank(cur.Line)

	cnt := 2 * count
	inText := !s.isBlankLine(cur.Line)
	if inText {
		cnt--
	}
	for lno := cur.Line + 1; lno <= last; lno++ {
		blank := s.isBlankLine(lno)
		if inText && !blank {
			// A ^L or macro line counts but stays text.
			n := s.paraHits(lno)
			if n == 0 {
				continue
			}
			if cnt > n {
				cnt -= n
				continue
			}
		} else {
			if inText != blank {
				continue // no transition
			}
			inText = !blank
			if cnt--; cnt > 0 {
				continue
			}
		}
		if !isOp {
			return motion{to: Pos{Line: lno, Col: 0}, promote: true}, true
		}
		// The motion component ends at the end of the previous line.
		if lmode {
			return motion{to: Pos{Line: lno - 1}, linewise: true}, true
		}
		return motion{to: Pos{Line: lno - 1, Col: s.lineLen(lno - 1)}}, true
	}

	// EOF is a movement sink, except from the last character of the last
	// line, where nvi reports "Already at end-of-file" (and an operator fails).
	if cur.Line == last && cur.Col >= s.lineLen(last)-1 {
		e.downErr(last)
		return motion{}, false
	}
	if isOp && lmode {
		// nvi deletes whole lines to EOF, then puts the cursor on the first
		// non-blank (vi/v_paragraph.c sets VM_RCM_SETFNB for d only).
		return motion{to: Pos{Line: last}, linewise: true, fnb: e.vi.op == 'd'}, true
	}
	// nvi's } goes to column 0 of the last line when it starts above it, and a
	// characterwise d} leaves the last line's tail: it uses the length of the
	// line past EOF (zeroed by the failed db_get) where its comment says the
	// end of the last line. govi goes to, and cuts through, the end of the
	// last line, as the comment intends.
	return motion{to: Pos{Line: last, Col: s.lineLen(last)}, promote: true}, true
}

// paragraphBack implements {, after nvi v_paragraphb: the mirror image of },
// landing on column 0 of the blank line, or of line 1. As an operator target
// from line 1 column 0 it fails.
func (e *Engine) paragraphBack(count int) (motion, bool) {
	s := e.scr
	cur := s.cursor
	if e.vi.op != 0 && cur.Line == 1 && cur.Col == 0 {
		e.upErr(1)
		return motion{}, false
	}
	cnt := 2 * count
	inText := !s.isBlankLine(cur.Line)
	start := cur.Line - 1
	if inText {
		cnt--
		// "If the starting cursor is past the first column, the current
		// line is checked for a paragraph" (nvi v_paragraphb). nvi tests
		// the column after an operator has moved the start one left.
		col := cur.Col
		if e.vi.op != 0 {
			col--
		}
		if col > 0 {
			start = cur.Line
		}
	}
	for lno := start; lno >= 1; lno-- {
		blank := s.isBlankLine(lno)
		if inText && !blank {
			// A ^L or macro line counts but stays text.
			n := s.paraHits(lno)
			if n >= cnt {
				return motion{to: Pos{Line: lno, Col: 0}, promote: true}, true
			}
			cnt -= n
			continue
		}
		if inText != blank {
			continue // no transition
		}
		inText = !blank
		if cnt--; cnt == 0 {
			return motion{to: Pos{Line: lno, Col: 0}, promote: true}, true
		}
	}
	return motion{to: Pos{Line: 1, Col: 0}, promote: true}, true
}

// underscoreMotion implements _: count-1 lines down, to the first non-blank.
// Linewise.
func (e *Engine) underscoreMotion(count int) (motion, bool) {
	s := e.scr
	lno := s.cursor.Line + int64(count) - 1
	// A count moves down count-1 lines, failing past the end of the file like
	// j (nvi v_left.c v_cfirst calls v_down).
	if lno > s.lineCount() {
		e.downErr(s.cursor.Line)
		return motion{}, false
	}
	lno = clampLine(s, lno)
	return motion{to: Pos{Line: lno, Col: s.nviNonblank(lno)}, linewise: true}, true
}

func isCsBlank(r rune) bool { return r == ' ' || r == '\t' }

func isSentenceCloser(r rune) bool {
	return r == ')' || r == ']' || r == '"' || r == '\''
}

// Character-stream cursor flags, mirroring nvi's VCS (vi/getc.c).
const (
	csOK  = 0
	csEMP = 1 // empty line (blank or whitespace-only)
	csEOF = 2 // end of file
	csEOL = 3 // end of line
	csSOF = 4 // start of file
)

// vcs is a character-stream cursor that walks the buffer one rune at a time,
// reporting end-of-line, empty-line, and file boundaries as flags. It is a
// direct port of nvi's VCS / cs_* routines (vi/getc.c). Empty lines include
// whitespace-only lines, since the sentence routines ignore whitespace.
type vcs struct {
	s     *screen
	lno   int64
	cno   int
	line  []rune
	ch    rune
	flags int
}

func vcsLineEmpty(line []rune) bool {
	for _, r := range line {
		if !isCsBlank(r) {
			return false
		}
	}
	return true
}

// csInit positions a stream cursor at (lno, cno); mirrors cs_init.
func (s *screen) csInit(lno int64, cno int) *vcs {
	c := &vcs{s: s, lno: lno, cno: cno, line: s.lineView(lno)}
	if len(c.line) == 0 || vcsLineEmpty(c.line) {
		c.cno = 0
		c.flags = csEMP
	} else {
		c.flags = csOK
		c.cno = snapCommandCol(c.line, min(c.cno, len(c.line)-1))
		c.ch = c.line[c.cno]
	}
	return c
}

// seek repositions the cursor at a known in-text rune (flags==csOK); used to
// retry from a remembered sentence end.
func (c *vcs) seek(lno int64, cno int) {
	c.lno = lno
	c.line = c.s.lineView(lno)
	if len(c.line) == 0 || vcsLineEmpty(c.line) {
		c.cno = 0
		c.flags = csEMP
		return
	}
	c.flags = csOK
	if cno >= len(c.line) {
		cno = len(c.line) - 1
	}
	c.cno = cno
	c.ch = c.line[cno]
}

// next advances one rune; mirrors cs_next.
func (c *vcs) next() {
	switch c.flags {
	case csEMP, csEOL:
		c.lno++
		if c.lno > c.s.lineCount() {
			c.lno--
			c.flags = csEOF
			break
		}
		c.line = c.s.lineView(c.lno)
		if len(c.line) == 0 || vcsLineEmpty(c.line) {
			c.cno = 0
			c.flags = csEMP
		} else {
			c.flags = csOK
			c.cno = 0
			c.ch = c.line[0]
		}
	case csOK:
		// A combining mark is not a character of its own: it goes with
		// the one before it (D474).
		if nb, ok := nextBase(c.line, c.cno); !ok {
			c.flags = csEOL
		} else {
			c.cno = nb
			c.ch = c.line[c.cno]
		}
	case csEOF:
		// Movement sink.
	}
}

// prev retreats one rune; mirrors cs_prev.
func (c *vcs) prev() {
	switch c.flags {
	case csEMP, csEOL:
		if c.lno == 1 {
			c.flags = csSOF
			break
		}
		c.lno--
		c.line = c.s.lineView(c.lno)
		if len(c.line) == 0 || vcsLineEmpty(c.line) {
			c.cno = 0
			c.flags = csEMP
		} else {
			c.flags = csOK
			c.cno = baseColLeft(c.line, len(c.line)-1)
			c.ch = c.line[c.cno]
		}
	case csEOF, csOK:
		if c.cno == 0 {
			if c.lno == 1 {
				c.flags = csSOF
			} else {
				c.flags = csEOL
			}
		} else {
			c.cno--
			if b, ok := prevBase(c.line, c.cno+1); ok {
				c.cno = b
			}
			c.ch = c.line[c.cno]
		}
	case csSOF:
		// Movement sink.
	}
}

// fblank eats forward to the next non-whitespace character; mirrors cs_fblank.
func (c *vcs) fblank() {
	for {
		c.next()
		if c.flags == csEOL || c.flags == csEMP || (c.flags == csOK && isCsBlank(c.ch)) {
			continue
		}
		break
	}
}

// bblank eats backward to the previous non-whitespace character; mirrors cs_bblank.
func (c *vcs) bblank() {
	for {
		c.prev()
		if c.flags == csEOL || c.flags == csEMP || (c.flags == csOK && isCsBlank(c.ch)) {
			continue
		}
		break
	}
}

// sentenceResult converts a stream-cursor position into a motion target.
func (e *Engine) sentenceResult(c *vcs) (motion, bool) {
	s := e.scr
	lno := c.lno
	if lno < 1 {
		lno = 1
	}
	if lno > s.lineCount() {
		lno = s.lineCount()
	}
	col := c.cno
	ll := s.lineLen(lno)
	if c.flags == csEMP || ll == 0 {
		col = 0
	} else if col >= ll {
		col = ll - 1
	} else if col < 0 {
		col = 0
	}
	return motion{to: Pos{Line: lno, Col: col}, promote: true, endFlag: c.flags != csOK}, true
}

// Sentence motion state, mirroring nvi's enum in v_sentencef.
const (
	sentNone = iota
	sentPeriod
	sentBlank
)

// sentenceFwd implements ): move forward count sentences. A sentence ends at a
// '.', '!' or '?' followed by EOL or two blanks (one tab); an empty line is a
// boundary in its own right. Ported from nvi's v_sentencef (vi/v_sentence.c).
func (e *Engine) sentenceFwd(count int) (motion, bool) {
	s := e.scr
	start := s.cursor
	if s.store.Lines() == 0 {
		// nvi cs_init: "Empty file", M_BERR.
		e.motionBerr("Empty file")
		return motion{}, false
	}
	cs := s.csInit(start.Line, start.Col)
	cnt := count

	// If in white-space, the next start of sentence counts as one.
	if cs.flags == csEMP || (cs.flags == csOK && isCsBlank(cs.ch)) {
		cs.fblank()
		cnt--
		if cnt == 0 {
			if start.Line != cs.lno || start.Col != cs.cno {
				return e.sentenceResult(cs)
			}
			// Nothing but blanks up to the end of the file: nvi
			// returns 1 here without v_eof, so the command fails with
			// no bell and no message (D376).
			return motion{quiet: true}, false
		}
	}

	state := sentNone
	for {
		cs.next()
		if cs.flags == csEOF {
			break
		}
		if cs.flags == csEOL {
			if state == sentPeriod || state == sentBlank {
				cnt--
				if cnt == 0 {
					cs.next()
					if cs.flags == csOK && isCsBlank(cs.ch) {
						cs.fblank()
					}
					return e.sentenceResult(cs)
				}
			}
			state = sentNone
			continue
		}
		if cs.flags == csEMP { // An empty line is two sentences.
			cnt--
			if cnt == 0 {
				return e.sentenceResult(cs)
			}
			cs.fblank()
			cnt--
			if cnt == 0 {
				return e.sentenceResult(cs)
			}
			state = sentNone
			continue
		}
		switch cs.ch {
		case '.', '?', '!':
			state = sentPeriod
		case ')', ']', '"', '\'':
			if state != sentPeriod {
				state = sentNone
			}
		case ' ', '\t':
			if cs.ch == '\t' && state == sentPeriod {
				state = sentBlank
			}
			if state == sentPeriod {
				state = sentBlank
			} else {
				if state == sentBlank {
					cnt--
					if cnt == 0 {
						cs.fblank()
						return e.sentenceResult(cs)
					}
				}
				state = sentNone
			}
		default:
			state = sentNone
		}
	}

	// EOF is a movement sink, but it is an error not to have moved.
	if cs.lno == start.Line && cs.cno == start.Col {
		return motion{}, false
	}
	return e.sentenceResult(cs)
}

// sentenceBack implements (: move backward count sentences. Ported from nvi's
// v_sentenceb (vi/v_sentence.c).
func (e *Engine) sentenceBack(count int) (motion, bool) {
	s := e.scr
	start := s.cursor
	// "Historic vi permitted the user to hit SOF repeatedly" (nvi
	// v_sentenceb returns success): a bare ( there does nothing, with no
	// bell. With an operator govi still fails: nvi's operator then works on
	// an unset range (d( deletes the first character).
	if start.Line == 1 && start.Col == 0 {
		return motion{to: start}, e.vi.op == 0
	}
	cs := s.csInit(start.Line, start.Col)
	cnt := count

	// In empty lines, skip back to the previous non-white-space character; in
	// text, skip back to the previous white-space character.
	if cs.flags == csEMP {
		cs.bblank()
		for {
			cs.prev()
			if cs.flags != csEOL {
				break
			}
		}
	} else if cs.flags == csOK && !isCsBlank(cs.ch) {
		for {
			cs.prev()
			if cs.flags != csOK || isCsBlank(cs.ch) {
				break
			}
		}
	}

	last := false
	var slno int64
	var scno int
	for {
		cs.prev()
		if cs.flags == csSOF { // SOF is a movement sink.
			break
		}
		if cs.flags == csEOL {
			last = true
			continue
		}
		doRet := false
		if cs.flags == csEMP {
			cnt--
			if cnt == 0 {
				doRet = true
			} else {
				cs.bblank()
				last = false
				continue
			}
		} else {
			switch cs.ch {
			case '.', '?', '!':
				if !last {
					last = false
					continue
				}
				cnt--
				if cnt != 0 {
					last = false
					continue
				}
				doRet = true
			case '\t':
				last = true
				continue
			default:
				last = isCsBlank(cs.ch) || isSentenceCloser(cs.ch)
				continue
			}
		}
		if !doRet {
			continue
		}

		// Move to the start of the sentence, skipping closers and blanks.
		slno = cs.lno
		scno = cs.cno
		for {
			cs.next()
			if cs.flags == csOK && isSentenceCloser(cs.ch) {
				continue
			}
			break
		}
		if cs.flags != csOK || isCsBlank(cs.ch) {
			cs.fblank()
		}

		// If we ended up where we started, an empty line may precede a real
		// sentence; if so this boundary counts, otherwise retry.
		if start.Line != cs.lno || start.Col != cs.cno {
			return e.sentenceResult(cs)
		}
		for {
			cs.prev()
			if cs.flags == csEOL || (cs.flags == csOK && isCsBlank(cs.ch)) {
				continue
			}
			break
		}
		if cs.flags == csEMP {
			return e.sentenceResult(cs)
		}
		cnt++
		cs.seek(slno, scno)
		last = false
	}
	return e.sentenceResult(cs)
}

// sectionHits reports how many section boundaries a line is for [[ and ]]
// (nvi vi/v_section.c): one for a line starting with { or a form feed (^L),
// and, as an operator target of ]] (brace set), with }; else the macro
// matches against the sections option. Empty lines never count.
func (s *screen) sectionHits(lno int64, brace bool) int {
	ln := s.lineView(lno)
	if len(ln) == 0 {
		return 0
	}
	if ln[0] == '{' || ln[0] == '\f' || brace && ln[0] == '}' {
		return 1
	}
	return macroHits(s.opts.s["sections"], ln)
}

// sectionFwd implements ]]: move to the next section boundary line.
func (e *Engine) sectionFwd(count int) (motion, bool) {
	s := e.scr
	lno := s.cursor.Line
	// From the last line ]] fails (nvi v_sectionf: "reached EOF, check to
	// see if we started there", v_eof).
	if lno >= s.lineCount() {
		e.motionBerr("Already at end-of-file")
		return motion{}, false
	}
	// As an operator target a line starting with } also ends a section,
	// and the range runs through that line's first character (nvi
	// v_sectionf: ISMOTION && p[0] == '}', adjust2).
	isOp := e.vi.op != 0
	found, brace := false, false
	for cnt := count; !found && lno < s.lineCount(); {
		lno++
		n := s.sectionHits(lno, isOp)
		if n >= cnt && n > 0 {
			found, brace = true, s.lineView(lno)[0] == '}'
		}
		cnt -= n
	}
	if brace {
		// From at or before the first nonblank the } line and the lines
		// before it are cut whole (VM_LMODE).
		cur := s.cursor
		if cur.Col == 0 || cur.Col <= s.nviNonblank(cur.Line) {
			return motion{to: Pos{Line: lno}, linewise: true}, true
		}
		return motion{to: Pos{Line: lno}, inclusive: true}, true
	}
	if !found {
		last := s.lineCount()
		// No section after the cursor: nvi's range ends on the last
		// character of the last line (v_sectionf ret1), and an operator
		// from at or before the first nonblank cuts whole lines
		// (VM_LMODE), as d} does (D061, D377).
		cur := s.cursor
		if e.vi.op != 0 && (cur.Col == 0 || cur.Col <= s.nviNonblank(cur.Line)) {
			return motion{to: Pos{Line: last}, linewise: true}, true
		}
		return motion{to: Pos{Line: last, Col: max(0, s.lineLen(last))}, promote: true}, true
	}
	return motion{to: Pos{Line: lno, Col: 0}, promote: true}, true
}

// sectionBack implements [[: move to the previous section boundary line.
func (e *Engine) sectionBack(count int) (motion, bool) {
	s := e.scr
	lno := s.cursor.Line
	// "An empty file or starting from line 1 is always illegal" (nvi
	// v_sectionb, v_sof).
	if lno <= 1 {
		e.motionBerr("Already at the beginning of the file")
		return motion{}, false
	}
	// The start of the file is a movement sink.
	for cnt := count; lno > 1; {
		lno--
		n := s.sectionHits(lno, false)
		if n > 0 && n >= cnt {
			break
		}
		cnt -= n
	}
	// nvi vi/v_section.c v_sectionb: from column 0 the cut is linewise and
	// the cursor goes to the first nonblank (VM_RCM_SETFNB).
	return motion{to: Pos{Line: lno, Col: 0}, promote: true, fnb: true}, true
}
