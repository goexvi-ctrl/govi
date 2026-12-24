package engine

import (
	"errors"
	"strings"
	"testing"
)

// Stage 2: the CPU-bound loops (search, :s, :g/:v) must observe the interrupt
// flag and abort with errInterrupted, leaving any work already done in place.
// These tests set the flag before invoking the operation via exExecute (which,
// unlike Input, does not clear it), so the loop aborts on its first check.

func TestInterruptAbortsSubstitute(t *testing.T) {
	e, _, _ := newTestEngine(t, "aaa\naaa\naaa\n")
	// Control: without an interrupt the substitution runs.
	if err := e.exExecute("%s/a/b/g"); err != nil {
		t.Fatalf("control substitute: %v", err)
	}
	if got := string(e.scr.lineRunes(1)); got != "bbb" {
		t.Fatalf("control substitute did not run: %q", got)
	}

	e2, _, _ := newTestEngine(t, "aaa\naaa\naaa\n")
	e2.Interrupt()
	err := e2.exExecute("%s/a/b/g")
	if !errors.Is(err, errInterrupted) {
		t.Fatalf("interrupted substitute err = %v, want errInterrupted", err)
	}
	if got := string(e2.scr.lineRunes(1)); got != "aaa" {
		t.Fatalf("substitute ran despite interrupt: %q", got)
	}
}

func TestInterruptAbortsGlobal(t *testing.T) {
	e, _, _ := newTestEngine(t, "x1\nx2\nx3\n")
	e.Interrupt()
	err := e.exExecute("g/x/d")
	if !errors.Is(err, errInterrupted) {
		t.Fatalf("interrupted global err = %v, want errInterrupted", err)
	}
	if e.scr.lineCount() != 3 {
		t.Fatalf("global deleted lines despite interrupt: count=%d", e.scr.lineCount())
	}
}

// TestGlobalIsOneUndoUnit covers CORNERS B-9: a :g runs as a single undo unit,
// so one u reverts every line it changed. The interrupt path shares this change
// group (it returns errInterrupted inside the same beginChange/endChange), so a
// ^C-interrupted :g keeps its partial changes and they undo as one unit too --
// matching nvi ex_global.c.
func TestGlobalIsOneUndoUnit(t *testing.T) {
	e, _, _ := newTestEngine(t, "x1\ny\nx2\nz\nx3\n")
	if err := e.exExecute("g/x/d"); err != nil {
		t.Fatal(err)
	}
	if got := bufText(e); got != "y\nz" {
		t.Fatalf("after g/x/d: %q", got)
	}
	drive(e, "u")
	if got := bufText(e); got != "x1\ny\nx2\nz\nx3" {
		t.Fatalf("one u after :g restored %q, want all lines back", got)
	}
}

func TestInterruptAbortsSearch(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	e.Interrupt()
	err := e.startSearch("three", searchFwd)
	if !errors.Is(err, errInterrupted) {
		t.Fatalf("interrupted search err = %v, want errInterrupted", err)
	}
	// A genuine miss (no interrupt) still reports not-found, not "Interrupted".
	e2, _, _ := newTestEngine(t, "one\ntwo\n")
	err = e2.startSearch("zzz", searchFwd)
	if err == nil || errors.Is(err, errInterrupted) {
		t.Fatalf("miss err = %v, want a not-found error", err)
	}
}

// A ^C stops a put with a count after the copy in progress (nvi v_put.c): the
// copies made stay, as one undo step, and the put is not the dot command (S8
// of the 2026-12-24 stress test).
func TestInterruptStopsCountedPut(t *testing.T) {
	for _, c := range []struct{ yank, put, want string }{
		{"\"ayy", "p", "one\nzone\ntwo"},
		{"\"ayy", "P", "zone\none\ntwo"},
		{"\"ayl", "p", "ozne\ntwo"},
	} {
		e, _, _ := newTestEngine(t, "zone\ntwo\n")
		drive(e, c.yank+"x\"a5")
		e.Interrupt()
		drive(e, c.put)
		if got := bufText(e); got != c.want {
			t.Errorf("%s5%s with a ^C: %q, want %q", c.yank, c.put, got, c.want)
		}
		if e.scr.msg != "Interrupted" {
			t.Errorf("%s: message %q", c.put, e.scr.msg)
		}
		drive(e, "u")
		if got := bufText(e); got != "one\ntwo" {
			t.Errorf("%s, then u: %q", c.put, got)
		}

		e, _, _ = newTestEngine(t, "zone\ntwo\n")
		drive(e, c.yank+"x\"a5")
		e.Interrupt()
		drive(e, c.put+"G0.") // the x again
		if got, want := bufText(e), strings.TrimSuffix(c.want, "two")+"wo"; got != want {
			t.Errorf("%s, then G0.: %q, want %q: the x repeated", c.put, got, want)
		}
	}
}
