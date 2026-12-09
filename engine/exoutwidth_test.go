package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestColonLineExactWidth covers D394: what a colon command leaves on the
// status row may be as wide as the screen. A line of ex output goes up to
// sp->cols (nvi vs_output) and a message up to cols-1 plus the period
// vs_ex_resolve writes back, so both stay on the row with no "Press any
// key" at exactly cols. One more character goes to the paged area. A vi
// command's message still splits at cols-1 (vs_msg maxcols). The screen is
// 40 columns wide.
func TestColonLineExactWidth(t *testing.T) {
	a := func(n int) string { return strings.Repeat("a", n) }
	waiting := func(e *Engine) bool { return e.scr.marea != nil && e.scr.marea.waiting() }

	// ex output: `tags="..."` is 7+N characters.
	e, _, _ := newTestEngine(t, "x\n")
	drive(e, ":set tags="+a(33)+"\r:set tags?\r")
	if want := `tags="` + a(33) + `"`; waiting(e) || e.scr.msg != want {
		t.Errorf(":set tags? 40 wide: waiting %v msg %q, want %q on the status row", waiting(e), e.scr.msg, want)
	}
	drive(e, ":set tags="+a(34)+"\r:set tags?\r")
	if !waiting(e) {
		t.Errorf(":set tags? 41 wide: msg %q, want the paged area", e.scr.msg)
	}

	// :p of a line as wide as the screen.
	e, _, _ = newTestEngine(t, a(40)+"\n")
	drive(e, ":p\r")
	if waiting(e) || e.scr.msg != a(40) {
		t.Errorf(":p 40 wide: waiting %v msg %q", waiting(e), e.scr.msg)
	}

	// An error message: "The N command is unknown." is 24+N characters.
	e, _, _ = newTestEngine(t, "x\n")
	drive(e, ":"+a(16)+"\r")
	if want := "The " + a(16) + " command is unknown."; waiting(e) || e.scr.msg != want {
		t.Errorf("message 40 wide: waiting %v msg %q, want %q", waiting(e), e.scr.msg, want)
	}
	drive(e, ":"+a(17)+"\r")
	if !waiting(e) {
		t.Errorf("message 41 wide: msg %q, want the paged area", e.scr.msg)
	}

	// A vi command's message 40 wide (no period in vi) splits.
	e, _, path := newTestEngine(t, a(25)+"\n")
	tags := filepath.Join(filepath.Dir(path), "tags")
	if err := os.WriteFile(tags, []byte("zzz\tf.txt\t1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.exExecute("set tags=" + tags)
	e.Input(KeyEvent{Rune: ']', Mods: ModCtrl})
	if !waiting(e) {
		t.Errorf("vi message 40 wide: msg %q, want the paged area", e.scr.msg)
	}
}
