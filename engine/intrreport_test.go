package engine

import (
	"reflect"
	"strings"
	"testing"
)

// TestPutInterruptD574: a ^C that stops a counted put leaves the cursor where
// it was and reports the lines put so far, only "Interrupted;" in inverse
// video. The key of that ^C does nothing more; another is a plain one.
func TestPutInterruptD574(t *testing.T) {
	e, fe, _ := newTestEngine(t, "ab\ncd\n")
	drive(e, "2yyl")
	e.scr.opts.i["report"] = 1
	drive(e, "50")
	e.Interrupt()
	drive(e, "p")
	for i := 0; i < 2; i++ {
		msg, inv := msgAndInverse(e)
		if msg != "Interrupted; 2 lines added" || !reflect.DeepEqual(inv, []string{"Interrupted;"}) {
			t.Errorf("message %q, inverse %q", msg, inv)
		}
		if fe.bells != 0 || e.scr.cursor != (Pos{Line: 1, Col: 1}) || e.scr.lineCount() != 4 {
			t.Errorf("%d bells, cursor %v, %d lines", fe.bells, e.scr.cursor, e.scr.lineCount())
		}
		if i == 0 {
			ctrl(e, 'c')
		}
	}
	ctrl(e, 'c')
	if e.scr.msg != "Interrupted" || fe.bells != 1 {
		t.Errorf("another ^C: %q, %d bells", e.scr.msg, fe.bells)
	}
}

// TestInterruptedReportD500: the report of an ex text input ended by ^C is
// not in inverse video.
func TestInterruptedReportD500(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\nd\n")
	e.scr.opts.i["report"] = 1
	drive(e, ":1,3c\r")
	ctrl(e, 'c')
	msg, inv := msgAndInverse(e)
	if msg != "Interrupted; 3 lines deleted" || !reflect.DeepEqual(inv, []string{"Interrupted;"}) {
		t.Errorf("message %q, inverse %q", msg, inv)
	}
}

// TestInterruptDiscardD552: a ^C that stops a colon command with more to do
// rings the bell for what was thrown away (nvi ex_cmd), and only then. In ex
// mode there is a message, with the place in a :source'd file.
func TestInterruptDiscardD552(t *testing.T) {
	const discard = "Ex command failed: pending commands discarded"
	for _, c := range []struct {
		cmd   string
		bells int
		ex    []string
	}{
		{"%s/a/b/", 0, []string{"Interrupted"}},
		{"%s/a/b/|set nu", 1, []string{discard, "Interrupted"}},
		{"g/a/s/a/b/", 0, []string{"Interrupted"}},
		{"so s.ex", 1, []string{"s.ex, 1: " + discard, "Interrupted"}},
	} {
		e := sourceEngine(t, strings.Repeat("a\n", 9), "%s/a/b/\nset nu\n")
		fe := e.host.(*captureFrontend)
		drive(e, ":"+c.cmd)
		e.Interrupt()
		drive(e, "\r")
		if e.scr.msg != "Interrupted" || fe.bells != c.bells {
			t.Errorf(":%s: %q, %d bells, want %d", c.cmd, e.scr.msg, fe.bells, c.bells)
		}

		e = sourceEngine(t, strings.Repeat("a\n", 9), "%s/a/b/\nset nu\n")
		drive(e, "Q")
		e.Interrupt()
		if got := e.ExFeedLine(c.cmd); !reflect.DeepEqual(got, c.ex) {
			t.Errorf("ex, %s: %q, want %q", c.cmd, got, c.ex)
		}
		e.ClearInterrupt()
	}
}

// TestInterruptAtLastPromptD552: a ^C at the prompt that ends a colon
// command's output is reported.
func TestInterruptAtLastPromptD552(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	e.scr.opts.i["report"] = 1
	drive(e, ":%p|1,2d\r")
	if e.scr.marea == nil {
		t.Fatal("no output waiting")
	}
	ctrl(e, 'c')
	msg, inv := msgAndInverse(e)
	if msg != "Interrupted; 2 lines deleted" || !reflect.DeepEqual(inv, []string{"Interrupted;"}) {
		t.Errorf("message %q, inverse %q", msg, inv)
	}
}
