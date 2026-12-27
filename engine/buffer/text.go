package buffer

import (
	"bytes"
	"io"
)

// LineWriter turns the file bytes written to it into lines, as they come: a
// command's output or a file being read is never in memory a second time as
// one piece. The zero LineWriter is ready to use.
type LineWriter struct {
	pk    Packer
	lines []Image
	part  []byte // a line whose newline has not come yet
	bytes int64
}

func (w *LineWriter) Write(b []byte) (int, error) {
	size := len(b)
	w.bytes += int64(size)
	for {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			break
		}
		line := b[:i]
		if len(w.part) > 0 {
			w.part = append(w.part, line...)
			line = w.part
			w.part = w.part[:0]
		}
		w.lines = append(w.lines, w.pk.PackBytes(line))
		b = b[i+1:]
	}
	w.part = append(w.part, b...)
	return size, nil
}

// Lines returns the lines written, the last one whether or not it ended in a
// newline, and how many bytes they are without the newlines. Nothing may be
// written after it.
func (w *LineWriter) Lines() (lines []Image, chars int64) {
	chars = w.bytes - int64(len(w.lines))
	if len(w.part) > 0 {
		w.lines = append(w.lines, w.pk.PackBytes(w.part))
		w.part = nil
	}
	return w.lines, chars
}

// Bytes is a text to be written once and then read once. It is held in
// pieces, which are freed as they are read, so it does not take the double of
// its size to grow. The zero Bytes is empty.
type Bytes struct{ pieces [][]byte }

func (t *Bytes) Write(b []byte) (int, error) {
	size := len(b)
	for len(b) > 0 {
		n := len(t.pieces)
		if n == 0 || len(t.pieces[n-1]) == cap(t.pieces[n-1]) {
			t.pieces = append(t.pieces, make([]byte, 0, min(max(len(b), 512<<min(n, 7)), scanChunk)))
			n++
		}
		last := &t.pieces[n-1]
		k := min(len(b), cap(*last)-len(*last))
		*last = append(*last, b[:k]...)
		b = b[k:]
	}
	return size, nil
}

func (t *Bytes) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	if len(t.pieces) == 0 {
		return 0, io.EOF
	}
	n := copy(b, t.pieces[0])
	if t.pieces[0] = t.pieces[0][n:]; len(t.pieces[0]) == 0 {
		t.pieces[0] = nil
		t.pieces = t.pieces[1:]
	}
	return n, nil
}

// String returns the text that has not been read.
func (t *Bytes) String() string { return string(bytes.Join(t.pieces, nil)) }
