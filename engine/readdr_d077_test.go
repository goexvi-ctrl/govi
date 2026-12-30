package engine

import "testing"

// TestREAddressD077: an RE address looks from the next line on, or for ?RE?
// from the line before, wherever the cursor is in its line. nvi starts at the
// cursor's column, so it can find a match on the current line.
func TestREAddressD077(t *testing.T) {
	const text = "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\n"
	for _, c := range []struct {
		keys, want string
	}{
		{"3G:/foo/p\r", "ee foo"},
		{"5G$:?foo?p\r", "cc foo bar"},
		{"3G$:?foo?p\r", "aa foo"},
	} {
		e, _, _ := newTestEngine(t, text)
		drive(e, c.keys)
		if e.scr.msg != c.want {
			t.Errorf("%q: %q, want %q", c.keys, e.scr.msg, c.want)
		}
	}
}
