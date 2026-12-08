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
	// cutReq marks the motions whose d always fills the numbered buffer "1,
	// even within a line: % ` / ? ( ) n N { } (nvi VM_CUTREQ, v_cmd.c).
	cutReq bool
}

// Synthetic motion keys for the mark motions, which carry a char argument.
const (
	markCharMotion = rune(0xE000) // `m  -> exact position
	markLineMotion = rune(0xE001) // 'm  -> first non-blank of mark's line
)

// absClass classifies a command's "previous context" behavior, mirroring the
// V_ABS / V_ABS_L / V_ABS_C flags on nvi's vikeys[] entries (vi/vi.c). After an
// absolute command runs, nvi records where the cursor was beforehand under the
// previous-context mark ('/`) so '' and `` return to it.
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
	case 'h':
		col := cur.Col - count
		if col < 0 {
			col = 0
		}
		return motion{to: Pos{Line: cur.Line, Col: col}}, true
	case 'l', ' ':
		col := cur.Col + count
		if max := s.lineLen(cur.Line); col > max {
			col = max
		}
		return motion{to: Pos{Line: cur.Line, Col: col}}, true
	case '0':
		return motion{to: Pos{Line: cur.Line, Col: 0}}, true
	case '^':
		// On a line with no nonblank, nvi's ^ stops on the last blank.
		return motion{to: Pos{Line: cur.Line, Col: s.nviNonblank(cur.Line)}}, true
	case '|':
		col := count - 1
		if col < 0 {
			col = 0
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
		col := s.lineLen(line) - 1
		if col < 0 {
			col = 0
		}
		if e.vi.op == 0 {
			e.vi.setEOL = true // the cursor sticks to EOL for following j/k
		}
		return motion{to: Pos{Line: line, Col: col}, inclusive: true}, true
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
	// never scroll; counts are clamped to the screen (nvi errors instead).
	case 'H':
		n := count - 1
		if max := s.effectiveMapRows() - 1; n > max {
			n = max
		}
		a, _ := s.advanceRows(rowAddr{lno: s.top}, n)
		return motion{to: Pos{Line: a.lno, Col: s.nnbFrom(a.lno, s.rowStartCol(a))}, linewise: true, fnb: true}, true
	case 'L':
		// The bottom screen row; when the file ends within the screen this is
		// its last real row (nvi P_BOTTOM backs up to the last line).
		a, _ := s.advanceRows(rowAddr{lno: s.top}, s.effectiveMapRows()-1)
		a, _ = s.retreatRows(a, count-1)
		if a.lno < s.top {
			a = rowAddr{lno: s.top}
		}
		return motion{to: Pos{Line: a.lno, Col: s.nnbFrom(a.lno, s.rowStartCol(a))}, linewise: true, fnb: true}, true
	case 'M':
		// The middle row: (rows-1)/2 for a filled screen; the middle of the
		// real rows when the file ends within the screen (nvi P_MIDDLE, which
		// also ignores any count).
		mapH := s.effectiveMapRows()
		_, filled := s.advanceRows(rowAddr{lno: s.top}, mapH-1)
		var n int
		if filled == mapH-1 {
			n = (mapH - 1) / 2
		} else {
			n = filled - filled/2
		}
		a, _ := s.advanceRows(rowAddr{lno: s.top}, n)
		return motion{to: Pos{Line: a.lno, Col: s.nnbFrom(a.lno, s.rowStartCol(a))}, linewise: true, fnb: true}, true
	case 'w':
		return e.wordForward(cur, count, false, false), true
	case 'W':
		return e.wordForward(cur, count, true, false), true
	case 'b':
		return e.wordBack(cur, count, false), true
	case 'B':
		return e.wordBack(cur, count, true), true
	case 'e':
		return e.wordEnd(cur, count, false), true
	case 'E':
		return e.wordEnd(cur, count, true), true
	case 'f', 'F', 't', 'T':
		return e.findMotion(key, charArg, count)
	case ';':
		if e.vi.findCmd == 0 {
			return motion{}, false
		}
		return e.findMotion(e.vi.findCmd, e.vi.findChar, count)
	case ',':
		if e.vi.findCmd == 0 {
			return motion{}, false
		}
		return e.findMotion(reverseFind(e.vi.findCmd), e.vi.findChar, count)
	case '%':
		return e.matchMotion()
	case '(':
		return e.sentenceBack(count)
	case ')':
		return e.sentenceFwd(count)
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
		if mk, ok := s.marks.Get(charArg); ok {
			// nvi vi/v_mark.c bmark: the column-0 back-up and the linewise
			// promotion apply as for a search.
			return motion{to: Pos{Line: mk.Line, Col: mk.Col}, promote: true}, true
		}
		return motion{}, false
	case markLineMotion:
		if mk, ok := s.marks.Get(charArg); ok {
			return motion{to: Pos{Line: mk.Line, Col: s.nviNonblank(clampLine(s, mk.Line))}, linewise: true}, true
		}
		return motion{}, false
	}
	return motion{}, false
}

// downErr and upErr report a line motion that ran past the end or the start
// of the file (nvi v_util.c v_eof / v_sof). Both are M_BERR messages, which in
// vi mode only ring the bell unless verbose is set; the caller rings the bell
// for a failed motion, so they only set the verbose message.
func (e *Engine) downErr(from int64) {
	if !e.scr.opts.Bool("verbose") {
		return
	}
	msg := "Movement past the end-of-file"
	if from >= e.scr.lineCount() {
		msg = "Already at end-of-file"
	}
	e.scr.msg, e.scr.msgKind = msg, MsgError
}

func (e *Engine) upErr(from int64) {
	if !e.scr.opts.Bool("verbose") {
		return
	}
	msg := "Movement past the beginning of the file"
	if from <= 1 {
		msg = "Already at the beginning of the file"
	}
	e.scr.msg, e.scr.msgKind = msg, MsgError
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
// operators.
func (e *Engine) findMotion(cmd, ch rune, count int) (motion, bool) {
	s := e.scr
	line := s.lineView(s.cursor.Line)
	col := s.cursor.Col
	switch cmd {
	case 'f', 't':
		pos := col
		for n := 0; n < count; n++ {
			start := pos + 1
			if cmd == 't' && n == 0 {
				// 't' may already be adjacent; still advance past current.
			}
			found := -1
			for i := start; i < len(line); i++ {
				if line[i] == ch {
					found = i
					break
				}
			}
			if found < 0 {
				return motion{}, false
			}
			pos = found
		}
		target := pos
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
					found = i
					break
				}
			}
			if found < 0 {
				return motion{}, false
			}
			pos = found
		}
		target := pos
		if cmd == 'T' {
			target = pos + 1
		}
		return motion{to: Pos{Line: s.cursor.Line, Col: target}}, true
	}
	return motion{}, false
}
