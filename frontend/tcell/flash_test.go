package tcell

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"govi/engine"
)

const flashOn, flashOff = "\x1b[?5h", "\x1b[?5l"

// setupFlash runs vi on a terminal of type term.
func setupFlash(t *testing.T, term string) (*engine.Engine, *fakeTty, *Frontend) {
	t.Helper()
	if terminfoEntry("xterm-256color") == nil {
		t.Skip("no terminfo entry with a flash for xterm-256color")
	}
	t.Setenv("TERM", term)
	t.Setenv("TMUX", "")
	eng, tty, fe := setupTtyFrontend(t, "one\n", 80, 24)
	tty.take()
	return eng, tty, fe
}

func bell(eng *engine.Engine) { eng.Input(engine.KeyEvent{Rune: 'h'}) }

func TestFlash(t *testing.T) {
	eng, tty, _ := setupFlash(t, "xterm-256color")
	bell(eng)
	bell(eng) // merges
	if o := tty.take(); strings.Count(o, flashOn) != 1 || strings.Contains(o, flashOff) || strings.Contains(o, "\a") {
		t.Errorf("two bells sent %q", o)
	}
	var o string
	for end := time.Now().Add(5 * time.Second); o == "" && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		o = tty.take()
	}
	if o != flashOff {
		t.Errorf("the end of the flash is %q", o)
	}
	time.Sleep(flashGap)
	bell(eng)
	currentFlash.end()
	if o := tty.take(); strings.Count(o, flashOn) != 1 || strings.Count(o, flashOff) != 1 {
		t.Errorf("a later bell sent %q", o)
	}

	if err := eng.RunEx("set noflash"); err != nil {
		t.Fatal(err)
	}
	tty.take()
	bell(eng)
	if o := tty.take(); !strings.Contains(o, "\a") || strings.Contains(o, flashOn) {
		t.Errorf("noflash sent %q", o)
	}
}

// A terminal that is left during a flash is not left in inverse video.
func TestFlashEndsOnClose(t *testing.T) {
	eng, tty, fe := setupFlash(t, "xterm-256color")
	bell(eng)
	fe.Close()
	if o := tty.take(); !strings.Contains(o, flashOn) || strings.Index(o, flashOff) < strings.Index(o, flashOn) {
		t.Errorf("sent %q", o)
	}
	time.Sleep(150 * time.Millisecond)
	if o := tty.take(); o != "" {
		t.Errorf("sent after the end: %q", o)
	}
}

// Terminals with no flash, and tmux, which drops it, get the bell.
func TestFlashFallsBack(t *testing.T) {
	for _, c := range []struct{ term, tmux string }{
		{"vt100", ""}, {"no-such-terminal", ""}, {"tmux-256color", ""}, {"xterm-256color", "/tmp/x,1,0"},
	} {
		t.Run(c.term+c.tmux, func(t *testing.T) {
			eng, tty, _ := setupFlash(t, c.term)
			t.Setenv("TMUX", c.tmux)
			bell(eng)
			if o := tty.take(); !strings.Contains(o, "\a") || strings.Contains(o, flashOn) || strings.Contains(o, "\x1bg") {
				t.Errorf("sent %q", o)
			}
		})
	}
}

func TestSplitFlash(t *testing.T) {
	for _, c := range []struct {
		s, on string
		ms    int
		off   string
	}{
		{"\x1b[?5h$<100/>\x1b[?5l", "\x1b[?5h", 100, "\x1b[?5l"},
		{"\x1b[?5h\x1b[?5l$<200/>", "\x1b[?5h\x1b[?5l", 200, ""},
		{"\x1bg", "\x1bg", 0, ""},
		{"a$<20.5*>b$<5>c", "a", 20, "bc"},
		{"a$<99999>b", "a", 1000, "b"},
		{"", "", 0, ""},
	} {
		on, wait, off := splitFlash(c.s)
		if on != c.on || wait != time.Duration(c.ms)*time.Millisecond || off != c.off {
			t.Errorf("%q: %q, %v, %q", c.s, on, wait, off)
		}
	}
}

// The terminfo reader agrees with infocmp, and stands damaged entries.
func TestTerminfoFlash(t *testing.T) {
	if _, err := exec.LookPath("infocmp"); err != nil {
		t.Skip("no infocmp")
	}
	n := 0
	for _, term := range []string{"xterm-256color", "xterm", "vt100", "screen", "linux", "ansi", "dumb", "vt220"} {
		out, err := exec.Command("infocmp", "-1", term).Output()
		if err != nil {
			continue
		}
		n++
		_, want, _ := strings.Cut(string(out), "\tflash=")
		want, _, _ = strings.Cut(want, ",\n")
		want = strings.ReplaceAll(want, `\E`, "\x1b")
		if got := terminfoString(terminfoEntry(term), flashScreen); got != want {
			t.Errorf("%s: %q, infocmp says %q", term, got, want)
		}
	}
	if n == 0 {
		t.Skip("infocmp knows no terminal")
	}
	if got := terminfoEntry("../x/xterm"); got != nil {
		t.Errorf("a path as TERM: %q", got)
	}
	for _, p := range []string{"/usr/share/terminfo/78/xterm", "/usr/share/terminfo/x/xterm", "/lib/terminfo/x/xterm"} {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for i := range data {
			terminfoString(data[:i], flashScreen)
		}
	}
}
