package engine

import (
	"testing"

	"govi/engine/register"
)

// TestChangeWordNvi covers cw / cW / c<count>w on a one-letter word, on a
// word's last letter and on blanks (D002). nvi's fword (vi/v_word.c) stops the
// last word of a change at the end of that word and changes a single blank
// for cw on a blank; govi used to run ce, which went on through the next word,
// and changed a whole run of blanks.
func TestChangeWordNvi(t *testing.T) {
	viCase(t, "cw one-letter word", "a b\n", "cwX\x1b", "X b")
	viCase(t, "cw last letter", "abc def\n", "llcwX\x1b", "abX def")
	viCase(t, "cw on a blank", "a   b\n", "lcwX\x1b", "aX  b")
	viCase(t, "c2w last letter", "abc def ghi\n", "llc2wX\x1b", "abX ghi")
	viCase(t, "c3w one-letter words", "a b c d e\n", "c3wX\x1b", "X d e")
	viCase(t, "cw on a blank run", "ab   cd\n", "llcwZ\x1b", "abZ  cd")
	viCase(t, "cW on a blank run", "ab   cd\n", "lllcWZ\x1b", "ab Z cd")
	viCase(t, "c2w from a blank", "a   b c d\n", "lc2wX\x1b", "aX c d")
	viCase(t, "c3w from a blank", "a   b c d\n", "lc3wX\x1b", "aX d")
	viCase(t, "cw on punctuation", "a.b c\n", "lcwX\x1b", "aXb c")
	viCase(t, "cW one-char", "a.b c\n", "lcWX\x1b", "aX c")
	viCase(t, "c2W last char", "a.b c d\n", "llc2WX\x1b", "a.X d")
	viCase(t, "cw end of line", "abc\n", "llcwX\x1b", "abX")
	viCase(t, "cw last char before a line", "ab\ncd ef\n", "lcwX\x1b", "aX\ncd ef")
	viCase(t, "c2w across a line", "ab\ncd ef\n", "lc2wX\x1b", "aX ef")
	viCase(t, "cw last char, trailing blanks", "ab  \ncd ef\n", "lcwX\x1b", "aX  \ncd ef")
	viCase(t, "cw trailing blank", "ab  \ncd ef\n", "llcwX\x1b", "abX \ncd ef")
	viCase(t, "c2w trailing blank", "ab  \ncd ef\n", "llc2wX\x1b", "abX ef")
	viCase(t, "cw tab", "x\ty z\n", "lcwX\x1b", "xXy z")

	// The . repeat recomputes the same motion.
	viCase(t, "cw .", "a b c d e f\n", "cwX\x1bw.", "X X c d e f")
	viCase(t, "c2w .", "a b c d e f\n", "c2wX\x1bw.", "X X e f")
	viCase(t, "cw on blanks .", "ab   cd   ef\n", "llcwZ\x1bw.", "abZ  Z   ef")

	// d and y keep eating the blanks after the last word.
	viCase(t, "dw .", "a b c d e f\n", "dw.", "c d e f")
	viCase(t, "d2w .", "a b c d e f\n", "d2w.", "e f")
	viCase(t, "yw P", "a b c d e f\n", "ywP", "a a b c d e f")
}

// TestChangeWordRegister checks that cw cuts only what it changes.
func TestChangeWordRegister(t *testing.T) {
	for _, c := range []struct{ initial, keys, want string }{
		{"abc def\n", "llcwX\x1b", "c"},
		{"a b c\n", "cwX\x1b", "a"},
		{"ab   cd\n", "llcwZ\x1b", " "},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		got := e.scr.regs.Get(0)
		if len(got.Lines) != 1 || string(got.Lines[0].Unpack()) != c.want {
			t.Errorf("keys %q on %q: register %q, want %q", c.keys, c.initial, got.Lines, c.want)
		}
	}
}

// TestWordOpEmptyLine covers dw / cw / yw on an empty or all-blank line
// (D003). nvi treats the line as a word: the motion runs over the line break
// to the next word, so dw removes the break and cw joins the typed text to
// the next line. nvi then backs its end up from column 0 by wrapping an
// unsigned column, so its register gets the whole next line and, when that
// line is the last, del() removes it; that is an nvi bug, and govi keeps the
// intended range (just the line break).
func TestWordOpEmptyLine(t *testing.T) {
	viCase(t, "dw empty", "\nc d\ne\n", "dw", "c d\ne")
	viCase(t, "dw empty, next is last", "\nc d\n", "dw", "c d")
	viCase(t, "cw empty", "\nc d\ne\n", "cwX\x1b", "Xc d\ne")
	viCase(t, "jdw empty, next is last", "a\n\nc d\n", "jdw", "a\nc d")
	viCase(t, "jcw empty, next is last", "a\n\nc d\n", "jcwX\x1b", "a\nXc d")
	// govi used to lose the last line here.
	viCase(t, "jcw empty keeps last line", "abc\n\ndef\n", "jcwZ\x1b", "abc\nZdef")
	viCase(t, "dw empty .", "\nc d\ne\n", "dw.", "d\ne")
	viCase(t, "d2w empty", "\nc d\ne\n", "d2w", "d\ne")
	viCase(t, "c2w empty", "\nc d\ne\n", "c2wX\x1b", "X d\ne")
	viCase(t, "dw empty lines", "\n\nc d\ne\n", "dw", "c d\ne")
	viCase(t, "cw empty lines", "\n\nc d\ne\n", "cwX\x1b", "Xc d\ne")
	viCase(t, "dw blank line", "   \nc d\ne\n", "0dw", "c d\ne")
	viCase(t, "cw blank line", "   \nc d\ne\n", "$cwX\x1b", "  Xc d\ne")
	viCase(t, "dw indented next", "\n  c d\ne\n", "dw", "c d\ne")
	viCase(t, "cw indented next", "\n  c d\ne\n", "cwX\x1b", "Xc d\ne")
	viCase(t, "cW empty", "\nc d\ne\n", "cWX\x1b", "Xc d\ne")
	viCase(t, "dW empty", "\nc d\ne\n", "dW", "c d\ne")
	viCase(t, "dw two empty lines", "\n\n", "dw", "")
	viCase(t, "jcw .", "a\n\nc d\ne\n", "jcwX\x1bj0.", "a\nXc d\nX")

	// The register holds just the line break.
	for _, keys := range []string{"dw", "yw"} {
		e, _, _ := newTestEngine(t, "\nc d\ne\n")
		drive(e, keys)
		got := e.scr.regs.Get(0)
		if got.Kind != register.CharWise || len(got.Lines) != 2 ||
			len(got.Lines[0].Unpack()) != 0 || len(got.Lines[1].Unpack()) != 0 {
			t.Errorf("%s on an empty line: register %v %q, want a charwise line break", keys, got.Kind, got.Lines)
		}
	}
}
