package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"govi/engine/buffer"
	"govi/engine/mark"
	"govi/engine/register"
)

// ex command implementations. Each receives a parsed exCmd with resolved
// addresses (defaulting to the current line when none were given) and the
// command's argument text.

const exDefaultShiftwidth = 8

// rangeOf returns the line range for a command, defaulting to the current line
// when the user gave no address. A trailing count argument (consumed from arg)
// converts the range to [addr2, addr2+count-1], as in vi; a count of 0 is an
// error, and one that runs past the end of the file stops at the last line
// (nvi ex.c, the "c" syntax and addr_verify: "Historic ex/vi permitted
// commands with counts to go past EOF"). nvi clamps only when two addresses
// were given or defaulted, so ":2d 9" fails there with "unable to retrieve
// line 7"; that is an nvi bug (catalog D080), and govi clamps every form.
func (e *Engine) rangeOf(c *exCmd) (int64, int64, error) {
	l1, l2 := c.addr1, c.addr2
	if c.addrCount == 0 {
		l1 = e.scr.cursor.Line
		l2 = l1
	}
	cnt, rest, ok, err := leadingCount(c.arg)
	if err != nil {
		return 0, 0, err
	}
	if ok {
		if cnt == 0 {
			return 0, 0, fmt.Errorf("Count may not be zero")
		}
		l1 = l2
		l2 = countEnd(l1, cnt, max(l1, e.scr.store.Lines()))
		c.arg = trimExBlanks(rest)
	}
	if l1 < 1 || l2 > e.scr.lineCount() || l1 > l2 {
		return 0, 0, fmt.Errorf("Invalid address")
	}
	return l1, l2, nil
}

// rangeNoCount is like rangeOf but never consumes a trailing count from arg; it
// is used by commands (move, copy) whose argument is a destination address,
// and by the substitute commands, which parse their own count.
func (e *Engine) rangeNoCount(c *exCmd) (int64, int64, error) {
	l1, l2 := c.addr1, c.addr2
	if c.addrCount == 0 {
		l1 = e.scr.cursor.Line
		l2 = l1
	}
	if l1 == 0 && c.def != nil && c.def.addr&addrZero != 0 {
		// The substitute commands permit the address 0 and start at line
		// 1 (nvi ex_s); "0" or "0,0" is no lines, so nothing matches.
		if l2 == 0 {
			return 1, 0, nil
		}
		l1 = 1
	}
	if l1 < 1 || l2 > e.scr.lineCount() || l1 > l2 {
		return 0, 0, fmt.Errorf("Invalid address")
	}
	return l1, l2, nil
}

// leadingCount takes a count off the front of s. A count too large for an
// int64 is nvi's "Address value overflow" (ex/ex.c, the "c" syntax:
// nget_slong, ex_badaddr; D030).
func leadingCount(s string) (int64, string, bool, error) {
	s = trimExBlanks(s)
	i := 0
	var n int64
	over := false
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		v, ok := appendDigit(n, int64(s[i]-'0'))
		n, over = v, over || !ok
		i++
	}
	if i == 0 {
		return 0, s, false, nil
	}
	if over {
		return 0, s, false, errAddrOverflow
	}
	return n, s[i:], true, nil
}

// countEnd is the last line of cnt lines from l1, at most limit. The count
// fits, but l1+cnt-1 may not: then too it is past limit.
func countEnd(l1, cnt, limit int64) int64 {
	if cnt-1 > limit-l1 {
		return limit
	}
	return l1 + cnt - 1
}

// takeExBuffer takes an optional buffer name off the front of c.arg into
// c.buffer, as nvi's ex parser does for a "b" argument (ex/ex.c ex_cmd): any
// character but a digit names a buffer ("d2" is a count, not buffer 2), except
// that + - ^ # are flags for a command that takes flags (withFlags).
func takeExBuffer(c *exCmd, withFlags bool) {
	a := strings.TrimLeft(c.arg, " \t")
	if r, n := utf8.DecodeRuneInString(a); a != "" && (r < '0' || r > '9') &&
		!(withFlags && strings.ContainsRune("+-^#", r)) {
		c.buffer = r
		a = a[n:]
	}
	c.arg = strings.TrimLeft(a, " \t")
}

// exBufferArg parses the "[buffer] [count] [flags]" argument of :d and :ya:
// the buffer (takeExBuffer), then a check that only an optional nonzero count
// and, withFlags, the flags + - ^ # l p (into c.flags) follow; anything else
// is nvi's usage error. The count is left in c.arg for rangeOf.
func exBufferArg(c *exCmd, withFlags bool, usage string) error {
	takeExBuffer(c, withFlags)
	n, rest, ok, err := leadingCount(c.arg)
	if err != nil {
		return err
	}
	if ok && n == 0 {
		return fmt.Errorf("Count may not be zero")
	}
	if withFlags {
		if !c.takeFlags(rest) {
			return fmt.Errorf("Usage: %s", usage)
		}
		a := trimExBlanks(c.arg) // the count, without the flags
		c.arg = trimExBlanks(a[:len(a)-len(rest)])
		return nil
	}
	if trimExBlanks(rest) != "" {
		return fmt.Errorf("Usage: %s", usage)
	}
	return nil
}

func (e *Engine) exDelete(c *exCmd) error {
	if c.leadFlags {
		// ":dl a 2": the flags right after the name come before the
		// buffer (nvi syntax "1bca1").
		n := 0
		for n < len(c.arg) && strings.IndexByte("+-^#lp", c.arg[n]) >= 0 {
			n++
		}
		c.takeFlags(c.arg[:n])
		c.arg = c.arg[n:]
	}
	if err := exBufferArg(c, true, "[line [,line]] d[elete][flags] [buffer] [count] [flags]"); err != nil {
		return err
	}
	l1, l2, err := e.rangeOf(c)
	if err != nil {
		return err
	}
	s := e.scr
	txt := e.collectLines(l1, l2)
	txt.Kind = register.LineWise
	e.beginChange()
	s.regs.StoreCut(c.buffer, txt, false) // ex :d never fills "1 (nvi ex_delete.c)
	e.deleteLines(l1, l2)
	s.rptCount(rptDeleted, l2-l1+1) // nvi common/delete.c del
	e.endChange()
	// nvi's ex_delete sets only the line, leaving the column where it was
	// (unlike interactive dd or :move/:copy); it does not jump to first-nonblank.
	tl := clampLine(s, l1)
	col := s.cursor.Col
	if n := s.lineLen(tl); col > n-1 {
		col = n - 1
	}
	if col < 0 {
		col = 0
	}
	s.cursor = Pos{Line: tl, Col: col}
	return nil
}

func (e *Engine) exYank(c *exCmd) error {
	if err := exBufferArg(c, false, "[line [,line]] ya[nk] [buffer] [count]"); err != nil {
		return err
	}
	l1, l2, err := e.rangeOf(c)
	if err != nil {
		return err
	}
	txt := e.collectLines(l1, l2)
	txt.Kind = register.LineWise
	e.scr.regs.StoreYank(c.buffer, txt)
	return nil
}

func (e *Engine) exPut(c *exCmd) error {
	takeExBuffer(c, false)
	if trimExBlanks(c.arg) != "" {
		return fmt.Errorf("Usage: [line] pu[t] [buffer]") // syntax "b": no count
	}
	s := e.scr
	at, col := c.addr2, c.col2
	if c.addrCount == 0 {
		at, col = s.cursor.Line, s.cursor.Col
		if s.store.Lines() == 0 {
			at = 0 // an empty file's default address is 0 (E_ADDR_ZERODEF)
		}
	}
	txt := s.regs.Get(c.buffer)
	if txt.Empty() {
		// common/put.c: the default buffer, or the named one.
		if c.buffer == 0 {
			return fmt.Errorf("The default buffer is empty")
		}
		return fmt.Errorf("Buffer %s is empty", keyDisplay(c.buffer))
	}
	e.beginChange()
	if txt.Kind != register.LineWise {
		// A characterwise buffer goes in after the addressed character, as
		// p does (common/put.c with append set; ex_put passes addr1, whose
		// column is the cursor's for no address, '.' or a search, the
		// mark's for 'x, and 0 for a line number or $). nvi fails with
		// "unable to retrieve line 0" for :0pu and for :pu in an empty file
		// (it reads line 0); govi puts the text before the first character
		// of line 1, and into an empty file the text becomes the file, as p
		// does there.
		if s.store.Lines() == 0 {
			s.appendLines(0, txt.Lines)
			s.rptCount(rptAdded, int64(len(txt.Lines))) // nvi common/put.c
			s.cursor = Pos{Line: 1}
			e.endChange()
			return nil
		}
		ln := max(at, 1)
		s.cursor = Pos{Line: ln, Col: max(0, min(col, s.lineLen(ln)-1))}
		// nvi lands on the first character put, but computes it from
		// sp->cno, the cursor column, not from the address's column, so
		// ":2pu" typed at column 14 ends at column 15 of line 2; govi uses
		// the column the text went in at.
		s.cursor = e.putChars(at > 0, txt)
		s.clampCursor()
		e.endChange()
		return nil
	}
	s.appendLines(at, txt.Lines)
	s.rptCount(rptAdded, int64(len(txt.Lines))) // nvi common/put.c
	e.endChange()
	// POSIX and govi: the last line put; nvi the first (catalog D083). The
	// column is its first nonblank (nvi common/put.c; D066).
	last := clampLine(s, at+int64(len(txt.Lines)))
	s.cursor = Pos{Line: last, Col: s.nviNonblank(last)}
	return nil
}

// exMark implements :[line]k<char> and :[line]mark <char> -- set mark <char> on
// the addressed line (default current), matching the vi m command (nvi ex_mark).
func (e *Engine) exMark(c *exCmd) error {
	words := e.exWords(c.arg)
	name := ""
	if len(words) == 1 {
		name = words[0]
	}
	rs := []rune(name)
	switch {
	case len(words) != 1:
		// nvi ex_cmd.c syntax "w1r": exactly one word, the key. A
		// leftover '!' is a word too: ":2k! x" (D486).
		if c.def.full == "k" {
			return fmt.Errorf("Usage: [line] k key")
		}
		return fmt.Errorf("Usage: [line] ma[rk] key")
	case len(rs) != 1 || len(name) != 1 && unicode.IsSpace(rs[0]):
		// This nvi build leaves USE_WIDECHAR unset, so ex_mark.c
		// rejects a name whose byte length is not 1. A Unicode
		// space is one rune and more than one byte, and nvi
		// rejects it. A non-space rune such as e-acute stays a
		// mark: govi's mark names are runes.
		return fmt.Errorf("Mark names must be a single character")
	}
	lno := c.addr2
	if c.addrCount == 0 {
		lno = e.scr.cursor.Line
	}
	e.scr.marks.Set(rs[0], mark.Mark{Line: lno, Col: 0})
	return nil
}

// exJoin is nvi's ex_join (ex/ex_join.c). With no address, or one address,
// the join takes in one more line than the range or count names ("The count
// for the join command was off-by-one, historically"): ":j" and ":2j" join
// two lines, ":j 3" four. Two addresses join exactly those lines, so ":2,2j"
// joins nothing. A range or count past the end stops at the last line.
func (e *Engine) exJoin(c *exCmd) error {
	s := e.scr
	// Only a :join typed for the last line, from there or as :$join, takes the
	// final newline (joinFinalNewline). One that gets there some other way is
	// refused as in nvi: a range, another address, or a line of a :g or of an
	// addressed :@, such as the odd last line of ":g/^/j".
	last := c.addrCount < 2 && (c.dollar || s.cursor.Line == s.store.Lines()) &&
		!e.inGlobal && e.atRangeDepth == 0
	l1, l2, err := e.joinRangeOf(c)
	if err == errNoJoin && last && e.joinFinalNewline() {
		s.cursor.Line = s.store.Lines()
		s.clampCursor()
		return nil
	}
	if err != nil {
		return err
	}
	e.beginChange()
	// Join l1..l2 into one line, placing the cursor at the last join boundary
	// (nvi/vi J: on the inserted separator, or the last char of the first part
	// when no separator is added with !). A one-line range rewrites the line
	// unchanged and leaves the cursor on its last character, as nvi does.
	lastA, lastSep := s.joinRange(l1, l2-l1, c.force)
	s.rptCount(rptJoined, l2-l1+1) // nvi ex/ex_join.c
	joinCol := 0
	if lastSep > 0 {
		joinCol = lastA // the inserted blank
	} else if lastA > 0 {
		joinCol = lastA - 1 // last char of the first part
	}
	e.endChange()
	s.cursor = Pos{Line: clampLine(s, l1), Col: joinCol}
	s.clampCursor()
	return nil
}

// joinRangeOf returns the lines :j joins (see exJoin), from its addresses and
// its "[count] [flags]" argument.
func (e *Engine) joinRangeOf(c *exCmd) (int64, int64, error) {
	s := e.scr
	l1, l2 := c.addr1, c.addr2
	if c.addrCount == 0 {
		l1, l2 = s.cursor.Line, s.cursor.Line
	}
	cnt, rest, hasCount, err := leadingCount(c.arg)
	if err != nil {
		return 0, 0, err
	}
	if hasCount {
		if cnt == 0 {
			return 0, 0, fmt.Errorf("Count may not be zero")
		}
		l1, l2 = l2, countEnd(l2, cnt, s.store.Lines())
	}
	if !c.takeFlags(rest) {
		return 0, 0, fmt.Errorf("Usage: [line [,line]] j[oin][!] [count] [flags]")
	}
	if l1+1 > s.store.Lines() {
		return 0, 0, errNoJoin
	}
	if c.addrCount < 2 {
		l2++
	}
	return l1, min(l2, s.store.Lines()), nil
}

func (e *Engine) exMove(c *exCmd) error {
	l1, l2, err := e.rangeNoCount(c)
	if err != nil {
		return err
	}
	dest, err := e.exDestAddr(c, "[line [,line]] m[ove] line", false)
	if err != nil {
		return err
	}
	if dest >= l1 && dest <= l2 {
		return fmt.Errorf("Destination line is inside move range") // ex_move.c
	}
	s := e.scr
	lines := e.lineImages(l1, l2)
	n := l2 - l1 + 1
	cur := dest // moving down: the block settles at dest-n+1..dest
	src1, src2 := l1, l2
	if dest < l1 {
		src1, src2 = l1+n, l2+n
		cur = dest + n // moving up: the block settles at dest+1..dest+n
	}
	e.beginChange()
	// The marks on the lines go with them. nvi means to do so too, but moving
	// up it loses them: its test for marks to move is for lines l1 to dest,
	// of which there are none then (D524).
	s.logMarks(min(l1, dest+1), max(l2, dest))
	// nvi appends the copy at the destination first and deletes the shifted
	// source after; the order is observable through a running global's
	// last-edit line (ex_g_insdel), so keep it.
	s.appendLines(dest, lines)
	s.moveMarks(src1, src2, dest+1)
	e.deleteLines(src1, src2)
	s.logMarks(cur-n+1, cur) // where a redo puts them
	s.rptCount(rptMoved, n)  // nvi ex/ex_move.c
	e.endChange()
	s.cursor = Pos{Line: clampLine(s, cur), Col: 0}
	return nil
}

func (e *Engine) exCopy(c *exCmd) error {
	l1, l2, err := e.rangeNoCount(c)
	if err != nil {
		return err
	}
	usage := "[line [,line]] co[py] line [flags]"
	if c.def.full == "t" {
		usage = "[line [,line]] t line [flags]"
	}
	dest, err := e.exDestAddr(c, usage, true)
	if err != nil {
		return err
	}
	s := e.scr
	lines := e.lineImages(l1, l2)
	e.beginChange()
	s.appendLines(dest, lines)
	s.rptCount(rptAdded, int64(len(lines))) // nvi ex_copy: common/put.c
	e.endChange()
	s.cursor = Pos{Line: clampLine(s, dest+int64(len(lines))), Col: 0}
	return nil
}

func (e *Engine) exShiftRight(c *exCmd) error { return e.shift(c, '>') }
func (e *Engine) exShiftLeft(c *exCmd) error  { return e.shift(c, '<') }

func (e *Engine) shift(c *exCmd, ch rune) error {
	// Repeated shift characters add levels: :1>> shifts twice, :1<<< thrice
	// (nvi). The first char was consumed as the command name; count the rest.
	// They must follow it at once: "> >" is a usage error (ex/ex.c, D527).
	levels := 1
	a := []rune(trimExBlanks(c.arg))
	i := 0
	for !c.argBlank && i < len(a) && a[i] == ch {
		levels++
		i++
	}
	c.arg = trimExBlanks(string(a[i:]))
	l1, l2, err := e.rangeOf(c)
	if err != nil {
		return err
	}
	// Only flags may follow the count (nvi ex_cmd.c syntax "ca1").
	if !c.takeFlags(c.arg) {
		return fmt.Errorf("Usage: [line [,line]] %c[%c...] [count] [flags]", ch, ch)
	}
	dir := levels
	if ch == '<' {
		dir = -levels
	}
	e.shiftLines(l1, l2, dir)
	return nil
}

// shiftLines shifts the indentation of lines [l1,l2] by dir shiftwidths (dir +1
// right, -1 left), rebuilding the leading whitespace with tabs to the tabstop.
// Shared by the ex < > commands and the vi < > operators.
//
// The cursor follows nvi ex/ex_shift.c shift(): a cursor on a line of the
// range stays on that line, its column moved by the change in the number of
// indent characters (and left alone when it sat inside the removed indent);
// otherwise it goes to the first nonblank of the last line of the range. In
// vi, nvi's db_set repaints the cursor line first, and vs_line (vi/vs_line.c)
// clamps the column to the new line's length before shift() adjusts it, so
// "$<<" ends one character short of the character it was on; that is copied.
func (e *Engine) shiftLines(l1, l2 int64, dir int) {
	s := e.scr
	ts := s.opts.Int("tabstop")
	sw := s.opts.Int("shiftwidth")
	cur, curset := s.cursor, false
	e.beginChange()
	// The lines are cut into the default buffer before they are shifted
	// (ex/ex_shift.c: cut(sp, NULL, ..., CUT_LINEMODE)), so a later p puts
	// the unshifted text; the numbered buffers are left alone.
	if last := min(l2, s.store.Lines()); last >= l1 {
		s.regs.StoreYank(0, e.collectLines(l1, last))
	}
	for ln := l1; ln <= l2; ln++ {
		line := s.lineRunes(ln)
		if ln == cur.Line {
			curset = true // an empty or unchanged line keeps the cursor too
		}
		if len(line) == 0 {
			continue // nvi skips only empty lines; all-blank lines shift
		}
		// Measure and strip existing leading whitespace.
		width, i := 0, 0
		for i < len(line) {
			if line[i] == ' ' {
				width++
				i++
			} else if line[i] == '\t' {
				width += ts - width%ts
				i++
			} else {
				break
			}
		}
		newWidth := width + dir*sw
		if newWidth < 0 {
			newWidth = 0
		}
		if newWidth == width {
			continue // a left shift of an unindented line changes nothing
		}
		indent := makeIndent(newWidth, ts)
		if ln == cur.Line {
			newLen := len(indent) + len(line) - i
			cur.Col = min(cur.Col, newLen-1) // vs_line
			if newIdx := len(indent); newIdx > i {
				cur.Col += newIdx - i
			} else if cur.Col >= i-newIdx {
				cur.Col -= i - newIdx
			}
		}
		s.setLine(ln, append(indent, line[i:]...))
	}
	if !curset {
		cur = Pos{Line: l2, Col: s.nviNonblank(l2)}
	}
	// vi/v_ex.c v_ex_done: the column must exist.
	cur.Col = max(0, min(cur.Col, s.lineLen(cur.Line)-1))
	s.cursor = cur
	s.rptCount(rptShifted, min(l2, s.store.Lines())-l1+1) // nvi ex/ex_shift.c
	e.endChange()
}

// makeIndent builds leading whitespace of the given display width using tabs to
// the tabstop then spaces, matching vi's default (no expandtab) indentation.
func makeIndent(width, tabstop int) []rune {
	tabs := width / tabstop
	spaces := width % tabstop
	out := make([]rune, 0, tabs+spaces)
	for i := 0; i < tabs; i++ {
		out = append(out, '\t')
	}
	for i := 0; i < spaces; i++ {
		out = append(out, ' ')
	}
	return out
}

func (e *Engine) exLineNumber(c *exCmd) error {
	if !c.takeFlags(c.arg) {
		return fmt.Errorf("Usage: [line] = [flags]")
	}
	n := c.addr2
	if c.addrCount == 0 {
		n = e.scr.store.Lines() // the last line; 0 in an empty file (nvi ex_equal)
	}
	// nvi ex_equal emits the number as ex output (ex_printf), not a status
	// message, so := still prints in batch mode where messages are silenced.
	e.printLine(strconv.FormatInt(n, 10))
	return nil
}

// checkWriteAddrs verifies the addresses given to the write commands (w, wn,
// wq, xit; nvi E_ADDR2_ALL|E_ADDR_ZERODEF) the way nvi's ex parser does before
// any of them runs (ex/ex.c:1243-1285 addr_verify, ex_badaddr): an explicit
// address of 0, or one past the end of the file, is an error. Only the
// default range may be the zero line of an empty file.
func (e *Engine) checkWriteAddrs(c *exCmd) error {
	if c.addrCount == 0 {
		return nil
	}
	n := e.scr.store.Lines()
	check := func(a int64) error {
		switch {
		case a == 0:
			name := "write"
			if c.def != nil {
				name = c.def.full
			}
			return fmt.Errorf("The %s command doesn't permit an address of 0", name)
		case a > n && n == 0:
			return fmt.Errorf("Illegal address: the file is empty")
		case a > n:
			return fmt.Errorf("Illegal address: only %d lines in the file", n)
		}
		return nil
	}
	if c.addrCount == 2 {
		if err := check(c.addr2); err != nil {
			return err
		}
	}
	return check(c.addr1)
}

// moreFilesCheck is nvi's ex_ncheck (ex/ex_util.c:96-117), run by :q, :wq, :x
// and ZZ: an unforced quit with files left in the argument list is refused
// with "N more files to edit". Historic practice: a quit issued as the very
// next command after that refusal (two quits in succession, ZZ counting as a
// quit) does not check again.
func (e *Engine) moreFilesCheck(force bool) error {
	s := e.scr
	left := len(s.argv) - s.argIdx - 1
	if force || left <= 0 || (s.qArmed && s.ccnt == s.qCcnt+1) {
		return nil
	}
	s.qCcnt, s.qArmed = s.ccnt, true
	return fmt.Errorf("%d more files to edit", left)
}

// keepWriteMsg keeps the message of a write that a command goes on from --
// :wn, :wq, or a switch that wrote the file for autowrite -- so that what the
// command shows next does not replace it. In vi both are shown, on one line
// if they fit ("c.txt: 2 lines, 9 characters; No more files to edit"), else on
// two that wait for a key (vi/vs_msg.c vs_msg); in ex it is printed now.
func (e *Engine) keepWriteMsg() {
	s := e.scr
	switch {
	case s.msg == "":
	case e.startup:
		e.flushStartupMsg()
	case s.mode == ModeExText:
		if !e.exSilent {
			e.exEchoMsg(s.msg, s.msgKind)
		}
		s.msg, s.msgKind = "", MsgNone
	default:
		e.queueMsg()
	}
}

// withWriteMsg reports err after the write message a command just produced.
func (e *Engine) withWriteMsg(err error) error {
	e.keepWriteMsg()
	return err
}

// writeUsage is the usage of :write (nvi ex/ex_cmd.c).
const writeUsage = "[line [,line]] w[rite][!] [ !cmd | [>>] [file]]"

func (e *Engine) exWrite(c *exCmd) error {
	if err := e.checkWriteAddrs(c); err != nil {
		return err
	}
	arg := trimExBlanks(c.arg)
	// :[range]w !cmd pipes the addressed lines (default the whole file) to a
	// shell command's standard input; the buffer is not written or modified.
	// Only :write has this form (nvi exwr: cmd == WRITE); for :wq, :wn and :x
	// a leading '!' is part of a file name.
	if strings.HasPrefix(arg, "!") && (c.def == nil || c.def.full == "write") {
		if e.scr.opts.Bool("secure") {
			return errors.New(secureWriteMsg) // ex_write.c, before the command is read
		}
		cmd := trimExBlanks(arg[1:])
		if cmd == "" {
			return fmt.Errorf("Usage: %s", writeUsage) // ex_write.c: the command's usage
		}
		return e.writeToCommand(c, cmd)
	}
	// :[range]w >> file appends the addressed lines to file (nvi LF_APPEND).
	// Detect and strip the ">>" before file-name expansion.
	appendMode := false
	if strings.HasPrefix(arg, ">>") {
		appendMode = true
		arg = trimExBlanks(arg[2:])
	}
	if arg != "" {
		// Expand %/#/glob characters in the target name (nvi ex_write.c calls
		// argv_exp2). :w takes one file, so several matches is an error.
		names, err := e.expandFileArgs(arg)
		if err != nil {
			return err
		}
		if len(names) > 1 {
			return fmt.Errorf("%s: expanded into too many file names", arg)
		}
		if len(names) == 1 {
			arg = names[0]
		}
		// nvi set_alt_name rule 1: :w file sets the alternate name to the target.
		e.noteAltName(arg)
	}
	named := arg != ""
	if !c.force {
		if err := e.writeGuards(arg, appendMode, c.overrideHint()); err != nil {
			return err
		}
	}
	// An appended write, or a write of a partial line range, writes only the
	// addressed lines and never clears the modified flag or touches recovery/lock
	// state (it is not a full save of the buffer to its own file). The plain
	// whole-file :w goes through Save, which keeps that bookkeeping.
	l1, l2 := int64(1), e.scr.lineCount()
	if c.addrCount > 0 {
		l1, l2 = c.addr1, c.addr2
	}
	// nvi partial-file guard (common/exf.c:814-823): unless forced, appending,
	// or `writeany` is set, a range that is not the whole file (FS_ALL,
	// ex/ex_write.c:189) is not written over the buffer's own existing file.
	partial := l1 > 1 || l2 < e.scr.store.Lines()
	if partial && !c.force && !appendMode && !e.scr.opts.Bool("writeany") &&
		(arg == "" || e.samePath(arg, e.scr.name)) && e.scr.name != "" {
		if _, err := os.Stat(e.resolvePath(e.scr.name)); err == nil {
			return fmt.Errorf("Partial file, not written%s", c.overrideHint())
		}
	}
	if appendMode || l1 != 1 || l2 != e.scr.lineCount() {
		target := arg
		if target == "" {
			target = e.scr.name
		}
		if target == "" {
			return fmt.Errorf("No current filename")
		}
		// The buffer's own file (nvi noname): an unforced write that does
		// not append is refused when the file changed on disk since it was
		// read or written (common/exf.c file_write), and the file's new
		// status is kept after the write, even a failed one.
		noname := arg == "" || e.samePath(arg, e.scr.name)
		if noname && !c.force && !appendMode {
			if err := e.checkNewer(e.scr.exf, e.resolvePath(target), target, c.overrideHint()); err != nil {
				return err
			}
		}
		if err := dirWriteErr(e.resolvePath(target), target); err != nil {
			e.scr.writeFailed = target
			return err
		}
		_, statErr := os.Stat(e.resolvePath(target))
		wasNew := os.IsNotExist(statErr)
		// nvi's file_write backs up every write it makes, appended or
		// partial, to any name (common/exf.c file_backup), as save does
		// for the whole file: a failed backup stops an unforced write.
		if err := e.makeBackup(e.resolvePath(target), target); err != nil {
			if !c.force {
				return err
			}
			e.msgErrQueued(err.Error())
		}
		noeol := e.noEOLWrite(l2, appendMode)
		n, b, _, err := e.writeLines(writeReq{
			path: e.resolvePath(target), shown: target, l1: l1, l2: l2,
			append: appendMode, force: c.force, own: noname && e.scr.name != "",
			noeol: noeol, hint: c.overrideHint(),
		})
		if noname {
			e.scr.disk = stampPath(e.resolvePath(target))
		}
		if err != nil {
			return e.writeErr(target, err)
		}
		// nvi (common/exf.c): "<name>: appended: N lines, M characters" for an
		// append, otherwise "<name>: N lines, M characters"; a file that did
		// not exist is a "new file:", appended to or not.
		e.scr.msg, e.scr.msgKind = e.writeMsg(target, wasNew, appendMode, noeol, n, b), MsgInfo
		return nil
	}
	// Save resolves the name against the current directory at write time; pass it
	// through as given so the buffer's name stays relative (nvi FR_NAME).
	if err := e.save(arg, c.force, c.overrideHint()); err != nil {
		return err
	}
	// Writing a temporary buffer (govi -g, no file) to a real, named file makes
	// it an ordinary buffer that is no longer discarded on exit.
	if named && e.scr.tempFile {
		e.scr.name = arg
		e.scr.tempFile = false
		e.scr.modified = false
		e.scr.nameChanged = false
	}
	return nil
}

// writeGuards is the refusal of an unforced write to arg ("" is the buffer's
// own file); hint ends it.
func (e *Engine) writeGuards(arg string, appendMode bool, hint string) error {
	own := arg == "" || e.samePath(arg, e.scr.name)
	// nvi readonly guard (common/exf.c file_write): writing the buffer's own file
	// is refused when `readonly` is set (set by the user, or by the lock option
	// when another process holds the file), unless forced. Writing to a different
	// name is allowed -- readonly is a property of the edit session's file.
	if own && e.scr.opts.Bool("readonly") {
		return fmt.Errorf("Read-only file, not written%s", hint)
	}
	// nvi overwrite guard (common/exf.c file_write): refuse to clobber an
	// existing file that is not the buffer's own file (or whose name was changed
	// via :f) unless the write is forced (:w!) or the `writeany` option is set.
	// Without this, :w other-existing-file silently overwrites it (data loss).
	// Appending (>>) does not clobber, so nvi skips this check for it.
	if !appendMode && !e.scr.opts.Bool("writeany") {
		target := arg
		if target == "" {
			target = e.scr.name
		}
		if target != "" && (!own || e.scr.nameChanged) {
			if _, err := os.Stat(e.resolvePath(target)); err == nil {
				return fmt.Errorf("%s exists, not written%s", target, hint)
			}
		}
	}
	return nil
}

// SetTemporary marks the active buffer as backed by a throwaway temp file, so
// quitting warns (and discards) like nvi instead of silently writing it. Set by
// the GUI host for `govi -g` with no file (see GoviSetTemporary).
//
// nvi's temporary file is a new file (FR_NEWFILE); the status line shown on
// entry clears that, but a batch script shows none.
func (e *Engine) SetTemporary() {
	e.scr.tempFile = true
	e.scr.newFile = e.batch
}

// IsTemporary reports whether the active buffer is a throwaway temp file, so the
// GUI host can warn that closing discards it (it has no real file name).
func (e *Engine) IsTemporary() bool { return e.scr.tempFile }

// WriteFailed reports whether the last write of the active buffer failed
// and no write of the whole buffer has succeeded since (D523): the file it
// went to may have lost its text, so a host that warns before closing a
// modified buffer warns for this one too.
func (e *Engine) WriteFailed() bool { return e.scr.writeFailed != "" }

// TempDiscardPending reports whether an unforced exit would discard a temporary
// buffer that holds content. Unlike a modified check, this stays true after a
// plain :w -- writing only updates the throwaway temp, which is still discarded
// on exit -- matching nvi (which warns after a write too). False for an empty
// temp buffer (nothing to lose) and for non-temp buffers.
func (e *Engine) TempDiscardPending() bool { return tempPending(e.scr) }

// tempPending is TempDiscardPending for the screen s.
func tempPending(s *screen) bool {
	if !s.tempFile {
		return false
	}
	return s.store.Lines() > 1 || len(s.lineRunes(1)) > 0
}

// errNoCloseFile is CloseCheckSave with no file to write.
var errNoCloseFile = errors.New("No file to write")

// tempExitWarning returns nvi's warning when an unforced exit would discard a
// temporary buffer's content. The temp file is removed when its window closes,
// so writing it is pointless: the user must :w a real file, or :q!/ZQ to discard.
// Going to another file loses it as well (D613). There is no warning while
// another screen shows the buffer (nvi file_m3: ep->refcnt).
func (e *Engine) tempExitWarning(force bool) error {
	if !force && e.TempDiscardPending() && !e.exfShared(e.scr) {
		return fmt.Errorf("File is a temporary; exit will discard modifications")
	}
	return nil
}

// SaveAs renames the buffer to path and writes it there, like :f path followed
// by :w. A temp buffer becomes an ordinary file at the new path; the throwaway
// vi.XXXXXX on disk is left for the host to remove when the tab closes.
func (e *Engine) SaveAs(path string) error {
	e.endPaused()
	path = trimExBlanks(path)
	if path == "" {
		return fmt.Errorf("No filename")
	}
	old := e.scr.name
	if old != "" && old != path {
		e.scr.altFile = old
		e.scr.nameChanged = true
	}
	e.scr.name = path // as given; Save resolves it at write time
	e.fe.SetTitle(filepath.Base(path))
	// The host's save panel has asked before replacing an existing file,
	// so the "modified more recently" test is not made: the write is forced.
	if err := e.save(path, true, ""); err != nil {
		return err
	}
	if e.scr.tempFile {
		e.scr.tempFile = false
		e.scr.modified = false
		e.scr.nameChanged = false
	}
	return nil
}

// Save writes the buffer to path (or the current file when path is empty).
// An untitled buffer adopts path as its name on the first successful save.
// It is :w, with what :w refuses (writeGuards): a read-only file, a file
// that exists under a name :f gave the buffer, and a file that changed on
// disk since it was read or written.
func (e *Engine) Save(path string) error {
	e.endPaused()
	if err := e.writeGuards(trimExBlanks(path), false, overrideHintText); err != nil {
		return err
	}
	return e.save(path, false, overrideHintText)
}

// save is Save. force is nvi's FS_FORCE (:w!), which skips the "file modified
// more recently than this copy" test; hint ends that refusal (see checkNewer).
func (e *Engine) save(path string, force bool, hint string) error {
	// `given` is the name as typed, or the buffer's current as-given name. It is
	// resolved against the current directory only here, at write time, so a :cd
	// between editing and :w sends the file to the new directory (nvi behavior).
	given := trimExBlanks(path)
	if given == "" {
		given = e.scr.name
	}
	if given == "" {
		return fmt.Errorf("No current filename")
	}
	target := e.resolvePath(given)
	// Writing the buffer's own file (nvi noname): see checkNewer.
	noname := e.scr.name != "" && e.samePath(given, e.scr.name)
	if noname && !force {
		if err := e.checkNewer(e.scr.exf, target, given, hint); err != nil {
			return err
		}
	}
	if err := dirWriteErr(target, given); err != nil {
		e.scr.writeFailed = given
		return err
	}
	// Whether the file exists yet controls nvi's "new file:" message prefix.
	_, statErr := os.Stat(target)
	wasNew := os.IsNotExist(statErr)
	// Back up the file's current contents first when the backup option is set
	// (nvi file_backup), before the write replaces it. A failed backup stops
	// the write unless it is forced (nvi file_write: FS_FORCE); a forced
	// write reports the failure and goes on.
	if err := e.makeBackup(target, given); err != nil {
		if !force {
			return err
		}
		e.msgErrQueued(err.Error())
	}
	// The text goes into the file itself, after a safety copy (writeLines,
	// D522). A forced write replaces a file that has no write permission
	// (D110, decided 2026-12-07; nvi fails with "Permission denied" there),
	// keeping its mode. The unforced writes were already refused by the
	// readonly guard, which setOpenReadonly sets for such a file at open.
	noeol := e.noEOLWrite(e.scr.store.Lines(), false)
	n, b, replaced, err := e.writeLines(writeReq{
		path: target, shown: given, l1: 1, l2: e.scr.store.Lines(),
		force: force, own: noname, noeol: noeol, hint: hint,
	})
	// nvi keeps the file's new status after a write of its own file, even a
	// failed one, "so the user can clean up the disk and rewrite without
	// having to force it" (common/exf.c file_write).
	if noname {
		e.scr.disk = stampPath(target)
	}
	if err != nil {
		// The buffer stays modified and its recovery file is kept.
		return e.writeErr(given, err)
	}
	// The whole buffer is written: no failed write stands (D523), and the
	// safety copies kept from failed writes to this file are not needed.
	e.scr.writeFailed = ""
	e.scr.exf.dropKeptCopies(target)
	if e.scr.name == "" {
		e.scr.name = given
	}
	// A write of the whole buffer clears the modified flag even when it went
	// to another file name, as nvi's file_write does for FS_ALL without
	// FS_APPEND (common/exf.c:960): after `:w copy`, `:q` and `:n` are allowed
	// (D258, decided 2026-12-07: follow nvi). Recovery and lock state still
	// belong to the buffer's own file only.
	e.scr.modified = false
	if e.samePath(given, e.scr.name) {
		e.scr.nameChanged = false
		if e.scr.opts.Bool("fixeol") {
			e.scr.log.NoEOL = false // the file has it now
		}
		e.scr.exf.removeRecovery() // saved: no recovery needed
		// A write in place keeps the inode the lock is held on. The D110
		// rename replaced it with a new one; re-take the lock there so the
		// session keeps it across saves.
		if replaced {
			e.scr.exf.relockAfterWrite(target)
		}
	}
	// nvi write message (common/exf.c): "<name>: [new file: ]N lines, M
	// characters" -- no quotes, and the count is bytes but labeled "characters"
	// (historic). Matches the file-open status wording.
	e.scr.msg, e.scr.msgKind = e.writeMsg(given, wasNew, false, noeol, n, b), MsgInfo
	return nil
}

// writeErr is the error of a write of the file name that failed: the
// refusal of a write whose safety copy could not be made, as it is;
// anything else is a failed write, which the commands that leave the buffer
// then refuse to pass over without ! (D523), reported as nvi reports it
// (writeFailErr).
func (e *Engine) writeErr(name string, err error) error {
	var cr *copyRefusedError
	if errors.As(err, &cr) {
		return err
	}
	e.scr.writeFailed = name
	if m := e.notDirMsg(name, err); m != "" {
		return errors.New("Error: " + m)
	}
	return writeFailErr(name, err)
}

// writeMsg is nvi's message for a write (common/exf.c file_write): the
// file's name as given, after expansion (not resolved against the current
// directory), "new file:" when the file did not exist, else "appended:" for
// an append. When the message would fill the row, the name loses leading
// path components, shown as "...", up to a '/' that makes it fit. noeol says the
// text was written without a final newline (D599).
func (e *Engine) writeMsg(name string, isNew, appended, noeol bool, n, b int64) string {
	var msg string
	switch {
	case isNew:
		msg = fmt.Sprintf("%s: new file: %d lines, %d characters", name, n, b)
	case appended:
		msg = fmt.Sprintf("%s: appended: %d lines, %d characters", name, n, b)
	default:
		msg = fmt.Sprintf("%s: %d lines, %d characters", name, n, b)
	}
	if noeol {
		msg += " [noeol]"
	}
	r := []rune(msg)
	cols := e.scr.cols
	if cols <= 0 {
		// No screen yet (a -c command, a startup file): the width the
		// terminal had at startup, as nvi's sp->cols (D344).
		cols = e.startCols
	}
	if cols <= 0 || len(r) < cols {
		return msg
	}
	nameLen := len([]rune(name))
	for i := 0; i < nameLen; i++ {
		if r[i] == '/' && len(r)-i < cols-3 {
			return "..." + string(r[i:])
		}
	}
	return msg
}

// dirWriteErr is nvi's failure to open a directory for writing (common/exf.c
// file_write: open(2) fails with EISDIR, reported as M_SYSERR): "Error: d: Is a
// directory". govi's write would otherwise fail at the rename with a message
// naming its temp file.
func dirWriteErr(resolved, shown string) error {
	if fi, err := os.Stat(resolved); err == nil && fi.IsDir() {
		return fmt.Errorf("Error: %s: Is a directory", shown)
	}
	return nil
}

// samePath reports whether two buffer names refer to the same file once each is
// resolved against the editor's current directory. Names are kept as given
// (nvi FR_NAME), so a plain string compare is not enough.
func (e *Engine) samePath(a, b string) bool {
	if a == b {
		return true
	}
	return e.resolvePath(a) == e.resolvePath(b)
}

func (e *Engine) exWriteQuit(c *exCmd) error {
	// Addresses are verified before the command runs (nvi ex parser).
	if err := e.checkWriteAddrs(c); err != nil {
		return err
	}
	// :wq in a comedit window just closes it; the history buffer has no
	// backing file to write (see exQuit).
	if e.scr.comedit {
		e.ceditClose()
		return nil
	}
	if err := e.exWrite(c); err != nil {
		return err
	}
	// With no name a temporary buffer went to its throwaway file: nvi writes
	// it and then warns (file_m3). ":wq file" adopts a real name.
	if trimExBlanks(c.arg) == "" {
		if err := e.tempExitWarning(c.force); err != nil {
			return e.withWriteMsg(err)
		}
	}
	// nvi ex_wq (ex/ex_write.c:73): files left in the argument list stop the
	// quit, after the write.
	if err := e.moreFilesCheck(c.force); err != nil {
		return e.withWriteMsg(err)
	}
	e.finishQuit()
	e.noteExit() // nvi ex_wq sets SC_EXIT after the write
	return nil
}

// exWriteNext implements :wn[ext] -- write the current file, then edit the next
// file in the argument list. nvi ex_wn (ex/ex_write.c:42-53) writes first and
// only then (in ex_next) finds there is no next file, so on the last file the
// write still happens.
func (e *Engine) exWriteNext(c *exCmd) error {
	if err := e.exWrite(c); err != nil {
		return err
	}
	// The write's message is shown whatever follows it: a refusal, a second
	// write (autowrite), or the next file's status line (nvi: the write
	// message, then vs_resolve's status line).
	e.keepWriteMsg()
	if trimExBlanks(c.arg) == "" {
		if err := e.tempExitWarning(c.force); err != nil {
			return err // file_m3
		}
	}
	if e.scr.argIdx+1 >= len(e.scr.argv) {
		return fmt.Errorf("No more files to edit")
	}
	// ex_next then runs nvi's modification check (file_m1, ex/ex_args.c:75).
	// Only a complete write clears the modified flag (common/exf.c
	// file_write: FS_ALL && !FS_APPEND, to any file name; see Save), so after
	// :wn >> file or a partial range such as :1,2wn file the buffer is still
	// modified and the switch is refused unless forced (or autowrite writes
	// it, or another screen shares the buffer).
	if err := e.checkModified(c.force, "File modified since last complete write; write or use ! to override"); err != nil {
		return err
	}
	e.scr.argIdx++
	if err := e.Open(e.scr.argv[e.scr.argIdx]); err != nil {
		return err
	}
	e.noteFileScreen()
	return nil
}

// exUndo implements :u[ndo] -- undo the last change. Like nvi's ex_undo, this
// shares the undo/redo direction toggle with the vi-mode 'u' command (ep->lundo),
// so alternating :undo commands alternate undo and redo.
func (e *Engine) exUndo(c *exCmd) error {
	// "Historic undo always set the previous context mark" (nvi
	// ex/ex_undo.c); the undo then moves it with the lines (D592).
	e.setPrevContext(e.scr.cursor, e.scr.cursor, absAlways)
	ok, redo := e.vi.undoStep(e, false, false)
	if ok {
		return nil
	}
	// nvi log_backward / log_forward: an M_BERR message, which fails the
	// command (so a :g stops) but in vi only rings the bell unless verbose
	// is set (common/msg.c).
	msg := "No changes to undo"
	if redo {
		msg = "No changes to re-do"
	}
	return e.berr(msg)
}

// exAt implements :@ buffer / :* buffer -- execute the named buffer's contents
// as EX commands (nvi ex_at.c). With no buffer, or @@/@*, reuse the last executed
// buffer (the SC_AT_SET / at_lbuf state shared with vi-mode @). Unlike vi-mode @,
// the buffer's lines run as ex commands, not as vi keys.
func (e *Engine) exAt(c *exCmd) error {
	// The argument is nvi's "b" syntax: any non-digit names the buffer, and
	// nothing may follow it (":@a x" and ":@1" are usage errors).
	takeExBuffer(c, false)
	if c.arg != "" {
		return fmt.Errorf("Usage: %s [buffer]", c.def.full)
	}
	b := c.buffer
	if b == 0 || b == '@' || b == '*' {
		if e.scr.lastAtBuf == 0 {
			return fmt.Errorf("No previous buffer to execute")
		}
		b = e.scr.lastAtBuf
	}
	// nvi records the buffer before it looks at it, so after ":@b" of an
	// empty b, ":@@" reports b again (ex/ex_at.c).
	e.scr.lastAtBuf = b
	txt := e.scr.regs.Get(b)
	if txt.Empty() {
		return fmt.Errorf("Buffer %s is empty", keyDisplay(b))
	}
	// With addresses the buffer runs once for each line of the range, with
	// that line current (nvi ex_at AGV_AT and the range loop in ex_cmd).
	l1, l2 := e.scr.cursor.Line, e.scr.cursor.Line
	if c.addrCount > 0 {
		l1, l2 = c.addr1, c.addr2
	}
	return e.atRun(c.addrCount > 0, txt.Lines, l1, l2, 0)
}

// atRun runs the buffer's lines as :@ does, from line j of the buffer for
// line lno of the range on. A line that waits for :s///c answers stops the
// run, which goes on when the session is over.
func (e *Engine) atRun(addressed bool, lines []buffer.Image, lno, l2 int64, j int) error {
	// A buffer that runs itself would nest until the Go stack overflowed; vi's
	// @ has the same limit (D279).
	if e.exAtDepth >= maxAtDepth {
		return withDiscard(errors.New("@ buffers nested too deeply; execution stopped"))
	}
	e.exAtDepth++
	defer func() { e.exAtDepth-- }()
	// An addressed :@ is on nvi's command queue as AGV_AT. A file or screen
	// change while it runs fails the same way a :g/:v does.
	if addressed {
		e.atRangeDepth++
		defer func() { e.atRangeDepth-- }()
	}
	ran := false
	for ; lno <= l2 && !e.quit; lno, j = lno+1, 0 {
		if addressed && j == 0 {
			if lno > e.scr.store.Lines() {
				break
			}
			e.scr.cursor.Line = lno
		}
		for ; j < len(lines); j++ {
			if e.Interrupted() {
				return withDiscard(errInterrupted)
			}
			if ran {
				// The last line's message, as after a '|'.
				if err := e.keepBarMsg(); err != nil {
					return err
				}
			}
			ran = true
			err := e.exExecute(string(lines[j].Unpack()))
			if sc := e.scr.subConfirm; sc != nil {
				nl, nj := lno, j+1
				sc.then = append(sc.then, func(err error) error {
					if err != nil {
						return withDiscard(err)
					}
					if err := e.keepBarMsg(); err != nil {
						return err
					}
					return e.atRun(addressed, lines, nl, l2, nj)
				})
				return nil
			}
			if err != nil {
				// nvi runs the buffer from the command queue (ex_at), so
				// a failure discards it (ex_cmd: at_found).
				return withDiscard(err)
			}
			if e.quit {
				break
			}
		}
	}
	return nil
}

// exXit implements :x and ZZ -- write only if the buffer was modified, then quit.
func (e *Engine) exXit(c *exCmd) error {
	// Addresses and the optional single file name are checked when nvi parses
	// the command (syntax "!f1o", ex/ex_cmd.c:442-445), whether or not the
	// buffer is modified.
	if err := e.checkWriteAddrs(c); err != nil {
		return err
	}
	if arg := trimExBlanks(c.arg); arg != "" {
		names, err := e.expandFileArgs(arg)
		if err != nil {
			return err
		}
		if len(names) > 1 {
			return fmt.Errorf("Usage: [line [,line]] x[it][!] [file]")
		}
	}
	// :x/ZZ in a comedit window just closes it; the history buffer has no
	// backing file to write (see exQuit).
	if e.scr.comedit {
		e.ceditClose()
		return nil
	}
	// After a failed write (D523) the buffer is written again, as a
	// modified one is: if that fails too, the quit is refused.
	if e.scr.mustWrite() {
		if err := e.exWrite(c); err != nil {
			return err
		}
	}
	if trimExBlanks(c.arg) == "" {
		if err := e.tempExitWarning(c.force); err != nil {
			return e.withWriteMsg(err)
		}
	}
	// nvi ex_xit / v_zexit (ex/ex_write.c:114, vi/v_zexit.c:47): files left in
	// the argument list stop the quit, after any write.
	if err := e.moreFilesCheck(c.force); err != nil {
		return e.withWriteMsg(err)
	}
	e.finishQuit()
	e.noteExit() // nvi ex_xit sets SC_EXIT after the write
	return nil
}

func (e *Engine) exQuit(c *exCmd) error {
	// :quit takes no address (nvi ex/ex.c:926-928: a command without address
	// flags given one is a usage error).
	if c.addrCount > 0 {
		return fmt.Errorf("Usage: q[uit][!]")
	}
	// A colon command-line edit window closes silently, without the modified
	// warning: in nvi the ccl screen holds a permanent extra reference to the
	// history file, so its quit is never the last reference and file_m2 stays
	// quiet. The shared history buffer (and any edits) survives.
	if e.scr.comedit {
		e.ceditClose()
		return nil
	}
	if err := e.tempExitWarning(c.force); err != nil {
		return err
	}
	// nvi file_m2: a modified file is no reason to refuse while another
	// screen still shows it -- the changes stay reachable there.
	// A failed write refuses too (D523).
	if e.scr.mustWrite() && !c.force && !e.exfShared(e.scr) {
		return e.scr.leaveErr("No write since last change (use ! to override)")
	}
	// nvi ex_quit (ex/ex_quit.c:39): file_m2 || ex_ncheck.
	if err := e.moreFilesCheck(c.force); err != nil {
		return err
	}
	e.finishQuit() // close just this screen if others remain, else exit
	e.noteExit()   // nvi ex_quit sets SC_EXIT / SC_EXIT_FORCE
	return nil
}

// exRead implements :r (nvi ex/ex_read.c ex_read): ":r !cmd" (the '!' may
// follow the r directly, as in ":r!cmd") reads a command's output, ":r file"
// reads a file, and a bare ":r" reads the current file again.
func (e *Engine) exRead(c *exCmd) error {
	arg := trimExBlanks(c.arg)
	// :[line]r !cmd inserts a shell command's output instead of a file.
	var data []buffer.Image
	// readMsg is nvi's ex_readfp message for a file read: "name: N lines,
	// M characters" (the count of bytes, newlines left out; "lines" even for
	// one).
	readMsg := ""
	readFile := func(name string) error {
		lines, chars, err := e.readFileLinesN(e.resolvePath(name))
		if errors.Is(err, errInterrupted) {
			return err
		}
		if err != nil {
			return fileSysErr(name, err) // ex_read.c: msgq_str M_SYSERR
		}
		data = lines
		readMsg = fmt.Sprintf("%s: %d lines, %d characters", name, len(lines), chars)
		return nil
	}
	filter := strings.HasPrefix(arg, "!")
	var filterFailed error
	switch {
	case filter:
		if e.scr.opts.Bool("secure") {
			return errors.New(secureReadMsg) // ex_read.c, before the command is read
		}
		cmd := trimExBlanks(arg[1:])
		if cmd == "" {
			return fmt.Errorf("Usage: [line] r[ead] [!cmd | [file]]")
		}
		lines, failed, err := e.readFromCommand(cmd)
		if err != nil {
			return err
		}
		data = lines
		// A failed utility's output is still read in, but the command
		// then fails (below).
		filterFailed = failed
		if failed == nil {
			c.autoprint = true // the filter form sets E_AUTOPRINT (ex_read.c)
		}
	case arg == "":
		// No argument: read the current file (nvi R_ARG, sp->frp->name),
		// without touching the alternate name. An unnamed buffer has no
		// file: nvi reads its empty temporary file, so nothing is read.
		if name := e.scr.name; name != "" {
			if err := readFile(name); err != nil {
				return err
			}
		}
	default:
		// Expand %/#/glob characters in the source name (nvi ex_read.c calls
		// argv_exp2). :r reads one file, so several matches is an error.
		names, err := e.expandFileArgs(arg)
		if err != nil {
			return err
		}
		if len(names) > 1 {
			return fmt.Errorf("%s: expanded into too many file names", arg)
		}
		if len(names) == 1 {
			arg = names[0]
		}
		// nvi set_alt_name rule 1: :r file sets the alternate name to the source.
		e.noteAltName(arg)
		if err := readFile(arg); err != nil {
			return err
		}
	}
	s := e.scr
	at := c.addr2
	if c.addrCount == 0 {
		at = s.cursor.Line
		if s.store.Lines() == 0 {
			at = 0 // an empty file's default address is 0 (E_ADDR_ZERODEF)
		}
	}
	e.beginChange()
	s.appendLines(at, data)
	if filter {
		s.rptCount(rptAdded, int64(len(data))) // nvi ex/ex_filter.c
	}
	e.endChange()
	if filterFailed != nil {
		// ex_read.c returns 1 when ex_filter does, before it moves the
		// cursor, and a script stops there (D301).
		s.clampCursor()
		return filterFailed
	}
	// The new current line (ex_read.c, ex_filter.c FILTER_READ). ex: the
	// last line read. vi: the first line read for a file, but the last line
	// read for a filter (ex_filter.c FILTER_READ: "Historically, this behaves
	// differently from :r file"; POSIX says the first line, but the user
	// decided on 2026-12-07 to follow nvi, D129). Either way it is the
	// address when nothing was read. A file read keeps the column (clamped);
	// a filter read in vi goes to the first nonblank (ex_read.c R_FILTER).
	n := int64(len(data))
	lno := at
	switch {
	case s.mode == ModeExText || filter:
		lno = at + n
	case n > 0:
		lno = at + 1
	}
	s.cursor.Line = clampLine(s, lno)
	if filter && s.mode != ModeExText {
		s.cursor.Col = s.nviNonblank(s.cursor.Line)
	}
	s.clampCursor()
	if readMsg != "" {
		s.msg, s.msgKind = readMsg, MsgInfo
	}
	return nil
}

// exDestAddr parses the destination line of :co, :t and :m: nvi's "l"
// argument (ex/ex.c ex_cmd, ex_line). It is required, it may be 0, and it must
// exist. Only flags may follow it, and only withFlags (the "1" flags of :co
// and :t).
func (e *Engine) exDestAddr(c *exCmd, usage string, withFlags bool) (int64, error) {
	arg := strings.TrimLeft(c.arg, " \t")
	if arg == "" {
		return 0, fmt.Errorf("Usage: %s", usage)
	}
	p := &exParser{e: e, s: []rune(arg), curCol: e.scr.cursor.Col}
	dest, ok := p.parseAddr(e.scr.cursor.Line)
	if p.err != nil {
		return 0, p.err
	}
	if !ok {
		return 0, fmt.Errorf("%s: bad line specification", arg)
	}
	if n := e.scr.store.Lines(); dest > n {
		if n == 0 {
			return 0, fmt.Errorf("Illegal address: the file is empty")
		}
		return 0, fmt.Errorf("Illegal address: only %d lines in the file", n)
	}
	if rest := string(p.s[p.pos:]); withFlags && !c.takeFlags(rest) ||
		!withFlags && trimExBlanks(rest) != "" {
		return 0, fmt.Errorf("Usage: %s", usage)
	}
	return dest, nil
}
