package engine

import (
	"strings"
	"testing"
)

// TestInfoMessageFailures (D321): the tag-stack commands on an empty stack
// and :unmap of a key that is not mapped fail with nvi M_INFO messages. A
// script (nvi SC_EX_SILENT) does not show them but still stops; interactive
// ex shows them. :tagprev on an empty stack reports it and succeeds
// (ex_tag_prev returns 0).
func TestInfoMessageFailures(t *testing.T) {
	cases := []struct {
		line   string
		msg    string // the interactive message
		failed bool
	}{
		{"tagpop", "The tags stack is empty", true},
		{"tagpop!", "The tags stack is empty", true},
		{"tagtop", "The tags stack is empty", true},
		{"tagnext", "The tags stack is empty", true},
		{"tagprev", "The tags stack is empty", false},
		{"unmap x", `"x" isn't currently mapped`, true},
		{"unmap! x", `"x" isn't currently mapped`, true},
	}
	for _, c := range cases {
		t.Run(c.line, func(t *testing.T) {
			e, _, _ := newTestEngine(t, "abc\n")
			e.EnterEx()
			e.TakeMessage()
			out, err := e.ExBatchLine(c.line)
			if len(out) != 0 {
				t.Errorf("batch output %q, want none", out)
			}
			if (err != nil) != c.failed {
				t.Fatalf("batch error %v, want failed=%v", err, c.failed)
			}
			if err != nil && err.Error() != "" {
				t.Errorf("batch error %q, want no message", err)
			}

			e, _, _ = newTestEngine(t, "abc\n")
			e.EnterEx()
			e.TakeMessage()
			if got := strings.Join(e.ExFeedLine(c.line), "|"); got != c.msg {
				t.Errorf("interactive output %q, want %q", got, c.msg)
			}
		})
	}
}

// A failure with a quiet message still discards the rest of the line, and
// that is reported (an M_ERR message in ex).
func TestInfoFailureDiscards(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc\n")
	e.EnterEx()
	e.TakeMessage()
	out, err := e.ExBatchLine("tagpop|p")
	if len(out) != 0 || err == nil || err.Error() != pendingDiscardedMsg {
		t.Fatalf("out %q err %v, want only %q", out, err, pendingDiscardedMsg)
	}
}

// :unmap of a mapped key still removes it.
func TestUnmapMapped(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc\n")
	e.EnterEx()
	e.TakeMessage()
	for _, line := range []string{"map x dd", "map! x y"} {
		if _, err := e.ExBatchLine(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	for _, line := range []string{"unmap x", "unmap! x"} {
		if _, err := e.ExBatchLine(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	if len(e.scr.maps.command) != 0 || len(e.scr.maps.insert) != 0 {
		t.Fatalf("maps left: %v %v", e.scr.maps.command, e.scr.maps.insert)
	}
}
