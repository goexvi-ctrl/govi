package engine

import (
	"strings"
	"testing"
)

// D342: a ^C at the startup "Press Enter to continue" prompt ends the wait
// and leaves nvi's interrupt flag set (common/main.c, common/key.c
// G_INTERRUPTED). The first screen shows no file status line; the first vi
// command runs and then vi reports "Interrupted" (vi/vi.c gc_err_noflush);
// later commands do not.
func TestStartupInterrupted(t *testing.T) {
	start := func(t *testing.T) (*Engine, *captureFrontend) {
		t.Helper()
		e, fe, _ := newTestEngine(t, "one\ntwo\nthree\n")
		drive(e, "G")
		e.statusMsg = "f.txt: 3 lines, 14 characters"
		e.scr.msg, e.scr.msgKind = e.statusMsg, MsgInfo
		e.StartupInterrupted()
		return e, fe
	}
	msg := func(e *Engine) string { m, _ := (view{e.scr}).Message(); return m }

	t.Run("no status line", func(t *testing.T) {
		e, _ := start(t)
		if m := msg(e); m != "" {
			t.Errorf("message %q, want none", m)
		}
	})
	cases := []struct {
		name, keys, text, msg string
	}{
		{"x", "x", "one\ntwo\nhree", "Interrupted"},
		{"insert", "ix\x1b", "one\ntwo\nxthree", "Interrupted"},
		{"counted insert", "3ix\x1b", "one\ntwo\nxxxthree", "Interrupted"},
		{"dd", "dd", "one\ntwo", "Interrupted"},
		{"escape", "\x1b", "one\ntwo\nthree", "Interrupted"},
		{"second command", "xx", "one\ntwo\nree", ""},
		{"colon", ":1\r", "one\ntwo\nthree", "Interrupted"},
		// The search stops at once (search.go polls the flag), and says so
		// once.
		{"search", "/t\r", "one\ntwo\nthree", "Interrupted"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _ := start(t)
			drive(e, c.keys)
			if got := bufText(e); got != c.text {
				t.Errorf("text %q, want %q", got, c.text)
			}
			if m := msg(e); m != c.msg {
				t.Errorf("message %q, want %q", m, c.msg)
			}
			if e.startIntr {
				t.Error("still pending")
			}
		})
	}

	// With a terminal's key sequences known, a lone <escape> is held until
	// escapetime is over: the command it ends reports then, not after the
	// next one.
	t.Run("held escape", func(t *testing.T) {
		for _, keys := range []string{"ix\x1b", "\x1b"} {
			e, _ := start(t)
			e.SetTermKeys(map[string]KeyEvent{"\x1b[A": {Key: KeyUp}})
			// A timeout with nothing held is no command.
			e.Input(TimeoutEvent{})
			drive(e, keys)
			if m := msg(e); m != "" || !e.MapPending() {
				t.Fatalf("%q: message %q, <escape> held %v", keys, m, e.MapPending())
			}
			e.Input(TimeoutEvent{})
			if m := msg(e); m != "Interrupted" || e.startIntr {
				t.Errorf("%q: message %q after the <escape>, pending %v", keys, m, e.startIntr)
			}
		}
	})

	// A command's own message comes first: ^G shows the status and then
	// "Interrupted", which together wait for a key.
	t.Run("ctrl-g", func(t *testing.T) {
		e, _ := start(t)
		e.Input(KeyEvent{Rune: 'g', Mods: ModCtrl})
		a := e.scr.marea
		if a == nil || !a.waiting() {
			t.Fatalf("no message area; message %q", msg(e))
		}
		lines, _, _ := e.scr.areaPage()
		all := strings.Join(lines, "")
		if !strings.Contains(all, "f.txt: unmodified: line 3") || !strings.HasSuffix(all, "Interrupted") {
			t.Errorf("area %q", lines)
		}
	})

	// Q leaves vi: "Interrupted" is printed ahead of ex's first prompt, and
	// ex does not report it again.
	t.Run("Q", func(t *testing.T) {
		e, _ := start(t)
		drive(e, "Q")
		if !e.ExActive() {
			t.Fatal("not in ex")
		}
		if m, k := e.TakeMessage(); m != "Interrupted" || k != MsgError {
			t.Errorf("message %q (%v)", m, k)
		}
		if e.startIntr {
			t.Error("still pending")
		}
	})

	// Not an interrupt at the prompt: nothing is reported.
	t.Run("not interrupted", func(t *testing.T) {
		e, _, _ := newTestEngine(t, "one\n")
		drive(e, "x")
		if m := msg(e); m != "" {
			t.Errorf("message %q", m)
		}
	})
}

// D344: a write message made before the screen exists (a -c command) is cut
// to the terminal's width at startup, nvi's sp->cols; once the screen has a
// size, that is used.
func TestWriteMsgStartupCols(t *testing.T) {
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	name := "/a-long-directory-name/dir/f.txt"
	full := name + ": 4 lines, 19 characters"
	if got := e.writeMsg(name, false, false, false, 4, 19); got != full {
		t.Errorf("no width: %q", got)
	}
	e.SetStartupCols(40)
	if got, want := e.writeMsg(name, false, false, false, 4, 19), ".../dir/f.txt: 4 lines, 19 characters"; got != want {
		t.Errorf("startup width 40: %q, want %q", got, want)
	}
	e.Resize(10, 100)
	if got := e.writeMsg(name, false, false, false, 4, 19); got != full {
		t.Errorf("screen width 100: %q", got)
	}
}
