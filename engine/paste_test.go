package engine

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The two ways a host gives a paste: whole (GoVi.app) and as bracketed keys
// (the terminal).
var pasteWays = []struct {
	name  string
	paste func(e *Engine, text string)
}{
	{"string", func(e *Engine, text string) { e.Input(StringEvent{Text: text}) }},
	{"keys", func(e *Engine, text string) {
		e.Input(PasteEvent{Start: true})
		for _, r := range text {
			switch {
			case r == '\r':
				e.Input(KeyEvent{Key: KeyEnter})
			case r == '\n':
				e.Input(KeyEvent{Rune: 'j', Mods: ModCtrl})
			default:
				e.Input(KeyEvent{Rune: r})
			}
		}
		e.Input(PasteEvent{})
	}},
}

// feedSet runs an ex command that must succeed.
func feedSet(t *testing.T, e *Engine, cmd string) {
	t.Helper()
	if _, err := e.ExFeedResult(cmd); err != nil {
		t.Fatalf("%s: %v", cmd, err)
	}
}

// TestPasteTextInput is D594: a paste into text input goes in as it is,
// whatever is set to act on typed text.
func TestPasteTextInput(t *testing.T) {
	const code = "    if a {\n        b(c)\n    }\nend"
	for _, c := range []struct {
		name, content, set string
		before, paste      string
		after, want        string
	}{
		{"autoindent", "x\n", "set ai", "o", code, "\x1b", "x\n" + code},
		{"autoindent, CR line ends", "x\n", "set ai", "o", strings.ReplaceAll(code, "\n", "\r"), "\x1b", "x\n" + code},
		{"autoindent, CR LF line ends", "x\n", "set ai", "o", strings.ReplaceAll(code, "\n", "\r\n"), "\x1b", "x\n" + code},
		{"empty lines", "x\n", "set ai", "o", "a\r\r\n\n\rb", "\x1b", "x\na\n\n\n\nb"},
		{"onto an autoindent", "    x\n", "set ai ts=8", "o", "    a\n    b", "\x1b", "    x\n        a\n    b"},
		{"newline onto an autoindent", "    x\n", "set ai", "o", "\na", "\x1b", "    x\n\na"},
		{"blanks after the split stay", "ab  cd\n", "set ai", "2li", "1\n2", "\x1b", "ab1\n2  cd"},
		{"typed newline after it", "x\n", "set ai", "o", "  a", "\rb\x1b", "x\n  a\n  b"},
		{"wrapmargin", "x\n", "set wm=5", "o", strings.Repeat("word ", 20) + "end", "\x1b", "x\n" + strings.Repeat("word ", 20) + "end"},
		{"wraplen", "x\n", "set wl=10", "o", strings.Repeat("word ", 9), "\x1b", "x\n" + strings.Repeat("word ", 9)},
		{"abbreviation", "x\n", "ab teh the", "o", "teh teh.\nteh\n", "\x1b", "x\nteh teh.\nteh\n"},
		{"abbreviation, typed end", "x\n", "ab teh the", "o", "teh", " teh \x1b", "x\nteh the "},
		{"input map", "x\n", "map! q QQ", "o", "aqb", "q\x1b", "x\naqbQQ"},
		{"control characters", "x\n", "set noai", "o", "a\x16b c\x17d e\x15f\x18g\x04h\x14i\x03j\x08k\x7fl\x1bdd\x01", "\x1b",
			"x\na\x16b c\x17d e\x15f\x18g\x04h\x14i\x03j\x08k\x7fl\x1bdd\x01"},
		{"tab", "x\n", "set noai", "o", "a\tb", "\x1b", "x\na\tb"},
		{"beautify", "x\n", "set beautify", "o", "a\x01b\tc", "\x1b", "x\nab\tc"},
		{"after ^V", "x\n", "set noai", "o\x16", "ab", "\x1b", "x\nab"},
		{"after ^X41", "x\n", "set noai", "o\x1841", "42", "\x1b", "x\nA42"},
		{"replace mode", "abcdef\nxyz\n", "set ai", "lR", "1\x1b2", "\x1b", "a1\x1b2ef\nxyz"},
		{"count", "x\n", "set ai", "3A", " (a\n  b)", "\x1b", "x (a\n  b) (a\n  b) (a\n  b)"},
		{"count, one line", "x\n", "set ai", "3A", "ab", "\x1b", "xababab"},
		{"count, o", "x\n", "set ai", "2o", "  a\n    b", "\x1b", "x\n  a\n    b\n      a\n    b"},
		{"dot", "x\ny\n", "set ai wm=5 | ab teh the", "A", "  teh q\x1b\n    r", "\x1bj.", "x  teh q\x1b\n    r\ny  teh q\x1b\n    r"},
		{"undo", "x\n", "set ai", "A", code, "\x1bu", "x"},
		{"erase after it", "x\n", "set ai", "o", "ab\ncd", "\x08\x08\x08\x08Z\x1b", "x\naZ"},
		{"word erase after it", "x\n", "set ai", "o", "ab cd", "\x17Z\x1b", "x\nab Z"},
	} {
		for _, w := range pasteWays {
			t.Run(c.name+"/"+w.name, func(t *testing.T) {
				e, _, _ := newTestEngine(t, c.content)
				for _, x := range strings.Split(c.set, " | ") {
					feedSet(t, e, x)
				}
				driveTerm(e, c.before)
				w.paste(e, c.paste)
				if c.name != "undo" && !e.vi.inserting {
					t.Error("the paste ended the insert")
				}
				driveTerm(e, c.after)
				if got := bufText(e); got != c.want {
					t.Errorf("got  %q\nwant %q", got, c.want)
				}
			})
		}
	}
}

// TestPasteShowmatch: a pasted bracket does not flash its match, nor ring
// the bell for having none; the next typed one does.
func TestPasteShowmatch(t *testing.T) {
	for _, w := range pasteWays {
		e, fe, _ := newTestEngine(t, "x\n")
		e.ExFeed("set showmatch")
		driveTerm(e, "o")
		bells := fe.bells
		w.paste(e, "(a)")
		if e.scr.matchActive || fe.bells != bells {
			t.Errorf("%s: matchActive %v, %d bells", w.name, e.scr.matchActive, fe.bells-bells)
		}
		w.paste(e, "b)")
		if fe.bells != bells {
			t.Errorf("%s: unmatched: %d bells", w.name, fe.bells-bells)
		}
		driveTerm(e, "(c)")
		if !e.scr.matchActive {
			t.Errorf("%s: a typed ) after a paste does not flash", w.name)
		}
	}
}

// TestPasteCommands: a paste that starts in command mode or on the colon
// line runs as if typed, text input in it included.
func TestPasteCommands(t *testing.T) {
	for _, c := range []struct {
		name, before, paste, want string
	}{
		{"vi commands", "", "ddofoo\x1bp", "b\nfoo\na\nc"},
		{"text input in it", "", "o  a\rb\x1b", "a\n  a\n  b\nb\nc"},
		{"ex commands", "", ":2d\r:1s/a/z/\r", "z\nc"},
		{"on the colon line", ":", "2d\r", "a\nc"},
		{"kill on the colon line", ":", "junk\x152d\r", "a\nc"},
	} {
		for _, w := range pasteWays {
			t.Run(c.name+"/"+w.name, func(t *testing.T) {
				e, _, _ := newTestEngine(t, "a\nb\nc\n")
				e.ExFeed("set ai")
				driveTerm(e, c.before)
				w.paste(e, c.paste)
				if got := bufText(e); got != c.want {
					t.Errorf("got %q, want %q", got, c.want)
				}
			})
		}
	}
}

// TestPasteColonTab: a tab pasted on the colon line is a tab; a typed one
// completes, after a paste too.
func TestPasteColonTab(t *testing.T) {
	for _, opt := range []string{"set filec=\\\t", "set cedit=\\\t"} {
		for _, w := range pasteWays {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "hello.txt"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			e, _, _ := newTestEngine(t, "x\n")
			e.SetCwd(dir)
			feedSet(t, e, opt)
			driveTerm(e, ":")
			w.paste(e, "e he\ta")
			if got := string(e.scr.colon); got != "e he\ta" || e.scr.mode != ModeExColon {
				t.Errorf("%q %s: colon %q, mode %v", opt, w.name, got, e.scr.mode)
			}
			if opt != "set filec=\\\t" {
				continue
			}
			driveTerm(e, "\x15e he")
			e.Input(KeyEvent{Rune: '\t'})
			if got := string(e.scr.colon); got != "e hello.txt" {
				t.Errorf("%s: a typed tab: colon %q", w.name, got)
			}
		}
	}
}

// TestPasteStates: the paste ends with its end event, which may come twice,
// and a typed key held for a map does not go into it.
func TestPasteStates(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	e.ExFeed("map! jk X")
	driveTerm(e, "ij") // held for the map
	e.Input(PasteEvent{Start: true})
	driveTerm(e, "k\x1b")
	e.Input(PasteEvent{})
	driveTerm(e, "jk\x1b")
	if got, want := bufText(e), "jk\x1bXa\nb\nc"; got != want || e.vi.inserting {
		t.Errorf("got %q, want %q (inserting %v)", got, want, e.vi.inserting)
	}
	e.Input(PasteEvent{}) // a stray end
	driveTerm(e, "jdd")
	if got, want := bufText(e), "jk\x1bXa\nc"; got != want {
		t.Errorf("after the paste: got %q, want %q", got, want)
	}
}

// TestPasteRandom: with every option that acts on typed text set, random
// text goes in unchanged at a random place, whole or key by key, and '.'
// and u repeat and undo it.
func TestPasteRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 94))
	chars := []rune("ab  \t(){}\\0^\n\n\x01\x04\x15\x16\x17\x18\x1bé日")
	for i := range 400 {
		text := make([]rune, 1+rng.IntN(60))
		for j := range text {
			text[j] = chars[rng.IntN(len(chars))]
		}
		w := pasteWays[i%2]
		e, _, _ := newTestEngine(t, "    foo bar\n\tbaz\n")
		for _, x := range []string{"set ai sm wm=10", "ab a AAA", "ab b BBB", "map! a X"} {
			feedSet(t, e, x)
		}
		col := rng.IntN(11)
		e.scr.cursor.Col = col
		driveTerm(e, "i")
		w.paste(e, string(text))
		driveTerm(e, "\x1b")
		const line1, rest = "    foo bar", "\n\tbaz"
		want := line1[:col] + string(text) + line1[col:] + rest
		if got := bufText(e); got != want {
			t.Fatalf("%d %s: %q at %d:\ngot  %q\nwant %q", i, w.name, string(text), col, got, want)
		}
		// '.' puts it at the start of the last line too; u and . take
		// both back (a '.' after u undoes on, as in nvi).
		driveTerm(e, "G0.")
		if got, want := bufText(e), want[:len(want)-4]+string(text)+"\tbaz"; got != want {
			t.Fatalf("%d: dot:\ngot  %q\nwant %q", i, got, want)
		}
		driveTerm(e, "u.")
		if got := bufText(e); got != line1+rest {
			t.Fatalf("%d: undo: %q", i, got)
		}
	}
}

// TestPasteLarge: a big paste into the middle of a line costs one splice per
// line, not a copy of the line per character.
func TestPasteLarge(t *testing.T) {
	e, _, _ := newTestEngine(t, "ab\n")
	e.ExFeed("set ai sm wm=5")
	long := strings.Repeat("x", 1<<20)
	driveTerm(e, "a")
	t0 := time.Now()
	e.Input(StringEvent{Text: long + "\n" + strings.Repeat("  line()\n", 50000)})
	if d := time.Since(t0); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	if n := e.scr.lineCount(); n != 50002 {
		t.Errorf("%d lines", n)
	}
	if got := string(e.scr.lineRunes(50002)); got != "b" {
		t.Errorf("last line %q", got)
	}
}
