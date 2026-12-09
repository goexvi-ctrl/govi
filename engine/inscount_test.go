package engine

import "testing"

// TestHugeInsertCount covers a counted insert whose count is too large to
// carry out: govi used to panic allocating the repeated text ("makeslice:
// len out of range"). The text goes in once and an error is shown; a large
// but reasonable count still repeats. A count too large to hold at all is
// refused before the insert starts (D030, TestViCountOverflow).
func TestHugeInsertCount(t *testing.T) {
	for _, keys := range []string{
		"9223372036854775807ix\x1b",
		"9223372036854775807ax\x1b",
		"9223372036854775807oab\x1b",
	} {
		e, _, _ := newTestEngine(t, "abc")
		driveTerm(e, keys)
		got := bufText(e)
		if got != "xabc" && got != "axbc" && got != "abc\nab" {
			t.Errorf("keys %q: got %q, want the text inserted once", keys, got)
		}
		if e.scr.msgKind != MsgError {
			t.Errorf("keys %q: no error message (msg %q)", keys, e.scr.msg)
		}
	}
	e, _, _ := newTestEngine(t, "abc")
	driveTerm(e, "1000ix\x1b")
	if got := bufText(e); len(got) != 1003 {
		t.Errorf("1000ix: got %d bytes, want 1003", len(got))
	}
}
