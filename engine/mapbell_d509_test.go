package engine

import "testing"

// TestMapFailureRingsOnce is D509: nvi's M_BERR messages only schedule the
// bell (G_BELLSCHED, common/msg.c msgq), and vs_resolve rings it once when
// no mapped keys wait. A command that fails in a map, with the "mapped keys
// discarded" that follows, rings one bell; govi rang two. Bells nvi rings
// at once (scr_bell: <Esc> after a count) still ring on their own, and keys
// pushed by @, which are not mapped, resolve after each command. The counts
// are the nvi oracle's, from goterm.
func TestMapFailureRingsOnce(t *testing.T) {
	cases := []struct {
		name, mapping, keys string
		bells               int
	}{
		{"20Gjj", "map Q 20Gjj", "Q", 1},
		{"kkx", "map Q kkx", "Q", 1},
		{"10jx", "map Q 10jx", "Q", 1},
		{"20G", "map Q 20G", "Q", 1},
		{"9rxx", "map Q 9rxx", "Q", 1},
		{"twice", "map Q kk", "QQ", 2},
		{"count escape", "map Q 1\x16\x1bx", "Q", 2},
		{"count escape alone", "map Q 1\x16\x1b", "Q", 1},
		{"search", "map Q /zzz\x16\rx", "Q", 1},
		{"ex command", "map Q :tagpop\x16\rx", "Q", 1},
	}
	for _, c := range cases {
		e, fe, _ := newTestEngine(t, prefixedLines("a", 6))
		if err := e.exExecute(c.mapping); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		fe.bells = 0
		drive(e, c.keys)
		if fe.bells != c.bells {
			t.Errorf("%s: %d bells, want %d", c.name, fe.bells, c.bells)
		}
		if bufLine(e, 1) != "a1" {
			t.Errorf("%s: the rest of the map ran: line 1 %q", c.name, bufLine(e, 1))
		}
	}

	// Typed keys ring per command, as before.
	e, fe, _ := newTestEngine(t, prefixedLines("a", 6))
	drive(e, "kk")
	if fe.bells != 2 {
		t.Errorf("typed kk: %d bells, want 2", fe.bells)
	}
	// An @ buffer's keys are not mapped: both failures ring.
	e, fe, _ = newTestEngine(t, prefixedLines("a", 6))
	drive(e, "Gokkx\x1b\"ayy1G")
	fe.bells = 0
	drive(e, "@a")
	if fe.bells != 2 {
		t.Errorf("@a kkx: %d bells, want 2", fe.bells)
	}
}
