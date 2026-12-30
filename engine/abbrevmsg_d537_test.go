package engine

import "testing"

// D537: the message about an abbreviation that expands without end goes at the
// next key typed, as in nvi.
func TestAbbrevLimitMessageLifetime(t *testing.T) {
	const limit = "Abbreviation exceeded expansion limit: characters discarded"
	for _, c := range []struct{ next, text string }{
		{"\x1b", "abca"},
		{"z", "abcaz"},
		{"\x7f", "abc"},
	} {
		e, _, _ := newTestEngine(t, "abc\n")
		drive(e, ":ab aa aa x\rAaa ")
		if e.scr.msg != limit || bufLine(e, 1) != "abca" {
			t.Fatalf("message %q, line %q", e.scr.msg, bufLine(e, 1))
		}
		drive(e, c.next)
		if e.scr.msg != "" || bufLine(e, 1) != c.text {
			t.Errorf("after %q: message %q, line %q; want none and %q", c.next, e.scr.msg, bufLine(e, 1), c.text)
		}
	}
	// All in one input, the message is gone with the <Esc>.
	e, _, _ := newTestEngine(t, "abc\n")
	drive(e, ":ab q quick q\rAq \x1b")
	if e.scr.msg != "" {
		t.Errorf("one input: message %q", e.scr.msg)
	}
}
