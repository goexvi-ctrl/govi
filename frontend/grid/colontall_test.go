package grid_test

import (
	"strings"
	"testing"
)

// D467: a colon line taller than the window shows its tail, with the cursor
// on the bottom row just past the text, as nvi's terminal does (nvi on a
// 6x20 screen: last row 11 b's, cursor (5,11)).
func TestColonTallerThanWindow(t *testing.T) {
	b20 := strings.Repeat("b", 20)
	g := openFold(t, "hello\n", 6, 20, ":"+strings.Repeat("b", 130))
	checkRows(t, &g, []string{b20, b20, b20, b20, b20, strings.Repeat("b", 11)}, 5, 11)

	// Exactly full rows: the cursor starts the bottom row.
	g = openFold(t, "hello\n", 6, 20, ":"+strings.Repeat("a", 119))
	checkRows(t, &g, []string{strings.Repeat("a", 20), strings.Repeat("a", 20), strings.Repeat("a", 20),
		strings.Repeat("a", 20), strings.Repeat("a", 20), ""}, 5, 0)
}
