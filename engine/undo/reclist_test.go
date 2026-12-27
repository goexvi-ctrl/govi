package undo

import (
	"math/rand/v2"
	"slices"
	"testing"

	"govi/engine/buffer"
)

// A recList gives back the records put into it, in both directions, whatever
// the kinds, the flags and the way the line numbers go.
func TestRecList(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 9))
	flags := []uint64{0, 0, 0, recReset, recRpt, recTyped, recReset | recRpt}
	for round := range 300 {
		var l recList
		var want []rec
		lno, step := int64(1), int64(1)
		kind, flag := recSet, uint64(0)
		for range rng.IntN(200) * (1 + round%50) {
			if rng.IntN(10) == 0 {
				kind = recKind(rng.IntN(4))
				flag = flags[rng.IntN(len(flags))]
			}
			switch rng.IntN(20) {
			case 0:
				lno = 1 + rng.Int64N(1<<58) // a step that fits no int32
			case 1:
				lno = 1 + rng.Int64N(1000)
			case 2:
				step = rng.Int64N(5) - 2
			}
			lno = max(lno+step, 1)
			r := newRec(kind, lno)
			if kind == recInsert {
				r.mark(flag)
			}
			before, after := r.images()
			if before {
				r.before = buffer.Pack([]rune{rune(len(want)), 'b'})
			}
			l.Append(r)
			if after { // as takeAfter does
				r.after = buffer.Pack([]rune{rune(len(want)), 'a'})
				l.Last().after = r.after
			}
			want = append(want, r)
			if l.Len() != len(want) || *l.Last() != r {
				t.Fatalf("round %d: %d records, the last %v; want %d, %v", round, l.Len(), *l.Last(), len(want), r)
			}
		}
		if got := slices.Collect(l.All()); !slices.Equal(got, want) {
			t.Fatalf("round %d: All gives other records", round)
		}
		got := slices.Collect(l.Backward())
		slices.Reverse(got)
		if !slices.Equal(got, want) {
			t.Fatalf("round %d: Backward gives other records", round)
		}
		for range l.All() {
			break
		}
		for range l.Backward() {
			break
		}
	}
}

// The records of a change to one line after another are one run.
func TestRecListRuns(t *testing.T) {
	for _, step := range []int64{-1, 0, 1} {
		var l recList
		for i := range int64(100_000) {
			l.Append(newRec(recDelete, 200_000+i*step))
		}
		if l.runs.Len() != 1 {
			t.Errorf("step %d: %d runs", step, l.runs.Len())
		}
	}
}

// A session file with a record of a kind there is not, which only a damaged
// one has, is read without it.
func TestRestoreUnknownKind(t *testing.T) {
	l := New(buffer.NewPagedBytes([]byte("a\n")))
	l.OnMark = func(rune, int64, int) {}
	l.Restore(Snapshot{Undo: []ChangeSet{{Records: []Record{
		{Kind: 7, Line: 1}, {Kind: -1, Line: 1}, {Kind: KindSet, Line: 1, Before: "b", After: "a"},
	}}}})
	l.Undo()
	if got, _ := l.store.Get(1); string(got) != "b" {
		t.Errorf("after undo: %q", string(got))
	}
}
