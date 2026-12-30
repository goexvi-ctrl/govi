package engine

import "testing"

// TestSourceUnclosedDelimiterD630: in a file read with :so, a :s or a search
// address without its closing delimiter ends at the end of its line, as when
// it is typed. nvi takes the newline and the lines after it into the
// replacement or the pattern.
func TestSourceUnclosedDelimiterD630(t *testing.T) {
	for _, c := range []struct {
		src, want string
		nu        bool
	}{
		{"s/a/x\nset nu\n", "xx1\nxa2\nxa3", true},
		{"s/a/x\n", "xx1\nxa2\nxa3", false},
		{"s/a/x\n2d\n", "xx1\nxa3", false},
		{"s/a/x\n2s/a/y/\n3d\n", "xx1\nxy2", false},
		{"%s/a/b\n", "xb1\nxb2\nxb3", false},
		{"s/a\nset nu\n", "x1\nxa2\nxa3", true},
		{"/a2\nset nu\n", "xa1\nxa2\nxa3", true},
	} {
		e := sourceEngine(t, "xa1\nxa2\nxa3\n", c.src)
		mustEx(t, e, "so s.ex")
		if got := bufText(e); got != c.want {
			t.Errorf("%q: %q, want %q", c.src, got, c.want)
		}
		if got := e.scr.opts.Bool("number"); got != c.nu {
			t.Errorf("%q: number %v, want %v", c.src, got, c.nu)
		}
	}
}
