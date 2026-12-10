package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// D477: screen_init copies the old screen's alternate file name (common/screen.c).
// :E and :vs with a file set that name to the target first (ex_edit set_alt_name),
// so the new screen's # is the file it was opened on. :E with no argument copies
// the name already set. :N and :Prev with no arguments go through ex_edit and
// set the name first; :N with file arguments (ex_N_next) and :Tag (ex_tag_Nswitch)
// do not.

func TestSplitScreenCopiesAltD477(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	c := filepath.Join(dir, "c.txt")
	for _, f := range []string{a, b, c} {
		if err := os.WriteFile(f, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	open := func() *Engine {
		t.Helper()
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		if err := e.Open(a); err != nil {
			t.Fatal(err)
		}
		e.Resize(24, 80)
		return e
	}
	other := func(e *Engine) *screen {
		t.Helper()
		for _, s := range e.screens {
			if s != e.scr {
				return s
			}
		}
		t.Fatal("no other screen")
		return nil
	}

	// :e b, then :E. The new screen shows b and # is a.
	e := open()
	mustEx(t, e, "e "+b)
	mustEx(t, e, "E")
	if e.scr.name != b || e.scr.altFile != a {
		t.Fatalf(":E: name %q alt %q, want b and a", e.scr.name, e.scr.altFile)
	}
	if parent := other(e); parent.name != b || parent.altFile != a {
		t.Fatalf(":E parent: name %q alt %q", parent.name, parent.altFile)
	}
	names, err := e.expandFileArgs("#")
	if err != nil || len(names) != 1 || names[0] != a {
		t.Fatalf("# = %q %v, want %q", names, err, a)
	}
	// ^^ follows the copied name. D040 is the other order (:E file, then ^^).
	e.Input(KeyEvent{Rune: '^', Mods: ModCtrl})
	if e.scr.name != a {
		t.Fatalf("^^ after :e b :E: name %q msg %q, want a", e.scr.name, e.scr.msg)
	}

	// :E b from a. set_alt_name(b) runs before the copy, so # is b, and ^^
	// re-edits b (D040; the alternate-name copy causes it, nothing else).
	e = open()
	mustEx(t, e, "Edit "+b)
	if e.scr.name != b || e.scr.altFile != b {
		t.Fatalf(":E b: name %q alt %q, want both b", e.scr.name, e.scr.altFile)
	}
	if parent := other(e); parent.name != a || parent.altFile != b {
		t.Fatalf(":E b parent: name %q alt %q, want a and b", parent.name, parent.altFile)
	}
	e.Input(KeyEvent{Rune: '^', Mods: ModCtrl})
	if e.scr.name != b {
		t.Fatalf("^^ after :E b: name %q msg %q, want b", e.scr.name, e.scr.msg)
	}

	// :vs b is the same ex_edit path.
	e = open()
	mustEx(t, e, "vs "+b)
	if e.scr.name != b || e.scr.altFile != b {
		t.Fatalf(":vs b: name %q alt %q", e.scr.name, e.scr.altFile)
	}

	// :N with no arguments sets the alternate name to the next file, then copies it.
	e = open()
	e.scr.argv = []string{a, b, c}
	e.scr.argIdx = 0
	mustEx(t, e, "n")
	mustEx(t, e, "N")
	if e.scr.name != c || e.scr.altFile != c {
		t.Fatalf(":N: name %q alt %q, want c and c", e.scr.name, e.scr.altFile)
	}
	if parent := other(e); parent.name != b || parent.altFile != c {
		t.Fatalf(":N parent: name %q alt %q, want b and c", parent.name, parent.altFile)
	}

	// :Prev with no arguments does the same for the previous file.
	e = open()
	e.scr.argv = []string{a, b}
	e.scr.argIdx = 0
	mustEx(t, e, "n")
	mustEx(t, e, "Prev")
	if e.scr.name != a || e.scr.altFile != a {
		t.Fatalf(":Prev: name %q alt %q, want a and a", e.scr.name, e.scr.altFile)
	}

	// :N with file arguments does not set the alternate name (ex_N_next).
	// The new screen keeps the name the parent already had.
	e = open()
	mustEx(t, e, "e "+b)
	mustEx(t, e, "N "+c)
	if e.scr.name != c || e.scr.altFile != a {
		t.Fatalf(":N c: name %q alt %q, want c and a", e.scr.name, e.scr.altFile)
	}
	if parent := other(e); parent.altFile != a {
		t.Fatalf(":N c parent alt %q, want a", parent.altFile)
	}
}

// :Tag splits without set_alt_name (ex_tag_Nswitch), so the new screen keeps
// the alternate name from before the jump, not the file it was opened on.
func TestTagNewScreenKeepsAltD477(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	a := writeTemp(t, dir, "a.txt", "alpha\n")
	b := writeTemp(t, dir, "b.txt", "beta\n")
	writeTemp(t, dir, "c.txt", "gamma\n")
	writeTemp(t, dir, "tags", "bee\tb.txt\t1\ncee\tc.txt\t1\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open(a); err != nil {
		t.Fatal(err)
	}
	e.Resize(24, 80)
	mustEx(t, e, "set tags=tags")
	mustEx(t, e, "e "+b)
	if e.scr.altFile != a {
		t.Fatalf("alt after :e b = %q, want %q", e.scr.altFile, a)
	}
	mustEx(t, e, "Tag cee")
	// The tags file names the file "c.txt", and the alternate name stays a.
	if e.scr.name != "c.txt" || e.scr.altFile != a {
		t.Fatalf(":Tag: name %q alt %q, want c.txt and %q", e.scr.name, e.scr.altFile, a)
	}
}
