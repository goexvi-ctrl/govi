package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Recovery state belongs to each file (nvi EXF: ep->rcv_path), not to the
// editor: with two files open in split screens, each has its own recovery
// file, and a write, an edit or a quit in one screen leaves the other file's
// recovery file alone (G-3).

// newSplitRecEngine opens f.txt ("aaa") as newRecEngine does, modifies it,
// and opens b.txt ("bbb") in a new screen with :E. It returns the engine, the
// two screens (a's first) and the paths.
func newSplitRecEngine(t *testing.T) (e *Engine, sa, sb *screen, a, b, recdir string) {
	t.Helper()
	e, a, recdir = newRecEngine(t, "aaa\n")
	b = filepath.Join(filepath.Dir(a), "b.txt")
	if err := os.WriteFile(b, []byte("bbb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sa = e.scr
	drive(e, "x")
	if sa.recoverPath == "" {
		t.Fatal("no recovery file for f.txt after an edit")
	}
	typeColon(e, "E "+b)
	sb = e.scr
	if sb == sa || sb.exf == sa.exf || sb.name != b {
		t.Fatalf(":E %s did not open a new screen on b.txt", b)
	}
	return
}

// recText returns the text of the recovery file path.
func recText(t *testing.T, path string) string {
	t.Helper()
	rec, err := parseRecovery(path)
	if err != nil {
		t.Fatalf("recovery file %s: %v", path, err)
	}
	var lines []string
	for _, l := range rec.lines {
		lines = append(lines, string(l))
	}
	return strings.Join(lines, "\n")
}

func TestSplitWriteKeepsOtherRecovery(t *testing.T) {
	e, sa, sb, _, _, _ := newSplitRecEngine(t)
	recA := sa.recoverPath
	drive(e, "x") // b.txt -> "bb"
	if sb.recoverPath == "" || sb.recoverPath == recA {
		t.Fatalf("b.txt recovery file %q, a's is %q: want one of its own", sb.recoverPath, recA)
	}
	recB := sb.recoverPath
	if got := recText(t, recA); got != "aa" {
		t.Fatalf("a's recovery file holds %q after an edit of b, want %q", got, "aa")
	}
	typeColon(e, "w")
	if _, err := os.Stat(recB); !os.IsNotExist(err) {
		t.Fatal(":w of b.txt left b's recovery file")
	}
	if sa.recoverPath != recA {
		t.Fatalf("a's recovery path = %q after :w in b, want %q", sa.recoverPath, recA)
	}
	if got := recText(t, recA); got != "aa" {
		t.Fatalf("a's recovery file holds %q after :w in b, want %q", got, "aa")
	}
}

func TestSplitEditKeepsOtherRecovery(t *testing.T) {
	e, sa, _, a, _, _ := newSplitRecEngine(t)
	recA := sa.recoverPath
	c := filepath.Join(filepath.Dir(a), "c.txt")
	os.WriteFile(c, []byte("ccc\n"), 0o644)
	typeColon(e, "e "+c)
	if e.scr.name != c {
		t.Fatalf(":e c.txt in the second screen failed: %q", e.scr.msg)
	}
	if _, err := os.Stat(recA); err != nil || sa.recoverPath != recA {
		t.Fatalf(":e in the other screen dropped a's recovery file: %v, path %q", err, sa.recoverPath)
	}
}

// Leaving a file removes its recovery file only when no other screen shows
// it (nvi file_end with ep->refcnt): :q! in b's screen removes b's file, not
// a's; a :q! of one of two screens on the same file removes neither.
func TestSplitQuitRemovesOnlyItsRecovery(t *testing.T) {
	e, sa, sb, _, _, _ := newSplitRecEngine(t)
	recA := sa.recoverPath
	drive(e, "x")
	recB := sb.recoverPath
	typeColon(e, "q!")
	if len(e.screens) != 1 || e.scr != sa || e.quit {
		t.Fatal(":q! in the second screen should close only that screen")
	}
	if _, err := os.Stat(recB); !os.IsNotExist(err) {
		t.Fatal(":q! of b's screen left b's recovery file")
	}
	if _, err := os.Stat(recA); err != nil {
		t.Fatalf(":q! of b's screen removed a's recovery file: %v", err)
	}

	typeColon(e, "E") // a second screen on f.txt itself
	if e.scr.exf != sa.exf {
		t.Fatal(":E with no name should share the file")
	}
	typeColon(e, "q!")
	if _, err := os.Stat(recA); err != nil || sa.recoverPath != recA {
		t.Fatalf(":q! of one of two screens on a file removed its recovery file: %v", err)
	}
	typeColon(e, "q!")
	if !e.quit {
		t.Fatal(":q! of the last screen should quit")
	}
	if _, err := os.Stat(recA); !os.IsNotExist(err) {
		t.Fatal(":q! of the last screen left the recovery file")
	}
}

// A recovery sync writes each modified file to its own recovery file; a
// change in one file never lands in another's (the second half of G-3).
func TestSplitSyncKeepsFilesApart(t *testing.T) {
	e, sa, sb, a, b, _ := newSplitRecEngine(t)
	drive(e, "x") // b -> "bb"; synced at once (first change)
	ctrlW(e)
	if e.scr != sa {
		t.Fatal("^W should go back to a's screen")
	}
	drive(e, "ix\x1b") // a -> "xaa"; throttled
	if !e.NeedsRecoverySync() {
		t.Fatal("NeedsRecoverySync = false with a's change unsynced")
	}
	e.SyncRecovery()
	if e.NeedsRecoverySync() {
		t.Fatal("NeedsRecoverySync = true after SyncRecovery")
	}
	ra, _ := parseRecovery(sa.recoverPath)
	rb, _ := parseRecovery(sb.recoverPath)
	if ra.orig != a || rb.orig != b {
		t.Fatalf("recovery headers name %q and %q, want %q and %q", ra.orig, rb.orig, a, b)
	}
	if got := recText(t, sa.recoverPath); got != "xaa" {
		t.Fatalf("a's recovery text = %q, want %q", got, "xaa")
	}
	if got := recText(t, sb.recoverPath); got != "bb" {
		t.Fatalf("b's recovery text = %q, want %q", got, "bb")
	}
}

// A file opened in a new screen starts at line 1's first nonblank, as one
// opened with :e does (nvi file_cinit).
func TestSplitNewScreenHomeCursor(t *testing.T) {
	e, _, path := newTestEngine(t, "aaa\n")
	c := filepath.Join(filepath.Dir(path), "c.txt")
	os.WriteFile(c, []byte("    indented\nx\n"), 0o644)
	typeColon(e, "E "+c)
	if e.scr.name != c {
		t.Fatalf(":E c.txt failed: %q", e.scr.msg)
	}
	if got := e.scr.cursor; got != (Pos{Line: 1, Col: 4}) {
		t.Fatalf("cursor after :E = %+v, want 1,4", got)
	}
}

// :recover of a file named by its path outside the recovery directory (a
// govi extension, D353) only reads it: the file is never removed, by a quit
// or a write, and the recovered text gets a recovery file of its own (G-21).
func TestRecoverPathOutsideRecdirKept(t *testing.T) {
	for _, end := range []string{"q!", "w"} {
		e, path, recdir := newRecEngine(t, "start\n")
		victim := filepath.Join(filepath.Dir(path), "victim.txt")
		decoy := filepath.Join(filepath.Dir(path), "decoy.txt")
		body := "govi recovery\nFile: " + decoy + "\nTime: 1700000000\nLines: 1\n\nhello\n"
		if err := os.WriteFile(victim, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := e.exExecute("recover! " + victim); err != nil {
			t.Fatalf(":recover! %s: %v", victim, err)
		}
		if bufText(e) != "hello" || e.scr.name != decoy {
			t.Fatalf("recovered %q as %q", bufText(e), e.scr.name)
		}
		own := e.scr.recoverPath
		if own == "" || filepath.Dir(own) != recdir {
			t.Fatalf("recovered buffer's recovery file = %q, want a new one in %s", own, recdir)
		}
		e.exExecute(end)
		if got, err := os.ReadFile(victim); err != nil || string(got) != body {
			t.Fatalf(":%s after :recover! removed or changed %s: %v", end, victim, err)
		}
		if _, err := os.Stat(own); !os.IsNotExist(err) {
			t.Fatalf(":%s left the recovered buffer's own recovery file", end)
		}
	}
}

// A :preserve snapshot is never removed by the session that made it, even
// when it is then recovered, by its path or by the file's name.
func TestRecoverPreserveSnapshotKept(t *testing.T) {
	e, path, recdir := newRecEngine(t, "one\n")
	drive(e, "x")
	own := e.scr.recoverPath
	if err := e.exExecute("preserve"); err != nil {
		t.Fatal(err)
	}
	if len(e.preserved) != 1 {
		t.Fatalf("preserved = %v, want one snapshot", e.preserved)
	}
	snap := e.preserved[0]
	if err := e.exExecute("recover! " + snap); err != nil {
		t.Fatal(err)
	}
	if e.scr.recoverPath == snap || e.scr.recoverPath == "" {
		t.Fatalf("recovered snapshot became the buffer's recovery file: %q", e.scr.recoverPath)
	}
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Fatal("the file left by :recover! kept its recovery file")
	}
	e.exExecute("w")
	// Only the snapshot is left: :recover by name finds it.
	if err := e.exExecute("recover " + path); err != nil {
		t.Fatal(err)
	}
	e.exExecute("q!")
	if _, err := os.Stat(snap); err != nil {
		t.Fatalf("the :preserve snapshot was removed: %v", err)
	}
	if m, _ := filepath.Glob(filepath.Join(recdir, "recover.*")); len(m) != 1 {
		t.Fatalf("recdir after :q! = %v, want only the snapshot", m)
	}
	os.Remove(snap)
}

// A recovery file found in the recovery directory for the file's name is
// taken over, as nvi's rcv_read does: the session keeps it current and a
// clean exit removes it.
func TestRecoverRecdirFileTakenOver(t *testing.T) {
	eA, path, recdir := newRecEngine(t, "one\n")
	drive(eA, "x")
	recA := eA.scr.recoverPath
	crash(eA)
	eA.scr.recoverPath = "" // it is eB's now

	eB := New(&captureFrontend{}, Options{})
	cleanupEngine(t, eB)
	eB.Resize(10, 40)
	eB.exExecute("set recdir=" + recdir)
	if err := eB.Recover(path); err != nil {
		t.Fatal(err)
	}
	if eB.scr.recoverPath != recA {
		t.Fatalf("recovered buffer's recovery file = %q, want %q", eB.scr.recoverPath, recA)
	}
	eB.exExecute("q!")
	if _, err := os.Stat(recA); !os.IsNotExist(err) {
		t.Fatal("a clean exit after recovering left the recovery file")
	}
}

// :recover! of the current file's own recovery file keeps it: the file does
// not vanish with the buffer it is recovered over.
func TestRecoverOwnRecoveryFile(t *testing.T) {
	e, path, _ := newRecEngine(t, "one\n")
	drive(e, "x")
	own := e.scr.recoverPath
	if err := e.exExecute("recover! " + path); err != nil {
		t.Fatal(err)
	}
	if e.scr.recoverPath != own {
		t.Fatalf("recovery file after :recover! = %q, want %q", e.scr.recoverPath, own)
	}
	if got := recText(t, own); got != "ne" {
		t.Fatalf("recovery text = %q, want %q", got, "ne")
	}
}

// Every command that reads a file into a new screen looks for a recovery
// file for it, as opening it in the current screen does (D352, the rest of
// D407).
func TestSplitOpenRecoveryCheck(t *testing.T) {
	const want = "recovery file exists; use :recover % to restore it"
	for _, tc := range []struct {
		name, cmd string // B is b.txt's path
		argv      bool   // the argument list is b.txt f.txt b.txt, at f.txt
		off       bool   // govi -N
		found     bool
	}{
		{name: "E", cmd: "E B", found: true},
		{name: "vs", cmd: "vs B", found: true},
		{name: "N file", cmd: "N B", found: true},
		{name: "N", cmd: "N", argv: true, found: true},
		{name: "Prev", cmd: "Prev", argv: true, found: true},
		{name: "Ta", cmd: "Ta two", found: true},
		{name: "off", cmd: "E B", off: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, recdir := newScanEngine(t, 0)
			dir := t.TempDir()
			a := writeTemp(t, dir, "f.txt", "aaa\n")
			b := writeTemp(t, dir, "b.txt", "one\ntwo\n")
			tags := writeTemp(t, dir, "tags", "two\t"+b+"\t/^two$/\n")
			openMsg(t, e, a)
			e.Resize(24, 200)
			writeRecFile(t, recdir, "recover.b.txt.1", b, "x\n")
			e.exExecute("set tags=" + tags)
			if tc.argv {
				e.scr.argv, e.scr.argIdx = []string{b, a, b}, 1
			}
			e.SetRecoveryCheck(!tc.off)
			sa := e.scr
			typeColon(e, strings.ReplaceAll(tc.cmd, "B", b))
			if e.scr == sa || e.scr.name != b {
				t.Fatalf(":%s did not open b.txt in a new screen: %q", tc.cmd, e.scr.msg)
			}
			if got := strings.Contains(e.scr.msg, want); got != tc.found {
				t.Errorf("message %q: recovery warning %v, want %v", e.scr.msg, got, tc.found)
			}
			if strings.Contains(sa.msg, want) {
				t.Errorf("the warning is in the other screen: %q", sa.msg)
			}
		})
	}
}

// A new screen on a file another screen shows reads nothing in, so it does
// not take that file's own recovery file for one left by a crash.
func TestSplitSharedFileNoRecoveryCheck(t *testing.T) {
	e, _, recdir := newScanEngine(t, 0)
	a := writeTemp(t, t.TempDir(), "f.txt", "aaa\n")
	openMsg(t, e, a)
	e.Resize(24, 200)
	drive(e, "x")
	e.SyncRecovery()
	if left, _ := filepath.Glob(filepath.Join(recdir, "recover.*")); len(left) != 1 {
		t.Fatalf("recovery files %q, want f.txt's own", left)
	}
	for _, cmd := range []string{"E", "E " + a, "vs " + a} {
		typeColon(e, cmd)
		if strings.Contains(e.scr.msg, "recovery file exists") {
			t.Errorf(":%s warned about the open file's own recovery file: %q", cmd, e.scr.msg)
		}
	}
}

// GoVi.app shows the startup files' errors in the window and looks for a
// recovery file once the window is up (D183). The notice waits its turn: it
// comes after the key, in place of the file's status line.
func TestStartupOnScreenThenRecoveryNotice(t *testing.T) {
	const want = "recovery file exists; use :recover % to restore it"
	e, _, recdir := newScanEngine(t, 0)
	e.SetRecoveryCheck(false)
	b := writeTemp(t, t.TempDir(), "b.txt", "one\ntwo\n")
	writeRecFile(t, recdir, "recover.b.txt.1", b, "x\n")
	e.ShowStartupOnScreen()
	e.startupLine("rc, 1: an error", MsgError)
	if err := e.Open(b); err != nil {
		t.Fatal(err)
	}
	e.Resize(10, 200)
	if a := e.scr.marea; a == nil || !a.waiting() {
		t.Fatal("the startup error does not wait for a key")
	}
	e.CheckRecovery()
	if e.scr.marea == nil || strings.Contains(e.scr.msg, want) {
		t.Fatalf("CheckRecovery ended the wait or wrote over it: %q", e.scr.msg)
	}
	drive(e, "x")
	if e.scr.marea != nil || !strings.Contains(e.scr.msg, want) {
		t.Errorf("after the key: message = %q, want the recovery notice", e.scr.msg)
	}
	if e.scr.exf.modified || e.scr.mode != ModeCommand {
		t.Error("the key was also run as a command")
	}
}

// crash drops e's locks, as the end of its process would, and leaves its
// recovery files.
func crash(e *Engine) {
	e.releaseLocks()
	e.eachExf((*exf).releaseRecovery)
}
