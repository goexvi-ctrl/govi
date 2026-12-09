package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// D350: nvi's file_init (common/exf.c, FS_SETALT) makes the file being
// left the alternate name, even when it is the file edited again, so
// :e of the current file makes it the alternate and :e # works. A
// temporary file (vi started with no file) is never an alternate name.

func TestEditSameFileAltD350(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	for _, f := range []string{a, b} {
		if err := os.WriteFile(f, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open(a); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("e " + a); err != nil {
		t.Fatal(err)
	}
	if e.scr.altFile != a {
		t.Fatalf("alternate after :e of the current file = %q, want %q", e.scr.altFile, a)
	}
	if err := e.exExecute("e #"); err != nil {
		t.Fatalf(":e # = %v", err)
	}
	if e.scr.name != a || e.scr.altFile != a {
		t.Fatalf("after :e #: name %q alt %q", e.scr.name, e.scr.altFile)
	}

	// :e and :e! with no name keep the alternate name (ex_edit sets no
	// FS_SETALT); :e % sets it, as any name does.
	if err := e.exExecute("e " + b); err != nil {
		t.Fatal(err)
	}
	if e.scr.altFile != a {
		t.Fatalf("alternate after :e b = %q", e.scr.altFile)
	}
	for _, cmd := range []string{"e", "e!"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf(":%s = %v", cmd, err)
		}
		if e.scr.altFile != a {
			t.Fatalf("alternate after :%s = %q, want %q", cmd, e.scr.altFile, a)
		}
	}
	if err := e.exExecute("e %"); err != nil {
		t.Fatal(err)
	}
	if e.scr.altFile != b {
		t.Fatalf("alternate after :e %% = %q, want %q", e.scr.altFile, b)
	}

	// ^^ after re-editing the current file edits it again.
	e.Input(KeyEvent{Rune: '^', Mods: ModCtrl})
	if e.scr.name != b || e.scr.altFile != b || e.scr.msgKind == MsgError {
		t.Fatalf("after ^^: name %q alt %q msg %q", e.scr.name, e.scr.altFile, e.scr.msg)
	}
}

func TestTempFileNotAltD350(t *testing.T) {
	dir := t.TempDir()
	nofile := filepath.Join(dir, "nofile")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	tmp, err := e.MakeTempFile()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(tmp) })
	if err := e.Open(tmp); err != nil {
		t.Fatal(err)
	}
	e.SetTemporary()
	e.Resize(10, 60)

	// A modified temporary file: :e fails, and the name it was given is
	// the alternate (set_alt_name rule 1).
	drive(e, "ix\x1b")
	if err := e.exExecute("e " + nofile); err == nil {
		t.Fatal(":e of a modified temporary file succeeded")
	}
	if e.scr.altFile != nofile {
		t.Fatalf("alternate after a failed :e = %q, want %q", e.scr.altFile, nofile)
	}
	drive(e, "u")

	// Leaving the temporary file clears the alternate name.
	if err := e.exExecute("e! " + nofile); err != nil {
		t.Fatal(err)
	}
	if e.scr.altFile != "" {
		t.Fatalf("alternate after leaving the temporary file = %q, want none", e.scr.altFile)
	}
	const noSub = "No filename to substitute for #"
	if err := e.exExecute("e #"); err == nil || err.Error() != noSub {
		t.Fatalf(":e # = %v, want %q", err, noSub)
	}
	e.Input(KeyEvent{Rune: '^', Mods: ModCtrl})
	if got := e.scr.msg; got != "No previous file to edit" {
		t.Fatalf("^^ = %q", got)
	}
	if e.scr.name != nofile {
		t.Fatalf("file = %q, want %q", e.scr.name, nofile)
	}
}
