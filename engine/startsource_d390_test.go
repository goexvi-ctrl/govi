package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestStartupSourcedErrorPlaceD390: an error in a file that a startup source
// reads with :so names only that file and its line, as nvi's msgq does; an
// informational message has no place and is not inverse.
func TestStartupSourcedErrorPlaceD390(t *testing.T) {
	const discard = "Ex command failed: pending commands discarded"
	dir := t.TempDir()
	t.Chdir(dir)
	for name, text := range map[string]string{
		"sub":  "set ic\nfoo\nset list\n",
		"nest": "so sub\n",
		"sys":  "so nonexist",
		"info": "tagpop\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		text string
		out  []string
		inv  []bool
	}{
		{"set ai\nso sub\nset nu", []string{"sub, 2: The foo command is unknown", "sub, 2: " + discard}, []bool{true, true}},
		{"so nest", []string{"sub, 2: The foo command is unknown", "sub, 2: " + discard}, []bool{true, true}},
		{"so sys", []string{"Error: sys, 1: nonexist: No such file or directory", "sys, 1: " + discard}, []bool{true, true}},
		{"so info", []string{"The tags stack is empty", "info, 1: " + discard}, []bool{false, true}},
		{"so sub2", []string{"Error: EXINIT, 1: sub2: No such file or directory"}, []bool{true}},
	} {
		e := newUnsizedEngine(t)
		if err := e.runStartupScript("EXINIT", c.text); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(e.startupOut, c.out) || !reflect.DeepEqual(e.startupInv, c.inv) {
			t.Errorf("%q: %q %v\nwant %q %v", c.text, e.startupOut, e.startupInv, c.out, c.inv)
		}
	}
}
