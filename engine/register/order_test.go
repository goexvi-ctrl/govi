package register

import (
	"reflect"
	"testing"

	"govi/engine/buffer"
)

func line(s string) Text { return Text{Kind: LineWise, Lines: []buffer.Image{buffer.Pack([]rune(s))}} }

// TestOrder: the buffer list is in nvi's cutq order: a buffer is added at the
// head when a cut first creates it, upper-case names fold, the numbered
// buffers are renamed in place by each rotation and "9" falls off (common/
// cut.c cut, cb_rotate). The unnamed buffer is not on the list.
func TestOrder(t *testing.T) {
	s := New()
	s.StoreYank(0, line("x"))
	if got := s.Order(); len(got) != 0 {
		t.Fatalf("after an unnamed yank: %q", got)
	}
	s.StoreYank('b', line("b"))
	s.StoreYank('a', line("a"))
	s.StoreYank('B', line("b2")) // appends to b: no new buffer
	s.StoreCut('3', line("three"), false)
	if got, want := s.Order(), []rune("3ab"); !reflect.DeepEqual(got, want) {
		t.Fatalf("order %q, want %q", string(got), string(want))
	}
	s.StoreCut(0, line("d1"), true) // "3 becomes "4, "1 is created
	if got, want := s.Order(), []rune("14ab"); !reflect.DeepEqual(got, want) {
		t.Fatalf("after a delete: %q, want %q", string(got), string(want))
	}
	for i := 0; i < 5; i++ {
		s.StoreCut(0, line("d"), true)
	}
	if got, want := s.Order(), []rune("1234569ab"); !reflect.DeepEqual(got, want) {
		t.Fatalf("after six deletes: %q, want %q", string(got), string(want))
	}
	if got := s.Get('9'); !reflect.DeepEqual(got, line("three")) {
		t.Fatalf(`"9 = %q, want three`, got.Lines[0].Unpack())
	}
	s.StoreCut(0, line("d"), true) // "9 falls off
	if got, want := s.Order(), []rune("1234567ab"); !reflect.DeepEqual(got, want) {
		t.Fatalf("after seven deletes: %q, want %q", string(got), string(want))
	}

	// A session snapshot keeps the order.
	var r Set
	r.Restore(s.Snapshot())
	if got, want := r.Order(), s.Order(); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored order %q, want %q", string(got), string(want))
	}
	// One from an older govi has no order: name order, then 1 to 9.
	snap := s.Snapshot()
	snap.Order = nil
	r.Restore(snap)
	if got, want := r.Order(), []rune("ab1234567"); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored without order %q, want %q", string(got), string(want))
	}
}
