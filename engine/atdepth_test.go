package engine

import (
	"strings"
	"testing"
)

// TestExecBufferNestingLimit covers D279: a buffer that runs itself used to
// recurse until Go's stack overflowed, killing the editor. It now stops at
// maxAtDepth with an error message, drops the keys the enclosing @ buffers
// still had queued, and leaves the editor usable.
func TestExecBufferNestingLimit(t *testing.T) {
	// "ayy@a on a line "@a": the buffer runs itself.
	e, _, _ := newTestEngine(t, "@a\nabc\n")
	e.Resize(23, 80) // the message fits on the status row
	drive(e, "\"ayy@a")
	if !strings.Contains(e.scr.msg, "nested too deeply") {
		t.Errorf("self-running buffer: msg %q, want the nesting error", e.scr.msg)
	}
	if e.atDepth != 0 || e.atAbort || e.queuedKeys != 0 {
		t.Errorf("state after the limit: depth %d abort %v queued %d",
			e.atDepth, e.atAbort, e.queuedKeys)
	}
	// The keys after the inner @a are dropped at every level, so no x runs.
	viCase(t, "dropped tail", "@ax\nabcdef\n", "\"ay$j0@a", "@ax\nabcdef")
	// The editor still takes commands afterwards.
	drive(e, "jx")
	if got := bufText(e); got != "@a\nbc" {
		t.Errorf("after the limit: got %q", got)
	}

	// Buffers that call one another a few levels deep are unaffected.
	viCase(t, "chain", "@bx\n@cx\nx\nabcdef\n",
		"\"ay$j\"by$j\"cy$j0@a", "@bx\n@cx\nx\ndef")
}
