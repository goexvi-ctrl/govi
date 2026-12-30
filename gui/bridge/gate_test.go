package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"govi/engine"
)

// D441: GoVi.app reached an engine while it ran a command. On macOS the
// tooltip timer fired in the ^C pump and called GoviTooltipAt -> WithView
// while :g ran on the window's queue (a data race; run these with -race).
// On iOS the engine's interrupt poll pumps the run loop, and a tab's close
// button called GoviClose inside a running :g (the buffer read back empty).

// gateLines is the size of the test buffer: enough for :g/xx/s//yy/ to run
// for a while (the interrupt poll fires at most every 25ms).
const gateLines = 100000

// gateEditor registers an editor on a gateLines-line file ("xx 1", "xx 2",
// ...) as a bridge handle, with a tooltip file defining "xx", and composes a
// 24x80 grid. It returns the handle, its instance, and the file's path.
func gateEditor(t *testing.T) (int64, *instance, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	var b strings.Builder
	for i := 1; i <= gateLines; i++ {
		fmt.Fprintf(&b, "xx %d\n", i)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	tipfile := filepath.Join(dir, "tips")
	if err := os.WriteFile(tipfile, []byte("xx\n    the xx tip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := &instance{fe: &host{}}
	in.eng = engine.New(in.fe, engine.Options{})
	for _, o := range [][2]string{{"recdir", filepath.Join(dir, "rec")}, {"tooltipfile", tipfile}} {
		if err := in.eng.SetStrOption(o[0], o[1]); err != nil {
			t.Fatal(err)
		}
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
	return h, in, path
}

// typeColon types ":cmd" (without the Enter that runs it).
func typeColon(h int64, cmd string) {
	hc := as(GoviTopLine(0), h)
	ci := GoviRows(0)
	for _, r := range ":" + cmd {
		GoviKeyRune(hc, as(ci, int64(r)), 0)
	}
}

// pressEnter feeds the Enter key, which runs a typed colon command.
func pressEnter(h int64) {
	GoviKeySpecial(as(GoviTopLine(0), h), as(GoviRows(0), 2), 0)
}

// setPollHook installs f as the host's interrupt poll for the test.
func setPollHook(t *testing.T, f func()) {
	t.Helper()
	pollHook = f
	t.Cleanup(func() { pollHook = nil })
}

// checkSubstituted fails unless the buffer holds the gateLines lines with
// xx replaced by yy, read through the engine.
func checkSubstituted(t *testing.T, in *instance) {
	t.Helper()
	in.eng.WithView(func(v engine.View) {
		if n := v.LineCount(); n != gateLines {
			t.Errorf("line count = %d, want %d", n, gateLines)
			return
		}
		for _, l := range []int64{1, gateLines / 2, gateLines} {
			if got, want := string(v.Line(l).Text), fmt.Sprintf("yy %d", l); got != want {
				t.Errorf("line %d = %q, want %q", l, got, want)
			}
		}
	})
}

// macOS: a long :g runs on one goroutine (the window's engine queue) while
// another (the main thread's timers: tooltip, title, repaint) keeps calling
// the query exports. The queries must not touch the engine while the command
// runs -- they answer from what they last knew -- and the command must come
// out whole. Under -race the unguarded bridge reported a data race here.
func TestGateQueriesDuringCommand(t *testing.T) {
	h, in, _ := gateEditor(t)
	hc := as(GoviTopLine(0), h)
	ci := GoviRows(0)
	lc := GoviTopLine(0)
	if n := GoviLineCount(hc); n != gateLines {
		t.Fatalf("GoviLineCount = %d", n)
	}
	if tip := goStr(GoviTooltipAt(hc, 0, 0, &lc, &ci, &lc, &ci)); tip != "the xx tip" {
		t.Fatalf("tooltip before the command = %q", tip)
	}
	typeColon(h, "g/xx/s//yy/")
	refused := refusedCalls.Load()

	done := make(chan struct{})
	go func() {
		defer close(done)
		pressEnter(h) // the command, on the "engine queue"
	}()
	var busyAnswers, rounds int
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		rounds++
		var l1, l2 = GoviTopLine(0), GoviTopLine(0)
		var c1, c2 = GoviRows(0), GoviRows(0)
		tip := goStr(GoviTooltipAt(hc, 0, 0, &l1, &c1, &l2, &c2))
		if tip == "" {
			busyAnswers++
		}
		GoviModified(hc)
		if n := GoviLineCount(hc); n != gateLines {
			t.Errorf("GoviLineCount during the command = %d", n)
		}
		goStr(GoviTitle(hc))
		goStr(GoviModeLabel(hc))
		GoviCompose(hc, 24, 80)
		goStr(GoviRowText(hc, 0))
		GoviCursorX(hc)
		GoviScreenToBuffer(hc, 0, 0, &l1, &c1)
		var a, b, c, d, e = GoviRows(0), GoviRows(0), GoviRows(0), GoviRows(0), GoviRows(0)
		GoviPaneGeom(hc, 0, &a, &b, &c, &d, &e)
		GoviTakeBell(hc)
		GoviMapPending(hc)
		goStr(GoviLineText(hc, 1))
		time.Sleep(time.Millisecond)
	}
	if busyAnswers == 0 || refusedCalls.Load() == refused {
		t.Fatalf("no query overlapped the command (%d rounds); make the buffer bigger", rounds)
	}
	checkSubstituted(t, in)
	if tip := goStr(GoviTooltipAt(hc, 0, 0, &lc, &ci, &lc, &ci)); tip != "" {
		t.Errorf("tooltip after the command = %q, want none (the word is yy now)", tip)
	}
	if GoviModified(hc) != 1 {
		t.Error("buffer not modified after the command")
	}
}

// A command waits for a query running on another thread (macOS: the main
// thread composing while the queue starts the next key) instead of being
// dropped.
func TestGateCommandWaitsForQuery(t *testing.T) {
	h, in, _ := gateEditor(t)
	hc := as(GoviTopLine(0), h)
	if !in.beginQuery() {
		t.Fatal("beginQuery on an idle engine failed")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		GoviMoveCursor(hc, 5, 1)
	}()
	select {
	case <-done:
		t.Fatal("the command did not wait for the query")
	case <-time.After(50 * time.Millisecond):
	}
	in.end()
	<-done
	in.eng.WithView(func(v engine.View) {
		if c := v.Cursor(); c.Line != 5 || c.Col != 1 {
			t.Errorf("cursor = %v, want 5:1 (the command was dropped)", c)
		}
	})
}

// iOS: Save (and other input) from inside the command's interrupt poll is
// refused, so a half-done buffer is never written; a resize is applied when
// the command ends; queries answer without touching the engine. Afterwards
// the buffer is whole and saves.
func TestGateSaveDuringCommand(t *testing.T) {
	h, in, path := gateEditor(t)
	hc := as(GoviTopLine(0), h)
	ci := GoviRows(0)
	orig, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var roff, coff, rows0, cols0, act = ci, ci, ci, ci, ci
	if GoviPaneGeom(hc, 0, &roff, &coff, &rows0, &cols0, &act) == 0 {
		t.Fatal("no pane 0")
	}
	GoviLineCount(hc) // remembered for the busy answer below

	var polls, saves atomic.Int32
	setPollHook(t, func() {
		if polls.Add(1) > 1 {
			return
		}
		if GoviSave(hc, nil) != 1 {
			t.Error("GoviSave during the command did not fail")
		}
		saves.Add(1)
		if b, _ := os.ReadFile(path); string(b) != string(orig) {
			t.Error("GoviSave during the command wrote the file")
		}
		GoviKeyRune(hc, as(ci, 'x'), 0) // dropped, not run inside the command
		GoviResize(hc, 30, 90)          // applied when the command ends
		if GoviModified(hc) != 1 {
			t.Error("GoviModified during the command is not 1")
		}
		if n := GoviLineCount(hc); n != gateLines {
			t.Errorf("GoviLineCount during the command = %d, want the remembered %d", n, gateLines)
		}
		var l1, c1 = GoviTopLine(0), ci
		if tip := goStr(GoviTooltipAt(hc, 0, 0, &l1, &c1, &l1, &c1)); tip != "" {
			t.Errorf("tooltip during the command = %q", tip)
		}
	})
	typeColon(h, "g/xx/s//yy/")
	pressEnter(h)
	if saves.Load() != 1 {
		t.Fatalf("the poll never ran (%d polls); make the buffer bigger", polls.Load())
	}
	checkSubstituted(t, in)
	if GoviPaneGeom(hc, 0, &roff, &coff, &rows0, &cols0, &act) == 0 || cols0 != 90 {
		t.Errorf("pane width after the command = %d, want 90 (the resize was lost)", cols0)
	}
	if GoviSave(hc, nil) != 0 {
		t.Fatal("GoviSave after the command failed")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != gateLines || lines[0] != "yy 1" || lines[gateLines-1] != fmt.Sprintf("yy %d", gateLines) {
		t.Errorf("saved file: %d lines, first %q", len(lines), lines[0])
	}
}

// iOS: GoviClose from inside the command's interrupt poll (the tab's close
// button) invalidates the handle at once but closes the engine only when the
// command is done, so the command finishes over an intact buffer.
func TestGateCloseDuringCommand(t *testing.T) {
	h, in, _ := gateEditor(t)
	hc := as(GoviTopLine(0), h)

	var polls, closes, pollsAfterClose atomic.Int32
	closed := false
	setPollHook(t, func() {
		n := polls.Add(1)
		if closed {
			if closes.Load() != 0 {
				t.Error("the engine was closed while the command ran")
			}
			pollsAfterClose.Add(1)
			return
		}
		if n == 1 {
			GoviClose(hc)
			closed = true
			if get(hc) != nil {
				t.Error("the handle is still valid after GoviClose")
			}
		}
	})
	prev := closeHook
	closeHook = func(c *instance) {
		if c != in {
			return
		}
		closes.Add(1)
		checkSubstituted(t, c) // the engine is whole when it is closed
	}
	t.Cleanup(func() { closeHook = prev })

	typeColon(h, "g/xx/s//yy/")
	pressEnter(h)
	if !closed {
		t.Fatalf("the poll never ran (%d polls); make the buffer bigger", polls.Load())
	}
	if closes.Load() != 1 {
		t.Fatalf("the engine was closed %d times after the command, want 1", closes.Load())
	}
	if pollsAfterClose.Load() == 0 {
		t.Log("no poll after the close request (the command ended at once)")
	}
	// The handle is gone: later calls are no-ops, not crashes.
	pressEnter(h)
	GoviCompose(hc, 24, 80)
	if GoviClose(hc); closes.Load() != 1 {
		t.Error("a second GoviClose closed the engine again")
	}
}

// D552: a command whose output fills the screen waits between two calls into
// the bridge, which a serial queue may make on different threads.
func TestPagedCommandAcrossThreads(t *testing.T) {
	h, in, _ := gateEditor(t)
	hc := as(GoviTopLine(0), h)
	ci := GoviRows(0)
	// Each call comes in on a thread of its own.
	onThread := func(f func()) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			runtime.LockOSThread() // never unlocked: the thread ends with it
			f()
		}()
		<-done
	}
	onThread(func() { typeColon(h, "g/xx/s//yy/p") })
	onThread(func() { pressEnter(h) })
	for i := 0; i < 3; i++ {
		if !in.eng.Paused() {
			t.Fatalf("not waiting at page %d", i+1)
		}
		onThread(func() { GoviKeyRune(hc, as(ci, ' '), 0) })
	}
	onThread(func() { GoviKeyRune(hc, as(ci, 'q'), 0) })
	if in.eng.Paused() {
		t.Fatal("still waiting after q")
	}
	n := 0
	in.eng.WithView(func(v engine.View) {
		for l := int64(1); l <= 200; l++ {
			if strings.HasPrefix(string(v.Line(l).Text), "yy") {
				n++
			}
		}
	})
	if n < 80 || n > 120 {
		t.Errorf("%d lines changed after four pages of 24 rows", n)
	}
}
