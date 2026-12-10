package engine

import "testing"

type suspendStubFrontend struct {
	captureFrontend
	suspended bool
}

func (f *suspendStubFrontend) Suspend() error {
	f.suspended = true
	return nil
}

func TestCtrlZSuspend(t *testing.T) {
	fe := &suspendStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)

	e.Input(KeyEvent{Rune: 'z', Mods: ModCtrl})
	if !fe.suspended {
		t.Fatal("^Z should suspend")
	}
}

// TestCtrlZInInsertIsLiteral: ^Z does not suspend from insert mode; it is
// entered like other control characters (nvi has no text-input binding for
// it and turns the tty's suspend character off, D221).
func TestCtrlZInInsertIsLiteral(t *testing.T) {
	fe := &suspendStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)

	e.Input(KeyEvent{Rune: 'i'})
	e.Input(KeyEvent{Rune: 'x'})
	e.Input(KeyEvent{Rune: 'z', Mods: ModCtrl})
	if e.scr.mode != ModeInsert {
		t.Fatalf("expected insert mode after ^Z in insert, got %v", e.scr.mode)
	}
	if fe.suspended {
		t.Fatal("^Z in insert should not suspend")
	}
	if got := string(e.scr.lineView(1)); got != "x\x1a" {
		t.Fatalf("line %q, want %q", got, "x\x1a")
	}
}

func TestExSuspend(t *testing.T) {
	fe := &suspendStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)

	if err := e.exExecute("suspend"); err != nil {
		t.Fatal(err)
	}
	if !fe.suspended {
		t.Fatal(":suspend should suspend")
	}
}

// TestStartupStopD428: stop in a startup script suspends and does not fail
// the source. The screen is not up yet; the host just stops the process
// (nvi cl_suspend's ex branch).
func TestStartupStopD428(t *testing.T) {
	fe := &suspendStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	if err := e.runStartupScript("EXINIT", "stop\nset number"); err != nil {
		t.Fatal(err)
	}
	if !fe.suspended {
		t.Fatal("EXINIT stop did not suspend")
	}
	if !e.scr.opts.Bool("number") {
		t.Fatal("the command after stop did not run")
	}
	if out := e.TakeStartupOutput(); len(out) != 0 {
		t.Fatalf("startup output %q, want none", out)
	}
}

func TestExStop(t *testing.T) {
	fe := &suspendStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)

	if err := e.exExecute("stop"); err != nil {
		t.Fatal(err)
	}
	if !fe.suspended {
		t.Fatal(":stop should suspend")
	}
}

func TestSuspendSecure(t *testing.T) {
	fe := &suspendStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)
	e.exExecute("set secure")

	if err := e.exExecute("suspend"); err == nil {
		t.Fatal("expected secure error")
	}
	if fe.suspended {
		t.Fatal("should not suspend in secure mode")
	}

	e.Input(KeyEvent{Rune: 'z', Mods: ModCtrl})
	if fe.suspended {
		t.Fatal("^Z should not suspend in secure mode")
	}
}

func TestSuspendNoFrontend(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("suspend"); err == nil {
		t.Fatal("expected error without Suspender")
	}
}
