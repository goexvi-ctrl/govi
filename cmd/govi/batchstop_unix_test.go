//go:build unix

package main

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"govi/internal/conformance"
)

// D130: run from a job-control shell, a batch script's "stop" really stops
// the job (nvi cl_suspend, ex branch: kill(0, SIGTSTP)), and once continued
// the script goes on and ends with status 0. The editor runs in a process
// group of its own, so the stop reaches only it, as a shell's job would.
func TestBatchStopStopsTheJob(t *testing.T) {
	bin, err := conformance.GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	script := filepath.Join(dir, "script")
	if err := os.WriteFile(file, []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("stop\n1p\nsuspend\n2p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(script)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	env := append(os.Environ(), "GOTERM_ORACLE_PRESERVE="+t.TempDir())
	pid, err := syscall.ForkExec(bin, []string{bin, "-e", "-s", file}, &syscall.ProcAttr{
		Env:   env,
		Files: []uintptr{in.Fd(), w.Fd(), w.Fd()},
		Sys:   &syscall.SysProcAttr{Setpgid: true},
	})
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	var out []byte
	readDone := make(chan struct{})
	go func() { out, _ = io.ReadAll(r); close(readDone) }()

	wait := func() syscall.WaitStatus {
		t.Helper()
		ch := make(chan syscall.WaitStatus, 1)
		go func() {
			var ws syscall.WaitStatus
			syscall.Wait4(pid, &ws, syscall.WUNTRACED, nil)
			ch <- ws
		}()
		select {
		case ws := <-ch:
			return ws
		case <-time.After(10 * time.Second):
			syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("the editor neither stopped nor exited")
			return 0
		}
	}
	for i := 0; i < 2; i++ {
		if ws := wait(); !ws.Stopped() || ws.StopSignal() != syscall.SIGTSTP {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("stop %d: wait status %#x, want stopped by SIGTSTP", i+1, ws)
		}
		syscall.Kill(pid, syscall.SIGCONT)
	}
	if ws := wait(); !ws.Exited() || ws.ExitStatus() != 0 {
		t.Fatalf("wait status %#x, want exit 0", ws)
	}
	<-readDone
	if string(out) != "a\nb\n" {
		t.Fatalf("output %q, want the script's output after each stop", out)
	}
}
