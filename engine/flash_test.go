package engine

import "testing"

// flashFrontend counts bells and flashes.
type flashFrontend struct {
	captureFrontend
	rung, flashed int
}

func (f *flashFrontend) Bell()  { f.rung++ }
func (f *flashFrontend) Flash() { f.flashed++ }

// The flash option chooses what a bell does, and ex mode always beeps (nvi
// cl_bell, D602).
func TestFlashOption(t *testing.T) {
	fe := &flashFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 80)
	ex(t, e, "set recdir="+t.TempDir())
	if err := e.Open(writeTemp(t, t.TempDir(), "f", "one\n")); err != nil {
		t.Fatal(err)
	}
	check := func(what, keys string, rung, flashed int) {
		t.Helper()
		fe.rung, fe.flashed = 0, 0
		drive(e, keys)
		if fe.rung != rung || fe.flashed != flashed {
			t.Errorf("%s: %d bells, %d flashes; want %d, %d", what, fe.rung, fe.flashed, rung, flashed)
		}
	}
	check("default", "h", 0, 1)
	check("rung at once", "\x03", 0, 1)
	ex(t, e, "set noflash")
	check("noflash", "h", 1, 0)
	ex(t, e, "set flash")
	check("flash", "h", 0, 1)
	e.scr.mode = ModeExText
	e.fe.Bell()
	if fe.rung != 1 {
		t.Error("ex mode did not ring the bell")
	}
}
