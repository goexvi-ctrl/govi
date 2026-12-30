package engine

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// screenRow returns the cells of buffer line lno as the frontends draw them.
func screenRow(e *Engine, lno int64) string {
	var b strings.Builder
	for _, c := range DisplayCells(e.scr.displayLine(lno)) {
		if c.Rune != 0 {
			b.WriteRune(c.Rune)
		}
	}
	return b.String()
}

// D451: a C1 control character (U+0080-U+009F) is shown as \xNN, four
// columns, as nvi's v_key_name names a character iswprint rejects; the
// cursor and the column motions count the four columns.
func TestC1ControlDisplay(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\u0080b\u009fc\n")
	if got := screenRow(e, 1); got != `a\x80b\x9fc` {
		t.Fatalf("screen row %q", got)
	}
	if w := e.scr.displayWidth(1); w != 11 {
		t.Fatalf("display width %d, want 11", w)
	}
	cur := func() int { return e.scr.displayCursorColOf(1, e.scr.cursor.Col) }
	drive(e, "$")
	if got := cur(); got != 10 {
		t.Fatalf("$: display col %d, want 10", got)
	}
	drive(e, "0l")
	if got := cur(); got != 4 {
		t.Fatalf("0l: display col %d, want 4 (last cell of \\x80)", got)
	}
	drive(e, "6|")
	if e.scr.cursor.Col != 2 {
		t.Fatalf("6|: col %d, want 2 (the b)", e.scr.cursor.Col)
	}
	drive(e, "8|")
	if e.scr.cursor.Col != 3 {
		t.Fatalf("8|: col %d, want 3 (inside \\x9f)", e.scr.cursor.Col)
	}

	// With octal set it is \ooo (nvi v_key_name), still four columns.
	e.exExecute("set octal")
	if got := screenRow(e, 1); got != `a\200b\237c` {
		t.Fatalf("octal screen row %q", got)
	}
	e.exExecute("set nooctal")

	// :list and :print name it too.
	if got := FormatListLine(e.scr.lineRunes(1)); got != `a\x80b\x9fc$` {
		t.Fatalf(":list %q", got)
	}
	if got := FormatRawBytes(e.scr.lineRunes(1)); got != `a\x80b\x9fc` {
		t.Fatalf(":print %q", got)
	}
	if got := KeyName('\u0085'); got != `\x85` {
		t.Fatalf("KeyName(U+0085) = %q", got)
	}
	if got := KeyName(' '); got != " " {
		t.Fatalf("KeyName(U+00A0) = %q, want the character", got)
	}
}

// D451: ex print output names a C1 control character, and honors octal.
func TestC1ControlExPrint(t *testing.T) {
	e := exModeEngine(t, "a\u0080b\n", 80)
	if got := exOut(t, e, "1p"); !slices.Equal(got, []string{`a\x80b`}) {
		t.Fatalf("1p = %q", got)
	}
	if got := exOut(t, e, "set octal", "1p"); !slices.Equal(got, []string{`a\200b`}) {
		t.Fatalf("octal 1p = %q", got)
	}
}

// D566: with octal set a byte that is not valid UTF-8 is \ooo as well, on the
// screen and in ex output, in the same four columns; the text is not changed.
func TestRawByteOctal(t *testing.T) {
	e, _, path := newTestEngine(t, "a\xffb\xc3\u00e9\n")
	e.exExecute("set octal")
	if got := screenRow(e, 1); got != `a\377b\303é` {
		t.Fatalf("octal screen row %q", got)
	}
	if w := e.scr.displayWidth(1); w != 11 {
		t.Fatalf("display width %d, want 11", w)
	}
	drive(e, "2l")
	if got := e.scr.displayCursorColOf(1, e.scr.cursor.Col); got != 5 {
		t.Fatalf("2l: display col %d, want 5", got)
	}
	e.exExecute("set list")
	if got := screenRow(e, 1); got != `a\377b\303é$` {
		t.Fatalf("octal list row %q", got)
	}
	e.exExecute("set nooctal nolist")
	if got := screenRow(e, 1); got != `a\xffb\xc3é` {
		t.Fatalf("nooctal screen row %q", got)
	}
	drive(e, "x:w\r")
	if b, err := os.ReadFile(path); err != nil || string(b) != "a\xff\xc3\u00e9\n" {
		t.Fatalf("file %q, %v", b, err)
	}

	e = exModeEngine(t, "a\xffb\n", 80)
	for _, c := range [][2]string{{"1p", `a\377b`}, {"1l", `a\377b$`}, {"1nu", `     1  a\377b`}} {
		if got := exOut(t, e, "set octal", c[0]); !slices.Equal(got, []string{c[1]}) {
			t.Errorf("octal %s = %q, want %q", c[0], got, c[1])
		}
	}
}

// D451: on the colon line and in messages a C1 control character is
// \xNN, and the cursor goes after its four columns.
func TestC1ControlColonAndMessage(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	drive(e, ":s/a\u0080b")
	msg, _ := view{e.scr}.Message()
	if msg != `:s/a\x80b` {
		t.Fatalf("colon line %q", msg)
	}
	if w := DisplayStringColumns(msg, 8); w != 9 {
		t.Fatalf("colon width %d, want 9", w)
	}
	e, _, _ = newTestEngine(t, "x\n")
	e.Resize(10, 80)
	drive(e, ":f a\u0080b\r")
	msg, _ = view{e.scr}.Message()
	if !strings.HasPrefix(msg, `a\x80b: `) {
		t.Fatalf("status %q", msg)
	}
	if got := msgDisplayText("x\u009fy\tz"); got != `x\x9fy z` {
		t.Fatalf("msgDisplayText %q", got)
	}
}

// D439: a message is split for the screen by columns, so a line with wide
// characters is broken where the screen ends and none is lost.
func TestMessageWideCharsSplitByColumns(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(6, 40)
	drive(e, ":f 日本.txt\r")
	lines, _, _, _ := e.scr.areaPageInv()
	var text []string
	for _, l := range lines {
		if l != "" && !strings.HasPrefix(l, "+=+") {
			text = append(text, l)
		}
	}
	want := []string{"日本.txt: name changed, unmodified:", "line 1 of 1 [100%]."}
	if len(text) < 2 || !slices.Equal(text[:2], want) {
		t.Fatalf("message rows %q, want %q", text, want)
	}
	for _, l := range text {
		if w := msgWidth(l); w > 39 {
			t.Fatalf("row %q is %d columns wide", l, w)
		}
	}
}

// D439: the status line is cut to the screen by columns.
func TestFitStatusWideColumns(t *testing.T) {
	line := strings.Repeat("日", 10) // 20 columns
	if got := fitStatus(line, 20); got != line {
		t.Fatalf("fits: %q", got)
	}
	got := fitStatus(line, 11)
	if got != "..."+strings.Repeat("日", 4) {
		t.Fatalf("cut: %q", got)
	}
	if w := msgWidth(got); w > 11 {
		t.Fatalf("cut is %d columns", w)
	}
	if got := fitStatus("abcdefghij", 8); got != "...fghij" {
		t.Fatalf("ascii cut: %q", got)
	}
}

// D439: truncStatus measures the file status line in columns.
func TestTruncStatusWideColumns(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.termCols = 20
	// 3+12+8 = 23 columns: too wide, and no '/' leaves a tail that fits in
	// 17, so the last 14 columns go after "... ".
	msg := "/a/" + strings.Repeat("\u65e5", 6) + ": line 1"
	if got, want := e.truncStatus(msg), "... "+strings.Repeat("\u65e5", 3)+": line 1"; got != want {
		t.Fatalf("truncStatus %q, want %q", got, want)
	}
	// At a '/' when the rest fits in cols-3.
	msg = "/abcdef/" + strings.Repeat("\u65e5", 2) + ": line 1" // 8+4+8 = 20
	if got, want := e.truncStatus(msg), "..."+"/"+strings.Repeat("\u65e5", 2)+": line 1"; got != want {
		t.Fatalf("truncStatus %q, want %q", got, want)
	}
}

// D439: the split-screen modeline lays the name out by columns.
func TestModelineWideName(t *testing.T) {
	if got := splitModelineName("/d/"+strings.Repeat("日", 6), 10); got != "... "+strings.Repeat("日", 3) {
		t.Fatalf("name %q", got)
	}
	got := layoutModeline(30, "日本", "1,1", "")
	// The ruler goes at the midpoint, column 14, after the 4-column name.
	if want := "日本" + strings.Repeat(" ", 10) + "1,1"; got != want {
		t.Fatalf("modeline %q, want %q", got, want)
	}
}

// GlyphWidth is 2 for wide characters only.
func TestGlyphWidth(t *testing.T) {
	for _, c := range []struct {
		r rune
		w int
	}{{'a', 1}, {'é', 1}, {'日', 2}, {'Ａ', 2}, {'あ', 2}, {'ᄀ', 2}} {
		if got := GlyphWidth(c.r); got != c.w {
			t.Errorf("GlyphWidth(%U) = %d, want %d", c.r, got, c.w)
		}
	}
	if got := runeWidth('\u0085', 0, 8, false); got != 4 {
		t.Errorf("runeWidth(U+0085) = %d, want 4", got)
	}
	if got := runeWidth(' ', 0, 8, false); got != 1 {
		t.Errorf("runeWidth(U+00A0) = %d, want 1", got)
	}
}
