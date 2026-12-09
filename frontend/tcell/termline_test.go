package tcell

import (
	"strings"
	"testing"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// D307: the ex command line typed after ':' at the continue prompt of a :!
// run on the terminal, read in raw mode.
func TestReadTermLine(t *testing.T) {
	cases := []struct {
		in, line, echo string
		end            engine.TermLineEnd
		rest           string // left unread
	}{
		{"set ts?\rx", "set ts?", "set ts?", engine.TermLineEnter, "x"},
		{"!echo a\x1b[A", "!echo a", "!echo a", engine.TermLineEnter, "[A"},
		{"\r", "", "\r", engine.TermLineEmpty, ""},
		{"\x1b", "", "\r", engine.TermLineEmpty, ""},
		{"ab\x7f\x7f\x7f", "", "ab\b \b\b \b\r\x1b[K", engine.TermLineCancel, ""},
		{"abc\x03", "abc", "abc\r\n", engine.TermLineInterrupt, ""},
		{"ab\x08c\r", "ac", "ab\b \bc", engine.TermLineEnter, ""},
		{"s/a b/\x17x\r", "s/a x", "s/a b/\b \b\b \bx", engine.TermLineEnter, ""},
		{"abc\x15d\r", "d", "abc\b \b\b \b\b \bd", engine.TermLineEnter, ""},
		{"a\x16\x01\x7f\u00e9\r", "a\u00e9", "a^A\b \b\b \b\u00e9", engine.TermLineEnter, ""},
		{"\u65e5\x7fx\r", "x", "\u65e5\b \b\b \bx", engine.TermLineEnter, ""},
		// D451: a C1 control character echoes as \xNN, four columns.
		{"a\u0085\x7fb\r", "ab", "a\\x85\b \b\b \b\b \b\b \bb", engine.TermLineEnter, ""},
	}
	for _, c := range cases {
		r := strings.NewReader(c.in)
		var w strings.Builder
		line, end, err := readTermLine(r, &w)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		rest := c.in[len(c.in)-r.Len():]
		if line != c.line || end != c.end || w.String() != c.echo || rest != c.rest {
			t.Errorf("%q: line %q end %v echo %q rest %q; want %q %v %q %q",
				c.in, line, end, w.String(), rest, c.line, c.end, c.echo, c.rest)
		}
	}
}

// The key that ends the wait: one character, a UTF-8 one whole; the rest of
// a multi-byte key stays for the editor.
func TestReadTermKey(t *testing.T) {
	for _, c := range []struct {
		in   string
		key  rune
		rest string
	}{
		{"x", 'x', ""},
		{":abc", ':', "abc"},
		{"\x1b[A", 0x1b, "[A"},
		{"\u00e9a", '\u00e9', "a"},
	} {
		r := strings.NewReader(c.in)
		k, err := readTermKey(r)
		if err != nil || k != c.key || c.in[len(c.in)-r.Len():] != c.rest {
			t.Errorf("%q: key %q err %v rest %q", c.in, k, err, c.in[len(c.in)-r.Len():])
		}
	}
}

// The prompt of a :! run on the terminal reads the editor's queued keys
// first, then the events the frontend read ahead (the rest of the burst, and
// the batches on its channel), then the terminal. What is left of an event
// it took only the start of goes back to the burst.
func TestTermInputOrder(t *testing.T) {
	events := make(chan []tc.Event, 1)
	events <- []tc.Event{keyEv('w')}
	f := &Frontend{
		batch:  []tc.Event{keyEv('x'), tc.NewEventKey(tc.KeyEnter, 0, 0), tc.NewEventKey(tc.KeyUp, 0, 0)},
		events: events,
	}
	q := []rune{'q'}
	in := &termInput{f: f, tty: strings.NewReader("z"), queued: func() (rune, bool) {
		if len(q) == 0 {
			return 0, false
		}
		r := q[0]
		q = q[1:]
		return r, true
	}}
	var got []rune
	for range 6 {
		k, err := readTermKey(in)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, k)
	}
	if want := "qx\r\x1bwz"; string(got) != want {
		t.Fatalf("keys %q, want %q", string(got), want)
	}
	if !f.aheadDone {
		t.Fatal("aheadDone not set once the read-ahead was used up")
	}

	f = &Frontend{batch: []tc.Event{tc.NewEventKey(tc.KeyRune, 'x', tc.ModAlt), keyEv('y')}, aheadDone: false}
	in = &termInput{f: f, tty: strings.NewReader("")}
	if k, err := readTermKey(in); err != nil || k != 0x1b {
		t.Fatalf("Alt-x: key %q err %v, want <Esc>", k, err)
	}
	in.done()
	if len(f.batch)-f.batchPos != 2 {
		t.Fatalf("batch after the prompt: %d events left, want x and y", len(f.batch)-f.batchPos)
	}
	if k := f.batch[f.batchPos].(*tc.EventKey); k.Key() != tc.KeyRune || k.Rune() != 'x' || k.Modifiers() != 0 {
		t.Fatalf("the x of Alt-x came back as %v %q %v", k.Key(), k.Rune(), k.Modifiers())
	}
}
