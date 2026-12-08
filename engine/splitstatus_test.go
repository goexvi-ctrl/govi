package engine

import (
	"fmt"
	"testing"
)

// TestTruncateSplitStatus: a status message longer than its screen keeps the
// path tail from the first '/' that fits in cols-3 columns, as nvi's
// msgq_status MSTAT_TRUNCATE does; nvi's lengths count the trailing newline
// (D246). The widths are the two halves of an 80-column :vsplit, checked
// against the nvi oracle.
func TestTruncateSplitStatus(t *testing.T) {
	const name = "/tmp/pr1/a/gd1_9966_69/n/t"
	msg := []rune(name + ": unmodified: line 1")
	for _, c := range []struct {
		cols int
		want string
	}{
		{80, name + ": unmodified: line 1"},
		{40, ".../gd1_9966_69/n/t: unmodified: line 1"},
		{39, ".../n/t: unmodified: line 1"},
		{20, "... dified: line 1"},
	} {
		if got := nviTruncateStatus(msg, len([]rune(name)), c.cols); got != c.want {
			t.Errorf("cols %d: %q, want %q", c.cols, got, c.want)
		}
	}
}

// TestSplitKeepsLowerPart: when :E puts the new screen above, the old screen
// keeps the lower part of what it showed (D255; nvi vs_split shifts the old
// map down by the new screen's rows). Checked against the nvi oracle.
func TestSplitKeepsLowerPart(t *testing.T) {
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	for _, c := range []struct {
		keys string
		top  int64
	}{
		{"15G", 13},
		{"30G", 20},
		{"50Gz-", 40},
	} {
		e := screenEngine(t, lines, 24, 80)
		keys(e, c.keys+":E\r")
		if len(e.screens) != 2 {
			t.Fatalf("%s: %d screens", c.keys, len(e.screens))
		}
		old := e.screens[1]
		if old == e.scr {
			t.Fatalf("%s: the new screen is not on top", c.keys)
		}
		if old.top != c.top || old.cursor.Line != e.scr.cursor.Line {
			t.Errorf("%s: old screen top %d, cursor %d; want top %d", c.keys, old.top, old.cursor.Line, c.top)
		}
	}
}

// TestSearchWrappedMessages: with verbose, a motion search that wraps back to
// its start shows both messages joined, and a "Search wrapped" from the motion
// of ! is gone once the ! prompt takes the row (D201). Checked against the nvi
// oracle.
func TestSearchWrappedMessages(t *testing.T) {
	e, fe, _ := newTestEngine(t, "one two\nthree\n")
	keys(e, ":set verbose\r")
	keys(e, "d/one\r")
	if want := "Search wrapped; Search wrapped to original position"; e.scr.msg != want || fe.bells != 0 {
		t.Errorf("verbose d/one: %q, %d bells; want %q", e.scr.msg, fe.bells, want)
	}
	if got := bufLine(e, 1); got != "one two" {
		t.Errorf("line 1 = %q, want it unchanged", got)
	}

	e, _, _ = newTestEngine(t, "one two\nthree\nfour\n")
	keys(e, "G!/one\r")
	if e.scr.mode != ModeExColon || e.scr.msg != "" {
		t.Errorf("G!/one: mode %v, message %q; want the ! prompt and no message", e.scr.mode, e.scr.msg)
	}
}

// TestOtherScreenStatusRefresh: the status line :E leaves on the other screen
// stays through one change to the lines it shows and gives way to the
// modeline at the second, as nvi's repainting does; a text input counts at
// its end, and at its start too when the command changed lines first (D256).
// Checked against the nvi oracle.
func TestOtherScreenStatusRefresh(t *testing.T) {
	const status = "f.txt: unmodified: line 1"
	for _, c := range []struct {
		keys string
		kept bool
	}{
		{"x", true},
		{"xx", false},
		{"2x", true},
		{"xu", false},
		{"yyp", true},
		{"jx", true},
		{"jxx", false},
		{"Gxx", false},
		{"Go\x1b", true}, // line 6 is past the old screen's map
		{"O", true},
		{"O\x1b", false},
		{"cwX\x1b", true},
		{"cwX\x1bx", false},
		{"i\x1bx", false},
		{"ccX\x1b", false},
		{"x:\r", true},
	} {
		e := screenEngine(t, []string{"one", "two", "three", "four", "five"}, 12, 60)
		keys(e, ":E\r")
		other := e.screens[0]
		if other == e.scr {
			other = e.screens[1]
		}
		if other == e.scr || other.msg == "" {
			t.Fatalf("%q: no status on the old screen", c.keys)
		}
		if got := other.msg; len(got) < len(status) || got[len(got)-len(status):] != status {
			t.Fatalf("%q: old screen status %q", c.keys, got)
		}
		keys(e, c.keys)
		if kept := other.msg != ""; kept != c.kept {
			t.Errorf("%q: old screen message %q, want kept=%v", c.keys, other.msg, c.kept)
		}
	}
}
