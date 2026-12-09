package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D455: an unwritable recovery directory is reported when the file is
// opened, as nvi's file_init calls rcv_tmp (common/recover.c). Recovery
// stays off for that file until it is edited again. Nothing is created in
// the directory at open: nvi's vi.XXXXXX is its DB store, and govi's
// recovery file is the snapshot of a change.

// d455Dir is a short directory under /tmp, so an 80-column screen lays the
// messages out on one row each.
func d455Dir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "d455")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// d455File writes text to name in dir and returns the path.
func d455File(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// d455Engine opens file with recdir set to rec first, the way a startup
// option is set before file_init.
func d455Engine(t *testing.T, file, rec string) *Engine {
	t.Helper()
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.exExecute("set recdir=" + rec); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(file); err != nil {
		t.Fatal(err)
	}
	return e
}

// d455Page is the message area's lines and its continue prompt.
func d455Page(t *testing.T, e *Engine) (string, string) {
	t.Helper()
	lines, _, prompt := e.scr.areaPage()
	return strings.Join(lines, "\n"), prompt
}

func TestRecoveryOpenUnwritableD455(t *testing.T) {
	dir := d455Dir(t)
	rec := filepath.Join(dir, "r")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	file := d455File(t, dir, "f.txt", "alpha\nbeta\n")
	unwritableDir(t, rec)

	e := d455Engine(t, file, rec)
	if !e.scr.recoverOff {
		t.Fatal("recovery still on after an unwritable directory")
	}
	if n := recdirNames(t, rec); len(n) != 0 {
		t.Fatalf("open created %v in the recovery directory", n)
	}
	e.Resize(12, 80)
	got, prompt := d455Page(t, e)
	for _, want := range []string{
		"Error: " + rec + ": Permission denied.",
		notRecoverableMsg + ".",
		// D193 keeps govi's file-entry text, not nvi's "unmodified".
		file + ": 2 lines, 11 characters",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("open screen missing %q\n%s", want, got)
		}
	}
	if prompt != "Press any key to continue: " {
		t.Errorf("prompt = %q", prompt)
	}

	// The key dismisses the report. nvi then shows no status line.
	drive(e, " ")
	if e.scr.marea != nil {
		t.Fatal("message area still up")
	}
	if e.scr.msg != "" {
		t.Fatalf("status after the key = %q, want none", e.scr.msg)
	}

	const notPossible = "Preservation of this file not possible"
	if err := e.exExecute("pre"); err == nil || err.Error() != notPossible {
		t.Fatalf(":pre = %v, want %q", err, notPossible)
	}

	// A change reports nothing and writes nothing. Making the directory
	// writable does not turn recovery back on.
	drive(e, "x")
	if got := shownMsgs(e); strings.Contains(got, "Error") || strings.Contains(got, "not recoverable") {
		t.Fatalf("first change reported: %q", got)
	}
	if n := recdirNames(t, rec); len(n) != 0 {
		t.Fatalf("first change created %v", n)
	}
	if err := os.Chmod(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if n := recdirNames(t, rec); len(n) != 0 {
		t.Fatalf("change after chmod created %v", n)
	}
	if err := e.exExecute("pre"); err == nil || err.Error() != notPossible {
		t.Fatalf(":pre after chmod = %v, want %q", err, notPossible)
	}

	// A new edit checks again. The directory is writable, so a change
	// writes a recovery file and only that.
	drive(e, ":e!\r")
	if e.scr.recoverOff {
		t.Fatal(":e! left recovery off")
	}
	if got := shownMsgs(e); strings.Contains(got, "Permission denied") {
		t.Fatalf(":e! reported the directory: %q", got)
	}
	drive(e, "x")
	names := recdirNames(t, rec)
	if len(names) != 1 || !strings.HasPrefix(names[0], "recover.") {
		t.Fatalf("recovery files after :e! and a change = %v", names)
	}
}

func TestRecoveryOpenExStartupD455(t *testing.T) {
	dir := d455Dir(t)
	rec := filepath.Join(dir, "r")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	file := d455File(t, dir, "f.txt", "alpha\nbeta\n")
	unwritableDir(t, rec)

	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.ReportRecoveryAtStartup()
	if err := e.exExecute("set recdir=" + rec); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(file); err != nil {
		t.Fatal(err)
	}
	got := e.TakeStartupOutput()
	want := []string{
		"Error: " + rec + ": Permission denied",
		notRecoverableMsg,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("startup output = %q, want %q", got, want)
	}
	if e.scr.msg != file+": 2 lines, 11 characters" {
		t.Fatalf("file status = %q", e.scr.msg)
	}
	e.EnterEx()
	e.Resize(12, 80)
	if e.scr.marea != nil {
		lines, _, _ := e.scr.areaPage()
		t.Fatalf("ex startup painted a vi overlay: %q", lines)
	}
}

func TestRecoveryOpenColonD455(t *testing.T) {
	dir := d455Dir(t)
	rec := filepath.Join(dir, "r")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	a := d455File(t, dir, "a.txt", "alpha\n")
	b := d455File(t, dir, "b.txt", "beta\n")
	unwritableDir(t, rec)

	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.exExecute("set recdir=" + rec); err != nil {
		t.Fatal(err)
	}
	if err := e.OpenArgs([]string{a, b}); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 80)
	drive(e, " ") // dismiss the open report
	drive(e, ":e "+b+"\r")
	got, prompt := d455Page(t, e)
	for _, want := range []string{
		"Error: " + rec + ": Permission denied.",
		notRecoverableMsg + ".",
	} {
		if !strings.Contains(got, want) {
			t.Errorf(":e overlay missing %q\n%s", want, got)
		}
	}
	if strings.Contains(got, "unmodified") {
		t.Errorf(":e overlay includes the status line\n%s", got)
	}
	if prompt != "Press any key to continue: " {
		t.Errorf(":e prompt = %q", prompt)
	}
	drive(e, " ")
	if e.scr.name != b {
		t.Fatalf("file after :e = %q", e.scr.name)
	}
	if !strings.Contains(e.scr.msg, "1 lines, 5 characters") {
		t.Fatalf("status after the key = %q", e.scr.msg)
	}
	if !e.scr.recoverOff {
		t.Fatal(":e left recovery on")
	}

	// :n of the same file list. a.txt was already reported; stepping to
	// it again is a new edit and reports again. Then back, b.txt too.
	drive(e, ":n "+a+" "+b+"\r")
	got, _ = d455Page(t, e)
	if !strings.Contains(got, "Permission denied") {
		t.Fatalf(":n did not report\n%s", got)
	}
	drive(e, " ")
	if e.scr.name != a || !e.scr.recoverOff {
		t.Fatalf(":n file %q recoverOff %v", e.scr.name, e.scr.recoverOff)
	}
}

func TestRecoveryOpenSplitD455(t *testing.T) {
	dir := d455Dir(t)
	rec := filepath.Join(dir, "r")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	a := d455File(t, dir, "a.txt", "alpha\n")
	b := d455File(t, dir, "b.txt", "beta\n")
	unwritableDir(t, rec)

	e := d455Engine(t, a, rec)
	e.Resize(16, 80)
	drive(e, " ")
	shared := e.scr.exf
	drive(e, ":E\r")
	if e.scr.exf != shared {
		t.Fatal(":E of the same file did not share it")
	}
	if got := shownMsgs(e); strings.Contains(got, "Permission denied") {
		t.Fatalf(":E of a shared file reported again: %q", got)
	}
	if len(e.screens) != 2 {
		t.Fatalf("screens = %d, want 2", len(e.screens))
	}

	drive(e, ":E "+b+"\r")
	got, prompt := d455Page(t, e)
	if !strings.Contains(got, "Permission denied") || !strings.Contains(got, notRecoverableMsg) {
		t.Fatalf(":E of another file did not report\n%s", got)
	}
	if prompt != "Press any key to continue: " {
		t.Errorf(":E prompt = %q", prompt)
	}
	drive(e, " ")
	if e.scr.name != b || !e.scr.recoverOff {
		t.Fatalf("split file %q recoverOff %v", e.scr.name, e.scr.recoverOff)
	}
	if shared.recoverOff != true {
		t.Fatal("shared file lost its recovery state")
	}
}

func TestRecoveryOpenDirFormsD455(t *testing.T) {
	dir := d455Dir(t)
	file := d455File(t, dir, "f.txt", "alpha\n")

	t.Run("empty", func(t *testing.T) {
		e := d455Engine(t, file, "")
		// set recdir= with an empty value. d455Engine's "set recdir="
		// is that command when rec is empty.
		e.Resize(12, 80)
		got, prompt := d455Page(t, e)
		if !strings.Contains(got, "No recdir edit option specified.") || !strings.Contains(got, notRecoverableMsg) {
			t.Fatalf("empty recdir screen:\n%s", got)
		}
		if strings.Contains(got, "Error:") {
			t.Fatalf("empty recdir is not a system error:\n%s", got)
		}
		if prompt != "Press any key to continue: " {
			t.Errorf("prompt = %q", prompt)
		}
		if !e.scr.recoverOff {
			t.Fatal("recovery still on")
		}
	})

	t.Run("missing-parent", func(t *testing.T) {
		rec := filepath.Join(dir, "no-such", "rec")
		e := d455Engine(t, file, rec)
		e.Resize(12, 80)
		got, _ := d455Page(t, e)
		for _, want := range []string{
			"Error: " + rec + ": No such file or directory.",
			notRecoverableMsg + ".",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("missing parent screen missing %q\n%s", want, got)
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "no-such")); !os.IsNotExist(err) {
			t.Fatalf("missing parent was created: %v", err)
		}
	})

	t.Run("not-a-directory", func(t *testing.T) {
		rec := d455File(t, dir, "recfile", "x")
		e := d455Engine(t, file, rec)
		e.Resize(12, 80)
		got, _ := d455Page(t, e)
		if !strings.Contains(got, "Error: "+rec+": Not a directory.") {
			t.Fatalf("file recdir screen:\n%s", got)
		}
	})

	t.Run("writable-creates-no-file", func(t *testing.T) {
		rec := filepath.Join(dir, "ok")
		e := d455Engine(t, file, rec)
		fi, err := os.Stat(rec)
		if err != nil || !fi.IsDir() {
			t.Fatalf("missing recdir stat = %v, %v", fi, err)
		}
		if fi.Mode().Perm() != 0o700 {
			t.Fatalf("created mode = %o, want 0700", fi.Mode().Perm())
		}
		if n := recdirNames(t, rec); len(n) != 0 {
			t.Fatalf("open created %v", n)
		}
		e.Resize(12, 80)
		if e.scr.marea != nil {
			lines, _, _ := e.scr.areaPage()
			t.Fatalf("writable open showed %q", lines)
		}
		if e.scr.recoverOff {
			t.Fatal("recovery off for a writable directory")
		}
		drive(e, "x")
		names := recdirNames(t, rec)
		if len(names) != 1 || !strings.HasPrefix(names[0], "recover.") {
			t.Fatalf("files after a change = %v", names)
		}
	})
}

func TestRecoveryOpenNewlineD455(t *testing.T) {
	dir := d455Dir(t)
	rec := filepath.Join(dir, "r")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "a\nb.txt")
	if err := os.WriteFile(file, []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := d455Engine(t, file, rec)
	e.Resize(12, 80)
	got, _ := d455Page(t, e)
	if !strings.Contains(got, "Files with newlines in the name are unrecoverable.") || !strings.Contains(got, notRecoverableMsg) {
		t.Fatalf("newline name screen:\n%s", got)
	}
	if strings.Contains(got, "Error:") {
		t.Fatalf("newline name is not a system error:\n%s", got)
	}
	if !e.scr.recoverOff {
		t.Fatal("recovery still on")
	}
	if n := recdirNames(t, rec); len(n) != 0 {
		t.Fatalf("open created %v", n)
	}
}
