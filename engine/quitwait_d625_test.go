package engine

import (
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// D625: a command line that prints more than one line and quits waits for a
// key first, as nvi does; the host does not see the quit until then. The
// results are nvi's.
func TestQuitWaitsForOutputD625(t *testing.T) {
	const text = "l1\nl2\nl3\nl4\n"
	for _, tc := range []struct {
		keys, answer string
		page         []string // nil: exits at once
		file         string
	}{
		{":1,3p|q\r", " ", []string{"l1", "l2", "l3"}, text},
		{":1,3p|q\r", "q", []string{"l1", "l2", "l3"}, text},
		{":1,3p|q\r", ":", []string{"l1", "l2", "l3"}, text}, // no more ex commands
		{":1,3p|q\r", "\x03", []string{"l1", "l2", "l3"}, text},
		{"x:1,2p|q!\r", " ", []string{"1", "l2"}, text},
		{"x:1,2p|q|zzz\r", " ", nil, ""}, // refused
		{":1p|2p|x\r", " ", []string{"l1", "l2"}, text},
		{":map X :1,2p\x16\x16|q\x16\x16\x16\r\rX", " ", []string{"l1", "l2"}, text},
		{":map X :1,2p\x16\x16|q\x16\x16\x16\rj\rX", "", nil, text},  // the j answers
		{":1,3p\r:q\r", " ", []string{"l1", "l2", "l3", ":q"}, text}, // the output is still there
		{":1p|q\r", "", nil, text},
		{":set ts?|q\r", "", nil, text},
		{":q\r", "", nil, text},
	} {
		e, _, path := newTestEngine(t, text)
		e.Resize(10, 80)
		drive(e, tc.keys)
		if tc.file == "" {
			if drive(e, tc.answer); e.ShouldQuit() {
				t.Errorf("%q quit", tc.keys)
			}
			continue
		}
		if tc.page != nil {
			if e.ShouldQuit() {
				t.Errorf("%q quit without a wait", tc.keys)
				continue
			}
			if got := areaText(e); !slices.Equal(got, tc.page) {
				t.Errorf("%q shows %q, want %q", tc.keys, got, tc.page)
			}
			if p := e.scr.marea; p.pages[p.cur].prompt != promptContinue {
				t.Errorf("%q: prompt %q", tc.keys, p.pages[p.cur].prompt)
			}
			drive(e, tc.answer)
		}
		if !e.ShouldQuit() {
			t.Errorf("%q then %q: still running", tc.keys, tc.answer)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != tc.file {
			t.Errorf("%q: file %q, %v", tc.keys, b, err)
		}
	}
}

// D625: q at a full screen in the middle ends the output and the rest of the
// line, the quit with it; the key at the last page ends the editor.
func TestQuitAfterPagesD625(t *testing.T) {
	text := strings.Repeat("x\n", 30)
	e, _, _ := newTestEngine(t, text)
	drive(e, ":1,15p|q\r")
	drive(e, "q")
	if e.ShouldQuit() || e.Paused() {
		t.Error("q at [q to quit] should stay in the editor")
	}
	e, _, _ = newTestEngine(t, text)
	drive(e, ":1,15p|q\r")
	drive(e, " ")
	if e.ShouldQuit() || !e.Paused() {
		t.Error("no wait at the last page")
	}
	if drive(e, " "); !e.ShouldQuit() {
		t.Error("still running after the last page")
	}
}

// D625: a signal at that prompt, or the host closing the window, ends the
// editor. A command the host runs does not wait.
func TestQuitWaitEndsD625(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\n")
	drive(e, ":1,2p|q\r")
	if e.OnSignal(syscall.SIGTERM); !e.ShouldQuit() {
		t.Error("SIGTERM: still running")
	}
	e, _, _ = newTestEngine(t, "a\nb\n")
	drive(e, ":1,2p|q\r")
	if e.endPaused(); !e.ShouldQuit() {
		t.Error("endPaused: still running")
	}
	e, _, _ = newTestEngine(t, "a\nb\n")
	if mustEx(t, e, "1,2p|q"); !e.ShouldQuit() {
		t.Error("RunEx waits")
	}
}
