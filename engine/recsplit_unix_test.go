//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// heldByOther reports whether some open file description holds the advisory
// lock on path: a flock from a new descriptor fails even in the same process.
func heldByOther(t *testing.T, path string) bool {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return tryFileLock(f) == lockUnavail
}

// Each file open in a split screen holds its own advisory lock (nvi ep->fd),
// taken when the screen reads it in, kept across a :w in another screen, and
// dropped when the last screen leaves the file (G-3).
func TestSplitLocksPerFile(t *testing.T) {
	e, sa, sb, a, b, _ := newSplitRecEngine(t)
	if !heldByOther(t, a) || !heldByOther(t, b) {
		t.Fatalf("after :E: a locked %v, b locked %v; want both", heldByOther(t, a), heldByOther(t, b))
	}
	drive(e, "x")
	typeColon(e, "w")
	if !heldByOther(t, a) || !heldByOther(t, b) {
		t.Fatalf("after :w in b: a locked %v, b locked %v; want both", heldByOther(t, a), heldByOther(t, b))
	}
	if sa.lockF == nil || sb.lockF == nil || sa.lockF == sb.lockF {
		t.Fatal("each file should hold its own lock fd")
	}
	c := filepath.Join(filepath.Dir(a), "c.txt")
	os.WriteFile(c, []byte("ccc\n"), 0o644)
	typeColon(e, "e "+c) // b's screen leaves b for c
	if heldByOther(t, b) {
		t.Fatal("b is still locked after its only screen left it")
	}
	if !heldByOther(t, a) || !heldByOther(t, c) {
		t.Fatalf("after :e c: a locked %v, c locked %v; want both", heldByOther(t, a), heldByOther(t, c))
	}
	typeColon(e, "q")
	if heldByOther(t, c) || !heldByOther(t, a) {
		t.Fatal(":q of c's screen should drop c's lock only")
	}
}

// A file locked by another process opens read-only in a new screen, with
// nvi's warning, as it does with :e.
func TestSplitLockedFileReadonly(t *testing.T) {
	e, _, path := newTestEngine(t, "aaa\n")
	b := filepath.Join(filepath.Dir(path), "b.txt")
	os.WriteFile(b, []byte("bbb\n"), 0o644)
	f, err := os.Open(b)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if tryFileLock(f) != lockSuccess {
		t.Fatal("could not lock b.txt")
	}
	typeColon(e, "E "+b)
	if e.scr.name != b {
		t.Fatalf(":E b.txt failed: %q", e.scr.msg)
	}
	if !e.scr.opts.Bool("readonly") {
		t.Fatal("a file locked elsewhere should open read-only in a new screen")
	}
	// A long temporary directory name puts a line break inside the message.
	if want := "session is read-only."; !strings.Contains(strings.ReplaceAll(d554Tail(e), "\n", " "), want) {
		t.Fatalf("messages = %q, want %q", d554Tail(e), want)
	}
}

// For a file locked elsewhere the lock warning stays: the look for recovery
// files (D352) does not replace it.
func TestSplitLockedFileNoRecoveryCheck(t *testing.T) {
	e, _, recdir := newScanEngine(t, 0)
	dir := t.TempDir()
	openMsg(t, e, writeTemp(t, dir, "f.txt", "aaa\n"))
	e.Resize(24, 200)
	b := writeTemp(t, dir, "b.txt", "bbb\n")
	writeRecFile(t, recdir, "recover.b.txt.1", b, "x\n")
	f, err := os.Open(b)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if tryFileLock(f) != lockSuccess {
		t.Fatal("could not lock b.txt")
	}
	typeColon(e, "E "+b)
	got := strings.ReplaceAll(d554Tail(e), "\n", "")
	if want := " already locked, session is read-only"; !strings.Contains(got, want) || strings.Contains(got, "recovery") {
		t.Fatalf("messages = %q, want %q", got, want)
	}
}

// The same when the file is opened in the current screen: at startup, with
// :e, and when the host looks later (GoVi.app). nvi always shows the lock
// warning. Once the other editor is gone, the look finds the file again.
func TestLockedFileNoRecoveryCheck(t *testing.T) {
	e, _, recdir := newScanEngine(t, 0)
	dir := t.TempDir()
	a := writeTemp(t, dir, "f.txt", "aaa\n")
	b := writeTemp(t, dir, "b.txt", "bbb\n")
	writeRecFile(t, recdir, "recover.b.txt.1", b, "x\n")
	f, err := os.Open(b)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if tryFileLock(f) != lockSuccess {
		t.Fatal("could not lock b.txt")
	}
	want := []queuedMsg{{text: b + " already locked, session is read-only", kind: MsgInfo}}
	status := b + ": 1 lines, 4 characters"
	openMsg(t, e, b)
	if !reflect.DeepEqual(e.msgQueue, want) || e.scr.msg != status {
		t.Errorf("first file: messages %v, %v, want %v, %v", e.msgQueue, e.scr.msg, want, status)
	}
	e.CheckRecovery()
	if !reflect.DeepEqual(e.msgQueue, want) || e.scr.msg != status {
		t.Errorf("CheckRecovery: messages %v, %v, want %v, %v", e.msgQueue, e.scr.msg, want, status)
	}
	e.msgQueue = nil
	openMsg(t, e, a)
	if err := e.exExecute("e " + b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(e.msgQueue, want) || e.scr.msg != status {
		t.Errorf(":e: messages %v, %v, want %v, %v", e.msgQueue, e.scr.msg, want, status)
	}
	f.Close()
	if msg := openMsg(t, e, b); !strings.Contains(msg, "recovery file exists") {
		t.Errorf("after the lock is gone: message = %q, want the recovery warning", msg)
	}
}
