package shell

import (
	"strings"
	"testing"
)

// The formatting is tested in package textfmt; this is the command in ish.
func TestFmt(t *testing.T) {
	const text = "The quick brown fox jumps over the lazy dog.\nIt then\nsleeps.\n"
	for _, tc := range []struct {
		name, src, want string
		status          int
	}{
		{"stdin", "fmt -30", "The quick brown fox jumps over\nthe lazy dog.  It then sleeps.\n", 0},
		{"head leaves early", "fmt 20 25 | head -n 1", "The quick brown fox\n", 0},
		{"missing file", "fmt nosuch", "fmt: nosuch: no such file or directory\n", 66},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, status := runIn(t, tc.src, text); got != tc.want || status != tc.status {
				t.Errorf("got %q status %d, want %q status %d", got, status, tc.want, tc.status)
			}
		})
	}
	if got, status := runIn(t, "fmt -q", text); !strings.HasPrefix(got, "fmt: illegal option -- q\nusage: fmt") || status != 64 {
		t.Errorf("fmt -q: got %q status %d", got, status)
	}
}
