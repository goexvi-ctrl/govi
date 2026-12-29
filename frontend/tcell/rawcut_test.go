package tcell

import (
	"io"
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"
)

// cutTty is a terminal whose reads wait for input until Drain.
type cutTty struct {
	in    chan string
	drain chan struct{}
}

func (c *cutTty) Start() error                            { return nil }
func (c *cutTty) Stop() error                             { return nil }
func (c *cutTty) Drain() error                            { close(c.drain); return nil }
func (c *cutTty) NotifyResize(func())                     {}
func (c *cutTty) WindowSize() (ws tc.WindowSize, _ error) { return ws, nil }
func (c *cutTty) Write(p []byte) (int, error)             { return len(p), nil }
func (c *cutTty) Close() error                            { return nil }
func (c *cutTty) Read(p []byte) (int, error) {
	select {
	case s := <-c.in:
		return copy(p, s), nil
	case <-c.drain:
		return 0, io.EOF
	}
}

// Review G-17: a cut lets a read that waits go, gives tcell the cutMark after
// what was read, ends a paste it falls in, and gives nothing more until tcell
// stops reading.
func TestRawTtyCut(t *testing.T) {
	c := &cutTty{in: make(chan string), drain: make(chan struct{})}
	r := &rawTty{tty: c}
	r.once.Do(func() {})
	if err := r.Start(); err != nil {
		t.Fatal(err)
	}
	reads := make(chan string)
	go func() {
		defer close(reads)
		for {
			p := make([]byte, 128)
			n, err := r.Read(p)
			if n <= 0 || err != nil {
				return
			}
			reads <- string(p[:n])
		}
	}()
	c.in <- pasteBegin + "Qab"
	if got := <-reads; got != pasteBegin+"Qab" {
		t.Fatalf("read %q", got)
	}
	if !r.cut() {
		t.Fatal("no cut")
	}
	if got := <-reads; got != pasteEnd {
		t.Fatalf("read %q, want the end of the paste", got)
	}
	if got := <-reads; got != string(cutMark) {
		t.Fatalf("read %q, want the cutMark", got)
	}
	select {
	case got, ok := <-reads:
		t.Fatalf("read %q (%v) after the cut", got, ok)
	case <-time.After(20 * time.Millisecond):
	}
	r.letGo()
	if got, ok := <-reads; ok {
		t.Fatalf("read %q after the drain", got)
	}
}

// tcell may drain the terminal before its reader comes back for the read after
// the cutMark. That read must end too, or leaving the screen never does.
func TestRawTtyDrainBeforeRead(t *testing.T) {
	r := &rawTty{tty: &cutTty{drain: make(chan struct{})}}
	r.once.Do(func() {})
	if err := r.Start(); err != nil {
		t.Fatal(err)
	}
	if !r.cut() {
		t.Fatal("no cut")
	}
	p := make([]byte, 128)
	if n, err := r.Read(p); err != nil || string(p[:n]) != string(cutMark) {
		t.Fatalf("read %q, %v", p[:n], err)
	}
	r.letGo()
	r.letGo()
	done := make(chan error, 1)
	go func() {
		_, err := r.Read(p)
		done <- err
	}()
	select {
	case err := <-done:
		if err != io.EOF {
			t.Fatalf("read after the drain: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the read after the drain never ended")
	}
}

// The keys up to the cutMark are typeahead for ex, however late they come; an
// <escape> just before it, which tcell joins to it, is one of them.
func TestCaptureExTypeaheadToCut(t *testing.T) {
	c := &cutTty{drain: make(chan struct{})}
	f := &Frontend{raw: &rawTty{tty: c}, batch: []tc.Event{keyEv('Q'), keyEv('a')}, batchPos: 1}
	events := make(chan []tc.Event)
	go func() {
		time.Sleep(60 * time.Millisecond)
		events <- []tc.Event{keyEv('b')}
		events <- []tc.Event{tc.NewEventKey(tc.KeyRune, cutMark, tc.ModAlt)}
	}()
	f.captureExTypeahead(events)
	if got := string(f.exAhead); got != "ab\x1b" || f.cutLate {
		t.Fatalf("typeahead %q, late %v", got, f.cutLate)
	}
}
