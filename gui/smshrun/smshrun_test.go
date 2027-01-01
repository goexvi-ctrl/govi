package smshrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

func TestRunEcho(t *testing.T) {
	r := New()
	out, errOut, status, err := r.Run("echo hello world", "", "", 80, 24, never)
	if err != nil {
		t.Fatal(err)
	}
	if out != "hello world\n" || errOut != "" || status != 0 {
		t.Fatalf("echo: out=%q err=%q status=%d", out, errOut, status)
	}
}

// A pipeline of text builtins runs entirely in-process.
func TestRunPipeline(t *testing.T) {
	r := New()
	out, _, status, err := r.Run("printf 'b\\na\\nb\\n' | sort | uniq", "", "", 80, 24, never)
	if err != nil {
		t.Fatal(err)
	}
	if out != "a\nb\n" || status != 0 {
		t.Fatalf("pipeline: out=%q status=%d", out, status)
	}
}

// stdin is delivered to the command, so a range filter (:range!cmd) works.
func TestRunFilterStdin(t *testing.T) {
	r := New()
	out, _, _, err := r.Run("sort", "three\none\ntwo\n", "", 80, 24, never)
	if err != nil {
		t.Fatal(err)
	}
	if out != "one\nthree\ntwo\n" {
		t.Fatalf("sort filter: out=%q", out)
	}
}

// "!}cfmt": the comment paragraph arrives on cfmt's stdin, comes back
// filled to 80 columns, and the code after it is untouched.
func TestRunCfmtFilter(t *testing.T) {
	r := New()
	in := "// one two three four five six seven eight nine ten eleven twelve thirteen fourteen\n// fifteen\nx := 1\n"
	out, errOut, status, err := r.Run("cfmt", in, "", 80, 24, never)
	if err != nil || status != 0 || errOut != "" {
		t.Fatalf("cfmt: status %d err %v stderr %q", status, err, errOut)
	}
	want := "// one two three four five six seven eight nine ten eleven twelve thirteen\n// fourteen fifteen\nx := 1\n"
	if out != want {
		t.Fatalf("cfmt filter:\n got %q\nwant %q", out, want)
	}
}

// "!}fmt": the paragraph comes back filled, two spaces after a sentence.
func TestRunFmtFilter(t *testing.T) {
	r := New()
	out, errOut, status, err := r.Run("fmt", "One line.\nAnother\nline.\n", "", 80, 24, never)
	if err != nil || status != 0 || errOut != "" || out != "One line.  Another line.\n" {
		t.Fatalf("fmt filter: out=%q err=%v stderr=%q status=%d", out, err, errOut, status)
	}
}

// "!Gsh": the buffer script arrives on sh's stdin and its output replaces it.
func TestShBuiltinRunsStdinScript(t *testing.T) {
	r := New()
	script := "for w in one two three; do echo \"[$w]\"; done\n"
	out, _, status, err := r.Run("sh", script, "", 80, 24, never)
	if err != nil {
		t.Fatal(err)
	}
	if out != "[one]\n[two]\n[three]\n" || status != 0 {
		t.Fatalf("!Gsh: out=%q status=%d", out, status)
	}
}

func TestShBuiltinDashC(t *testing.T) {
	r := New()
	out, _, _, err := r.Run("sh -c 'echo $((6*7))'", "", "", 80, 24, never)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "42" {
		t.Fatalf("sh -c arithmetic: out=%q", out)
	}
}

// cwd is honored: a relative path resolves against the directory the engine
// passes, and it is restored afterward.
func TestRunHonorsCwd(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("inside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Getwd()

	r := New()
	out, _, status, err := r.Run("cat note.txt", "", dir, 80, 24, never)
	if err != nil {
		t.Fatal(err)
	}
	if out != "inside\n" || status != 0 {
		t.Fatalf("cat in cwd: out=%q status=%d", out, status)
	}
	if after, _ := os.Getwd(); after != before {
		t.Fatalf("cwd not restored: before=%q after=%q", before, after)
	}
}

// A command that exits nonzero reports the status without a Go error.
func TestRunNonzeroStatus(t *testing.T) {
	r := New()
	_, _, status, err := r.Run("false", "", "", 80, 24, never)
	if err != nil {
		t.Fatal(err)
	}
	if status == 0 {
		t.Fatal("false should exit nonzero")
	}
}

// A command line has an EXIT trap, as one run by /bin/sh does.
func TestRunExitTrap(t *testing.T) {
	out, errOut, status, _ := New().Run("trap 'echo bye' EXIT; echo hi; exit 3", "", "", 80, 24, never)
	if out != "hi\nbye\n" || errOut != "" || status != 3 {
		t.Fatalf("trap: out=%q stderr=%q status=%d", out, errOut, status)
	}
}

// "!Gsh" passes on the size of the screen, which Run exports.
func TestShBuiltinEnvironment(t *testing.T) {
	out, _, _, _ := New().Run("sh", "echo $COLUMNS $LINES\n", "", 100, 30, never)
	if out != "100 30\n" {
		t.Fatalf("sh: out=%q", out)
	}
}

// A script runs by its name, from ~/bin or the directory of the tab.
func TestRunScript(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	os.MkdirAll(filepath.Join(home, "bin"), 0o777)
	os.WriteFile(filepath.Join(home, "bin", "up.sh"), []byte("#!/bin/sh\ntr a-z A-Z\n"), 0o666)
	os.WriteFile(filepath.Join(dir, "here"), []byte("#!/bin/sh\necho here $1\n"), 0o666)
	out, errOut, status, _ := New().Run("up; here x", "text\n", dir, 80, 24, never)
	if out != "TEXT\nhere x\n" || errOut != "" || status != 0 {
		t.Errorf("Run: %q %q %d", out, errOut, status)
	}
	s := OpenSession(dir, 80, 24, time.Minute)
	defer s.Close()
	s.Feed("here y", time.Minute)
	if got := s.Output(); got != "here y\n" {
		t.Errorf("session: %q", got)
	}
}

// The home that the host has set takes the place of $HOME, which stays.
func TestHome(t *testing.T) {
	env, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", env)
	defer func(was string) { Home = was }(Home)
	Home = home
	os.WriteFile(filepath.Join(env, ".smshrc"), []byte("rc=env\n"), 0o666)
	os.WriteFile(filepath.Join(home, ".smshrc"), []byte("rc=home\n"), 0o666)
	const cmd = "echo $rc $HOME ~ $PATH; cd; pwd"
	want := "home " + home + " " + home + " " + home + "/bin:.\n"
	want += home + "\n"
	if out, errOut, _, _ := New().Run(cmd, "", env, 80, 24, never); out != want {
		t.Errorf("Run: %q %q, want %q", out, errOut, want)
	}
	s := OpenSession(env, 80, 24, time.Minute)
	defer s.Close()
	s.Feed(cmd, time.Minute)
	if got := s.Output(); got != want {
		t.Errorf("session: %q, want %q", got, want)
	}
	if got := os.Getenv("HOME"); got != env {
		t.Errorf("$HOME is %q", got)
	}

	// .smshrc can move it, to a directory with a .smshrc of its own.
	moved := t.TempDir()
	os.WriteFile(filepath.Join(moved, ".smshrc"), []byte("rc=moved\n"), 0o666)
	os.WriteFile(filepath.Join(home, ".smshrc"), []byte("HOME="+moved+"; . ~/.smshrc\n"), 0o666)
	out, errOut, _, _ := New().Run("echo $rc ~ $APP_HOME", "", "", 80, 24, never)
	if want := "moved " + moved + " " + env + "\n"; out != want {
		t.Errorf("moved: %q %q, want %q", out, errOut, want)
	}
}

// ~/.smshrc is read for each command, and does not touch the text of a filter.
func TestStartupFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	rc := filepath.Join(home, ".smshrc")
	os.WriteFile(rc, []byte("echo loud; nope; read x; up() { tr a-z A-Z; }\nPS1='> '\n"), 0o666)
	out, errOut, status, _ := New().Run("up", "text\n", "", 80, 24, never)
	if out != "TEXT\n" || errOut != "" || status != 0 {
		t.Errorf("Run: %q %q %d", out, errOut, status)
	}
	s := OpenSession("", 80, 24, time.Minute)
	if got := wait(t, s); !strings.HasPrefix(got, "loud\n") || !strings.Contains(got, "nope: command not found") {
		t.Errorf("session: %q", got)
	}
	if s.Prompt() != "> " {
		t.Errorf("prompt %q", s.Prompt())
	}
	s.Feed("echo x | up", time.Minute)
	if got := wait(t, s); got != "X\n" {
		t.Errorf("session: %q", got)
	}
	s.Close()

	// One that does not end can be stopped, and then nothing runs.
	os.WriteFile(rc, []byte("while :; do :; done\n"), 0o666)
	out, _, status, _ = New().Run("echo no", "", "", 80, 24, func() bool { return true })
	if out != "" || status != 130 {
		t.Errorf("Run: %q %d", out, status)
	}
	s = OpenSession("", 80, 24, 20*time.Millisecond)
	defer s.Close()
	if !s.Running() || s.Prompt() != "" {
		t.Errorf("session: not running, prompt %q", s.Prompt())
	}
	s.Interrupt()
	wait(t, s)
	s.Feed("echo ok", time.Minute)
	if got := wait(t, s); got != "ok\n" {
		t.Errorf("session: %q", got)
	}
}

// There is no more, and the manual of smsh says how a .smshrc can use it anyway.
func TestNoMore(t *testing.T) {
	NoMore()
	home := t.TempDir()
	defer func(was string) { Home = was }(Home)
	Home = home
	out, errOut, status, _ := New().Run("echo x | more", "", home, 80, 24, never)
	if out != "" || !strings.HasPrefix(errOut, "sh: more: command not found") || status != 127 {
		t.Errorf("more: %q %q %d", out, errOut, status)
	}
	rc := "command -v more >/dev/null || alias more=cat\nshow() { echo \"$@\" | more; }\n"
	os.WriteFile(filepath.Join(home, ".smshrc"), []byte(rc), 0o666)
	out, errOut, status, _ = New().Run("show a b; echo c | more", "", home, 80, 24, never)
	if out != "a b\nc\n" || errOut != "" || status != 0 {
		t.Errorf("with the alias: %q %q %d", out, errOut, status)
	}
}

// ls marks files that are not downloaded, but only on what the shell knows as
// its screen.
func TestSessionScreen(t *testing.T) {
	s, other := &Session{}, &Session{}
	view := screen{s, 24, 80}
	var _ shell.CloudSigner = view
	if !view.Is(output{s}) {
		t.Error("the output of the session is not its screen")
	}
	if view.Is(output{other}) || view.Is(&strings.Builder{}) || view.Is(nil) {
		t.Error("something else is its screen")
	}
}
