package tcell

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// pasteTty is a terminal whose reads give reads in turn, each after waiting
// for delay.
type pasteTty struct {
	reads []pasteRead
}

type pasteRead struct {
	s     string
	delay time.Duration
}

func (p *pasteTty) Start() error                       { return nil }
func (p *pasteTty) Stop() error                        { return nil }
func (p *pasteTty) Drain() error                       { return nil }
func (p *pasteTty) NotifyResize(func())                {}
func (p *pasteTty) WindowSize() (tc.WindowSize, error) { return tc.WindowSize{}, nil }
func (p *pasteTty) Write(b []byte) (int, error)        { return len(b), nil }
func (p *pasteTty) Close() error                       { return nil }
func (p *pasteTty) Read(b []byte) (int, error) {
	if len(p.reads) == 0 {
		return 0, errors.New("end")
	}
	r := &p.reads[0]
	time.Sleep(r.delay)
	r.delay = 0
	n := copy(b, r.s)
	if r.s = r.s[n:]; r.s == "" {
		p.reads = p.reads[1:]
	}
	return n, nil
}

// typeTty runs the bytes of reads through the paste filter, tcell's own
// decoder and the frontend's event handling.
func typeTty(t *testing.T, fe *Frontend, reads ...pasteRead) {
	t.Helper()
	raw := &rawTty{tty: &pasteTty{reads: reads}}
	raw.once.Do(func() {})
	raw.rec.lastV = -1
	fe.quote = &quoteTracker{rec: &raw.rec}
	evs := make(chan tc.Event, 1<<16)
	ip := tc.NewInputProcessor(evs)
	esc := false // the input ends with a lone <escape>
	for {
		buf := make([]byte, 128)
		n, err := raw.Read(buf)
		if err != nil {
			break
		}
		ip.ScanUTF8(buf[:n])
		esc = n > 0 && buf[n-1] == '\x1b'
	}
	// The decoder gives out a lone <escape> from a timer, which runs late on a
	// busy machine: wait for it, and leave evs open.
	var got []tc.Event
	for start := time.Now(); ; {
		select {
		case ev := <-evs:
			got = append(got, ev)
			continue
		case <-time.After(80 * time.Millisecond):
		}
		if !esc || time.Since(start) > 5*time.Second {
			break
		}
		if n := len(got); n > 0 {
			if k, ok := got[n-1].(*tc.EventKey); ok && k.Key() == tc.KeyEsc {
				break
			}
		}
	}
	last := tc.NewEventMouse(0, 0, 0, 0)
	in := make(chan tc.Event, len(got)+1)
	for _, ev := range append(got, last) {
		in <- ev
	}
	batches := make(chan []tc.Event)
	go fe.forwardInterrupts(in, batches)
	for b := range batches {
		for _, ev := range b {
			if ev == last {
				close(in)
				break
			}
			fe.handleEvent(ev)
		}
	}
}

func pasteBuffer(eng *engine.Engine) string {
	var ls []string
	eng.WithView(func(v engine.View) {
		for i := int64(1); i <= v.LineCount(); i++ {
			ls = append(ls, string(v.Line(i).Text))
		}
	})
	return strings.Join(ls, "\n")
}

func pasted(s string) string { return pasteBegin + s + pasteEnd }

// TestPasteTerminal is D594 in the terminal: a bracketed paste into text
// input is literal, whatever bytes are in it.
func TestPasteTerminal(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"autoindent", "o" + pasted("    if a {\r        b\r    }") + "\x1b", "x\n    if a {\n        b\n    }"},
		{"escape", "o" + pasted("a\x1bdd") + "\x1b", "x\na\x1bdd"},
		{"escape last", "o" + pasted("a\x1b") + "\x1b", "x\na\x1b"},
		{"interrupt", "o" + pasted("a\x03b") + "\x1b", "x\na\x03b"},
		{"cursor key", "o" + pasted("a\x1b[Ab\x1bOAc") + "\x1b", "x\na\x1b[Ab\x1bOAc"},
		{"report, unfinished", "o" + pasted("a\x1b]0;title") + "\x1b", "x\na\x1b]0;title"},
		{"clipboard report", "o" + pasted("a\x1b]52;c;YQ==\x07b") + "\x1b", "x\na\x1b]52;c;YQ==\x07b"},
		{"start in a paste", "o" + pasted("a"+pasteBegin+"b") + "\x1b", "x\na" + pasteBegin + "b"},
		{"nearly the end", "o" + pasted("a\x1b[20\x1b[201b") + "\x1b", "x\na\x1b[20\x1b[201b"},
		{"DEL, NUL, ^H, ^V", "o" + pasted("a\x7f\x00\x08\x16\x1b[Ab") + "\x1b", "x\na\x7f\x00\x08\x16\x1b[Ab"},
		{"typed after it", "o" + pasted("ab") + "\x7fc\x1b", "x\nac"},
		{"twice", "o" + pasted("a\r") + pasted("b") + "\x1b", "x\na\nb"},
		{"commands", pasted("oa\x1bx:s/x/y/\r"), "x\n"},
		{"interrupt typed after it", "o" + pasted("a") + "b\x03", "x"},
	} {
		// Byte by byte, whole, and split over two reads in every place.
		for cut := 0; cut <= len(c.in); cut++ {
			t.Run(fmt.Sprint(c.name, "/", cut), func(t *testing.T) {
				t.Parallel()
				fed := []pasteRead{{s: c.in[:cut]}, {s: c.in[cut:]}}
				switch cut {
				case 0:
					fed = nil
					for i := range len(c.in) {
						fed = append(fed, pasteRead{s: c.in[i : i+1]})
					}
				case len(c.in):
					fed = fed[:1]
				}
				eng, fe, _ := setupMatch(t, "x\n", 80, 10)
				eng.ExFeed("set ai")
				typeTty(t, fe, fed...)
				if got := pasteBuffer(eng); got != c.want {
					t.Errorf("got %q, want %q", got, c.want)
				}
				if fe.pasting || fe.engPasting {
					t.Error("still in a paste")
				}
			})
		}
	}
}

// TestPasteEndLost: when the end of a paste never comes, an <escape> typed
// after a pause ends the paste and then the insert. One that is part of the
// text does not. A typed ^C drops the input before it, as always, so the o
// is never run and the x deletes the line's one character.
func TestPasteEndLost(t *testing.T) {
	for _, c := range []struct {
		name  string
		reads []pasteRead
		want  string
	}{
		{"escape", []pasteRead{{"o" + pasteBegin + "a\x1b[2", 0}, {"\x1b", pasteIdle}, {"x", 0}}, "x\na\x1b["},
		{"interrupt", []pasteRead{{"o" + pasteBegin + "ab", 0}, {"\x03", pasteIdle}, {"x", 0}}, ""},
		{"no pause", []pasteRead{{"o" + pasteBegin + "ab", 0}, {"\x1b", 0}, {"x" + pasteEnd + "\x1b", 0}}, "x\nab\x1bx"},
		{"not alone", []pasteRead{{"o" + pasteBegin + "ab", 0}, {"\x1bx" + pasteEnd + "\x1b", pasteIdle}}, "x\nab\x1bx"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			eng, fe, _ := setupMatch(t, "x\n", 80, 10)
			typeTty(t, fe, c.reads...)
			if got := pasteBuffer(eng); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if fe.pasting || fe.engPasting {
				t.Error("still in a paste")
			}
		})
	}
}

// TestPasteCutOff: a paste cut off by the terminal session's end (a suspend)
// does not go on in the next one, and one whose end was read ahead for a :!
// ends for the engine at the next key.
func TestPasteCutOff(t *testing.T) {
	raw := &rawTty{tty: &pasteTty{reads: []pasteRead{{s: pasteBegin + "ab"}, {s: "x"}}}}
	raw.once.Do(func() {})
	var got string
	for i := range 4 {
		buf := make([]byte, 64)
		n, err := raw.Read(buf)
		if err != nil {
			break
		}
		got += string(buf[:n])
		if i == 0 {
			raw.Stop()
		}
	}
	if want := pasted("ab") + "x"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	_, fe, _ := setupMatch(t, "x\n", 80, 10)
	fe.handleEvent(tc.NewEventPaste(true))
	fe.batch = []tc.Event{runeEv(pasteCtrlBase + 3), tc.NewEventPaste(false), runeEv('z')}
	for _, want := range []string{"\x03", "z"} {
		if b, _ := fe.readAheadBytes(); string(b) != want {
			t.Errorf("read ahead %q, want %q", b, want)
		}
	}
	if fe.pasting || !fe.engPasting {
		t.Errorf("pasting %v, engPasting %v", fe.pasting, fe.engPasting)
	}
	fe.handleEvent(runeEv('l'))
	if fe.engPasting {
		t.Error("the engine is still in a paste")
	}
}
