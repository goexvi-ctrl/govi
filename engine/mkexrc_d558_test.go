package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D558: :mkexrc leaves noprint out while it has no value, as nvi does, and
// writes it once it is set.
func TestMkexrcNoprint(t *testing.T) {
	for _, c := range []struct{ set, want string }{
		{"", ""},
		{":set noprint=ab\r", "set noprint=ab"},
	} {
		f := filepath.Join(t.TempDir(), "rc")
		e, _, _ := newTestEngine(t, "one\n")
		drive(e, c.set+":mkexrc "+f+"\r")
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "set noprint=") {
				got = l
			}
		}
		if got != c.want {
			t.Errorf("after %q: %q, want %q", c.set, got, c.want)
		}
	}
}
