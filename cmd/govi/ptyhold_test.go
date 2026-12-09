//go:build darwin || linux

package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// waitFile waits until the file at path holds want.
func waitFile(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(path)
		if string(b) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("file = %q, want %q", b, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// D459: a filter that reads /dev/tty gets the keys typed, as in nvi: govi
// stops reading the terminal while the filter runs and leaves it in nvi's vi
// mode (no echo, a key at a time, ^C a signal). The keys typed after the
// filter ended are govi's again.
func TestPtyFilterReadsTerminal(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	path := exFixture(t)
	s := startPtySession(t, "govi", path)
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send(":1!sh -c 'read x </dev/tty; echo got $x'\r")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "\x1b[24;1H") })
	tio, err := unix.IoctlGetTermios(int(s.master.Fd()), ioctlReadTermios)
	if err != nil {
		t.Fatal(err)
	}
	if tio.Lflag&(unix.ICANON|unix.ECHO) != 0 || tio.Lflag&unix.ISIG == 0 || tio.Iflag&unix.ICRNL != 0 {
		t.Fatalf("the filter does not have nvi's vi mode: lflag %#x iflag %#x", tio.Lflag, tio.Iflag)
	}
	s.send("hi\n")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "got hi") })
	s.send("Azz\x1b:w\r")
	waitFile(t, path, "got hizz\nbeta\n")
	if o := s.output(); strings.Contains(o, rmcup) || strings.Count(o, smcup) != 1 {
		t.Fatalf("the filter left the alternate screen: %q", o)
	}
	s.send(":q\r")
	s.waitExit()
	s.assertCooked()
}

// D459: :w !cmd's utility reads the terminal too; its output is shown at
// the continue prompt.
func TestPtyWriteFilterReadsTerminal(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send(":w !sh -c 'read x </dev/tty; wc -l; echo got $x'\r")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "\x1b[24;1H") })
	s.send("pw\n")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "got pw") && strings.Contains(o, "Press any key") })
	s.send("\r:q\r")
	s.waitExit()
	s.assertCooked()
}

// D459: ^C stops a filter that waits for the terminal, through the
// terminal's own signal, and the buffer keeps its lines (D449).
func TestPtyFilterInterruptOnTerminal(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	path := exFixture(t)
	s := startPtySession(t, "govi", path)
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send(":1!sh -c 'read x </dev/tty; echo got $x'\r")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "\x1b[24;1H") })
	s.send("h\x03")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "Interrupted") })
	s.send(":w\r")
	waitFile(t, path, "alpha\nbeta\n")
	s.send(":q\r")
	s.waitExit()
	s.assertCooked()
}

// D458: in ex mode an interrupted filter is reported as nvi's proc_wait
// reports it, before ex's "!" and the "Interrupted".
func TestPtyExFilterInterruptMessages(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", "-e", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, ":") })
	s.send("%!sleep 81; echo done\n")
	time.Sleep(300 * time.Millisecond)
	s.send("\x03")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "Interrupted") })
	o := s.output()
	i := strings.Index(o, "sleep 81; echo done: received signal: Interrupt")
	j := strings.Index(o, "!\r\n")
	k := strings.Index(o, "Interrupted")
	if i < 0 || j < i || k < j {
		t.Fatalf("want the signal message, \"!\", \"Interrupted\" in order: %q", o)
	}
	s.send("q!\n")
	s.waitExit()
	s.assertCooked()
}

// D458: a -c filter's interrupt is reported as in ex, without the
// "Interrupted", and the startup prompt waits; vi reports the interrupt
// after its first command. A -c :r !cmd fails without looking at the
// interrupt, and vi starts without the wait.
func TestPtyStartupCmdInterrupted(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	prompt := "Press Enter to continue: "
	s := startPtySession(t, "govi", "-c", "%!sleep 82; echo done", exFixture(t))
	time.Sleep(300 * time.Millisecond)
	s.send("\x03")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, prompt) })
	if o := s.output(); !strings.Contains(o, "-c option, 1: sleep 82; echo done: received signal: Interrupt") ||
		strings.Contains(o, "Interrupted") {
		t.Fatalf("startup output %q", o)
	}
	time.Sleep(200 * time.Millisecond)
	if strings.Contains(s.output(), smcup) {
		t.Fatal("vi started without the Enter")
	}
	s.send("\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	s.send("x")
	s.waitOutput(func(o string) bool { return strings.Contains(o[strings.Index(o, smcup):], "Interrupted") })
	s.send(":q!\r")
	s.waitExit()

	s = startPtySession(t, "govi", "-c", "r !sleep 83", exFixture(t))
	time.Sleep(300 * time.Millisecond)
	s.send("\x03")
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	if o := s.output(); !strings.Contains(o, prompt) {
		t.Fatalf("no prompt before vi: %q", o)
	}
	s.send("x")
	s.waitOutput(func(o string) bool { return strings.Contains(o[strings.Index(o, smcup):], "Interrupted") })
	s.send(":q!\r")
	s.waitExit()
}
