package tcell

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// scribble overwrites every cell of the simulated terminal with marker, so a
// later Show reveals exactly which cells tcell redrew.
func scribble(sim tc.SimulationScreen, marker rune) {
	cells, _, _ := sim.GetContents() // the live front buffer, not a copy
	for i := range cells {
		cells[i].Runes = []rune{marker}
	}
}

// settle moves the cursor away and back, so the file-information message the
// engine shows after opening a file is replaced by the idle status line (a
// real change to the status row) before a test starts counting.
func settle(eng *engine.Engine) {
	eng.Input(engine.KeyEvent{Rune: 'j'})
	eng.Input(engine.KeyEvent{Rune: 'k'})
}

// redrawn lists the cells no longer holding marker.
func redrawn(sim tc.SimulationScreen, marker rune) []string {
	cells, w, _ := sim.GetContents()
	var out []string
	for i, c := range cells {
		if len(c.Runes) != 1 || c.Runes[0] != marker {
			out = append(out, fmt.Sprintf("(%d,%d)", i%w, i/w))
		}
	}
	return out
}

// TestCursorMoveRedrawsNoCells guards painting without Clear(): when only the
// cursor moves, tcell must not redraw any cell. (Clearing before each paint
// made every non-blank cell differ from its cleared value and redraw.)
func TestCursorMoveRedrawsNoCells(t *testing.T) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog\n", 30)
	eng, sim := setup(t, text, 80, 24)
	eng.RunEx("set number")
	settle(eng)
	const marker = '░'
	for _, k := range "jjjlllwwbkk$0" {
		scribble(sim, marker)
		eng.Input(engine.KeyEvent{Rune: k})
		if got := redrawn(sim, marker); len(got) != 0 {
			t.Fatalf("cursor-only key %q redrew %d cells, e.g. %v", k, len(got), got[:min(len(got), 5)])
		}
	}
}

// TestEditRedrawsOnlyChangedCells: deleting a character redraws the rest of
// that row and nothing else.
func TestEditRedrawsOnlyChangedCells(t *testing.T) {
	eng, sim := setup(t, "alpha beta\ngamma delta\nepsilon\n", 40, 6)
	settle(eng)
	const marker = '░'
	scribble(sim, marker)
	eng.Input(engine.KeyEvent{Rune: 'x'}) // "lpha beta"
	for _, c := range redrawn(sim, marker) {
		var x, y int
		fmt.Sscanf(c, "(%d,%d)", &x, &y)
		if y != 0 || x > len("alpha beta") {
			t.Errorf("x redrew %s, outside the edited text", c)
		}
	}
	if rows := rowsOf(t, sim); !strings.HasPrefix(rows[0], "lpha beta") {
		t.Errorf("row0 = %q, want \"lpha beta\"", rows[0])
	}
}

// TestPaintMatchesAcrossOverlays: switching between the buffer, an ex-output
// overlay and back leaves exactly what a from-scratch paint would show, now
// that frames are no longer cleared first.
func TestPaintMatchesAcrossOverlays(t *testing.T) {
	text := strings.Repeat("some text on a line\n", 20)
	eng, sim := setup(t, text, 30, 10)
	eng.RunEx("set number")
	for _, k := range ":set all\r" {
		if k == '\r' {
			eng.Input(engine.KeyEvent{Key: engine.KeyEnter})
		} else {
			eng.Input(engine.KeyEvent{Rune: k})
		}
	}
	during := rowsOf(t, sim)
	eng.Input(engine.KeyEvent{Key: engine.KeyEnter}) // dismiss
	after := rowsOf(t, sim)

	// A fresh frontend painting the same engine state from a blank screen.
	fresh := tc.NewSimulationScreen("")
	fe2, err := NewWithScreen(fresh)
	if err != nil {
		t.Fatal(err)
	}
	fresh.SetSize(30, 10)
	eng.WithView(func(v engine.View) { fe2.paintNow(v) })
	want := rowsOf(t, fresh)
	for y := range want {
		if after[y] != want[y] {
			t.Errorf("row %d after overlay = %q, want %q (overlay showed %q)", y, after[y], want[y], during[y])
		}
	}
}

// fakeTty is an in-memory tcell.Tty that records everything written to it, so a
// test can run the real terminfo screen and count the bytes a paint sends.
type fakeTty struct {
	mu      sync.Mutex
	out     bytes.Buffer
	w, h    int
	drained chan struct{}
}

func newFakeTty(w, h int) *fakeTty { return &fakeTty{w: w, h: h} }

func (t *fakeTty) Start() error {
	t.mu.Lock()
	t.drained = make(chan struct{})
	t.mu.Unlock()
	return nil
}

func (t *fakeTty) Drain() error {
	t.mu.Lock()
	if t.drained != nil {
		select {
		case <-t.drained:
		default:
			close(t.drained)
		}
	}
	t.mu.Unlock()
	return nil
}

func (t *fakeTty) Stop() error            { return nil }
func (t *fakeTty) Close() error           { return t.Drain() }
func (t *fakeTty) NotifyResize(cb func()) {}
func (t *fakeTty) WindowSize() (tc.WindowSize, error) {
	return tc.WindowSize{Width: t.w, Height: t.h}, nil
}

// Read blocks until the screen drains the tty: there is no keyboard.
func (t *fakeTty) Read(p []byte) (int, error) {
	t.mu.Lock()
	d := t.drained
	t.mu.Unlock()
	<-d
	return 0, io.EOF
}

func (t *fakeTty) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.out.Write(p)
}

// take returns and clears what has been written so far.
func (t *fakeTty) take() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.out.String()
	t.out.Reset()
	return s
}

// setupTty runs the frontend on tcell's real terminfo screen (xterm-256color,
// UTF-8) over a fakeTty.
func setupTty(t *testing.T, content string, w, h int) (*engine.Engine, *fakeTty) {
	t.Helper()
	eng, tty, _ := setupTtyFrontend(t, content, w, h)
	return eng, tty
}

func setupTtyFrontend(t *testing.T, content string, w, h int) (*engine.Engine, *fakeTty, *Frontend) {
	t.Helper()
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("LINES", "")
	t.Setenv("COLUMNS", "")
	ti, err := tc.LookupTerminfo("xterm-256color")
	if err != nil {
		t.Skipf("no xterm-256color terminfo: %v", err)
	}
	tty := newFakeTty(w, h)
	scr, err := tc.NewTerminfoScreenFromTtyTerminfo(tty, ti)
	if err != nil {
		t.Fatal(err)
	}
	fe, err := NewWithScreen(scr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fe.Close)
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	eng := newTestEngine(t, fe)
	fe.Attach(eng)
	if err := eng.Open(path); err != nil {
		t.Fatal(err)
	}
	eng.Resize(textRows(h), w)
	return eng, tty, fe
}

// TestCursorMoveBytes bounds what a cursor-only keystroke sends to a real
// terminal: the frame's fixed overhead and a cursor address, not the screen's
// text (which was about 23 KB per key at 60x200 when every paint cleared).
func TestCursorMoveBytes(t *testing.T) {
	text := strings.Repeat(strings.Repeat("lorem ipsum dolor sit amet ", 6)+"\n", 100)
	eng, tty := setupTty(t, text, 200, 60)
	first := tty.take()
	settle(eng)
	tty.take()
	if len(first) < 5000 {
		t.Fatalf("initial paint sent only %d bytes; the screen text should be in it", len(first))
	}
	total := 0
	keys := "jjjjjkkkkkllllllhhhhhhwwwbbb"
	for _, k := range keys {
		eng.Input(engine.KeyEvent{Rune: k})
		out := tty.take()
		total += len(out)
		if len(out) > 64 {
			t.Fatalf("cursor-only key %q sent %d bytes: %q", k, len(out), out)
		}
	}
	t.Logf("initial paint %d bytes; %d cursor keys sent %d bytes (%.1f per key)",
		len(first), len(keys), total, float64(total)/float64(len(keys)))
}

// TestWideGlyphNotErased: with a wide glyph at the end of a row, no paint may
// address the glyph's right-hand column (to erase it, or draw a space there),
// and a following cursor-only paint must not touch the row at all.
func TestWideGlyphNotErased(t *testing.T) {
	// Row 1 (1-based): "ab" then 日 in columns 3-4 (1-based), rest blank.
	eng, tty := setupTty(t, "ab日\nxyz\n", 20, 5)
	first := tty.take()
	settle(eng)
	first += tty.take()
	if !strings.Contains(first, "日") {
		t.Fatalf("initial paint did not draw the wide glyph: %q", first)
	}
	cont := "\x1b[1;4H" // cursor address of the continuation column
	if strings.Contains(first, cont) {
		t.Fatalf("initial paint addressed the wide glyph's right half: %q", first)
	}
	for _, k := range "jkjk" {
		eng.Input(engine.KeyEvent{Rune: k})
		out := tty.take()
		if strings.Contains(out, cont) || strings.Contains(out, "\x1b[K") || strings.Contains(out, "日") {
			t.Fatalf("cursor-only key %q redrew or erased the wide glyph's row: %q", k, out)
		}
	}
	// Replacing the glyph by a narrow character draws the freed column.
	eng.Input(engine.KeyEvent{Rune: '$'})
	tty.take()
	eng.Input(engine.KeyEvent{Rune: 'r'})
	eng.Input(engine.KeyEvent{Rune: 'Z'})
	out := tty.take()
	if !strings.Contains(out, "Z") {
		t.Fatalf("replacing the wide glyph did not draw Z: %q", out)
	}
}
