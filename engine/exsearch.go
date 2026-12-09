package engine

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"govi/engine/buffer"
	"govi/engine/regex"
)

// Regex-dependent ex commands: :s (substitute) and :g / :v (global).

// Usage messages of the substitute family (nvi ex_cmd.c). ":s g" and ":sg"
// are nvi's C_SUBSTITUTE entry run as ex_subagain, so they report the s usage.
const (
	usageSubst = "Usage: [line [,line]] s [[/;]RE[/;]repl[/;] [cgr] [count] [#lp]]"
	usageAmp   = "Usage: [line [,line]] & [cgr] [count] [#lp]"
	usageTilde = "Usage: [line [,line]] ~ [cgr] [count] [#lp]"
)

// exSubstitute implements :[range]s/pattern/replacement/[flags][count]
// (nvi ex_subst.c ex_s).
func (e *Engine) exSubstitute(c *exCmd) error {
	arg := strings.TrimLeft(c.arg, " \t")
	// A bare :s repeats the last substitution, like :& (nvi). The current
	// line is the default range.
	if arg == "" {
		return e.subAgain(c, "", usageSubst)
	}
	// An alphanumeric or '|' where the delimiter would be is ":s g" -- flags
	// for a repeat of the last substitution (nvi ex.c, the C_SUBSTITUTE case
	// of the argument parser: the command becomes ex_subagain).
	switch d := []rune(arg)[0]; {
	case d == '|' || d < 0x80 && (unicode.IsLetter(d) || unicode.IsDigit(d)):
		return e.subAgain(c, arg, usageSubst)
	case d == '\\':
		// nvi ex_s: a backslash delimiter takes only flags, and the r flag
		// is required (SUB_MUSTSETR): the last RE with the last replacement.
		l1, l2, err := e.rangeNoCount(c)
		if err != nil {
			return err
		}
		return e.subst(c, nil, arg[1:], l1, l2, subMustSetR, usageSubst)
	}
	l1, l2, err := e.rangeNoCount(c)
	if err != nil {
		return err
	}
	pattern, repl, rawFlags, err := splitSubst(arg)
	if err != nil {
		return err
	}
	s := e.scr
	// The full substitute command resets the remembered c and g suffixes,
	// even under edcompatible (nvi ex_s).
	s.lastSubstFlags = ""
	// An empty pattern uses the last RE. A pattern sets both the search RE
	// and the substitute RE (nvi ex_s: "substitutes set ... both substitute
	// and search RE's"). After an empty pattern nvi leaves the substitute RE
	// alone, so a later & pairs an older pattern with the new replacement;
	// that is an nvi bug (catalog D027), and govi records the RE actually
	// used, so & repeats this substitution.
	first := pattern != ""
	if !first && s.lastPattern == "" {
		// nvi ex_s: an empty pattern with no previous RE is EXM_NOPREVRE,
		// not the search code's "No previous search pattern".
		return fmt.Errorf("No previous regular expression")
	}
	re, err := e.compilePattern(pattern)
	if err != nil {
		return err
	}
	s.lastSubstRE = s.lastPattern
	// An unescaped ~ in the replacement stands for the previous replacement text
	// (historic vi; under nomagic the sense flips and \~ expands). Expand it
	// textually against the prior replacement before it becomes the new
	// "previous"; a literal tilde is left for the per-match stage.
	s.lastSubstRepl = expandReplTilde(repl, s.lastSubstRepl, s.opts.Bool("magic"))
	var fl uint
	if first {
		fl = subFirst
	}
	return e.subst(c, re, rawFlags, l1, l2, fl, usageSubst)
}

// subAgain runs the last substitution again with new flags: :&, a bare :s,
// ":s g", ":sg" and vi's & (nvi ex_subagain). It uses the last substitute RE,
// or with the r flag the last RE of any kind.
func (e *Engine) subAgain(c *exCmd, flags, usage string) error {
	l1, l2, err := e.rangeNoCount(c)
	if err != nil {
		return err
	}
	s := e.scr
	if s.lastSubstRE == "" {
		return fmt.Errorf("No previous regular expression") // nvi ex_subagain EXM_NOPREVRE
	}
	re, err := e.compileSaved(s.lastSubstRE)
	if err != nil {
		return err
	}
	return e.subst(c, re, flags, l1, l2, 0, usage)
}

// exAmp implements :[range]& [cgr] [count] [#lp].
func (e *Engine) exAmp(c *exCmd) error { return e.subAgain(c, c.arg, usageAmp) }

// exTilde implements :[range]~ [cgr] [count] [#lp]: the last substitution's
// replacement with the last RE of any kind, e.g. a later search (nvi
// ex_subtilde).
func (e *Engine) exTilde(c *exCmd) error {
	l1, l2, err := e.rangeNoCount(c)
	if err != nil {
		return err
	}
	if e.scr.lastPattern == "" {
		return fmt.Errorf("No previous regular expression")
	}
	re, err := e.compileSaved(e.scr.lastPattern)
	if err != nil {
		return err
	}
	return e.subst(c, re, c.arg, l1, l2, 0, usageTilde)
}

// repeatSubst implements vi's &: :& on the cursor line with no flags (nvi
// v_again builds a C_SUBAGAIN command with an empty argument).
func (e *Engine) repeatSubst() error {
	c := &exCmd{addr1: e.scr.cursor.Line, addr2: e.scr.cursor.Line, addrCount: 1}
	return e.subAgain(c, "", usageAmp)
}

// Flags to subst (nvi ex_subst.c SUB_FIRST, SUB_MUSTSETR).
const (
	subFirst    = 1 << iota // a pattern was given: the r flag is meaningless
	subMustSetR             // the r flag is required (":s\r")
)

// subst parses the flags of a substitute command and performs it over l1..l2
// with re and the last replacement (nvi ex_subst.c s()). The flags come in any
// order: c and g toggle the remembered suffixes, which start out clear unless
// edcompatible is set (so "&" after ":s///g" changes one match, and under
// edcompatible "&g" turns the inherited g off); r swaps in the last RE of any
// kind; a count makes the range count lines from the last address; # l p
// (and the + - print offsets) are print flags.
func (e *Engine) subst(c *exCmd, re *regex.Regex, flags string, l1, l2 int64, fl uint, usageText string) error {
	s := e.scr
	usage := fmt.Errorf("%s", usageText)
	if !s.opts.Bool("edcompatible") {
		s.lastSubstFlags = ""
	}
	toggle := func(f rune) {
		if strings.ContainsRune(s.lastSubstFlags, f) {
			s.lastSubstFlags = strings.ReplaceAll(s.lastSubstFlags, string(f), "")
		} else {
			s.lastSubstFlags += string(f)
		}
	}
	rflag, hasCount := false, false
	var lflag, nflag, pflag bool
	rs := []rune(flags)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; r {
		case ' ', '\t':
		case '+':
			c.flags.off++
		case '-':
			c.flags.off--
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			if hasCount {
				return usage
			}
			hasCount = true
			// nvi reads the count as an unsigned long (nget_uslong): one
			// past that range is "Count overflow".
			var count uint64
			over := false
			for ; i < len(rs) && rs[i] >= '0' && rs[i] <= '9'; i++ {
				d := uint64(rs[i] - '0')
				if count > (math.MaxUint64-d)/10 {
					over = true
				}
				count = count*10 + d
			}
			i--
			if over {
				return fmt.Errorf("Count overflow")
			}
			// A count applies the substitution to count lines starting at
			// the last addressed line (nvi/POSIX).
			// nvi ex_s: addr1 = addr2; addr2 += count - 1, and when that
			// line does not exist (past the end, or 0) it is the last line.
			// The loop then starts at line 1 when addr1 is 0. So from the
			// address 0 a count of 1 runs to the end of the file and a
			// count of 2 is line 1 alone; a count of 0 from line 1 is also
			// the whole file.
			l1 = l2
			last := s.store.Lines()
			if count > uint64(last)+1 {
				l2 = last
			} else if l2 = l1 + int64(count) - 1; l2 < 1 || l2 > last {
				l2 = last
			}
			l1 = max(l1, 1)
		case '#':
			nflag = true
		case 'l':
			lflag = true
		case 'p':
			pflag = true
		case 'c', 'g':
			toggle(r)
		case 'r':
			if fl&subFirst != 0 {
				return fmt.Errorf("Regular expression specified; r flag meaningless")
			}
			if s.lastPattern == "" {
				return fmt.Errorf("No previous regular expression")
			}
			var err error
			if re, err = e.compileSaved(s.lastPattern); err != nil {
				return err
			}
			rflag = true
		default:
			return usage
		}
	}
	if !rflag && fl&subMustSetR != 0 {
		return usage
	}
	if (lflag || nflag || pflag) && strings.ContainsRune(s.lastSubstFlags, 'c') && s.mode != ModeExText {
		return fmt.Errorf("The #, l and p flags may not be combined with the c flag in vi mode")
	}
	global := strings.ContainsRune(s.lastSubstFlags, 'g')
	replRunes := []rune(s.lastSubstRepl) // decode once, not per line
	// The c flag asks about each replacement (nvi "Confirm change? [n]"). The
	// command returns to the event loop with the prompt up and the y/n/q
	// answers arrive as later keys (substConfirmKey). Inside a :g the body
	// runs synchronously and cannot pause for input, so the flag is ignored
	// there and the substitution is applied unconditionally.
	if strings.ContainsRune(s.lastSubstFlags, 'c') && s.gMarks == nil {
		return e.startSubstConfirm(re, replRunes, global, l1, l2)
	}
	e.beginChange()
	any := false
	var lastLine int64
	lastCol := 0
	orig := s.cursor
	lno := l1
	end := l2
	for lno <= end {
		if e.Interrupted() {
			e.endChange() // balance beginChange; keep the subs already made
			return errInterrupted
		}
		in := s.lineView(lno)
		out, _, replaced, lastStart := substituteLine(re, in, replRunes, global, s.opts.Bool("magic"))
		if replaced {
			any = true
			lastLine = lno
			lastCol = lastStart
			// out may contain newlines (from a literal ^V-quoted CR in the
			// replacement): split it into one or more buffer lines.
			segs := splitRunes(out, '\n')
			s.storeSplitLine(lno, in, segs)
			added := int64(len(segs) - 1)
			end += added
			lno += added
			// nvi ex_subst.c: the pieces a split inserts are added lines.
			s.rptCount(rptAdded, added)
			s.rptChange(lno)
			// The # l p flags print each changed line (the last piece of
			// a split one), once per flag (nvi ex_subst.c s()).
			if lflag {
				e.presentExLines([]string{e.exLineText(lno, false, true)})
			}
			if nflag {
				e.presentExLines([]string{e.exLineText(lno, true, false)})
			}
			if pflag {
				e.presentExLines([]string{e.exLineText(lno, false, false)})
			}
		}
		lno++
	}
	e.endChange()
	if !any {
		// Inside a :g a line with no match is not an error, so the :g goes
		// on to its other lines (nvi s(): "If not in a global command, and
		// nothing matched, say so.").
		if s.gMarks != nil {
			return nil
		}
		return errNoMatchFound
	}
	e.substFinalCursor(orig, lastLine, lastCol)
	// A substitution that changed something autoprints in ex mode unless a
	// print flag already showed the line (nvi ex_subst.c: E_AUTOPRINT).
	if !lflag && !nflag && !pflag {
		c.autoprint = true
	}
	return nil
}

// errNoMatchFound is nvi's message when a substitution (outside a :g)
// matched nothing in its range (ex_subst.c s(): msgq "No match found").
var errNoMatchFound = errors.New("No match found")

// substFinalCursor sets the cursor after a substitution. nvi tracks the last
// substituted position (line, start of the last replaced match) and moves to
// the first nonblank of that line only if that position differs from where
// the cursor started; when the last change happened exactly at the starting
// position the cursor stays put (ex_subst.c: the slno/scno comparison).
func (e *Engine) substFinalCursor(orig Pos, lastLine int64, lastCol int) {
	s := e.scr
	if lastLine == orig.Line && lastCol == orig.Col {
		s.cursor = orig
		s.clampCursor()
		return
	}
	ln := clampLine(s, lastLine)
	s.cursor = Pos{Line: ln, Col: s.firstNonBlank(ln)}
}

// confirmPrompt is nvi's status-line question for each :s///c candidate.
const confirmPrompt = "Confirm change? [n]"

// substConfirm is the paused state of a :s///c substitution: the scan
// position between candidate matches while the engine waits for the y/n/q
// answer. The whole exchange sits inside one beginChange/endChange bracket so
// the accepted replacements undo as a unit, like the unconfirmed command.
type substConfirm struct {
	re      *regex.Regex
	repl    []rune
	global  bool
	lno     int64       // line being scanned
	end     int64       // last line of the range (grows when \n adds lines)
	pos     int         // scan offset within lno
	prevEnd int         // end of the previous match on lno (-1 none)
	m       regex.Match // candidate awaiting the answer
	matched bool        // some candidate was found (vs "No match")
}

// startSubstConfirm begins a confirmed substitution and shows the prompt for
// the first candidate. It returns an error if nothing in the range matches.
func (e *Engine) startSubstConfirm(re *regex.Regex, repl []rune, global bool, l1, l2 int64) error {
	s := e.scr
	s.subConfirm = &substConfirm{re: re, repl: repl, global: global, lno: l1, end: l2, prevEnd: -1}
	e.beginChange()
	if !e.substConfirmAdvance() {
		return errNoMatchFound
	}
	return nil
}

// substConfirmAdvance scans from the paused position to the next candidate,
// parks the cursor on the match (with the buffer text still unchanged, like
// nvi), and puts the confirm question on the status line. When the range is
// exhausted it completes the command and returns false.
func (e *Engine) substConfirmAdvance() bool {
	s := e.scr
	sc := s.subConfirm
	for sc.lno <= sc.end {
		in := s.lineView(sc.lno)
		for {
			m, ok := sc.re.MatchAt(in, sc.pos)
			if !ok {
				break
			}
			if m.End == m.Start && m.Start == sc.prevEnd {
				// An empty match immediately after the previous match is not
				// a candidate (see substituteLine): skip a character.
				if m.Start >= len(in) {
					break
				}
				sc.pos = m.Start + 1
				continue
			}
			sc.m = m
			sc.matched = true
			col := m.Start
			if col >= len(in) {
				col = len(in) - 1 // a $ match sits past EOL (nvi clamps too)
			}
			if col < 0 {
				col = 0
			}
			s.cursor = Pos{Line: sc.lno, Col: col}
			s.msg, s.msgKind = confirmPrompt, MsgInfo
			return true
		}
		sc.lno++
		sc.pos = 0
		sc.prevEnd = -1
	}
	e.finishSubstConfirm()
	return false
}

// substConfirmKey answers the pending prompt: y substitutes, q stops the
// command, anything else (n, Enter, Escape, ...) declines -- nvi's default.
func (e *Engine) substConfirmKey(ev KeyEvent) {
	sc := e.scr.subConfirm
	switch {
	case ev.Key == KeyNone && ev.Rune == 'y' && ev.Mods == 0:
		e.substConfirmApply()
	case ev.Key == KeyNone && ev.Rune == 'q' && ev.Mods == 0, colonInterrupt(ev):
		// q, like an interrupt, quits by setting the interrupt flag (nvi
		// ex/ex_subst.c lquit: G_INTERRUPTED), so vi reports "Interrupted".
		// The report of what was changed follows (finishSubstConfirm).
		e.scr.msg, e.scr.msgKind = "Interrupted", MsgError
		e.finishSubstConfirm()
		return
	default:
		sc.prevEnd = sc.m.End
		sc.pos = sc.m.End
	}
	if !sc.global {
		// Without the g flag only the first match on each line is offered.
		sc.lno++
		sc.pos = 0
		sc.prevEnd = -1
	}
	e.substConfirmAdvance()
}

// substConfirmApply performs the accepted replacement in place, so the screen
// shows it before the next prompt (nvi stores the line and restarts), and
// moves the scan position past the inserted text.
func (e *Engine) substConfirmApply() {
	s := e.scr
	sc := s.subConfirm
	in := s.lineView(sc.lno)
	m := sc.m
	exp := buildReplacement(sc.repl, in, m, s.opts.Bool("magic"))
	full := make([]rune, 0, len(in)+len(exp)-(m.End-m.Start))
	full = append(full, in[:m.Start]...)
	full = append(full, exp...)
	if m.End <= len(in) {
		full = append(full, in[m.End:]...)
	}
	// A literal newline in the replacement splits the line, as in the
	// unconfirmed path.
	segs := splitRunes(full, '\n')
	s.storeSplitLine(sc.lno, in, segs)
	added := int64(len(segs) - 1)
	sc.end += added
	sc.lno += added
	s.rptCount(rptAdded, added) // nvi ex_subst.c
	s.rptChange(sc.lno)
	// Resume scanning right after the expansion on its final line; prevEnd
	// there makes a following empty match adjacent, so it is skipped.
	expSegs := splitRunes(exp, '\n')
	if added == 0 {
		sc.pos = m.Start + len(exp)
	} else {
		sc.pos = len(expSegs[len(expSegs)-1])
	}
	sc.prevEnd = sc.pos
	col := m.Start
	if l := s.lineLen(sc.lno); col >= l {
		col = l - 1
	}
	if col < 0 {
		col = 0
	}
	s.cursor = Pos{Line: sc.lno, Col: col}
}

// finishSubstConfirm completes a confirmed substitution: closes the undo
// bracket and clears the prompt. nvi leaves the cursor at the last consulted
// position rather than moving to the last change, so the cursor stays put.
func (e *Engine) finishSubstConfirm() {
	s := e.scr
	if s.subConfirm == nil {
		return
	}
	s.subConfirm = nil
	e.endChange()
	if s.msg == confirmPrompt {
		s.msg, s.msgKind = "", MsgNone
	}
	// The command is done only now: report what it changed.
	if s.mode == ModeExText {
		e.exReport()
	} else {
		e.viReport()
	}
}

// substituteLine applies re to a single line, replacing the first match or all
// matches (global). It returns the new line runes (which may contain '\n'), the
// number of replacements, whether anything changed, and the start column of
// the last replaced match in the input line (nvi keeps sp->cno there).
func substituteLine(re *regex.Regex, in, repl []rune, global, magic bool) ([]rune, int, bool, int) {
	var out []rune
	pos := 0
	count := 0
	lastStart := 0
	prevEnd := -1 // end of the previous match, to reject adjacent empty matches
	for {
		m, ok := re.MatchAt(in, pos)
		if !ok {
			break
		}
		if m.End == m.Start && m.Start == prevEnd {
			// An empty match immediately following the previous match is not a
			// valid replacement (matches nvi / POSIX): skip a character and retry
			// so e.g. s/a*/X/g on "aaa" yields "X", not "XX".
			if m.Start >= len(in) {
				break
			}
			out = append(out, in[pos:m.Start+1]...)
			pos = m.Start + 1
			continue
		}
		out = append(out, in[pos:m.Start]...)
		out = append(out, buildReplacement(repl, in, m, magic)...)
		count++
		lastStart = m.Start
		prevEnd = m.End
		if m.End == m.Start {
			// Empty match: emit one char and advance to avoid looping.
			if m.End < len(in) {
				out = append(out, in[m.End])
			}
			pos = m.End + 1
		} else {
			pos = m.End
		}
		if !global || pos > len(in) {
			break
		}
	}
	if count == 0 {
		return in, 0, false, 0
	}
	if pos <= len(in) {
		out = append(out, in[pos:]...)
	}
	return out, count, true, lastStart
}

// buildReplacement expands a substitution replacement, handling the whole
// match (& under magic, \& under nomagic -- the other spelling is a literal
// ampersand, per nvi regsub's O_MAGIC checks), \1-\9 (backreferences), and
// \u \l \U \L \E (case).  Any other escaped character is that literal
// character (nvi regsub) -- \n is the letter n, not a newline (that is
// sed/vim).  A literal (^V-quoted) CR or NL character in the replacement
// breaks the line, per nvi's OUTCH nltrans.
func buildReplacement(repl, in []rune, m regex.Match, magic bool) []rune {
	var out []rune
	// case mode: 0 none, 'U' upper-until-E, 'L' lower-until-E; oneShot 'u'/'l'.
	var caseMode rune
	var oneShot rune

	emit := func(r rune) {
		switch {
		case oneShot == 'u':
			r = unicode.ToUpper(r)
			oneShot = 0
		case oneShot == 'l':
			r = unicode.ToLower(r)
			oneShot = 0
		case caseMode == 'U':
			r = unicode.ToUpper(r)
		case caseMode == 'L':
			r = unicode.ToLower(r)
		}
		out = append(out, r)
	}
	// emitRepl emits a character coming from the replacement string itself:
	// a literal CR or NL breaks the line (untouched by case conversion),
	// anything else goes through emit. Group text bypasses this (nvi OUTCH
	// nltrans=0), though a group can never hold a newline anyway.
	emitRepl := func(r rune) {
		if r == '\r' || r == '\n' {
			out = append(out, '\n')
			return
		}
		emit(r)
	}
	emitGroup := func(g int) {
		if g < len(m.Groups) {
			s, en := m.Groups[g][0], m.Groups[g][1]
			if s >= 0 && en >= 0 {
				for _, r := range in[s:en] {
					emit(r)
				}
				return
			}
		}
		// nvi regsub: a \N whose group is out of range or did not participate
		// inserts the digit character N (not the empty string). \0 is the
		// whole match and is always set on a successful match.
		if g >= 1 && g <= 9 {
			emitRepl(rune('0' + g))
		}
	}

	for i := 0; i < len(repl); i++ {
		r := repl[i]
		switch r {
		case '&':
			if magic {
				emitGroup(0)
			} else {
				emitRepl('&')
			}
		case '\\':
			if i+1 >= len(repl) {
				emit('\\')
				break
			}
			i++
			n := repl[i]
			switch {
			case n >= '0' && n <= '9':
				emitGroup(int(n - '0'))
			case n == '&' && !magic:
				emitGroup(0)
			case n == 'u', n == 'l':
				oneShot = n
			case n == 'U', n == 'L':
				caseMode = n
			case n == 'E', n == 'e':
				caseMode = 0
			default:
				emitRepl(n) // \& \\ \/ \n etc -> that literal character
			}
		default:
			emitRepl(r)
		}
	}
	return out
}

// expandReplTilde replaces each unescaped ~ in a substitute replacement with
// the previous replacement text prev (historic vi); under nomagic the sense
// flips: plain ~ is literal and \~ expands (nvi's O_MAGIC checks in the
// replacement parse). Other backslash escapes pass through untouched (so \&
// \1 etc. are not disturbed); the result becomes the new "previous".
func expandReplTilde(repl, prev string, magic bool) string {
	rs := []rune(repl)
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			if rs[i+1] == '~' && !magic {
				b.WriteString(prev)
			} else {
				b.WriteRune(rs[i])
				b.WriteRune(rs[i+1])
			}
			i++
			continue
		}
		if rs[i] == '~' && magic {
			b.WriteString(prev)
			continue
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}

// exGlobal implements :[range]g/pattern/cmd (default range whole file, default
// cmd print). :g! inverts to non-matching lines, like :v (exVglobal).
func (e *Engine) exGlobal(c *exCmd) error  { return e.global(c, c.force) }
func (e *Engine) exVglobal(c *exCmd) error { return e.global(c, true) }

func (e *Engine) global(c *exCmd, invert bool) error {
	// A :g or :v cannot run inside another one's body (nvi ex_global.c:80
	// ex_g_setup, SC_EX_GLOBAL). The name is the command's own: "global" or "v".
	if e.inGlobal {
		name := "global"
		if c.def != nil && c.def.full == "vglobal" {
			name = "v"
		}
		return fmt.Errorf("The %s command can't be used as part of a global or v command", name)
	}
	s := e.scr
	l1, l2 := c.addr1, c.addr2
	if c.addrCount == 0 {
		l1, l2 = 1, s.lineCount()
	}
	// Any non-alphanumeric but '\\' and '|' may delimit the RE; anything
	// else, or no RE at all, is a usage error (nvi ex_global.c ex_g_setup).
	// ":g!foo!d" is :g! with 'f' as the delimiter, so it fails.
	if r, _ := utf8.DecodeRuneInString(c.arg); c.arg == "" || unicode.IsLetter(r) ||
		unicode.IsDigit(r) || r == '\\' || r == '|' || r == '\n' {
		if c.def != nil && c.def.full == "vglobal" {
			return fmt.Errorf("Usage: [line [,line]] v [;/]RE[;/] [commands]")
		}
		return fmt.Errorf("Usage: [line [,line]] g[lobal][!] [;/]RE[;/] [commands]")
	}
	pattern, cmd := splitGlobal(c.arg)
	// The body keeps its trailing blanks and CRs: an unclosed substitute
	// replacement (":g/x/s/x/<blanks>" or a ^V^M) is that text (nvi ex_g_setup
	// copies the rest of the line as is). An empty or all-blank body prints.
	if strings.Trim(cmd, " \t") == "" {
		cmd = "p"
	}
	if pattern == "" && s.lastPattern == "" {
		return fmt.Errorf("No previous regular expression") // ex_g_setup EXM_NOPREVRE
	}
	re, err := e.compilePattern(pattern)
	if err != nil {
		return err
	}

	// Collect matching lines first (by current number), then run the command on
	// each. The matches are tracked in s.gMarks so the line-edit primitives keep
	// them in sync no matter where a body command (delete, copy, move) adds or
	// removes lines -- nvi flags each matched line and follows the flag, so a
	// command that inserts elsewhere (e.g. t$) does not mistrack later matches.
	var matches []int64
	for ln := l1; ln <= l2 && ln <= s.lineCount(); ln++ {
		if e.Interrupted() {
			return errInterrupted
		}
		_, ok := re.MatchAt(s.lineView(ln), 0)
		if ok != invert {
			matches = append(matches, ln)
		}
	}
	s.gMarks = newGLines(matches)
	s.gLastEdit = 0
	e.inGlobal, e.gMsgSet = true, false
	defer func() { s.gMarks, e.inGlobal = nil, false }()

	// Run the whole global as one undo group: nvi undoes an entire :g with a
	// single u. beginChange/endChange nest, so the per-line sub-commands collapse
	// into this one change set.
	e.beginChange()
	defer e.endChange()
	for i := range matches {
		if e.Interrupted() {
			return errInterrupted // keep the body commands already run (nvi)
		}
		target := s.gMarks.Line(i)
		if target < 1 || target > s.lineCount() {
			continue // visited line was deleted by an earlier body command
		}
		s.gLastEdit = target
		// nvi makes each matched line current before running the body
		// (ex.c:2151 sp->lno = rp->start), so a body that fails leaves the
		// cursor on the line it failed on. The body runs as written: an
		// address-less command defaults to the current line, and one with an
		// address uses it (":g/x/1d" deletes line 1, not line "<n>1").
		s.cursor.Line = target
		s.clampCursor()
		if err := e.exExecute(cmd); err != nil {
			// The body's failure discards the rest of the :global.
			e.gBodyFailed = true
			return withDiscard(err)
		}
	}
	// nvi's final cursor is the line of the last insert/delete a body command
	// performed (or the last visited match if none), clamped to the last line
	// when that line is gone (ex.c range_lno fixup).
	if ln := s.gLastEdit; ln != 0 {
		if n := s.lineCount(); ln > n {
			ln = n
		}
		s.cursor.Line = ln
		s.clampCursor()
	}
	return nil
}

// splitSubst parses pattern/replacement/flags from a substitute argument whose
// first rune is the delimiter.
func splitSubst(arg string) (pattern, repl, flags string, err error) {
	r := []rune(arg)
	if len(r) == 0 {
		return "", "", "", fmt.Errorf("Missing pattern delimiter")
	}
	delim := r[0]
	parts := splitDelim(r[1:], delim, 3)
	pattern = parts[0]
	if len(parts) > 1 {
		repl = parts[1]
	}
	if len(parts) > 2 {
		flags = parts[2]
	}
	return pattern, repl, flags, nil
}

// splitGlobal parses pattern and command from a global argument.
func splitGlobal(arg string) (pattern, cmd string) {
	r := []rune(arg)
	if len(r) == 0 {
		return "", ""
	}
	delim := r[0]
	parts := splitDelim(r[1:], delim, 2)
	pattern = parts[0]
	if len(parts) > 1 {
		cmd = parts[1]
	}
	return pattern, cmd
}

// splitDelim splits runes on unescaped delim into at most max parts; the final
// part keeps any remaining text (including delimiters).
func splitDelim(r []rune, delim rune, max int) []string {
	var parts []string
	var cur []rune
	for i := 0; i < len(r); i++ {
		if r[i] == '\\' && i+1 < len(r) {
			// Keep the escape for later (regex/replacement) interpretation,
			// except an escaped delimiter becomes a literal delimiter.
			if r[i+1] == delim {
				cur = append(cur, delim)
				i++
				continue
			}
			cur = append(cur, r[i], r[i+1])
			i++
			continue
		}
		if r[i] == delim && len(parts) < max-1 {
			parts = append(parts, string(cur))
			cur = nil
			continue
		}
		cur = append(cur, r[i])
	}
	parts = append(parts, string(cur))
	return parts
}

// storeSplitLine replaces line lno (whose current content is in) with the
// pieces of a substitution result split at its newlines. As nvi does
// (ex_subst.c: db_insert of each piece before lno, then db_set of the last),
// every piece but the last is inserted before lno and the original line keeps
// the last piece, so its marks move to the last piece and a running :g ends
// on the last inserted line.
func (s *screen) storeSplitLine(lno int64, in []rune, segs [][]rune) {
	n := int64(len(segs) - 1)
	for i := int64(0); i < n; i++ {
		s.insertLine(lno+i, segs[i])
	}
	s.setLineKnown(lno+n, in, segs[n])
}

func splitRunes(r []rune, sep rune) [][]rune {
	if !slices.Contains(r, sep) {
		// Common case (replacement has no embedded newline): one segment, and no
		// need to copy r -- the caller passes it straight to a line-edit
		// primitive, which makes its own copy.
		return [][]rune{r}
	}
	var out [][]rune
	var cur []rune
	for _, c := range r {
		if c == sep {
			out = append(out, cur)
			cur = nil
			continue
		}
		cur = append(cur, c)
	}
	out = append(out, cur)
	return out
}

// readFileLines reads path and splits it into lines, dropping a single trailing
// newline (matching how files load into the buffer).
func readFileLines(path string) ([][]rune, error) {
	lines, _, err := readFileLinesN(path)
	return lines, err
}

// readFileLinesN is readFileLines that also returns the number of bytes
// read, newlines left out (nvi ex_readfp's character count).
func readFileLinesN(path string) ([][]rune, int, error) {
	// nvi ex_read (ex/ex_read.c): "Historically, vi did not permit reads from
	// non-regular files, nor did it distinguish between "read !" and "read!",
	// so there was no way to "force" it."
	if fi, err := os.Stat(path); err == nil && !fi.Mode().IsRegular() && fi.Mode()&os.ModeNamedPipe == 0 {
		return nil, 0, fmt.Errorf("Only regular files and named pipes may be read")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	str := string(b)
	if str == "" {
		return nil, 0, nil
	}
	parts := strings.Split(str, "\n")
	if strings.HasSuffix(str, "\n") {
		parts = parts[:len(parts)-1]
	}
	out := make([][]rune, len(parts))
	for i, p := range parts {
		out[i] = buffer.DecodeString(p) // keep undecodable bytes (rawbyte.go)
	}
	return out, len(b) - strings.Count(str, "\n"), nil
}
