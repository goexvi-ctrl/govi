package main

import (
	"bytes"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"govi/engine"
)

// Test files cannot use cgo, so the C types the exports take (C.longlong,
// C.int, C.char) are never named here: values of those types are made by
// conversion to the type of an export's result, and pointers to them by
// taking the address of such a value.

// as converts v to T, the type of like.
func as[T ~int32 | ~int64](like T, v int64) T { return T(v) }

// goStr copies and frees a string returned by an export.
func goStr[T ~int8 | ~uint8](p *T) string {
	if p == nil {
		return "<NULL>"
	}
	var b []byte
	for q := unsafe.Pointer(p); *(*byte)(q) != 0; q = unsafe.Add(q, 1) {
		b = append(b, *(*byte)(q))
	}
	any(GoviFree).(func(*T))(p) // T is C.char here
	return string(b)
}

// bridgeEditor registers an editor on a two-line file as a bridge handle and
// composes a 24x80 grid, as GoVi.app does before the first mouse event.
func bridgeEditor(t *testing.T) int64 {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("hello world\nsecond line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := &instance{fe: &host{}}
	in.eng = engine.New(in.fe, engine.Options{})
	if err := in.eng.SetStrOption("recdir", filepath.Join(dir, "rec")); err != nil {
		t.Fatal(err)
	}
	if err := in.eng.Open(path); err != nil {
		t.Fatal(err)
	}
	instMu.Lock()
	nextHandle++
	h := nextHandle
	insts[h] = in
	instMu.Unlock()
	hc := as(GoviTopLine(0), h)
	t.Cleanup(func() { GoviClose(hc) })
	GoviResize(hc, 24, 80)
	GoviCompose(hc, 24, 80)
	return h
}

// D440: GoviScreenLinearRangeText with a selection from the status line up
// and out past the right edge panicked ("makeslice: len out of range") and
// took every GoVi.app window down. Every export that takes cells, rows, pane
// indexes or caret ranges from the host is thrown out-of-range, negative and
// reversed input here. None may panic, and none may lean on the recover guard
// to survive it.
func TestBridgeOutOfRangeInput(t *testing.T) {
	h := as(GoviTopLine(0), bridgeEditor(t))
	ci := GoviRows(0) // a C.int to convert with
	before := recoveredPanics.Load()

	// The D440 selection itself, through the export GoVi.app calls on Cmd-C.
	if got := goStr(GoviScreenLinearRangeText(h, 5, 23, 81, 22)); !strings.HasPrefix(got, "\n") {
		t.Errorf("D440 copy = %q, want an empty first row then the status line", got)
	}

	vals := []int64{math.MinInt32, -81, -1, 0, 1, 5, 22, 23, 24, 79, 80, 81, math.MaxInt32}
	var l1, l2 = GoviTopLine(0), GoviTopLine(0)
	var c1, c2, rx, ry, rv = GoviRows(0), GoviRows(0), GoviRows(0), GoviRows(0), GoviRows(0)
	for _, x := range vals {
		for _, y := range vals {
			X, Y := as(ci, x), as(ci, y)
			goStr(GoviScreenLinearRangeText(h, X, Y, as(ci, 81), as(ci, 22)))
			goStr(GoviScreenLinearRangeText(h, as(ci, 5), as(ci, 23), X, Y))
			goStr(GoviScreenRangeText(h, X, Y, as(ci, 3), as(ci, 1)))
			goStr(GoviScreenRangeText(h, as(ci, 3), as(ci, 1), X, Y))
			GoviCellToPos(h, X, Y, &l1, &c1)
			GoviWordRange(h, X, Y, &l1, &c1, &l2, &c2)
			GoviLineRange(h, X, Y, &l1, &c1, &l2, &c2)
			GoviScreenToBuffer(h, X, Y, &l1, &c1)
			GoviPaneAt(h, X, Y, &rx)
			goStr(GoviTooltipAt(h, X, Y, &l1, &c1, &l2, &c2))
			// A screen selection with this corner is composed and drawn.
			GoviSetScreenSelection(h, 1, 1, X, Y, as(ci, 81), as(ci, 22))
			GoviCompose(h, 24, 80)
			GoviSelectionEditRange(h, &l1, &c1, &l2, &c2)
			GoviSetScreenSelection(h, 1, 0, X, Y, as(ci, -3), as(ci, 30))
			GoviCompose(h, 24, 80)
			GoviSelectionEditRange(h, &l1, &c1, &l2, &c2)
		}
		// Rows, pane indexes and buffer carets.
		X := as(ci, x)
		goStr(GoviRowText(h, X))
		goStr(GoviRowStyle(h, X))
		GoviPaneGeom(h, X, &rx, &ry, &c1, &c2, &rv)
		GoviPaneScrollInfo(h, X, &l1, &l2, &c1, &c2)
		GoviPaneBelow(h, X)
		GoviPaneRight(h, X)
		GoviPaneScrollBy(h, X, X)
		GoviPaneSetTop(h, X, as(l1, x))
		GoviPaneFocus(h, X)
		GoviDragDividerRows(h, X, X)
		GoviDragDividerCols(h, X, X)
		goStr(GoviLineText(h, as(l1, x)))
		for _, col := range vals {
			L, C := as(l1, x), as(ci, col)
			GoviPosToCell(h, L, C, &rx, &ry, &rv)
			goStr(GoviRangeText(h, L, C, as(l1, 2), as(ci, 3)))
			goStr(GoviRangeText(h, as(l1, 2), as(ci, 3), L, C))
		}
	}
	GoviSetScreenSelection(h, 0, 0, 0, 0, 0, 0)

	// Mutating exports clamp too: deleting a bogus range around everything
	// empties the buffer rather than deleting lines that are not there.
	GoviDeleteRange(h, as(l1, math.MinInt64), as(ci, -1), as(l1, math.MaxInt64), as(ci, math.MaxInt32))
	if got := goStr(GoviLineText(h, 1)); got != "" {
		t.Errorf("after deleting everything line 1 = %q", got)
	}
	GoviReplaceText(h, as(l1, 99), as(ci, 99), as(l1, -99), as(ci, -99), nil)
	GoviMoveCursor(h, as(l1, math.MaxInt64), as(ci, math.MinInt32))

	// Grid sizes the host may send while a window is being laid out.
	for _, r := range []int64{math.MinInt32, -1, 0, 1, 2} {
		GoviResize(h, as(ci, r), as(ci, r))
		GoviCompose(h, as(ci, r), as(ci, r))
		goStr(GoviScreenLinearRangeText(h, 5, 23, 81, 22))
		goStr(GoviRowText(h, 0))
	}

	if n := recoveredPanics.Load() - before; n != 0 {
		t.Errorf("%d panics were recovered: some input is not handled", n)
	}
}

// A query export that panics anyway answers empty and logs the panic with
// its stack; the process (every other window) carries on.
func TestRecoverQuery(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	before := recoveredPanics.Load()

	out := func() (out string) {
		defer recoverQuery("GoviTest", func() { out = "fallback" })
		var s []int
		_ = s[3] // index out of range
		return "unreachable"
	}()
	if out != "fallback" {
		t.Errorf("result = %q, want the fallback", out)
	}
	if n := recoveredPanics.Load() - before; n != 1 {
		t.Errorf("recoveredPanics went up by %d, want 1", n)
	}
	if s := buf.String(); !strings.Contains(s, "GoviTest: recovered from panic: runtime error: index out of range") ||
		!strings.Contains(s, "goroutine") {
		t.Errorf("log = %q, want the export name, the panic and a stack", s)
	}

	// No panic: the fallback does not run and nothing is logged.
	buf.Reset()
	out = func() (out string) {
		defer recoverQuery("GoviTest", func() { out = "fallback" })
		return "answer"
	}()
	if out != "answer" || buf.Len() != 0 {
		t.Errorf("result = %q, log %q; want the answer and no log", out, buf.String())
	}
}
