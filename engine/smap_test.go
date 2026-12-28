package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The expected screens in this file were taken from nvi (the goterm harness,
// same keys and terminal size); see catalog entries D216, D218, D033, D152,
// D219, D220, D035 and D032.

// mapRowOf returns the screen row of the first shown row of line lno, or -1.
func mapRowOf(s *screen, lno int64) int {
	for i, a := range s.smap() {
		if a.lno == lno {
			return i
		}
	}
	return -1
}

// mapText renders a screen's text rows as a terminal shows them (no
// number gutter): one string per text row, "~" past the end of the file and
// "" below a small map. Trailing blanks are trimmed.
func mapText(s *screen) []string {
	var out []string
	for _, a := range s.smap() {
		if !s.lineExists(a.lno) {
			out = append(out, "~")
			continue
		}
		cells := DisplayCells(s.displayLine(a.lno))
		start := WrapRowStart(a.sub, s.cols, 0)
		var b strings.Builder
		for j := start; j < start+s.cols && j < len(cells); j++ {
			if cells[j].Rune != 0 {
				b.WriteRune(cells[j].Rune)
			}
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	for len(out) < s.rows {
		out = append(out, "")
	}
	return out
}

// cursorRC is the cursor's screen row and column, as the terminal frontend
// places it.
func cursorRC(s *screen) (int, int) {
	y := -s.topSub
	for ln := s.top; ln < s.cursor.Line; ln++ {
		y += s.screenLines(ln)
	}
	dx := CursorDisplayColumn(s.displayLine(s.cursor.Line), s.cursor.Col, s.mode)
	sub, x := WrapCellPos(dx, s.cols, s.gutterW())
	return y + sub, x
}

// keys sends a key script: control characters other than <CR> and <Esc> go
// as control keys.
func keys(e *Engine, k string) {
	for _, r := range k {
		switch {
		case r == '\x1b' || r == '\r':
			drive(e, string(r))
		case r > 0x1a && r < 0x20: // ^\ ^] ^^ ^_
			ctrlKey(e, r+'@')
		case r < 0x20:
			ctrlKey(e, r+'a'-1)
		default:
			drive(e, string(r))
		}
	}
}

// screenEngine starts an engine on content in a terminal of termRows x cols
// (one row is the status line).
func screenEngine(t *testing.T, content []string, termRows, cols int) *Engine {
	t.Helper()
	e, _, _ := newTestEngine(t, strings.Join(content, "\n")+"\n")
	e.Resize(termRows-1, cols)
	return e
}

type screenCase struct {
	name       string
	content    []string
	rows, cols int // terminal size
	keys       []string
	want       []string // the text rows, from the top; nil skips the check
	row, col   int      // the cursor
}

func runScreenCases(t *testing.T, cases []screenCase) {
	t.Helper()
	for _, c := range cases {
		e := screenEngine(t, c.content, c.rows, c.cols)
		for _, k := range c.keys {
			keys(e, k)
		}
		got := mapText(e.scr)
		if c.want != nil {
			if len(got) > len(c.want) {
				got = got[:len(c.want)]
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("%s: screen\n got  %q\n want %q", c.name, got, c.want)
			}
		}
		if r, col := cursorRC(e.scr); r != c.row || col != c.col {
			t.Errorf("%s: cursor (%d,%d), want (%d,%d) [top %d/%d, line %d col %d]",
				c.name, r, col, c.row, c.col, e.scr.top, e.scr.topSub, e.scr.cursor.Line, e.scr.cursor.Col)
		}
	}
}

func seqLines(format string, n int) []string {
	var r []string
	for i := 1; i <= n; i++ {
		r = append(r, fmt.Sprintf(format, i))
	}
	return r
}

func alnum(n int) string {
	s := strings.Repeat("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", n/62+1)
	return s[:n]
}

// TestScreenMapWrappedLines covers D216: the screen is positioned by screen
// rows, so it can start or end inside a wrapped line.
func TestScreenMapWrappedLines(t *testing.T) {
	r := strings.Repeat
	gd1 := []string{alnum(72), "short", r("q", 72), "end"}
	tall := []string{"1", r("abcdefghi ", 20), "3"}
	abc := "abcdefghi abcdefghi"
	var ten []string
	for i := 1; i <= 10; i++ {
		ten = append(ten, fmt.Sprintf("H%d %s", i%10, r("m", 87)))
	}
	m40, m10 := r("m", 40), r("m", 10)
	y40 := r("y", 40)
	runScreenCases(t, []screenCase{
		// A line that only partly fits is cut at the bottom; no scroll.
		{"jj", gd1, 8, 20, []string{"jj"},
			[]string{"0123456789abcdefghij", "klmnopqrstuvwxyzABCD", "EFGHIJKLMNOPQRSTUVWX",
				"YZ0123456789", "short", r("q", 20), r("q", 20)}, 5, 0},
		// j onto a line taller than the screen keeps the line above.
		{"tall j", tall, 5, 20, []string{"j"}, []string{"1", abc, abc, abc}, 1, 0},
		// $ shows the tail of the tall line, the cursor on a text row.
		{"tall j$", tall, 5, 20, []string{"j$"}, []string{abc, abc, abc, abc}, 3, 19},
		{"tall G", tall, 5, 20, []string{"G"}, []string{abc, abc, abc, "3"}, 3, 0},
		{"tall G^U", tall, 5, 20, []string{"G\x15"}, []string{abc, abc, abc, abc}, 3, 0},
		{"tall G^E^E", tall, 5, 20, []string{"G\x05\x05"}, []string{abc, abc, abc, "3"}, 3, 0},
		{"tall ^F", tall, 5, 20, []string{"\x06"}, []string{abc, abc, abc, abc}, 0, 0},
		{"tall j^D", tall, 5, 20, []string{"j\x04"}, nil, 1, 0},
		// G puts the last row of the file on the bottom row.
		{"G", ten, 12, 40, []string{"G"},
			[]string{m40, m10, "H8 " + r("m", 37), m40, m10, "H9 " + r("m", 37), m40, m10,
				"H0 " + r("m", 37), m40, m10}, 8, 0},
		{"6G", ten, 12, 40, []string{"6G"}, nil, 5, 0},
		// The end of a long insert scrolls by rows.
		{"insert", []string{"aa", "xx"}, 12, 40, []string{"o" + r("y", 450) + "\x1b"},
			[]string{y40, y40, y40, y40, y40, y40, y40, y40, y40, y40, r("y", 10)}, 10, 9},
		{"^F long", []string{"aa", r("z", 700), "yy"}, 12, 40, []string{"\x06"}, nil, 0, 0},
		{"22G", append(seqLines("l%d", 21), alnum(200), "end"), 24, 80, []string{"22G"}, nil, 21, 0},
	})
}

// TestScreenMapCtrlE covers D033: ^E scrolls by screen rows.
func TestScreenMapCtrlE(t *testing.T) {
	r := strings.Repeat
	f := append([]string{"line 1", "line 2", "line 3", r("w", 400), r("v", 300)}, seqLines("%d", 40)...)
	w80, v80 := r("w", 80), r("v", 80)
	g := append([]string{alnum(150)}, seqLines("x%d", 30)...)
	runScreenCases(t, []screenCase{
		{"4^E", f, 24, 80, []string{"4\x05"}, []string{w80, w80, w80, w80, v80, v80, v80}, 0, 0},
		{"3^E", f, 24, 80, []string{"3\x05"}, []string{w80, w80, w80, w80, w80, v80}, 0, 0},
		{"^E", g, 12, 40, []string{"\x05"}, []string{alnum(150)[40:80], alnum(150)[80:120], alnum(150)[120:], "x1"}, 0, 0},
	})
}

// TestScreenMapReformat covers D218: :set number keeps the top row, which may
// be a continuation row afterwards.
func TestScreenMapReformat(t *testing.T) {
	x := seqLines("%02d"+strings.Repeat("x", 36), 20)
	e := screenEngine(t, x, 12, 40)
	keys(e, "G:set nu\r")
	if e.scr.top != 15 || e.scr.topSub != 1 {
		t.Errorf("G:set nu: top %d/%d, want 15/1", e.scr.top, e.scr.topSub)
	}
	if r, c := cursorRC(e.scr); r != 9 || c != 8 {
		t.Errorf("G:set nu: cursor (%d,%d), want (9,8)", r, c)
	}
	keys(e, "k")
	if r, c := cursorRC(e.scr); r != 7 || c != 8 {
		t.Errorf("G:set nu then k: cursor (%d,%d), want (7,8)", r, c)
	}
}

// TestWindowOptionScreens covers D152 and D219: with window smaller than
// the screen, paging and jumps use the window-sized map.
func TestWindowOptionScreens(t *testing.T) {
	nl := seqLines("line %d", 100)
	l := seqLines("l%d", 100)
	n3 := seqLines("%03d", 60)
	runScreenCases(t, []screenCase{
		{"window=6 G^B", nl, 24, 80, []string{":set window=6\r", "G\x02"},
			append(seqLines("line %d", 96)[90:], ""), 5, 0},
		{"window=6 ^D", n3, 24, 80, []string{":set window=6\r", "\x04"},
			append(seqLines("%03d", 18), ""), 12, 0},
		{"window=6 G^U", n3, 24, 80, []string{":set window=6\r", "G\x15"},
			append(seqLines("%03d", 60)[42:], ""), 5, 0},
		{"window=8 G", l, 24, 80, []string{":set window=8\r", "G"},
			append(seqLines("l%d", 100)[92:], ""), 7, 0},
		{"window=8 50G", l, 24, 80, []string{":set window=8\r", "50G"},
			append(seqLines("l%d", 100)[45:53], ""), 4, 0},
		{"window=1 G", l, 24, 80, []string{":set window=1\r", "G"}, []string{"l100", ""}, 0, 0},
		{"window=6 20j", l, 24, 80, []string{":set window=6\r", "20j"}, nil, 3, 0},
	})

	// -w 8: ^D scrolls (8 + 1) / 2 lines, set once at startup.
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte(strings.Join(l, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.SetStartupWindow(8)
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(23, 80)
	e.Resize(23, 80) // the terminal's own first resize event
	keys(e, "\x04")
	if r, c := cursorRC(e.scr); r != 4 || c != 0 || e.scr.mapRows != 12 {
		t.Errorf("-w 8 ^D: cursor (%d,%d) map %d, want (4,0) map 12", r, c, e.scr.mapRows)
	}
	if got := mapText(e.scr)[:13]; strings.Join(got, ",") != strings.Join(append(seqLines("l%d", 12), ""), ",") {
		t.Errorf("-w 8 ^D: screen %q", got)
	}
}

// TestZWindowSize covers D220: z with a size makes a map of that many rows,
// and the type still places the line.
func TestZWindowSize(t *testing.T) {
	f := seqLines("%03d", 40)
	runScreenCases(t, []screenCase{
		{"z3.", f, 12, 40, []string{"20Gz3."}, []string{"019", "020", "021", ""}, 1, 0},
		{"z3-", f, 12, 40, []string{"20Gz3-"}, []string{"018", "019", "020", ""}, 2, 0},
		// The cursor is not on the 3-row map, so z+ and z^ fail and the
		// refresh grows the map down to it.
		{"z3+", f, 12, 40, []string{"20Gz3+"}, []string{"015", "016", "017", "018", "019", "020", ""}, 5, 0},
		{"z3^", f, 12, 40, []string{"20Gz3^"}, []string{"015", "016", "017", "018", "019", "020", ""}, 5, 0},
		{"z5+", f, 12, 40, []string{"20Gz5+"}, nil, 5, 0},
		{"bare z3+", f, 12, 40, []string{"z3+"}, nil, 3, 0},
		{"z3. z.", f, 12, 40, []string{"20Gz3.z."}, []string{"019", "020", "021", ""}, 1, 0},
		{"z3. G", f, 12, 40, []string{"20Gz3.G"}, []string{"038", "039", "040", ""}, 2, 0},
	})
}

// TestZPlusCaretWindow covers D035: bare z+ and z^ with the window option
// and near the end of the file (the counted z^ is TestZCaretCount).
func TestZPlusCaretWindow(t *testing.T) {
	nl := seqLines("line %d", 100)
	runScreenCases(t, []screenCase{
		{"window=5 30Gz+", nl, 24, 80, []string{":set window=5\r", "30Gz+"},
			append(seqLines("line %d", 37)[27:], ""), 7, 0},
		{"window=5 30Gz^", nl, 24, 80, []string{":set window=5\r", "30Gz^"}, nil, 2, 0},
		{"window=5 z+", nl, 24, 80, []string{":set window=5\r", "z+"}, nil, 5, 0},
		{"5 lines z+", seqLines("line %d", 5), 24, 80, []string{"z+"}, nil, 0, 0},
		{"99Gz+", nl, 24, 80, []string{"99Gz+"}, nil, 21, 0},
		{"98Gz+", nl, 24, 80, []string{"98Gz+"}, nil, 20, 0},
	})
}

// TestZCaretCount covers D035's [count]z^: nvi (v_z.c) puts the line at the
// bottom, then puts the line left on the top row (T) at the bottom, and the
// cursor goes to the first nonblank of T, as historic vi did. The count is
// clamped to the last line, a second count sizes the map, and T is the line
// of the top row even when only its later rows are on the screen.
func TestZCaretCount(t *testing.T) {
	r := strings.Repeat
	nl := seqLines("line %d", 100)
	five := seqLines("line %d", 5)
	ind := seqLines("    ind %d", 100)
	// Line i is (i % 4) * 80 + 10 columns: 1 to 4 rows at 80 columns.
	var wr []string
	for i := 1; i <= 100; i++ {
		l := fmt.Sprintf("w%d ", i)
		wr = append(wr, l+r("x", (i%4)*80+10-len(l)))
	}
	// Line 30 is 38 rows tall, line 10 15 rows: taller than half the map.
	tall := seqLines("t%d", 60)
	tall[29] = "  T30 " + r("y", 2994)
	med := seqLines("m%d", 60)
	med[9] = "  M10 " + r("z", 1194)
	w5 := ":set window=5\r"
	runScreenCases(t, []screenCase{
		{"3z^", nl, 24, 80, []string{"3z^"}, []string{"line 1"}, 0, 0},
		{"23z^", nl, 24, 80, []string{"23z^"}, []string{"line 1"}, 0, 0},
		{"24z^", nl, 24, 80, []string{"24z^"}, []string{"line 1"}, 1, 0},
		{"30z^", nl, 24, 80, []string{"30z^"}, []string{"line 1"}, 7, 0},
		{"45z^", nl, 24, 80, []string{"45z^"}, []string{"line 1"}, 22, 0},
		{"46z^", nl, 24, 80, []string{"46z^"}, []string{"line 2"}, 22, 0},
		{"50z^", nl, 24, 80, []string{"50z^"}, seqLines("line %d", 28)[5:], 22, 0},
		{"99z^", nl, 24, 80, []string{"99z^"}, []string{"line 55"}, 22, 0},
		{"100z^", nl, 24, 80, []string{"100z^"}, []string{"line 56"}, 22, 0},
		{"150z^", nl, 24, 80, []string{"150z^"}, []string{"line 56"}, 22, 0},
		{"70G50z^", nl, 24, 80, []string{"70G", "50z^"}, []string{"line 6"}, 22, 0},
		{"50z^j", nl, 24, 80, []string{"50z^j"}, []string{"line 7"}, 22, 0},
		// A second count: the map is that many rows.
		{"30z5^", nl, 24, 80, []string{"30z5^"},
			append(seqLines("line %d", 26)[21:], ""), 4, 0},
		{"50z5^", nl, 24, 80, []string{"50z5^"},
			append(seqLines("line %d", 46)[41:], ""), 4, 0},
		{"3z5^", nl, 24, 80, []string{"3z5^"}, []string{"line 1"}, 0, 0},
		{"8z5^", nl, 24, 80, []string{"8z5^"}, []string{"line 1"}, 3, 0},
		{"50z30^", nl, 24, 80, []string{"50z30^"}, []string{"line 6"}, 22, 0},
		{"50z0^", nl, 24, 80, []string{"50z0^"}, []string{"line 6"}, 22, 0},
		{"50z5^k", nl, 24, 80, []string{"50z5^k"}, []string{"line 42"}, 3, 0},
		// The window option.
		{"window=5 30z^", nl, 24, 80, []string{w5, "30z^"},
			append(seqLines("line %d", 26)[21:], ""), 4, 0},
		{"window=5 7z^", nl, 24, 80, []string{w5, "7z^"}, []string{"line 1"}, 2, 0},
		{"window=5 100z^", nl, 24, 80, []string{w5, "100z^"}, []string{"line 92"}, 4, 0},
		{"window=5 50z3^", nl, 24, 80, []string{w5, "50z3^"},
			[]string{"line 46", "line 47", "line 48", ""}, 2, 0},
		{"window=5 50z9^", nl, 24, 80, []string{w5, "50z9^"}, []string{"line 42"}, 4, 0},
		// A short file.
		{"5 lines 2z^", five, 24, 80, []string{"2z^"}, []string{"line 1"}, 0, 0},
		{"5 lines 9z^", five, 24, 80, []string{"9z^"}, []string{"line 1"}, 0, 0},
		// The cursor goes to the first nonblank.
		{"indented 50z^", ind, 24, 80, []string{"$50z^"}, []string{"    ind 6"}, 22, 4},
		// Wrapped lines: the map is filled by rows.
		{"wrapped 22z^", wr, 24, 80, []string{"22z^"}, []string{"w6 " + r("x", 77)}, 20, 0},
		{"wrapped 41z^", wr, 24, 80, []string{"41z^"},
			[]string{r("x", 80), r("x", 10), "w24 xxxxxx"}, 22, 0},
		{"wrapped 60z5^", wr, 24, 80, []string{"60z5^"},
			[]string{r("x", 10), "w59 " + r("x", 76), r("x", 80), r("x", 80), r("x", 10), ""}, 1, 0},
		{"wrapped nu 41z^", wr, 24, 80, []string{":set nu\r", "41z^"}, nil, 22, 8},
		// T taller than the screen: its first row is not on the screen after
		// the second fill, so the refresh brings it to the top.
		{"tall 31z^", tall, 24, 80, []string{"31z^"}, []string{"  T30 " + r("y", 74)}, 0, 2},
		{"tall 53z^", tall, 24, 80, []string{"53z^"},
			append(strings.Fields(r(r("y", 80)+" ", 21)), r("y", 40), "t31"), 22, 0},
		{"medium 18z^", med, 24, 80, []string{"18z^"},
			append(seqLines("m%d", 9)[1:], "  M10 "+r("z", 74)), 8, 2},
	})
}

// TestSplitHalfPage covers D032: a split screen's ^D / ^U size is half its
// text rows, rounded down (nvi vs_split defscroll = t_maxrows / 2).
func TestSplitHalfPage(t *testing.T) {
	text := strings.Join(seqLines("line %d", 60), "\n") + "\n"
	e, _, _ := newTestEngine(t, text)
	e.Resize(23, 80)
	other := filepath.Join(t.TempDir(), "b.txt")
	if err := os.WriteFile(other, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	keys(e, ":E "+other+"\r")
	if e.scr.rows != 11 {
		t.Fatalf("split: %d rows, want 11", e.scr.rows)
	}
	keys(e, "\x04")
	if e.scr.top != 6 {
		t.Errorf("split ^D: top %d, want 6", e.scr.top)
	}
	keys(e, "G\x15")
	if e.scr.top != 45 {
		t.Errorf("split G^U: top %d, want 45", e.scr.top)
	}
}
