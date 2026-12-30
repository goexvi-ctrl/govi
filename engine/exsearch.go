package engine

import (
	"errors"
	"fmt"
	"io"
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
	// A replacement that is just % is the last replacement (nvi ex_s, from
	// System V). \% is a percent sign, and so is an escaped % delimiter.
	again := repl == "%" && []rune(arg)[0] != '%'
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
	if !again {
		s.lastSubstRepl = expandReplTilde(repl, s.lastSubstRepl, s.opts.Bool("magic"))
	}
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
	// command returns with the question asked and the session open; the
	// answers come later (keys in vi, lines in ex mode), and what the
	// session holds up, a :g's other lines included, runs when it is over
	// (D383, D384).
	if strings.ContainsRune(s.lastSubstFlags, 'c') {
		return e.startSubstConfirm(c, re, replRunes, global, l1, l2, lflag, nflag, pflag)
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
			if any {
				e.substFinalCursor(orig, lastLine, lastCol) // nvi leaves its loop as at the end
			}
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
			s.storeSplitLine(lno, segs)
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
	s.cursor = Pos{Line: ln, Col: s.nviNonblank(ln)}
}

// confirmPrompt is nvi's question for each :s///c candidate in vi. It is not
// a message: nvi writes it on the bottom row with vs_update (ex_subst.c), so
// it gets no period (D385) and it goes with the session (D386). The view
// shows it while a vi session waits (view.Message); s.msg is not used.
const confirmPrompt = "Confirm change? [n]"

// confirmQuitErr ends a confirmed substitution answered q, or interrupted
// at its question (nvi ex_subst.c lquit). The :s itself succeeds, but nvi
// sets the interrupt flag, so ex_cmd fails the command line: what is still
// pending is discarded ("Ex command failed: pending commands discarded")
// and the user is told "Interrupted" -- in vi and on the ex prompt, not in
// a script, which just stops (see substConfirmLineErr).
type confirmQuitErr struct{}

func (confirmQuitErr) Error() string { return "Interrupted" }

// substConfirm is the paused state of a :s///c substitution: the scan
// position between candidate matches while the engine waits for the y/n/q
// answer. The whole exchange sits inside one beginChange/endChange bracket so
// the accepted replacements undo as a unit, like the unconfirmed command.
//
// nvi asks from inside the command and reads the answer there; govi returns
// to its caller with the session open and takes the answer when it comes
// (a key in vi, a line in ex mode). What the session held up -- the rest of
// the :s command, the commands after it on the line, the lines a :g has
// still to visit -- waits in then, and runs when the session is over.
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

	// c is the :s command, which autoprints when the session is done.
	c *exCmd
	// The # l p print flags (allowed with c only in ex mode): each changed
	// line is printed when the scan leaves it (nvi ex_subst.c endmatch).
	lflag, nflag, pflag bool
	changed             bool // the line being scanned was changed

	// line is ex mode's form (nvi ex_subst.c, not SC_VI): each candidate's
	// line is printed, then a line of ^ under the match ending in "[ynq]",
	// and the answer is the first character of the line read after it.
	// prompt is that last line, which the host prints as the prompt.
	line   bool
	prompt string

	// then runs, in order, once the session is over, each getting the
	// error the work before it ended with and returning its own.
	then []func(error) error
}

// startSubstConfirm begins a confirmed substitution and asks about the first
// candidate. It returns an error if nothing in the range matches, unless a
// :g runs it (nvi ex_subst.c: no message in a global command).
func (e *Engine) startSubstConfirm(c *exCmd, re *regex.Regex, repl []rune, global bool, l1, l2 int64, lflag, nflag, pflag bool) error {
	s := e.scr
	sc := &substConfirm{re: re, repl: repl, global: global, lno: max(l1, 1), end: l2, prevEnd: -1,
		c: c, lflag: lflag, nflag: nflag, pflag: pflag, line: s.mode == ModeExText}
	s.subConfirm = sc
	e.beginChange()
	if !e.substConfirmNext() {
		// Every match is a candidate, so nothing was asked about.
		s.subConfirm = nil
		e.endChange()
		if s.gMarks != nil {
			return nil
		}
		return errNoMatchFound
	}
	if !sc.line {
		// The prompt replaces what the command line left on the bottom
		// row (nvi vs_update), and goes with the session.
		s.msg, s.msgKind = "", MsgNone
	}
	e.substConfirmShow()
	return nil
}

// substConfirmNext scans from the paused position to the next candidate and
// reports whether there is one. When it leaves a line it is done with, a
// changed line is printed for the print flags.
func (e *Engine) substConfirmNext() bool {
	s := e.scr
	sc := s.subConfirm
	for sc.lno <= sc.end {
		if e.Interrupted() {
			return false
		}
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
			return true
		}
		e.substConfirmNextLine()
	}
	return false
}

// substConfirmNextLine moves the scan to the start of the next line, first
// printing the line it leaves if it was changed and a print flag was given.
func (e *Engine) substConfirmNextLine() {
	sc := e.scr.subConfirm
	e.substConfirmPrintLine()
	sc.lno++
	sc.pos = 0
	sc.prevEnd = -1
}

// substConfirmPrintLine prints the line being scanned, once for each of the
// # l p flags, if a substitution changed it (nvi ex_subst.c endmatch).
func (e *Engine) substConfirmPrintLine() {
	sc := e.scr.subConfirm
	if !sc.changed {
		return
	}
	sc.changed = false
	if sc.lflag {
		e.presentExLines([]string{e.exLineText(sc.lno, false, true)})
	}
	if sc.nflag {
		e.presentExLines([]string{e.exLineText(sc.lno, true, false)})
	}
	if sc.pflag {
		e.presentExLines([]string{e.exLineText(sc.lno, false, false)})
	}
}

// substConfirmShow asks about the candidate the scan stopped at. In vi the
// cursor goes to the match, with the buffer text still unchanged, and the
// view shows the prompt. In ex mode the line is printed and the ^ line under
// the match becomes the prompt (nvi ex_print, ex_scprint); the cursor stays.
func (e *Engine) substConfirmShow() {
	s := e.scr
	sc := s.subConfirm
	in := s.lineView(sc.lno)
	from, to := sc.m.Start, sc.m.End
	if len(in) == 0 {
		from, to = 0, 0 // nvi corrects for a change before the first character
	}
	if !sc.line {
		// Only vi corrects for a match after the last character (a $
		// match sits past EOL).
		col := min(from, len(in)-1)
		s.cursor = Pos{Line: sc.lno, Col: max(col, 0)}
		return
	}
	e.presentExLines([]string{e.exLineText(sc.lno, false, false)})
	lines := strings.Split(e.confirmMarker(in, from, to), "\n")
	e.presentExLines(lines[:len(lines)-1])
	sc.prompt = lines[len(lines)-1]
}

// confirmMarker is nvi's ex_scprint: blanks under the line up to the match,
// a ^ under each column of it (one for an empty match), then "[ynq]". With
// the number option it starts eight columns in, where the number would be,
// though the line above is printed without one. The text breaks into lines
// at the screen width, as ex output does.
func (e *Engine) confirmMarker(in []rune, from, to int) string {
	s := e.scr
	p := exPrinter{cols: e.exCols(), ts: s.opts.Int("tabstop"), list: s.opts.Bool("list")}
	if p.ts < 1 {
		p.ts = 8
	}
	if s.opts.Bool("number") {
		p.repeat([]rune("        "), 0)
	}
	ps := s.printSet()
	from = min(from, len(in))
	p.repeat(ps.expand(in[:from]), ' ')
	n := 1
	if to > from {
		n = to - from
	}
	under := in[from:min(from+n, len(in))]
	if len(under) == 0 {
		under = []rune{' '}
	}
	p.repeat(ps.expand(under), '^')
	p.repeat([]rune("[ynq]"), 0)
	return p.b.String()
}

// substConfirmKey answers the pending vi prompt: y substitutes, q stops the
// command, anything else (n, Enter, Escape, ...) declines -- nvi's default.
func (e *Engine) substConfirmKey(ev KeyEvent) {
	ans := 'n'
	switch {
	case ev.Key == KeyNone && ev.Rune == 'y' && ev.Mods == 0:
		ans = 'y'
	case ev.Key == KeyNone && ev.Rune == 'q' && ev.Mods == 0, colonInterrupt(ev):
		ans = 'q'
	}
	e.substConfirmAnswer(ans)
}

// substConfirmLineKey edits the answer line of an ex-mode session driven by
// keys (the GUI's ex mode); <CR> gives the answer.
func (e *Engine) substConfirmLineKey(ev KeyEvent) {
	s := e.scr
	e.colonEditKey(ev, colonEditOpts{
		onEnter: func(line string) {
			s.colon = nil
			if sc := s.subConfirm; sc != nil {
				e.exEcho(sc.prompt + line)
			}
			e.substConfirmLine(line)
		},
	})
}

// substConfirmLine takes the answer line of an ex-mode session: its first
// character is the answer (nvi ex_subst.c reads the line with ex_txt and
// takes lb[0]), so "yes" is y and an empty line is no. It returns the error
// the command line ended with, when the answer ended it.
func (e *Engine) substConfirmLine(line string) error {
	ans := rune(0)
	if r := []rune(line); len(r) > 0 {
		ans = r[0]
	}
	return e.substConfirmAnswer(ans)
}

// substConfirmAnswer acts on an answer and asks about the next candidate, or
// ends the session when there is none. It returns what endSubstConfirm does.
func (e *Engine) substConfirmAnswer(ans rune) error {
	sc := e.scr.subConfirm
	switch ans {
	case 'y':
		e.substConfirmApply()
	case 'q':
		return e.endSubstConfirm(confirmQuitErr{})
	default:
		sc.prevEnd = sc.m.End
		sc.pos = sc.m.End
	}
	if !sc.global {
		// Without the g flag only the first match on each line is offered.
		e.substConfirmNextLine()
	}
	if e.substConfirmNext() {
		e.substConfirmShow()
		return nil
	}
	if e.Interrupted() {
		return e.endSubstConfirm(confirmQuitErr{})
	}
	return e.endSubstConfirm(nil)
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
	s.storeSplitLine(sc.lno, segs)
	added := int64(len(segs) - 1)
	sc.end += added
	sc.lno += added
	sc.changed = true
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
	// nvi sets the cursor to each change; in vi it is on the match anyway.
	s.cursor = Pos{Line: sc.lno, Col: col}
}

// endSubstConfirm ends the session with err: nil when the range is done, a
// confirmQuitErr for q or an interrupt, errQuiet when the answers ran out (a
// script's end of file: nvi's ex_txt fails, so the :s does, with no message
// of its own). The undo bracket is closed, and what the session held up
// runs. It returns the error the command line ended with in a line host
// (ExFeed), or nil when another session is now waiting.
func (e *Engine) endSubstConfirm(err error) error {
	s := e.scr
	sc := s.subConfirm
	if sc == nil {
		return nil
	}
	if err != errQuiet {
		// nvi stores the line it was on, and prints it for the flags,
		// unless the :s fails.
		e.substConfirmPrintLine()
	}
	s.subConfirm = nil
	e.endChange()
	if !sc.line && s.msg == e.colonMsg {
		// What the command line left on the bottom row went under the
		// prompt (vs_update).
		s.msg, s.msgKind = "", MsgNone
	}
	if err == nil && sc.c != nil && !sc.lflag && !sc.nflag && !sc.pflag {
		sc.c.autoprint = true // nvi ex_subst.c E_AUTOPRINT
	}
	if !sc.line {
		defer e.startPages(s)()
	}
	for i, f := range sc.then {
		err = f(err)
		if p := e.scr.subConfirm; p != nil {
			// Another session asks now; the rest waits for it.
			p.then = append(p.then, sc.then[i+1:]...)
			return nil
		}
	}
	return e.substConfirmDone(err)
}

// substConfirmDone finishes the command line a session held up, which ended
// with err: the report of what was changed, and the error, which a line
// host gets back to show.
func (e *Engine) substConfirmDone(err error) error {
	s := e.scr
	switch {
	case e.exLineMode:
		e.exReport()
		return e.substConfirmLineErr(err)
	case s.mode == ModeExText:
		e.exReport()
		if err = e.substConfirmLineErr(err); err != nil {
			for i, m := range strings.Split(err.Error(), "\n") {
				k := MsgError
				if i == 0 {
					k = msgKindOf(err)
				}
				if m != "" {
					e.exEchoMsg(m, k)
				}
			}
		} else if s.msg != "" {
			e.exEchoMsg(s.msg, s.msgKind)
			s.msg = ""
		}
		return nil
	}
	e.substConfirmViDone(err)
	return nil
}

// substConfirmLineErr is how ex mode reports the error a session's command
// line ended with. After q (or an interrupt) nvi's ex_cmd discards what was
// pending, with its message, and its ex loop then says "Interrupted"; a
// script stops before that, so it gets only the first (D383).
func (e *Engine) substConfirmLineErr(err error) error {
	var q confirmQuitErr
	if !errors.As(err, &q) {
		return err
	}
	var d *discardErr
	discarded := errors.As(err, &d)
	switch {
	case e.exSilent && discarded:
		return &discardErr{errQuiet}
	case e.exSilent:
		return errQuiet
	case discarded:
		return errors.New(pendingDiscardedMsg + "\nInterrupted")
	}
	return errInterrupted
}

// substConfirmViDone is the end of a vi command line that a session held up
// (the rest of runColon's work): an error the later commands ended with is
// shown, with the output they made; after q, "Interrupted" (vi.c
// gc_err_noflush), the discarded commands only ringing the bell, as M_BERR
// messages do without verbose; then the report.
func (e *Engine) substConfirmViDone(err error) {
	s := e.scr
	var q confirmQuitErr
	quit := errors.As(err, &q)
	if e.pageQuit() {
		quit, err = true, nil
		if e.pages.discarded {
			e.berrBell()
		}
		s.pendingOutput = nil
		e.clearInterrupt()
	}
	var msgs []string
	if err != nil && err != errSilent {
		for _, m := range strings.Split(err.Error(), "\n") {
			switch {
			case m == "" || quit && m == q.Error():
			case strings.HasSuffix(m, pendingDiscardedMsg) && !s.opts.Bool("verbose"):
				e.berrBell()
			default:
				msgs = append(msgs, m)
			}
		}
	}
	if n := len(msgs); n > 0 {
		e.queueMsg()
		for _, m := range msgs[:n-1] {
			e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: MsgError})
		}
		s.msg, s.msgKind = msgs[n-1], MsgError
	}
	if s.msg != "" || len(e.msgQueue) > 0 || len(s.pendingOutput) > 0 || s.marea != nil {
		e.exResolve(s, swEx)
		e.colonMsg = s.msg
	}
	if quit {
		e.afterColonMsg(MsgError, q.Error())
	}
	e.viReport()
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
//
// The case escapes follow the split rule (D090): nvi's re_sub keeps one
// conversion state that each escape overwrites; govi differs in one place.
//   - A mode (\U \L) after a pending one-shot (\u \l) keeps both, so
//     \u\Lbar gives Bar and the capitalize idiom \u\L& works (nvi: bar).
//   - A one-shot after a mode ends the mode, as nvi: \Ubar\ubaz gives BARBaz
//     and \L\uXX\E! gives XX!.
//   - \e and \E end both a mode and a pending one-shot, as nvi.
//   - A one-shot after a one-shot, or a mode after a mode, replaces it.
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
				caseMode = 0
			case n == 'U', n == 'L':
				caseMode = n
			case n == 'E', n == 'e':
				caseMode = 0
				oneShot = 0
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

	// "The global commands always set the previous context mark" (nvi
	// ex_g_setup), whatever their addresses.
	e.setPrevContext(s.cursor, Pos{}, absAlways)

	// Collect matching lines first (by current number), then run the command on
	// each. The matches are tracked in s.gMarks so the line-edit primitives keep
	// them in sync no matter where a body command (delete, copy, move) adds or
	// removes lines -- nvi flags each matched line and follows the flag, so a
	// command that inserts elsewhere (e.g. t$) does not mistrack later matches.
	var matches []int64 // becomes the list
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

	// Run the whole global as one undo group: nvi undoes an entire :g with a
	// single u. beginChange/endChange nest, so the per-line sub-commands collapse
	// into this one change set.
	e.beginChange()
	return e.globalRun(cmd, 0)
}

// globalRun runs the :g body on the matched lines from the i'th on. A body
// that waits for :s///c answers stops the run; it goes on with the next
// line when the session is over (D384), as nvi's :g, which waits inside the
// :s, does.
func (e *Engine) globalRun(cmd string, i int) error {
	s := e.scr
	// keepCol is the cursor's column while the matched line is too short for
	// it: nvi leaves sp->cno alone from line to line, so ":g/x/d" from column
	// 12 ends in column 12 even if a matched line has 8 characters (D587).
	keepCol := s.cursor.Col
	for ; i < s.gMarks.Len(); i++ {
		if e.Interrupted() {
			return e.globalEnd(s, errInterrupted) // keep the body commands already run (nvi)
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
		s.cursor = Pos{Line: target, Col: keepCol}
		s.clampCursor()
		col := s.cursor.Col
		err := e.exExecute(cmd)
		if c := s.cursor.Col; c > col || c < col && c != max(s.lineLen(s.cursor.Line)-1, 0) {
			keepCol = c // the body moved it, not just onto a shorter line
		}
		if sc := s.subConfirm; sc != nil {
			next := i + 1
			sc.then = append(sc.then, func(err error) error {
				if err != nil {
					return e.globalEnd(s, e.withDiscard(err))
				}
				return e.globalRun(cmd, next)
			})
			return nil
		}
		if err != nil {
			// The body's failure discards the rest of the :global.
			e.gBodyFailed = true
			if e.pageQuit() {
				e.pages.discarded = true
			}
			return e.globalEnd(s, e.withDiscard(err))
		}
	}
	// nvi's final cursor is the line of the last insert/delete a body command
	// performed (or the last visited match if none), clamped to the last line
	// when that line is gone (ex.c range_lno fixup).
	if ln := s.gLastEdit; ln != 0 {
		if n := s.lineCount(); ln > n {
			ln = n
		}
		s.cursor = Pos{Line: ln, Col: keepCol}
		s.clampCursor()
	}
	return e.globalEnd(s, nil)
}

// globalEnd ends the :g that runs on s: its undo group closes and its
// marks go.
func (e *Engine) globalEnd(s *screen, err error) error {
	e.endChange()
	s.gMarks, e.inGlobal = nil, false
	return err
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

// storeSplitLine replaces line lno with the
// pieces of a substitution result split at its newlines. As nvi does
// (ex_subst.c: db_insert of each piece before lno, then db_set of the last),
// every piece but the last is inserted before lno and the original line keeps
// the last piece, so its marks move to the last piece and a running :g ends
// on the last inserted line.
func (s *screen) storeSplitLine(lno int64, segs [][]rune) {
	n := int64(len(segs) - 1)
	for i := int64(0); i < n; i++ {
		s.insertLine(lno+i, segs[i])
	}
	s.setLine(lno+n, segs[n])
	if n > 0 && lno+n == s.store.Lines() {
		// To the user the last piece is the new line, as it is after a <CR>
		// typed there, and a new line has a newline (undo.Log.NoEOL).
		s.log.NoEOL = false
	}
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

// readFileLinesN reads path and splits it into lines, dropping a single
// trailing newline (matching how files load into the buffer). It also returns
// the number of bytes read, newlines left out (nvi ex_readfp's character
// count). A ^C stops the read of a named pipe, which can wait for ever.
func (e *Engine) readFileLinesN(path string) ([]buffer.Image, int64, error) {
	// nvi ex_read (ex/ex_read.c): "Historically, vi did not permit reads from
	// non-regular files, nor did it distinguish between "read !" and "read!",
	// so there was no way to "force" it."
	var w buffer.LineWriter
	if fi, err := os.Stat(path); err == nil && !fi.Mode().IsRegular() {
		if fi.Mode()&os.ModeNamedPipe == 0 {
			return nil, 0, fmt.Errorf("Only regular files and named pipes may be read")
		}
		b, err := e.readFIFO(path)
		if err != nil {
			return nil, 0, err
		}
		w.Write(b)
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, 0, err
		}
		defer f.Close()
		if _, err := io.Copy(&w, f); err != nil {
			return nil, 0, err
		}
	}
	lines, chars := w.Lines()
	return lines, chars, nil
}
