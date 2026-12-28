package engine

import (
	"strings"
	"testing"
)

// Marks and :m (D524): lines that are moved take their marks along, through
// undo and redo. nvi does so only for a move down (ex/ex_move.c); the cases
// where that is so were checked against it.
func TestMoveMarks(t *testing.T) {
	const ten = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"
	const gone = -1
	for _, tc := range []struct {
		script string // ex commands, separated by ';'
		want   map[rune]int64
	}{
		{"3ka;3m$", map[rune]int64{'a': 10}},
		{"3ka;3m6", map[rune]int64{'a': 6}},
		{"9ka;9m10", map[rune]int64{'a': 10}},
		{"3ka;4kb;5kc;3,5m8", map[rune]int64{'a': 6, 'b': 7, 'c': 8}},
		{"2ka;4kb;'a,'bm$", map[rune]int64{'a': 8, 'b': 10}},
		{"3ka;3m5;5m8", map[rune]int64{'a': 8}},
		{"2ka;5kb;g/e$/m$", map[rune]int64{'a': 1, 'b': 9}},
		// Lines that are not moved keep their marks.
		{"2ka;6kb;8kc;9kd;3,5m8", map[rune]int64{'a': 2, 'b': 3, 'c': 5, 'd': 9}},
		// Up: nvi loses the marks on the moved lines.
		{"2ka;4kb;7kc;9kd;6,8m2", map[rune]int64{'a': 2, 'b': 7, 'c': 4, 'd': 9}},
		{"6ka;7kb;8kc;6,8m0", map[rune]int64{'a': 1, 'b': 2, 'c': 3}},
		{"3ka;2kb;3m1", map[rune]int64{'a': 2, 'b': 3}},
		{"3ka;3m2", map[rune]int64{'a': 3}}, // onto its own place
		{"3ka;3m$;10m2", map[rune]int64{'a': 3}},
		{"2ka;5kb;g/^/m0", map[rune]int64{'a': 9, 'b': 6}},
		{"4kb;7ka;6,8m2;u", map[rune]int64{'a': 7, 'b': 4}},
		{"4kb;7ka;6,8m2;u;u", map[rune]int64{'a': 4, 'b': 7}},
		{"7ka;7m2;1ka;u", map[rune]int64{'a': 1}},
		// Undo and redo. A second u undoes the undo.
		{"4ka;6kb;3,5m8;u", map[rune]int64{'a': 4, 'b': 6}},
		{"4ka;6kb;3,5m8;u;u", map[rune]int64{'a': 7, 'b': 3}},
		{"3ka;3m5;5m8;u", map[rune]int64{'a': 5}},
		{"3ka;3m$;1d;u", map[rune]int64{'a': 10}},
		{"3ka;3m$;$d;u", map[rune]int64{'a': 10}},
		{"3ka;3m$;1ka;u", map[rune]int64{'a': 1}}, // set again since: kept
		{"3ka;3d;5ka;5m$;u", map[rune]int64{'a': 5}},
		{"7ka;7m2;u", map[rune]int64{'a': 7}},
		// A mark whose line was deleted stays deleted. (nvi's undo of the
		// move brings it back, on line 3: a bug, not copied.)
		{"3ka;3d;3m$;u", map[rune]int64{'a': gone}},
	} {
		t.Run(tc.script, func(t *testing.T) {
			e, _, _ := newTestEngine(t, ten)
			for _, c := range strings.Split(tc.script, ";") {
				if err := e.exExecute(c); err != nil {
					t.Fatalf("%s: %v", c, err)
				}
			}
			for name, want := range tc.want {
				got := int64(gone)
				if mk, ok := e.scr.marks.Get(name); ok {
					got = mk.Line
				}
				if got != want {
					t.Errorf("mark %c on line %d, want %d", name, got, want)
				}
			}
		})
	}
}

// The mark keeps its column, so ` returns to the character.
func TestMoveMarkColumn(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\nfour\n")
	drive(e, "jllma")
	typeColon(e, "2m$")
	drive(e, "1G`a")
	if got, want := e.cursor(), (Pos{Line: 4, Col: 2}); got != want {
		t.Fatalf("`a went to %+v, want %+v", got, want)
	}
}

// :undo sets the previous context mark to the current line, and the undo then
// moves it with the lines (nvi ex/ex_undo.c, D592).
func TestExUndoSetsPrevContext(t *testing.T) {
	const ten = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"
	for _, tc := range []struct {
		script string
		want   int64
	}{
		{"$;$d;u", 9},
		{"3;5d;u", 6},
		{"5;1d;u", 2},
		{"4;u", 4}, // nothing to undo: set all the same
	} {
		e, _, _ := newTestEngine(t, ten)
		for _, c := range strings.Split(tc.script, ";") {
			e.exExecute(c)
		}
		mk, ok := e.scr.marks.Get('\'')
		if !ok || mk.Line != tc.want {
			t.Errorf("%s: '' is on line %d (set %v), want %d", tc.script, mk.Line, ok, tc.want)
		}
	}
}

// The previous context mark as an ex address after its line was deleted is an error, as for any
// other mark, and the command does not run (nvi mark_get, D593).
func TestExPrevContextDeleted(t *testing.T) {
	const ten = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"
	for _, tc := range []struct{ setup, cmd string }{
		{"5;5d", "''d"},
		{"5;5d", "'`d"},
		{"5;4,6d", "1,''d"},
		{"4;4m9;u", "''d"},
	} {
		e, _, _ := newTestEngine(t, ten)
		for _, c := range strings.Split(tc.setup, ";") {
			if err := e.exExecute(c); err != nil {
				t.Fatalf("%s: %v", c, err)
			}
		}
		before := bufText(e)
		err := e.exExecute(tc.cmd)
		if err == nil || !strings.HasSuffix(err.Error(), ": the line was deleted") {
			t.Errorf("%s;%s: error %v, want the line was deleted", tc.setup, tc.cmd, err)
		}
		if got := bufText(e); got != before {
			t.Errorf("%s;%s changed the text to %q", tc.setup, tc.cmd, got)
		}
	}
}
