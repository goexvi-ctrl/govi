package engine

import (
	"reflect"
	"testing"
)

// D549: "^" and a capital letter in a :map are the two characters, on either
// side; a control key is typed after a ^V. Checked against nvi.
func TestMapCaretIsLiteral(t *testing.T) {
	for _, c := range []struct{ name, keys, want string }{
		{"^D is ^ then D", ":map T ^D\r$T", "  "},
		{"^X is ^ then X", ":map T ^X\r$T", " abc def"},
		{"^A in text", ":map T $a^A\rT\x1b", "  abc def^A"},
		{"^[ in text", ":map T $a^[\rT\x1b", "  abc def^["},
		{"^? in text", ":map! T ^?\rAT\x1b", "  abc def^?"},
		{"lhs, two characters", ":map ^A x\r$^A", "  abc de"},
		{"lhs, the control key", ":map ^A x\r$\x01", "  abc def"},
		{"map! lhs", ":map! ^B zz\rA^B\x1b", "  abc defzz"},
		{"map! lhs, the control key", ":map! ^B zz\rA\x02\x1b", "  abc def\x02"},
		{"quoted lhs", ":map \x16\x01 x\r^\x01", "  bc def"},
		{"quoted rhs", ":map T A!\x16\x1b\x16\x1bx\rT", "  abc def"},
		{"unmap", ":map ^A x\r:map \x16\x01 rZ\r:unmap ^A\r^\x01", "  Zbc def"},
	} {
		e, _, _ := newTestEngine(t, "  abc def\n")
		drive(e, c.keys)
		if got := bufLine(e, 1); got != c.want {
			t.Errorf("%s: line %q, want %q (message %q)", c.name, got, c.want, e.scr.msg)
		}
	}
	// Both can be mapped at once, and are listed alike, as in nvi.
	e, _, _ := newTestEngine(t, "one\n")
	drive(e, "Q")
	e.ExFeedLine("map ^A x")
	e.ExFeedLine("map \x16\x01 y")
	if got, want := e.ExFeedLine("map"), []string{"^A    y", "^A    x"}; !reflect.DeepEqual(got, want) {
		t.Errorf("listing %q, want %q", got, want)
	}
}
