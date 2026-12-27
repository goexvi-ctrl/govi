package buffer

import (
	"fmt"
	"math/rand/v2"
	"strings"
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
			var images []Image
			var imageWant []string
			keepLine := func(lno int64, what string) {
				if rng.IntN(3) == 0 { // the store may write over a line nobody saw
					if rng.IntN(2) == 0 && len(images) < 40 {
						im, err := ls.Own(lno)
						if err != nil {
							t.Fatalf("%s: Own(%d): %v", what, lno, err)
						}
						images = append(images, im)
						imageWant = append(imageWant, string(im.Unpack()))
					}
					return
				}
				r, err := ls.View(lno)
				if err != nil {
					t.Fatalf("%s: View(%d): %v", what, lno, err)
				}
				keep(r, what)
				if rng.IntN(3) == 0 && len(images) < 40 {
					images = append(images, ls.Image(lno))
					imageWant = append(imageWant, string(r))
				}
			}
			payload := func() []rune {
				tail := []string{"", "", "é", "日本", "😀\xff"}[rng.IntN(5)]
				line := []rune(fmt.Sprintf("p%d%s", rng.IntN(1000), tail))
				if rng.IntN(100) == 0 {
					line = append(line, []rune(strings.Repeat("long", slabRunes))...)
				}
				return line
			}
			for step := 0; step < 6000; step++ {
				n := int64(len(model))
				what := ""
				switch op := rng.IntN(12); {
				case n == 0 || op == 0:
					lno := int64(rng.IntN(int(n)+1)) + 1
					line := payload()
					ls.Insert(lno, line)
					keepLine(lno, "Insert")
					model = append(model[:lno-1], append([][]rune{line}, model[lno-1:]...)...)
					what = fmt.Sprintf("Insert(%d)", lno)
				case op == 1:
					lno := int64(rng.IntN(int(n))) + 1
					line := payload()
					ls.Set(lno, line)
					keepLine(lno, "Set")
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
					ls.Extend(lno, suffix)
					keepLine(lno, "Extend")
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
				case op >= 10 && len(images) > 0: // as undo does
					k := rng.IntN(len(images))
					lno := int64(rng.IntN(int(n))) + 1
					what = fmt.Sprintf("SetImage(%d)", lno)
					if op == 10 {
						ls.SetImage(lno, images[k])
					} else {
						what = fmt.Sprintf("InsertImage(%d)", lno)
						ls.InsertImage(lno, images[k])
						model = append(model[:lno-1], append([][]rune{nil}, model[lno-1:]...)...)
					}
					model[lno-1] = []rune(imageWant[k])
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
					if rng.IntN(4) != 0 {
						continue // this shows the line, too
					}
					v, _ := ls.View(int64(i + 1))
					g, _ := ls.Get(int64(i + 1))
					if string(v) != string(want) || string(g) != string(want) {
						t.Fatalf("step %d %s: line %d view %q get %q, want %q", step, what, i+1, string(v), string(g), string(want))
					}
				}
				for i, im := range images {
					if r, err := ls.Runes(im); err != nil || string(r) != imageWant[i] {
						t.Fatalf("step %d %s: an image changed from %q to %q, %v", step, what, imageWant[i], string(r), err)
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
	slots := p.add.Len()
	for i := 0; i < 1000; i++ {
		p.Extend(1, []rune{'y'})
		p.Set(1, []rune(fmt.Sprintf("z%d", i)))
	}
	if p.add.Len() != slots {
		t.Fatalf("add buffer grew from %d to %d slots for edits of one line", slots, p.add.Len())
	}
	p.Delete(1)
	for i := range p.add.Len() {
		l := *p.add.At(i)
		if l != (Image{}) {
			t.Fatalf("slot %d still references deleted line %+v", i, l)
		}
	}
	if got, _ := p.Get(1); string(got) != "b" {
		t.Fatalf("line 1 = %q, want b", string(got))
	}
}
