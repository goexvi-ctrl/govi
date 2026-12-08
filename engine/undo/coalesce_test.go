package undo

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"govi/engine/buffer"
)

// TestCoalescedUndoRedoStates drives random change sets that, like insert
// mode, edit the same line over and over (Set and Extend, often right after
// an Insert of that line), mixed with edits elsewhere. It records the buffer
// after every change set, then checks that undoing walks back through exactly
// those states, redoing walks forward through them again, and that a
// Snapshot/Restore of the history onto a fresh log replays identically. This
// is what coalescing must preserve: the buffer at every change-set boundary.
func TestCoalescedUndoRedoStates(t *testing.T) {
	for _, mk := range []struct {
		name string
		new  func(string) buffer.LineStore
	}{
		{"mem", func(s string) buffer.LineStore { return buffer.NewMemFromLines(parseSeed(s)) }},
		{"paged", func(s string) buffer.LineStore { return buffer.NewPagedBytes([]byte(s)) }},
	} {
		t.Run(mk.name, func(t *testing.T) {
			seed := "a\nb\nc\nd\n"
			store := mk.new(seed)
			l := New(store)
			rng := rand.New(rand.NewPCG(11, 13))
			states := [][]string{snapshot(store)}
			cursors := []Pos{{}}
			for cs := 0; cs < 300; cs++ {
				l.Begin(Pos{Line: int64(cs), Col: 1})
				lno := int64(rng.IntN(int(store.Lines()))) + 1
				for op := rng.IntN(30); op >= 0; op-- {
					n := store.Lines()
					switch k := rng.IntN(12); {
					case k < 6: // type at the end of the current line
						l.Extend(lno, rs(string(rune('a'+rng.IntN(26)))))
					case k < 8: // rewrite the current line (mid-line insert, backspace)
						cur, _ := store.Get(lno)
						if len(cur) > 0 {
							cur = cur[:len(cur)-1]
						}
						l.Set(lno, append(cur, 'X'))
					case k == 8: // open a new line and keep typing there
						lno = int64(rng.IntN(int(n)+1)) + 1
						l.Insert(lno, rs(""))
					case k == 9: // edit elsewhere
						l.Set(int64(rng.IntN(int(n)))+1, rs(fmt.Sprintf("s%d", cs)))
					case k == 10:
						if n > 1 {
							d := int64(rng.IntN(int(n))) + 1
							l.Delete(d)
							if lno > store.Lines() {
								lno = store.Lines()
							}
						}
					default: // SetKnown, as the substitute loop uses it
						cur, _ := store.Get(lno)
						l.SetKnown(lno, cur, append(cur, 'K'))
					}
				}
				l.End(Pos{Line: int64(cs), Col: 2})
				states = append(states, snapshot(store))
				cursors = append(cursors, Pos{Line: int64(cs), Col: 2})
			}

			check := func(what string, i int) {
				t.Helper()
				if got := snapshot(store); !sameLines(got, states[i]) {
					t.Fatalf("%s: buffer is not state %d:\n got  %q\n want %q", what, i, got, states[i])
				}
			}
			last := len(states) - 1
			for i := last; i > 0; i-- {
				c, ok := l.Undo()
				if !ok || c != (Pos{Line: int64(i - 1), Col: 1}) {
					t.Fatalf("undo to state %d: ok=%v cursor=%v", i-1, ok, c)
				}
				check("undo", i-1)
			}
			for i := 1; i <= last; i++ {
				c, ok := l.Redo()
				if !ok || c != cursors[i] {
					t.Fatalf("redo to state %d: ok=%v cursor=%v", i, ok, c)
				}
				check("redo", i)
			}

			// Hand the history to a fresh log over a copy of the buffer, as the
			// :gui session transfer does, and replay it there.
			snap := l.Snapshot()
			copyLines := make([][]rune, 0, store.Lines())
			for _, s := range snapshot(store) {
				copyLines = append(copyLines, rs(s))
			}
			store2 := buffer.NewMemFromLines(copyLines)
			l2 := New(store2)
			l2.Restore(snap)
			for i := last; i > 0; i-- {
				l2.Undo()
				if got := snapshot(store2); !sameLines(got, states[i-1]) {
					t.Fatalf("restored undo to state %d: got %q want %q", i-1, got, states[i-1])
				}
			}
		})
	}
}

// TestCoalesceTypingKeepsOneRecord checks the point of coalescing: typing a
// line in one change set leaves one record holding the final line, not one
// before-image per keystroke, and undo/redo and U still behave.
func TestCoalesceTypingKeepsOneRecord(t *testing.T) {
	store := buffer.NewPagedBytes([]byte("first\nlast\n"))
	l := New(store)
	l.Begin(Pos{Line: 1})
	l.Insert(2, rs("")) // o
	for i := 0; i < 5000; i++ {
		l.Extend(2, rs("x"))
	}
	l.Set(2, rs(strings.Repeat("x", 4999))) // backspace
	l.End(Pos{Line: 2})
	l.Begin(Pos{Line: 2})
	for i := 0; i < 100; i++ {
		l.Extend(1, rs("y")) // A on line 1
	}
	l.End(Pos{Line: 1})

	snap := l.Snapshot()
	if len(snap.Undo) != 2 || len(snap.Undo[0].Records) != 1 || len(snap.Undo[1].Records) != 1 {
		t.Fatalf("want two change sets of one record each, got %+v", recordCounts(snap))
	}
	if r := snap.Undo[0].Records[0]; r.Kind != KindInsert || r.Line != 2 || r.After != strings.Repeat("x", 4999) {
		t.Fatalf("insert record = %v line %d after len %d", r.Kind, r.Line, len(r.After))
	}
	if r := snap.Undo[1].Records[0]; r.Kind != KindSet || r.Before != "first" || r.After != "first"+strings.Repeat("y", 100) {
		t.Fatalf("set record = %+v", r)
	}

	if n, _, _, _ := l.LineUndo(2); n != 0 {
		t.Fatalf("U on line 2 took a change that ended on line 1")
	}
	n, line, found, pure := l.LineUndo(1)
	if n != 1 || !found || !pure || string(line) != "first" {
		t.Fatalf("U on line 1: n %d line %q found %v pure %v", n, string(line), found, pure)
	}
	l.Undo() // a pure walk is undone change set by change set
	if got := snapshot(store); !sameLines(got, []string{"first", strings.Repeat("x", 4999), "last"}) {
		t.Fatalf("after U: %q", got)
	}
	l.Undo()
	if got := snapshot(store); !sameLines(got, []string{"first", "last"}) {
		t.Fatalf("after undo: %q", got)
	}
	l.Redo()
	l.Redo()
	if got := snapshot(store); !sameLines(got, []string{"first" + strings.Repeat("y", 100), strings.Repeat("x", 4999), "last"}) {
		t.Fatalf("after redo: %q", got)
	}
}

func recordCounts(s Snapshot) []int {
	var out []int
	for _, cs := range s.Undo {
		out = append(out, len(cs.Records))
	}
	return out
}

// TestChangesSince checks the change journal: one entry per store mutation
// (undo and redo included, one per line they touch), in order, with the line
// numbered as at the time; ok=false once a consumer is further behind than the
// journal reaches, and after Restore replaces the history.
func TestChangesSince(t *testing.T) {
	store := buffer.NewMemFromLines(parseSeed("a\nb\nc\n"))
	l := New(store)
	g0 := l.Gen()
	l.Begin(Pos{})
	l.Set(2, rs("B"))
	l.Extend(2, rs("!"))
	l.Insert(1, rs("z"))
	l.Delete(4)
	l.End(Pos{})
	got, ok := l.ChangesSince(g0)
	want := []Change{{LineChanged, 2}, {LineChanged, 2}, {LineInserted, 1}, {LineDeleted, 4}}
	if !ok || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("after edits: %v %v, want %v", got, ok, want)
	}
	if l.Gen() != g0+4 {
		t.Fatalf("gen advanced by %d, want 4", l.Gen()-g0)
	}
	g1 := l.Gen()
	l.Undo()
	got, ok = l.ChangesSince(g1)
	want = []Change{{LineInserted, 4}, {LineDeleted, 1}, {LineChanged, 2}}
	if !ok || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("after undo: %v %v, want %v", got, ok, want)
	}
	if got, ok := l.ChangesSince(l.Gen()); !ok || len(got) != 0 {
		t.Fatalf("since now: %v %v", got, ok)
	}
	if _, ok := l.ChangesSince(l.Gen() + 1); ok {
		t.Fatalf("a future generation must not be ok")
	}

	// Overflow: a consumer left at g1 falls off the journal.
	l.Begin(Pos{})
	for i := 0; i < journalMax+10; i++ {
		l.Set(1, rs(fmt.Sprint(i)))
	}
	l.End(Pos{})
	if _, ok := l.ChangesSince(g1); ok {
		t.Fatalf("a consumer %d changes behind must start over", journalMax+10)
	}
	g2 := l.Gen()
	l.Begin(Pos{})
	l.Set(1, rs("q"))
	l.End(Pos{})
	if got, ok := l.ChangesSince(g2); !ok || len(got) != 1 {
		t.Fatalf("recent consumer after overflow: %v %v", got, ok)
	}

	g3 := l.Gen()
	l.Restore(l.Snapshot())
	if _, ok := l.ChangesSince(g3); ok {
		t.Fatalf("Restore must make every consumer start over")
	}
	if g := l.Gen(); g == g3 {
		t.Fatalf("Restore must advance the generation")
	}
}
