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

	"govi/engine"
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

// D473 / D485: -s on a terminal (scripted false) is silent, on the real ex
// screen, not a headless script. Stdin not being a terminal is what adds
// "script, N:" and exits 1 on the first failure. :vi enters vi, and a/i/c
// still autoindent (nvi clears TXT_AUTOINDENT only when G_SCRIPTED).
func TestRun_exDashSOnTTYD473(t *testing.T) {
	silent := func(t *testing.T, body string) (*engine.Engine, string) {
		t.Helper()
		t.Setenv("HOME", t.TempDir())
		unsetEnv(t, "EXINIT")
		unsetEnv(t, "NEXINIT")
		file := writeFixture(t, body)
		eng := startEngineAs(t, "goex", []string{"-N", "-s", file})
		return eng, file
	}

	t.Run("silent-not-script", func(t *testing.T) {
		eng, _ := silent(t, "hello\nworld\n")
		if !eng.ExActive() || eng.Scripted() || !eng.SilentSession() {
			t.Fatalf("ex %v scripted %v silent %v", eng.ExActive(), eng.Scripted(), eng.SilentSession())
		}
		for _, q := range []string{"prompt", "autoprint", "verbose", "warn"} {
			out := strings.Join(eng.ExFeedLine("set "+q+"?"), " ")
			if !strings.Contains(out, "no"+q) || strings.Contains(out, "script,") {
				t.Errorf("set %s?: %q", q, out)
			}
		}
	})

	t.Run("vi-enters-visual", func(t *testing.T) {
		eng, _ := silent(t, "hello\n")
		eng.ExFeedLine("vi")
		if eng.ExActive() {
			t.Fatal(":vi stayed in ex mode")
		}
	})

	t.Run("autoindent-stays", func(t *testing.T) {
		eng, _ := silent(t, "alpha\n\tindented\n")
		eng.ExFeedLine("set ai")
		eng.ExFeedLine("2a")
		if p := eng.ExPrompt(); p != "\t" {
			t.Fatalf("prompt %q, want a tab", p)
		}
	})

	t.Run("failure-continues", func(t *testing.T) {
		eng, file := silent(t, "hello\nworld\n")
		out := eng.ExFeed("notacommand")
		text := ""
		for _, l := range out {
			text += l.Text + "\n"
		}
		if eng.ScriptFailed() || strings.Contains(text, "script,") || !strings.Contains(text, "The notacommand command is unknown") {
			t.Fatalf("failed %v out %+v", eng.ScriptFailed(), out)
		}
		eng.ExFeedLine("1s/h/j/")
		eng.ExFeedLine("w")
		if got, _ := os.ReadFile(file); string(got) != "jello\nworld\n" {
			t.Fatalf("file %q", got)
		}
	})

	t.Run("global-quit", func(t *testing.T) {
		eng, file := silent(t, "hello\nworld\n")
		out := eng.ExFeed("g/h/s/h/j/|w|q")
		text := ""
		for _, l := range out {
			text += l.Text + "\n"
		}
		if strings.Contains(text, "script,") {
			t.Fatalf("out %q", text)
		}
		for _, want := range []string{
			"Global/v command running when the file/screen changed",
			"Ex command failed: pending commands discarded",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("out %q, missing %q", text, want)
			}
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != "jello\nworld\n" {
			t.Fatalf("file %q %v", got, err)
		}
	})

	t.Run("quit-skips-rest", func(t *testing.T) {
		eng, _ := silent(t, "hello\nworld\n")
		out := eng.ExFeed("g/h/q")
		if !eng.ShouldQuit() {
			t.Fatal("g/h/q did not quit")
		}
		for _, l := range out {
			if strings.Contains(l.Text, "hello") || strings.Contains(l.Text, "script,") {
				t.Fatalf("out %+v", out)
			}
		}
	})

	t.Run("bang-no-prefix", func(t *testing.T) {
		eng, _ := silent(t, "hello\n")
		out := eng.ExFeed("!false")
		text := ""
		for _, l := range out {
			text += l.Text + "\n"
		}
		if eng.ScriptFailed() || strings.Contains(text, "script,") || !strings.Contains(text, "false: exited with status 1") {
			t.Fatalf("failed %v out %q", eng.ScriptFailed(), text)
		}
		printed := strings.Join(eng.ExFeedLine("1p"), "\n")
		if printed != "hello" {
			t.Fatalf("1p %q", printed)
		}
	})

	t.Run("exinit-skipped", func(t *testing.T) {
		t.Setenv("EXINIT", "s/h/j/")
		t.Setenv("HOME", t.TempDir())
		unsetEnv(t, "NEXINIT")
		file := writeFixture(t, "hello\nworld\n")
		eng := startEngineAs(t, "goex", []string{"-N", "-s", file})
		if got := strings.Join(eng.ExFeedLine("1p"), "\n"); got != "hello" {
			t.Fatalf("1p %q", got)
		}
		if got, _ := os.ReadFile(file); string(got) != "hello\nworld\n" {
			t.Fatalf("file %q", got)
		}
	})

	// A read error is a batch-host concern. -s with stdin not a terminal
	// still uses that host (scripted true).
	t.Run("read-error", func(t *testing.T) {
		file := writeFixture(t, "a\n")
		in := &errReader{"1p\n", &fs.PathError{Op: "read", Path: "/dev/stdin", Err: syscall.EIO}}
		var stdout, stderr bytes.Buffer
		code := runIO("goex", []string{"-s", file}, true, in, &stdout, &stderr)
		if code != 1 || stdout.String() != "a\nError: input: Input/output error\n" {
			t.Fatalf("exit %d stdout %q stderr %q", code, stdout.String(), stderr.String())
		}
	})
}

// D485: vi with stdin not a terminal is not silent. A later Q reads a script.
func TestRun_viScriptedStdinD485(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	unsetEnv(t, "EXINIT")
	unsetEnv(t, "NEXINIT")
	file := writeFixture(t, "one\ntwo\n")
	var eng *engine.Engine
	var stdout, stderr bytes.Buffer
	code := 0
	func() {
		t.Setenv("TMPDIR", t.TempDir())
		oldNew := newEditorFrontend
		oldRun := runEditor
		defer func() {
			newEditorFrontend = oldNew
			runEditor = oldRun
		}()
		useStubFrontend()
		runEditor = func(fe editorHost) {
			if s, ok := fe.(*stubFrontend); ok {
				eng = s.eng
			}
		}
		code = runIO("govi", []string{"-N", file}, true, strings.NewReader(""), &stdout, &stderr)
	}()
	if code != 0 || eng == nil {
		t.Fatalf("code %d stderr %q eng %v", code, stderr.String(), eng)
	}
	if eng.ExActive() || !eng.Scripted() || eng.SilentSession() {
		t.Fatalf("ex %v scripted %v silent %v", eng.ExActive(), eng.Scripted(), eng.SilentSession())
	}
	if eng.ExPrompt() != ":" {
		t.Fatalf("prompt %q", eng.ExPrompt())
	}
	eng.EnterEx()
	eng.SetScriptLine(2)
	lines, err := eng.ExFeedResult("nosuch")
	if err == nil || !eng.Scripted() {
		t.Fatalf("err %v", err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0].Text, "script, 2:") {
		t.Fatalf("lines %+v", lines)
	}
}
