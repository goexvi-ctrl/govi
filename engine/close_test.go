package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// Close closes the files of the background screens too (review G-13): a GUI
// host closes many engines in one process.
func TestCloseBackgroundScreens(t *testing.T) {
	e, _, path := newTestEngine(t, "one\n")
	other := filepath.Join(filepath.Dir(path), "other.txt")
	if err := os.WriteFile(other, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"Edit " + other, "bg"} {
		if err := e.exExecute(c); err != nil {
			t.Fatal(c, err)
		}
	}
	if len(e.screens) != 1 || len(e.bg) != 1 {
		t.Fatalf("%d screens, %d in the background", len(e.screens), len(e.bg))
	}
	fg, bg := e.screens[0].file, e.bg[0].file
	if fg == nil || bg == nil {
		t.Fatal("a screen holds no file")
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fg.Close(); err == nil {
		t.Error("the displayed screen's file was still open")
	}
	if err := bg.Close(); err == nil {
		t.Error("the background screen's file was still open")
	}
}
