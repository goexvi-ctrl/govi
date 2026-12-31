package smshrun

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func never() bool { return false }

func TestRunInterrupt(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ cmd, stdin, want string }{
		{"while :; do :; done", "", ""},
		{"echo a; sleep 60; echo b", "", "a\n"},
		{"sh", "echo a\nsleep 60\necho b\n", "a\n"},
		{"wc /dev/zero", "", ""},
		{"trap 'echo bye' EXIT; sleep 60", "", "bye\n"},
	} {
		start, asked := time.Now(), 0
		out, errOut, status, err := New().Run(tc.cmd, tc.stdin, dir, 80, 24, func() bool {
			asked++
			return asked > 2
		})
		if out != tc.want || errOut != "" || status != 130 || err != nil {
			t.Errorf("%s: %q %q %d %v, want %q", tc.cmd, out, errOut, status, err, tc.want)
		}
		if d := time.Since(start); d > 900*time.Millisecond {
			t.Errorf("%s: stopped after %v", tc.cmd, d)
		}
		if asked != 3 {
			t.Errorf("%s: asked %d times", tc.cmd, asked)
		}
	}

	// What does not stop is left behind.
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	defer func(d time.Duration) { quitAfter = d }(quitAfter)
	quitAfter = 50 * time.Millisecond
	out, _, status, _ := New().Run("echo a; cat fifo", "", dir, 80, 24, func() bool { return true })
	if out != "a\n" || status != 130 {
		t.Errorf("cat fifo: %q %d", out, status)
	}
	f, err := os.OpenFile(fifo, os.O_WRONLY, 0) // lets the open go on
	if err == nil {
		f.Close()
	}
}

// wait collects what the session writes until no command is running.
func wait(t *testing.T, s *Session) string {
	t.Helper()
	var b strings.Builder
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		running := s.Running()
		b.WriteString(s.Output())
		if !running {
			return b.String()
		}
	}
	t.Fatalf("still running, after %.200q", b.String())
	return ""
}

func TestSession(t *testing.T) {
	was, _ := os.Getwd()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	s := OpenSession(dir, 100, 30, time.Minute)
	defer s.Close()
	for _, tc := range []struct{ line, want, prompt string }{
		{"echo hello $COLUMNS $LINES", "hello 100 30\n", "smsh$ "},
		{"x=42; mkdir d; cd d", "", "smsh$ "},
		{"echo $x; pwd", "42\n" + dir + "/d\n", "smsh$ "},
		{"for n in a b; do", "", "> "},
		{`echo "<$n>"; done`, "<a>\n<b>\n", "smsh$ "},
		{"seq 1 100000 | tail -n 1", "100000\n", "smsh$ "},
		{"printf 'a\\0b\\n'", "ab\n", "smsh$ "},
	} {
		s.Feed(tc.line, time.Minute)
		if got := wait(t, s); got != tc.want || s.Prompt() != tc.prompt {
			t.Errorf("%s: %q, then %q", tc.line, got, s.Prompt())
		}
	}
	if now, _ := os.Getwd(); now != was {
		t.Errorf("the process went to %s", now)
	}

	// More than fits is waited for, and complete.
	s.Feed("seq 1 100000", 0)
	if got := wait(t, s); strings.Count(got, "\n") != 100000 || !strings.HasSuffix(got, "\n100000\n") {
		t.Errorf("seq: %d bytes", len(got))
	}
	// A character is not cut in two.
	os.WriteFile(filepath.Join(dir, "half1"), []byte("a\xc3"), 0o666)
	os.WriteFile(filepath.Join(dir, "half2"), []byte("\xa9b"), 0o666)
	s.Feed("cat ../half1; sleep 0.2; cat ../half2", 50*time.Millisecond)
	if first, rest := s.Output(), wait(t, s); first != "a" || rest != "\u00e9b" {
		t.Errorf("got %q and %q", first, rest)
	}

	s.Feed("trap 'echo bye' EXIT; exit", time.Minute)
	if got := wait(t, s); got != "bye\n" || !s.Exited() {
		t.Errorf("exit: %q, %v", got, s.Exited())
	}
}

func TestSessionInterrupt(t *testing.T) {
	s := OpenSession(t.TempDir(), 0, 0, time.Minute)
	defer s.Close()
	for _, line := range []string{
		"sleep 60; echo no",
		"while :; do :; done",
		"while :; do echo x; done", // waits for the host to collect
		"sh -c 'sleep 60'; echo no",
	} {
		s.Feed(line, 20*time.Millisecond)
		if !s.Running() || s.Prompt() != "" {
			t.Fatalf("%s: not running, prompt %q", line, s.Prompt())
		}
		s.Feed("echo no", 0) // has to wait its turn: nothing
		s.Interrupt()
		if got := wait(t, s); strings.Contains(got, "no") {
			t.Errorf("%s: %q", line, got)
		}
		s.Feed("echo $?", time.Minute)
		if got := wait(t, s); got != "130\n" {
			t.Errorf("%s: then %q", line, got)
		}
	}
	// Right after the start.
	for i := 0; i < 50; i++ {
		s.Feed("sleep 60", 0)
		s.Interrupt()
		wait(t, s)
	}
	// At the prompt it drops an unfinished command.
	s.Feed("if true", time.Minute)
	if s.Prompt() != "> " {
		t.Fatalf("prompt %q", s.Prompt())
	}
	s.Interrupt()
	if s.Prompt() != "smsh$ " {
		t.Errorf("prompt %q", s.Prompt())
	}
}

// Closing the view ends what runs in it, the background jobs too, and lets the
// EXIT trap clean up.
func TestSessionClose(t *testing.T) {
	for _, line := range []string{
		"sleep 60",
		"while :; do echo x; done",
		":",
		"(while :; do echo x >>log; sleep 0.01; done) &",
	} {
		dir := t.TempDir()
		s := OpenSession(dir, 0, 0, time.Minute)
		s.Feed("trap 'echo bye >trap' EXIT", time.Minute)
		s.Feed(line, 20*time.Millisecond)
		s.Close()
		trap := filepath.Join(dir, "trap")
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			if b, _ := os.ReadFile(trap); string(b) == "bye\n" {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("%s: the trap did not run", line)
			}
		}
		log := filepath.Join(dir, "log")
		if _, err := os.Stat(log); err == nil {
			time.Sleep(closeWait + 100*time.Millisecond)
			a, _ := os.ReadFile(log)
			time.Sleep(100 * time.Millisecond)
			if b, _ := os.ReadFile(log); len(a) != len(b) {
				t.Errorf("%s: still running", line)
			}
		}
	}
}
