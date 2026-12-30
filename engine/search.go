package engine

import (
	"fmt"
	"strings"
	"unicode"

	"govi/engine/regex"
)

// Search support. vi searches are line-oriented: a pattern is matched within a
// line, scanning forward or backward from the cursor and wrapping around the
// file (the 'wrapscan' behavior). The last pattern and direction are remembered
// for n and N. This corresponds to nvi's common/search.c.

type searchDir int

const (
	searchFwd searchDir = iota
	searchBack
)

// compilePattern compiles p with the engine's current options. An empty pattern
// reuses the last one.
func (e *Engine) compilePattern(p string) (*regex.Regex, error) {
	return e.compilePatternFlags(p, false)
}

// compilePatternFlags is compilePattern; ere compiles a new pattern as an
// ERE whatever the extended option says (nvi SEARCH_EXTEND, used by ^A).
// nvi keeps the compiled RE for reuse, so a saved pattern that ^A compiled
// as an ERE is an ERE again when an empty pattern, n or N reuses it.
func (e *Engine) compilePatternFlags(p string, ere bool) (*regex.Regex, error) {
	if p == "" {
		if e.scr.lastPattern == "" {
			return nil, fmt.Errorf("No previous search pattern")
		}
		p = e.scr.lastPattern
		ere = p == e.scr.lastPatternERE
	}
	// nvi re_conv: a ~ in a pattern stands for the last substitute replacement
	// text, spliced in verbatim before compiling. The expanded pattern is what
	// gets saved, so a later empty pattern reuses the expansion (nvi saves the
	// converted RE the same way). iclower is decided on the pattern as passed
	// in, before the expansion, like nvi.
	exp := expandPatternTilde(p, e.scr.lastSubstRepl, e.scr.opts.Bool("magic"))
	re, err := e.compileRE(exp, p, ere)
	if err != nil {
		return nil, err
	}
	if p != e.scr.lastPattern || !e.scr.searchDirUnset {
		// A new pattern (a search, :s, :g) sets the direction too; a
		// reused one (n, :s//) leaves it as it is.
		e.scr.searchDirUnset = false
	}
	e.scr.lastPattern = exp
	e.scr.lastPatternERE = ""
	if ere {
		e.scr.lastPatternERE = exp
	}
	return re, nil
}

// compileSaved recompiles a saved pattern (the last RE, or the last
// substitute RE) without saving it again or expanding ~ a second time (nvi
// re_compile with no ptrnp: no re_conv).
func (e *Engine) compileSaved(p string) (*regex.Regex, error) {
	return e.compileRE(p, p, p == e.scr.lastPattern && p == e.scr.lastPatternERE)
}

// compileRE compiles p with the engine's current options; icp is the text
// the iclower option looks at for upper-case letters. ere forces an ERE.
func (e *Engine) compileRE(p, icp string, ere bool) (*regex.Regex, error) {
	magic := e.scr.opts.Bool("magic")
	// iclower (nvi re_compile): the search is case-insensitive as long as no
	// upper-case letter appears in the pattern.
	ic := e.scr.opts.Bool("ignorecase")
	if !ic && e.scr.opts.Bool("iclower") && !strings.ContainsFunc(icp, unicode.IsUpper) {
		ic = true
	}
	// The Interrupt hook lets ^C break a match that blows up inside ONE line
	// (pathological nested quantifiers); the per-line poll in the search
	// loops cannot see those.
	re, err := regex.Compile(p, regex.Options{
		Magic:      magic,
		IgnoreCase: ic,
		Extended:   ere || e.scr.opts.Bool("extended"),
		Interrupt:  e.Interrupted,
	})
	if err != nil {
		// nvi re_error: msgq "RE error: %s" with the regerror text, which
		// has no period. (nvi's vi screen adds one to the last message of a
		// colon command, vs_ex_resolve; govi does not do that yet, D192.)
		return nil, fmt.Errorf("RE error: %v", err)
	}
	return re, nil
}

// expandPatternTilde implements nvi re_conv's ~ handling: in magic mode an
// unescaped ~ stands for the last substitute replacement text and \~ is a
// literal tilde; in nomagic the sense flips (~ literal, \~ expands). The
// replacement text is spliced in verbatim -- any regex specials in it take
// effect, as in nvi.
func expandPatternTilde(p, repl string, magic bool) string {
	if !strings.ContainsRune(p, '~') {
		return p
	}
	rs := []rune(p)
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			if rs[i+1] == '~' {
				if magic {
					b.WriteString(`\~`) // literal tilde
				} else {
					b.WriteString(repl)
				}
			} else {
				b.WriteRune(rs[i])
				b.WriteRune(rs[i+1])
			}
			i++
			continue
		}
		if rs[i] == '~' && magic {
			b.WriteString(repl)
			continue
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}

// setSearchDir records the direction of the search being made, nvi's
// SEARCH_SET.
func (s *screen) setSearchDir(dir searchDir) {
	s.lastSearchDir, s.searchDirUnset = dir, false
}

// searchFrom finds the next match of re from the given position in the given
// direction, wrapping around the file. Returns the match position; wrapped
// reports that the match was only found after passing the end (or top) of the
// file, so the caller can show nvi's "Search wrapped" warning.
func (e *Engine) searchFrom(re *regex.Regex, from Pos, dir searchDir) (pos Pos, wrapped, ok bool) {
	s := e.scr
	n := s.lineCount()

	ws := s.opts.Bool("wrapscan")

	if dir == searchFwd {
		// Start just past the cursor on the current line, then following lines,
		// wrapping back to the start if wrapscan is set.
		for i := int64(0); i <= n; i++ {
			if e.Interrupted() {
				return Pos{}, false, false
			}
			lno := from.Line + i
			startCol := 0
			if i == 0 {
				startCol = from.Col + 1
			}
			if lno > n {
				if !ws {
					break
				}
				lno -= n // wrap
				wrapped = true
			}
			line := s.lineView(lno)
			if startCol > 0 && startCol >= len(line) {
				continue // on the last character: the next line (nvi f_search)
			}
			if m, ok := re.MatchAt(line, startCol); ok {
				return Pos{Line: lno, Col: m.Start}, wrapped, true
			}
		}
		return Pos{}, wrapped, false
	}

	// Backward.
	for i := int64(0); i <= n; i++ {
		if e.Interrupted() {
			return Pos{}, false, false
		}
		lno := from.Line - i
		if lno < 1 {
			if !ws {
				break
			}
			for lno < 1 {
				lno += n
			}
			wrapped = true
		}
		line := s.lineView(lno)
		limit := len(line)
		if i == 0 {
			limit = from.Col - 1
		}
		if limit >= 0 {
			if m, ok := re.MatchLast(line, limit); ok {
				// The end of the line is taken only when nothing in the
				// line matches: ?x* finds the last character, ?$ the end
				// (nvi b_search).
				if n := len(line); n > 0 && m.Start == n {
					if m2, ok := re.MatchLast(line, n-1); ok {
						m = m2
					}
				}
				return Pos{Line: lno, Col: m.Start}, wrapped, true
			}
		}
	}
	return Pos{}, wrapped, false
}

// searchFailErr reports why a searchFrom returned no match: an interrupt (the
// user pressed ^C mid-scan) takes precedence over a genuine miss so the user
// sees "Interrupted" rather than a misleading "not found". The miss wording
// follows nvi search_msg: an empty file is called out (S_EMPTY); under
// nowrapscan the scan stopped at the file boundary (S_EOF/S_SOF); under
// wrapscan the whole file was searched (S_NOTFOUND). None echo the pattern.
func (e *Engine) searchFailErr(dir searchDir) error {
	if e.Interrupted() {
		return errInterrupted
	}
	if e.scr.store.Lines() == 0 {
		return fmt.Errorf("File empty; nothing to search")
	}
	if !e.scr.opts.Bool("wrapscan") {
		if dir == searchFwd {
			return fmt.Errorf("Reached end-of-file without finding the pattern")
		}
		return fmt.Errorf("Reached top-of-file without finding the pattern")
	}
	return fmt.Errorf("Pattern not found")
}

// searchEmptyErr is nvi's first test in search_init (common/search.c): in
// an empty file a search fails with S_EMPTY before it looks at the pattern,
// so "/" and "//" with no previous pattern say "File empty" too, and the
// pattern is neither saved nor made the direction for n and N (D380).
func (e *Engine) searchEmptyErr() error {
	if e.scr.store.Lines() == 0 {
		return fmt.Errorf("File empty; nothing to search")
	}
	return nil
}

// noteSearchWrap shows nvi's "Search wrapped" warning (S_WRAP) after a
// successful search that passed the end of the file. nvi withholds it when
// more keys are already queued (SEARCH_WMSG is only set when !KEYS_WAITING)
// so a macro looping over a wrapping search does not flash it repeatedly; it
// is also never shown for a plain ex address search, only the vi commands.
func (e *Engine) noteSearchWrap(wrapped bool) {
	if wrapped && !e.keysWaiting() {
		e.scr.msg, e.scr.msgKind = searchWrappedMsg, MsgError
	}
}

// searchWrappedMsg is the "Search wrapped" notice: shown like an error, but
// the search succeeded.
const searchWrappedMsg = "Search wrapped"

// searchAddr resolves an ex search line-address (/pat/ or ?pat?): it finds the
// line matching pat searching from the line adjacent to cur in dir, wrapping per
// wrapscan, and returns the match position. The current line is excluded at the
// start (it can only re-match after a wrap), matching nvi.
func (e *Engine) searchAddr(pat string, cur int64, dir searchDir) (Pos, error) {
	if err := e.searchEmptyErr(); err != nil {
		return Pos{}, err
	}
	re, err := e.compilePattern(pat)
	if err != nil {
		return Pos{}, err
	}
	e.scr.setSearchDir(dir)
	var from Pos
	if dir == searchFwd {
		from = Pos{Line: cur, Col: len(e.scr.lineView(cur))} // skip the rest of cur
	} else {
		from = Pos{Line: cur, Col: 0} // backward: limit -1 skips cur
	}
	// A plain ex address search never shows the wrap warning (nvi sets
	// SEARCH_WMSG only via E_SEARCH_WMSG, i.e. for the vi search commands).
	pos, _, ok := e.searchFrom(re, from, dir)
	if !ok {
		return Pos{}, e.searchFailErr(dir)
	}
	return pos, nil
}

// startSearch runs a / or ? search for pattern and moves the cursor to the
// match. dir is the search direction.
func (e *Engine) startSearch(pattern string, dir searchDir) error {
	return e.startSearchFlags(pattern, dir, false)
}

// startSearchFlags is startSearch; ere compiles the pattern as an ERE.
func (e *Engine) startSearchFlags(pattern string, dir searchDir, ere bool) error {
	if err := e.searchEmptyErr(); err != nil {
		return err
	}
	re, err := e.compilePatternFlags(pattern, ere)
	if err != nil {
		return err
	}
	e.scr.setSearchDir(dir)
	prev := e.scr.cursor
	pos, wrapped, ok := e.searchFrom(re, e.scr.cursor, dir)
	if !ok {
		return e.searchFailErr(dir)
	}
	e.noteSearchWrap(wrapped)
	e.scr.cursor = pos
	e.scr.clampCursor()
	// startSearch backs ^A (v_searchw), which is V_ABS: always set the mark.
	e.setPrevContext(prev, e.scr.cursor, absAlways)
	return nil
}

// runSearchLine handles a completed / or ? command line. As in nvi
// (vi/v_search.c v_exaddr) the line is an ex address list: the search, any
// line offset, ';' and further addresses, and, for a plain (non-motion)
// search, an optional trailing z command. It then either applies a pending
// operator (d/pat, y/pat) or moves the cursor. line is the text after the
// leading prompt delimiter.
func (e *Engine) runSearchLine(line string, dir searchDir) error {
	m := e.vi
	op := m.searchOp
	m.searchOp = 0
	var target Pos
	var delta bool
	var rest string
	var err error
	if t := e.scr.isrchTarget; t != nil {
		// An incremental search already found it (nvi TERM_SEARCH).
		e.scr.isrchTarget = nil
		target = *t
	} else {
		target, delta, rest, err = e.searchLine(line, dir)
		if err == nil {
			err = e.searchAddrExists(target.Line)
		}
	}
	if err != nil {
		// A wrap notice from a search that succeeded stays in front of the
		// address error ("Search wrapped; ..."), as nvi's message queue shows.
		if e.scr.msg == searchWrappedMsg {
			e.scr.msg, e.scr.msgKind = "", MsgNone
			err = fmt.Errorf("%s; %s", searchWrappedMsg, err.Error())
		}
		return err
	}
	if op == 0 {
		// Anything left must be a z command (nvi v_exaddr).
		zKeys, err := searchZCommand(rest, target.Line)
		if err != nil {
			return err
		}
		prev := e.scr.cursor
		e.scr.cursor = target
		// A line offset makes the search a first-nonblank motion; a z
		// command sets the column itself (nvi: VM_RCM_SETFNB when E_DELTA).
		if delta && zKeys == "" {
			e.scr.cursor.Col = e.scr.nviNonblank(target.Line)
		}
		e.scr.clampCursor()
		// / and ? are V_ABS_C: set the previous context if the line or column moved.
		e.setPrevContext(prev, e.scr.cursor, absCol)
		// j and k keep the column of the match (nvi V_RCM_SET), as after n.
		// The line was finished at the prompt, so finishCommand did not run.
		e.scr.setRCM()
		e.scr.desiredEOL = false
		// nvi pushes the z command (with the line number as its count) as
		// unmapped input that runs after the search.
		msg, kind := e.scr.msg, e.scr.msgKind
		for _, r := range zKeys {
			m.key(e, KeyEvent{Rune: r})
		}
		if e.scr.msg == "" {
			e.scr.msg, e.scr.msgKind = msg, kind // "Search wrapped"
		}
		return nil
	}
	// A motion search ignores anything after its addresses, z included
	// (nvi v_exaddr returns through v_correct before checking for z).
	// A motion search that wrapped around to exactly its starting position
	// fails (nvi v_correct: "Search wrapped to original position"). With a
	// line offset target is still at the match's column, as nvi's m_stop
	// is, not at the first nonblank the cursor would go to, so d/re/+0
	// with the match later on the cursor's line deletes the line (D268).
	if target == m.searchStart {
		e.searchWrapOriginErr()
		m.changed = false
		m.count, m.haveCount = 0, false
		return nil
	}
	// Apply the deferred operator over [searchStart, target]. A search with no
	// offset is an exclusive characterwise motion; a line offset makes it
	// linewise (nvi v_correct: VM_LMODE when isdelta).
	e.scr.cursor = m.searchStart
	if delta {
		target.Col = 0
	}
	// A search target in column 0 of a later line promotes the exclusive span to
	// linewise when the operator started at/before the first non-blank (POSIX vi
	// exclusive-linewise rule), so d/pat deletes whole lines rather than leaving
	// an empty first line.
	mot := motion{to: target, linewise: delta, promote: true, cutReq: true}
	m.operate(e, op, m.searchOpReg, mot)
	// The operator finishes here, after its command keys were taken, so
	// finish the command now: that sets dot to the recorded keys (d/, y?),
	// which '.' replays without prompting. A c/ finishes when its insert
	// ends; a '.' replay finishes in vimode.key.
	if !m.replaying && !m.inserting {
		m.finishCommand(e)
	}
	return nil
}

// searchAddrExists checks the line a vi search resolved to (nvi v_exaddr:
// db_exist, else ex_badaddr with A_ZERO or A_EOF).
func (e *Engine) searchAddrExists(lno int64) error {
	n := e.scr.store.Lines()
	switch {
	case lno >= 1 && lno <= n:
		return nil
	case lno == 0:
		return fmt.Errorf("The search command doesn't permit an address of 0")
	case n == 0:
		return fmt.Errorf("Illegal address: the file is empty")
	}
	return fmt.Errorf("Illegal address: only %d lines in the file", n)
}

// searchZCommand checks what follows a vi search's addresses: nothing, or a
// z command ("z", then digits, then at most one of - . + ^). It returns the
// keys nvi pushes for it: the line number as the count, the command, and a
// default "+" type. Anything else is an error (nvi v_exaddr err1).
func searchZCommand(rest string, lno int64) (string, error) {
	if rest == "" {
		return "", nil
	}
	bad := fmt.Errorf("Characters after search string, line offset and/or z command")
	if rest[0] != 'z' {
		return "", bad
	}
	t := strings.TrimLeft(rest[1:], "0123456789")
	typed := false
	if t != "" && strings.ContainsRune("-.+^", rune(t[0])) {
		t, typed = t[1:], true
	}
	if t != "" {
		return "", bad
	}
	keys := fmt.Sprintf("%d%s", lno, rest)
	if !typed {
		keys += "+"
	}
	return keys, nil
}

// searchLine resolves a vi / or ? command line the way nvi does: as an ex
// address list parsed with E_VISEARCH (ex/ex.c ex_range and ex_line). The
// first address is the search itself; blanks, ';' separators, line offsets
// and further addresses may follow. Parsing stops at the first character
// that is none of these (',' and '%' included), and that text is returned as
// rest. pos is the last address (nvi m_stop: the line, with the column of the
// match or mark it came from), and delta reports a line offset on it (nvi
// E_DELTA). A ';' makes the last address the starting point of what follows;
// unlike nvi, the cursor itself does not move when a later part fails (nvi
// moves it, against its own comment in v_exaddr: see D186).
func (e *Engine) searchLine(line string, dir searchDir) (pos Pos, delta bool, rest string, err error) {
	delim := '/'
	if dir == searchBack {
		delim = '?'
	}
	rs := append([]rune{delim}, []rune(line)...)
	i := 0
	cur := e.scr.cursor // nvi sp->lno, sp->cno as the parse goes
	found, have := false, false
	for i < len(rs) {
		switch rs[i] {
		case ' ', '\t':
			i++
			continue
		case ';':
			if !found {
				pos, have = cur, true // a missing address is the current one
			}
			cur = pos
			found = false
			i++
			continue
		case ',', '%':
			// Vi ex address searches permit neither (nvi ex_range).
		default:
			p, d, n, isAddr, err := e.searchLineAddr(rs, i, cur)
			if err != nil {
				return Pos{}, false, "", err
			}
			if !isAddr {
				break
			}
			if found {
				return Pos{}, false, "", fmt.Errorf("Illegal address combination")
			}
			pos, delta, have, found, i = p, d, true, true, n
			continue
		}
		break
	}
	if !have {
		pos = cur
	}
	return pos, delta, string(rs[i:]), nil
}

// searchLineAddr parses one address of a vi search line at rs[i] (nvi
// ex/ex.c ex_line): a /pat/ or ?pat? search from cur, a line number, $, a
// mark, or ., then any offset. It returns the address, whether it carried an
// offset, the index after it, and whether there was an address at all.
func (e *Engine) searchLineAddr(rs []rune, i int, cur Pos) (pos Pos, delta bool, next int, isAddr bool, err error) {
	s := e.scr
	isDigit := func(j int) bool { return j < len(rs) && rs[j] >= '0' && rs[j] <= '9' }
	// A number, an offset sum or an address too large for an int64 is
	// "Address value overflow" (nvi ex_line: nget_slong, NADD_SLONG,
	// NPFITS; D030).
	number := func() (int64, error) {
		var n int64
		for isDigit(i) {
			var ok bool
			if n, ok = appendDigit(n, int64(rs[i]-'0')); !ok {
				return 0, errAddrOverflow
			}
			i++
		}
		return n, nil
	}
	switch r := rs[i]; {
	case r == '$':
		pos, isAddr = Pos{Line: s.store.Lines()}, true
		i++
	case isDigit(i):
		n, err := number()
		if err != nil {
			return Pos{}, false, 0, false, err
		}
		pos, isAddr = Pos{Line: n}, true
	case r == '\'':
		if i+1 >= len(rs) {
			return Pos{}, false, 0, false, fmt.Errorf("No mark name supplied")
		}
		name := rs[i+1]
		mk, ok := s.marks.Get(name)
		if !ok {
			return Pos{}, false, 0, false, fmt.Errorf("%s", s.noMarkMsg(name))
		}
		pos, isAddr = Pos{Line: mk.Line, Col: mk.Col}, true
		i += 2
	case r == '\\', r == '/', r == '?':
		if r == '\\' {
			if i+1 >= len(rs) || rs[i+1] != '/' && rs[i+1] != '?' {
				return Pos{}, false, 0, false, fmt.Errorf(`\ not followed by / or ?`)
			}
			i++
		}
		p, n, err := e.searchLineSearch(rs, i, cur)
		if err != nil {
			return Pos{}, false, 0, false, err
		}
		pos, isAddr, i = p, true, n
	case r == '.':
		pos, isAddr = cur, true
		// .N is .+N (nvi rewrites the '.' to a '+').
		if !isDigit(i + 1) {
			i++
		} else {
			rs[i] = '+'
		}
	}
	for i < len(rs) && (rs[i] == ' ' || rs[i] == '\t') {
		i++
	}
	// An offset: any run of + - ^ and numbers, blank separated, all added
	// up ("/pat/2 2" is "/pat/+4", "++" is "+2", "^" is "-").
	isSign := func(j int) bool { return j < len(rs) && (rs[j] == '+' || rs[j] == '-' || rs[j] == '^') }
	if isDigit(i) || isSign(i) {
		if !isAddr {
			pos, isAddr = cur, true
		}
		delta = true
		var total int64
		for {
			for i < len(rs) && (rs[i] == ' ' || rs[i] == '\t') {
				i++
			}
			if !isDigit(i) && !isSign(i) {
				break
			}
			if !isDigit(i) && !isDigit(i+1) {
				if rs[i] == '+' {
					total++
				} else {
					total--
				}
				i++
				continue
			}
			neg := false
			switch rs[i] {
			case '-', '^':
				neg = true
				i++
			case '+':
				i++
			}
			n, err := number()
			if err != nil {
				return Pos{}, false, 0, false, err
			}
			if neg {
				n = -n
			}
			var ok bool
			if total, ok = addInt64(total, n); !ok {
				return Pos{}, false, 0, false, errAddrOverflow
			}
		}
		if total < 0 && -total > pos.Line {
			return Pos{}, false, 0, false, fmt.Errorf("Reference to a line number less than 0")
		}
		if _, ok := addInt64(pos.Line, total); !ok {
			return Pos{}, false, 0, false, errAddrOverflow
		}
		pos.Line += total
	}
	return pos, delta, i, isAddr, nil
}

// searchLineSearch runs the search whose delimiter is at rs[i], starting from
// from, and returns the match and the index after the pattern (nvi
// search_init with SEARCH_PARSE, then f_search / b_search). The closing
// delimiter is optional; \ before the delimiter makes it literal; an empty
// pattern ("/" or "//") repeats the last one.
func (e *Engine) searchLineSearch(rs []rune, i int, from Pos) (Pos, int, error) {
	s := e.scr
	delim := rs[i]
	dir := searchFwd
	if delim == '?' {
		dir = searchBack
	}
	i++
	var pat strings.Builder
	if i < len(rs) && rs[i] == delim {
		i++ // "//": the last pattern
	} else {
		for i < len(rs) && rs[i] != delim {
			if rs[i] == '\\' && i+1 < len(rs) && rs[i+1] == delim {
				i++
			}
			pat.WriteRune(rs[i])
			i++
		}
		if i < len(rs) {
			i++ // the closing delimiter
		}
	}
	if err := e.searchEmptyErr(); err != nil {
		return Pos{}, 0, err
	}
	re, err := e.compilePattern(pat.String())
	if err != nil {
		return Pos{}, 0, err
	}
	s.setSearchDir(dir)
	if n := s.store.Lines(); n > 0 && (from.Line < 1 || from.Line > n) {
		// A ';' after an address off the end of the file.
		return Pos{}, 0, e.searchAddrExists(from.Line)
	}
	pos, wrapped, ok := e.searchFrom(re, from, dir)
	if !ok {
		return Pos{}, 0, e.searchFailErr(dir)
	}
	e.noteSearchWrap(wrapped)
	// A match at the end of the line ("$", "x*") counts as one on the last
	// character, also for an operator: d/$ leaves that character. A motion
	// repeated with '.', like dn, takes the end of the line itself (nvi
	// f_search and b_search: SEARCH_EOL, which only v_search sets; D582).
	if e.vi == nil || !e.vi.replaying {
		pos = s.onLastChar(pos)
	}
	return pos, i, nil
}

// onLastChar moves a position at or past the end of its line to the last
// character.
func (s *screen) onLastChar(p Pos) Pos {
	p.Col = max(min(p.Col, s.lineLen(p.Line)-1), 0)
	return p
}

// fileInfo implements ^G: show the file status (same text as :f).
func (e *Engine) fileInfo() {
	e.scr.msg = e.fileStatus()
	e.scr.msgKind = MsgInfo
}

// curWord returns the keyword at the cursor, as ^A and ^] use it, and the
// column it starts at (nvi vi/vi.c v_curword). Leading blanks are skipped:
// the keyword is its first character, whatever it is, and the word
// characters after it; it starts at the cursor, not at the start of the
// word the cursor is in. ok is false on an empty or blank line, or with
// only blanks after the cursor (see curWordErr). kw aliases the line.
func (s *screen) curWord() (kw []rune, col int, ok bool) {
	line := s.lineView(s.cursor.Line)
	beg := s.cursor.Col
	for beg < len(line) && unicode.IsSpace(line[beg]) {
		beg++
	}
	if beg >= len(line) {
		return nil, 0, false
	}
	end := beg + 1
	for end < len(line) && isWordRune(line[end]) {
		end++
	}
	return line[beg:end], beg, true
}

// curWordPattern returns the ^A search pattern for the keyword at the
// cursor (curWord) and the column the keyword starts at. The pattern is an
// ERE (SEARCH_EXTEND): a keyword starting with a word character gets \<,
// else a special first character is escaped; one ending with a word
// character gets \>, else ([^[:alnum:]_]|$), so a repeated ^A on a lone
// non-word character finds the same keyword. ok is false when there is no
// keyword.
func (s *screen) curWordPattern() (pattern string, col int, ok bool) {
	kw, beg, ok := s.curWord()
	if !ok {
		return "", 0, false
	}
	var b strings.Builder
	if isWordRune(kw[0]) {
		b.WriteString(`\<`)
	} else if strings.ContainsRune(`.[\()*+?{|^$~`, kw[0]) {
		b.WriteByte('\\')
	}
	b.WriteString(string(kw))
	if isWordRune(kw[len(kw)-1]) {
		b.WriteString(`\>`)
	} else {
		b.WriteString(`([^[:alnum:]_]|$)`)
	}
	return b.String(), beg, true
}

// curWordErr is the failure of ^A or ^] off a keyword (nvi M_BERR): in vi
// only the bell, unless verbose is set.
func (e *Engine) curWordErr() error {
	if e.scr.opts.Bool("verbose") {
		return fmt.Errorf("Cursor not in a word")
	}
	e.berrBell()
	return nil
}

// searchCurrentWord implements ^A: search for the keyword at the cursor
// (nvi vi/v_search.c v_searchw), moving the cursor to the keyword first.
// opposite searches backward.
func (e *Engine) searchCurrentWord(opposite bool) error {
	s := e.scr
	pattern, col, ok := s.curWordPattern()
	if !ok {
		e.vi.refuseKeys() // nvi v_cmd takes the word (V_KEYW)
		return e.curWordErr()
	}
	s.cursor.Col = col
	dir := searchFwd
	if opposite {
		dir = searchBack
	}
	return e.startSearchFlags(pattern, dir, true)
}

// repeatSearchTarget computes the position of the count-th n (same direction)
// or N (opposite) search repeat from the cursor, without moving it. wrapped
// reports that any of the repeats wrapped past the end of the file.
func (e *Engine) repeatSearchTarget(opposite bool, count int) (pos Pos, wrapped bool, err error) {
	// nvi v_search: n and N need a search direction, which a failed tag
	// search does not set (see searchDirUnset).
	if e.scr.lastPattern == "" || e.scr.searchDirUnset {
		return Pos{}, false, fmt.Errorf("No previous search pattern")
	}
	re, err := e.compilePattern("")
	if err != nil {
		return Pos{}, false, err
	}
	dir := e.scr.lastSearchDir
	if opposite {
		if dir == searchFwd {
			dir = searchBack
		} else {
			dir = searchFwd
		}
	}
	if count < 1 {
		count = 1
	}
	from := e.scr.cursor
	for i := 0; i < count; i++ {
		p, w, ok := e.searchFrom(re, from, dir)
		if !ok {
			return Pos{}, false, e.searchFailErr(dir)
		}
		wrapped = wrapped || w
		pos, from = p, p
	}
	return pos, wrapped, nil
}

// repeatSearch implements n (same direction) and N (opposite).
func (e *Engine) repeatSearch(opposite bool) error {
	prev := e.scr.cursor
	pos, wrapped, err := e.repeatSearchTarget(opposite, 1)
	if err != nil {
		return err
	}
	e.noteSearchWrap(wrapped)
	e.scr.cursor = pos
	e.scr.clampCursor()
	// n and N are V_ABS_C: set the previous context if the line or column moved.
	e.setPrevContext(prev, e.scr.cursor, absCol)
	return nil
}

// searchRepeatMotion applies a pending operator over the span from the cursor to
// an n/N search repeat, mirroring "d/pat<CR>" used as a motion (a search repeat
// is just a search with the remembered pattern). The span is exclusive
// characterwise, like a search motion with no line offset. QA-1.
func (m *vimode) searchRepeatMotion(e *Engine, opposite bool) {
	s := e.scr
	op, reg := m.op, m.opReg
	// A count on the operator ("3dn") is accepted but does nothing: nvi
	// passes it to the motion (vi/vi.c v_motion), and v_searchn / v_searchN
	// (vi/v_search.c) search once whatever the count.
	start := s.cursor
	target, wrapped, err := e.repeatSearchTarget(opposite, 1)
	m.op, m.opCount, m.opReg = 0, 0, 0
	m.count, m.haveCount = 0, false
	if err != nil {
		s.msg, s.msgKind = err.Error(), MsgError
		m.keepColumn() // the motion failed
		return
	}
	e.noteSearchWrap(wrapped)
	// A motion search that wrapped around to exactly its starting position
	// fails (nvi v_correct: "Search wrapped to original position").
	if target == start {
		e.searchWrapOriginErr()
		m.keepColumn()
		m.changed = false
		return
	}
	s.cursor = start
	m.operate(e, op, reg, motion{to: target, promote: true, cutReq: true, rebang: true})
}

// searchWrapOriginErr reports a motion search that wrapped back to exactly the
// position where the command started, which fails the command (nvi v_correct).
// nvi issues it as M_BERR: in vi mode it only rings the bell unless the
// verbose option is set.
func (e *Engine) searchWrapOriginErr() {
	if e.scr.opts.Bool("verbose") {
		// The search's own "Search wrapped" stays: nvi shows both,
		// joined on the message line (D201).
		const msg = "Search wrapped to original position"
		if e.scr.msg == searchWrappedMsg {
			e.scr.msg, e.scr.msgKind = searchWrappedMsg+"; "+msg, MsgError
		} else {
			e.scr.msg, e.scr.msgKind = msg, MsgError
		}
	} else {
		e.berrBell()
	}
}
