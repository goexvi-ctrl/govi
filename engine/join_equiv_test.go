package engine

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"govi/engine/mark"
)

// :join and J used to join one pair of lines at a time, re-copying (and
// logging for undo) the growing line once per joined line, which made
// ":%j" on a large file quadratic. They now build the joined line once
// (screen.joinRange). These tests keep the pairwise implementations from
// before the change (with the per-pair text rule since brought in line with
// nvi's ex_join.c, joinPairRule) as the reference and check that the new
// code leaves the same buffer, cursor, marks, :g line list, and the same
// result for u and a second u (redo), over randomized inputs.

// exJoinPairwise is exJoin as it was before joinRange.
func (e *Engine) exJoinPairwise(c *exCmd) error {
	l1, l2, err := e.joinRangeOf(c)
	if err != nil {
		return err
	}
	s := e.scr
	e.beginChange()
	joinCol := 0
	if l1 == l2 { // a one-line range: nvi ex_join rewrites non-empty lines only
		joinCol = max(s.lineLen(l1)-1, 0)
		if ln := s.lineRunes(l1); len(ln) > 0 {
			s.setLine(l1, cloneR(ln))
		}
	}
	for first := true; l1 < l2; first = false {
		a := cloneR(s.lineRunes(l1))
		b, sep, skip := joinPairRule(a, s.lineRunes(l1+1), c.force)
		if skip {
			if first && len(a) > 0 {
				joinCol = len(a) - 1
			}
		} else if len(sep) > 0 {
			joinCol = len(a) // the inserted blank
		} else if len(a) > 0 {
			joinCol = len(a) - 1 // last char of the first part
		} else {
			joinCol = 0
		}
		s.setLine(l1, append(append(a, sep...), b...))
		s.deleteLine(l1 + 1)
		l2--
	}
	e.endChange()
	s.cursor = Pos{Line: clampLine(s, l1), Col: joinCol}
	s.clampCursor()
	return nil
}

// joinLinesPairwise is joinLines (J) as it was before joinRange.
func (e *Engine) joinLinesPairwise(m *vimode) {
	s := e.scr
	joins := 1
	if m.haveCount && m.count > 1 {
		joins = m.count - 1
	}
	m.count, m.haveCount = 0, false

	if s.cursor.Line >= s.store.Lines() {
		s.msg, s.msgKind = "No following lines to join", MsgError
		return
	}
	e.beginChange()
	for k := 0; k < joins; k++ {
		if s.cursor.Line >= s.store.Lines() {
			break
		}
		a := cloneR(s.lineRunes(s.cursor.Line))
		b, sep, skip := joinPairRule(a, s.lineRunes(s.cursor.Line+1), false)
		// On the first blank of the separator (D025), else on the last
		// character before the join.
		joinCol := len(a) - 1
		if len(sep) > 0 {
			joinCol = len(a)
		}
		if joinCol < 0 {
			joinCol = 0
		}
		nl := append(append(a, sep...), b...)
		s.setLine(s.cursor.Line, nl)
		s.deleteLine(s.cursor.Line + 1)
		if !skip || k == 0 {
			s.cursor.Col = joinCol
		}
	}
	e.endChange()
	s.clampCursor()
	m.changed = true
}

// joinPairRule is nvi's rule (ex/ex_join.c) for joining line b onto the
// text a joined so far: it returns what to append (sep, then b) and whether b
// was an empty line, which adds nothing and leaves the cursor column alone.
func joinPairRule(a, b []rune, force bool) (rest, sep []rune, skip bool) {
	if len(b) == 0 {
		return nil, nil, true
	}
	strip := func(b []rune) []rune {
		i := 0
		for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
			i++
		}
		return b[i:]
	}
	switch {
	case force || len(a) == 0 || b[0] == ')':
		return b, nil, false
	case a[len(a)-1] == ' ' || a[len(a)-1] == '\t':
		return strip(b), nil, false
	}
	if ch := a[len(a)-1]; ch == '.' || ch == '?' || ch == '!' {
		return strip(b), []rune{' ', ' '}, false
	}
	return strip(b), []rune{' '}, false
}

// joinPool is the material random join inputs are made of: empty and
// blank-only lines, trailing and leading blanks, sentence ends, lines
// starting with ')', tabs and non-ASCII.
var joinPool = []string{
	"", "", " ", "  ", "\t", " \t ",
	"foo", "foo bar", "end.", "why?", "wow!", "a.b", "x.", "?",
	"  lead", "\tlead tab", " \t mixed", ")", ")paren", "  ) after blanks",
	"trail ", "trail\t", "dot. ", "q?\t", "héllo wörld", "日本語", "(open",
	"tab\tinside", "!", ".", " .", "x)", "   )",
}

func randJoinBuffer(rng *rand.Rand) string {
	n := 1 + rng.IntN(14)
	lines := make([]string, n)
	for i := range lines {
		lines[i] = joinPool[rng.IntN(len(joinPool))]
		if rng.IntN(6) == 0 {
			lines[i] += joinPool[rng.IntN(len(joinPool))]
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// joinState is everything a join can observably change.
type joinState struct {
	buf       string
	cursor    Pos
	marks     string
	gMarks    []int64
	gLastEdit int64
	modified  bool
}

func captureJoinState(e *Engine) joinState {
	s := e.scr
	var mk []string
	for _, name := range s.marks.Names() {
		m, _ := s.marks.Get(name)
		mk = append(mk, fmt.Sprintf("%c=%d.%d/%v", name, m.Line, m.Col, m.Deleted))
	}
	slices.Sort(mk)
	return joinState{
		buf:       bufText(e),
		cursor:    s.cursor,
		marks:     strings.Join(mk, " "),
		gMarks:    s.gMarks.Lines(),
		gLastEdit: s.gLastEdit,
		modified:  s.modified,
	}
}

func (a joinState) diff(b joinState) string {
	var d []string
	if a.buf != b.buf {
		d = append(d, fmt.Sprintf("buffer %q vs %q", a.buf, b.buf))
	}
	if a.cursor != b.cursor {
		d = append(d, fmt.Sprintf("cursor %v vs %v", a.cursor, b.cursor))
	}
	if a.marks != b.marks {
		d = append(d, fmt.Sprintf("marks %q vs %q", a.marks, b.marks))
	}
	if !slices.Equal(a.gMarks, b.gMarks) || a.gLastEdit != b.gLastEdit {
		d = append(d, fmt.Sprintf(":g lines %v/%d vs %v/%d", a.gMarks, a.gLastEdit, b.gMarks, b.gLastEdit))
	}
	if a.modified != b.modified {
		d = append(d, fmt.Sprintf("modified %v vs %v", a.modified, b.modified))
	}
	return strings.Join(d, "; ")
}

// setupJoinPair opens two engines on the same content with the same marks,
// cursor and (optionally) :g line list.
func setupJoinPair(t *testing.T, rng *rand.Rand, content string) (*Engine, *Engine) {
	t.Helper()
	ref, _, _ := newTestEngine(t, content)
	got, _, _ := newTestEngine(t, content)
	n := ref.scr.lineCount()
	cur := Pos{Line: 1 + rng.Int64N(n)}
	cur.Col = rng.IntN(ref.scr.lineLen(cur.Line) + 1)
	var gm []int64
	if rng.IntN(3) == 0 {
		for k := rng.IntN(6); k >= 0; k-- {
			gm = append(gm, 1+rng.Int64N(n))
		}
		// A :g list is in line order, one entry per line.
		slices.Sort(gm)
		gm = slices.Compact(gm)
	}
	for _, e := range []*Engine{ref, got} {
		e.scr.cursor = cur
		e.scr.clampCursor()
	}
	// Marks: identical random placement on both engines.
	for _, name := range "abcdeABx" {
		if rng.IntN(3) == 0 {
			continue
		}
		ln := 1 + rng.Int64N(n)
		col := rng.IntN(ref.scr.lineLen(ln) + 1)
		for _, e := range []*Engine{ref, got} {
			e.scr.marks.Set(name, mark.Mark{Line: ln, Col: col})
		}
	}
	if gm != nil {
		ref.scr.gMarks, got.scr.gMarks = newGLines(gm), newGLines(gm)
	}
	return ref, got
}

// checkUndoRedo presses u twice on both engines (undo, then nvi's toggling u
// redoes) and compares after each.
func checkUndoRedo(t *testing.T, what string, ref, got *Engine) {
	t.Helper()
	ref.scr.gMarks, got.scr.gMarks = nil, nil
	// The joins ran outside a command, so nothing reported their counts;
	// drop them (only joinRange counts, so the reports would differ).
	ref.scr.modRpt()
	got.scr.modRpt()
	for _, step := range []string{"u", "u (redo)"} {
		ref.Input(KeyEvent{Rune: 'u'})
		got.Input(KeyEvent{Rune: 'u'})
		if d := captureJoinState(ref).diff(captureJoinState(got)); d != "" {
			t.Fatalf("%s: after %s: pairwise vs joinRange: %s", what, step, d)
		}
	}
}

func TestExJoinMatchesPairwise(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	for iter := 0; iter < 1500; iter++ {
		content := randJoinBuffer(rng)
		ref, got := setupJoinPair(t, rng, content)
		n := ref.scr.lineCount()
		c := exCmd{force: rng.IntN(3) == 0}
		switch rng.IntN(4) {
		case 0: // no address: current line
		case 1:
			c.addrCount = 1
			c.addr1 = 1 + rng.Int64N(n)
			c.addr2 = c.addr1
		default:
			c.addrCount = 2
			c.addr1 = 1 + rng.Int64N(n)
			c.addr2 = c.addr1 + rng.Int64N(n-c.addr1+1)
		}
		if rng.IntN(3) == 0 {
			// A count, possibly reaching past the end (an error).
			c.arg = fmt.Sprint(1 + rng.IntN(int(n)+3))
		}
		what := fmt.Sprintf("iter %d: %q :%d,%d(%d)j%s %s", iter, content, c.addr1, c.addr2, c.addrCount, map[bool]string{true: "!"}[c.force], c.arg)
		c1, c2 := c, c
		err1 := ref.exJoinPairwise(&c1)
		err2 := got.exJoin(&c2)
		if fmt.Sprint(err1) != fmt.Sprint(err2) {
			t.Fatalf("%s: error %v vs %v", what, err1, err2)
		}
		if d := captureJoinState(ref).diff(captureJoinState(got)); d != "" {
			t.Fatalf("%s: pairwise vs joinRange: %s", what, d)
		}
		if err1 == nil {
			checkUndoRedo(t, what, ref, got)
		}
		dropRecovery(ref, got)
	}
}

func TestViJoinMatchesPairwise(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	for iter := 0; iter < 1500; iter++ {
		content := randJoinBuffer(rng)
		ref, got := setupJoinPair(t, rng, content)
		n := int(ref.scr.lineCount())
		count, have := 0, rng.IntN(3) != 0
		if have {
			count = rng.IntN(n + 4) // 0 and 1 join once; may reach past the end
		}
		what := fmt.Sprintf("iter %d: %q at %v count %d/%v", iter, content, ref.scr.cursor, count, have)
		ref.vi.count, ref.vi.haveCount = count, have
		got.vi.count, got.vi.haveCount = count, have
		ref.joinLinesPairwise(ref.vi)
		got.joinLines(got.vi)
		if ref.vi.changed != got.vi.changed {
			t.Fatalf("%s: changed %v vs %v", what, ref.vi.changed, got.vi.changed)
		}
		ref.vi.changed, got.vi.changed = false, false
		if d := captureJoinState(ref).diff(captureJoinState(got)); d != "" {
			t.Fatalf("%s: pairwise vs joinRange: %s", what, d)
		}
		checkUndoRedo(t, what, ref, got)
		dropRecovery(ref, got)
	}
}

// dropRecovery deletes the engines' recovery files. Thousands of engines that
// never quit would otherwise leave thousands of them, which every later Open
// scans.
func dropRecovery(es ...*Engine) {
	for _, e := range es {
		e.removeRecovery()
	}
}

// TestJoinLargeIsLinear joins 20,000 lines with :%j and J. Joining pairwise
// copied the growing line per joined line: about 20,000^2/2 runes, gigabytes.
func TestJoinLargeIsLinear(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&b, "  line %d of the quick brown fox.\n", i)
	}
	want := func(e *Engine) {
		t.Helper()
		if got := e.scr.lineCount(); got != 1 {
			t.Fatalf("after join: %d lines", got)
		}
		if l := e.scr.lineView(1); !strings.HasPrefix(string(l), "  line 0 of the quick brown fox.  line 1 of") ||
			!strings.HasSuffix(string(l), "fox.  line 19999 of the quick brown fox.") {
			t.Fatalf("joined line: %.80q ... ", string(l))
		}
		drive(e, "u")
		if got := bufText(e) + "\n"; got != b.String() {
			t.Fatalf("u after a 20000-line join did not restore the buffer")
		}
	}
	e, _, _ := newTestEngine(t, b.String())
	typeColon(e, "%j")
	want(e)
	e, _, _ = newTestEngine(t, b.String())
	drive(e, "20000J")
	want(e)
}
