package buffer

import (
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// Pack loses nothing, whatever the runes and the length, and takes the least
// room of its three widths.
func TestPack(t *testing.T) {
	for _, tc := range []struct {
		r     rune
		width int
	}{
		{0, 1}, {'a', 1}, {0xff, 1},
		{0x100, 2}, {0xd800, 2}, {0xffff, 2},
		{0x10000, 4}, {RawByteBase + 0xff, 4}, {-1, 4}, {1 << 30, 4},
	} {
		for _, n := range []int{0, 1, 63, 64, 65, 127, 128, 129, 255, 256, 257, 1000} {
			line := make([]rune, n)
			for i := range line {
				line[i] = rune('a' + i%26)
			}
			if n > 0 {
				line[n-1] = tc.r
			}
			im := Pack(line)
			if got := im.Unpack(); !slices.Equal(got, line) {
				t.Fatalf("%d runes ending in %#x: got %x", n, tc.r, got)
			}
			if _, b := im.bytes(); n > 0 && len(b) != n*tc.width {
				t.Errorf("%d runes ending in %#x take %d bytes", n, tc.r, len(b))
			}
			if got, want := im.AppendTo(nil), EncodeRunes(line); string(got) != string(want) {
				t.Fatalf("%d runes ending in %#x: file bytes %q, want %q", n, tc.r, got, want)
			}
		}
	}
	if Pack(nil) != (Image{}) {
		t.Error("an empty line is not the zero Image")
	}
}

// The Images of one Packer share chunks without touching each other's text,
// at every size around the ones where a chunk or a header changes, and one
// that names an original line may be the last thing in its chunk.
func TestPackerChunks(t *testing.T) {
	var pk Packer
	var ims []Image
	var want []string
	for i := range 20_000 {
		switch i % 5 {
		case 0:
			ims, want = append(ims, pk.line(int64(i)*int64(i))), append(want, "")
		case 1:
			s := strings.Repeat("é日😀"[:[]int{2, 5, 9}[i/5%3]], i%67)
			ims, want = append(ims, pk.PackBytes([]byte(s))), append(want, s)
		default:
			n := i % 300
			if i%997 == 0 {
				n = packChunkMax/8 + i%3 - 1
			}
			s := strings.Repeat(string(rune('a'+i%26)), n)
			ims, want = append(ims, pk.PackBytes([]byte(s))), append(want, s)
		}
	}
	runtime.GC()
	for i, im := range ims {
		oln, ok := im.original()
		if i%5 == 0 {
			if !ok || oln != int64(i)*int64(i) {
				t.Fatalf("image %d is line %d, %v", i, oln, ok)
			}
		} else if ok || string(im.Unpack()) != want[i] {
			t.Fatalf("image %d holds %q, want %q", i, string(im.Unpack()), want[i])
		}
	}
	if im := pk.line(1<<61 - 1); !func() bool { n, ok := im.original(); return ok && n == 1<<61-1 }() {
		t.Error("the largest line number does not survive")
	}
}

// The lines are the same however the text is cut into writes.
func TestLineWriter(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		chars    int64
	}{
		{"", "[]", 0}, {"\n", `[""]`, 0}, {"a", `["a"]`, 1}, {"a\n", `["a"]`, 1},
		{"a\n\nb", `["a" "" "b"]`, 2}, {"abc\n\n", `["abc" ""]`, 3},
		{"\xff\né日\nxyz\n", `["\U0010ffff" "é日" "xyz"]`, 9},
	} {
		for size := 1; size <= len(tc.in)+1; size++ {
			var w LineWriter
			for b := []byte(tc.in); len(b) > 0; {
				n, err := w.Write(b[:min(size, len(b))])
				if err != nil {
					t.Fatal(err)
				}
				b = b[n:]
			}
			lines, chars := w.Lines()
			got := []string{}
			for _, im := range lines {
				got = append(got, string(im.Unpack()))
			}
			if s := fmt.Sprintf("%q", got); s != tc.want || chars != tc.chars {
				t.Errorf("%q in writes of %d: lines %s, %d characters; want %s, %d", tc.in, size, s, chars, tc.want, tc.chars)
			}
		}
	}
}

func TestBytes(t *testing.T) {
	var in strings.Builder
	var b, c Bytes
	for i := range 3000 {
		s := strings.Repeat(string(rune('a'+i%26)), i%200)
		in.WriteString(s)
		b.Write([]byte(s))
		c.Write([]byte(s))
	}
	big := strings.Repeat("long", scanChunk)
	in.WriteString(big)
	b.Write([]byte(big))
	c.Write([]byte(big))
	if b.String() != in.String() {
		t.Error("String is not what was written")
	}
	if err := iotest.TestReader(&b, []byte(in.String())); err != nil {
		t.Error(err)
	}
	if got, err := io.ReadAll(&c); err != nil || string(got) != in.String() {
		t.Errorf("read %d bytes, %v; want %d", len(got), err, in.Len())
	}
}
