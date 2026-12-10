package engine

import (
	"strings"
	"testing"
)

// D485: -s at a terminal is SC_EX_SILENT only. :vi enters vi, and a/i/c
// still autoindent. G_SCRIPTED (stdin not a terminal) is separate: the
// error names the script line and autoindent is off.
func TestExSilentNotScriptedD485(t *testing.T) {
	const ff = "alpha beta gamma\n\tindented line\n  two spaces\nlast\n"
	e, _, _ := newTestEngine(t, ff)
	e.SetExSilent()
	e.EnterEx()
	e.TakeMessage()
	if e.Scripted() || !e.SilentSession() {
		t.Fatalf("scripted %v silent %v", e.Scripted(), e.SilentSession())
	}
	for _, name := range []string{"autoprint", "prompt", "verbose", "warn"} {
		if e.scr.opts.Bool(name) {
			t.Errorf("%s still on", name)
		}
	}
	if p := e.ExPrompt(); p != "" {
		t.Errorf("prompt %q, want none", p)
	}
	e.ExFeedLine("set ai")
	e.ExFeedLine("2a")
	if p := e.ExPrompt(); p != "\t" {
		t.Fatalf("silent autoindent prompt %q, want a tab", p)
	}
	e.ExFeedLine(".")
	e.ExFeedLine("vi")
	if e.ExActive() {
		t.Fatal("vi did not leave ex mode")
	}

	e, _, _ = newTestEngine(t, ff)
	e.SetScripted()
	e.EnterEx()
	e.TakeMessage()
	if e.SilentSession() || !e.scr.opts.Bool("autoprint") || !e.scr.opts.Bool("prompt") {
		t.Fatal("a script is not silent: autoprint and prompt stay")
	}
	e.ExFeedLine("set ai")
	e.ExFeedLine("2a")
	if p := e.ExPrompt(); p != "" {
		t.Fatalf("scripted autoindent prompt %q, want none", p)
	}
	e.ExFeedLine(".")

	e.SetScriptLine(3)
	lines, err := e.ExFeedResult("nosuch")
	if err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("nosuch: err %v", err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0].Text, "script, 3:") || lines[0].Inverse != true {
		t.Fatalf("nosuch lines %+v", lines)
	}
}
