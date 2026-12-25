package engine

import (
	"testing"

	"govi/engine/register"
)

// Operator motions that end in column 0 of a later line (D001, D069, D213,
// D062). nvi backs an exclusive search or ` motion that ends in column 0 up
// to the end of the previous line, and makes it linewise when the start is
// at or before its line's first nonblank (vi/v_search.c v_correct,
// vi/v_mark.c bmark). The w motion of an operator never leaves the line of
// its last word (vi/v_word.c fword). % across lines is linewise when it
// covers whole lines (vi/v_match.c). The back-up applies to every operator,
// including > < and !, which use only the line numbers.

// TestOpWordLineEnd covers D001: dw / yw / >w on the last word of a line do
// not take the line break, even when the next line is indented.
func TestOpWordLineEnd(t *testing.T) {
	const a = "a b\n  c d\ne f\n"
	viCase(t, "wdw", a, "wdw", "a \n  c d\ne f")
	viCase(t, "d2w", a, "d2w", "\n  c d\ne f")
	viCase(t, "wywP", a, "wywP", "a bb\n  c d\ne f")
	viCase(t, "wdW", a, "wdW", "a \n  c d\ne f")
	viCase(t, "wdw j.", a, "wdwj.", "a \n c d\ne f")
	viCase(t, "w>w", a, "w>w", "\ta b\n  c d\ne f")
	viCase(t, "w<w", "\ta b\n\tc d\n", "w<w", "a b\n\tc d")
	viCase(t, "w2dw", "a b\n  c d\ne f\ng h\n", "w2dw", "a d\ne f\ng h")
	viCase(t, "wd3w", "a b\n  c d\ne f\ng h\n", "wd3w", "a \ne f\ng h")
	viCase(t, "motion fixture wdw", "abc def\n  ghi jkl\n", "wdw", "abc \n  ghi jkl")
	viCase(t, "wd2w across an empty line", "abc def\n\nx\n", "wd2w", "abc ")

	e, _, _ := newTestEngine(t, a)
	drive(e, "wdw")
	curAt(t, e, 1, 1, "cursor after wdw")
	if got := e.scr.regs.Get(0); len(got.Lines) != 1 || string(got.Lines[0].Unpack()) != "b" {
		t.Errorf("wdw register %q, want just \"b\"", got.Lines)
	}
}

// TestOpMarkColumn0 covers D069 (and the d-backquote-backquote case of D068):
// a backquote motion to a column-0 mark stops at the end of the previous
// line, linewise when the start is at or before the first nonblank.
func TestOpMarkColumn0(t *testing.T) {
	const a = "a b\n  c d\ne f\n"
	viCase(t, "majjd`a", a, "majjd`a", "e f")
	viCase(t, "jmajd`a backward", a, "jmajd`a", "a b\ne f")
	viCase(t, "majjy`aP", a, "majjy`aP", "a b\n  c d\na b\n  c d\ne f")
	viCase(t, "majjc`aX", a, "majjc`aX\x1b", "X\ne f")
	viCase(t, "majj>`a", a, "majj>`a", "\ta b\n\t  c d\ne f")
	viCase(t, "start past the nonblank stays charwise", a, "lmajjd`a", "a f")
	viCase(t, "mark not in column 0", a, "jjwmakkd`a", "a f")
	viCase(t, "5G3Gd``", "1\n2\n3\n4\n5\n6\n", "5G3Gd``", "1\n2\n5\n6")
	viCase(t, "5G3Gy``P", "1\n2\n3\n4\n5\n6\n", "5G3Gy``P", "1\n2\n3\n4\n3\n4\n5\n6")

	e, _, _ := newTestEngine(t, a)
	drive(e, "majjy`a")
	if got := e.scr.regs.Get(0); got.Kind != register.LineWise || len(got.Lines) != 2 {
		t.Errorf("y`a register kind %v lines %q, want 2 whole lines", got.Kind, got.Lines)
	}
}

// TestShiftSearchColumn0 covers D213: > and ! with a / ? or { motion that
// ends in column 0 leave the target line alone.
func TestShiftSearchColumn0(t *testing.T) {
	const b = "foo bar foo baz\nhello world\naaa bbb\none\ntwo\nthree\n"
	viCase(t, ">/aaa", b, ">/aaa\r", "\tfoo bar foo baz\n\thello world\naaa bbb\none\ntwo\nthree")
	viCase(t, "w>/aaa", b, "w>/aaa\r", "\tfoo bar foo baz\n\thello world\naaa bbb\none\ntwo\nthree")
	viCase(t, "G>?aaa", b, "G>?aaa\r", "foo bar foo baz\nhello world\n\taaa bbb\n\tone\n\ttwo\nthree")
	viCase(t, "w>/qux", "foo bar\nbaz\nqux\n", "w>/qux\r", "\tfoo bar\n\tbaz\nqux")
	const p = "One.  Two.\n\n\nThree.  Four.\nno period here\n\nFive.\n"
	viCase(t, "G>{", p, "G>{", p[:len(p)-1])
	viCase(t, "G>2{", p, "G>2{", "One.  Two.\n\n\n\tThree.  Four.\n\tno period here\n\nFive.")

	// b from column 0 is not backed up in nvi (vi/v_word.c bword), so > and
	// ! keep the cursor line.
	viCase(t, "jj>b", "a b\n  c d\ne f\n", "jj>b", "a b\n\t  c d\n\te f")

	// The cursor line is outside the range: nvi (ex/ex_shift.c) goes to the
	// first nonblank of the last line shifted.
	e, _, _ := newTestEngine(t, b)
	drive(e, "G>?aaa\r")
	curAt(t, e, 5, 1, "cursor after G>?aaa")

	e, _, _ = newTestEngine(t, b)
	drive(e, "!/aaa\rtr a-z A-Z\r")
	if got, want := bufText(e), "FOO BAR FOO BAZ\nHELLO WORLD\naaa bbb\none\ntwo\nthree"; got != want {
		t.Errorf("!/aaa: got %q, want %q", got, want)
	}
	e, _, _ = newTestEngine(t, "a b\n  c d\ne f\n")
	drive(e, "w!wtr a-z A-Z\r")
	if got, want := bufText(e), "A B\n  c d\ne f"; got != want {
		t.Errorf("w!w: got %q, want %q", got, want)
	}
}

// TestMatchWholeLines covers D062: d% / y% / c% over whole lines are linewise.
func TestMatchWholeLines(t *testing.T) {
	const c = "if x\n{\n  y\n}\nz\n"
	viCase(t, "2Gd%", c, "2Gd%", "if x\nz")
	viCase(t, "4Gd% backward", c, "4Gd%", "if x\nz")
	viCase(t, "2Gy%P", c, "2Gy%P", "if x\n{\n  y\n}\n{\n  y\n}\nz")
	viCase(t, "4Gy%P backward", c, "4Gy%P", "if x\n{\n  y\n}\n{\n  y\n}\nz")
	viCase(t, "2Gd%p", c, "2Gd%p", "if x\nz\n{\n  y\n}")
	viCase(t, "2Gc%X", c, "2Gc%X\x1b", "if x\nX\nz")
	viCase(t, "indented, trailing blanks", "if x\n  {\n  y\n  }  \nz\n", "2Gd%", "if x\nz")
	viCase(t, "parens", "a\n( b\nc )\nd\n", "2Gd%", "a\nd")
	viCase(t, "d%.", "{\n}\n{\n}\nx\n", "d%.", "x")
	// Not whole lines: text before the start or after the end.
	viCase(t, "text before", "if x\na {\n  y\n}\nz\n", "2G$d%", "if x\na \nz")
	viCase(t, "text after", "if x\n{\n  y\n} x\nz\n", "2Gd%", "if x\n x\nz")

	e, _, _ := newTestEngine(t, c)
	drive(e, "2Gd%")
	curAt(t, e, 2, 0, "cursor after 2Gd%")
}
