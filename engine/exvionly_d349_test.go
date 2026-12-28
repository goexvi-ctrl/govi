package engine

import (
	"reflect"
	"strings"
	"testing"
)

// exOnlyCases are the commands nvi refuses on its ex screen (ex/ex.c
// ex_cmd, "Check for ex mode legality"): the E_VIONLY commands and any
// command asked for in a new screen, by nvi's table name; :Vi, as ex's
// :visual has no new-screen form; and :script (ex/ex_script.c). Checked
// against the nvi oracle in batch mode.
var exOnlyCases = []struct{ line, err string }{
	{"bg", "bg: command not available in ex mode"},
	{"bg!", "bg: command not available in ex mode"},
	{"1bg", "bg: command not available in ex mode"},
	{"fg", "fg: command not available in ex mode"},
	{"fg g.txt", "fg: command not available in ex mode"},
	{"Fg", "fg: command not available in ex mode"},
	{"resize +1", "resize: command not available in ex mode"},
	{"res", "resize: command not available in ex mode"},
	{"vr +1", "vresize: command not available in ex mode"},
	{"vsplit", "vsplit: command not available in ex mode"},
	{"vs g.txt", "vsplit: command not available in ex mode"},
	{"1,2vsplit", "vsplit: command not available in ex mode"},
	{"E f.x", "edit: command not available in ex mode"},
	{"Edit f.x", "edit: command not available in ex mode"},
	{"Ex", "ex: command not available in ex mode"},
	{"N", "next: command not available in ex mode"},
	{"Next", "next: command not available in ex mode"},
	{"Prev", "previous: command not available in ex mode"},
	{"Previous", "previous: command not available in ex mode"},
	{"Tag x", "tag: command not available in ex mode"},
	{"Vi", "The Vi command is unknown"},
	{"Visual", "The Visual command is unknown"},
	{"sc", "The script command is only available in vi mode"},
	{"script", "The script command is only available in vi mode"},
	{"scr x", "The script command is only available in vi mode"},
	{"sc!", "The script command is only available in vi mode"},
	{"1sc", "Usage: sc[ript][!] [file]"},
	{"bg|1p", "bg: command not available in ex mode\n" + pendingDiscardedMsg},
	{"g/1/bg", "bg: command not available in ex mode\n" + pendingDiscardedMsg},
	// Print and preserve keep their capital P (nvi ex.c).
	{"P", ""},
	{"Print", ""},
}

// TestExModeViOnlyBatchD349 (D349): in a batch script the vi-only and
// new-screen commands fail before they run, and no screen is made.
func TestExModeViOnlyBatchD349(t *testing.T) {
	for _, c := range exOnlyCases {
		e := numberedEngine(t, 3)
		e.SetBatchMode()
		e.EnterEx()
		e.TakeMessage()
		_, err := e.ExBatchLine(c.line)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.err {
			t.Errorf("%s: error %q, want %q", c.line, got, c.err)
		}
		if len(e.screens) != 1 || e.scr.mode != ModeExText || e.scr.name != e.screens[0].name {
			t.Errorf("%s: %d screens, mode %v", c.line, len(e.screens), e.scr.mode)
		}
	}
	// :script with secure set: nvi's secure check comes first.
	e := numberedEngine(t, 3)
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	if _, err := e.ExBatchLine("set secure"); err != nil {
		t.Fatal(err)
	}
	const want = "The script command is not supported when the secure edit option is set"
	if _, err := e.ExBatchLine("sc"); err == nil || err.Error() != want {
		t.Errorf("secure sc: %v, want %q", err, want)
	}
}

// TestExModeViOnlyInteractiveD349 (D349): the same in Q mode, as an inverse
// error line, and in a -c command, which nvi runs on its ex screen.
func TestExModeViOnlyInteractiveD349(t *testing.T) {
	e := numberedEngine(t, 3)
	e.EnterEx()
	e.TakeMessage()
	for _, c := range exOnlyCases {
		if c.err == "" || strings.Contains(c.err, "\n") {
			continue
		}
		if got, want := e.ExFeed(c.line), []ExLine{{c.err, true}}; !reflect.DeepEqual(got, want) {
			t.Errorf("Q %s: got %+v, want %+v", c.line, got, want)
		}
	}
	if len(e.screens) != 1 || e.scr.mode != ModeExText {
		t.Errorf("Q: %d screens, mode %v", len(e.screens), e.scr.mode)
	}

	// Typed at the Q prompt.
	e = numberedEngine(t, 3)
	drive(e, "Qvs\r")
	if got := strings.Join(e.scr.exTranscript, "|"); !strings.HasSuffix(got, "vsplit: command not available in ex mode") {
		t.Errorf("Q vs: transcript %q", got)
	}
	if len(e.screens) != 1 || e.scr.mode != ModeExText {
		t.Errorf("Q vs: %d screens, mode %v", len(e.screens), e.scr.mode)
	}

	for _, cmd := range []string{"bg", "vs", "E g.txt", "N"} {
		e = numberedEngine(t, 3)
		e.RunStartupCmd(cmd, false)
		name := strings.Fields(cmd)[0]
		full := map[string]string{"vs": "vsplit", "E": "edit", "N": "next"}[name]
		if full == "" {
			full = name
		}
		want := []string{"-c option, 1: " + full + ": command not available in ex mode"}
		if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, want) {
			t.Errorf("-c %s: %q, want %q", cmd, got, want)
		}
		if len(e.screens) != 1 {
			t.Errorf("-c %s: %d screens", cmd, len(e.screens))
		}
	}
}

// TestStartupViOnlyD426 (D426): a startup file runs on nvi's ex screen, so
// the same commands fail there, each by nvi's name for it; :vi there is
// ex's, which takes no file.
func TestStartupViOnlyD426(t *testing.T) {
	cases := []struct{ exinit, want string }{
		{"N", "EXINIT, 1: next: command not available in ex mode"},
		{"Next", "EXINIT, 1: next: command not available in ex mode"},
		{"bg", "EXINIT, 1: bg: command not available in ex mode"},
		{"fg", "EXINIT, 1: fg: command not available in ex mode"},
		{"res +1", "EXINIT, 1: resize: command not available in ex mode"},
		{"vs g.txt", "EXINIT, 1: vsplit: command not available in ex mode"},
		{"E g.txt", "EXINIT, 1: edit: command not available in ex mode"},
		{"sc", "EXINIT, 1: The script command is only available in vi mode"},
		{"Vi", "EXINIT, 1: The Vi command is unknown"},
		{"e f.txt|1bg", "EXINIT, 1: bg: command not available in ex mode"},
		{"e f.txt|vi g.txt", "EXINIT, 1: Usage: [line] vi[sual] [-|.|+|^] [window_size] [flags]"},
		{"e f.txt|set noopen|vi", "EXINIT, 1: The visual command requires that the open option be set"},
	}
	for _, c := range cases {
		t.Run(c.exinit, func(t *testing.T) {
			startupDir(t)
			e := loadWith(t, c.exinit)
			if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, []string{c.want}) {
				t.Fatalf("startup output %q, want %q", out, c.want)
			}
			if len(e.screens) != 1 {
				t.Errorf("%d screens", len(e.screens))
			}
		})
	}
	// With open set, ex's :vi in a startup file changes nothing.
	startupDir(t)
	e := loadWith(t, "e f.txt|vi")
	if out := e.TakeStartupOutput(); len(out) != 0 || e.scr.name != "f.txt" {
		t.Errorf("e f.txt|vi: output %q, file %q", out, e.scr.name)
	}
}

// TestVisualNoOpenD348 (D348): with the open option off, ex's :visual fails
// (ex/ex_visual.c), after its usage check, in a script and at the Q
// prompt, and ex goes on; vi's :visual is :edit and does not look.
func TestVisualNoOpenD348(t *testing.T) {
	const msg = "The visual command requires that the open option be set"
	const usage = "Usage: [line] vi[sual] [-|.|+|^] [window_size] [flags]"
	for _, c := range []struct{ line, err string }{
		{"vi", msg},
		{"1vi", msg},
		{"visual", msg},
		{"vi x", usage},
		{"vi!", usage},
		{"Vi", "The Vi command is unknown"},
	} {
		e := numberedEngine(t, 3)
		e.SetBatchMode()
		e.EnterEx()
		e.TakeMessage()
		if _, err := e.ExBatchLine("set noopen"); err != nil {
			t.Fatal(err)
		}
		_, err := e.ExBatchLine(c.line)
		if err == nil || err.Error() != c.err {
			t.Errorf("batch %s: %v, want %q", c.line, err, c.err)
		}
		if e.batchVisual {
			t.Errorf("batch %s: went on to vi", c.line)
		}
	}

	e := numberedEngine(t, 3)
	e.EnterEx()
	e.TakeMessage()
	e.ExFeed("set noopen")
	for _, line := range []string{"vi", "vis", "visual"} {
		if got, want := e.ExFeed(line), []ExLine{{msg, true}}; !reflect.DeepEqual(got, want) {
			t.Errorf("Q %s: got %+v, want %+v", line, got, want)
		}
		if !e.ExActive() {
			t.Fatalf("Q %s: left ex mode", line)
		}
	}
	e.ExFeed("set open")
	e.ExFeed("vi")
	if e.ExActive() {
		t.Error("Q vi with open: still in ex mode")
	}

	// Typed at the Q prompt.
	e = numberedEngine(t, 3)
	drive(e, "Qset noopen\rvi\r")
	if got := strings.Join(e.scr.exTranscript, "|"); e.scr.mode != ModeExText || !strings.HasSuffix(got, msg) {
		t.Errorf("Q typed vi: mode %v transcript %q", e.scr.mode, got)
	}

	// vi's :visual edits the file again, whatever open is.
	e = numberedEngine(t, 3)
	drive(e, ":set noopen\r:vi\r")
	if e.scr.mode == ModeExText || e.scr.msgKind == MsgError {
		t.Errorf("vi :vi with noopen: mode %v msg %q", e.scr.mode, e.scr.msg)
	}
}
