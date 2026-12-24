package tcell

import (
	"math/rand"
	"strings"
	"testing"
)

// frameOf is a frame of the given rows, 40 columns wide.
func frameOf(rows []string) []frameCell {
	var f []frameCell
	for _, r := range rows {
		for _, c := range r + strings.Repeat(" ", 40-len(r)) {
			f = append(f, frameCell{r: c})
		}
	}
	return f
}

func scrollFor(was, now []string) (top, bottom, n int) {
	a, b, h := frameOf(was), frameOf(now), len(now)
	inPlace, onBlank := rowCosts(a, b, 40, h)
	return findScroll(rowSums(a, 40, h), rowSums(b, 40, h), inPlace, onBlank)
}

func TestFindScroll(t *testing.T) {
	line := func(i int) string { return strings.Repeat(string(rune('a'+i)), 30) }
	var text []string
	for i := range 12 {
		text = append(text, line(i))
	}
	cat := func(parts ...[]string) (out []string) {
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	status := []string{"------ file ------"}
	was := cat(text[1:9], status)
	cases := []struct {
		name           string
		now            []string
		top, bottom, n int
	}{
		{"same", was, 0, 0, 0},
		{"one row changed", cat(text[1:4], []string{"x"}, text[5:9], status), 0, 0, 0},
		{"all new", cat([]string{"1", "2", "3", "4", "5", "6", "7", "8"}, status), 0, 0, 0},
		{"up one", cat(text[2:10], status), 0, 7, 1},
		{"up three", cat(text[4:12], status), 0, 7, 3},
		{"down one", cat(text[0:8], status), 0, 7, -1},
		{"line deleted", cat(text[1:3], text[4:10], status), 2, 7, 1},
		{"line put", cat(text[1:3], []string{"new"}, text[3:8], status), 2, 7, -1},
		{"alike rows", []string{"line 11: some text", "line 12: some text", "line 13: some text",
			"line 14: some text", "line 15: some text", "line 16: some text", "line 17: some text", "x"}, 0, 0, 0},
		{"up one, one row edited", cat(text[2:5], []string{"x"}, text[6:10], status), 0, 7, 1},
	}
	for _, c := range cases {
		if top, bottom, n := scrollFor(was, c.now); top != c.top || bottom != c.bottom || n != c.n {
			t.Errorf("%s: scroll rows %d-%d by %d, want %d-%d by %d", c.name,
				top, bottom, n, c.top, c.bottom, c.n)
		}
	}
}

// Whatever the frames, the scroll found lies on the screen and leaves fewer
// cells to draw than there were.
func TestFindScrollAlwaysSaves(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for i := range 20000 {
		h := 2 + rnd.Intn(8)
		mk := func() []string {
			rows := make([]string, h)
			for y := range rows {
				if k := rnd.Intn(6); k > 0 {
					rows[y] = strings.Repeat(string(rune('a'+k)), 20+2*k)
				}
			}
			return rows
		}
		was, now := mk(), mk()
		top, bottom, n := scrollFor(was, now)
		if n == 0 {
			continue
		}
		if top < 0 || bottom >= h || max(n, -n) > bottom-top {
			t.Fatalf("round %d: scroll rows %d-%d by %d on %d rows", i, top, bottom, n, h)
		}
		moved := append([]string(nil), was...)
		for y := top; y <= bottom; y++ {
			moved[y] = ""
			if y+n >= top && y+n <= bottom {
				moved[y] = was[y+n]
			}
		}
		draw := func(from []string) (cells int) {
			inPlace, _ := rowCosts(frameOf(from), frameOf(now), 40, h)
			for _, c := range inPlace {
				cells += c
			}
			return cells
		}
		if before, after := draw(was), draw(moved); after+minScrollGain >= before {
			t.Fatalf("round %d: scroll rows %d-%d by %d: %d cells to draw, %d without it\n%q\n%q",
				i, top, bottom, n, after, before, was, now)
		}
	}
}
