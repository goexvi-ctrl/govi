package shell

import (
	"io"
	"strings"
	"testing"
)

// feed runs a line and returns what the shell wrote (stdout+stderr combined).
func feed(r *LineREPL, line string) (out string, ran, exited bool) {
	var buf strings.Builder
	ran, exited = r.Feed(line, NewIO(nil, &buf, &buf))
	return buf.String(), ran, exited
}

func TestLineREPLBasic(t *testing.T) {
	s := New()
	s.Unset("PS1") // New() inherits the environment; use the built-in default
	r := s.LineREPL()
	if r.Prompt() != "ish$ " {
		t.Fatalf("PS1 = %q", r.Prompt())
	}
	out, ran, exited := feed(r, "echo hi")
	if !ran || exited || out != "hi\n" {
		t.Fatalf("echo: out=%q ran=%v exited=%v", out, ran, exited)
	}
}

// State persists across lines: a variable set on one line is visible on the next.
func TestLineREPLPersistsState(t *testing.T) {
	r := New().LineREPL()
	feed(r, "x=42")
	out, _, _ := feed(r, "echo $x")
	if out != "42\n" {
		t.Fatalf("persisted var: out=%q", out)
	}
}

// A multi-line construct is carried over until it completes, with PS2 between.
func TestLineREPLContinuation(t *testing.T) {
	r := New().LineREPL()
	if out, ran, _ := feed(r, "for n in 1 2; do"); ran || out != "" {
		t.Fatalf("open for: ran=%v out=%q", ran, out)
	}
	if !r.Continued() || r.Prompt() != "> " {
		t.Fatalf("expected PS2 while continued; continued=%v prompt=%q", r.Continued(), r.Prompt())
	}
	out, ran, _ := feed(r, "echo $n; done")
	if !ran || out != "1\n2\n" {
		t.Fatalf("closed for: ran=%v out=%q", ran, out)
	}
	if r.Continued() {
		t.Fatal("should no longer be continued")
	}
}

func TestLineREPLExit(t *testing.T) {
	r := New().LineREPL()
	_, _, exited := feed(r, "exit")
	if !exited {
		t.Fatal("exit builtin should report exited")
	}
}

// A failed command does not wedge the driver: the next line still runs.
func TestLineREPLContinuesAfterFailure(t *testing.T) {
	r := New().LineREPL()
	if _, ran, _ := feed(r, "false"); !ran {
		t.Fatal("false should have run")
	}
	out, ran, _ := feed(r, "echo ok")
	if !ran || !strings.Contains(out, "ok") {
		t.Fatalf("driver did not continue: ran=%v out=%q", ran, out)
	}
	_ = io.Discard
}
