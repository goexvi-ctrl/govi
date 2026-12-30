package engine

import "testing"

// D626: a line that is only an address remembers where the cursor was, as
// "5G" and ":5p" do. nvi does not set the mark there; kept by decision. A
// relative address sets none in either editor.
func TestBareAddressSetsPrevContextD626(t *testing.T) {
	for _, tc := range []struct {
		keys string
		line int64
	}{
		{"3G8Gma:5\r''", 8},
		{"3G8Gma:$\r''", 8},
		{"3G8Gma:/l9/\r''", 8},
		{"3G8Gma:2,5\r''", 8},
		{"3G8Gma5G:'a\r''", 5},
		{"3G8Gma:5p\r''", 8},
		{"3G8Gma:+1\r''", 3},
	} {
		e, _, _ := newTestEngine(t, "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\n")
		drive(e, tc.keys)
		if got := e.scr.cursor.Line; got != tc.line {
			t.Errorf("%q: line %d, want %d", tc.keys, got, tc.line)
		}
	}
}
