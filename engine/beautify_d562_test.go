package engine

import (
	"reflect"
	"testing"
)

// D562: with the beautify option ex drops control characters from the lines it
// reads, commands and a/i/c text, a ^V and a quoted character too. All checked
// against nvi.
func TestBeautifyExInput(t *testing.T) {
	for _, c := range []struct {
		lines []string
		want  []string
	}{
		{[]string{"set bf", "s/a/X\x01Y/"}, []string{"XYbc"}},
		{[]string{"set bf", "s/a/X\x16\x01Y/"}, []string{"XYbc"}},
		{[]string{"set bf", "s/a/X\r/"}, []string{"Xbc"}},
		{[]string{"set bf", "g/a/s/a/X\x01Y/"}, []string{"XYbc"}},
		{[]string{"set bf", "s/a/x\\\ny/"}, []string{"xybc"}},
		{[]string{"set bf", "a", "A\x01B\x02C\tD\x0cE\x7fF\x1bG\x16\x01", "\x01."}, []string{"abc", "ABC\tD\x0cEFG"}},
		{[]string{"set bf", "1c", "x\x02", "."}, []string{"x"}},
		// The line that sets the option is read before it.
		{[]string{"set bf|s/a/X\x01Y/", "s/b/P\x01Q/"}, []string{"X\x01YPQc"}},
		{[]string{"s/a/X\x01Y/", "a", "A\x01B", "."}, []string{"X\x01Ybc", "A\x01B"}},
		// nvi goes on dropping them here, as it never clears the flag.
		{[]string{"set bf", "set nobf", "s/a/X\x01Y/"}, []string{"X\x01Ybc"}},
	} {
		for _, batch := range []bool{true, false} {
			e, _, _ := newTestEngine(t, "abc\n")
			if batch {
				e.SetBatchMode()
			}
			e.EnterEx()
			for _, l := range c.lines {
				if batch {
					if _, err := e.ExBatchLine(l); err != nil {
						t.Errorf("%q: %v", l, err)
					}
				} else {
					e.ExFeedLine(l)
				}
			}
			var got []string
			for i := int64(1); i <= e.scr.store.Lines(); i++ {
				got = append(got, bufLine(e, i))
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("%q (batch %v): %q, want %q", c.lines, batch, got, c.want)
			}
		}
	}
	// ^\ still quits.
	e, _, _ := newTestEngine(t, "abc\n")
	e.EnterEx()
	e.ExFeedLine("set bf")
	e.ExFeedLine("\x1c")
	if !e.ShouldQuit() {
		t.Error("^\\ with beautify: still running")
	}
}
