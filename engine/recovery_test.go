package engine

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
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
	cleanupEngine(t, e)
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
	if e.scr.recoverPath == "" {
		t.Fatal("no recovery file created on first edit")
	}
	rec, err := parseRecovery(e.scr.recoverPath)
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
	if eA.scr.recoverPath == "" {
		t.Fatal("expected recovery file")
	}
	wantText := bufText(eA)

	// Session B recovers using the same recdir.
	eB := New(&captureFrontend{}, Options{})
	cleanupEngine(t, eB)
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
	if rec, _ := parseRecovery(e.scr.recoverPath); string(rec.lines[1]) != "two" {
		t.Fatalf("expected recovery still stale; line2 = %q", string(rec.lines[1]))
	}

	// :preserve forces it current.
	if err := e.exExecute("preserve"); err != nil {
		t.Fatal(err)
	}
	rec, _ := parseRecovery(e.scr.recoverPath)
	if string(rec.lines[0]) != "ne" || string(rec.lines[1]) != "wo" {
		t.Fatalf("after :preserve recovery = %q", rec.lines)
	}
}

func TestCleanWriteRemovesRecovery(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\n")
	drive(e, "x")
	if e.scr.recoverPath == "" {
		t.Fatal("expected recovery file")
	}
	e.exExecute("w")
	if e.scr.recoverPath != "" {
		t.Fatal("recovery path not cleared after write")
	}
	if matches, _ := filepath.Glob(filepath.Join(recdir, "recover.*")); len(matches) != 0 {
		t.Fatalf("recovery file left on disk after :w: %v", matches)
	}
}

func TestQuitRemovesRecovery(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\n")
	drive(e, "x")
	recPath := e.scr.recoverPath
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
	cleanupEngine(t, e2)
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
	cleanupEngine(t, e3)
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
	drive(e, "x")    // creates a recovery file
	e.releaseLocks() // as a crash does; a locked file is not looked up

	// Re-open the same file with the same recdir; it should warn.
	e2 := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e2)
	e2.SetRecoveryCheck(true) // the test binary turns it off (TestMain)
	e2.exExecute("set recdir=" + recdir)
	if err := e2.Open(path); err != nil {
		t.Fatal(err)
	}
	msg, _ := (view{e2.scr}).Message()
	if !strings.Contains(msg, "recover") {
		t.Fatalf("open message = %q, want a recovery warning", msg)
	}

	// Turned off (govi -N), the open says nothing about it.
	e2.releaseLocks()
	e3 := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e3)
	e3.SetRecoveryCheck(false)
	e3.exExecute("set recdir=" + recdir)
	if err := e3.Open(path); err != nil {
		t.Fatal(err)
	}
	if msg, _ := (view{e3.scr}).Message(); strings.Contains(msg, "recover") {
		t.Fatalf("open message with the check off = %q, want no recovery warning", msg)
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
		cleanupEngine(t, e)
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
	cleanupEngine(t, eB)
	t.Cleanup(func() { eB.Close() })
	eB.cwd = dir
	eB.Resize(10, 40)
	eB.exExecute("set recdir=" + recdir)
	if err := eB.Open("other.txt"); err != nil {
		t.Fatal(err)
	}
	// The name eA edited the file by (nvi rcv_read matches it with strcmp).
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
		if rec.orig != e.scr.name {
			t.Errorf("snapshot of %q, want %q", rec.orig, e.scr.name)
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
		cleanupEngine(t, e)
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
		cleanupEngine(t, e)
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

// D339, D340: :recover and -r find a recovery file by the name the file was
// edited by, compared as a string (nvi common/recover.c rcv_read:
// strcmp(file, name)), and the recovered buffer takes that name. The editor's
// current directory plays no part in the match, so a name edited in one
// directory is found after :cd to another, and the recovered buffer's
// relative name is then a file in the new directory.
func TestRecoverMatchesRecordedName(t *testing.T) {
	// preserve edits name (relative to dir) in an engine whose cwd is dir,
	// changes it and runs :preserve.
	preserve := func(t *testing.T, dir, recdir, name string) {
		t.Helper()
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		t.Cleanup(func() { e.Close() })
		e.cwd = dir
		e.Resize(10, 40)
		e.exExecute("set recdir=" + recdir)
		if err := e.Open(name); err != nil {
			t.Fatal(err)
		}
		drive(e, "ochanged\x1b")
		if err := e.exExecute("preserve"); err != nil {
			t.Fatal(err)
		}
		e.exExecute("q!")
	}
	// recover runs cmds then :recover name in an engine whose cwd is dir,
	// editing other.txt.
	recover := func(t *testing.T, dir, recdir, name string, cmds ...string) (*Engine, error) {
		t.Helper()
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		t.Cleanup(func() { e.Close() })
		e.cwd = dir
		e.Resize(10, 40)
		e.exExecute("set recdir=" + recdir)
		if err := e.Open("other.txt"); err != nil {
			t.Fatal(err)
		}
		for _, c := range cmds {
			if err := e.exExecute(c); err != nil {
				t.Fatalf("%s: %v", c, err)
			}
		}
		return e, e.exExecute("recover " + name)
	}
	setup := func(t *testing.T) (dir, recdir string) {
		dir, recdir = t.TempDir(), t.TempDir()
		os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
		for name, body := range map[string]string{"r.txt": "r\n", "other.txt": "other\n", "sub/f.txt": "f\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir, recdir
	}
	cases := []struct {
		name               string
		editIn, edited     string   // the preserving session's directory and name
		cmds               []string // run before :recover
		recoverName        string
		wantName, wantText string // wantName "" means not found
	}{
		{"same name", ".", "r.txt", nil, "r.txt", "r.txt", "r\nchanged"},
		{"dot slash", ".", "r.txt", nil, "./r.txt", "", ""},
		{"absolute for relative", ".", "r.txt", nil, "@D@/r.txt", "", ""},
		{"relative for absolute", ".", "@D@/r.txt", nil, "r.txt", "", ""},
		{"absolute", ".", "@D@/r.txt", nil, "@D@/r.txt", "@D@/r.txt", "r\nchanged"},
		{"path, after cd", ".", "sub/f.txt", []string{"cd sub"}, "f.txt", "", ""},
		{"path as edited, after cd", ".", "sub/f.txt", []string{"cd sub"}, "sub/f.txt", "sub/f.txt", "f\nchanged"},
		{"edited in sub, after cd", "sub", "f.txt", []string{"cd sub"}, "f.txt", "f.txt", "f\nchanged"},
		{"edited in sub, no cd", "sub", "f.txt", nil, "f.txt", "f.txt", "f\nchanged"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, recdir := setup(t)
			fix := func(s string) string { return strings.ReplaceAll(s, "@D@", dir) }
			preserve(t, filepath.Join(dir, c.editIn), recdir, fix(c.edited))
			e, err := recover(t, dir, recdir, fix(c.recoverName), c.cmds...)
			if c.wantName == "" {
				want := "No files named " + fix(c.recoverName) + ", readable by you, to recover"
				if err == nil || err.Error() != want {
					t.Fatalf("err %v, want %q", err, want)
				}
				return
			}
			if err != nil {
				t.Fatalf("recover: %v", err)
			}
			if e.scr.name != fix(c.wantName) {
				t.Errorf("buffer name %q, want %q", e.scr.name, fix(c.wantName))
			}
			if got := bufText(e); got != c.wantText {
				t.Errorf("recovered %q, want %q", got, c.wantText)
			}
		})
	}

	// After :cd sub, a recovered f.txt is written to sub/f.txt.
	t.Run("write after cd", func(t *testing.T) {
		dir, recdir := setup(t)
		preserve(t, filepath.Join(dir, "sub"), recdir, "f.txt")
		e, err := recover(t, dir, recdir, "f.txt", "cd sub")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.exExecute("w"); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "sub", "f.txt")); string(b) != "f\nchanged\n" {
			t.Errorf("sub/f.txt = %q", b)
		}
		if _, err := os.Stat(filepath.Join(dir, "f.txt")); err == nil {
			t.Error("f.txt written in the launch directory")
		}
	})
}

// D340: a relative recdir is in the editor's current directory, as in nvi,
// which does chdir for :cd and opens recdir by its name; and a recovery file
// named directly (govi only) is found from the editor's directory too.
func TestRecoverRelativeToEditorCwd(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub", "rec"), 0o700)
	if err := os.WriteFile(filepath.Join(dir, "sub", "f.txt"), []byte("f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	t.Cleanup(func() { e.Close() })
	e.cwd = dir
	e.Resize(10, 40)
	if err := e.exExecute("cd sub"); err != nil {
		t.Fatal(err)
	}
	e.exExecute("set recdir=rec")
	if err := e.Open("f.txt"); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if err := e.exExecute("preserve"); err != nil {
		t.Fatal(err)
	}
	files := recoverFiles(t, filepath.Join(dir, "sub", "rec"))
	if len(files) != 2 {
		t.Fatalf("sub/rec has %v, want the live file and the snapshot", files)
	}
	if _, err := os.Stat(filepath.Join(dir, "rec")); err == nil {
		t.Error("rec made in the launch directory")
	}
	e.exExecute("q!")
	// :q! removes the live file; the snapshot stays.
	files = recoverFiles(t, filepath.Join(dir, "sub", "rec"))
	if len(files) != 1 {
		t.Fatalf("after :q! sub/rec has %v, want the snapshot", files)
	}

	e2 := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e2)
	t.Cleanup(func() { e2.Close() })
	e2.cwd = dir
	e2.Resize(10, 40)
	e2.exExecute("set recdir=" + t.TempDir())
	if err := e2.exExecute("cd sub"); err != nil {
		t.Fatal(err)
	}
	if err := e2.exExecute("recover rec/" + filepath.Base(files[0])); err != nil {
		t.Fatalf("recover by recovery file name: %v", err)
	}
	if e2.scr.name != "f.txt" || !e2.scr.modified {
		t.Errorf("recovered as %q (modified %v), want f.txt", e2.scr.name, e2.scr.modified)
	}
}

// The text of an insert that has not ended is in the recovery file too: after
// a pause (the host calls SyncRecovery), on a fatal signal, and every
// recoverInterval of typing without a pause. It used to have only what the
// last finished change left (S6 of the 2026-12-24 stress test).
func TestRecoveryHoldsUnfinishedInsert(t *testing.T) {
	check := func(t *testing.T, e *Engine, want string) {
		t.Helper()
		if e.scr.recoverPath == "" {
			t.Fatal("no recovery file")
		}
		rec, err := parseRecovery(e.scr.recoverPath)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range rec.lines {
			got = append(got, string(l))
		}
		if s := strings.Join(got, "|"); s != want {
			t.Errorf("recovery file holds %q, want %q", s, want)
		}
	}
	for _, keys := range []string{"onew\rmore", "xonew\rmore"} {
		want := "hello|new|more|world"
		if keys[0] == 'x' {
			want = "ello|new|more|world"
		}
		t.Run("pause "+keys, func(t *testing.T) {
			e, _, _ := newRecEngine(t, "hello\nworld\n")
			drive(e, keys)
			if !e.NeedsRecoverySync() {
				t.Fatal("NeedsRecoverySync is false during an insert")
			}
			e.SyncRecovery()
			check(t, e, want)
			if e.NeedsRecoverySync() {
				t.Error("NeedsRecoverySync stays true after the sync")
			}
			drive(e, "!")
			if !e.NeedsRecoverySync() {
				t.Error("NeedsRecoverySync is false after more text")
			}
			drive(e, "\x1bZZ") // written and left: nothing remains
			if e.scr.recoverPath != "" {
				t.Error("the recovery file is still there after ZZ")
			}
		})
		t.Run("signal "+keys, func(t *testing.T) {
			e, _, _ := newRecEngine(t, "hello\nworld\n")
			drive(e, keys)
			e.OnSignal(syscall.SIGHUP)
			check(t, e, want)
		})
	}
	t.Run("no pause", func(t *testing.T) {
		e, _, _ := newRecEngine(t, "hello\nworld\n")
		drive(e, "onew")
		if e.scr.recoverPath != "" {
			t.Error("a recovery file at the first key of an insert")
		}
		e.scr.recoverSync = e.scr.recoverSync.Add(-2 * recoverInterval)
		drive(e, "er")
		check(t, e, "hello|newe|world")
	})
	t.Run("unnamed", func(t *testing.T) {
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		e.Resize(10, 40)
		drive(e, "itext")
		if e.scr.name == "" && e.NeedsRecoverySync() {
			t.Error("a buffer with no name asks for a sync it cannot have")
		}
	})
}
