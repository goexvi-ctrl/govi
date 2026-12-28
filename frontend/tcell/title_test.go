package tcell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govi/engine"
)

// setTitleSeq is what tcell sends for a title.
func setTitleSeq(s string) string { return "\x1b]2;" + s + "\x1b\\" }

func TestWindownameTitle(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TCELL_ALTSCREEN", "")
	eng, tty := setupTty(t, "one\n", 80, 24)
	ex := func(cmd string) string {
		tty.take()
		for _, r := range ":" + cmd + "\r" {
			if r == '\r' {
				eng.Input(engine.KeyEvent{Key: engine.KeyEnter})
			} else {
				eng.Input(engine.KeyEvent{Rune: r})
			}
		}
		return tty.take()
	}
	if o := tty.take(); strings.Contains(o, "\x1b]2;") {
		t.Errorf("a title was set with windowname off: %q", o)
	}
	// tcell must not take the "%s" or the "$<5>" for terminfo codes.
	path := filepath.Join(t.TempDir(), "a%s$<5>b")
	if err := os.WriteFile(path, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := eng.Open(path); err != nil {
		t.Fatal(err)
	}
	if o := ex("f"); strings.Contains(o, "\x1b]2;") {
		t.Errorf("a title was set with windowname off: %q", o)
	}
	if o := ex("set windowname"); !strings.Contains(o, setTitleSeq(path)) {
		t.Errorf(":set windowname sent %q", o)
	}
	if !titleSet.Load() {
		t.Error("titleSet is off with a title set")
	}
	if o := ex("set number"); strings.Contains(o, "\x1b]2;") {
		t.Errorf("an unchanged title was sent again: %q", o)
	}
	if o := ex("f new"); !strings.Contains(o, setTitleSeq("new")) {
		t.Errorf(":f new sent %q", o)
	}
	if o := ex("set nowindowname"); !strings.Contains(o, setTitleSeq("")+popTitle+pushTitle) {
		t.Errorf(":set nowindowname sent %q", o)
	}
	if titleSet.Load() {
		t.Error("titleSet is on with the old title back")
	}
}
