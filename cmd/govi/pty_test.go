//go:build darwin || linux

package main

// PTY-level regression tests for terminal state management: what the editor
// writes to a real terminal and the termios it leaves behind. These caught
// nothing at the goterm layer because goterm advertises TERM=ansi (no
// smcup/rmcup) and never inspects termios.
//
// The bugs pinned here: a session started as goex must never enter the
// alternate screen buffer (ex is a scrolling line interface), and quitting
// from ex mode must not leave the tty raw or in the alternate screen (the old
// runExMode unconditionally Resume()d after shutdown had already Fini'd).

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"govi/internal/conformance"
)

const (
	smcup = "\x1b[?1049h" // enter alternate screen (xterm)
	rmcup = "\x1b[?1049l" // leave alternate screen
)

// ptySession spawns the built govi binary (optionally via a differently-named
// symlink) on a fresh PTY and collects everything it writes.
type ptySession struct {
	t      *testing.T
	cmd    *exec.Cmd
	master *os.File
	mu     sync.Mutex
	out    bytes.Buffer
}

func startPtySession(t *testing.T, progname string, args ...string) *ptySession {
	t.Helper()
	bin, err := conformance.GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}
	if progname != "govi" {
		link := filepath.Join(t.TempDir(), progname)
		if err := os.Symlink(bin, link); err != nil {
			t.Fatal(err)
		}
		bin = link
	}
	// -N: the tests do not look for recovery files on open.
	return startPtyCmd(t, exec.Command(bin, append([]string{"-n", "-N"}, args...)...))
}

// startPtyCmd starts cmd on a fresh PTY.
func startPtyCmd(t *testing.T, cmd *exec.Cmd) *ptySession {
	t.Helper()
	// The shell is /bin/sh, not the user's: :! runs $SHELL, and a shell's
	// own line reading may set the terminal's modes (ksh's read builtin
	// turns off icanon and echo), which would hide what govi set.
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "SHELL=/bin/sh")
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 80})
	if err != nil {
		t.Skipf("pty: %v", err)
	}
	s := &ptySession{t: t, cmd: cmd, master: master}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			if n > 0 {
				s.mu.Lock()
				s.out.Write(buf[:n])
				s.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		master.Close()
	})
	return s
}

func (s *ptySession) output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out.String()
}

// waitOutput waits until the session's output satisfies pred.
func (s *ptySession) waitOutput(pred func(string) bool) {
	s.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if pred(s.output()) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("timeout waiting for output; got %q", s.output())
}

func (s *ptySession) send(text string) {
	s.t.Helper()
	if _, err := s.master.WriteString(text); err != nil {
		s.t.Fatalf("pty write: %v", err)
	}
}

// waitExit waits for the editor to exit on its own.
func (s *ptySession) waitExit() {
	s.t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		s.t.Fatalf("editor did not exit; output %q", s.output())
	}
}

// assertCooked checks the pty's termios is back in canonical/echo mode -- what
// a line-mode program leaves behind. The pty pair shares one termios, so the
// master fd reflects what the child set on the slave.
func (s *ptySession) assertCooked() {
	s.t.Helper()
	tio, err := unix.IoctlGetTermios(int(s.master.Fd()), ioctlReadTermios)
	if err != nil {
		s.t.Fatalf("tcgetattr: %v", err)
	}
	if tio.Lflag&unix.ICANON == 0 || tio.Lflag&unix.ECHO == 0 {
		s.t.Errorf("tty left raw after exit: ICANON=%v ECHO=%v",
			tio.Lflag&unix.ICANON != 0, tio.Lflag&unix.ECHO != 0)
	}
}

// exFixture writes a small file for the pty sessions.
func exFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestPtyGoexStaysOffAltScreen: a goex session that never enters vi mode must
// never touch the alternate screen buffer, and must leave the tty cooked.
func TestPtyGoexStaysOffAltScreen(t *testing.T) {
	s := startPtySession(t, "goex", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, ":") })
	s.send("q\n")
	s.waitExit()
	if o := s.output(); strings.Contains(o, smcup) || strings.Contains(o, "\x1b[?47h") {
		t.Errorf("goex entered the alternate screen; output %q", o)
	}
	s.assertCooked()
}

// TestPtyGoexViTransition: :vi from a goex session enters the alternate
// screen; quitting from vi leaves it and restores the tty.
func TestPtyGoexViTransition(t *testing.T) {
	s := startPtySession(t, "goex", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, ":") })
	s.send("vi\n")
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	s.send(":q\r")
	s.waitExit()
	out := s.output()
	if last := strings.LastIndex(out, smcup); !strings.Contains(out[last:], rmcup) {
		t.Errorf("alternate screen not left after quit; output tail %q", out[last:])
	}
	s.assertCooked()
}

// TestPtyQuitFromExRestoresTerminal: vi -> Q -> q must leave the alternate
// screen exactly once and not re-enter it (the shutdown-then-Resume bug that
// left the tty raw in a cleared screen).
func TestPtyQuitFromExRestoresTerminal(t *testing.T) {
	s := startPtySession(t, "govi", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	s.send("Q")
	s.waitOutput(func(o string) bool { return strings.Contains(o, rmcup) })
	s.send("q\n")
	s.waitExit()
	out := s.output()
	if last := strings.LastIndex(out, smcup); strings.Contains(out[last+len(smcup):], smcup) || !strings.Contains(out[last:], rmcup) {
		t.Errorf("terminal not restored after ex-mode quit; output tail %q", out[last:])
	}
	s.assertCooked()
}

// TestPtySigQuitFirstExLine is D515. SIGQUIT in vi enters ex mode. A line
// typed while the raw reader is still shutting down used to be swallowed;
// the next line worked. The line sent just after the signal is that
// window. A line sent after the ex prompt is up is the ordinary cooked read.
func TestPtySigQuitFirstExLine(t *testing.T) {
	rec := t.TempDir()
	t.Setenv("GOTERM_ORACLE_PRESERVE", rec)
	path := exFixture(t)
	backInVi := func(o string) bool {
		rm := strings.LastIndex(o, rmcup)
		return rm >= 0 && strings.Contains(o[rm:], smcup)
	}
	t.Run("immediate", func(t *testing.T) {
		s := startPtySession(t, "govi", path)
		s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
		s.send("x")
		time.Sleep(150 * time.Millisecond)
		if err := s.cmd.Process.Signal(syscall.SIGQUIT); err != nil {
			t.Fatal(err)
		}
		// Long enough for the signal to be delivered, short enough that
		// the raw reader has not finished suspending. A write in the
		// same instant as the signal is still a vi key.
		time.Sleep(5 * time.Millisecond)
		s.send("vi\r")
		s.waitOutput(backInVi)
	})
	t.Run("after prompt", func(t *testing.T) {
		s := startPtySession(t, "govi", path)
		s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
		s.send("x")
		time.Sleep(150 * time.Millisecond)
		if err := s.cmd.Process.Signal(syscall.SIGQUIT); err != nil {
			t.Fatal(err)
		}
		s.waitOutput(func(o string) bool { return strings.Contains(o, rmcup) })
		s.send("vi\r")
		s.waitOutput(backInVi)
	})
}

// TestPtyKeysAcrossQ is review finding G-17. Keys typed one after another
// through Q, ex and the vi that goes back: a key that arrived while the screen
// was being suspended was lost, or turned up in vi.
func TestPtyKeysAcrossQ(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	for i := range 12 {
		gap := time.Duration(i) * 1500 * time.Microsecond
		path := exFixture(t)
		s := startPtySession(t, "govi", path)
		s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
		for _, k := range "Q1s/alpha/abcdefg\u00e9/\rvi\r" {
			s.send(string(k))
			time.Sleep(gap)
		}
		s.waitOutput(func(o string) bool {
			rm := strings.LastIndex(o, rmcup)
			return rm >= 0 && strings.Contains(o[rm:], smcup)
		})
		s.send("GiX\x1b:wq\r")
		s.waitExit()
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := "abcdefg\u00e9\nXbeta\n"; string(got) != want {
			t.Errorf("gap %v: file = %q, want %q", gap, got, want)
		}
	}
}

// TestPtyDelIsNotCtrlH: in the terminal, DEL (0x7f, the Backspace key on most
// keyboards) and ^H arrive as different keys, as nvi sees them: DEL in
// command mode is "^? isn't a vi command", ^H moves left, and ^V DEL enters
// a DEL. (The tcell fork reports DEL as KeyBackspace2 since v2.13.16.)
func TestPtyDelIsNotCtrlH(t *testing.T) {
	path := exFixture(t)
	s := startPtySession(t, "govi", path)
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send("\x7f")
	// The screen update may skip cells that already hold the right
	// character, so look for the end of the message only.
	s.waitOutput(func(o string) bool { return strings.Contains(o, "n't a vi command") })
	s.send("$\x08x")
	s.send("A\x16\x7f\x1b:wq\r")
	s.waitExit()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "alpa\x7f\nbeta\n"; string(got) != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

// TestPtySplitCursorKey covers D373: an <Esc> and the rest of a cursor key
// sequence that arrive apart, after tcell's decoder has given up on them, are
// still the cursor key while they come within escapetime (nvi times its
// terminal key maps with it), and with escapetime=0 however late they come.
// A key that continues no sequence lets the <Esc> go.
func TestPtySplitCursorKey(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	for _, c := range []struct {
		set  string
		wait time.Duration
	}{
		{"escapetime=5", 150 * time.Millisecond},
		{"escapetime=0", 400 * time.Millisecond},
	} {
		path := exFixture(t)
		s := startPtySession(t, "govi", path)
		s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
		s.send(":set " + c.set + "\r")
		s.send("jA\x1b")
		time.Sleep(c.wait)
		s.send("[AX\x1b:wq\r")
		s.waitExit()
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := "alphXa\nbeta\n"; string(got) != want {
			t.Errorf("%s, <Esc> %v [A: file = %q, want %q", c.set, c.wait, got, want)
		}
	}
}

// numberedFixture writes n lines "line 1".."line n" for the pty sessions.
func numberedFixture(t *testing.T, n int) string {
	t.Helper()
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	path := filepath.Join(t.TempDir(), "n.txt")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// exBottom is the cursor move to the start of the bottom row of the 24-row
// pty, where nvi starts ex (cl/cl_screen.c cl_screen).
const exBottom = "\x1b[24;1H"

// D176: ex mode -- Q from vi, or a session started with -e -- starts on the
// bottom row of the terminal, so its prompt and output scroll up from there.
// Q writes nvi's newline there first (v_exmode, D367), so the last row the
// normal screen showed scrolls up and a blank row comes before the ':'.
func TestPtyExModeStartsAtBottom(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	s.send("Q")
	s.waitOutput(func(o string) bool {
		i := strings.LastIndex(o, rmcup)
		return i >= 0 && strings.Contains(o[i:], exBottom+"\r\n:")
	})
	s.send("q\n")
	s.waitExit()

	s = startPtySession(t, "govi", "-e", exFixture(t))
	s.waitOutput(func(o string) bool {
		i := strings.Index(o, exBottom)
		return i >= 0 && strings.Contains(o[i:], "f.txt") && strings.HasSuffix(o, ":")
	})
	s.send("q\n")
	s.waitExit()
}

// D363, D367: :sh in ex mode writes nvi's newline before the shell runs (a
// blank row after the ":sh" line), and a shell that fails is reported with
// the command nvi ran, "<shell> -i".
func TestPtyExShellNewline(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", "-e", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, ":") })
	s.send("set shell=/usr/bin/false\n")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "false\r\n:") })
	s.send("sh\n")
	const msg = "/usr/bin/false -i: exited with status 1"
	s.waitOutput(func(o string) bool { return strings.Contains(o, msg) })
	o := s.output()
	i := strings.LastIndex(o, "sh\r\n")
	if i < 0 || !strings.HasPrefix(o[i:], "sh\r\n\r\n") {
		t.Errorf("no blank row after the :sh line: %q", o)
	}
	s.send("q\n")
	s.waitExit()
}

// D288: ^D at the start of the ex ":" line scrolls (nvi's ^D command); it
// does not leave ex mode.
func TestPtyExCtrlDScrolls(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", "-e", numberedFixture(t, 40))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, ":") })
	s.send("1\n")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "line 1") && strings.HasSuffix(o, ":") })
	s.send("\x04")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "line 12") && strings.HasSuffix(o, ":") })
	if o := s.output(); strings.Contains(o, smcup) {
		t.Fatalf("^D left ex mode: %q", o)
	}
	s.send("q\n")
	s.waitExit()
}

// D618: a ^D after typed text is dropped, however often it is typed, in a
// command and in a/i/c text; after blanks only it scrolls at once. None of
// them leaves ex mode (nvi ex_txt).
func TestPtyExCtrlDInLine(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", "-e", numberedFixture(t, 40))
	step := func(keys, want string) {
		t.Helper()
		before := len(s.output())
		s.send(keys)
		s.waitOutput(func(o string) bool { return strings.HasSuffix(o[before:], want) })
	}
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, ":") })
	step("set scroll=2 ai\n", "\r\n:")
	step("3\n", "line 3\r\n:")
	// BSD's terminal driver echoes a ^D as "^D\b\b", Linux's not at all.
	eof, pause := "^D\b\b", 0*time.Millisecond
	if runtime.GOOS == "linux" {
		eof, pause = "", 100*time.Millisecond
	}
	ctrlD := func(typed string) {
		t.Helper()
		step(typed+"\x04", typed+eof)
		time.Sleep(pause)
	}
	ctrlD("2")
	ctrlD("")
	step("p\n", "\r\n:")
	step(".=\n", "\r\n2\r\n:")
	step(" \x04", "line 3\r\nline 4\r\n:")
	step("a\n", "a\r\n")
	ctrlD("te")
	ctrlD("")
	step("xt\n.\n", "\r\n:")
	step("4,5p\n", "line 4\r\ntext\r\n:")
	if o := s.output(); strings.Contains(o, smcup) {
		t.Fatalf("^D left ex mode: %q", o)
	}
	s.send("q!\n")
	s.waitExit()
}

// D204: ^C at the ex ":" prompt starts a new line and prompts again, with
// no message and no bell (nvi ex.c).
func TestPtyExInterruptAtPrompt(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", "-e", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, ":") })
	before := len(s.output())
	s.send("abc\x03")
	s.waitOutput(func(o string) bool { return len(o) > before && strings.HasSuffix(o, "\n:") })
	if tail := s.output()[before:]; strings.Contains(tail, "\a") || strings.Contains(tail, "Interrupted") {
		t.Errorf("^C at the prompt: %q", tail)
	}
	s.send("q\n")
	s.waitExit()
}

// D307: in the terminal :!cmd leaves the alternate screen and runs on the
// terminal, cooked, with the terminal as its input: an interactive command
// reads what is typed. The continue prompt comes on the normal screen, ':'
// there runs another ex command, and a key returns to the editor. A ^C
// while a command runs goes to the command; the editor stays, and says
// "Interrupted". :q at the prompt leaves from the normal screen.
func TestPtyBangOnTerminal(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send(":!stty -a; read x; echo got $x\r")
	s.waitOutput(func(o string) bool {
		i := strings.LastIndex(o, smcup)
		return strings.Contains(o[i:], rmcup)
	})
	tio, err := unix.IoctlGetTermios(int(s.master.Fd()), ioctlReadTermios)
	if err != nil {
		t.Fatal(err)
	}
	if tio.Lflag&unix.ICANON == 0 || tio.Lflag&unix.ECHO == 0 || tio.Lflag&unix.ISIG == 0 {
		t.Fatalf("the command does not run on a cooked terminal: lflag %#x", tio.Lflag)
	}
	const prompt = "Press any key to continue [: to enter more ex commands]: "
	s.send("hello\r")
	s.waitOutput(func(o string) bool {
		i := strings.LastIndex(o, "got hello")
		return i >= 0 && strings.Contains(o[i:], prompt)
	})
	// The modes the command started with, as stty saw them.
	o := s.output()
	modes := strings.Fields(o[strings.LastIndex(o, rmcup):strings.LastIndex(o, "got hello")])
	for _, m := range []string{"icanon", "echo", "isig"} {
		if !slices.Contains(modes, m) {
			t.Fatalf("the command does not start on a cooked terminal: no %q in %q", m, modes)
		}
	}
	s.send(":!echo two\r")
	s.waitOutput(func(o string) bool {
		i := strings.LastIndex(o, "two\r\n")
		return i >= 0 && strings.Contains(o[i:], prompt)
	})
	if o := s.output(); strings.Count(o, smcup) != 1 {
		t.Fatalf("the display came back before the wait ended: %q", o)
	}
	s.send("x")
	s.waitOutput(func(o string) bool { return strings.Count(o, smcup) == 2 })

	s.send(":!sleep 10\r")
	s.waitOutput(func(o string) bool { return strings.Count(o, rmcup) == 2 })
	time.Sleep(200 * time.Millisecond)
	s.send("\x03")
	s.waitOutput(func(o string) bool {
		i := strings.LastIndex(o, smcup)
		return strings.Count(o, smcup) == 3 && strings.Contains(o[i:], "Interrupted")
	})
	if o := s.output(); !strings.Contains(o, "sleep 10: received signal: Interrupt") {
		t.Fatalf("no report of how the interrupted command ended: %q", o)
	}
	// :q at the terminal prompt: a plain prompt, then the editor exits
	// from the normal screen, leaving the terminal cooked.
	s.send(":!true\r")
	s.waitOutput(func(o string) bool {
		return strings.Count(o, rmcup) == 3 && strings.Contains(o[strings.LastIndex(o, rmcup):], prompt)
	})
	s.send(":q\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "Press any key to continue: ") })
	s.send("x")
	s.waitExit()
	if o := s.output(); strings.Count(o, smcup) != 3 {
		t.Errorf("the display came back before the exit: %q", o[strings.LastIndex(o, rmcup):])
	}
	s.assertCooked()
}

// D629: leaving from the full-screen display after a :!cmd ends the line of
// the continue prompt left on the normal screen, so that the shell's prompt
// gets a line of its own. With nothing left there, nothing is written.
func TestPtyQuitEndsPromptLine(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	for _, c := range []struct {
		keys []string // each waits for the display to come back
		want bool
	}{
		{nil, false},
		{[]string{":!echo hi\r", "x"}, true},
		{[]string{":r !echo hi\r"}, false},
	} {
		s := startPtySession(t, "govi", exFixture(t))
		s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
		for _, k := range c.keys {
			s.send(k)
			if k == "x" {
				s.waitOutput(func(o string) bool { return strings.Count(o, smcup) == 2 })
			} else if c.want {
				s.waitOutput(func(o string) bool { return strings.Contains(o, "more ex commands]: ") })
			} else {
				s.waitOutput(func(o string) bool { return strings.Contains(o, "hi") })
			}
		}
		s.send(":q!\r")
		s.waitExit()
		o := s.output()
		if got := strings.Contains(o[strings.LastIndex(o, rmcup):], "\n"); got != c.want {
			t.Errorf("%q: newline after the last rmcup %v, want %v: %q", c.keys, got, c.want, o[strings.LastIndex(o, rmcup):])
		}
	}
}

// D247: vi -l writes lisp's message on the terminal's last row before vi's
// screen covers it.
func TestPtyLispFlagMessage(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", "-l", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send(":q!\r")
	s.waitExit()
	o := s.output()
	at, vi := strings.Index(o, "The lisp option is not implemented"), strings.Index(o, smcup)
	if at < 0 || at > vi || !strings.Contains(o[:at], "\x1b[24;1H") {
		t.Errorf("before vi's screen: %q", o[:vi])
	}
}

// D318: :r !cmd in vi gives the command the terminal as its standard input,
// as nvi's FILTER_READ does, without leaving the alternate screen: the
// terminal is cooked meanwhile, at the start of the bottom row, and the
// command's output is read into the file.
func TestPtyReadFilterOnTerminal(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	path := exFixture(t)
	s := startPtySession(t, "govi", path)
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send(":r !read x; echo got $x\r")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "\x1b[24;1H") })
	tio, err := unix.IoctlGetTermios(int(s.master.Fd()), ioctlReadTermios)
	if err != nil {
		t.Fatal(err)
	}
	if tio.Lflag&unix.ICANON == 0 || tio.Lflag&unix.ECHO == 0 || tio.Lflag&unix.ISIG == 0 {
		t.Fatalf("the command does not read a cooked terminal: lflag %#x", tio.Lflag)
	}
	s.send("hello\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "got hello") })
	if o := s.output(); strings.Contains(o, rmcup) || strings.Count(o, smcup) != 1 {
		t.Fatalf("the read left the alternate screen: %q", o)
	}
	s.send(":w\r")
	want := "alpha\ngot hello\nbeta\n"
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(path)
		if string(b) == want {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("file = %q, want %q", b, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.send(":q\r")
	s.waitExit()
	s.assertCooked()
}

// D306: Q, then vi, rings no bell: the event that woke the screen loop's
// event goroutine when Q left it is not taken for a typed ^C when the screen
// comes back. A real ^C still rings.
func TestPtyQThenViNoBell(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	s.send("Q")
	s.waitOutput(func(o string) bool { return strings.Contains(o, rmcup) && strings.HasSuffix(o, ":") })
	s.send("vi\r")
	s.waitOutput(func(o string) bool {
		return strings.Count(o, smcup) == 2 && strings.Contains(o[strings.LastIndex(o, smcup):], "alpha")
	})
	s.send(":set noflash ts?\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "tabstop=8") })
	if o := s.output(); strings.Contains(o, "\a") {
		t.Fatalf("bell after Q and vi: %q", o[strings.LastIndex(o, smcup):])
	}
	s.send("\x03")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "\a") })
	s.send(":q\r")
	s.waitExit()
}

// D447: a :sh in a startup file runs before the screen has started. When the
// shell exits the editor goes on; it used to crash resuming that screen.
func TestPtyStartupShell(t *testing.T) {
	bin, err := conformance.GoviBinary() // builds it: before HOME changes
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("EXINIT", "sh")
	s := startPtyCmd(t, exec.Command(bin, "-N", exFixture(t)))
	s.send("echo in-the-$((40+2))-shell\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, "in-the-42-shell") })
	s.send("exit\r")
	// nvi's newline before the shell is startup output: Enter is asked for
	// (D631).
	s.waitOutput(func(o string) bool {
		return strings.Contains(o, "Press Enter to continue: ") || strings.Contains(o, "panic")
	})
	s.send("\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) || strings.Contains(o, "panic") })
	if o := s.output(); strings.Contains(o, "panic") {
		t.Fatalf("crash when the shell exits: %q", o[strings.Index(o, "panic"):])
	}
	s.send(":q\r")
	s.waitExit()
}

// D343: at the startup "Press Enter to continue: " (here after a failing -c
// command) every character but the newline rings the bell, as nvi's wait
// loop does (common/main.c). D342: a ^C there ends the wait instead of
// killing the editor; vi starts, and its first command reports
// "Interrupted" (the flag nvi's wait leaves set).
func TestPtyStartupPrompt(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	prompt := "Press Enter to continue: "
	s := startPtySession(t, "govi", "-c", "zzz", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, prompt) })
	s.send("ab\x1b\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	o := s.output()
	o = o[strings.Index(o, prompt):strings.Index(o, smcup)]
	if n := strings.Count(o, "\a"); n != 3 {
		t.Errorf("%d bells at the prompt, want 3: %q", n, o)
	}
	s.send(":q\r")
	s.waitExit()

	s = startPtySession(t, "govi", "-c", "zzz", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, prompt) })
	s.send("\x03")
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	s.send("x")
	s.waitOutput(func(o string) bool { return strings.Contains(o[strings.Index(o, smcup):], "Interrupted") })
	s.send(":q!\r")
	s.waitExit()
}
