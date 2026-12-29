//go:build unix

package engine

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// ^C and the processes a command starts (D445, D446): an interrupted
// command is stopped whole, its shell and the utilities it started, as nvi's
// terminal stops the foreground process group.

// childCmd is a shell command line that runs a child which writes its pid
// to the file pidf and then sleeps for secs seconds. With ignore set the
// child ignores SIGINT. The child is the shell's foreground utility, not the
// shell itself.
func childCmd(pidf string, secs int, ignore bool) string {
	trap := ""
	if ignore {
		trap = `trap "" INT; `
	}
	return "sh -c '" + trap + "echo $$ > " + pidf + "; exec sleep " + strconv.Itoa(secs) + "'; echo done"
}

// waitPid waits for the pid written to pidf.
func waitPid(t *testing.T, pidf string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidf); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no pid in %s", pidf)
	return 0
}

// alive reports whether pid still exists. It never reaps: a utility the
// shell started is not the test's child (its zombie is left to its parent,
// or to init), and the shell itself is the child of an exec.Cmd whose Wait
// must be the one to collect it -- a wait4 here would steal its status and
// leave that Wait with ECHILD ("wait: no child processes"). The shell's
// zombie therefore counts as alive until the engine has waited for it.
func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

// waitGone waits up to d for pid to end.
func waitGone(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if !alive(pid) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return !alive(pid)
}

// interruptAfterPid runs cmd as an ex command on another goroutine, waits
// for the child to write its pid, interrupts, and returns the command's
// error and the pid.
func interruptAfterPid(t *testing.T, e *Engine, cmd, pidf string) (error, int) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- e.exExecute(cmd) }()
	pid := waitPid(t, pidf)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	start := time.Now()
	e.Interrupt()
	select {
	case err := <-done:
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("the command returned %v after the interrupt", d)
		}
		return err, pid
	case <-time.After(10 * time.Second):
		t.Fatal("the command did not return after the interrupt")
	}
	return nil, 0
}

// bothModes runs f with and without a terminal to share: the command in the
// editor's process group, signalled with its descendants, and the command in
// a group of its own.
func bothModes(t *testing.T, f func(t *testing.T)) {
	for _, tty := range []bool{true, false} {
		name := "notty"
		if tty {
			name = "tty"
		}
		t.Run(name, func(t *testing.T) {
			old := ttyShared
			ttyShared = func() bool { return tty }
			t.Cleanup(func() { ttyShared = old })
			f(t)
		})
	}
}

func setKillDelay(t *testing.T, d time.Duration) {
	old := cmdKillDelay
	cmdKillDelay = d
	t.Cleanup(func() { cmdKillDelay = old })
}

// D445: ^C on a filter whose shell runs a utility: the utility gets the
// SIGINT too, at once, and the buffer keeps its lines (D449: govi keeps
// them where nvi deletes them).
func TestInterruptFilterStopsChildren(t *testing.T) {
	bothModes(t, func(t *testing.T) {
		setKillDelay(t, time.Minute) // the SIGINT alone must do it
		e, _, _ := newTestEngine(t, "a\nb\nc\n")
		pidf := filepath.Join(t.TempDir(), "pid")
		err, pid := interruptAfterPid(t, e, "%!"+childCmd(pidf, 51, false), pidf)
		if !errors.Is(err, errInterrupted) {
			t.Fatalf("err = %v, want Interrupted", err)
		}
		if !waitGone(pid, 3*time.Second) {
			t.Fatalf("the filter's child %d survived the ^C", pid)
		}
		if got := e.scr.lineCount(); got != 3 || string(e.scr.lineRunes(1)) != "a" {
			t.Fatalf("buffer changed: %d lines, first %q", got, string(e.scr.lineRunes(1)))
		}
	})
}

// D445: a utility that ignores SIGINT is killed once cmdKillDelay is up;
// govi does not wait on for it, as nvi's proc_wait does.
func TestInterruptFilterKillsIgnorer(t *testing.T) {
	bothModes(t, func(t *testing.T) {
		setKillDelay(t, 200*time.Millisecond)
		e, _, _ := newTestEngine(t, "a\n")
		pidf := filepath.Join(t.TempDir(), "pid")
		err, pid := interruptAfterPid(t, e, "%!"+childCmd(pidf, 52, true), pidf)
		if !errors.Is(err, errInterrupted) {
			t.Fatalf("err = %v, want Interrupted", err)
		}
		if !alive(pid) {
			t.Fatalf("the child that ignores SIGINT died at once: was it killed, not interrupted?")
		}
		if !waitGone(pid, 3*time.Second) {
			t.Fatalf("the filter's child %d survived the kill", pid)
		}
	})
}

// D445: a job the command started with & and whose output goes elsewhere
// ignores the SIGINT (sh) and holds none of the command's pipes: it is
// left running, as in nvi.
func TestInterruptFilterKeepsBackgroundJob(t *testing.T) {
	bothModes(t, func(t *testing.T) {
		setKillDelay(t, 100*time.Millisecond)
		e, _, _ := newTestEngine(t, "a\n")
		pidf := filepath.Join(t.TempDir(), "pid")
		cmd := `%!sleep 53 >/dev/null 2>&1 & echo $\! > ` + pidf + "; sleep 54" // \!: not the last command
		err, pid := interruptAfterPid(t, e, cmd, pidf)
		if !errors.Is(err, errInterrupted) {
			t.Fatalf("err = %v, want Interrupted", err)
		}
		time.Sleep(500 * time.Millisecond)
		if !alive(pid) {
			t.Fatal("the background job was stopped")
		}
	})
}

// D445: :w !cmd and the bangcapture pty path stop the whole command too.
func TestInterruptWriteFilterAndCaptureStopChildren(t *testing.T) {
	setKillDelay(t, time.Minute)
	bothModes(t, func(t *testing.T) { interruptOthers(t) })
}

func interruptOthers(t *testing.T) {
	for _, tc := range []struct{ name, cmd string }{
		{"write", "w !"},
		{"capture", "!"},
		{"read", "r !"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, _ := newTestEngine(t, "a\n")
			e.scr.opts.b["bangcapture"] = true
			pidf := filepath.Join(t.TempDir(), "pid")
			err, pid := interruptAfterPid(t, e, tc.cmd+childCmd(pidf, 55, false), pidf)
			if !errors.Is(err, errInterrupted) {
				t.Fatalf("err = %v, want Interrupted", err)
			}
			if !waitGone(pid, 3*time.Second) {
				t.Fatalf("the child %d survived the ^C", pid)
			}
		})
	}
}

// D446: ^C stops a backtick file-name expansion at once, with nvi's
// "Interrupted" and not "Shell expansion failed"; the file is not changed.
func TestInterruptShellExpansion(t *testing.T) {
	bothModes(t, func(t *testing.T) {
		setKillDelay(t, time.Minute)
		e, _, path := newTestEngine(t, "a\n")
		pidf := filepath.Join(t.TempDir(), "pid")
		err, pid := interruptAfterPid(t, e, "e `"+childCmd(pidf, 56, false)+"`", pidf)
		if !errors.Is(err, errInterrupted) {
			t.Fatalf("err = %v, want Interrupted", err)
		}
		if !waitGone(pid, 3*time.Second) {
			t.Fatalf("the expansion's child %d survived the ^C", pid)
		}
		if e.scr.exf == nil || e.scr.exf.name != path {
			t.Fatalf("the file changed")
		}
	})
}

// With a terminal to share, a filter stays in the editor's process group,
// the terminal's foreground one, so that it can read /dev/tty (`:w !sudo tee
// %`); with none it has a group of its own.
func TestFilterProcessGroup(t *testing.T) {
	for _, tty := range []bool{true, false} {
		old := ttyShared
		ttyShared = func() bool { return tty }
		e, _, _ := newTestEngine(t, "x\n")
		out, err := e.runShellCmd("ps -o pgid= -p $$", "", 80, 24)
		ttyShared = old
		if err != nil {
			t.Fatal(err)
		}
		pg, _ := strconv.Atoi(strings.TrimSpace(out))
		if same := pg == syscall.Getpgrp(); same != tty {
			t.Errorf("tty %v: the command's group %d, the editor's %d", tty, pg, syscall.Getpgrp())
		}
	}
}

// descendants finds a shell's children and theirs.
func TestDescendants(t *testing.T) {
	c := exec.Command("sh", "-c", "sh -c 'sleep 57; true' & sleep 58; wait")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, p := range descendants(c.Process.Pid) {
			_ = syscall.Kill(p, syscall.SIGKILL)
		}
		_ = c.Process.Kill()
		_ = c.Wait()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		d := descendants(c.Process.Pid)
		if len(d) >= 3 { // the inner sh, its sleep 57, and sleep 58
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("descendants %v", d)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The expansion still works, from standard output alone.
func TestShellExpansionOutput(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	names, err := e.shellExpand("echo `echo one two; echo err >&2`", e.shellArgv)
	if err != nil || strings.Join(names, ",") != "one,two" {
		t.Fatalf("names %q err %v", names, err)
	}
}

// eioReader returns its data, then fails as a Linux pty master does once
// the command has closed the slave.
type eioReader struct {
	data string
	err  error
}

func (r *eioReader) Read(p []byte) (int, error) {
	if r.data != "" {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	return 0, r.err
}

// D448: EIO from the pty master is the end of the command's output, not an
// I/O error; another error is kept. (Simulated: not run on Linux.)
func TestCopyPTYEIO(t *testing.T) {
	var b strings.Builder
	eio := &os.PathError{Op: "read", Path: "/dev/ptmx", Err: syscall.EIO}
	if err := copyPTY(&b, &eioReader{"out\r\n", eio}); err != nil || b.String() != "out\r\n" {
		t.Fatalf("EIO: err %v, out %q", err, b.String())
	}
	b.Reset()
	other := &os.PathError{Op: "read", Path: "/dev/ptmx", Err: syscall.EBADF}
	if err := copyPTY(&b, &eioReader{"x", other}); !errors.Is(err, syscall.EBADF) {
		t.Fatalf("EBADF: err %v", err)
	}
	b.Reset()
	if err := copyPTY(&b, &eioReader{"y", io.EOF}); err != nil || b.String() != "y" {
		t.Fatalf("EOF: err %v, out %q", err, b.String())
	}
}
