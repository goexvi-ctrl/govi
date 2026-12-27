package undo

import (
	"iter"
	"math"

	"govi/engine/buffer"
)

const (
	recKindMask = 1<<2 - 1

	recReset = 1 << 2
	recRpt   = 1 << 3
	recTyped = 1 << 4

	recLineShift = 5
)

func newRec(kind recKind, lno int64) rec { return rec{what: uint64(kind) | uint64(lno)<<recLineShift} }

func (r *rec) kind() recKind       { return recKind(r.what & recKindMask) }
func (r *rec) lno() int64          { return int64(r.what >> recLineShift) }
func (r *rec) is(flag uint64) bool { return r.what&flag != 0 }
func (r *rec) mark(flag uint64)    { r.what |= flag }

// newMarkRec returns a recMark rec. It has no line text, and keeps the mark's
// name and column in the place of it.
func newMarkRec(name rune, lno int64, col int) rec {
	r := newRec(recMark, lno)
	r.before = buffer.Pack([]rune{name, rune(col)})
	return r
}

// markAt returns the name and the column of a recMark rec.
func (r *rec) markAt() (name rune, col int) {
	v := r.before.Unpack()
	return v[0], int(v[1])
}

// recList is the records of a change set, which only grows at its end, and of
// which only the last one is ever changed. A command that changes a million
// lines makes a million records, mostly of one kind and for one line after
// the other, or for the same line again and again. So the kinds, flags and
// line numbers are kept as runs of a steady step, and each record takes only
// the images it has: 8 bytes for a line inserted or deleted, 16 for one
// changed.
type recList struct {
	runs   buffer.Chunks[recRun]
	images buffer.Chunks[buffer.Image]
	last   rec // not in runs and images yet
	n      int
}

// recRun is n records whose what is what, what+step, what+2*step and so on;
// the steps do not touch the kind and the flags.
type recRun struct {
	what uint64
	n    uint32
	step int32 // in lines
}

func (r *recRun) at(i int64) uint64 { return r.what + uint64(i*int64(r.step))<<recLineShift }

// images tells which images a record has: a line that is set both, one that
// is inserted the text it has after, and before that the text it was
// inserted with if that was changed (recReset), one that is deleted the text
// before.
func (r *rec) images() (before, after bool) {
	switch r.kind() {
	case recSet:
		return true, true
	case recInsert:
		return r.is(recReset), true
	default:
		return true, false
	}
}

func (l *recList) Len() int { return l.n }

// Last returns the last record of a list that is not empty. The pointer is
// good until the next Append.
func (l *recList) Last() *rec { return &l.last }

func (l *recList) Append(r rec) {
	if l.n > 0 {
		l.pack(&l.last)
	}
	l.last = r
	l.n++
}

// pack adds r to the runs and the images.
func (l *recList) pack(r *rec) {
	before, after := r.images()
	if before {
		l.images.Append(r.before)
	}
	if after {
		l.images.Append(r.after)
	}
	if k := l.runs.Len(); k > 0 {
		run := l.runs.At(k - 1)
		step := r.lno() - int64(run.at(int64(run.n)-1)>>recLineShift)
		if run.n == 1 && step == int64(int32(step)) {
			run.step = int32(step)
		}
		if run.n < math.MaxUint32 && run.at(int64(run.n)) == r.what {
			run.n++
			return
		}
	}
	l.runs.Append(recRun{what: r.what, n: 1})
}

// All ranges over the records, first to last. The list must not change
// meanwhile.
func (l *recList) All() iter.Seq[rec] {
	return func(yield func(rec) bool) {
		k := 0
		for i := range l.runs.Len() {
			run := *l.runs.At(i)
			for j := range int64(run.n) {
				r := rec{what: run.at(j)}
				before, after := r.images()
				if before {
					r.before = *l.images.At(k)
					k++
				}
				if after {
					r.after = *l.images.At(k)
					k++
				}
				if !yield(r) {
					return
				}
			}
		}
		if l.n > 0 {
			yield(l.last)
		}
	}
}

// Backward is All, last to first.
func (l *recList) Backward() iter.Seq[rec] {
	return func(yield func(rec) bool) {
		if l.n == 0 || !yield(l.last) {
			return
		}
		k := l.images.Len()
		for i := l.runs.Len() - 1; i >= 0; i-- {
			run := *l.runs.At(i)
			for j := int64(run.n) - 1; j >= 0; j-- {
				r := rec{what: run.at(j)}
				before, after := r.images()
				if after {
					k--
					r.after = *l.images.At(k)
				}
				if before {
					k--
					r.before = *l.images.At(k)
				}
				if !yield(r) {
					return
				}
			}
		}
	}
}
