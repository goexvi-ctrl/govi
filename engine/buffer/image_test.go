package buffer

import (
	"slices"
	"testing"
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
			if n > 0 && len(im.text) != n*tc.width {
				t.Errorf("%d runes ending in %#x take %d bytes", n, tc.r, len(im.text))
			}
		}
	}
	if Pack(nil) != (Image{}) {
		t.Error("an empty line is not the zero Image")
	}
}
