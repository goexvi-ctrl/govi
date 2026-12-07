package buffer

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// handed is a slice a store handed out (View, Set, Insert, Extend) together
// with its content at that moment. The LineStore contract says such a slice is
// never written to by the store afterwards.
type handed struct {
	r    []rune
	want string
	what string
}

// TestViewExtendImmutable drives Mem and Paged through a random mix of Set,
// Extend, Insert, Delete, View and Get against a plain [][]rune model, and
// after every step checks that (1) each store matches the model, (2) every
// slice either store handed out earlier still holds exactly what it held then
// (in particular, Extend growing a line in place must not show through an
// older, shorter slice of the same line), (3) View and Extend results have no
// spare capacity a caller could append into, and (4) Get returns a private
// copy.
func TestViewExtendImmutable(t *testing.T) {
	seed := "alpha\nbeta\ngamma\n"
	stores := []struct {
		name string
		ls   LineStore
	}{
		{"mem", NewMemFromLines(parseLines(seed))},
		{"paged", NewPagedBytes([]byte(seed))},
	}
	for _, st := range stores {
		t.Run(st.name, func(t *testing.T) {
			ls := st.ls
			var model [][]rune
			for _, l := range parseLines(seed) {
				model = append(model, []rune(string(l)))
			}
			rng := rand.New(rand.NewPCG(5, 77))
			var kept []handed
			keep := func(r []rune, what string) {
				if r == nil {
					return
				}
				if cap(r) != len(r) {
					t.Fatalf("%s: handed-out slice has spare capacity (len %d cap %d)", what, len(r), cap(r))
				}
				kept = append(kept, handed{r, string(r), what})
				if len(kept) > 400 {
					kept = kept[len(kept)-300:]
				}
			}
			payload := func() []rune {
				return []rune(fmt.Sprintf("p%d", rng.IntN(1000)))
			}
			for step := 0; step < 6000; step++ {
				n := int64(len(model))
				what := ""
				switch op := rng.IntN(10); {
				case n == 0 || op == 0:
					lno := int64(rng.IntN(int(n)+1)) + 1
					line := payload()
					keep(ls.Insert(lno, line), "Insert")
					model = append(model[:lno-1], append([][]rune{line}, model[lno-1:]...)...)
					what = fmt.Sprintf("Insert(%d)", lno)
				case op == 1:
					lno := int64(rng.IntN(int(n))) + 1
					line := payload()
					keep(ls.Set(lno, line), "Set")
					model[lno-1] = line
					what = fmt.Sprintf("Set(%d)", lno)
				case op <= 5: // Extend, mostly one rune: insert-mode typing
					lno := int64(rng.IntN(int(n))) + 1
					if rng.IntN(4) != 0 && n >= 1 {
						lno = 1 // keep growing one line so it gets long
					}
					suffix := []rune{rune('a' + rng.IntN(26))}
					if rng.IntN(5) == 0 {
						suffix = payload()
					}
					keep(ls.Extend(lno, suffix), "Extend")
					model[lno-1] = append(append([]rune(nil), model[lno-1]...), suffix...)
					what = fmt.Sprintf("Extend(%d)", lno)
				case op == 6:
					if n < 2 {
						continue
					}
					lno := int64(rng.IntN(int(n))) + 1
					ls.Delete(lno)
					model = append(model[:lno-1], model[lno:]...)
					what = fmt.Sprintf("Delete(%d)", lno)
				case op <= 8:
					lno := int64(rng.IntN(int(n))) + 1
					v, err := ls.View(lno)
					if err != nil {
						t.Fatalf("View(%d): %v", lno, err)
					}
					keep(v, "View")
					what = fmt.Sprintf("View(%d)", lno)
				default:
					lno := int64(rng.IntN(int(n))) + 1
					g, err := ls.Get(lno)
					if err != nil {
						t.Fatalf("Get(%d): %v", lno, err)
					}
					for i := range g {
						g[i] = '#' // Get's copy is the caller's to scribble on
					}
					what = fmt.Sprintf("Get(%d)+scribble", lno)
				}
				if ls.Lines() != int64(len(model)) {
					t.Fatalf("step %d %s: Lines %d, model %d", step, what, ls.Lines(), len(model))
				}
				for i, want := range model {
					v, _ := ls.View(int64(i + 1))
					g, _ := ls.Get(int64(i + 1))
					if string(v) != string(want) || string(g) != string(want) {
						t.Fatalf("step %d %s: line %d view %q get %q, want %q", step, what, i+1, string(v), string(g), string(want))
					}
				}
				for _, h := range kept {
					if string(h.r) != h.want {
						t.Fatalf("step %d %s: a slice from %s changed from %q to %q", step, what, h.what, h.want, string(h.r))
					}
				}
			}
		})
	}
}

// TestPagedSetKeepsOneCopy checks that repeatedly setting or extending one
// edited line does not grow the add buffer: the line's slot is reused, so the
// store holds one copy of the line, not one per edit.
func TestPagedSetKeepsOneCopy(t *testing.T) {
	p := NewPagedBytes([]byte("a\nb\n"))
	p.Set(1, []rune("x"))
	slots := len(p.add)
	for i := 0; i < 1000; i++ {
		p.Extend(1, []rune{'y'})
		p.Set(1, []rune(fmt.Sprintf("z%d", i)))
	}
	if len(p.add) != slots {
		t.Fatalf("add buffer grew from %d to %d slots for edits of one line", slots, len(p.add))
	}
	p.Delete(1)
	for i, l := range p.add {
		if l != nil {
			t.Fatalf("slot %d still references deleted line %q", i, string(l))
		}
	}
	if got, _ := p.Get(1); string(got) != "b" {
		t.Fatalf("line 1 = %q, want b", string(got))
	}
}
