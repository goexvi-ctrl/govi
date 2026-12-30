package engine

import "testing"

// D614: the message of a colon command that failed in a map goes at the next
// key, whether or not the map had keys after the command. They are discarded,
// so none of them is waiting when the message is shown.
func TestMapFailedCommandMessage(t *testing.T) {
	const msg = "The zzz command is unknown."
	for _, rhs := range []string{":zzz\r", ":zzz\rj", ":zzz\rjj", "jj:zzz\rkk:f\r"} {
		e, _, _ := newTestEngine(t, "a\nb\nc\nd\n")
		e.scr.maps.command["X"] = rhs
		drive(e, "X")
		line := e.scr.cursor.Line
		if e.scr.msg != msg {
			t.Errorf("%q: message %q, want %q", rhs, e.scr.msg, msg)
		}
		drive(e, "j")
		if e.scr.msg != "" || e.scr.cursor.Line != line+1 {
			t.Errorf("%q: after the next key: message %q, line %d; want none, line %d", rhs, e.scr.msg, e.scr.cursor.Line, line+1)
		}
	}
}
