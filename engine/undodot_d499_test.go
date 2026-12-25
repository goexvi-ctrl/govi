package engine

import (
	"strings"
	"testing"
)

// fixtureD499 is the fixture of the hunt1 entries D499, D500 and D501.
const fixtureD499 = "alpha beta gamma\none two three\n\tindented line\n    four spaces\nseven eight\nnine ten e\neleven twelve\nthirteen\n"

// TestEmptyInsertSetsDotD499: a text input that typed nothing is still the
// dot command, as nvi's vi loop sets DOT after every command with V_DOT
// that succeeded (vi/vi.c), and an empty i, a, A, I or R succeeds. '.' then
// repeats the empty input, which changes nothing, and u undoes that repeat
// (a change for u, as txt_resolve writes the line back: D316). The earlier
// command is not repeated. Checked against the nvi oracle.
func TestEmptyInsertSetsDotD499(t *testing.T) {
	const after2x = "alpha beta gamma\nonetwo three\n\tindented line\n    four spaces\nseven eight\nnine ten e\neleven twelve\nthirteen"
	const after2dd = "alpha beta gamma\n\tindented line\n    four spaces\nseven eight\nnine ten e\neleven twelve\nthirteen"
	cases := []struct {
		keys string
		text string
		cur  Pos
	}{
		{"2G4|xi\x1bj.", after2x, Pos{3, 0}},
		{"2G4|xi\x1bj.u", after2x, Pos{3, 0}},
		{"2G4|xa\x1bj.", after2x, Pos{3, 0}},
		{"2G4|xA\x1bj.", after2x, Pos{3, 13}},
		{"2G4|xI\x1bj.", after2x, Pos{3, 0}},
		{"2G4|xR\x1bj.", after2x, Pos{3, 0}},
		{"2G4|x3i\x1bj.", after2x, Pos{3, 0}},
		{"2G4|x3a\x1bj.", after2x, Pos{3, 0}},
		{"2G4|xi\x1bj3.", after2x, Pos{3, 0}},
		{"2G4|ddi\x1bj.", after2dd, Pos{3, 6}},
		{"2G4|ddA\x1bj.", after2dd, Pos{3, 14}},
		{"2G4|i\x1bj.", fixtureD499[:len(fixtureD499)-1], Pos{3, 0}},
		{"2G4|i\x1bj.u", fixtureD499[:len(fixtureD499)-1], Pos{3, 0}},
	}
	for _, c := range cases {
		e, fe, _ := newTestEngine(t, fixtureD499)
		drive(e, c.keys)
		if got := bufText(e); got != c.text {
			t.Errorf("%q: text %q, want %q", c.keys, got, c.text)
		}
		if e.scr.cursor != c.cur {
			t.Errorf("%q: cursor %v, want %v", c.keys, e.scr.cursor, c.cur)
		}
		if fe.bells != 0 || e.scr.msg != "" {
			t.Errorf("%q: %d bells, message %q; want none", c.keys, fe.bells, e.scr.msg)
		}
	}

	// A non-empty input still repeats its text.
	e, _, _ := newTestEngine(t, fixtureD499)
	drive(e, "2G4|ix\x1bj.")
	if got, _ := e.scr.store.Get(3); string(got) != "x\tindented line" {
		t.Errorf("ix<Esc>j.: line 3 %q", got)
	}
}

// TestFilterRedoCursorD501: the redo of a filter puts the cursor where the
// filter left it. nvi's redo cursor is the LOG_CURSOR_END record, which the
// vi loop writes with the cursor at the end of the command (common/log.c
// log_cursor; the rule D099 adopted for :d). The filter's own cursor and the
// undo cursor (where the filter was typed) are unchanged. Checked against
// the nvi oracle.
func TestFilterRedoCursorD501(t *testing.T) {
	t.Setenv("LC_ALL", "C") // the order sort puts the lines in
	for _, c := range []struct {
		keys string
		cur  Pos
	}{
		{"2G4|!!sort\r", Pos{2, 0}},
		{"2G4|!!sort\ru", Pos{2, 3}},
		{"2G4|!!sort\ruu", Pos{2, 0}},
		{"2G4|!!true\ruu", Pos{2, 1}},
		{"2G4|2!!tr a-z A-Z\ruu", Pos{2, 0}},
		{"2G4|!jsort -r\ruu", Pos{2, 0}},
		{"2G4|!Gsort\ruu", Pos{2, 1}},
		{":set report=0\r2G4|!!sort\ruu", Pos{2, 0}},
	} {
		e, _, _ := newTestEngine(t, fixtureD499)
		drive(e, c.keys)
		if e.scr.cursor != c.cur {
			t.Errorf("%q: cursor %v, want %v", c.keys, e.scr.cursor, c.cur)
		}
	}
}

// TestExInputReportD500: a command line that ends in ex text input reports
// the lines it deleted when the input ends: :c deletes them first (nvi
// ex/ex_append.c ex_aci calls del, which counts them in common/delete.c),
// and an earlier command of the line counts as usual. In vi the report
// comes after the continue prompt, on the status row; in ex after the
// input, before the next prompt. The text input itself counts nothing.
// Checked against the nvi oracle.
func TestExInputReportD500(t *testing.T) {
	r0 := ":set report=0\r"
	for _, c := range []struct{ keys, msg string }{
		{r0 + "2G:2,4c\rx\r.\r\r", "3 lines deleted"},
		{"2G:1,7c\rx\r.\r\r", "7 lines deleted"},
		{"2G:2,4c\rx\r.\r\r", ""},
		{r0 + "2G:c\rx\r.\r\r", "1 line deleted"},
		{r0 + ":2,4d|a\rx\r.\r\r", "3 lines deleted"},
		{r0 + ":2a\rx\r.\r\r", ""},
	} {
		e, _, _ := newTestEngine(t, fixtureD499)
		drive(e, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%q: message %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
	// An interrupt ends the input with no continue prompt, the report
	// joined to "Interrupted" (nvi vs_msg).
	e, _, _ := newTestEngine(t, fixtureD499)
	drive(e, r0+"2G:2,4c\rx\r")
	e.interrupt()
	if e.scr.msg != "Interrupted; 3 lines deleted" {
		t.Errorf(":2,4c ^C: message %q", e.scr.msg)
	}
	e, _, _ = newTestEngine(t, fixtureD499)
	drive(e, "2G:2,4c\rx\r")
	e.interrupt()
	if e.scr.msg != "Interrupted" {
		t.Errorf(":2,4c ^C at report=5: message %q", e.scr.msg)
	}

	// Before the continue prompt is answered, the report waits.
	e, _, _ = newTestEngine(t, fixtureD499)
	drive(e, r0+"2G:2,4c\rx\r.\r")
	if e.scr.msg != "" {
		t.Errorf(":2,4c at the prompt: message %q", e.scr.msg)
	}

	for _, c := range []struct {
		lines []string
		want  []string
	}{
		{[]string{"set report=0", "2,4c", "x", "."}, []string{"3 lines deleted"}},
		{[]string{"1,7c", "x", "."}, []string{"7 lines deleted"}},
		{[]string{"set report=0", "c", "x", "."}, []string{"1 line deleted"}},
		{[]string{"2,4c", "x", "."}, nil},
	} {
		e, _, _ := newTestEngine(t, fixtureD499)
		e.EnterEx()
		e.TakeMessage()
		var out []string
		for _, l := range c.lines {
			out = e.ExFeedLine(l)
		}
		if strings.Join(out, "|") != strings.Join(c.want, "|") {
			t.Errorf("ex %q: output %q, want %q", c.lines, out, c.want)
		}
	}
}
