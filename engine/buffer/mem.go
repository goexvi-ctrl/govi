package buffer

// Mem is an in-memory LineStore backed by a slice of lines. It is used for
// scratch buffers, small files, and as the reference implementation that the
// paged store is differential-tested against. Each stored line owns its rune
// slice: callers' slices are copied on the way in, Get hands out a copy, and
// View hands out the stored slice itself, which is never modified in place.
type Mem struct {
	lines [][]rune
}

// NewMem returns an empty in-memory store.
func NewMem() *Mem { return &Mem{} }

// NewMemFromLines returns a store seeded with copies of the given lines.
func NewMemFromLines(lines [][]rune) *Mem {
	m := &Mem{lines: make([][]rune, len(lines))}
	for i, ln := range lines {
		m.lines[i] = cloneRunes(ln)
	}
	return m
}

func (m *Mem) Lines() int64 { return int64(len(m.lines)) }

func (m *Mem) Get(lno int64) ([]rune, error) {
	if lno < 1 || lno > int64(len(m.lines)) {
		return nil, ErrNoSuchLine
	}
	return cloneRunes(m.lines[lno-1]), nil
}

func (m *Mem) View(lno int64) ([]rune, error) {
	if lno < 1 || lno > int64(len(m.lines)) {
		return nil, ErrNoSuchLine
	}
	return clip(m.lines[lno-1]), nil
}

func (m *Mem) Image(lno int64) Image {
	if lno < 1 || lno > int64(len(m.lines)) {
		return Image{}
	}
	return Pack(m.lines[lno-1])
}

func (m *Mem) Own(lno int64) (Image, error) { return m.Image(lno), nil }

func (m *Mem) Runes(im Image) ([]rune, error) { return im.Unpack(), nil }

func (m *Mem) Set(lno int64, line []rune) {
	if lno < 1 || lno > int64(len(m.lines)) {
		return
	}
	m.lines[lno-1] = cloneRunes(line)
}

func (m *Mem) SetImage(lno int64, im Image) { m.Set(lno, im.Unpack()) }

// Extend grows line lno in place when its backing array has room. Mem never
// hands out its stored slice with spare capacity (Set/Insert store exact-size
// copies, View clips what it returns), so the runes past a stored line's
// length have never been visible to anyone and may be written.
func (m *Mem) Extend(lno int64, suffix []rune) {
	if lno < 1 || lno > int64(len(m.lines)) {
		return
	}
	m.lines[lno-1] = append(m.lines[lno-1], suffix...)
}

func (m *Mem) Insert(lno int64, line []rune) {
	idx := min(max(lno-1, 0), int64(len(m.lines)))
	m.lines = append(m.lines, nil)
	copy(m.lines[idx+1:], m.lines[idx:])
	m.lines[idx] = cloneRunes(line)
}

func (m *Mem) InsertImage(lno int64, im Image) { m.Insert(lno, im.Unpack()) }

func (m *Mem) Append(lno int64, line []rune) { m.Insert(lno+1, line) }

func (m *Mem) Delete(lno int64) {
	if lno < 1 || lno > int64(len(m.lines)) {
		return
	}
	idx := lno - 1
	copy(m.lines[idx:], m.lines[idx+1:])
	m.lines[len(m.lines)-1] = nil
	m.lines = m.lines[:len(m.lines)-1]
}

// clip returns r with its capacity limited to its length, so an append by a
// caller reallocates instead of writing into a store-owned backing array.
func clip(r []rune) []rune { return r[:len(r):len(r)] }

func cloneRunes(r []rune) []rune {
	if r == nil {
		return []rune{}
	}
	out := make([]rune, len(r))
	copy(out, r)
	return out
}
