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

// TestSilentSessionInfoD485: a silent session at a terminal shows no
// informative message and no change report, in ex or in vi; errors, output
// that was asked for and :f stay (nvi common/msg.c, SC_EX_SILENT).
func TestSilentSessionInfoD485(t *testing.T) {
	const text = "a\nb\nc\nd\ne\nf\ng\nh\n"
	quiet := []string{"display b", "w! new", "w! >>new", "r new", "1,7d", "u", "ve", "ab", "map", "map!",
		"display t", "display s", "tagp", "mk! rc", "cd ."}
	t.Chdir(t.TempDir())

	e, _, _ := newTestEngine(t, text)
	e.SetExSilent()
	e.EnterEx()
	e.TakeMessage()
	for _, c := range quiet {
		if out, _ := e.ExFeedResult(c); len(out) != 0 {
			t.Errorf("ex :%s: %v, want nothing", c, out)
		}
	}
	if out, _ := e.ExFeedResult("!echo hi"); len(out) != 1 || out[0].Text != "hi" {
		t.Errorf("ex :!echo hi: %v, want only hi", out)
	}
	for _, c := range []string{"set report?", "f", "1p", "zzz", "display c"} {
		if out, _ := e.ExFeedResult(c); len(out) != 1 {
			t.Errorf("ex :%s: %v, want one line", c, out)
		}
	}

	e, _, _ = newTestEngine(t, text)
	e.SetExSilent()
	var keys []string
	for _, c := range quiet {
		keys = append(keys, ":"+c+"\r")
	}
	for _, k := range append(keys, "1G7dd") {
		drive(e, k)
		if m := e.scr.msg; m != "" || e.scr.marea != nil {
			t.Errorf("vi %q: message %q, area %v", k, m, e.scr.marea != nil)
		}
	}
	ctrlKey(e, 't')
	if e.scr.msg != "" {
		t.Errorf("^T: message %q", e.scr.msg)
	}
	ctrlKey(e, 'g')
	if e.scr.msg == "" {
		t.Error("^G: no message")
	}
}
