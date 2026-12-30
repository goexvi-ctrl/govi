package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// D561: nvi's combined, modeline, w300, w1200 and w9600 are options that do
// nothing. A startup file that sets them is read to its end.
func TestSetIgnoredOptionsD561(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	window := e.scr.opts.Int("window")
	if err := e.runStartupScript(".exrc", "set nomodeline\nset nomodelines nocombined\nset w300=8 w1200=16 w9600=5\nset sw=3\n"); err != nil {
		t.Fatal(err)
	}
	if out := e.TakeStartupOutput(); len(out) > 0 || e.scr.opts.Int("shiftwidth") != 3 {
		t.Errorf("startup file: output %q, sw %d", out, e.scr.opts.Int("shiftwidth"))
	}
	if n := e.scr.opts.Int("window"); n != window {
		t.Errorf("window is %d, was %d", n, window)
	}

	for _, c := range []struct{ arg, want string }{
		{"modeline", "set: the modeline option may never be turned on"},
		{"mo", "set: the mo option may never be turned on"},
		{"modelines=0", "set: the modelines option may never be turned on"},
		{"modeline?", "set: the modeline option may never be turned on"},
		{"nomodeline=3", "set: [no]modeline option doesn't take a value"},
		{"combined", "set: the combined option may never be turned on"},
		{"com", "set: no com option: 'set all' gives all option values"},
		{"w1200=x", "set: w1200 option: x is an illegal number"},
		{"now300", "set: w300 option isn't a boolean"},
	} {
		if err := e.exExecute("set " + c.arg); err == nil || err.Error() != c.want {
			t.Errorf("set %s: %v, want %q", c.arg, err, c.want)
		}
	}

	// w300 and the others, and combined, are never listed.
	e = exModeEngine(t, "x\n", 80)
	ex(t, e, "set w300=8 w1200=16 w9600=5")
	for _, c := range []struct {
		arg  string
		want []string
	}{
		{"set w9600?", []string{""}},
		{"set w9600? nomodeline? nocombined?", []string{"nomodeline"}},
	} {
		if out := exOut(t, e, c.arg); !reflect.DeepEqual(out, c.want) {
			t.Errorf("%s: %q, want %q", c.arg, out, c.want)
		}
	}
	names := strings.Fields(strings.Join(exOut(t, e, "set all"), "\n"))
	for _, n := range []string{"nocombined", "w300=8", "w1200=16", "w9600=5"} {
		if slices.Contains(names, n) {
			t.Errorf("set all lists %s", n)
		}
	}
	if i := slices.Index(names, "nomodeline"); i < 0 {
		t.Error("set all does not list nomodeline")
	}
}

// :mkexrc writes "set nomodeline", as nvi's does, and neither combined nor
// the w options (nvi OPT_NOSAVE).
func TestMkexrcIgnoredOptionsD561(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	rc := filepath.Join(t.TempDir(), "rc")
	mustEx(t, e, "mkexrc "+rc)
	b, err := os.ReadFile(rc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "\nset nomodeline\n") {
		t.Error("no \"set nomodeline\"")
	}
	for _, n := range []string{"combined", "w300", "w1200", "w9600"} {
		if strings.Contains(string(b), n) {
			t.Errorf("%s is written", n)
		}
	}
}
