package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"govi/engine"
)

// -N turns off the govi-only look for recovery files when a file is opened:
// with a recovery file for it, the open warns without -N and not with it.
// -r still finds the file with -N.
func TestRun_NFlagSkipsRecoveryCheck(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(f, []byte("data\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	recdir := t.TempDir()
	body := "govi recovery\nFile: " + f + "\nTime: 1\nLines: 1\n\nsaved\n"
	if err := os.WriteFile(filepath.Join(recdir, "recover.f.txt.1"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXINIT", "set recdir="+recdir)
	t.Setenv("NEXINIT", "")
	t.Setenv("HOME", t.TempDir())

	eng := startEngineAs(t, "govi", []string{f})
	if msg, _ := eng.TakeMessage(); !strings.Contains(msg, "recovery file exists") {
		t.Fatalf("without -N the open says %q, want the recovery warning", msg)
	}
	eng = startEngineAs(t, "govi", []string{"-N", f})
	if msg, _ := eng.TakeMessage(); strings.Contains(msg, "recover") {
		t.Fatalf("with -N the open says %q, want no recovery warning", msg)
	}
	var ran bool
	code, _, stderr := captureRun(t, []string{"-N", "-r", f}, func() {
		useStubFrontend()
		runEditor = func(editorHost) { ran = true }
	})
	if code != 0 || !ran {
		t.Fatalf("-N -r = %d (stderr %q), editor ran %v", code, stderr, ran)
	}
	if !strings.Contains(usageText, "N") {
		t.Fatalf("usage does not list -N: %q", usageText)
	}
}

// Until the editor's own signal handling starts, a SIGINT (a ^C typed while
// the files named on the command line are opened) goes to the engine as an
// interrupt and does not kill the editor; stop drops one nothing used.
func TestCatchStartupInterrupts(t *testing.T) {
	eng := engine.New(&stubFrontend{}, engine.Options{})
	stop := catchStartupInterrupts(eng)
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !eng.Interrupted() {
		if time.Now().After(deadline) {
			stop()
			t.Fatal("the SIGINT did not reach the engine")
		}
		time.Sleep(time.Millisecond)
	}
	stop()
	stop() // a second stop is harmless
	if eng.Interrupted() {
		t.Fatal("stop left the interrupt set")
	}
}
