package engine

import "testing"

// TestExecBufferNewlineIsCtrlJ covers D039: @ runs a linewise buffer with a
// <newline> (^J) after each line, as nvi's v_at pushes '\n'. In command mode
// ^J is j and keeps the column (a <CR> would be + and go to the first
// nonblank); insert mode and the colon line still take it as a line end.
// Expected results are nvi's.
func TestExecBufferNewlineIsCtrlJ(t *testing.T) {
	e, _, _ := newTestEngine(t, "ll\n  abcdef\nabcdef\nabcdef\n")
	drive(e, "\"ayyj@a")
	curAt(t, e, 3, 2, "ll + newline")

	e, _, _ = newTestEngine(t, "l\nabcdef\nabcdef\nabcdef\n")
	drive(e, "ll\"ayyj@a")
	curAt(t, e, 3, 1, "l + newline")

	// The buffer's lines run one after another: l l ^J sp sp a...
	viCase(t, "two lines", "ll\n  abcdef\nabcdef\nabcdef\n", "\"a2yy@a",
		"ll\n  abbcdef\ncdef\nabcdef\nabcdef")

	// An insert across the newline, then a ^J after the <escape>.
	e, _, _ = newTestEngine(t, "ihello\nworld\x1b\nabcdefgh\nabcdefgh\n")
	drive(e, "\"a2yyjj@a")
	curAt(t, e, 5, 4, "insert buffer")
	if got, want := bufText(e), "ihello\nworld\x1b\nhello\nworldabcdefgh\nabcdefgh"; got != want {
		t.Errorf("insert buffer: got %q, want %q", got, want)
	}

	// An ex command line ends at the newline.
	viCase(t, "ex line", ":s/b/X/\nabc\nabc\n", "\"ayyj@a", ":s/b/X/\naXc\nabc")
}
