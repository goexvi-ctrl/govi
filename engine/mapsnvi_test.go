package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mapFixture = "alpha beta gamma\n\tindented line\n  two spaces\nlast\n"

// ctrl sends Ctrl-<r> the way the terminal frontend delivers it.
func ctrl(e *Engine, r rune) { e.Input(KeyEvent{Rune: r, Mods: ModCtrl}) }

// TestMapRhsCarriageReturn covers D160: a <carriage-return> quoted into a
// map's rhs (^V^M) is kept and runs the ex command or search, typed on the
// colon line, from EXINIT or from a sourced file.
func TestMapRhsCarriageReturn(t *testing.T) {
	// Typed: ^V on the colon line quotes the <Enter>.
	e, _, _ := newTestEngine(t, mapFixture)
	drive(e, ":map x :s/a/b/\x16\r\r")
	drive(e, "x")
	if got := firstLine(e); got != "blpha beta gamma" || e.scr.mode != ModeCommand {
		t.Errorf("typed :s map: line %q mode %v", got, e.scr.mode)
	}
	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, ":map x /gamma\x16\r\rx")
	if c := e.scr.cursor; c != (Pos{Line: 1, Col: 11}) || e.scr.mode != ModeCommand {
		t.Errorf("typed search map: cursor %+v mode %v", c, e.scr.mode)
	}
	// A map that defines a map: the inner ^V^M survives as a quoted CR.
	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, ":map x :map y dd\x16\x16\x16\r\r")
	drive(e, "xy")
	if got := firstLine(e); got != "\tindented line" {
		t.Errorf("map defining a map: line %q", got)
	}

	// EXINIT: the ^V stays in the text and the ex parser strips it.
	e, _, _ = newTestEngine(t, mapFixture)
	if err := e.runStartupScript("EXINIT", "set nolock|map x :s/a/b/\x16\r"); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if got := firstLine(e); got != "blpha beta gamma" {
		t.Errorf("EXINIT map: line %q", got)
	}

	// A sourced file (as ~/.exrc is): the quoted CR is not a CR-LF ending.
	e, _, path := newTestEngine(t, mapFixture)
	rc := filepath.Join(filepath.Dir(path), "rc")
	if err := os.WriteFile(rc, []byte("map x :s/a/b/\x16\r\nmap y :s/l/L/\x16\r\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("source " + rc); err != nil {
		t.Fatal(err)
	}
	drive(e, "xy")
	if got := firstLine(e); got != "bLpha beta gamma" {
		t.Errorf("sourced map: line %q", got)
	}

	// A ^V before '|' keeps the '|' in the rhs instead of ending :map.
	e, _, _ = newTestEngine(t, mapFixture)
	if err := e.exExecute("map x :s/a/b/\x16|s/l/L/\x16\r"); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if got := firstLine(e); got != "bLpha beta gamma" {
		t.Errorf("^V| map: line %q", got)
	}
	// Trailing blanks belong to the rhs (nvi syntax "W").
	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, ":map x ix \r")
	drive(e, "x\x1b")
	if got := firstLine(e); got != "x alpha beta gamma" {
		t.Errorf("trailing blank: line %q", got)
	}
}

func firstLine(e *Engine) string { return strings.SplitN(bufText(e), "\n", 2)[0] }

// TestMapCharArgumentsUnmapped covers D164: nvi reads the character argument
// of r f t m ' ` " @ z and the second key of [[ ]] ZZ without maps, while a
// motion's first key is mapped.
func TestMapCharArgumentsUnmapped(t *testing.T) {
	cases := []struct{ name, keys, want string }{
		{"r", "rx", "xlpha beta gamma\n\tindented line"},
		{"\" buffer", "\"xyyjj\"xp", "alpha beta gamma\n\tindented line\n  two spaces\nalpha beta gamma"},
		// d then x -> dd: the first d doubles the operator.
		{"motion is mapped", "dx", "\tindented line\n  two spaces\nlast"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, mapFixture)
		e.exExecute("map x dd")
		drive(e, c.keys)
		if got := bufText(e); !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %q: got %q, want prefix %q", c.name, c.keys, got, c.want)
		}
	}
	// Characters that only move the cursor: f, ', `, @ (buffer x runs "l").
	for _, c := range []struct {
		name, text, keys string
		want             Pos
	}{
		{"f", "l x\nabc\nabc", "fx", Pos{Line: 1, Col: 2}},
		{"m and '", "l x\nabc\nabc", "mxjj'x", Pos{Line: 1, Col: 0}},
		{"m and `", "l x\nabc\nabc", "lmxj`x", Pos{Line: 1, Col: 1}},
		{"@", "l\nabc\nabc", "\"xy$j0@x", Pos{Line: 2, Col: 1}},
	} {
		e, _, _ := newTestEngine(t, c.text+"\n")
		e.exExecute("map x dd")
		drive(e, c.keys)
		if got := bufText(e); got != c.text || e.scr.cursor != c.want {
			t.Errorf("%s: %q: buffer %q cursor %+v, want %+v", c.name, c.keys, got, e.scr.cursor, c.want)
		}
	}
	// The answer to :s///c is not mapped.
	e, _, _ := newTestEngine(t, mapFixture)
	e.exExecute("map y dd")
	drive(e, ":s/a/A/gc\ryny")
	if got := firstLine(e); got != "Alpha betA gamma" {
		t.Errorf(":s///c answer: line %q", got)
	}
	e, _, _ = newTestEngine(t, mapFixture)
	// Typed ahead after a map prefix: r waits on "rq", then x is r's char.
	e.exExecute("map x dd")
	e.exExecute("map rq dd")
	drive(e, "rx")
	if got := firstLine(e); got != "xlpha beta gamma" {
		t.Errorf("prefix then r char: line %q", got)
	}
}

// TestMapFailedCommandFlushes covers D254: a failed command discards the
// mapped keys queued after it, but not keys an @ buffer pushed.
func TestMapFailedCommandFlushes(t *testing.T) {
	cases := []struct{ name, mapping, keys string }{
		{"motion", "map Q kdd", "Q"},
		{"search", "map Q /zzz\x16\rdd", "Q"},
		{"ex command", "map Q :s/zzz/y/\x16\rdd", "Q"},
		{"empty put", "map Q \"zpdd", "Q"},
		{"cancelled", "map Q d\x16\x1bdd", "Q"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, mapFixture)
		if err := e.exExecute(c.mapping); err != nil {
			t.Fatal(err)
		}
		drive(e, c.keys)
		if got := bufText(e); got != strings.TrimSuffix(mapFixture, "\n") {
			t.Errorf("%s: the rest of the map ran: %q", c.name, got)
		}
		if e.flushMapped || e.queuedKeys != 0 {
			t.Errorf("%s: state left behind: flush %v queued %d", c.name, e.flushMapped, e.queuedKeys)
		}
	}
	// A lone <escape> at the start of a map is no failure.
	viCaseMap(t, "leading escape", "map Q \x16\x1bdd", "Q", "\tindented line\n  two spaces\nlast")
	// A search that succeeds lets the rest run.
	viCaseMap(t, "search found", "map Q /two\x16\rdd", "Q", "alpha beta gamma\n\tindented line\nlast")
	// Keys an @ buffer pushed are not mapped: the dd after a failing k runs.
	e, _, _ := newTestEngine(t, "kdd\nabc\nxyz\n")
	drive(e, "\"ay$@a")
	if got := bufText(e); got != "abc\nxyz" {
		t.Errorf("@ keys after a failure: got %q", got)
	}
	// Mapped keys after an @ command whose buffer fails are discarded.
	e, _, _ = newTestEngine(t, "k\nabc\nxyz\n")
	e.exExecute("map Q @ajdd")
	drive(e, "\"ay$Q")
	if got := bufText(e); got != "k\nabc\nxyz" {
		t.Errorf("mapped keys after @: got %q", got)
	}
	// verbose names the discard.
	e, _, _ = newTestEngine(t, mapFixture)
	e.exExecute("set verbose")
	e.exExecute("map Q kdd")
	drive(e, "Q")
	if !strings.HasSuffix(e.scr.msg, "Vi command failed: mapped keys discarded") {
		t.Errorf("verbose message: %q", e.scr.msg)
	}
}

func viCaseMap(t *testing.T, name, mapping, keys, want string) {
	t.Helper()
	e, _, _ := newTestEngine(t, mapFixture)
	if err := e.exExecute(mapping); err != nil {
		t.Fatal(err)
	}
	drive(e, keys)
	if got := bufText(e); got != want {
		t.Errorf("%s: got %q, want %q", name, got, want)
	}
}

// TestMapCommandDoesNotSetDot covers D277: a command that used a mapped key
// does not become the dot command; text typed through map! does.
func TestMapCommandDoesNotSetDot(t *testing.T) {
	const two = "one two three\nfour five six\n"
	cases := []struct{ name, mapping, keys, want string }{
		{"x", "map X x", "wXj.", "one wo three\nfour five six"},
		{"xu", "map X xu", "wXj.", "one two three\nfour five six"},
		{"earlier dot stays", "map X x", "dwXj.", "wo three\nfive six"},
		{"count", "map X x", "2Xj.", "e two three\nfour five six"},
		{"mapped motion", "map Q w", "dQj.", "two three\nfour five six"},
		{"insert", "map X ihi\x16\x1b", "Xj.", "hione two three\nfour five six"},
		{"map! text", "map! Q hi", "iQ\x1bj.", "hione two three\nfhiour five six"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, two)
		if err := e.exExecute(c.mapping); err != nil {
			t.Fatal(err)
		}
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: %q: got %q, want %q", c.name, c.keys, got, c.want)
		}
	}
}

// TestUndoAfterMap covers D283: nvi's vi loop logs the cursor only before a
// command that is not part of a map (vi/vi.c log_cursor), so everything a map
// changes is one undo event that starts where the map was typed. An ex
// command run from the map logs the cursor again (ex/ex.c), so it starts an
// event of its own, which later vi commands of the map join; so do A, I, o,
// O and c when no more keys of the map wait (vi/v_itxt.c LOG_CORRECT). Not
// copied (nvi bug): a u inside a map leaves nvi's log broken (its
// log_cursor writes the end record over the start record log_backward
// stopped at), so a later u fails or reports "log put error".
func TestUndoAfterMap(t *testing.T) {
	const two = "one two three\nfour five six\n"
	cases := []struct {
		name, mapping, keys, want string
		line                      int64
		col                       int
	}{
		{"two x", "map X wjxx", "Xu", "one two three\nfour five six", 1, 0},
		{"redo", "map X wjxx", "Xuu", "one two three\nfourive six", 2, 4},
		{"insert", "map X wAabc\x16\x1b", "Xu", "one two three\nfour five six", 1, 0},
		{"motion first", "map X wx", "jXu", "one two three\nfour five six", 2, 0},
		{"open line", "map X jox\x16\x1bkx", "wXu", "one two three\nfour five six", 1, 4},
		{"u in map", "map X xxu", "wX", "one two three\nfour five six", 1, 4},
		{"count", "map X wjxx", "x2Xu", "ne two three\nfour five six", 1, 0},
		{"ex in map", "map X x:s/e/E/\rwx", "wXu", "one wo three\nfour five six", 1, 4},
		{"ex in map, redo", "map X x:s/e/E/\rwx", "wXuu", "onE o three\nfour five six", 1, 4},
		{"typed change first", "map X wjxx", "xXuu", "ne two three\nfoufive six", 2, 3},
		// As the map's last key A, I, o, O and c log the cursor again
		// (LOG_CORRECT): the insert is an event of its own. s does not.
		{"last A", "map X xA", "wXabc\x1bu", "one wo three\nfour five six", 1, 11},
		{"last I", "map X wxI", "Xabc\x1bu", "one wo three\nfour five six", 1, 0},
		{"last o", "map X wxo", "Xabc\x1bu", "one wo three\nfour five six", 1, 0},
		{"last cw", "map X wxcw", "Xabc\x1bu", "one wo three\nfour five six", 1, 4},
		{"last C", "map X wxC", "Xabc\x1bu", "one wo three\nfour five six", 1, 4},
		{"last S", "map X wxS", "Xabc\x1bu", "one wo three\nfour five six", 1, 0},
		{"last s", "map X wxs", "Xabc\x1bu", "one two three\nfour five six", 1, 0},
		{"last i", "map X wxi", "Xabc\x1bu", "one two three\nfour five six", 1, 0},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, two)
		if err := e.exExecute(c.mapping); err != nil {
			t.Fatal(err)
		}
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: %q: got %q, want %q", c.name, c.keys, got, c.want)
		}
		if cur := e.scr.cursor; cur.Line != c.line || cur.Col != c.col {
			t.Errorf("%s: %q: cursor %d,%d, want %d,%d", c.name, c.keys, cur.Line, cur.Col, c.line, c.col)
		}
	}
}

// TestAtBufferKeysAreMapped covers D280: keys run by @ go through maps, as
// nvi's v_at pushes them onto the input queue; a map that runs @ on itself
// is still stopped by the D279 nesting limit.
func TestAtBufferKeysAreMapped(t *testing.T) {
	e, _, _ := newTestEngine(t, "Q\nabc\nxyz\n")
	e.exExecute("map Q dd")
	drive(e, "\"ay$j@a")
	if got := bufText(e); got != "Q\nxyz" || e.scr.mode != ModeCommand {
		t.Errorf("@ with a mapped key: got %q mode %v", got, e.scr.mode)
	}
	// Input maps apply to the text an @ buffer inserts.
	e, _, _ = newTestEngine(t, "iQ\x1b\nabc\n")
	e.exExecute("map! Q zz")
	drive(e, "\"ay$j@a")
	if got := bufText(e); got != "iQ\x1b\nzzabc" {
		t.Errorf("@ with an input map: got %q", got)
	}
	// The character after f in an @ buffer is not mapped.
	e, _, _ = newTestEngine(t, "fcx\nabcdef\n")
	e.exExecute("map c dd")
	drive(e, "\"ay$j0@a")
	if got := bufText(e); got != "fcx\nabdef" {
		t.Errorf("@ with f: got %q", got)
	}

	// map Q @a with a holding Q: nvi loops for ever; govi stops at the limit.
	e, _, _ = newTestEngine(t, "Q\nabc\n")
	e.Resize(23, 80) // the message fits on the status row
	e.exExecute("map Q @a")
	drive(e, "\"ay$@a")
	if !strings.Contains(e.scr.msg, "nested too deeply") {
		t.Errorf("map loop through @: msg %q", e.scr.msg)
	}
	if e.atDepth != 0 || e.atAbort || e.queuedKeys != 0 || e.flushMapped {
		t.Errorf("state after the limit: depth %d abort %v queued %d flush %v",
			e.atDepth, e.atAbort, e.queuedKeys, e.flushMapped)
	}
	drive(e, "jx")
	if got := bufText(e); got != "Q\nbc" {
		t.Errorf("after the limit: got %q", got)
	}
}

// TestMapControlCharacterLhs covers D161: a quoted control character in a
// map's lhs matches the typed key, ^V before a key stops the map, and a
// quoted <newline> still ends the colon line.
func TestMapControlCharacterLhs(t *testing.T) {
	e, _, _ := newTestEngine(t, mapFixture)
	drive(e, ":map! \x16")
	ctrl(e, 'a')
	drive(e, " y\rA")
	ctrl(e, 'a')
	drive(e, "\x1b")
	if got := firstLine(e); got != "alpha beta gammay" {
		t.Errorf("map! ^A: line %q", got)
	}

	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, ":map \x16")
	ctrl(e, 'a')
	drive(e, " dd\r")
	ctrl(e, 'a')
	if got := firstLine(e); got != "\tindented line" {
		t.Errorf("map ^A: line %q", got)
	}

	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, ":map! \x16")
	e.Input(KeyEvent{Key: KeyBackspace})
	drive(e, " BS\rA")
	e.Input(KeyEvent{Key: KeyBackspace})
	drive(e, "\x1b")
	if got := firstLine(e); got != "alpha beta gammaBS" {
		t.Errorf("map! ^H: line %q", got)
	}

	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, ":map! x yz\rA\x16x\x1b")
	if got := firstLine(e); got != "alpha beta gammax" {
		t.Errorf("^V x: line %q", got)
	}

	// ":map ^V^J dd": the quoted <newline> ends the line, so ":map " runs
	// and " dd" are vi commands.
	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, ":map \x16")
	ctrl(e, 'j')
	drive(e, " dd")
	if got := firstLine(e); got != "\tindented line" || e.scr.mode != ModeCommand {
		t.Errorf("map ^V^J: line %q mode %v", got, e.scr.mode)
	}
}
