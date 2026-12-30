package engine

import (
	"testing"
)

// D534: a wrapmargin as wide as the screen or wider breaks nothing, as in nvi;
// it does not fall back to wraplen either. One column less leaves column 1 to
// break at, so every word goes on a line of its own.
func TestWrapMarginWiderThanScreen(t *testing.T) {
	const whole, broken = "aaa bbb ccc|ddd eee|", "aaa|bbb|ccc|ddd|eee|"
	for _, c := range []struct {
		set, want string
	}{
		{"wm=79", broken},
		{"wm=80", whole},
		{"wm=81", whole},
		{"wm=100", whole},
		{"wm=100 wl=5", whole},
		{"wl=5", broken},
		{"wm=0", whole},
	} {
		e, _, _ := newTestEngine(t, "")
		e.Resize(24, 80)
		drive(e, ":set "+c.set+"\riaaa bbb ccc\rddd eee\x1b")
		got := ""
		for i := int64(1); i <= e.scr.lineCount(); i++ {
			got += bufLine(e, i) + "|"
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.set, got, c.want)
		}
	}
	// The width is the screen's: a :vsplit can be narrower than the margin.
	e, _, path := newTestEngine(t, "x\n")
	e.Resize(24, 80)
	drive(e, ":set wm=45\r:vsplit\r")
	if e.scr.cols >= 45 {
		t.Fatalf("%s: the split is %d columns wide", path, e.scr.cols)
	}
	drive(e, "ccaaa bbb ccc\x1b")
	if got := bufLine(e, 1); got != "aaa bbb ccc" {
		t.Errorf("wm=45 in a split of %d columns: %q", e.scr.cols, got)
	}
}
