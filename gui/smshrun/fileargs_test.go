package smshrun

import "testing"

// The engine expands a file name with a quoted blank by printf (D607).
func TestPrintfWords(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	out, errOut, status, _ := New().Run(`printf '%s\n' ~/a\ b one`, "", dir, 80, 24, never)
	if want := dir + "/a b\none\n"; out != want || status != 0 {
		t.Errorf("%q %q %d, want %q", out, errOut, status, want)
	}
}
