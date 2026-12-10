//go:build unix

package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// D356: lines and columns during EXINIT, .exrc and -c are the terminal size
// (LINES and COLUMNS here; a real terminal's size in the screen probe), and
// scroll and window derive from lines. -w replaces window.
func TestRun_startupLinesColumnsD356(t *testing.T) {
	dir := startupOutDir(t)
	t.Setenv("LINES", "10")
	t.Setenv("COLUMNS", "60")

	eng := startEngineAs(t, "govi", []string{"-c", "set columns? lines?", "f.txt"})
	out := strings.Join(eng.TakeStartupOutput(), "\n")
	if !strings.Contains(out, "columns=60") || !strings.Contains(out, "lines=10") {
		t.Fatalf("-c output %q", out)
	}

	t.Setenv("EXINIT", "set scroll? window?")
	eng = startEngineAs(t, "govi", []string{"-w", "4", "f.txt"})
	out = strings.Join(eng.TakeStartupOutput(), "\n")
	if !strings.Contains(out, "scroll=4") || !strings.Contains(out, "window=4") {
		t.Fatalf("EXINIT output %q", out)
	}

	unsetEnv(t, "EXINIT")
	exrc := filepath.Join(dir, ".exrc")
	if err := os.WriteFile(exrc, []byte("set columns?\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng = startEngineAs(t, "govi", []string{"f.txt"})
	out = strings.Join(eng.TakeStartupOutput(), "\n")
	if !strings.Contains(out, "columns=60") {
		t.Fatalf(".exrc output %q", out)
	}
}

// stopHost counts :stop / :suspend without sending SIGTSTP.
type stopHost struct {
	stubFrontend
	stops int
}

func (h *stopHost) Suspend() error {
	h.stops++
	return nil
}

// D428: stop and suspend in EXINIT suspend at startup and the editor goes on.
func TestRun_exinitStopD428(t *testing.T) {
	for _, cmd := range []string{"stop", "suspend"} {
		t.Run(cmd, func(t *testing.T) {
			startupOutDir(t)
			t.Setenv("EXINIT", cmd)
			host := &stopHost{}
			code, stdout, stderr := captureRunAs(t, "govi", []string{"f.txt"}, func() {
				newEditorFrontend = func() (editorHost, error) { return host, nil }
				runEditor = func(editorHost) {}
			})
			if code != 0 || host.stops != 1 {
				t.Fatalf("code %d stops %d stdout %q stderr %q", code, host.stops, stdout, stderr)
			}
			if strings.Contains(stdout+stderr, "screen") || strings.Contains(stdout+stderr, "Suspend") {
				t.Fatalf("stdout %q stderr %q", stdout, stderr)
			}
		})
	}
}

// D473: -s on a terminal (scripted false) is silent, not a script. Stdin not
// being a terminal is what adds "script, N:" and exits 1 on the first failure.
func TestRun_exDashSOnTTYD473(t *testing.T) {
	t.Run("global-quit", func(t *testing.T) {
		file := writeFixture(t, "hello\nworld\n")
		code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false,
			"g/h/s/h/j/|w|q\n")
		if code != 0 {
			t.Fatalf("exit %d, want 0 (stderr %q stdout %q)", code, stderr, stdout)
		}
		if strings.Contains(stdout, "script,") {
			t.Fatalf("stdout %q has a script prefix", stdout)
		}
		for _, want := range []string{
			"Global/v command running when the file/screen changed",
			"Ex command failed: pending commands discarded",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout %q, missing %q", stdout, want)
			}
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != "jello\nworld\n" {
			t.Fatalf("file %q %v", got, err)
		}
	})

	t.Run("failure-continues", func(t *testing.T) {
		file := writeFixture(t, "hello\nworld\n")
		code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, false,
			"notacommand\n1s/h/j/\nwq\n")
		if code != 0 {
			t.Fatalf("exit %d, stdout %q", code, stdout)
		}
		if strings.Contains(stdout, "script,") || !strings.Contains(stdout, "The notacommand command is unknown") {
			t.Fatalf("stdout %q", stdout)
		}
		if got, _ := os.ReadFile(file); string(got) != "jello\nworld\n" {
			t.Fatalf("file %q", got)
		}
	})

	t.Run("quit-skips-rest", func(t *testing.T) {
		file := writeFixture(t, "hello\nworld\n")
		code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, false, "g/h/q\n1p\n")
		if code != 0 {
			t.Fatalf("exit %d, stdout %q", code, stdout)
		}
		if strings.Contains(stdout, "hello") || strings.Contains(stdout, "script,") {
			t.Fatalf("stdout %q", stdout)
		}
	})

	t.Run("prompt-off", func(t *testing.T) {
		file := writeFixture(t, "hello\n")
		code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, false, "set prompt?\nq\n")
		if code != 0 || !strings.Contains(stdout, "noprompt") || strings.Contains(stdout, "script,") {
			t.Fatalf("exit %d stdout %q", code, stdout)
		}
	})

	t.Run("bang-no-prefix", func(t *testing.T) {
		file := writeFixture(t, "hello\n")
		code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, false, "!false\n1p\nq\n")
		if code != 0 || strings.Contains(stdout, "script,") || !strings.Contains(stdout, "false: exited with status 1") || !strings.Contains(stdout, "hello") {
			t.Fatalf("exit %d stdout %q", code, stdout)
		}
	})

	t.Run("visual-still-fails", func(t *testing.T) {
		file := writeFixture(t, "hello\n")
		code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, "vi\n")
		if code != 1 || !strings.Contains(stderr, "must be a terminal") || strings.Contains(stderr, "script,") {
			t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
		}
	})

	t.Run("read-error", func(t *testing.T) {
		file := writeFixture(t, "a\n")
		in := &errReader{"1p\n", &fs.PathError{Op: "read", Path: "/dev/stdin", Err: syscall.EIO}}
		var stdout, stderr bytes.Buffer
		code := runIO("goex", []string{"-s", file}, false, in, &stdout, &stderr)
		if code != 1 || stdout.String() != "a\nError: input: Input/output error\n" {
			t.Fatalf("exit %d stdout %q", code, stdout.String())
		}
	})

	t.Run("exinit-skipped", func(t *testing.T) {
		t.Setenv("EXINIT", "s/h/j/")
		t.Setenv("HOME", t.TempDir())
		file := writeFixture(t, "hello\nworld\n")
		code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, "1p\nwq\n")
		if code != 0 || stdout != "hello\n" {
			t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
		}
		if got, _ := os.ReadFile(file); string(got) != "hello\nworld\n" {
			t.Fatalf("file %q", got)
		}
	})
}
