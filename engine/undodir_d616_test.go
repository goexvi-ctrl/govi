package engine

import "testing"

// D616: whether u undoes or redoes is kept for each file (nvi ep->lundo), not
// once for the editor: a u in one screen does not turn the next u in a screen
// on another file into a redo. Screens on the same file share it.
func TestUndoDirectionPerFile(t *testing.T) {
	const w = "\x17"
	for _, c := range []struct {
		name, keys, a, b string // the first line of a.txt and of b.txt; "" is not checked
	}{
		{"u", "x:E b.txt\rxu" + w + "u", "a one", "b one"},
		{"u-u", "x:E b.txt\rxu" + w + "uu", " one", "b one"},
		{"back", "x:E b.txt\rxu" + w + "u" + w + "u", "a one", " one"},
		{"dot", "xxx:E b.txt\rxxxu." + w + "u.", " one", " one"},
		{"ex", "x:E b.txt\rx:undo\r" + w + ":undo\r", "a one", "b one"},
		{"ex-vi", "x:E b.txt\rx:undo\r" + w + "u" + w + "u", "a one", " one"},
		{"U", "xx:E b.txt\rxxxU" + w + "u", " one", "b one"},
		{"nothing-to-undo", "x:E b.txt\ru" + w + "u", "a one", "b one"},
		{"closed", "x:E b.txt\rxu:q!\ru", "a one", ""},
		{"shared", "x:E\ru" + w + "u", " one", ""},
		{"new-file", "xu:e b.txt\rxu", "", "b one"},
		{"read-again", "xu:e! b.txt\r:e! a.txt\rx:w\rxu", " one", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := argFixture(t, "a.txt")
			if err := e.exExecute("set nolock"); err != nil {
				t.Fatal(err)
			}
			drive(e, c.keys)
			for _, s := range e.screens {
				got := string(s.lineRunes(1))
				if s.name == "a.txt" && c.a != "" && got != c.a || s.name == "b.txt" && c.b != "" && got != c.b {
					t.Errorf("%s: %q, want a.txt %q, b.txt %q", s.name, got, c.a, c.b)
				}
			}
		})
	}
}
