//go:build unix

package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// D458: an interrupted utility in ex mode and at a startup command is
// reported as nvi's proc_wait reports it; vi shows only "Interrupted".
// D459: in vi a command run through pipes has the terminal held for it.

// newExIntrEngine is newTestEngine in ex mode with shell=/bin/sh.
func newExIntrEngine(t *testing.T, content string) (*Engine, string) {
	t.Helper()
	e, _, path := newTestEngine(t, content)
	e.exExecute("set shell=/bin/sh")
	e.EnterEx()
	return e, path
}

// exFeedInterrupted feeds line to ex on another goroutine, waits for the
// child of childCmd to write its pid to pidf, interrupts as the terminal's
// ^C does, and returns what ex printed.
func exFeedInterrupted(t *testing.T, e *Engine, line, pidf string) []string {
	t.Helper()
	done := make(chan []ExLine, 1)
	go func() { done <- e.ExFeed(line) }()
	pid := waitPid(t, pidf)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	e.Interrupt()
	select {
	case lines := <-done:
		e.ClearInterrupt()
		return exLineTexts(lines)
	case <-time.After(10 * time.Second):
		t.Fatal("the command did not return after the interrupt")
	}
	return nil
}

// signalMsg is proc_wait's message for cmd killed by SIGINT, with the
// command cut to 20 characters.
func signalMsg(cmd string) string {
	if len(cmd) > 20 {
		cmd = cmd[:20] + " ..."
	}
	return cmd + ": received signal: Interrupt"
}

func TestInterruptExFilterMessages(t *testing.T) {
	bothModes(t, func(t *testing.T) {
		e, _ := newExIntrEngine(t, "a\nb\n")
		pidf := filepath.Join(t.TempDir(), "pid")
		cmd := childCmd(pidf, 71, false)
		got := exFeedInterrupted(t, e, "%!"+cmd, pidf)
		want := []string{signalMsg(cmd), "!", "Interrupted"}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("ex printed %q, want %q", got, want)
		}
		if n := e.scr.lineCount(); n != 2 {
			t.Fatalf("the buffer has %d lines, want its 2 (D449)", n)
		}
	})
}

// :w ! shows what the utility wrote before the ^C, then how it ended; the
// command fails, so no "!".
func TestInterruptExWriteFilterMessages(t *testing.T) {
	e, _ := newExIntrEngine(t, "a\n")
	pidf := filepath.Join(t.TempDir(), "pid")
	cmd := "echo early; " + childCmd(pidf, 72, false)
	got := exFeedInterrupted(t, e, "w !"+cmd, pidf)
	want := []string{"early", signalMsg(cmd), "Interrupted"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ex printed %q, want %q", got, want)
	}
}

// :r ! echoes its "!" first, as nvi's ex_read does.
func TestInterruptExReadFilterMessages(t *testing.T) {
	e, _ := newExIntrEngine(t, "a\n")
	pidf := filepath.Join(t.TempDir(), "pid")
	cmd := childCmd(pidf, 73, false)
	got := exFeedInterrupted(t, e, "r !"+cmd, pidf)
	want := []string{"!", signalMsg(cmd), "Interrupted"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ex printed %q, want %q", got, want)
	}
}

// A shell expansion: argv_sexp's read fails, proc_wait names the shell, and
// the expansion fails.
func TestInterruptExExpansionMessages(t *testing.T) {
	e, path := newExIntrEngine(t, "a\n")
	pidf := filepath.Join(t.TempDir(), "pid")
	got := exFeedInterrupted(t, e, "e `"+childCmd(pidf, 74, false)+"`", pidf)
	want := []string{"I/O error: sh", "sh: received signal: Interrupt", "Shell expansion failed", "Interrupted"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ex printed %q, want %q", got, want)
	}
	if e.scr.name != path {
		t.Fatalf("the file changed to %q", e.scr.name)
	}
}

// vi drops the messages: only "Interrupted" (nvi vi/vs_msg.c).
func TestInterruptViNoMessages(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	pidf := filepath.Join(t.TempDir(), "pid")
	err, _ := interruptAfterPid(t, e, "w !"+childCmd(pidf, 75, false), pidf)
	if !errors.Is(err, errInterrupted) || err.Error() != "Interrupted" {
		t.Fatalf("err = %v, want Interrupted", err)
	}
	if lines, _, _ := page(e); lines != nil {
		t.Fatalf("vi showed %q", lines)
	}
}

// runStartupInterrupted runs cmd as the -c command, interrupting it once its
// child has written its pid.
func runStartupInterrupted(t *testing.T, e *Engine, cmd, pidf string) {
	t.Helper()
	done := make(chan bool, 1)
	go func() { done <- e.RunStartupCmd(cmd, false) }()
	pid := waitPid(t, pidf)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	e.Interrupt()
	select {
	case <-done:
		e.ClearInterrupt()
	case <-time.After(10 * time.Second):
		t.Fatal("the -c command did not return after the interrupt")
	}
}

// -c: the messages carry the "-c option, 1: " place; no "Interrupted" is
// printed, vi reports it after its first command. A filter waits for Enter
// (the interrupt has been seen); a failing :r !cmd does not.
func TestStartupCmdInterrupted(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	e.exExecute("set shell=/bin/sh")
	pidf := filepath.Join(t.TempDir(), "pid")
	cmd := childCmd(pidf, 76, false)
	runStartupInterrupted(t, e, "%!"+cmd, pidf)
	got := e.TakeStartupOutput()
	want := []string{"-c option, 1: " + signalMsg(cmd), "!"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("startup output %q, want %q", got, want)
	}
	if intr, noWait := e.TakeStartupInterrupt(); !intr || noWait {
		t.Fatalf("TakeStartupInterrupt = %v, %v; want true, false", intr, noWait)
	}
	if intr, _ := e.TakeStartupInterrupt(); intr {
		t.Fatal("the interrupt was reported twice")
	}

	e2, _, _ := newTestEngine(t, "a\n")
	e2.exExecute("set shell=/bin/sh")
	pidf2 := filepath.Join(t.TempDir(), "pid")
	cmd2 := childCmd(pidf2, 77, false)
	runStartupInterrupted(t, e2, "r !"+cmd2, pidf2)
	got = e2.TakeStartupOutput()
	want = []string{"!", "-c option, 1: " + signalMsg(cmd2)}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("startup output %q, want %q", got, want)
	}
	if intr, noWait := e2.TakeStartupInterrupt(); !intr || !noWait {
		t.Fatalf("TakeStartupInterrupt = %v, %v; want true, true", intr, noWait)
	}
}

// A command in the editor's group gets the terminal's ^C itself and may be
// done before the editor's copy of the SIGINT arrives: it is still reported
// as interrupted (awaitCmd's intrGrace), not as failed.
func TestTerminalInterruptRace(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	pidf := filepath.Join(t.TempDir(), "pid")
	go func() {
		pid := waitPid(t, pidf)
		waitGone(pid, 5*time.Second)
		e.InterruptSignal()
	}()
	_, err := e.runShellCmd("echo $$ > "+pidf+"; sleep 0.2; kill -INT $$", "", 80, 24)
	if !errors.Is(err, errInterrupted) {
		t.Fatalf("err = %v, want Interrupted", err)
	}
	_, werr, ok := intrResult(err)
	if sig, _, killed := killedBySignal(werr); !ok || !killed || sig != syscall.SIGINT {
		t.Fatalf("intrResult = %v, %v; want the SIGINT death", werr, ok)
	}
	e.ClearInterrupt()

	// With no interrupt coming, the death is the command's own failure.
	start := time.Now()
	_, err = e.runShellCmd("kill -INT $$", "", 80, 24)
	if errors.Is(err, errInterrupted) || !endedOnInterrupt(err) {
		t.Fatalf("err = %v, want the command's SIGINT death", err)
	}
	if d := time.Since(start); d < intrGrace {
		t.Fatalf("returned after %v, before the grace of %v", d, intrGrace)
	}
}

// The terminal's ^C (InterruptSignal) has reached a command in the editor's
// group already: the engine sends it no second SIGINT, and only kills what
// is left once cmdKillDelay is up. Interrupt sends one.
func TestInterruptSignalSendsNoSecond(t *testing.T) {
	old := ttyShared
	ttyShared = func() bool { return true }
	t.Cleanup(func() { ttyShared = old })
	setKillDelay(t, 400*time.Millisecond)
	for _, bySignal := range []bool{true, false} {
		e, _, _ := newTestEngine(t, "a\n")
		dir := t.TempDir()
		pidf, mark := filepath.Join(dir, "pid"), filepath.Join(dir, "mark")
		cmd := "trap 'echo int >> " + mark + "' INT; echo $$ > " + pidf + "; while :; do sleep 0.05; done"
		done := make(chan error, 1)
		go func() {
			_, err := e.runShellCmd(cmd, "", 80, 24)
			done <- err
		}()
		pid := waitPid(t, pidf)
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		if bySignal {
			e.InterruptSignal()
		} else {
			e.Interrupt()
		}
		if err := <-done; !errors.Is(err, errInterrupted) {
			t.Fatalf("err = %v", err)
		}
		time.Sleep(200 * time.Millisecond)
		_, statErr := os.Stat(mark)
		if got := statErr == nil; got == bySignal {
			t.Errorf("InterruptSignal %v: the command got a SIGINT from the engine: %v", bySignal, got)
		}
		if !waitGone(pid, 3*time.Second) {
			t.Fatalf("the command %d was not killed", pid)
		}
		e.ClearInterrupt()
	}
}

// holdStub is a host that holds the terminal for a command (TermHolder):
// it counts holds and releases, and gives tty as the terminal.
type holdStub struct {
	captureFrontend
	holds, releases int
	tty             *os.File
}

func (f *holdStub) TermHold() (*os.File, func()) {
	f.holds++
	return f.tty, func() { f.releases++ }
}

func newHoldEngine(t *testing.T, content string) (*Engine, *holdStub) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	fe := &holdStub{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(10, 40)
	e.exExecute("set shell=/bin/sh")
	return e, fe
}

// D459: in vi the commands run through pipes hold the terminal while they
// run, and release it; a shell expansion takes it as its standard input, as
// nvi's argv_sexp shell inherits it. Ex mode and the startup command do
// not hold it: the host is not reading it then.
func TestHoldTerminal(t *testing.T) {
	e, fe := newHoldEngine(t, "a\nb\n")
	for _, c := range []string{":1!tr a A\r", ":w !cat\r", ":r !echo x\r", "!!sort\r"} {
		fe.holds, fe.releases = 0, 0
		drive(e, c)
		drive(e, " ")
		if fe.holds != 1 || fe.releases != 1 {
			t.Errorf("%q: %d holds, %d releases; want 1 and 1", c, fe.holds, fe.releases)
		}
	}
	if got := string(e.scr.lineRunes(1)); got != "A" {
		t.Fatalf("line 1 = %q, want the filter's A", got)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	w.WriteString("hi\n")
	w.Close()
	fe.tty, fe.holds, fe.releases = r, 0, 0
	drive(e, ":e! `read x; echo zz$x`\r")
	if fe.holds != 1 || fe.releases != 1 {
		t.Fatalf("expansion: %d holds, %d releases", fe.holds, fe.releases)
	}
	if want := filepath.Join(e.cwd, "zzhi"); e.scr.name != "zzhi" && e.scr.name != want {
		t.Fatalf("the expansion read %q, want zzhi from the terminal", e.scr.name)
	}

	fe.tty, fe.holds = nil, 0
	e.EnterEx()
	e.ExFeed("1!tr A a")
	if fe.holds != 0 {
		t.Fatalf("ex mode held the terminal %d times", fe.holds)
	}

	e2, fe2 := newHoldEngine(t, "a\n")
	e2.RunStartupCmd("%!tr a b", false)
	if fe2.holds != 0 {
		t.Fatalf("the startup command held the terminal %d times", fe2.holds)
	}
}

// The terminal is released when the command cannot even start.
func TestHoldTerminalReleasedOnStartFailure(t *testing.T) {
	e, fe := newHoldEngine(t, "a\n")
	e.exExecute("set shell=/nonexistent/sh")
	drive(e, ":1!true\r")
	if fe.holds != fe.releases {
		t.Fatalf("%d holds, %d releases", fe.holds, fe.releases)
	}
}
