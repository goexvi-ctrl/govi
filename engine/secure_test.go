package engine

import "testing"

// D145: secure may not be turned off (nvi common/options.c: secure is
// OPT_NOUNSET; opts_set message 291). "nosecure" is refused before "=" and "?"
// are looked at. ("secure!" is no option at all, D137.)
func TestSetSecureMayNotBeTurnedOff(t *testing.T) {
	const want = "set: the secure option may not be turned off"
	for _, arg := range []string{"nosecure", "nosecure?", "nosecure=0"} {
		e, _, _ := newTestEngine(t, "x\n")
		if err := e.exExecute("set secure"); err != nil {
			t.Fatal(err)
		}
		err := e.exExecute("set " + arg)
		if err == nil || err.Error() != want {
			t.Fatalf(":set %s: err = %v, want %q", arg, err, want)
		}
		if !e.scr.opts.Bool("secure") {
			t.Fatalf(":set %s turned secure off", arg)
		}
		if err := e.exExecute("!echo hi"); err == nil {
			t.Fatalf(":set %s: :!cmd ran with secure set", arg)
		}
	}
}

// nvi refuses "nosecure" with secure off too, and so ends a startup file its
// own :mkexrc wrote at that line. govi has nothing to turn off, and goes on
// (user, 2026-12-29; D128).
func TestSetNoSecureWhenOff(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.runStartupScript(".exrc", "set nosecure\nset sw=3\n"); err != nil {
		t.Fatal(err)
	}
	if out := e.TakeStartupOutput(); len(out) > 0 || e.scr.opts.Int("shiftwidth") != 3 {
		t.Errorf("output %q, sw %d", out, e.scr.opts.Int("shiftwidth"))
	}
	if e.scr.opts.Bool("secure") {
		t.Error(":set nosecure turned secure on")
	}
}

// nvi opts_set goes on with the other arguments after an error, then fails
// the command, so the rest of a | chain is dropped.
func TestSetContinuesAfterError(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.exExecute("set secure")
	if err := e.exExecute("set nosecure ai sw=3"); err == nil {
		t.Fatal("want an error")
	}
	if !e.scr.opts.Bool("autoindent") || e.scr.opts.Int("shiftwidth") != 3 {
		t.Fatalf("ai=%v sw=%d, want ai set and sw=3",
			e.scr.opts.Bool("autoindent"), e.scr.opts.Int("shiftwidth"))
	}
	if err := e.exExecute("set nosecure|set list"); err == nil {
		t.Fatal("want an error")
	}
	if e.scr.opts.Bool("list") {
		t.Fatal("the command after the failed :set ran")
	}
}

// secure is global in nvi (OPT_GLOBAL, common/options.c opts_init): setting
// it in one screen applies to the other split screens and to background ones,
// so a shell command cannot be run from another screen.
func TestSecureIsGlobal(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	typeColon(e, "E")
	if len(e.screens) != 2 {
		t.Fatalf("screens = %d, want 2", len(e.screens))
	}
	typeColon(e, "set secure")
	drive(e, "\x17w")
	if !e.scr.opts.Bool("secure") {
		t.Fatal("the other split screen is not secure")
	}
	if err := e.exExecute("!echo hi"); err == nil {
		t.Fatal(":!cmd ran in the other split screen")
	}

	e, _, _ = newTestEngine(t, "one\ntwo\n")
	typeColon(e, "E")
	typeColon(e, "bg")
	if len(e.bg) != 1 {
		t.Fatalf("background screens = %d, want 1", len(e.bg))
	}
	typeColon(e, "set secure")
	typeColon(e, "fg")
	if !e.scr.opts.Bool("secure") {
		t.Fatal("the background screen is not secure after :fg")
	}
	if err := e.exExecute("!echo hi"); err == nil {
		t.Fatal(":!cmd ran in the foregrounded screen")
	}
}
