package engine

import (
	"os"
	"path/filepath"
	"strconv"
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
	// The second line is covered by the new screen's modeline (D471).
	if !strings.Contains(got, "Permission denied") {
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

// D471: :E of another file with an unusable recovery directory. nvi writes
// the report in the new screen as the file is opened, before the screen
// is painted (its rows still show the old text). The refresh then draws
// the screen's modeline over the last message line, which keeps the
// period after it, and shows the file's status line; then the prompt.
// Neither the report nor the period is in inverse video there.
func TestRecoveryOpenSplitOverlayD471(t *testing.T) {
	dir := d455Dir(t)
	rec := filepath.Join(dir, "r")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for i := 1; i <= 20; i++ {
		text.WriteString("line" + strconv.Itoa(i) + "\n")
	}
	a := d455File(t, dir, "a.txt", text.String())
	b := d455File(t, dir, "b.txt", "beta\n")
	unwritableDir(t, rec)
	// Resize takes the text rows: a 12-row terminal.

	// The new screen below: its rows showed a.txt's lines 7 on.
	e := d455Engine(t, a, rec)
	e.Resize(11, 80)
	drive(e, " ")
	drive(e, ":E "+b+"\r")
	lines, inv, _, prompt := e.scr.areaPageInv()
	pad := strings.Repeat(" ", len(notRecoverableMsg)-len("b.txt"))
	want := []string{
		"Error: " + rec + ": Permission denied.",
		"b.txt" + pad + ".",
		b + ": unmodified: line 1",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf(":E overlay:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	for i, sp := range inv {
		if len(sp) != 0 {
			t.Errorf("line %d in inverse video: %v", i, sp)
		}
	}
	if prompt != "Press any key to continue: " {
		t.Errorf("prompt = %q", prompt)
	}
	v := view{e.scr}
	if vp := v.Viewport(); vp.Top != 7 || string(v.Line(7).Text) != "line7" {
		t.Errorf("rows above the overlay show line %d %q, want a.txt's line 7", vp.Top, string(v.Line(vp.Top).Text))
	}
	parent := e.screens[0]
	if !strings.Contains(parent.msg, "unmodified: line 1") {
		t.Errorf("parent status = %q", parent.msg)
	}
	drive(e, " ")
	if e.scr.marea != nil || e.scr.msg != "" || e.scr.stale != nil {
		t.Fatalf("after the key: area %v msg %q stale %v", e.scr.marea != nil, e.scr.msg, e.scr.stale != nil)
	}
	if v := (view{e.scr}); v.Viewport().Top != 1 || string(v.Line(1).Text) != "beta" {
		t.Fatal("the new screen does not show b.txt after the key")
	}

	// The new screen above (the cursor in the bottom half): the parent's
	// status line waits behind the overlay, which nvi resolves first. A
	// new engine, after the first one let go of its file locks.
	e.Close()
	e = d455Engine(t, a, rec)
	e.Resize(11, 80)
	drive(e, " ")
	drive(e, "15G")
	drive(e, ":E "+b+"\r")
	lines, _, _, prompt = e.scr.areaPageInv()
	if strings.Join(lines, "\n") != strings.Join(want, "\n") || prompt != "Press any key to continue: " {
		t.Fatalf(":E overlay above:\n%s\n%q", strings.Join(lines, "\n"), prompt)
	}
	var below *screen
	for _, s := range e.screens {
		if s != e.scr {
			below = s
		}
	}
	if below == nil || below.roff <= e.scr.roff {
		t.Fatal("the new screen is not above")
	}
	if below.msg != "" {
		t.Errorf("parent status while the overlay is up = %q, want its modeline", below.msg)
	}
	drive(e, " ")
	if !strings.Contains(below.msg, "unmodified: line 15") {
		t.Errorf("parent status after the key = %q", below.msg)
	}
}

// D455: a missing recovery directory is made for every user, with the sticky
// bit, whatever the umask (nvi rcv_tmp), and the recovery file in it is its
// owner's alone. A directory that exists keeps its mode.
func TestRecdirIsShared(t *testing.T) {
	mode := func(path string) os.FileMode {
		t.Helper()
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode() & (os.ModePerm | os.ModeSticky)
	}
	const shared = 0o777 | os.ModeSticky

	dir := d455Dir(t)
	file := d455File(t, dir, "f.txt", "alpha\n")
	rec := filepath.Join(dir, "rec")
	e := d455Engine(t, file, rec)
	if got := mode(rec); got != shared {
		t.Errorf("made at open: mode %v, want %v", got, os.FileMode(shared))
	}
	keys(e, "x")
	files, err := filepath.Glob(filepath.Join(rec, "recover.*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("recovery files: %v, %v", files, err)
	}
	if got := mode(files[0]); got != 0o600 {
		t.Errorf("recovery file: mode %v, want 0600", got)
	}

	// The other way it is made: when it is first used.
	if err := e.exExecute("set recdir=" + filepath.Join(dir, "rec2")); err != nil {
		t.Fatal(err)
	}
	if got := mode(e.recdir()); got != shared {
		t.Errorf("made on use: mode %v, want %v", got, os.FileMode(shared))
	}

	own := filepath.Join(dir, "own")
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("set recdir=" + own); err != nil {
		t.Fatal(err)
	}
	if got := mode(e.recdir()); got != 0o700 {
		t.Errorf("an existing directory: mode %v, want 0700", got)
	}
}
