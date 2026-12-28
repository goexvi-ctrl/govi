package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// optionEngine is an engine on path that has run the given startup commands, as
// a host does from an exrc file.
func optionEngine(t *testing.T, path string, startup ...string) *Engine {
	t.Helper()
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 80)
	e.exExecute("set recdir=" + t.TempDir())
	for _, c := range startup {
		if err := e.exExecute(c); err != nil {
			t.Fatal(err)
		}
	}
	e.noteStartOpts()
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	return e
}

// handOff sends the session of e through a session file and applies buffer i of
// it to got.
func handOff(t *testing.T, e, got *Engine, i int) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "session")
	if err := e.WriteSession(f); err != nil {
		t.Fatal(err)
	}
	s, err := ReadSession(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := got.ApplySession(s, i); err != nil {
		t.Fatal(err)
	}
}

// :gui takes the options along: those set in the session, those set back to
// their default, and those only this terminal's startup set.
func TestSessionCarriesOptions(t *testing.T) {
	for _, modified := range []bool{false, true} {
		path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
		exrc := []string{"set ignorecase tabstop=4"}
		e := optionEngine(t, path, append(exrc, "set showmatch")...)
		if modified {
			drive(e, "x")
		}
		e.exExecute(`set noignorecase number shiftwidth=3 tags=a\ b noprint=é list noautoprint`)
		e.exExecute("set nolist")
		got := optionEngine(t, path, append(exrc, "set wrapmargin=7")...)
		handOff(t, e, got, 0)

		o := got.scr.opts
		if o.Bool("ignorecase") || !o.Bool("number") || o.Bool("list") || o.Bool("autoprint") || !o.Bool("showmatch") {
			t.Errorf("booleans: ic %v nu %v list %v ap %v sm %v", o.Bool("ignorecase"), o.Bool("number"),
				o.Bool("list"), o.Bool("autoprint"), o.Bool("showmatch"))
		}
		if o.Int("shiftwidth") != 3 || o.Int("tabstop") != 4 {
			t.Errorf("sw=%d ts=%d", o.Int("shiftwidth"), o.Int("tabstop"))
		}
		if o.Str("tags") != "a b" || o.Str("noprint") != "é" {
			t.Errorf("tags=%q noprint=%q", o.Str("tags"), o.Str("noprint"))
		}
		// What only the receiving host set, and nobody touched, stays.
		if o.Int("wrapmargin") != 7 {
			t.Errorf("wm=%d", o.Int("wrapmargin"))
		}
	}
}

// Each screen has its own options, and they go with its buffer.
func TestSessionOptionsPerScreen(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
	e := optionEngine(t, path)
	if err := e.editNewScreen(path); err != nil {
		t.Fatal(err)
	}
	e.exExecute("set tabstop=3")
	for i, sc := range e.screens {
		got := optionEngine(t, path)
		handOff(t, e, got, i)
		if want := sc.opts.Int("tabstop"); got.scr.opts.Int("tabstop") != want {
			t.Errorf("screen %d: ts=%d, want %d", i, got.scr.opts.Int("tabstop"), want)
		}
	}
}

// What describes the terminal, or a default taken from its environment, stays
// behind.
func TestSessionOptionsLeftOut(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
	t.Setenv("SHELL", "/bin/terminalsh")
	t.Setenv("TERM", "vt100")
	e := optionEngine(t, path)
	e.exExecute("set lines=8 columns=60 scroll=3 window=4 term=foo")
	m := e.Session().Buffers[0].Options
	delete(m, "recdir") // set by optionEngine
	if len(m) != 0 {
		t.Errorf("options = %v, want none", m)
	}

	// Nor are they taken from a session file, or a name or a value that is
	// no option's.
	got := optionEngine(t, path)
	lines, ts := got.scr.opts.Int("lines"), got.scr.opts.Int("tabstop")
	got.applySessionOptions(map[string]string{"lines": "3", "tabstop": "0", "shiftwidth": "x",
		"number": "maybe", "sections": "abc", "nosuch": "1", "secure": "false"})
	if o := got.scr.opts; o.Int("lines") != lines || o.Int("tabstop") != ts || o.Int("shiftwidth") != 8 ||
		o.Bool("number") || o.Str("sections") == "abc" {
		t.Errorf("a bad value was set: %v %v", o.i, o.s)
	}
}

// A read-only session stays read-only, and :set noreadonly on a file that
// cannot be written is kept too, unless another editor has the file.
func TestSessionReadonly(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
	e := optionEngine(t, path)
	if _, ok := e.Session().Buffers[0].Options["readonly"]; ok {
		t.Error("noreadonly is sent for an ordinary file")
	}
	e.exExecute("set readonly")
	got := optionEngine(t, path)
	handOff(t, e, got, 0)
	if !got.scr.opts.Bool("readonly") {
		t.Error("a read-only session became writable")
	}
	e.releaseLocks()
	got.releaseLocks()

	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	e = optionEngine(t, path)
	e.exExecute("set noreadonly")
	drive(e, "x")
	s := e.Session()
	e.releaseLocks()
	got = optionEngine(t, path)
	if err := got.ApplySession(s, 0); err != nil {
		t.Fatal(err)
	}
	if got.scr.opts.Bool("readonly") {
		t.Error(":set noreadonly was lost")
	}
	got.releaseLocks()

	holder := optionEngine(t, path)
	got = optionEngine(t, path)
	if !got.scr.lockedOut {
		t.Skip("no file locks here")
	}
	if err := got.ApplySession(s, 0); err != nil {
		t.Fatal(err)
	}
	if !got.scr.opts.Bool("readonly") {
		t.Error("a file another editor has became writable")
	}
	holder.releaseLocks()
}
