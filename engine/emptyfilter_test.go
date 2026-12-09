package engine

import "testing"

// D311: a vi ! command whose prompt is left with nothing typed -- <CR> or
// <escape> on the empty prompt, or a backspace over the '!' -- still sets dot
// (nvi vi/v_ex.c v_filter returns success for any end other than TERM_OK). A
// later '.' runs the last bang command over its lines, and with none yet it
// fails expanding "!": "No previous command to replace "!"". The cursor and
// the buffer are left alone, and no bell rings.
func TestEmptyFilterSetsDot(t *testing.T) {
	const noPrev = `No previous command to replace "!"`
	for _, keys := range []string{"!!\r", "!!\x1b", "!!a\x7f\x7f", "!}\r", "!!\r2"} {
		e, fe, _ := newTestEngine(t, "one\ntwo\n\nthree\n")
		drive(e, "j")
		b := fe.bells
		drive(e, keys)
		wantMsg(t, e, fe, keys, "", b)
		drive(e, ".")
		wantMsg(t, e, fe, keys+".", noPrev, b)
		if got := bufText(e); got != "one\ntwo\n\nthree" {
			t.Errorf("%q.: buffer %q", keys, got)
		}
		if c := e.scr.cursor; c.Line != 2 || c.Col != 0 {
			t.Errorf("%q.: cursor %v, want 2,0", keys, c)
		}
	}
}

// With a bang command run before, '.' after an empty ! runs it over the
// empty command's lines (nvi expands "!" to the last bang command).
func TestEmptyFilterDotRunsLastBang(t *testing.T) {
	dotCases(t, []struct{ initial, keys, want string }{
		{"a\nb\nc\n", "!!echo hi\rj!!\r.", "hi\nhi\nc"},
		{"a\nb\nc\n", "!!echo hi\rj!!\x1b.", "hi\nhi\nc"},
		{"a\nb\nc\n", ":!true\r\rj!!\r.", "a\nc"},
	})
}

// The empty ! changes nothing, so it is no undo step: "xu" then an empty !!
// leaves 'u' redoing the x, as in nvi.
func TestEmptyFilterKeepsUndoDirection(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	drive(e, "xu!!\ru")
	if got := bufText(e); got != "ne" {
		t.Errorf("buffer %q, want %q", got, "ne")
	}
}
