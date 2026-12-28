package engine

import (
	"path/filepath"
	"testing"
)

// The windowname option: the title is the name of the file in the active
// screen, whatever command put it there.
func TestWindowTitle(t *testing.T) {
	dir := t.TempDir()
	a := writeTemp(t, dir, "a.txt", "one\n")
	b := writeTemp(t, dir, "b.txt", "two\n")
	e, _, _ := newTestEngine(t, "")
	e.Resize(24, 80)
	title := func() string { return e.curView().WindowTitle() }
	do := func(cmd, want string) {
		t.Helper()
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf(":%s: %v", cmd, err)
		}
		if got := title(); got != want {
			t.Fatalf("after :%s title = %q, want %q", cmd, got, want)
		}
	}
	do("e! "+a, "") // off by default
	do("set windowname", a)
	do("e "+b, b)
	do("e #", a)
	do("E "+b, b)
	keys(e, "\x17") // ^W, to the other screen
	if got := title(); got != a {
		t.Fatalf("after ^W title = %q, want %q", got, a)
	}
	c := filepath.Join(dir, "c.txt")
	do("f "+c, c)
	// One terminal, one title: the option goes for every screen.
	do("set nowindowname", "")
	keys(e, "\x17")
	if got := title(); got != "" {
		t.Fatalf("other screen after :set nowindowname: title = %q", got)
	}
}

// The title goes inside an escape sequence, so no control character of the
// name may reach it.
func TestWindowTitleControlChars(t *testing.T) {
	e, _, _ := newTestEngine(t, "")
	e.scr.opts.b["windowname"] = true
	for _, c := range []struct{ name, want string }{
		{"", "[No file]"},
		{"dir/caf\u00e9 %d.txt", "dir/caf\u00e9 %d.txt"},
		{"a\x1b\\b\ac\nd\x7f\u009c", `a^[\b^Gc^Jd^?\x9c`},
	} {
		e.scr.name = c.name
		if got := e.curView().WindowTitle(); got != c.want {
			t.Errorf("name %q: title = %q, want %q", c.name, got, c.want)
		}
	}
	e.scr.name = ""
}
