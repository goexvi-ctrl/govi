//go:build unix

package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// writeFixture returns an engine editing dir/f.txt (content), with its own
// recovery directory, and that directory.
func writeFixture(t *testing.T, content string) (e *Engine, path, recdir string) {
	t.Helper()
	e, _, path = newTestEngine(t, content)
	recdir = t.TempDir()
	mustEx(t, e, "set recdir="+recdir)
	return e, path, recdir
}

// recoveryFiles returns the recovery files in dir whose File header is name.
func recoveryFiles(t *testing.T, dir, name string) []*recoveredFile {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(dir, "recover.*"))
	var out []*recoveredFile
	for _, p := range m {
		rec, err := parseRecovery(p)
		if err == nil && rec.orig == name {
			out = append(out, rec)
		}
	}
	return out
}

func copyText(rec *recoveredFile) string {
	var b strings.Builder
	for _, l := range rec.lines {
		b.WriteString(string(l))
		b.WriteByte('\n')
	}
	return b.String()
}

// setWriteFault makes every write fail once it has truncated its file,
// calling seen first (it may be nil); the test undoes it when it ends.
func setWriteFault(t *testing.T, seen func(path string)) {
	t.Helper()
	testWriteFault = func(path string) error {
		if seen != nil {
			seen(path)
		}
		return &os.PathError{Op: "write", Path: path, Err: syscall.ENOSPC}
	}
	t.Cleanup(func() { testWriteFault = nil })
}

func inode(t *testing.T, path string) uint64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Sys().(*syscall.Stat_t).Ino
}

// D522: a write goes into the file a symbolic link names; the link stays a
// link (nvi file_write opens the name with O_TRUNC).
func TestWriteSymlinkKeptD522(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(real, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open(link); err != nil {
		t.Fatal(err)
	}
	mustEx(t, e, "set recdir="+t.TempDir())
	mustEx(t, e, "s/x/y/")
	mustEx(t, e, "w")
	fi, err := os.Lstat(link)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link after :w: %v, %v; want a symbolic link", fi, err)
	}
	fileIs(t, real, "y\n")
}

// D522: every hard link to the file sees the new text, and the file keeps
// its inode, mode and group.
func TestWriteHardLinkInodeModeD522(t *testing.T) {
	e, path, _ := writeFixture(t, "x\n")
	hard := filepath.Join(filepath.Dir(path), "hard")
	if err := os.Link(path, hard); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)
	ino := inode(t, path)
	mustEx(t, e, "s/x/y/")
	mustEx(t, e, "w")
	fileIs(t, hard, "y\n")
	fileIs(t, path, "y\n")
	after, _ := os.Stat(path)
	if inode(t, path) != ino {
		t.Error(":w gave the file a new inode")
	}
	if after.Mode().Perm() != 0o640 {
		t.Errorf("mode %04o, want 0640", after.Mode().Perm())
	}
	bs, as := before.Sys().(*syscall.Stat_t), after.Sys().(*syscall.Stat_t)
	if bs.Uid != as.Uid || bs.Gid != as.Gid {
		t.Errorf("owner %d:%d, want %d:%d", as.Uid, as.Gid, bs.Uid, bs.Gid)
	}
	// A range write into another file keeps its inode too.
	other := filepath.Join(filepath.Dir(path), "other")
	if err := os.WriteFile(other, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	oino := inode(t, other)
	mustEx(t, e, "1w! "+other)
	fileIs(t, other, "y\n")
	if inode(t, other) != oino {
		t.Error(":1w! gave the other file a new inode")
	}
}

// D522: a device can be written (nvi opens it; govi made a temp file in
// /dev and failed with "Permission denied"). It exists, so it needs !.
func TestWriteDevNullD522(t *testing.T) {
	e, _, _ := writeFixture(t, "a\nb\n")
	if err := e.exExecute("w /dev/null"); err == nil || err.Error() != "/dev/null exists, not written; use ! to override" {
		t.Errorf(":w /dev/null = %v", err)
	}
	if err := e.exExecute("w! /dev/null"); err != nil {
		t.Fatalf(":w! /dev/null: %v", err)
	}
	if !strings.Contains(e.scr.msg, "2 lines, 4 characters") {
		t.Errorf("message %q", e.scr.msg)
	}
	if err := e.exExecute("1w! /dev/null"); err != nil {
		t.Fatalf(":1w! /dev/null: %v", err)
	}
}

// D522 (D309): a writable file in a directory the user cannot write is
// written, as nvi writes it; govi's temp file + rename could not be made.
func TestWriteReadOnlyDirD522(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	e, _, _ := writeFixture(t, "new\n")
	if err := e.exExecute("w! " + path); err != nil {
		t.Fatalf(":w! into a read-only directory: %v", err)
	}
	fileIs(t, path, "new\n")
	// The old iOS fallback setting changes nothing now.
	e.SetInPlaceWriteFallback(true)
	if err := e.exExecute("1w! " + path); err != nil {
		t.Fatalf(":1w! with the fallback set: %v", err)
	}
	fileIs(t, path, "new\n")
}

// D522: before a write truncates the buffer's own file, the buffer's
// recovery file is brought up to date -- made, for an unmodified buffer --
// so that when the write fails after the truncation the text is recovered
// with vi -r. The message says where it is; the copy outlives :q!.
func TestWriteSafetyCopyOwnFileD522(t *testing.T) {
	for _, modified := range []bool{false, true} {
		e, path, rd := writeFixture(t, "one\ntwo\n")
		want := "one\ntwo\n"
		if modified {
			mustEx(t, e, "1s/one/ONE/")
			want = "ONE\ntwo\n"
		}
		during := ""
		setWriteFault(t, func(string) {
			if got, _ := os.ReadFile(path); len(got) != 0 {
				t.Errorf("file not truncated before the text is written: %q", got)
			}
			for _, rec := range recoveryFiles(t, rd, path) {
				during = copyText(rec)
			}
		})
		err := e.exExecute("w")
		testWriteFault = nil
		if during != want {
			t.Errorf("modified=%v: copy during the write %q, want %q", modified, during, want)
		}
		wantErr := "Error: " + path + ": No space left on device\n" +
			path + ": WARNING: FILE TRUNCATED\n" +
			"The text is in a recovery file; recover it with vi -r " + path
		if err == nil || err.Error() != wantErr {
			t.Errorf("modified=%v: :w = %v, want %q", modified, err, wantErr)
		}
		fileIs(t, path, "")
		// :q! leaves; the copy is kept, and recovers the text.
		mustEx(t, e, "q!")
		e.removeRecovery() // what an exit does
		recs := recoveryFiles(t, rd, path)
		if len(recs) != 1 || copyText(recs[0]) != want {
			t.Fatalf("modified=%v: recovery files after :q! %d", modified, len(recs))
		}
		e2 := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e2)
		e2.Resize(10, 40)
		mustEx(t, e2, "set recdir="+rd)
		if err := e2.Recover(path); err != nil {
			t.Fatal(err)
		}
		if got := bufText(e2) + "\n"; got != want {
			t.Errorf("modified=%v: recovered %q, want %q", modified, got, want)
		}
	}
}

// D522: a successful write removes a safety copy the buffer would not
// otherwise have; a modified buffer's recovery file stays until the whole
// buffer is written.
func TestWriteSafetyCopyRemovedD522(t *testing.T) {
	e, path, rd := writeFixture(t, "one\ntwo\n")
	mustEx(t, e, "w")
	mustEx(t, e, "1w!")
	if n := len(recoveryFiles(t, rd, path)); n != 0 || e.scr.recoverPath != "" {
		t.Errorf("unmodified: %d recovery files left, path %q", n, e.scr.recoverPath)
	}
	fileIs(t, path, "one\n")
	mustEx(t, e, "1s/one/ONE/")
	mustEx(t, e, "2w!")
	recs := recoveryFiles(t, rd, path)
	if len(recs) != 1 || copyText(recs[0]) != "ONE\ntwo\n" || !e.scr.modified {
		t.Errorf("modified, after :2w!: %d recovery files, modified %v", len(recs), e.scr.modified)
	}
	mustEx(t, e, "w")
	if n := len(recoveryFiles(t, rd, path)); n != 0 {
		t.Errorf("after :w: %d recovery files left", n)
	}
	// A write to another existing file makes a copy of its own, and
	// removes it.
	other := filepath.Join(filepath.Dir(path), "other")
	os.WriteFile(other, []byte("old\n"), 0o644)
	mustEx(t, e, "w! "+other)
	if m, _ := filepath.Glob(filepath.Join(rd, "recover.*")); len(m) != 0 {
		t.Errorf("after :w! other: %v left", m)
	}
}

// D522: a failed write into another file, or from an unnamed buffer, leaves
// a copy of the lines written, recovered by the name written to.
func TestWriteSafetyCopyOtherFileD522(t *testing.T) {
	e, path, rd := writeFixture(t, "one\ntwo\nthree\n")
	other := filepath.Join(filepath.Dir(path), "other")
	os.WriteFile(other, []byte("old\n"), 0o644)
	setWriteFault(t, nil)
	err := e.exExecute("2,3w! " + other)
	if err == nil || !strings.HasSuffix(err.Error(), "recover it with vi -r "+other) {
		t.Fatalf(":2,3w! = %v", err)
	}
	recs := recoveryFiles(t, rd, other)
	if len(recs) != 1 || copyText(recs[0]) != "two\nthree\n" {
		t.Fatalf("copies for %s: %d", other, len(recs))
	}
	if n := len(recoveryFiles(t, rd, path)); n != 0 {
		t.Errorf("%d recovery files for the buffer's own file", n)
	}

	// An unnamed buffer.
	u := New(&captureFrontend{}, Options{})
	cleanupEngine(t, u)
	u.Resize(10, 40)
	rd2 := t.TempDir()
	mustEx(t, u, "set recdir="+rd2)
	keys(u, "ialpha\rbeta\x1b")
	err = u.exExecute("w! " + other)
	if err == nil || !strings.HasSuffix(err.Error(), "recover it with vi -r "+other) {
		t.Fatalf("unnamed :w! = %v", err)
	}
	recs = recoveryFiles(t, rd2, other)
	if len(recs) != 1 || copyText(recs[0]) != "alpha\nbeta\n" {
		t.Fatalf("unnamed: copies for %s: %d", other, len(recs))
	}
	if u.scr.name != "" {
		t.Errorf("unnamed buffer took the name %q after a failed write", u.scr.name)
	}
	// The copy goes when the whole buffer is written there.
	testWriteFault = nil
	mustEx(t, u, "w! "+other)
	fileIs(t, other, "alpha\nbeta\n")
	if n := len(recoveryFiles(t, rd2, other)); n != 0 {
		t.Errorf("unnamed: %d copies left after a good write", n)
	}
}

// D522: writecopy=0 makes no copy; nor does a text larger than writecopy
// megabytes.
func TestWriteCopyOptionD522(t *testing.T) {
	big := strings.Repeat(strings.Repeat("x", 1023)+"\n", 1100) // 1.1 MB
	for _, c := range []struct {
		name, content, set string
	}{
		{"writecopy=0", "one\n", "set writecopy=0"},
		{"over the limit", big, "set writecopy=1"},
	} {
		e, path, rd := writeFixture(t, c.content)
		mustEx(t, e, c.set)
		copies := -1
		setWriteFault(t, func(string) {
			m, _ := filepath.Glob(filepath.Join(rd, "recover.*"))
			copies = len(m)
		})
		err := e.exExecute("w")
		testWriteFault = nil
		want := "Error: " + path + ": No space left on device\n" + path + ": WARNING: FILE TRUNCATED"
		if err == nil || err.Error() != want {
			t.Errorf("%s: :w = %v, want %q", c.name, err, want)
		}
		if copies != 0 {
			t.Errorf("%s: %d copies during the write, want 0", c.name, copies)
		}
	}
	// Under the limit a copy is made.
	e, path, rd := writeFixture(t, big)
	mustEx(t, e, "set writecopy=2")
	copies := 0
	setWriteFault(t, func(string) { copies = len(recoveryFiles(t, rd, path)) })
	e.exExecute("w")
	if copies != 1 {
		t.Errorf("writecopy=2: %d copies, want 1", copies)
	}
}

// D522: when the safety copy cannot be made the write is refused, saying
// why, and leaves the file alone; w! writes without it.
func TestWriteCopyFailRefusesD522(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	e, path, rd := writeFixture(t, "one\n")
	os.WriteFile(path, []byte("disk\n"), 0o644)
	os.Chtimes(path, e.scr.disk.mtime, e.scr.disk.mtime)
	if err := os.Chmod(rd, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(rd, 0o700)
	want := path + ": no safety copy (" + rd + ": Permission denied), not written; use ! to override"
	if err := e.exExecute("w"); err == nil || err.Error() != want {
		t.Errorf(":w = %v, want %q", err, want)
	}
	fileIs(t, path, "disk\n")
	if e.scr.writeFailed != "" {
		t.Error("a refused write counts as a failed one")
	}
	// ZZ has no ! form. (A wide screen keeps the message on the status
	// row.)
	e.Resize(10, 300)
	keys(e, ":s/one/ONE/\r")
	keys(e, "ZZ")
	if e.ShouldQuit() || e.scr.msg != path+": no safety copy ("+rd+": Permission denied), not written" {
		t.Errorf("ZZ: quit %v, msg %q", e.ShouldQuit(), e.scr.msg)
	}
	if err := e.exExecute("w!"); err != nil {
		t.Fatalf(":w! = %v", err)
	}
	fileIs(t, path, "ONE\n")

	// No recdir.
	mustEx(t, e, "set recdir=")
	want = path + ": no safety copy (No recdir edit option specified), not written; use ! to override"
	if err := e.exExecute("w"); err == nil || err.Error() != want {
		t.Errorf("no recdir: :w = %v, want %q", err, want)
	}
}

// D523: after a failed write, even of an unmodified buffer, the commands
// that leave the buffer refuse without !, saying the write failed; a
// successful write of the whole buffer ends that.
func TestWriteFailedRefusesLeaveD523(t *testing.T) {
	failMsg := func(name string) string {
		return "The last write of " + name + " failed; write or use ! to override"
	}
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	os.WriteFile(a, []byte("aa\n"), 0o644)
	os.WriteFile(b, []byte("bb\n"), 0o644)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.OpenArgs([]string{a, b})
	e.Resize(10, 300) // the messages stay on the status row
	mustEx(t, e, "set recdir="+t.TempDir())
	mustEx(t, e, "e "+b) // a becomes the alternate file
	mustEx(t, e, "e "+a)

	setWriteFault(t, nil)
	if err := e.exExecute("w"); err == nil {
		t.Fatal(":w did not fail")
	}
	if e.scr.modified {
		t.Fatal("the buffer became modified")
	}
	for _, cmd := range []string{"q", "n", "rew", "e " + b, "recover " + a} {
		if err := e.exExecute(cmd); err == nil || err.Error() != failMsg(a) {
			t.Errorf(":%s = %v, want %q", cmd, err, failMsg(a))
		}
		if e.ShouldQuit() || e.scr.name != a {
			t.Fatalf(":%s left the buffer", cmd)
		}
	}
	e.Input(KeyEvent{Rune: '^', Mods: ModCtrl}) // ^^
	if e.scr.name != a || e.scr.msg != failMsg(a) {
		t.Errorf("^^: name %q, msg %q", e.scr.name, e.scr.msg)
	}
	// ZZ and :x write again: with the write failing still, they stay.
	keys(e, "ZZ")
	if e.ShouldQuit() || !strings.HasPrefix(e.scr.msg, "Error: "+a+": No space left on device") {
		t.Errorf("ZZ: quit %v, msg %q", e.ShouldQuit(), e.scr.msg)
	}
	if err := e.exExecute("x"); e.ShouldQuit() || err == nil || !strings.HasPrefix(err.Error(), "Error: "+a+": No space left on device") {
		t.Errorf(":x: quit %v, err %v", e.ShouldQuit(), err)
	}
	// A failed range write into another file counts too.
	testWriteFault = nil
	mustEx(t, e, "w")
	mustEx(t, e, "e "+a) // allowed again
	other := filepath.Join(dir, "other")
	os.WriteFile(other, []byte("o\n"), 0o644)
	setWriteFault(t, nil)
	e.exExecute("1w! " + other)
	if err := e.exExecute("q"); err == nil || err.Error() != failMsg(other) {
		t.Errorf(":q after a failed range write = %v", err)
	}
	// ... and an append that fails.
	testWriteFault = nil
	mustEx(t, e, "w")
	if err := e.exExecute("w >> " + filepath.Join(dir, "nodir", "x")); err == nil {
		t.Fatal(":w >> into a missing directory did not fail")
	}
	if err := e.exExecute("n"); err == nil || err.Error() != failMsg(filepath.Join(dir, "nodir", "x")) {
		t.Errorf(":n after a failed append = %v", err)
	}
	// A partial write that works does not end it; the whole buffer does.
	mustEx(t, e, "1w! "+other)
	if err := e.exExecute("q"); err == nil {
		t.Error(":q allowed after a partial write")
	}
	mustEx(t, e, "w")
	mustEx(t, e, "n")
	if e.scr.name != b {
		t.Errorf(":n went to %q", e.scr.name)
	}
	// :q! always leaves.
	setWriteFault(t, nil)
	e.exExecute("w")
	mustEx(t, e, "q!")
	if !e.ShouldQuit() {
		t.Error(":q! did not quit")
	}
	e.removeRecovery()
	for _, k := range e.scr.keptCopies {
		os.Remove(k.path)
	}
}

// D523: with autowrite set, leaving a buffer whose write failed writes it
// again; ZZ quits once that write works.
func TestWriteFailedAutowriteD523(t *testing.T) {
	e, path, _ := writeFixture(t, "one\n")
	setWriteFault(t, nil)
	e.exExecute("w")
	testWriteFault = nil
	keys(e, "ZZ")
	if !e.ShouldQuit() {
		t.Fatalf("ZZ after the fault: not quit (%q)", e.scr.msg)
	}
	fileIs(t, path, "one\n")
}

// D522: a write in place keeps the advisory lock held (the D110 rename
// takes it again on the new inode).
func TestWriteKeepsLockD522(t *testing.T) {
	e, path, _ := writeFixture(t, "one\n")
	if !heldByOther(t, path) {
		t.Skip("no lock taken")
	}
	mustEx(t, e, "1s/one/ONE/")
	mustEx(t, e, "w")
	if !heldByOther(t, path) {
		t.Error("the lock was lost by :w")
	}
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	mustEx(t, e, "w!")
	if !heldByOther(t, path) {
		t.Error("the lock was lost by the D110 :w!")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o444 {
		t.Errorf("D110: mode %04o, want 0444", fi.Mode().Perm())
	}
}

// D110: a :w! through a symbolic link to a file without write permission
// replaces that file, not the link.
func TestForcedWriteThroughLinkD110(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write any file")
	}
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sub, "real")
	if err := os.WriteFile(target, []byte("old\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink("sub/real", link); err != nil {
		t.Fatal(err)
	}
	e, _, _ := writeFixture(t, "new\n")
	mustEx(t, e, "w! "+link)
	if to, err := os.Readlink(link); err != nil || to != "sub/real" {
		t.Errorf("the link was replaced: %q, %v", to, err)
	}
	fileIs(t, target, "new\n")
	if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o444 {
		t.Errorf("mode %04o, want 0444", fi.Mode().Perm())
	}
}

// D522: a ^C before the file is truncated leaves it whole.
func TestWriteInterruptBeforeTruncateD522(t *testing.T) {
	e, path, rd := writeFixture(t, "one\n")
	e.Interrupt()
	if err := e.exExecute("w!"); !errors.Is(err, errInterrupted) {
		t.Fatalf(":w! = %v", err)
	}
	fileIs(t, path, "one\n")
	if n := len(recoveryFiles(t, rd, path)); n != 0 {
		t.Errorf("%d copies left", n)
	}
}
