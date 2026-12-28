package main

import (
	"os"
	"path/filepath"
	"testing"

	"govi/engine"
	"govi/engine/register"
)

// bufTab is a tab on a small file, not yet in a window.
func bufTab(t *testing.T) *instance {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("text\n"), 0o644); err != nil {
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
	t.Cleanup(func() { in.eng.Close() })
	return in
}

func yank(in *instance, s string) {
	in.eng.Registers().StoreYank('a', register.Chars([]rune(s)))
}

func wantBuf(t *testing.T, what string, in *instance, want string) {
	t.Helper()
	got := ""
	if x := in.eng.Registers().Get('a'); !x.Empty() {
		got = string(x.Lines[0].Unpack())
	}
	if got != want {
		t.Errorf("%s: buffer a = %q, want %q", what, got, want)
	}
}

func freshWindows(t *testing.T) {
	windows, appBuffers = map[int64]*tabWindow{}, nil
	t.Cleanup(func() { windows, appBuffers = map[int64]*tabWindow{}, nil })
}

func TestTabsShareTheirWindowsBuffers(t *testing.T) {
	freshWindows(t)
	a, b, c := bufTab(t), bufTab(t), bufTab(t)
	arrangeTabs([]tabPlace{{a, 1}})
	yank(a, "one")
	arrangeTabs([]tabPlace{{a, 1}, {b, 1}, {c, 2}})
	wantBuf(t, "new tab", b, "one")
	wantBuf(t, "new window", c, "")
	yank(b, "two")
	wantBuf(t, "other tab", a, "two")
	wantBuf(t, "other window", c, "")
}

func TestTabMovedToAWindowUsesItsBuffers(t *testing.T) {
	freshWindows(t)
	a, b, c := bufTab(t), bufTab(t), bufTab(t)
	arrangeTabs([]tabPlace{{a, 1}, {b, 1}, {c, 2}})
	yank(a, "first")
	yank(c, "second")
	// Listed first, so the window is not taken for the newcomer's.
	arrangeTabs([]tabPlace{{b, 2}, {a, 1}, {c, 2}})
	wantBuf(t, "moved tab", b, "second")
	wantBuf(t, "tab already there", c, "second")
	wantBuf(t, "tab left behind", a, "first")
}

func TestTabTornOffTakesACopy(t *testing.T) {
	freshWindows(t)
	a, b := bufTab(t), bufTab(t)
	arrangeTabs([]tabPlace{{a, 1}, {b, 1}})
	yank(a, "shared")
	arrangeTabs([]tabPlace{{b, 2}, {a, 1}})
	wantBuf(t, "torn off", b, "shared")
	yank(b, "own")
	wantBuf(t, "left behind", a, "shared")
	// And back: the window's buffers, not the ones it had meanwhile.
	arrangeTabs([]tabPlace{{b, 1}, {a, 1}})
	wantBuf(t, "dragged back", b, "shared")
	if len(windows) != 1 {
		t.Errorf("%d windows remembered, want 1", len(windows))
	}
}

// A window's number may be used again once the window is gone, and may change
// while its tabs stay together.
func TestWindowNumbersAreNotTrusted(t *testing.T) {
	freshWindows(t)
	a, b, c := bufTab(t), bufTab(t), bufTab(t)
	arrangeTabs([]tabPlace{{a, 1}, {b, 2}})
	yank(a, "a's")
	yank(b, "b's")
	arrangeTabs([]tabPlace{{a, 2}, {b, 2}, {c, 1}})
	wantBuf(t, "a new tab in window 1's old number", c, "")
	wantBuf(t, "moved", a, "b's")

	arrangeTabs([]tabPlace{{a, 7}, {b, 7}})
	yank(a, "together")
	wantBuf(t, "renumbered window", b, "together")
}

// The tabs of a :gui session carry the terminal's buffers. They keep them in a
// window of their own and take the window's when they join one.
func TestGuiSessionBuffers(t *testing.T) {
	freshWindows(t)
	term := bufTab(t)
	yank(term, "terminal")
	s := term.eng.Session()
	session := func() *instance {
		in := bufTab(t)
		if err := in.eng.ApplySession(s, 0); err != nil {
			t.Fatal(err)
		}
		return in
	}

	first := session()
	arrangeTabs([]tabPlace{{first, 1}})
	wantBuf(t, "session in a new window", first, "terminal")
	second := session()
	arrangeTabs([]tabPlace{{first, 1}, {second, 1}})
	yank(second, "later")
	wantBuf(t, "the session's other tab", first, "later")

	third := session()
	arrangeTabs([]tabPlace{{first, 1}, {second, 1}, {third, 1}})
	wantBuf(t, "session joining a window", third, "later")
	wantBuf(t, "the window it joined", first, "later")
}

func TestAppBuffersOutliveTheTabs(t *testing.T) {
	freshWindows(t)
	a, b := bufTab(t), bufTab(t)
	put := func(in *instance) int64 {
		instMu.Lock()
		defer instMu.Unlock()
		nextHandle++
		insts[nextHandle] = in
		return nextHandle
	}
	ha := put(a)
	GoviShareAppBuffers(as(GoviTopLine(0), ha))
	yank(a, "kept")
	GoviClose(as(GoviTopLine(0), ha))
	hb := put(b)
	GoviShareAppBuffers(as(GoviTopLine(0), hb))
	wantBuf(t, "tab opened after the last closed", b, "kept")
	GoviClose(as(GoviTopLine(0), hb))
}
