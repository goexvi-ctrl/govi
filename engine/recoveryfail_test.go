package engine

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// D435: a recovery file that cannot be written is reported, and recovery is
// turned off for the file for good, as nvi clears F_RCV_ON (common/recover.c
// rcv_init, rcv_sync); :preserve then says "Preservation of this file not
// possible" (ex/ex_preserve.c). Nothing is left half written: the text goes
// to a temporary file, fsynced, then renamed over the recovery file.

// shownMsgs returns what the message line or area shows, one string per
// line, for tests that look for each of several queued messages.
func shownMsgs(e *Engine) string {
	s := e.scr
	if a := s.marea; a != nil && a.waiting() {
		lines, _, _ := s.areaPage()
		return strings.Join(lines, "\n")
	}
	return s.msg
}

// focus makes s the active screen.
func focus(t *testing.T, e *Engine, s *screen) {
	t.Helper()
	for i, sc := range e.screens {
		if sc == s {
			e.setCur(i)
			return
		}
	}
	t.Fatal("screen not found")
}

// unwritableDir makes dir unwritable until the test ends; the test is
// skipped when that does not stop the user writing in it (root).
func unwritableDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	probe := filepath.Join(dir, "probe")
	if f, err := os.Create(probe); err == nil {
		f.Close()
		os.Remove(probe)
		t.Skip("directory permissions are not enforced (root?)")
	}
}

// recdirNames lists the names of the files in dir.
func recdirNames(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, ent := range ents {
		names = append(names, ent.Name())
	}
	return names
}

// noRecoveryTemps fails the test if a temporary recovery file is left in dir.
func noRecoveryTemps(t *testing.T, dir string) {
	t.Helper()
	for _, n := range recdirNames(t, dir) {
		if strings.HasPrefix(n, ".rec-") {
			t.Errorf("temporary recovery file %s left in %s", n, dir)
		}
	}
}

// The first change makes the recovery file (nvi rcv_init). When no file can
// be made in the recovery directory: "Error: <recdir>: Permission denied",
// then "Modifications not recoverable if the session fails". Recovery stays
// off after the directory is writable again and after :w; a new edit of the
// file (:e!) turns it on.
func TestRecoveryFirstWriteFailsD435(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\nworld\n")
	e.Resize(10, 200)
	unwritableDir(t, recdir)
	drive(e, "x")
	got := shownMsgs(e)
	for _, want := range []string{"Error: " + recdir + ": Permission denied", notRecoverableMsg} {
		if !strings.Contains(got, want) {
			t.Fatalf("messages after the first change = %q, want %q", got, want)
		}
	}
	x := e.scr.exf
	if !x.recoverOff || x.recoverPath != "" {
		t.Fatalf("recoverOff %v, recoverPath %q: want off with no file", x.recoverOff, x.recoverPath)
	}
	if n := recdirNames(t, recdir); len(n) != 0 {
		t.Fatalf("recovery directory holds %v, want nothing", n)
	}
	if e.NeedsRecoverySync() {
		t.Fatal("NeedsRecoverySync with recovery off")
	}

	// No retry and no further message: recovery is off.
	drive(e, "\x1bx")
	if got := shownMsgs(e); strings.Contains(got, "Error") {
		t.Fatalf("a later change reported again: %q", got)
	}
	e.SyncRecovery()
	if got := shownMsgs(e); strings.Contains(got, "Error") {
		t.Fatalf("SyncRecovery reported again: %q", got)
	}
	const notPossible = "Preservation of this file not possible"
	if err := e.exExecute("pre"); err == nil || err.Error() != notPossible {
		t.Fatalf(":pre = %v, want %q", err, notPossible)
	}

	os.Chmod(recdir, 0o700)
	if err := e.exExecute("pre"); err == nil || err.Error() != notPossible {
		t.Fatalf(":pre with the directory writable = %v, want %q", err, notPossible)
	}
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if e.scr.exf.recoverPath != "" || len(recdirNames(t, recdir)) != 0 {
		t.Fatal("a change after :w made a recovery file; recovery should stay off")
	}

	// A new edit of the file has recovery again.
	if err := e.exExecute("e!"); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if e.scr.exf.recoverOff || e.scr.exf.recoverPath == "" {
		t.Fatal("no recovery file after :e! and a change")
	}
	if err := e.exExecute("pre"); err != nil {
		t.Fatalf(":pre after :e!: %v", err)
	}
	for _, p := range e.preserved {
		os.Remove(p)
	}
}

// A later write is nvi's rcv_sync: "Error: File backup failed: <recovery
// file>: Permission denied", recovery off. The recovery file already
// written keeps the text it had, and no temporary file is left.
func TestRecoveryLaterWriteFailsD435(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\nworld\n")
	e.Resize(10, 200)
	fe := e.fe.(bellCounter).Frontend.(*captureFrontend)
	drive(e, "x")
	rp := e.scr.exf.recoverPath
	if rp == "" {
		t.Fatal("no recovery file after the first change")
	}
	unwritableDir(t, recdir)
	drive(e, "x")
	if !e.NeedsRecoverySync() {
		t.Fatal("no sync pending after the second change")
	}
	renders := fe.renders
	e.SyncRecovery() // the host's idle flush
	want := "Error: File backup failed: " + rp + ": Permission denied"
	if got := shownMsgs(e); !strings.Contains(got, want) {
		t.Fatalf("message after the failed sync = %q, want %q", got, want)
	}
	if fe.renders == renders {
		t.Fatal("SyncRecovery did not show its message")
	}
	if !e.scr.exf.recoverOff || e.NeedsRecoverySync() {
		t.Fatal("recovery still on after a failed sync")
	}
	if got := recText(t, rp); got != "ello\nworld" {
		t.Fatalf("recovery file after the failed sync = %q, want the last good text", got)
	}
	noRecoveryTemps(t, recdir)

	drive(e, "\x1bx")
	e.SyncRecovery()
	if got := shownMsgs(e); strings.Contains(got, "File backup failed") {
		t.Fatalf("reported again: %q", got)
	}
	if err := e.exExecute("pre"); err == nil || err.Error() != "Preservation of this file not possible" {
		t.Fatalf(":pre = %v", err)
	}
	// The old recovery file goes with a write of the file, as before.
	os.Chmod(recdir, 0o700)
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(rp); err == nil {
		t.Fatal(":w left the recovery file")
	}
}

// A write that fails part way (a full disk) leaves nothing behind: the
// first is "Error: Preservation failed: <file>: No space left on device"
// and nothing is in the directory; a later one keeps the old file whole.
func TestRecoveryWriteFaultD435(t *testing.T) {
	fault := func(string) error { return syscall.ENOSPC }
	defer func() { testRecoveryFault = nil }()

	e, _, recdir := newRecEngine(t, "hello\n")
	e.Resize(10, 200)
	testRecoveryFault = fault
	drive(e, "x")
	got := shownMsgs(e)
	if !strings.Contains(got, "Error: Preservation failed: "+recdir+"/.rec-") ||
		!strings.Contains(got, ": No space left on device") || !strings.Contains(got, notRecoverableMsg) {
		t.Fatalf("messages = %q", got)
	}
	if n := recdirNames(t, recdir); len(n) != 0 {
		t.Fatalf("recovery directory holds %v after a failed first write", n)
	}

	testRecoveryFault = nil
	e2, _, recdir2 := newRecEngine(t, "hello\n")
	e2.Resize(10, 200)
	drive(e2, "x")
	rp := e2.scr.exf.recoverPath
	testRecoveryFault = fault
	drive(e2, "x")
	e2.SyncRecovery()
	if want := "Error: File backup failed: " + rp + ": No space left on device"; !strings.Contains(shownMsgs(e2), want) {
		t.Fatalf("message = %q, want %q", shownMsgs(e2), want)
	}
	if got := recText(t, rp); got != "ello" {
		t.Fatalf("recovery file = %q, want the last good text", got)
	}
	if n := recdirNames(t, recdir2); len(n) != 1 {
		t.Fatalf("recovery directory holds %v, want only the recovery file", n)
	}
}

// :preserve brings the recovery file up to date first (rcv_init, rcv_sync);
// when that fails the command fails with its messages and makes no copy.
func TestPreserveSyncFailsD435(t *testing.T) {
	defer func() { testRecoveryFault = nil }()
	e, _, recdir := newRecEngine(t, "hello\n")
	drive(e, "x")
	drive(e, "x")
	testRecoveryFault = func(string) error { return syscall.EIO }
	err := e.exExecute("pre")
	if err == nil || !strings.HasPrefix(err.Error(), "Error: File backup failed: ") ||
		!strings.HasSuffix(err.Error(), ": Input/output error") {
		t.Fatalf(":pre = %v", err)
	}
	if len(e.preserved) != 0 || len(recdirNames(t, recdir)) != 1 {
		t.Fatalf(":pre made a copy: %v", recdirNames(t, recdir))
	}
}

// Recovery is off for the file, not the editor: screens that share the
// file share it (nvi's F_RCV_ON is on the EXF), and another file's recovery
// file goes on being written.
func TestRecoveryOffPerFileD435(t *testing.T) {
	e, sa, sb, _, _, recA := newSplitRecEngine(t)
	// b.txt's recovery file goes in a directory of its own.
	recB := t.TempDir()
	if err := e.exExecute("set recdir=" + recB); err != nil {
		t.Fatal(err)
	}
	drive(e, "x") // b.txt -> "bb"
	if !strings.HasPrefix(sb.recoverPath, recB) {
		t.Fatalf("b.txt recovery file %q, want it in %s", sb.recoverPath, recB)
	}
	// A second screen on f.txt.
	focus(t, e, sa)
	if err := e.exExecute("E"); err != nil {
		t.Fatal(err)
	}
	sa2 := e.scr
	if sa2 == sa || sa2.exf != sa.exf {
		t.Fatal(":E did not share f.txt")
	}
	unwritableDir(t, recA)
	drive(e, "x") // f.txt -> "a"
	focus(t, e, sb)
	drive(e, "x") // b.txt -> "b"
	e.SyncRecovery()
	if !sa.exf.recoverOff {
		t.Fatal("f.txt recovery still on after a failed sync")
	}
	if sb.exf.recoverOff {
		t.Fatal("b.txt recovery turned off by f.txt's failure")
	}
	if got := recText(t, sb.recoverPath); got != "b" {
		t.Fatalf("b.txt recovery file = %q, want %q", got, "b")
	}
	if strings.Count(shownMsgs(e), "File backup failed") != 1 {
		t.Fatalf("messages = %q, want one report", shownMsgs(e))
	}
	focus(t, e, sa2)
	if err := e.exExecute("pre"); err == nil || err.Error() != "Preservation of this file not possible" {
		t.Fatalf(":pre in the other f.txt screen = %v", err)
	}
}

// In ex the messages are written out with the command's output.
func TestRecoveryFailExModeD435(t *testing.T) {
	e, _, recdir := newRecEngine(t, "hello\n")
	unwritableDir(t, recdir)
	e.enterExMode()
	out := strings.Join(e.ExFeedLine("s/h/j/"), "\n")
	for _, want := range []string{"Error: " + recdir + ": Permission denied", notRecoverableMsg, "jello"} {
		if !strings.Contains(out, want) {
			t.Fatalf("ex output %q, want %q", out, want)
		}
	}
}

// A failed idle sync while the user is typing a colon command, or
// inserting, is kept until it can be shown: with the ex command's own
// messages, or once the insert ends.
func TestRecoveryFailShownLaterD435(t *testing.T) {
	for _, c := range []struct{ name, before, after string }{
		{"colon", ":", "pre\r"},
		{"insert", "i", "\x1b"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _, recdir := newRecEngine(t, "hello\n")
			e.Resize(10, 200)
			drive(e, "x")
			rp := e.scr.exf.recoverPath
			unwritableDir(t, recdir)
			drive(e, "x"+c.before)
			e.SyncRecovery()
			if got := shownMsgs(e); strings.Contains(got, "File backup failed") {
				t.Fatalf("shown at once over the %s line: %q", c.name, got)
			}
			drive(e, c.after)
			got := shownMsgs(e)
			if want := "Error: File backup failed: " + rp + ": Permission denied"; !strings.Contains(got, want) {
				t.Fatalf("messages = %q, want %q", got, want)
			}
			if c.name == "colon" && !strings.Contains(got, "Preservation of this file not possible") {
				t.Fatalf("messages = %q, want the :pre failure after the report", got)
			}
		})
	}
}
