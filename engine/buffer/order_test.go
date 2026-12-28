package buffer

import (
	"fmt"
	"strings"
	"testing"
)

// countingSource counts the bytes read from it.
type countingSource struct {
	bytesAt
	n int64
}

func (c *countingSource) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.bytesAt.ReadAt(p, off)
	c.n += int64(n)
	return n, err
}

// Reading a file backward, or in long strides, costs about as much as reading
// it forward: a line is found from the line starts kept for its block, not by
// a scan from the block's first line.
func TestReadOrder(t *testing.T) {
	const lines = 20000
	var b strings.Builder
	want := make([]string, lines)
	for i := range want {
		want[i] = fmt.Sprintf("line %d %s", i, strings.Repeat("x", i%97))
		if i%5000 == 4999 {
			want[i] = strings.Repeat("long ", scanChunk/3) // over several reads
		}
		b.WriteString(want[i])
		if i < lines-1 {
			b.WriteByte('\n') // the last line has no newline
		}
	}
	orders := map[string]func(i int) int{
		"forward":  func(i int) int { return i },
		"backward": func(i int) int { return lines - 1 - i },
		"from both ends": func(i int) int {
			if i%2 == 0 {
				return i / 2
			}
			return lines - 1 - i/2
		},
	}
	for name, order := range orders {
		src := &countingSource{bytesAt: bytesAt(b.String())}
		o, err := newOriginal(src, nil)
		if err != nil {
			t.Fatal(err)
		}
		src.n = 0
		for i := range lines {
			n := order(i)
			got, err := o.view(int64(n))
			if err != nil || string(got) != want[n] {
				t.Fatalf("%s: line %d = %.40q, %v; want %.40q", name, n, string(got), err, want[n])
			}
		}
		if name != "from both ends" && src.n > 8*src.Size() { // was hundreds of times its size
			t.Errorf("%s: read %d bytes of a file of %d", name, src.n, src.Size())
		}
	}
}

func depth(n *node) int {
	if n == nil {
		return 0
	}
	return 1 + max(depth(n.left), depth(n.right))
}

// The tree stays shallow however the edits go through the file, and lines
// stored one after another share a node.
func TestTreeDepth(t *testing.T) {
	const lines = 60000
	text := []byte(strings.Repeat("line\n", lines))
	edits := map[string]func(p *Paged){
		"set every third": func(p *Paged) {
			for i := int64(1); i <= lines; i += 3 {
				p.Set(i, []rune("x"))
			}
		},
		"delete every third, backward": func(p *Paged) {
			for i := int64(lines); i >= 1; i -= 3 {
				p.Delete(i)
			}
		},
		"insert at line 1": func(p *Paged) {
			for range lines / 3 {
				p.Insert(1, []rune("x"))
			}
		},
	}
	for name, edit := range edits {
		p := NewPagedBytes(text)
		edit(p)
		if d := depth(p.root); d > 80 { // about 40 is usual
			t.Errorf("%s: depth %d", name, d)
		}
	}
	p := NewPagedBytes(text)
	for i := int64(1); i <= lines; i++ {
		p.Set(i, []rune("x"))
	}
	if d := depth(p.root); d != 1 {
		t.Errorf("every line set in turn: depth %d, want one node", d)
	}
}

// An image put into the buffer more than once is one line for each: no edit
// of one shows in the others, or in the image.
func TestInsertImage(t *testing.T) {
	for name, s := range map[string]LineStore{"paged": NewPagedBytes([]byte("a\nb\n")), "mem": NewMem()} {
		im := Pack([]rune("shared"))
		for i := int64(1); i <= 3; i++ {
			s.InsertImage(i, im)
		}
		s.Extend(2, []rune("!!"))
		s.Set(3, []rune("other"))
		s.Delete(1)
		if got, err := s.Runes(im); err != nil || string(got) != "shared" {
			t.Errorf("%s: the image became %q, %v", name, string(got), err)
		}
		for i, want := range []string{"shared!!", "other"} {
			if got, err := s.Get(int64(i + 1)); err != nil || string(got) != want {
				t.Errorf("%s: line %d = %q, %v; want %q", name, i+1, string(got), err, want)
			}
		}
	}
}

// WriteLines writes what the lines hold, whatever the mix of edited lines and
// lines of the file, and stops where it is told to.
func TestWriteLines(t *testing.T) {
	var b strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&b, "l%d \xe9 é %s\n", i, strings.Repeat("y", i%50))
		if i == 3000 {
			b.WriteString(strings.Repeat("long", writeRunMax/3) + "\n")
		}
	}
	b.WriteString("no newline")
	edits := map[string]func(p *Paged){
		"none": func(p *Paged) {},
		"some": func(p *Paged) {
			for i := int64(1); i <= p.Lines(); i += 1 + i%7 {
				p.Set(i, DecodeString(fmt.Sprintf("new %d \xff", i)))
			}
			p.Delete(100)
			p.Delete(1)
			p.Insert(2000, nil)
			p.Append(p.Lines(), []rune("end"))
		},
		"all": func(p *Paged) {
			for i := int64(1); i <= p.Lines(); i++ {
				p.Set(i, []rune("zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"))
			}
		},
	}
	for name, edit := range edits {
		p := NewPagedBytes([]byte(b.String()))
		edit(p)
		n := p.Lines()
		for _, r := range [][2]int64{{1, n}, {1, 1}, {n, n}, {1000, 1100}, {1024, 1025}, {2990, 3010}, {5, 4}} {
			var want []byte
			for i := r[0]; i <= r[1]; i++ {
				line, err := p.View(i)
				if err != nil {
					t.Fatal(err)
				}
				want = append(AppendEncoded(want, line), '\n')
			}
			var got strings.Builder
			lines, size, err := WriteLines(p, &got, r[0], r[1], false, nil)
			if err != nil || got.String() != string(want) || lines != r[1]-r[0]+1 || size != int64(len(want)) {
				t.Errorf("%s %v: %d lines, %d bytes, %v; same text: %v", name, r, lines, size, err, got.String() == string(want))
			}
			if r[1] < r[0] {
				continue
			}
			got.Reset()
			want = want[:len(want)-1]
			lines, size, err = WriteLines(p, &got, r[0], r[1], true, nil)
			if err != nil || got.String() != string(want) || lines != r[1]-r[0]+1 || size != int64(len(want)) {
				t.Errorf("%s %v noeol: %d lines, %d bytes, %v; same text: %v", name, r, lines, size, err, got.String() == string(want))
			}
		}
		calls := 0
		var got strings.Builder
		lines, size, err := WriteLines(p, &got, 1, n, false, func() bool { calls++; return calls > 2 })
		if err != ErrStopped || lines == 0 || lines == n || size != int64(got.Len()) || int64(strings.Count(got.String(), "\n")) != lines {
			t.Errorf("%s stopped: %d lines, %d bytes of %d, %v", name, lines, size, got.Len(), err)
		}
	}
}
