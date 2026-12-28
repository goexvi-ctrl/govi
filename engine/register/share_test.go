package register

import (
	"sync"
	"testing"
)

func text(s string) Text { return Chars([]rune(s)) }

func has(t *testing.T, s *Set, name rune, want string) {
	t.Helper()
	got := ""
	if x := s.Get(name); !x.Empty() {
		got = string(x.Lines[0].Unpack())
	}
	if got != want {
		t.Errorf("buffer %q = %q, want %q", name, got, want)
	}
}

func TestShare(t *testing.T) {
	a, b := New(), New()
	a.StoreYank('x', text("from a"))
	b.StoreYank('y', text("from b"))
	b.Share(a)
	has(t, b, 'x', "from a")
	has(t, b, 'y', "") // dropped
	b.StoreCut('z', text("cut in b"), true)
	has(t, a, 'z', "cut in b")
	has(t, a, '1', "cut in b")
	has(t, a, 0, "cut in b")
}

// A clone starts the same and then goes its own way, the numbered buffers and
// the list order included.
func TestClone(t *testing.T) {
	a := New()
	a.StoreCut('x', text("one"), true)
	b := a.Clone()
	a.StoreCut(0, text("two"), true)
	b.StoreYank('X', text("more"))
	has(t, b, '1', "one")
	has(t, b, '2', "")
	has(t, a, '2', "one")
	if n := len(a.Get('x').Lines); n != 1 {
		t.Errorf("an append to the clone changed the original: %d lines", n)
	}
	if got := string(b.Order()); got != "1x" {
		t.Errorf("clone's order = %q, want %q", got, "1x")
	}
	if got := string(a.Order()); got != "12x" {
		t.Errorf("order = %q, want %q", got, "12x")
	}
}

// Tabs run on threads of their own; run with -race.
func TestShareConcurrently(t *testing.T) {
	a, b, c := New(), New(), New()
	b.Share(a)
	var wg sync.WaitGroup
	for _, s := range []*Set{a, b, c} {
		wg.Go(func() {
			for range 500 {
				s.StoreCut('A', text("x"), true)
				s.Get('a')
				s.Order()
				s.Clone()
			}
		})
	}
	wg.Go(func() {
		for range 200 {
			c.Share(a)
			c.Share(a.Clone())
		}
	})
	wg.Wait()
	if n := len(a.Get('a').Lines); n < 1000 {
		t.Errorf("%d appends arrived, want at least the 1000 of the two that share", n)
	}
}
