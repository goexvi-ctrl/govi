package engine

import (
	"os"
	"strings"
	"testing"
)

// D613: a buffer with no file name that has been written is only in the
// throwaway file, so a command that goes to another file is refused without
// "!", as nvi's file_m3 does.
func TestLeavingTemporaryBuffer(t *testing.T) {
	for _, c := range []struct {
		name, keys string
		stays      bool
	}{
		{"edit", ":w\r:e a.txt\r", true},
		{"edit-same", ":w\r:e\r", true},
		{"next", ":w\r:n a.txt\r", true},
		{"tag", ":w\r:tag foo\r", true},
		{"tag-key", "0:w\r\x1d", true},
		{"alternate", ":w\r:e a.txt\r\x1e", true},
		{"recover", ":w\r:recover a.txt\r", true},
		{"bar", ":w|e a.txt\r", true},
		{"autowrite", ":set aw\r:n a.txt\r", true},
		{"edit!", ":w\r:e! a.txt\r", false},
		{"next!", ":w\r:n! a.txt\r", false},
		{"tag!", ":w\r:tag! foo\r", false},
		{"named", ":w new\r:e a.txt\r", false},
		{"undone", "xxxu:e! a.txt\r", false},
		{"named-later", ":w\r:f new\r:e a.txt\r", false},
		{"n-from-named", ":w\r:e! a.txt\r:n a.txt\r", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := argFixture(t)
			if err := os.WriteFile("tags", []byte("foo\ta.txt\t2\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			tmp, err := e.MakeTempFile()
			if err != nil {
				t.Fatal(err)
			}
			if err := e.Open(tmp); err != nil {
				t.Fatal(err)
			}
			e.SetTemporary()
			drive(e, "ifoo\x1b"+c.keys)
			got := d554Tail(e)
			if c.stays {
				if e.scr.name == "a.txt" || !e.scr.tempFile || bufLine(e, 1) != "foo" ||
					!strings.Contains(got, "File is a temporary; exit will discard modifications") {
					t.Errorf("in %s (temporary %v), message %q", e.scr.name, e.scr.tempFile, got)
				}
			} else if e.scr.name != "a.txt" {
				t.Errorf("in %s, want a.txt; message %q", e.scr.name, got)
			}
		})
	}
}
