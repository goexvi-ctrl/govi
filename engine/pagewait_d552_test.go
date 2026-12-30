package engine

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// sixty is 60 lines "line 1" .. "line 60".
func sixty() string {
	var b strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// changedLines counts the lines that begin with a capital L.
func changedLines(e *Engine) int {
	n := 0
	for i := int64(1); i <= e.scr.lineCount(); i++ {
		if strings.HasPrefix(bufLine(e, i), "L") {
			n++
		}
	}
	return n
}

// D552: a command whose output fills the screen waits there, and q or ^C
// ends it with only what it had done by then. The numbers are nvi's, on a
// screen of 24 rows.
func TestPageWaitStopsCommand(t *testing.T) {
	for _, c := range []struct {
		keys           string
		lines, changed int
		cursor         int64
		msg            string
		bells          int
	}{
		{":g/line/s/l/L/p\rq", 60, 24, 24, "Interrupted; 24 lines changed", 1},
		{":g/line/s/l/L/p\r\x03", 60, 24, 24, "Interrupted; 24 lines changed", 1},
		{":g/line/s/l/L/p\r q", 60, 47, 47, "Interrupted; 47 lines changed", 1},
		{":g/line/s/l/L/p\r   ", 60, 60, 60, "60 lines changed", 0},
		{":g/line/s/l/L/p\rqu", 60, 0, 1, "24 lines changed", 1},
		{":g/line/p|d\rq", 37, 0, 1, "Interrupted; 23 lines deleted", 1},
		{":%p|1,30d\rq", 60, 0, 60, "Interrupted", 1},
		{":%p|1,30d\r   ", 30, 0, 1, "30 lines deleted", 0},
		{":%s/l/L/p\rq", 60, 24, 24, "Interrupted; 24 lines changed", 0},
		{":g/line/p|s/l/L/\r\x03", 60, 23, 24, "Interrupted; 23 lines changed", 1},
		{":g/line/p\rq", 60, 0, 24, "Interrupted", 1},
		{":%p\rq", 60, 0, 60, "Interrupted", 0},
		{":set all\rq", 60, 0, 1, "Interrupted", 0},
		// The next command starts afresh.
		{":%p\rq:1,30s/l/L/\r", 60, 30, 30, "30 lines changed", 0},
	} {
		e, fe, _ := newTestEngine(t, sixty())
		e.Resize(23, 80)
		driveCtl(e, c.keys)
		if e.Paused() {
			t.Errorf("%q: still waiting", c.keys)
			continue
		}
		if n := int(e.scr.lineCount()); n != c.lines {
			t.Errorf("%q: %d lines, want %d", c.keys, n, c.lines)
		}
		if n := changedLines(e); n != c.changed {
			t.Errorf("%q: %d lines changed, want %d", c.keys, n, c.changed)
		}
		if l := e.scr.cursor.Line; l != c.cursor {
			t.Errorf("%q: cursor on line %d, want %d", c.keys, l, c.cursor)
		}
		if e.scr.msg != c.msg {
			t.Errorf("%q: message %q, want %q", c.keys, e.scr.msg, c.msg)
		}
		if fe.bells != c.bells {
			t.Errorf("%q: %d bells, want %d", c.keys, fe.bells, c.bells)
		}
	}
}

// At the prompt the command has done only what the screen shows, and each
// key lets it go on for a screenful.
func TestPageWaitGoesOn(t *testing.T) {
	e, _, _ := newTestEngine(t, sixty())
	e.Resize(23, 80)
	drive(e, ":g/line/s/l/L/p\r")
	for _, want := range []int{24, 47} {
		if !e.Paused() || changedLines(e) != want {
			t.Fatalf("paused %v with %d lines changed, want %d", e.Paused(), changedLines(e), want)
		}
		lines, _, prompt := page(e)
		if len(lines) != 23 || lines[22] != fmt.Sprintf("Line %d", want-1) || prompt != promptMorePages {
			t.Fatalf("page %q %q", lines, prompt)
		}
		drive(e, " ")
	}
	if _, _, prompt := page(e); e.Paused() || prompt != promptLastPage {
		t.Fatalf("paused %v at %q, want the last prompt", e.Paused(), prompt)
	}
}

// A key queued behind the command answers the prompt (nvi vs_wait reads its
// input queue): the rest of a map, and of an @ buffer.
func TestPageWaitQueuedKeys(t *testing.T) {
	for _, c := range []struct {
		rhs    string
		cursor int64
		msg    string
	}{
		{":%p\rq", 60, "Interrupted"},
		{":1,30p\rjj", 30, ""}, // the page, then the last prompt
		{":1,30p\rjjj", 31, ""},
		{":g/line/p\rqj", 24, "Interrupted"},
		{":g/line/s/l/L/p\rqx", 24, "Interrupted; 24 lines changed"},
		{":1,3p\r:2p\rjj", 3, ""},
	} {
		e, _, _ := newTestEngine(t, sixty())
		e.Resize(23, 80)
		e.scr.maps.command["X"] = c.rhs
		drive(e, "X")
		if a := e.scr.marea; e.Paused() || a != nil {
			t.Errorf("%q: a prompt is still up", c.rhs)
		}
		if l := e.scr.cursor.Line; l != c.cursor || e.scr.msg != c.msg {
			t.Errorf("%q: line %d %q, want %d %q", c.rhs, l, e.scr.msg, c.cursor, c.msg)
		}
	}
}

// An interrupt the host reports on its own, with no key, ends the command at
// the next key; a resize or a timeout does not wake it.
func TestPageWaitOtherEvents(t *testing.T) {
	e, _, _ := newTestEngine(t, sixty())
	e.Resize(23, 80)
	drive(e, ":g/line/s/l/L/p\r")
	e.Input(TimeoutEvent{})
	e.Input(ResizeEvent{Rows: 11, Cols: 60})
	if !e.Paused() || changedLines(e) != 24 {
		t.Fatalf("paused %v, %d changed", e.Paused(), changedLines(e))
	}
	drive(e, " ")
	if n := changedLines(e); !e.Paused() || n >= 47 {
		t.Fatalf("after the resize: paused %v, %d changed", e.Paused(), n)
	}
	if lines, _, _ := page(e); len(lines) != 11 {
		t.Fatalf("a page of %d lines on 12 rows", len(lines))
	}
	n := changedLines(e)
	e.Interrupt()
	drive(e, " ")
	if e.Paused() || changedLines(e) != n {
		t.Fatalf("after the interrupt: paused %v, %d changed, want %d", e.Paused(), changedLines(e), n)
	}
}

// The host's own calls end the command first, as q does; the ones that only
// move the view or the cursor wait for it.
func TestPageWaitHostCalls(t *testing.T) {
	e, _, path := newTestEngine(t, sixty())
	e.Resize(23, 80)
	drive(e, ":g/line/s/l/L/p\r")
	cur := e.scr.cursor
	e.MoveCursorTo(3, 0)
	e.ScrollLines(5)
	if !e.Paused() || e.scr.cursor != cur {
		t.Fatal("a click moved the cursor of a command in progress")
	}
	if err := e.Save(""); err != nil {
		t.Fatal(err)
	}
	if e.Paused() {
		t.Fatal("still waiting after Save")
	}
	b, _ := os.ReadFile(path)
	if n := strings.Count(string(b), "Line"); n != 24 {
		t.Fatalf("saved with %d lines changed, want 24", n)
	}
	drive(e, "u")
	if n := changedLines(e); n != 0 {
		t.Fatalf("one u left %d lines changed", n)
	}
}

// Closing the engine ends the goroutine of a command that waits.
func TestPageWaitClose(t *testing.T) {
	before := runtime.NumGoroutine()
	e, _, _ := newTestEngine(t, sixty())
	e.Resize(23, 80)
	drive(e, ":g/line/p\r")
	if !e.Paused() {
		t.Fatal("not waiting")
	}
	e.Close()
	for i := 0; runtime.NumGoroutine() > before; i++ {
		if i > 100 {
			t.Fatalf("%d goroutines, %d before", runtime.NumGoroutine(), before)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type panicFrontend struct{ captureFrontend }

func (f *panicFrontend) Bell() { panic("no bell") }

// A panic in the command comes out of Input, where the host's own handling
// of one is.
func TestPageWaitPanic(t *testing.T) {
	e := New(&panicFrontend{}, Options{})
	e.Resize(10, 40)
	defer func() {
		if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), "no bell") {
			t.Fatalf("recovered %v", r)
		}
		if e.run != nil {
			t.Fatal("the run is still there")
		}
	}()
	drive(e, "h")
	t.Fatal("no panic")
}

type pollFrontend struct {
	captureFrontend
	polls int
	id    string
	wrong bool
}

// goid is the "goroutine N" of the caller.
func goid() string {
	b := make([]byte, 64)
	return strings.SplitN(string(b[:runtime.Stack(b, false)]), " [", 2)[0]
}

func (f *pollFrontend) PollInterrupt() {
	f.polls++
	f.wrong = f.wrong || goid() != f.id
}

// PollInterrupt is called on the host's own goroutine: the iPad app pumps
// its main run loop there.
func TestPageWaitPollGoroutine(t *testing.T) {
	fe := &pollFrontend{id: goid()}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	drive(e, "ix\x1b")
	for i := 0; i < 3; i++ {
		e.pollCount, e.lastPoll = 1<<20, time.Time{}
		drive(e, ":g/x/s/x/xx/\r")
	}
	if fe.polls == 0 || fe.wrong {
		t.Fatalf("%d polls, on another goroutine: %v", fe.polls, fe.wrong)
	}
}
