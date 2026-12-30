package engine

import (
	"errors"
	"slices"
	"unicode"

	"govi/engine/buffer"
	"govi/engine/register"
)

func orderPos(a, b Pos) (Pos, Pos) {
	if a.Line < b.Line || (a.Line == b.Line && a.Col <= b.Col) {
		return a, b
	}
	return b, a
}

func minmaxLine(a, b int64) (int64, int64) {
	if a <= b {
		return a, b
	}
	return b, a
}

// operate applies an operator (d/c/y/!/</>/~) over the span described by mot.
func (m *vimode) operate(e *Engine, op, reg rune, mot motion) {
	s := e.scr
	m.cutReq = mot.cutReq
	p1, p2 := orderPos(s.cursor, mot.to)
	lines := mot.linewise
	switch {
	case lines:
	case mot.sentFwd:
		// nvi vi/v_sentence.c v_sentencef: from column 0, a ) that ended
		// on a line boundary (an empty or blank line, end of file) or in
		// column 0 cuts whole lines, and an end in column 0 of a later
		// line is moved back to the line before. Otherwise the range is
		// exclusive and an end in column 0 is not moved back, so $d)
		// before an empty line joins the lines. (nvi gets there by
		// decrementing the column below 0, which wraps; that also puts the
		// whole end line in the cut buffer, and at the last line deletes
		// it. Neither is copied.) nvi also moves an end of file in
		// mid-line back a line, so d3) keeps the last sentence; govi cuts
		// through the last line (D058, nvi bugs).
		if p1.Col == 0 && (mot.endFlag || p2.Col == 0) {
			lines = true
			if p2.Line > p1.Line && p2.Col == 0 {
				p2.Line--
			}
		}
	case mot.promote && mot.endFlag && s.cursor.Col == 0:
		// nvi VM_LMODE (v_sentence.c): a sentence motion cuts whole lines
		// when the cursor starts in column 0 and the motion ended on a line
		// boundary. The column-0-target case is handled below. Only ( gets
		// here, and nvi ends its range on the line before the cursor's
		// (D058, D576).
		lines = true
		if p2.Line > p1.Line {
			p2.Line--
		}
	case mot.inclusive:
		p2.Col++
		// nvi vi/v_match.c: % across lines is linewise when the earlier end
		// is at or before its line's first nonblank and only blanks follow
		// the later end.
		if mot.wholeLines && p2.Line > p1.Line && p1.Col <= s.nviNonblank(p1.Line) &&
			allBlank(s.lineView(p2.Line)[min(p2.Col, s.lineLen(p2.Line)):]) {
			lines = true
		}
	case p2.Col == 0 && p2.Line > p1.Line && !mot.exact &&
		(mot.promote || (op != '!' && op != '<' && op != '>')):
		// Exclusive-motion adjustment (POSIX vi; nvi vi/v_search.c
		// v_correct, vi/v_mark.c bmark, vi/v_paragraph.c): an exclusive
		// motion ending in column 0 of a later line is pulled back to the
		// end of the previous line, so e.g. d/pat does not swallow the
		// newline and >/pat does not shift the target line. The only other
		// motions that get here are b and B from column 0, which nvi does
		// not back up (vi/v_word.c bword wraps the column below 0 instead):
		// > < ! then keep the cursor line as in nvi, while d c y keep the
		// back-up rather than nvi's wrapped range (D057).
		p2.Line--
		p2.Col = s.lineLen(p2.Line)
		// For the line-oriented motions, if the start is at or before the
		// first nonblank the whole span becomes linewise.
		if mot.promote && p1.Col <= s.nviNonblank(p1.Line) {
			lines = true
		}
	}
	l1, l2 := clampLine(s, p1.Line), clampLine(s, p2.Line)
	// The ! filter operator always works on whole lines and defers to the
	// colon line for its command.
	if op == '!' {
		// A '.' of a ! command is refused under secure too (nvi vi/vi.c
		// V_SECURE).
		if s.opts.Bool("secure") {
			s.msg, s.msgKind = secureBangMsg, MsgError
			e.viCommandFailed()
			return
		}
		if m.replaying || mot.rebang {
			// '.', !n and !N do not prompt: they run the last bang command
			// over the new lines, without echoing it (nvi vi/v_ex.c
			// v_filter expands "!" with argv_exp1 for VC_ISDOT and for an n
			// or N motion; D014). With no bang command yet that expansion
			// fails: "No previous command to replace "!"".
			cmd, _, err := e.expandBang("!")
			if err == nil {
				err = e.filterLines(l1, l2, cmd)
			}
			if err != nil {
				s.msg, s.msgKind = err.Error(), MsgError
				return
			}
			m.changed = true // sets dot even if the lines came back the same
			m.cmdRan = true
			return
		}
		e.startFilter(l1, l2)
		if !mot.doubled {
			// !j left at its prompt has VM_RCM only; a filter that runs
			// sets the column when it is done.
			m.keepColumn()
		}
		return
	}
	// The < and > shift operators always work on whole lines.
	if op == '>' || op == '<' {
		dir := 1
		if op == '<' {
			dir = -1
		}
		// nvi runs :< / :> over the lines (vi/v_ex.c v_shiftl, v_shiftr), so
		// the cursor follows ex/ex_shift.c: it stays on its line when that
		// line is in the range (>k, >'a, a backward >G), else it goes to the
		// first nonblank of the last line (the column-0 back-up case).
		e.shiftLines(l1, l2, dir)
		m.changed = true
		return
	}
	if lines {
		m.operateLines(e, op, reg, l1, l2, mot)
		return
	}
	cur := s.cursor
	m.operateChars(e, op, reg, p1, p2)
	if (op == 'y' || op == '~') && mot.back {
		s.cursor = cur
	}
}

// nviNonblank is nvi's nonblank() (common/util.c) from column 0: the first
// nonblank column of line lno, the last column when the line is all blank,
// and 0 when it is empty.
func (s *screen) nviNonblank(lno int64) int {
	line := s.lineView(lno)
	for i, c := range line {
		if c != ' ' && c != '\t' {
			return i
		}
	}
	return max(len(line)-1, 0)
}

// allBlank reports whether r holds only blanks (or nothing).
func allBlank(r []rune) bool {
	for _, c := range r {
		if c != ' ' && c != '\t' {
			return false
		}
	}
	return true
}

// linewiseCursor places the cursor on line lno after a linewise y or d, by
// the VM_RCM_* flag nvi ends up with (vi/vi.c v_motion and the cursor switch
// after the command): the first nonblank for dd and the fnb motions
// (VM_RCM_SETFNB), else the sticky column (VM_RCM, vs_rcm), which the command
// leaves in place for the next j / k. yy (VM_RCM_SET with an unmoved
// m_final) is handled by the caller.
func (m *vimode) linewiseCursor(s *screen, lno int64, fnb bool) {
	if fnb {
		s.cursor = Pos{Line: lno, Col: s.nviNonblank(lno)}
		return
	}
	s.cursor = Pos{Line: lno, Col: s.maintainedCol(lno)}
	m.preserveCol = true
}

func (m *vimode) operateLines(e *Engine, op, reg rune, l1, l2 int64, mot motion) {
	s := e.scr
	txt := e.collectLines(l1, l2)
	txt.Kind = register.LineWise
	switch op {
	case 'y':
		s.regs.StoreYank(reg, txt)
		s.rptCount(rptYanked, l2-l1+1) // nvi vi/v_yank.c
		// nvi vi/v_yank.c: yy leaves the cursor alone; any other linewise
		// yank ends on the range's first line (every motion's m_final is
		// the earlier end), in the sticky column or at the first nonblank.
		if !mot.doubled {
			m.linewiseCursor(s, l1, mot.fnb)
		}
		m.yanked = true
	case 'd':
		e.beginChange()
		// A linewise d always fills "1 (nvi v_delete, CUT_NUMOPT|CUT_LINEMODE).
		s.regs.StoreCut(reg, txt, true)
		e.deleteLines(l1, l2)
		s.rptCount(rptDeleted, l2-l1+1) // nvi common/delete.c del
		// nvi vi/v_delete.c: the cursor stays on the first line's number
		// (the last line when the range ran to the end of the file); dd
		// goes to its first nonblank (VM_LDOUBLE), a motion to the sticky
		// column or the first nonblank. Set it before endChange so a redo
		// restores it.
		m.linewiseCursor(s, clampLine(s, l1), mot.doubled || mot.fnb)
		e.endChange()
		m.changed = true
	case 'c':
		// nvi v_change re-logs the cursor at the first line's column 0, or
		// its first nonblank with autoindent (LOG_CORRECT), so u of cc, S
		// or cj returns there, not to where the command was typed (except
		// from inside a map).
		if !e.mappedKeysWaiting() {
			s.cursor = Pos{Line: l1}
			if s.opts.Bool("autoindent") {
				s.cursor.Col = s.nviNonblank(l1)
			}
		}
		e.logCorrect(s.cursor)
		emptyFile, dirty := s.store.Lines() == 0, s.dirty()
		e.beginChange()
		// c never fills the numbered buffers (nvi v_itxt.c v_change).
		s.regs.StoreCut(reg, txt, false)
		// With autoindent, cc/S keep the first line's leading whitespace as
		// autoindent characters (nvi TXT_AICHARS), so ^D can then erase them.
		var indent []rune
		if s.opts.Bool("autoindent") {
			indent = leadingWhitespace(s.lineView(l1))
		}
		noEOL := s.log.NoEOL // the text of the line changes, not its end
		if !emptyFile {
			e.deleteLines(l1, l2)
			s.rptCount(rptDeleted, l2-l1+1) // nvi common/delete.c del
		}
		// Leave one line (the kept indent, if any) to type into.
		e.insertEmptyLineAt(l1, emptyFile)
		s.log.NoEOL = noEOL
		if len(indent) > 0 {
			s.setLine(l1, cloneR(indent))
		}
		s.cursor = Pos{Line: l1, Col: len(indent)}
		m.startInsert(e, s.cursor, false, 'c')
		if emptyFile {
			// In an empty file nvi's v_change is an append (v_ia).
			s.showModeLabel, s.insDirty = "Append", dirty
		}
		m.aiCount = len(indent)
		m.insertEnter.Col = 0 // the kept indent is erasable autoindent (nvi tp->offset 0)
	case '~':
		e.beginChange()
		for ln := l1; ln <= l2; ln++ {
			line := s.lineRunes(ln)
			nl := cloneR(line)
			changed := false
			for i := range nl {
				if t := toggleCaseRune(nl[i]); t != nl[i] {
					nl[i] = t
					changed = true
				}
			}
			// nvi vi/v_ulcase.c: only call db_set when a character changed case.
			if changed {
				s.setLine(ln, nl)
			}
		}
		// The cursor goes where y leaves it, as nvi means it to ("we follow
		// the cursor motion rules for yank commands", v_mulcase; D157).
		if !mot.doubled {
			m.linewiseCursor(s, l1, mot.fnb)
		}
		e.endChange()
		m.changed = true
	}
}

func (m *vimode) operateChars(e *Engine, op, reg rune, p1, p2 Pos) {
	s := e.scr
	txt := e.collectChars(p1, p2)
	txt.Kind = register.CharWise
	switch op {
	case 'y':
		s.regs.StoreYank(reg, txt)
		s.rptCount(rptYanked, p2.Line-p1.Line+1) // nvi vi/v_yank.c
		s.cursor = p1
		s.clampCursor()
		m.yanked = true
	case 'd':
		e.beginChange()
		// nvi v_delete: a characterwise d fills "1 when it crosses a line
		// (CUT_NUMOPT) or its motion is one of % ` / ? ( ) n N { }
		// (VM_CUTREQ -> CUT_NUMREQ).
		s.regs.StoreCut(reg, txt, m.cutReq || p1.Line != p2.Line)
		e.deleteChars(p1, p2)
		s.rptCount(rptDeleted, p2.Line-p1.Line) // nvi del: the lines joined away
		e.endChange()
		s.cursor = p1
		s.clampCursor()
		m.changed = true
	case 'c':
		if !m.subst {
			e.logCorrect(p1) // nvi v_change, at m_start
		}
		// A change within one line keeps showing the changed text, with a
		// '$' end mark, until it is typed over, and does not mark the file
		// modified until the input ends (nvi v_change TXT_EMARK; D150).
		dirty, emptyFile := s.dirty(), s.store.Lines() == 0
		var ghost []rune
		if p1.Line == p2.Line {
			ghost = s.changeGhostText(p1.Line, p1.Col, p2.Col)
		}
		e.beginChange()
		s.regs.StoreCut(reg, txt, false) // c: unnamed only (nvi v_change)
		e.deleteChars(p1, p2)
		s.rptCount(rptDeleted, p2.Line-p1.Line) // nvi del: the lines joined away
		s.cursor = p1
		m.startInsert(e, p1, false, 'c')
		if p1.Line == p2.Line {
			s.insDirty = dirty
			m.startChangeGhost(e, p1.Line, p1.Col, ghost)
		}
		if emptyFile && !m.subst {
			s.showModeLabel = "Append" // nvi v_change: v_ia
		}
	case '~':
		e.beginChange()
		if p1.Line == p2.Line {
			line := cloneR(s.lineRunes(p1.Line))
			changed := false
			for i := p1.Col; i < p2.Col && i < len(line); i++ {
				if t := toggleCaseRune(line[i]); t != line[i] {
					line[i] = t
					changed = true
				}
			}
			if changed {
				s.setLine(p1.Line, line)
			}
		} else {
			for ln := p1.Line; ln <= p2.Line; ln++ {
				line := cloneR(s.lineRunes(ln))
				lo, hi := 0, len(line)
				if ln == p1.Line {
					lo = p1.Col
				}
				if ln == p2.Line {
					hi = p2.Col
				}
				changed := false
				for i := lo; i < hi && i < len(line); i++ {
					if t := toggleCaseRune(line[i]); t != line[i] {
						line[i] = t
						changed = true
					}
				}
				if changed {
					s.setLine(ln, line)
				}
			}
		}
		e.endChange()
		s.cursor = p1
		s.clampCursor()
		m.changed = true
	}
}

// collectLines returns buffer lines [l1, l2] as register text.
func (e *Engine) collectLines(l1, l2 int64) register.Text {
	lines := make([]buffer.Image, 0, max(l2-l1+1, 0))
	for i := l1; i <= l2; i++ {
		im, _ := e.scr.store.Own(i) // a failure is reported (TakeReadErr)
		lines = append(lines, im)
	}
	return register.Text{Kind: register.LineWise, Lines: lines}
}

// lineImages returns buffer lines [l1, l2] to be put into the same buffer.
func (e *Engine) lineImages(l1, l2 int64) []buffer.Image {
	lines := make([]buffer.Image, 0, max(l2-l1+1, 0))
	for i := l1; i <= l2; i++ {
		lines = append(lines, e.scr.store.Image(i))
	}
	return lines
}

// collectChars returns the characterwise text in [p1, p2) (p2 exclusive).
func (e *Engine) collectChars(p1, p2 Pos) register.Text {
	s := e.scr
	if p1.Line == p2.Line {
		line := s.lineView(p1.Line)
		a, b := clampRange(p1.Col, p2.Col, len(line))
		return register.Chars(line[a:b])
	}
	first := s.lineView(p1.Line)
	a := clampIdx(p1.Col, len(first))
	lines := [][]rune{first[a:]}
	for i := p1.Line + 1; i < p2.Line; i++ {
		lines = append(lines, s.lineView(i))
	}
	last := s.lineView(p2.Line)
	b := clampIdx(p2.Col, len(last))
	lines = append(lines, last[:b])
	return register.Chars(lines...)
}

// deleteChars removes the characterwise span [p1, p2).
func (e *Engine) deleteChars(p1, p2 Pos) {
	s := e.scr
	if p1.Line == p2.Line {
		line := s.lineView(p1.Line)
		a, b := clampRange(p1.Col, p2.Col, len(line))
		nl := append(cloneR(line[:a]), line[b:]...)
		s.setLine(p1.Line, nl)
		return
	}
	first := s.lineView(p1.Line)
	a := clampIdx(p1.Col, len(first))
	last := s.lineView(p2.Line)
	b := clampIdx(p2.Col, len(last))
	merged := append(cloneR(first[:a]), last[b:]...)
	s.setLine(p1.Line, merged)
	noEOL := s.log.NoEOL // the text after p2 keeps what follows it
	for i := p2.Line; i > p1.Line; i-- {
		s.deleteLine(i)
	}
	s.log.NoEOL = noEOL
}

// deleteLines removes buffer lines [l1, l2]. Deleting every line leaves the
// store genuinely empty (Lines() == 0), like nvi and like a fresh no-file
// buffer: the cursor still has somewhere to be because lineCount() reports a
// phantom blank line, but a subsequent :w produces a 0-byte file rather than a
// spurious "\n" (QA-23).
func (e *Engine) deleteLines(l1, l2 int64) {
	s := e.scr
	for i := l2; i >= l1; i-- {
		s.deleteLine(i)
	}
}

// insertEmptyLineAt opens the line a linewise change types into. emptyFile
// says the file had no lines before the change; a change of all its lines also
// leaves the store empty, but there undo takes the new line away again.
func (e *Engine) insertEmptyLineAt(lno int64, emptyFile bool) {
	s := e.scr
	if emptyFile {
		// The input makes line 1 of an empty file (nvi txt_resolve's
		// db_set), which undo leaves in place.
		s.setFirstLine([]rune{})
		return
	}
	// nvi deletes the lines and leaves one empty TEXT, which txt_resolve
	// db_sets, so undo counts the replacement as changed (D476).
	if lno <= 1 {
		s.insertLineResolved(1, []rune{})
		return
	}
	s.appendLineResolved(lno-1, []rune{})
}

// put inserts the selected register's contents relative to the cursor (p/P),
// repeated by the command count.
func (e *Engine) put(m *vimode, after bool) {
	s := e.scr
	name := m.consumeReg()
	m.putReg = name
	txt := s.regs.Get(name)
	count := effCount(m.count)
	m.count, m.haveCount = 0, false // a failed put still uses up its count
	if txt.Empty() {
		// nvi names the empty buffer rather than just ringing the bell: the
		// unnamed buffer is "the default buffer", others are "Buffer X"
		// (common/put.c, KEY_NAME). '"' is a buffer of its own (D287).
		if name == 0 {
			s.msg, s.msgKind = "The default buffer is empty", MsgError
		} else {
			s.msg, s.msgKind = "Buffer "+keyDisplay(name)+" is empty", MsgError
		}
		return
	}

	e.beginChange()
	was := s.cursor
	var firstStart Pos
	firstSet, interrupted := false, false
	for i := 0; i < count; i++ {
		if s.store.Lines() == 0 {
			// A put into an empty file: the buffer's lines become the
			// file and the cursor goes to (1,0), for p and P, linewise or
			// not (common/put.c special case).
			s.appendLines(0, txt.Lines)
			s.rptCount(rptAdded, int64(len(txt.Lines))) // nvi common/put.c
			s.cursor = Pos{Line: 1}
			if txt.Kind != register.LineWise && !firstSet {
				firstStart, firstSet = s.cursor, true
			}
			continue
		}
		if i > 0 && e.Interrupted() {
			// A ^C keeps the copies put so far (vi/v_put.c), and the
			// command, which failed, is not the dot command and does
			// not move the cursor (D574).
			s.msg, s.msgKind = errInterrupted.Error(), MsgError
			interrupted = true
			break
		}
		if txt.Kind == register.LineWise {
			e.putLines(after, txt)
		} else {
			if !after && firstSet {
				// Counted P: nvi puts every copy at the original cursor
				// (vi/v_put.c v_Put; common/put.c returns sp->cno, the
				// column the command started at), each before the last, so
				// the copies come out whole and in order. Counted p keeps
				// stacking from the new cursor (D017, [KEEP]).
				s.cursor = firstStart
			}
			start := e.putChars(after, txt)
			if !firstSet {
				firstStart, firstSet = start, true
			}
		}
		// A linewise copy goes in relative to the first line the previous
		// copy put, where putLines left the cursor (vi/v_put.c sets m_start
		// to put()'s m_final): counted P stacks whole copies above it and
		// ends on the topmost line, counted p puts each after it.
	}
	// nvi leaves the cursor on the FIRST character of a characterwise put
	// (vi/v_put.c), unlike vim/POSIX which lands on the last. Linewise put
	// already positions at the first non-blank of the first put line.
	if firstSet {
		s.cursor = firstStart
	}
	if interrupted {
		s.cursor = was
	}
	e.endChange()
	m.changed = !interrupted
}

func (e *Engine) putLines(after bool, txt register.Text) {
	s := e.scr
	at := s.cursor.Line
	if !after {
		at--
	}
	s.appendLines(at, txt.Lines)
	s.rptCount(rptAdded, int64(len(txt.Lines))) // nvi common/put.c
	first := at + 1
	// nvi common/put.c: nonblank(), the last blank of an all-blank line.
	s.cursor = Pos{Line: first, Col: s.nviNonblank(clampLine(s, first))}
}

// putChars inserts a characterwise register and leaves the cursor on the LAST
// inserted char so a repeated (counted) put stacks correctly; it returns the
// position of the FIRST inserted char, which put() uses for the final cursor.
func (e *Engine) putChars(after bool, txt register.Text) Pos {
	s := e.scr
	col := s.cursor.Col
	if after && s.lineLen(s.cursor.Line) > 0 {
		col++
	}
	line := s.lineRunes(s.cursor.Line)
	col = clampIdx(col, len(line))
	head, tail := cloneR(line[:col]), cloneR(line[col:])
	start := Pos{Line: s.cursor.Line, Col: col}

	if len(txt.Lines) == 1 {
		ins := txt.Lines[0].Unpack()
		nl := append(append(head, ins...), tail...)
		s.setLine(s.cursor.Line, nl)
		s.rptChange(s.cursor.Line) // nvi common/put.c
		s.cursor.Col = col + len(ins) - 1
		if s.cursor.Col < col {
			s.cursor.Col = col
		}
		return start
	}

	// Multi-line characterwise put.
	s.setLine(s.cursor.Line, append(head, txt.Lines[0].Unpack()...))
	s.rptChange(s.cursor.Line) // nvi common/put.c
	s.rptCount(rptAdded, int64(len(txt.Lines)-1))
	insLine := s.cursor.Line
	s.appendLines(insLine, txt.Lines[1:len(txt.Lines)-1])
	insLine += int64(len(txt.Lines) - 2)
	lastIdx := len(txt.Lines) - 1
	last := txt.Lines[lastIdx].Unpack()
	s.appendLine(insLine, append(slices.Clip(last), tail...))
	// On the last character put, so that the next copy of a counted p follows
	// it (D017): column -1, before the line, when the text ends with a line
	// break.
	s.cursor = Pos{Line: insLine + 1, Col: len(last) - 1}
	return start
}

// replaceChar implements r: replace count chars under/after the cursor with c,
// or with one line break when split is set (see replaceArg).
func (e *Engine) replaceChar(c rune, count int, split bool, m *vimode) {
	s := e.scr
	line := s.lineRunes(s.cursor.Line)
	if s.cursor.Col+count > len(line) {
		e.berrBell() // nvi v_replace: M_BERR (v_eol)
		return
	}
	e.beginChange()
	if split {
		// r<Enter>: replace the count target chars with a line break, splitting
		// the line. The replaced chars are dropped; text after them moves to a new
		// line and the cursor lands at its start (nvi v_replace).
		before := cloneR(line[:s.cursor.Col])
		after := cloneR(line[s.cursor.Col+count:])
		col := 0
		// With autoindent, if text is left over its leading blanks are
		// discarded, the indent of the first part is put in front of it, and
		// the cursor lands on the last indent character (nvi v_replace).
		if s.opts.Bool("autoindent") {
			after = trimLeftBlanks(after)
			if len(after) > 0 {
				indent := leadingWhitespace(before)
				after = append(indent, after...)
				col = max(len(indent)-1, 0)
			}
		}
		s.setLine(s.cursor.Line, before)
		s.insertLine(s.cursor.Line+1, after)
		s.cursor.Line++
		s.cursor.Col = col
		e.endChange()
		s.clampCursor()
		m.changed = true
		return
	}
	nl := cloneR(line)
	for i := 0; i < count; i++ {
		nl[s.cursor.Col+i] = c
	}
	s.setLine(s.cursor.Line, nl)
	s.cursor.Col += count - 1
	e.endChange()
	s.clampCursor()
	m.changed = true
}

// joinLines implements J: join the current line with following lines.
func (e *Engine) joinLines(m *vimode) {
	s := e.scr
	joins := 1
	if m.haveCount && m.count > 1 {
		joins = m.count - 1
	}
	m.count, m.haveCount = 0, false

	// nvi v_join runs :join, which refuses a last line (ex/ex_join.c).
	if s.cursor.Line >= s.store.Lines() {
		if e.joinFinalNewline() {
			m.changed = true
		} else {
			s.msg, s.msgKind = errNoJoin.Error(), MsgError
		}
		return
	}
	e.beginChange()
	// A count reaching past the end joins through the last line.
	n := int64(joins)
	if avail := s.store.Lines() - s.cursor.Line; n > avail {
		n = avail
	}
	if n > 0 {
		lastA, lastSep := s.joinRange(s.cursor.Line, n, false)
		s.rptCount(rptJoined, n+1) // nvi ex/ex_join.c
		// nvi (ex/ex_join.c ex_join) leaves the cursor at the last join
		// point: on the first blank of the separator it added (the first of
		// the two after '.', '?' or '!'), or, with no separator, on the last
		// character of the text before the joined line. When the first line
		// is empty, nvi puts it on the last character of the joined text;
		// govi keeps column 0 there (the documented "first character of the
		// joined line"; possible nvi bug, D025).
		joinCol := lastA - 1
		if lastSep > 0 {
			joinCol = lastA
		}
		if joinCol < 0 {
			joinCol = 0
		}
		s.cursor.Col = joinCol
	}
	e.endChange()
	s.clampCursor()
	m.changed = true
}

// errNoJoin refuses a join that begins on the last line.
var errNoJoin = errors.New("No following lines to join")

// joinFinalNewline is what J and :join do on the last line with fixeol off
// (govi only, D600): a join takes away the newline at the end of a line, so
// there it takes away the final newline of the file. It reports false, having
// done nothing, where that cannot be done and errNoJoin applies as in nvi:
// with fixeol on, when a write would put the newline back, if it is missing
// already, and for an empty last line, which is a line only because of it.
func (e *Engine) joinFinalNewline() bool {
	s := e.scr
	n := s.store.Lines()
	if s.opts.Bool("fixeol") || s.log.NoEOL || n == 0 || len(s.lineView(n)) == 0 {
		return false
	}
	e.beginChange()
	s.touchLine(n) // the change that undo takes back
	s.log.NoEOL = true
	e.endChange()
	s.msg, s.msgKind = "Final newline removed", MsgInfo
	return true
}

// joinRange joins line first with the n lines after it (n >= 1, all of which
// must exist) into one line, for :join and J. The result is what joining the
// lines one pair at a time gives, by nvi's rules (ex/ex_join.c ex_join):
// an empty line adds nothing; while the text joined so far is empty, and with
// noSep (:join!), the next line is appended verbatim; when that text ends in
// a blank, the next line loses its leading blanks; when the next line's first
// character is ')', it is appended verbatim (so an indented ")" still gets a
// separator below); otherwise a separator -- two spaces after '.', '?' or
// '!', one space otherwise -- goes in and the next line loses its leading
// blanks.
//
// The joined line is built once, then stored with one setLine and the n
// following lines removed through deleteLine, so marks and a running :g's
// line list are fixed up exactly as the pairwise joins fixed them, and one u
// restores the original lines. (Joining pairwise re-copied the growing line
// and logged it for undo once per joined line: quadratic.)
//
// It returns, for the last join of a non-empty line (or, when every joined
// line is empty, the first line's length and 0), the length of the text
// before the join point and the length of the separator added there; the
// callers place the cursor from them.
func (s *screen) joinRange(first, n int64, noSep bool) (lastA, lastSep int) {
	acc := cloneR(s.lineView(first))
	lastA = len(acc)
	stripBlanks := func(b []rune) []rune {
		i := 0
		for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
			i++
		}
		return b[i:]
	}
	for k := int64(1); k <= n; k++ {
		b := s.lineView(first + k)
		if len(b) == 0 {
			continue // nvi: empty lines just go away
		}
		lastA, lastSep = len(acc), 0
		switch {
		case noSep || len(acc) == 0 || b[0] == ')':
			// Appended verbatim.
		case acc[len(acc)-1] == ' ' || acc[len(acc)-1] == '\t':
			b = stripBlanks(b)
		default:
			if c := acc[len(acc)-1]; c == '.' || c == '?' || c == '!' {
				acc = append(acc, ' ', ' ')
				lastSep = 2
			} else {
				acc = append(acc, ' ')
				lastSep = 1
			}
			b = stripBlanks(b)
		}
		acc = append(acc, b...)
	}
	// nvi ex/ex_join.c: db_set is skipped when every line in the range was
	// empty (first stayed 1), so a one-line :1,1j on an empty line leaves the
	// buffer unmodified.
	if len(acc) > 0 {
		s.setLine(first, acc)
	}
	noEOL := s.log.NoEOL // the joined line ends as its last part did
	for k := int64(0); k < n; k++ {
		s.deleteLine(first + 1)
	}
	s.log.NoEOL = noEOL
	return lastA, lastSep
}

// toggleCase implements ~: toggle case of count chars, advancing the cursor.
// As in nvi (vi/v_ulcase.c v_ulcase), a count running past the end of the
// line goes on at the start of the following lines (the line break uses up
// no count), the end of the file absorbs what is left, and so does an empty
// line: the command stops there. The cursor lands after the last toggled
// char, or on it when that char ends its line.
func (e *Engine) toggleCase(m *vimode) {
	s := e.scr
	cnt := effCount(m.count)
	m.count, m.haveCount = 0, false
	if s.store.Lines() == 0 {
		// nvi v_ulcase cannot get line 1: VIM_EMPTY, an M_BERR message.
		e.viBerr("The file is empty")
		return
	}
	if len(s.lineRunes(s.cursor.Line)) == 0 {
		m.changed = true // it succeeds, so it is the dot command (nvi V_DOT)
		return
	}
	e.beginChange()
	ln, cno, final := s.cursor.Line, s.cursor.Col, s.cursor.Col
	for cnt > 0 {
		if ln > s.store.Lines() {
			ln--
			break
		}
		nl := cloneR(s.lineRunes(ln))
		if len(nl) == 0 {
			// nvi's "empty lines decrement the count by one" never moves on
			// to the next line, so the empty line takes the rest of the count.
			final = 0
			break
		}
		last := 0
		if cno+cnt >= len(nl) {
			last = len(nl) - 1
			cnt -= len(nl) - cno
			final = last
		} else {
			last = cno + cnt - 1
			cnt = 0
			final = last + 1
		}
		changed := false
		for i := cno; i <= last; i++ {
			if t := toggleCaseRune(nl[i]); t != nl[i] {
				nl[i] = t
				changed = true
			}
		}
		if changed {
			s.setLine(ln, nl)
		}
		if cnt > 0 {
			ln++
		}
		cno = 0
	}
	s.cursor = Pos{Line: ln, Col: final}
	e.endChange()
	s.clampCursor()
	m.changed = true
}

func toggleCaseRune(r rune) rune {
	if unicode.IsUpper(r) {
		return unicode.ToLower(r)
	}
	if unicode.IsLower(r) {
		return unicode.ToUpper(r)
	}
	return r
}

// openLine implements o/O: open a new line and enter insert mode.
func (e *Engine) openLine(m *vimode, below bool) {
	s := e.scr
	var indent []rune
	if s.opts.Bool("autoindent") && s.store.Lines() > 0 {
		indent = leadingWhitespace(s.lineView(s.cursor.Line))
	}
	if s.store.Lines() > 0 {
		e.logCorrect(Pos{Line: s.cursor.Line}) // nvi io, at column 0
	}
	// In an empty file nvi's io adds no line before the text input (only
	// txt_resolve makes line 1), so showmode's "*" is the file's state
	// before the o or O; elsewhere the new line is already a change.
	empty, dirty := s.store.Lines() == 0, s.dirty()
	e.beginChange()
	if empty {
		s.setFirstLine(cloneR(indent))
		s.cursor = Pos{Line: 1, Col: len(indent)}
	} else if below {
		// io db_appends the opened line before v_txt; txt_resolve then
		// db_sets that first line and only appends the lines a count or
		// a <CR> adds (D476).
		s.appendLineResolved(s.cursor.Line, cloneR(indent))
		s.cursor = Pos{Line: s.cursor.Line + 1, Col: len(indent)}
	} else {
		s.insertLineResolved(s.cursor.Line, cloneR(indent))
		s.cursor = Pos{Line: s.cursor.Line, Col: len(indent)}
	}
	m.startInsert(e, s.cursor, false, map[bool]rune{true: 'o', false: 'O'}[below])
	if empty {
		s.insDirty = dirty
	}
	// The copied whitespace is autoindent: ^D may erase it (nvi tp->ai), and
	// so may the erase keys (nvi tp->offset is 0).
	m.aiCount = len(indent)
	m.insertEnter.Col = 0
}

// leadingWhitespace returns a copy of the run of spaces/tabs at the start of a
// line, used for autoindent.
func leadingWhitespace(line []rune) []rune {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return cloneR(line[:i])
}

// trimLeftBlanks returns line without its leading spaces/tabs (sharing its
// backing array).
func trimLeftBlanks(line []rune) []rune {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[i:]
}

// synthOperator runs op over the motion given by motionKey, honoring the count.
// It backs x/X/D/C/s.
func (e *Engine) synthOperator(m *vimode, op, motionKey rune) {
	total := effCount(m.count)
	m.count, m.haveCount = 0, false
	// The motion runs as op's motion component (nvi v_alias), which the $
	// rules look at: D fails on an empty line, C does not.
	m.op = op
	mot, ok := e.computeMotion(motionKey, total, true, 0)
	m.op = 0
	// The buffer goes with the command even when it fails: "ax on an empty
	// line must not leave "a pending for the next command.
	reg := m.consumeReg()
	// D and C are d$ and c$ (nvi vi/vi.c v_alias): the $ is the operator's
	// motion, so it does not make the sticky column end-of-line (v_motion
	// drops the motion's VM_RCM flags for the operator's VM_RCM_SET).
	m.setEOL = false
	if !ok {
		e.failMotionBell()
		if motionKey == '$' {
			m.keepColumn() // x, X and s have no motion to fail
		}
		return
	}
	m.operate(e, op, reg, mot)
}

// synthLineOperator runs a linewise op over count lines from the cursor. It
// backs Y and S.
func (e *Engine) synthLineOperator(m *vimode, op rune) {
	total := effCount(m.count)
	m.count, m.haveCount = 0, false
	l2 := e.scr.cursor.Line + int64(total) - 1
	// Y and S are y_ and c_ (nvi vi.c v_alias): a count past the end of the
	// file fails the _ motion (v_cfirst -> v_down), leaving the buffer alone.
	if l2 > e.scr.lineCount() || op == 'y' && e.scr.store.Lines() == 0 {
		m.consumeReg()
		e.downErr(e.scr.cursor.Line)
		e.failMotionBell()
		m.keepColumn()
		return
	}
	reg := m.consumeReg()
	m.operate(e, op, reg, lineMotion(e.scr.cursor.Line, l2))
}

func cloneR(r []rune) []rune {
	out := make([]rune, len(r))
	copy(out, r)
	return out
}

func clampIdx(i, n int) int {
	if i < 0 {
		return 0
	}
	if i > n {
		return n
	}
	return i
}

func clampRange(a, b, n int) (int, int) {
	a = clampIdx(a, n)
	b = clampIdx(b, n)
	if a > b {
		a, b = b, a
	}
	return a, b
}
