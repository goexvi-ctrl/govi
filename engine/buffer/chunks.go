package buffer

// chunkLen is how many elements a chunk of Chunks holds.
const chunkLen = 4096

// Chunks is a list that only grows at its end, held in chunks. Growing a
// slice of a million elements copies all of them every time and needs room
// for both copies meanwhile; here nothing is copied after the first chunk.
type Chunks[T any] struct {
	c [][]T
	n int
}

func (l *Chunks[T]) Len() int { return l.n }

// At returns element i. The pointer is good until the next Append.
func (l *Chunks[T]) At(i int) *T { return &l.c[i/chunkLen][i%chunkLen] }

func (l *Chunks[T]) Append(v T) {
	k := l.n / chunkLen
	if k == len(l.c) {
		var c []T
		if k > 0 {
			c = make([]T, 0, chunkLen)
		}
		l.c = append(l.c, c)
	}
	l.c[k] = append(l.c[k], v)
	l.n++
}
