package engine

import "govi/engine/mark"

// motion is the result of evaluating a vi motion: the target position plus how
// a pending operator should treat the span. linewise motions affect whole
// lines; for charwise motions, inclusive means the rune at the target is part
// of the operated span (e.g. e, f, $), exclusive means it is not (e.g. w, h, 0).
type motion struct {
	to        Pos
	linewise  bool
	inclusive bool
	// promote marks the line-oriented exclusive motions (} { ) ( ]] [[) that
	// become linewise for an operator when the motion ends in column 0 and the
	// start is at or before the line's first non-blank (POSIX vi rule).
	promote bool
	// endFlag marks a promote motion that terminated on a line boundary
	// (end-of-line/empty-line/end-of-file rather than on an in-line character).
	// nvi's sentence motions set the equivalent "cs.cs_flags != 0" condition,
	// which forces line mode for an operator when the cursor starts in column 0
	// (see v_sentence.c VM_LMODE).
	endFlag bool
	// doubled marks the doubled-operator current-line form (dd, cc, yy): yy
	// leaves the cursor where it was and dd goes to the first nonblank (nvi
	// vi/v_yank.c, vi/v_delete.c VM_LDOUBLE).
	doubled bool
	// fnb marks a motion that, as an operator target, sets nvi's
	// VM_RCM_SETFNB itself (vi/v_scroll.c goto_adjust for G H M L, d} to the
	// end of the file, [[ from column 0): a linewise y or d then leaves the
	// cursor on the first nonblank. Other linewise y / d targets use the
	// sticky column (VM_RCM).
	fnb bool
	// exact marks an exclusive end that is already final (the operator word
	// motions, opWordForward): operate does not back it up from column 0.
	exact bool
	// wholeLines marks the % motion: across lines it is linewise when the
	// earlier end is at or before its line's first nonblank and only blanks
	// follow the later end (nvi vi/v_match.c v_match).
	wholeLines bool
	// sentFwd marks the ) motion, whose operator range follows nvi's
	// v_sentencef rather than the general exclusive-motion adjustment.
	sentFwd bool
	// cutReq marks the motions whose d always fills the numbered buffer "1,
	// even within a line: % ` / ? ( ) n N { } (nvi VM_CUTREQ, v_cmd.c).
	cutReq bool
	// rebang marks n and N: ! with one of them runs the last bang command
	// without prompting (nvi vi/v_ex.c v_filter, "Historical vi ran the last
	// bang command if N or n was used as the search motion"; D014).
	rebang bool
	// back marks a forward word motion that ended before the cursor: nvi
	// swaps the range, and y then leaves the cursor where it was (m_final
	// is the motion's start; D382).
	back bool
	// quiet marks a failed motion that rings no bell: nvi's function
	// returned 1 without an M_BERR message (v_sentencef from a blank last
	// line, D376).
	quiet bool
}

// Synthetic motion keys for the mark motions, which carry a char argument.
const (
	markCharMotion = rune(0xE000) // `m  -> exact position
	markLineMotion = rune(0xE001) // 'm  -> first non-blank of mark's line
)

// absClass classifies a command's "previous context" behavior, mirroring the
// V_ABS / V_ABS_L / V_ABS_C flags on nvi's vikeys[] entries (vi/vi.c). After an
// absolute command runs, nvi records where the cursor was beforehand under the
// previous-context mark (' or `), which these commands return to:
//
//	''  ``
type absClass int

const (
	absNone   absClass = iota
	absAlways          // V_ABS:   always set
	absLine            // V_ABS_L: set only if the line changed
	absCol             // V_ABS_C: set only if the line or column changed
)

// absClassOf returns the previous-context behavior for a computeMotion key,
// matching nvi's vikeys[] flags: % ( ) { } [[ ]] are V_ABS; G H M L and the
// 'mark line motion are V_ABS_L; the `mark char motion is V_ABS_C. (The search
// commands / ? n N and ^A are handled on their own code paths.)
func absClassOf(key rune) absClass {
	switch key {
	case '%', '(', ')', '{', '}', sectionFwdMotion, sectionBackMotion:
		return absAlways
	case 'G', 'H', 'M', 'L', markLineMotion:
		return absLine
	case markCharMotion:
		return absCol
	}
	return absNone
}

// setPrevContext records the previous-context mark at prev when a command of the
// given class moved the cursor from prev to cur. nvi sets the absolute mark to
// the pre-command position (vi/vi.c, ex/ex.c E_ABSMARK).
func (e *Engine) setPrevContext(prev, cur Pos, cls absClass) {
	var set bool
	switch cls {
	case absAlways:
		set = true
	case absLine:
		set = prev.Line != cur.Line
	case absCol:
		set = prev.Line != cur.Line || prev.Col != cur.Col
	}
	if set {
		e.scr.marks.Set(mark.PrevContext, mark.Mark{Line: prev.Line, Col: prev.Col})
	}
}

func isMotionKey(r rune) bool {
	switch r {
	case 'h', 'l', ' ', '0', '^', '$', '|',
		'w', 'b', 'e', 'W', 'B', 'E',
		'j', 'k', '+', '-', 'G', 'H', 'M', 'L',
		';', ',',
		'%', '(', ')', '{', '}', '_',
		sectionFwdMotion, sectionBackMotion:
		return true
	}
	return false
}

func lineMotion(from, to int64) motion {
	return motion{to: Pos{Line: to}, linewise: true}
}

// verticalMotion builds a j/k motion that maintains the desired display column.
// For cursor movement it sets the preserveCol flag so the desired column is not
// reset afterward.
func (e *Engine) verticalMotion(target int64) motion {
	if e.vi.op == 0 {
		e.vi.preserveCol = true
	}
	col := e.scr.maintainedCol(clampLine(e.scr, target))
	return motion{to: Pos{Line: target, Col: col}, linewise: true}
}

// computeMotion evaluates a motion key. count is the (already combined) repeat
// count; explicit reports whether a count was actually typed (matters for G/H/L);
// charArg is the target character for f/F/t/T and the mark name for the mark
// motions.
func (e *Engine) computeMotion(key rune, count int, explicit bool, charArg rune) (motion, bool) {
	s := e.scr
	cur := s.cursor

	switch key {
	case 'w', 'W', 'b', 'B', 'e', 'E':
		// The word motions fail in an empty file (nvi vi/getc.c cs_init:
		// "Empty file", M_BERR), so cw / dw there do nothing (D264).
		if s.store.Lines() == 0 {
			e.markBerr("Empty file")
			return motion{}, false
		}
	}

	switch key {
	case 'h':
		// h and ^H always fail in the first column (nvi v_left, v_sol), and
		// so does X (v_Xchar). A combining mark is not a column: h stops on
		// the base character before it, and fails when that is the first one.
		runes := s.lineView(cur.Line)
		col, moved := cur.Col, false
		for range count {
			prev, ok := prevBase(runes, col)
			if !ok {
				break
			}
			col, moved = prev, true
		}
		if !moved {
			e.motionBerr("Already in the first column")
			return motion{}, false
		}
		return motion{to: Pos{Line: cur.Line, Col: col}}, true
	case 'l', ' ':
		// l fails on an empty line, and on the last character unless it is
		// a motion: "[cdsy]l" work at the end of a line (nvi v_right,
		// v_eol). x on an empty line fails too (v_xchar); s does not
		// (v_subst). A combining mark is not a stop: l moves to the next
		// base character, and the last base is the end of the line. As a
		// motion the end is past any marks on that character, so x deletes
		// the mark with it.
		runes := s.lineView(cur.Line)
		n := len(runes)
		end := n - 1
		if n > 0 {
			for end > 0 && combiningMark(runes[end]) {
				end--
			}
		}
		if !e.vi.subst && (n == 0 || e.vi.op == 0 && cur.Col >= end) {
			switch {
			case e.vi.xchar:
				e.motionBerr("No characters to delete")
			case n != 0 && cur.Col != end:
				e.motionBerr("Movement past the end-of-line")
			default:
				e.motionBerr("Already at end-of-line")
			}
			return motion{}, false
		}
		col := cur.Col
		for range count {
			nxt, ok := nextBase(runes, col)
			if !ok {
				col = n
				break
			}
			col = nxt
		}
		if col > n {
			col = n
		}
		return motion{to: Pos{Line: cur.Line, Col: col}}, true
	case '0':
		// "The 0 command succeeded if used as a command in the first
		// column but failed if used as a motion component in the same
		// situation" (nvi vi/v_left.c v_zero, v_sol): d0 c0 y0 >0 from
		// column 0 fail with the bell, also in an empty file (D374).
		if e.vi.op != 0 && cur.Col == 0 {
			e.motionBerr("Already in the first column")
			return motion{}, false
		}
		return motion{to: Pos{Line: cur.Line, Col: 0}}, true
	case '^':
		// On a line with no nonblank, nvi's ^ stops on the last blank.
		// As a motion component ^ fails when the cursor is already there
		// (nvi v_first, the same historic rule as 0; D374).
		col := s.nviNonblank(cur.Line)
		if e.vi.op != 0 && cur.Col == col {
			e.motionBerr("Already in the first column")
			return motion{}, false
		}
		return motion{to: Pos{Line: cur.Line, Col: col}}, true
	case '|':
		// nvi vi/v_left.c v_ncol: the count is a screen column (vs_colpos),
		// so a column inside a tab lands on the tab. As an operator target
		// | fails when the cursor would not move: with a count, "No cursor
		// movement made" (v_nomove); without one, from column 0, "Already
		// in the first column" (v_sol).
		col := 0
		if count > 1 {
			col = s.colAtDisplay(cur.Line, count-1)
		}
		if e.vi.op != 0 && col == cur.Col {
			if count > 1 {
				e.markBerr("No cursor movement made")
			} else {
				e.markBerr("Already in the first column")
			}
			return motion{}, false
		}
		return motion{to: Pos{Line: cur.Line, Col: col}}, true
	case '$':
		// A count moves down count-1 lines first, failing past the end of
		// the file like j (nvi v_right.c v_dollar calls v_down).
		line := cur.Line + int64(count) - 1
		if line > s.lineCount() {
			e.downErr(cur.Line)
			return motion{}, false
		}
		op := e.vi.op
		// nvi v_dollar: as a motion, $ on an empty line fails, except for
		// c (so C works on an empty line); with a count it fails when the
		// last line is empty.
		if op != 0 && op != 'c' && s.lineLen(line) == 0 {
			e.markBerr("Already at end-of-line")
			return motion{}, false
		}
		col := s.lineLen(line) - 1
		if col < 0 {
			col = 0
		} else if op == 0 {
			// The cursor rests on the last base character. A trailing
			// combining mark draws on it and is not a stop. An operator
			// keeps the last rune so the inclusive range takes the marks.
			col = baseColLeft(s.lineView(line), col)
		}
		if op == 0 {
			e.vi.setEOL = true // the cursor sticks to EOL for following j/k
		}
		// nvi v_dollar: a counted $ motion that starts at or before the
		// first nonblank is a line motion, so 3d$ from column 0 deletes
		// three whole lines (D269).
		linewise := op != 0 && count != 1 && cur.Col <= s.nviNonblank(cur.Line)
		return motion{to: Pos{Line: line, Col: col}, inclusive: !linewise, linewise: linewise}, true
	// The line motions fail, rather than clamp, when the count runs past
	// either end of the file (nvi v_scroll.c v_down / v_up); a pending
	// operator is then cancelled with the buffer untouched.
	case 'j':
		target := cur.Line + int64(count)
		if target > s.lineCount() {
			e.downErr(cur.Line)
			return motion{}, false
		}
		return e.verticalMotion(target), true
	case 'k':
		target := cur.Line - int64(count)
		if target < 1 {
			e.upErr(cur.Line)
			return motion{}, false
		}
		return e.verticalMotion(target), true
	// + - G _ ' (and <Enter>, which is +) land on nvi's nonblank() of the
	// target line (vi/vi.c VM_RCM_SETFNB): the last blank of a line that
	// is all blanks, not column 0.
	case '+':
		line := cur.Line + int64(count)
		if line > s.lineCount() {
			e.downErr(cur.Line)
			return motion{}, false
		}
		return motion{to: Pos{Line: line, Col: s.nviNonblank(line)}, linewise: true}, true
	case '-':
		line := cur.Line - int64(count)
		if line < 1 {
			e.upErr(cur.Line)
			return motion{}, false
		}
		return motion{to: Pos{Line: line, Col: s.nviNonblank(line)}, linewise: true}, true
	case 'G':
		line := s.lineCount()
		if explicit {
			line = int64(count)
			// An explicit line number past the last line is an error in nvi (the
			// cursor stays put), not a clamp to the last line.
			if line > s.lineCount() {
				s.msg, s.msgKind = "Movement past the end-of-file", MsgError
				return motion{}, false
			}
		}
		return motion{to: Pos{Line: line, Col: s.nviNonblank(clampLine(s, line))}, linewise: true, fnb: true}, true
	// H, M, and L target SCREEN rows (nvi vs_sm_position): a wrapped line
	// counts one row per sub-row, so they can land on a continuation row of a
	// long line, at the next nonblank from that row's first character. They
	// never scroll; a count past the screen fails, as in nvi (D065).
	case 'H':
		// "Historically, an invalid count to the H command failed": a
		// count past the screen, or past the end of the file on it (nvi
		// vs_sm_position P_TOP, "Movement past the end-of-screen").
		n := count - 1
		a, moved := s.advanceRows(s.hmap(), min(n, s.effectiveMapRows()-1))
		if n > s.effectiveMapRows()-1 || moved < n {
			e.motionBerr("Movement past the end-of-screen")
			return motion{}, false
		}
		return motion{to: Pos{Line: a.lno, Col: s.nnbFrom(a.lno, s.rowStartCol(a))}, linewise: true, fnb: true}, true
	case 'L':
		// The bottom screen row; when the file ends within the screen this is
		// its last real row (nvi P_BOTTOM backs up to the last line). A
		// count past the top of the screen fails, as for H.
		a, _ := s.advanceRows(s.hmap(), s.effectiveMapRows()-1)
		a, moved := s.retreatRows(a, count-1)
		if h := s.hmap(); count-1 > s.effectiveMapRows()-1 || moved < count-1 || rowAfter(h, a) {
			e.motionBerr("Movement past the beginning-of-screen")
			return motion{}, false
		}
		return motion{to: Pos{Line: a.lno, Col: s.nnbFrom(a.lno, s.rowStartCol(a))}, linewise: true, fnb: true}, true
	case 'M':
		// The middle row: (rows-1)/2 for a filled screen; the middle of the
		// real rows when the file ends within the screen (nvi P_MIDDLE, which
		// also ignores any count).
		mapH := s.effectiveMapRows()
		_, filled := s.advanceRows(s.hmap(), mapH-1)
		var n int
		if filled == mapH-1 {
			n = (mapH - 1) / 2
		} else {
			n = filled - filled/2
		}
		a, _ := s.advanceRows(s.hmap(), n)
		return motion{to: Pos{Line: a.lno, Col: s.nnbFrom(a.lno, s.rowStartCol(a))}, linewise: true, fnb: true}, true
	// A word motion that does not move fails: forward ones at the end of
	// the file unless an operator uses them, backward ones at the start
	// (nvi v_word.c fword / eword v_eof, bword v_sof).
	case 'w', 'W', 'e', 'E':
		var mot motion
		if key == 'w' || key == 'W' {
			mot = e.wordForward(cur, count, key == 'W', false)
		} else {
			mot = e.wordEnd(cur, count, key == 'E')
		}
		// These motions stop on a blank or empty line only when they ran
		// into the end of the file. nvi's character stream takes a line
		// of only blanks as an empty one, in column 0 (vi/getc.c cs_init,
		// cs_next), so the end of the file is column 0 of such a last
		// line: w from its last blank goes to column 0, and de there
		// takes every blank (D382).
		if vcsLineEmpty(s.lineView(mot.to.Line)) {
			mot.to.Col = 0
			mot.back = mot.to.Line == cur.Line && cur.Col > 0
		}
		to := mot.to
		if n := s.lineLen(to.Line); to.Col >= n {
			to.Col = max(n-1, 0) // where the cursor would land
		}
		// Not on a combining mark: the cursor would go to its base (D474).
		to.Col = snapCommandCol(s.lineView(to.Line), to.Col)
		if e.vi.op == 0 && to == cur {
			e.downErr(cur.Line)
			return motion{}, false
		}
		return mot, true
	case 'b', 'B':
		mot := e.wordBack(cur, count, key == 'B')
		if mot.to == cur {
			e.upErr(cur.Line)
			return motion{}, false
		}
		return mot, true
	case 'f', 'F', 't', 'T':
		return e.findMotion(key, charArg, count)
	case ';':
		if e.vi.findCmd == 0 {
			e.markBerr("No previous F, f, T or t search")
			return motion{}, false
		}
		return e.findMotion(e.vi.findCmd, e.vi.findChar, count)
	case ',':
		if e.vi.findCmd == 0 {
			e.markBerr("No previous F, f, T or t search")
			return motion{}, false
		}
		return e.findMotion(reverseFind(e.vi.findCmd), e.vi.findChar, count)
	case '%':
		return e.matchMotion()
	case '(':
		return e.sentenceBack(count)
	case ')':
		mot, ok := e.sentenceFwd(count)
		mot.sentFwd = true
		return mot, ok
	case '{':
		return e.paragraphBack(count)
	case '}':
		return e.paragraphFwd(count)
	case '_':
		return e.underscoreMotion(count)
	case sectionFwdMotion:
		return e.sectionFwd(count)
	case sectionBackMotion:
		return e.sectionBack(count)
	case markCharMotion:
		mk, ok := s.marks.Get(charArg)
		if !ok {
			e.markBerr(s.noMarkMsg(charArg))
			return motion{}, false
		}
		// nvi vi/v_mark.c mark(): "Historically, BQMARKS for character
		// positions that no longer existed acted as FQMARKS": a ` to a
		// column past the end of the mark's line goes to its first
		// nonblank, and as an operator target it is linewise (D238).
		if n := s.lineLen(clampLine(s, mk.Line)); mk.Col >= n && !(mk.Col == 0 && n == 0) {
			return motion{to: Pos{Line: mk.Line, Col: s.nviNonblank(clampLine(s, mk.Line))}, linewise: true}, true
		}
		// "If a motion component to a BQMARK, the cursor has to move"
		// (v_nomove, M_BERR): an operator with ` to the cursor's own
		// position fails (D270).
		if e.vi.op != 0 && mk.Line == cur.Line && mk.Col == cur.Col {
			e.markBerr("No cursor movement made")
			return motion{}, false
		}
		// nvi vi/v_mark.c bmark: the column-0 back-up and the linewise
		// promotion apply as for a search.
		return motion{to: Pos{Line: mk.Line, Col: mk.Col}, promote: true}, true
	case markLineMotion:
		if mk, ok := s.marks.Get(charArg); ok {
			return motion{to: Pos{Line: mk.Line, Col: s.nviNonblank(clampLine(s, mk.Line))}, linewise: true}, true
		}
		e.markBerr(s.noMarkMsg(charArg))
		return motion{}, false
	}
	return motion{}, false
}

// noMarkMsg says why the mark name gives no position (nvi common/mark.c
// mark_get).
func (s *screen) noMarkMsg(name rune) string {
	if s.marks.Deleted(name) {
		return "Mark " + keyDisplay(name) + ": the line was deleted"
	}
	return "Mark " + keyDisplay(name) + ": not set"
}

// downErr and upErr report a line motion that ran past the end or the start
// of the file (nvi v_util.c v_eof / v_sof). Both are M_BERR messages, which in
// vi mode only ring the bell unless verbose is set; the caller rings the bell
// for a failed motion, so they only set the verbose message.
func (e *Engine) downErr(from int64) {
	msg := "Movement past the end-of-file"
	if from >= e.scr.lineCount() {
		msg = "Already at end-of-file"
	}
	e.markBerr(msg)
}

// markBerr records an M_BERR motion failure. With verbose the text is shown
// and motionBerrSet tells the caller not to ring; otherwise only the caller
// rings (common/msg.c msgq).
func (e *Engine) markBerr(msg string) {
	if e.scr.opts.Bool("verbose") {
		e.scr.msg, e.scr.msgKind = msg, MsgError
		e.motionBerrSet = true
	}
}

// failMotionBell rings for a failed motion unless markBerr already showed
// the message.
func (e *Engine) failMotionBell() {
	if !e.motionBerrSet {
		e.berrBell()
	}
	e.motionBerrSet = false
}

// motionBerr reports a failed movement as nvi's M_BERR messages do: the bell,
// which the caller rings by failing the motion, and the message only with
// the verbose option (common/msg.c msgq).
func (e *Engine) motionBerr(msg string) {
	e.markBerr(msg)
}

// viBerr fails a vi command with an nvi M_BERR message: the bell, or with
// the verbose option the message and no bell (common/msg.c msgq).
func (e *Engine) viBerr(msg string) {
	if e.scr.opts.Bool("verbose") {
		e.scr.msg, e.scr.msgKind = msg, MsgError
		return
	}
	e.berrBell()
}

func (e *Engine) upErr(from int64) {
	msg := "Movement past the beginning of the file"
	if from <= 1 {
		msg = "Already at the beginning of the file"
	}
	e.markBerr(msg)
}

func clampLine(s *screen, line int64) int64 {
	if line < 1 {
		return 1
	}
	if line > s.lineCount() {
		return s.lineCount()
	}
	return line
}

func reverseFind(cmd rune) rune {
	switch cmd {
	case 'f':
		return 'F'
	case 'F':
		return 'f'
	case 't':
		return 'T'
	case 'T':
		return 't'
	}
	return cmd
}

// findMotion implements f/F/t/T within the current line. f/t search forward, F/T
// backward; t/T stop one short of the target. f and t are inclusive for
// operators. A character with combining marks is one character: the search
// starts past the cursor's own marks, a mark that is found stands for the
// character it is drawn on, and an inclusive end takes that character's
// marks (D474).
func (e *Engine) findMotion(cmd, ch rune, count int) (motion, bool) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := s.cursor.Col
	// grapheme returns the base character the rune at i belongs to.
	grapheme := func(i int) int {
		if b := baseColLeft(line, i); !combiningMark(line[b]) {
			return b
		}
		return i
	}
	// lastOf returns the last rune (a mark, or the character itself) of
	// the character at i.
	lastOf := func(i int) int {
		nb, _ := nextBase(line, i)
		return nb - 1
	}
	switch cmd {
	case 'f', 't':
		pos := col
		for n := 0; n < count; n++ {
			start, _ := nextBase(line, pos)
			found := -1
			for i := start; i < len(line); i++ {
				if line[i] == ch {
					found = grapheme(i)
					break
				}
			}
			if found < 0 {
				e.markBerr(keyDisplay(ch) + " not found")
				return motion{}, false
			}
			pos = found
		}
		target := lastOf(pos)
		if cmd == 't' {
			target = pos - 1
		}
		return motion{to: Pos{Line: s.cursor.Line, Col: target}, inclusive: true}, true
	case 'F', 'T':
		pos := col
		for n := 0; n < count; n++ {
			found := -1
			for i := pos - 1; i >= 0; i-- {
				if line[i] == ch {
					found = grapheme(i)
					break
				}
			}
			if found < 0 {
				e.markBerr(keyDisplay(ch) + " not found")
				return motion{}, false
			}
			pos = found
		}
		target := pos
		if cmd == 'T' {
			target, _ = nextBase(line, pos)
		}
		return motion{to: Pos{Line: s.cursor.Line, Col: target}}, true
	}
	return motion{}, false
}
