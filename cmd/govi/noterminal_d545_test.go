//go:build darwin || linux

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"govi/internal/conformance"
)

// runNoTerminal runs govi in a session of its own, which has no controlling
// terminal, with script on a pipe as its standard input.
func runNoTerminal(t *testing.T, script string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	bin, err := conformance.GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}
	cmd := exec.Command(bin, append([]string{"-n", "-N"}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "TMPDIR="+t.TempDir())
	var out, errb bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(script), &out, &errb
	var ee *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &ee) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errb.String()
}

// D545: vi mode with no terminal at all fails with nvi's message.
func TestViWithoutTerminal(t *testing.T) {
	f := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(f, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{f}, {"-v", f}, {"-R", f}, {}} {
		code, out, errs := runNoTerminal(t, "q\n", args...)
		if code != 1 || out != "" || errs != noTerminalMsg+"\n" {
			t.Errorf("govi %q: exit %d, output %q, error %q", args, code, out, errs)
		}
	}
}

// ex takes its commands from a pipe, with a terminal or without one, and an
// empty input, as from "| xargs ex", is an empty script.
func TestExFromPipe(t *testing.T) {
	f := filepath.Join(t.TempDir(), "f")
	for _, c := range []struct {
		script       string
		args         []string
		want, output string
	}{
		{"1p\ns/one/ONE/\nw\nq\n", []string{"-e", "-s"}, "ONE\ntwo\n", "one\n"},
		{"", []string{"-e"}, "one\ntwo\n", ""},
		{"", []string{"-e", "-c", "%s/two/TWO/|x"}, "one\nTWO\n", ""},
	} {
		if err := os.WriteFile(f, []byte("one\ntwo\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		code, out, errs := runNoTerminal(t, c.script, append(c.args, f)...)
		if b, _ := os.ReadFile(f); code != 0 || out != c.output || errs != "" || string(b) != c.want {
			t.Errorf("%q | govi %q: exit %d, output %q, error %q, file %q", c.script, c.args, code, out, errs, b)
		}
	}
}

// At a terminal vi mode works with standard input or output redirected, as
// from "| xargs vi"; nvi refuses.
func TestPtyViRedirected(t *testing.T) {
	bin, err := conformance.GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}
	for _, redir := range []string{"</dev/null", ">/dev/null"} {
		f := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(f, []byte("one\ntwo\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s := startPtyCmd(t, exec.Command("/bin/sh", "-c", `exec "$0" -n -N "$1" `+redir, bin, f))
		s.waitOutput(func(o string) bool { return strings.Contains(o, "one") || strings.Contains(o, "two") })
		s.send("1Gx:wq\r")
		s.waitExit()
		if b, _ := os.ReadFile(f); string(b) != "ne\ntwo\n" {
			t.Errorf("vi %s: file %q", redir, b)
		}
	}
}
