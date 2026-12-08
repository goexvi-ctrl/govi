package engine

import (
	"fmt"
	"strings"
	"testing"
)

// f1 is the motion fixture of NVI_OPERATIONS_DIVERGENCES.md.
const vimiscF1 = "alpha beta, gamma.delta\n\tTabbed (paren [br] {cb}) x\n\n  indented  word   \n" +
	"foo.  Bar baz?  Quux! end\n\n   \nlast)  line  ((unm\nx\n"

// TestBarScreenColumn covers D067: the count of | is a screen column (nvi
// vi/v_left.c v_ncol uses vs_colpos), so a column inside a tab lands on the
// tab, and the sticky column is the tab's. As an operator target | fails
// when the cursor would not move. Expected results are nvi's.
func TestBarScreenColumn(t *testing.T) {
	for _, c := range []struct {
		keys string
		line int64
		col  int
		want string // the changed line 2, or "" for unchanged
	}{
		{"j3|", 2, 0, ""},
		{"j5|", 2, 0, ""},
		{"j2|", 2, 0, ""},
		{"j9|", 2, 1, ""},
		{"j10|", 2, 2, ""},
		{"j3|k", 1, 7, ""},
		{"3j2|jk", 4, 1, ""},
		{"j3|x", 2, 0, "Tabbed (paren [br] {cb}) x"},
		{"jwd3|", 2, 0, "Tabbed (paren [br] {cb}) x"},
		{"jd3|", 2, 0, ""},
		{"jwhd12|", 2, 0, "bed (paren [br] {cb}) x"},
		{":set list\rj2|x", 2, 0, "Tabbed (paren [br] {cb}) x"},
		{":set nu\rj3|x", 2, 0, "Tabbed (paren [br] {cb}) x"},
	} {
		e, _, _ := newTestEngine(t, vimiscF1)
		drive(e, c.keys)
		curAt(t, e, c.line, c.col, c.keys)
		want := c.want
		if want == "" {
			want = "\tTabbed (paren [br] {cb}) x"
		}
		if got := string(e.scr.lineRunes(2)); got != want {
			t.Errorf("%s: line 2 = %q, want %q", c.keys, got, want)
		}
	}
	// A wrapped line: column 46 of a 40-column screen is inside the tab.
	e, _, _ := newTestEngine(t, "abcdefghijklmnopqrstuvwxyz0123456789ABCDEF\tKL\n")
	drive(e, "46|x")
	if got := bufText(e); got != "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFKL" {
		t.Errorf("46|x on a wrapped line: got %q", got)
	}
	// The failures nvi reports with verbose set.
	for _, c := range []struct{ keys, msg string }{
		{"d1|", "Already in the first column"},
		{"jd3|", "No cursor movement made"},
	} {
		e, _, _ := newTestEngine(t, vimiscF1)
		e.exExecute("set verbose")
		drive(e, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%s: message %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
}

// TestParagraphFormFeed covers D262: in text, nvi's { and } also stop at a
// line starting with ^L (vi/v_paragraph.c INTEXT_CHECK); the line counts as
// one boundary and the scan stays in text. Expected results are nvi's.
func TestParagraphFormFeed(t *testing.T) {
	const ff4 = "a\n\fb\nc\nd\n"
	const ff7 = "a\n\fb\nc\n\nd\n\fe\nf\n"
	for _, c := range []struct {
		initial, keys, want string
		line                int64
		col                 int
	}{
		{ff4, "}", "a\n\fb\nc\nd", 2, 0},
		{ff4, "d}", "\fb\nc\nd", 1, 0},
		{ff7, "2}", ff7[:len(ff7)-1], 5, 0},
		{ff7, "3}", ff7[:len(ff7)-1], 7, 0},
		{ff4, "G{", "a\n\fb\nc\nd", 2, 0},
		{ff7, "G2{", ff7[:len(ff7)-1], 3, 0},
		{ff7, "G3{", ff7[:len(ff7)-1], 1, 0},
		{"a\n\n\fb\nc\nd\n", "j}", "a\n\n\fb\nc\nd", 5, 0},
		{"a\n\f\n\f\nc\nd\n", "}}", "a\n\f\n\f\nc\nd", 3, 0},
		{"a\n\f\n\f\nc\nd\n", "G{{", "a\n\f\n\f\nc\nd", 2, 0},
		{"a\nb\fc\nd\n", "}", "a\nb\fc\nd", 3, 0},
		{ff4, "Gd{", "a\nd", 2, 0},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%q %s: got %q, want %q", c.initial, c.keys, got, c.want)
		}
		curAt(t, e, c.line, c.col, c.keys)
	}
}

// TestTildeBufferUsage covers D157's buffer sub-case: ~ takes no buffer, as
// the plain command and as the tildeop operator (nvi vi/vi.c v_cmd: no
// V_OBUF), so "a~ reports usage, nothing changes, and the keys after it run
// as new commands. Expected results are nvi's.
func TestTildeBufferUsage(t *testing.T) {
	const fx = "alpha beta gamma\nline two\nthree\n"
	for _, c := range []struct {
		tildeop         bool
		keys, want, msg string
		col             int
	}{
		{true, "\"a~w", "alpha beta gamma\nline two\nthree", "", 6},
		{true, "\"a~", "alpha beta gamma\nline two\nthree", "Usage: [count]~[count]motion", 0},
		{true, "\"a3~w", "alpha beta gamma\nline two\nthree", "", 6},
		{true, "\"a~~w", "ALPHA beta gamma\nline two\nthree", "", 0},
		{false, "\"a~", "alpha beta gamma\nline two\nthree", "Usage: [count]~", 0},
		{false, "3\"a~", "alpha beta gamma\nline two\nthree", "Usage: [count]~", 0},
		{false, "\"a3~x", "lpha beta gamma\nline two\nthree", "", 0},
	} {
		e, _, _ := newTestEngine(t, fx)
		if c.tildeop {
			e.exExecute("set tildeop")
		}
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: got %q, want %q", c.keys, got, c.want)
		}
		curAt(t, e, 1, c.col, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%s: message %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
}

// TestExCommandSetsStickyColumn covers D275: after a colon command the
// cursor's column becomes the sticky column (nvi vi/v_ex.c v_ex_done sets
// VM_RCM_SET), so a following j / k does not go back to the column from
// before the command. Expected results are nvi's.
func TestExCommandSetsStickyColumn(t *testing.T) {
	const fx = "abcdefghij\nabcdefghijklmnop\nx\nabcdefghijklmnop\nabcdefghijklmnopqrstuvw\n   indented line\n"
	for _, c := range []struct {
		keys string
		line int64
		col  int
	}{
		{"ll:3\rj", 4, 0},
		{"5l:5\rj", 6, 0},
		{"7l:6\rk", 5, 3},
		{"$:.\rj", 2, 9},
		{"$:set ai\rj", 2, 9},
		{"9ljj:s/x/y/\rj", 4, 0},
	} {
		e, _, _ := newTestEngine(t, fx)
		drive(e, c.keys)
		curAt(t, e, c.line, c.col, c.keys)
	}
}

// TestSetLinesColumnsResizes covers D142: setting lines or columns lays the
// screen out at that size (nvi cl_optchange restarts the screen; vi/vi.c
// v_init sizes it from O_LINES and O_COLUMNS), f_lines makes ^D scroll
// (lines - 1) / 2, the values stay set and listed as changed, and the next
// terminal resize sets them back.
func TestSetLinesColumnsResizes(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "line %d text\n", i)
	}
	e, _, _ := newTestEngine(t, b.String()) // a 10x40 screen: 11 lines
	e.exExecute("set lines=8 columns=30")
	if e.scr.rows != 7 || e.scr.cols != 30 {
		t.Fatalf("screen %dx%d, want 7x30", e.scr.rows, e.scr.cols)
	}
	if e.scr.opts.Int("lines") != 8 || e.scr.opts.Int("columns") != 30 || e.scr.opts.Int("window") != 7 {
		t.Errorf("lines=%d columns=%d window=%d, want 8 30 7",
			e.scr.opts.Int("lines"), e.scr.opts.Int("columns"), e.scr.opts.Int("window"))
	}
	if out := strings.Join(e.optsDump(optsChanged, nil), "\n"); !strings.Contains(out, "lines=8") || !strings.Contains(out, "columns=30") {
		t.Errorf(":set does not list lines and columns as changed:\n%s", out)
	}
	drive(e, "\x04")
	if top := e.scr.top; top != 4 {
		t.Errorf("^D after lines=8: top line %d, want 4", top)
	}
	// lines=1 still leaves one text row.
	e.exExecute("set lines=1")
	if e.scr.rows != 1 || e.scr.opts.Int("lines") != 1 {
		t.Errorf("lines=1: rows %d, lines=%d", e.scr.rows, e.scr.opts.Int("lines"))
	}
	e.Resize(10, 40)
	if e.scr.opts.Int("lines") != 11 || e.scr.opts.Int("columns") != 40 {
		t.Errorf("after a terminal resize lines=%d columns=%d, want 11 40",
			e.scr.opts.Int("lines"), e.scr.opts.Int("columns"))
	}
}
