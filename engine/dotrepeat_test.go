package engine

import (
	"fmt"
	"strings"
	"testing"
)

// dotCases runs keys on initial and compares the buffer with want.
func dotCases(t *testing.T, cases []struct{ initial, keys, want string }) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("keys %q: buffer %q, want %q", c.keys, got, c.want)
		}
	}
}

func numberedLines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// firstLineOf returns the buffer's first line.
func firstLineOf(e *Engine) string {
	return strings.SplitN(bufText(e), "\n", 2)[0]
}

// D011: a count given to '.' replaces the dot command's count and is kept
// for later dots (nvi vi/vi.c v_cmd: dp->count = vp->count).
func TestDotNewCountIsKept(t *testing.T) {
	alpha := "a1 b2 c3 d4 e5 f6 g7 h8 i9 j0 k1 l2 m3 n4 o5 p6\n"
	dotCases(t, []struct{ initial, keys, want string }{
		{alpha, "x3..", "3 d4 e5 f6 g7 h8 i9 j0 k1 l2 m3 n4 o5 p6"},
		{alpha, "dw3..", "h8 i9 j0 k1 l2 m3 n4 o5 p6"},
		{"1\n2\n3\n4\n5\n6\n7\n8\n9\n", "2dd3..", "9"},
		// Explicit counts on every dot already matched.
		{alpha, "3dw..", "j0 k1 l2 m3 n4 o5 p6"},
		{alpha, "2dw3.2.", "h8 i9 j0 k1 l2 m3 n4 o5 p6"},
		// A register before the count is kept, and a count after it is
		// replaced rather than multiplied.
		{"a b c d e f g\n", "\"a2dw3.", "f g"},
		// Counted insert: the new count is kept for the next dot.
		{"abc\n", "3ix\x1b2..", "xxxxxxxabc"},
		{"abc\n", "ix\x1b3..", "xxxxxxxabc"},
	})
}

// D012: a count on '.' replaces the motion count instead of multiplying it
// (nvi vi/vi.c: DOTMOTION->count = 1 when '.' has a count).
func TestDotCountReplacesMotionCount(t *testing.T) {
	cases := []struct {
		keys, top string
	}{
		{"d2j3.", "line 8"},
		{"2d2j3.", "line 10"},
		{"2d2j3.4.", "line 15"},
		{"d2j3..", "line 12"},
		// No count on the dot keeps the original counts.
		{"d2j.", "line 7"},
		{"2d2j.", "line 11"},
		{"2dd3.", "line 6"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, numberedLines(100))
		drive(e, c.keys)
		if got := firstLineOf(e); got != c.top {
			t.Errorf("keys %q: top line %q, want %q", c.keys, got, c.top)
		}
	}
	words := "alpha beta gamma delta\nthree four five six\nseven eight nine ten\na b c d e f\ng h i j k l\n"
	dotCases(t, []struct{ initial, keys, want string }{
		{words, "d2w1.", "delta\nthree four five six\nseven eight nine ten\na b c d e f\ng h i j k l"},
		{words, "d3l2.", " beta gamma delta\nthree four five six\nseven eight nine ten\na b c d e f\ng h i j k l"},
		{words, "c2wX\x1b.", "X delta\nthree four five six\nseven eight nine ten\na b c d e f\ng h i j k l"},
		{words, ">2j2.", "\t\talpha beta gamma delta\n\t\tthree four five six\n\t\tseven eight nine ten\na b c d e f\ng h i j k l"},
		{words, "2>2j3.", "\t\talpha beta gamma delta\n\t\tthree four five six\n\t\tseven eight nine ten\n\t\ta b c d e f\n\tg h i j k l"},
		// D ignores a typed count but repeats as d$, which takes one.
		{words, "wD3.", "alpha\na b c d e f\ng h i j k l"},
	})
}

// D013: y sets dot and U does not (nvi vi/v_cmd.c: V_DOT on y, not on U).
func TestDotYankAndLineUndo(t *testing.T) {
	dotCases(t, []struct{ initial, keys, want string }{
		{"abc def\nghi jkl\n", "xyy.", "bc def\nghi jkl"},
		{"abc def\nghi jkl\n", "dwyw.", "def\nghi jkl"},
		{"abc def\nghi jkl\n", "ddyy.", "ghi jkl"},
		{"abc def\nghi jkl\n", "xxU.", "bc def\nghi jkl"},
		{"abc def\nghi jkl\n", "xU.", "bc def\nghi jkl"},
		// '.' after an undo still steps the undo.
		{"abc def\nghi jkl\n", "xxu.", "abc def\nghi jkl"},
	})
	// "yy." yanks again: the register follows the cursor line.
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	drive(e, "yyj.P")
	if got := bufText(e); got != "one\ntwo\ntwo" {
		t.Errorf("yyj.P: buffer %q", got)
	}
}

// D014: '.' repeats ! with the last bang command, without prompting (nvi
// vi/v_ex.c v_filter, VC_ISDOT).
func TestDotRepeatsFilter(t *testing.T) {
	dotCases(t, []struct{ initial, keys, want string }{
		{"a b\nc d\n", "!!tr a-z A-Z\rj.", "A B\nC D"},
		{"a\nb\nc\nd\n", "!jsort -r\rjj.", "b\na\nd\nc"},
		// The last bang command is the one '.' runs, even a later :!
		// (here true, which empties the line's output).
		{"a b\nc d\n", "!!tr a-z A-Z\r:!true\r\rj.", "A B"},
	})
	e, _, _ := newTestEngine(t, "a b\nc d\n")
	drive(e, "!!tr a-z A-Z\rj.")
	if e.scr.mode != ModeCommand {
		t.Errorf("after j.: mode %v, want command mode (no ! prompt)", e.scr.mode)
	}
}

// D014: !n and !N run the last bang command over the lines to the next match,
// without prompting (nvi vi/v_ex.c v_filter).
func TestFilterSearchRepeat(t *testing.T) {
	const text = "a\nb\nc1\nd\ne1\n"
	dotCases(t, []struct{ initial, keys, want string }{
		{text, "!!tr a-z A-Z\r/1\r1G!n", "A\nB\nC1\nd\ne1"},
		{text, "!!tr a-z A-Z\r/1\rG!N", "A\nb\nC1\nD\ne1"},
		// The last command may be a :!, and '.' runs it again.
		{text, "/1\r1G:!echo Z1\r\r!nj.", "Z1\nZ1"},
		{text, "!!tr a-z A-Z\r/1\r1G!n4G.", "A\nB\nC1\nD\nE1"},
		{text, "!!tr a-z A-Z\r/1\r1G!nu", "A\nb\nc1\nd\ne1"},
		// A command that exits nonzero has still run: a map goes on.
		{text, ":map X !njx\r!!cat;false\r/1\r1GX", "a\n\nc1\nd\ne1"},
		{text, ":map X .jx\r!!cat;false\rX", "a\n\nc1\nd\ne1"},
		// The keys after it are commands.
		{text, "!!cat\r/1\r1G!nx", "\nb\nc1\nd\ne1"},
		// !/ searches for the same pattern and still prompts.
		{text, "!!cat\r/1\r1G!/\rtr a-z A-Z\r", "A\nB\nC1\nd\ne1"},
	})
	// With no command yet it fails, and changes nothing.
	e, _, _ := newTestEngine(t, text)
	drive(e, "/1\r1G!n")
	if got := e.scr.msg; got != `No previous command to replace "!"` {
		t.Errorf("!n with no last command: message %q", got)
	}
	if got := bufText(e); e.scr.mode != ModeCommand || got+"\n" != text {
		t.Errorf("!n with no last command: mode %v, buffer %q", e.scr.mode, got)
	}
}

// D212: '.' repeats an operator with a search motion, searching with the last
// RE in the same direction and no offset (nvi vi/v_search.c v_exaddr,
// VC_ISDOT), without prompting.
func TestDotRepeatsSearchMotion(t *testing.T) {
	srch := "aa bb aa bb aa bb aa\nsecond\nthird\n"
	dotCases(t, []struct{ initial, keys, want string }{
		{srch, "d/bb\r.", "bb aa bb aa\nsecond\nthird"},
		{srch, "d/bb\r..", "bb aa\nsecond\nthird"},
		{srch, "$d?bb\r.", "aa bb aa a\nsecond\nthird"},
		{srch, "/bb\r0dn.", "bb aa bb aa\nsecond\nthird"},
		{srch, "c/bb\rXY\x1bw.", "XYbb XYbb aa bb aa\nsecond\nthird"},
		{srch, "d/bb\r2.", "bb aa bb aa\nsecond\nthird"},
		// The last RE, not the one the command used.
		{srch, "d/bb\r/aa\r0.", "aa bb aa bb aa\nsecond\nthird"},
		// An offset is dropped on the repeat.
		{"x1\naa bb\nx2\naa bb\nx3\naa bb\nx4\n", "d/bb/+1\r.", "bb\nx3\naa bb\nx4"},
		{srch, "y/bb\r$.P", "aa bb aa bb aa bb abb aa bb aa bb aa\nsecond\nthird"},
	})
	e, _, _ := newTestEngine(t, srch)
	drive(e, "c/bb\rXY\x1bw.")
	if e.scr.mode != ModeCommand {
		t.Errorf("after c/ then .: mode %v, want command mode (no / prompt)", e.scr.mode)
	}
}

// A '.' with nothing to repeat fails and is forgotten, its count and buffer
// too (nvi). The count used to stay: the next command ran with it, and one
// that changed the buffer was recorded as "2.dd", a dot command that ran
// itself until the stack overflowed (S3 of the 2026-12-24 stress test).
func TestDotWithNothingToRepeatForgetsCount(t *testing.T) {
	five := "1a\n2b\n3c\n4d\n5e\n"
	dotCases(t, []struct{ initial, keys, want string }{
		{five, "2.dd.", "3c\n4d\n5e"},
		{five, "2.dd..", "4d\n5e"},
		{five, "2.x", "a\n2b\n3c\n4d\n5e"},
		{five, "2.x.", "\n2b\n3c\n4d\n5e"},
		{five, "100.rb", "ba\n2b\n3c\n4d\n5e"},
		{five, "2.ix\x1b.", "xx1a\n2b\n3c\n4d\n5e"},
		{five, "2..3dd", "4d\n5e"},
	})
	e, _, _ := newTestEngine(t, five)
	drive(e, "\"a.dd\"ap")
	if e.scr.msg != "Buffer a is empty" {
		t.Errorf("\"a. then dd filled buffer a; message %q", e.scr.msg)
	}
}

// A dot command that holds a '.' command must not run itself for ever.
func TestDotDoesNotNest(t *testing.T) {
	e, _, _ := newTestEngine(t, "1a\n2b\n3c\n")
	e.scr.dot = []KeyEvent{{Rune: '.'}, {Rune: 'd'}, {Rune: 'd'}}
	drive(e, ".x")
	if e.vi.haveCount || e.vi.replaying {
		t.Error("the refused '.' left state behind")
	}
}
