package tcell

import (
	"testing"

	tc "github.com/gdamore/tcell/v2"
)

// TestEscSeqLen pins the key sequences rawRec recognizes after a ^V.
func TestEscSeqLen(t *testing.T) {
	for _, c := range []struct {
		in string
		n  int
	}{
		{"\x1b[A", 3}, {"\x1bOA", 3}, {"\x1b[3~x", 4}, {"\x1b[1;2A", 6},
		{"\x1b[15~", 5}, {"\x1bOP", 3}, {"\x1b[", 0}, {"\x1b[1", 0},
		{"\x1b", 0}, {"x", 0}, {"\x1bx", 0}, {"\x1b[\x01", 0},
	} {
		if n := escSeqLen([]byte(c.in)); n != c.n {
			t.Errorf("escSeqLen(%q) = %d, want %d", c.in, n, c.n)
		}
	}
}

func namedEv(k tc.Key) *tc.EventKey { return tc.NewEventKey(k, 0, tc.ModNone) }

func runeEv(r rune) *tc.EventKey { return tc.NewEventKey(tc.KeyRune, r, tc.ModNone) }

// TestQuoteTrackerD516: a cursor or function key decoded right after a ^V
// is matched to the bytes that followed the ^V's own byte, in input order;
// a key with no ^V before it, or after a ^V that quoted something else, is
// not (D516).
func TestQuoteTrackerD516(t *testing.T) {
	rec := &rawRec{lastV: -1}
	q := &quoteTracker{rec: rec}
	rec.add([]byte("a\x16x\x1b[B\x16\x1b[A\x16"))
	rec.add([]byte("\x1bOB\x16\x1b[3~"))
	down1, up, down2, del := namedEv(tc.KeyDown), namedEv(tc.KeyUp), namedEv(tc.KeyDown), namedEv(tc.KeyDelete)
	for _, ev := range []tc.Event{runeEv('a'), namedEv(tc.KeyCtrlV), runeEv('x'), down1,
		namedEv(tc.KeyCtrlV), up, namedEv(tc.KeyCtrlV), down2, namedEv(tc.KeyCtrlV), del} {
		q.note(ev)
	}
	for _, c := range []struct {
		ev   *tc.EventKey
		want string
	}{{down1, ""}, {up, "\x1b[A"}, {down2, "\x1bOB"}, {del, "\x1b[3~"}} {
		if got := string(q.quotedSeq(c.ev)); got != c.want {
			t.Errorf("%v: %q, want %q", c.ev.Name(), got, c.want)
		}
	}
	if got := q.quotedSeq(up); got != nil {
		t.Errorf("taken twice: %q", got)
	}
	// "<escape>^V" in one read is one event.
	rec.add([]byte("\x16\x1b\x16\x1bOH"))
	home := namedEv(tc.KeyHome)
	for _, ev := range []tc.Event{namedEv(tc.KeyCtrlV), tc.NewEventKey(tc.KeyRune, 'v', tc.ModCtrl|tc.ModAlt), home} {
		q.note(ev)
	}
	if got := string(q.quotedSeq(home)); got != "\x1bOH" {
		t.Errorf("after <escape>^V: %q", got)
	}
	// What a stopped tty dropped is forgotten.
	rec.add([]byte("\x16\x1b[C"))
	rec.reset()
	right := namedEv(tc.KeyRight)
	q.note(namedEv(tc.KeyCtrlV))
	q.note(right)
	if got := q.quotedSeq(right); got != nil {
		t.Errorf("after reset: %q", got)
	}
	// No tracker (a caller's screen): nothing.
	var none *quoteTracker
	none.note(up)
	if got := none.quotedSeq(up); got != nil {
		t.Errorf("nil tracker: %q", got)
	}
}

// TestQuotedKeyInputD516: after a ^V, a cursor key goes in as the bytes
// the terminal sent, the <escape> quoted and the rest as text, on the colon
// line and in text input, as nvi's ^V does: ":map Q ^V<Up>" maps Q to
// "^[[A". Without a ^V the key is the cursor key (D516).
func TestQuotedKeyInputD516(t *testing.T) {
	_, fe, sim := setupMatch(t, "a\nb\nc\n", 40, 10)
	rec := &rawRec{lastV: -1}
	fe.quote = &quoteTracker{rec: rec}
	feed := func(raw string, evs ...tc.Event) {
		rec.add([]byte(raw))
		for _, ev := range evs {
			fe.quote.note(ev)
			fe.handleEvent(ev)
		}
	}
	var evs []tc.Event
	for _, r := range ":map Q " {
		evs = append(evs, runeEv(r))
	}
	evs = append(evs, namedEv(tc.KeyCtrlV), namedEv(tc.KeyUp))
	feed(":map Q \x16\x1b[A", evs...)
	fe.ensurePainted()
	if rows := rowsOf(t, sim); rows[9] != ":map Q ^[[A" {
		t.Errorf("colon line %q, want %q", rows[9], ":map Q ^[[A")
	}
	feed("\r", namedEv(tc.KeyEnter))
	// Text input: SS3 form, and a quoted key typed on its own.
	feed("A\x16\x1bOB", runeEv('A'), namedEv(tc.KeyCtrlV), namedEv(tc.KeyDown))
	feed("\x16", namedEv(tc.KeyCtrlV))
	feed("\x1b[D", namedEv(tc.KeyLeft))
	feed("x\x1b", runeEv('x'), namedEv(tc.KeyEsc))
	fe.ensurePainted()
	if rows := rowsOf(t, sim); rows[0] != "a^[OB^[[Dx" {
		t.Errorf("line 1 %q, want %q", rows[0], "a^[OB^[[Dx")
	}
	// The map's right side is the four characters.
	feed(":map\r", runeEv(':'), runeEv('m'), runeEv('a'), runeEv('p'), namedEv(tc.KeyEnter))
	fe.ensurePainted()
	if rows := rowsOf(t, sim); rows[9] != "Q     ^[[A" {
		t.Errorf(":map lists %q, want %q", rows[9], "Q     ^[[A")
	}
}
