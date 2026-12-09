package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newRecEngine opens content as a file and points recdir at an isolated temp
// directory.
func newRecEngine(t *testing.T, content string) (*Engine, string, string) {
	t.Helper()
	dir := t.TempDir()
	recdir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	e := New(&captureFrontend{}, Options{})
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(10, 40)
	e.exExecute("set recdir=" + recdir)
	return e, path, recdir
}

func TestRecoveryWrittenOnEdit(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\nworld\n")
	drive(e, "x") // modify -> recovery written immediately
	if e.recoverPath == "" {
		t.Fatal("no recovery file created on first edit")
	}
	rec, err := parseRecovery(e.recoverPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.lines) != 2 || string(rec.lines[0]) != "ello" {
		t.Fatalf("recovery contents = %q", rec.lines)
	}
	matches, _ := filepath.Glob(filepath.Join(recdir, "recover.*"))
	if len(matches) != 1 {
		t.Fatalf("recdir has %d recover files, want 1", len(matches))
	}
}

func TestRecoverRestoresChanges(t *testing.T) {
	// Session A edits and "crashes" (never writes/quits).
	eA, path, recdir := newRecEngine(t, "alpha\nbeta\ngamma\n")
	drive(eA, "ddO inserted\x1b") // delete line 1, open a new first line
	eA.SyncRecovery()             // flush (as the idle timer / :preserve would)
	if eA.recoverPath == "" {
		t.Fatal("expected recovery file")
	}
	wantText := bufText(eA)

	// Session B recovers using the same recdir.
	eB := New(&captureFrontend{}, Options{})
	eB.Resize(10, 40)
	eB.exExecute("set recdir=" + recdir)
	if err := eB.Recover(path); err != nil {
		t.Fatalf("recover: %v", err)
	}
	if bufText(eB) != wantText {
		t.Fatalf("recovered %q, want %q", bufText(eB), wantText)
	}
	if !eB.scr.modified {
		t.Fatal("recovered buffer should be modified (unsaved)")
	}
	if eB.scr.name != path {
		t.Fatalf("recovered name = %q, want %q", eB.scr.name, path)
	}
}

func TestPreserveCommand(t *testing.T) {
	e, _, _ := newRecEngine(t, "one\ntwo\n")
	drive(e, "x") // -> "ne"; first change synced immediately

	// A further change is throttled, so the recovery file is briefly stale.
	drive(e, "jx") // line 2 -> "wo"
	if rec, _ := parseRecovery(e.recoverPath); string(rec.lines[1]) != "two" {
		t.Fatalf("expected recovery still stale; line2 = %q", string(rec.lines[1]))
	}

	// :preserve forces it current.
	if err := e.exExecute("preserve"); err != nil {
		t.Fatal(err)
	}
	rec, _ := parseRecovery(e.recoverPath)
	if string(rec.lines[0]) != "ne" || string(rec.lines[1]) != "wo" {
		t.Fatalf("after :preserve recovery = %q", rec.lines)
	}
}

func TestCleanWriteRemovesRecovery(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\n")
	drive(e, "x")
	if e.recoverPath == "" {
		t.Fatal("expected recovery file")
	}
	e.exExecute("w")
	if e.recoverPath != "" {
		t.Fatal("recovery path not cleared after write")
	}
	if matches, _ := filepath.Glob(filepath.Join(recdir, "recover.*")); len(matches) != 0 {
		t.Fatalf("recovery file left on disk after :w: %v", matches)
	}
}

func TestQuitRemovesRecovery(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\n")
	drive(e, "x")
	recPath := e.recoverPath
	e.exExecute("q!")
	if _, err := os.Stat(recPath); !os.IsNotExist(err) {
		t.Fatal("recovery file should be removed on quit")
	}
	if matches, _ := filepath.Glob(filepath.Join(recdir, "recover.*")); len(matches) != 0 {
		t.Fatalf("recovery left after quit: %v", matches)
	}
}

func TestListRecoverable(t *testing.T) {
	e, path, recdir := newRecEngine(t, "one\ntwo\n")
	drive(e, "x")
	e.SyncRecovery()

	e2 := New(&captureFrontend{}, Options{})
	e2.exExecute("set recdir=" + recdir)
	entries, err := e2.ListRecoverable()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].Orig != path {
		t.Fatalf("orig = %q, want %q", entries[0].Orig, path)
	}
	if entries[0].Path == "" {
		t.Fatal("expected recovery path")
	}

	// Empty recdir reports no entries.
	e3 := New(&captureFrontend{}, Options{})
	e3.exExecute("set recdir=" + t.TempDir())
	entries, err = e3.ListRecoverable()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("empty recdir entries = %v", entries)
	}
}

func TestOpenWarnsAboutRecovery(t *testing.T) {
	e, path, recdir := newRecEngine(t, "data\n")
	drive(e, "x") // creates a recovery file

	// Re-open the same file with the same recdir; it should warn.
	e2 := New(&captureFrontend{}, Options{})
	e2.exExecute("set recdir=" + recdir)
	if err := e2.Open(path); err != nil {
		t.Fatal(err)
	}
	msg, _ := (view{e2.scr}).Message()
	if !strings.Contains(msg, "recover") {
		t.Fatalf("open message = %q, want a recovery warning", msg)
	}
}

// D315: :recover makes its (expanded) argument the alternate file before
// anything else, as nvi's ex_recover does with set_alt_name, so it is set
// when the buffer is modified, when there is nothing to recover, and when the
// recovery works. With no argument, or two, it is a usage error and the
// alternate file is unchanged.
func TestRecoverSetsAltName(t *testing.T) {
	cases := []struct {
		keys, cmd, wantErr, wantAlt string
	}{
		{"", "recover r.txt", "No files named r.txt, readable by you, to recover", "r.txt"},
		{"x", "recover r.txt", "No write since last change", "r.txt"},
		{"x", "recover! r.txt", "No files named r.txt, readable by you, to recover", "r.txt"},
		{"", "recover", "Usage: recover[!] file", ""},
		{"", "recover!", "Usage: recover[!] file", ""},
		{"", "recover a b", "Usage: recover[!] file", ""},
		{"", "recover %", "No files named f.txt, readable by you, to recover", "f.txt"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		e := New(&captureFrontend{}, Options{})
		e.cwd = dir
		if err := e.Open("f.txt"); err != nil {
			t.Fatal(err)
		}
		e.Resize(10, 40)
		e.exExecute("set recdir=" + t.TempDir())
		drive(e, c.keys)
		err := e.exExecute(c.cmd)
		if err == nil || !strings.HasPrefix(err.Error(), c.wantErr) {
			t.Errorf("%q:%s: err %v, want %q", c.keys, c.cmd, err, c.wantErr)
		}
		if e.scr.altFile != c.wantAlt {
			t.Errorf("%q:%s: alternate %q, want %q", c.keys, c.cmd, e.scr.altFile, c.wantAlt)
		}
	}

	// A recovery that works leaves the argument as the alternate file too
	// (rcv_read's file_init has no FS_SETALT), and ^^ then goes to it.
	eA, path, recdir := newRecEngine(t, "alpha\nbeta\n")
	drive(eA, "x")
	eA.SyncRecovery()
	dir := filepath.Dir(path)
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eB := New(&captureFrontend{}, Options{})
	t.Cleanup(func() { eB.Close() })
	eB.cwd = dir
	eB.Resize(10, 40)
	eB.exExecute("set recdir=" + recdir)
	if err := eB.Open("other.txt"); err != nil {
		t.Fatal(err)
	}
	// The absolute name: govi's findRecovery resolves a relative name against
	// the process directory, not the editor's.
	if err := eB.exExecute("recover " + path); err != nil {
		t.Fatalf("recover: %v", err)
	}
	if got := bufText(eB); got != "lpha\nbeta" {
		t.Fatalf("recovered %q", got)
	}
	if eB.scr.altFile != path {
		t.Fatalf("alternate after recovery %q, want %q", eB.scr.altFile, path)
	}
}

// D313: :preserve writes a snapshot of the buffer whether or not it is
// modified -- an unchanged, read-only, new or unnamed buffer too -- and says
// "File preserved" (nvi ex/ex_preserve.c, common/recover.c rcv_sync with
// RCV_SNAPSHOT). Each :preserve makes its own snapshot, which outlives a
// normal exit.
func TestPreserveUnchanged(t *testing.T) {
	check := func(t *testing.T, e *Engine, recdir string, want []string) {
		t.Helper()
		if err := e.exExecute("preserve"); err != nil {
			t.Fatalf(":preserve: %v", err)
		}
		if e.scr.msg != "File preserved" || e.scr.msgKind != MsgInfo {
			t.Errorf("message %q (%v)", e.scr.msg, e.scr.msgKind)
		}
		files := recoverFiles(t, recdir)
		if len(files) != 1 {
			t.Fatalf("recover files %v, want one snapshot", files)
		}
		rec, err := parseRecovery(files[0])
		if err != nil {
			t.Fatal(err)
		}
		if len(rec.lines) != len(want) {
			t.Fatalf("snapshot %q, want %q", rec.lines, want)
		}
		for i := range want {
			if string(rec.lines[i]) != want[i] {
				t.Fatalf("snapshot %q, want %q", rec.lines, want)
			}
		}
		if abs := e.resolvePath(e.scr.name); rec.orig != abs {
			t.Errorf("snapshot of %q, want %q", rec.orig, abs)
		}
		if err := e.exExecute("q"); err != nil {
			t.Fatalf(":q: %v", err)
		}
		if got := recoverFiles(t, recdir); len(got) != 1 {
			t.Errorf("after :q recover files %v, want the snapshot", got)
		}
	}
	t.Run("unchanged", func(t *testing.T) {
		e, _, recdir := newRecEngine(t, "one\ntwo\n")
		check(t, e, recdir, []string{"one", "two"})
	})
	t.Run("readonly", func(t *testing.T) {
		e, _, recdir := newRecEngine(t, "one\n")
		e.exExecute("set readonly")
		check(t, e, recdir, []string{"one"})
	})
	t.Run("newfile", func(t *testing.T) {
		recdir := t.TempDir()
		e := New(&captureFrontend{}, Options{})
		if err := e.Open(filepath.Join(t.TempDir(), "new.txt")); err != nil {
			t.Fatal(err)
		}
		e.Resize(10, 40)
		e.exExecute("set recdir=" + recdir)
		check(t, e, recdir, nil)
	})
	t.Run("unnamed", func(t *testing.T) {
		recdir := t.TempDir()
		e := New(&captureFrontend{}, Options{})
		e.exExecute("set directory=" + t.TempDir())
		name, err := e.MakeTempFile()
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Open(name); err != nil {
			t.Fatal(err)
		}
		e.SetTemporary()
		e.Resize(10, 40)
		e.exExecute("set recdir=" + recdir)
		check(t, e, recdir, nil)
	})
}

// Each :preserve adds a snapshot; the session's own recovery file is still
// removed on a clean exit, so a modified buffer preserved twice leaves two.
func TestPreserveSnapshots(t *testing.T) {
	e, _, recdir := newRecEngine(t, "one\n")
	e.exExecute("preserve")
	e.exExecute("preserve")
	if got := recoverFiles(t, recdir); len(got) != 2 {
		t.Fatalf("after two :preserve: %v", got)
	}
	drive(e, "x") // a live recovery file joins them
	if got := recoverFiles(t, recdir); len(got) != 3 {
		t.Fatalf("after a change: %v", got)
	}
	e.exExecute("preserve")
	e.exExecute("q!")
	if got := recoverFiles(t, recdir); len(got) != 3 {
		t.Errorf("after :q! the three snapshots stay, the live file goes: %v", got)
	}
}
