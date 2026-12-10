package engine

import (
	"strings"
	"testing"
)

// TestMapFileStatusOneCommand is D513. nvi's vi loop resolves a one-line
// file status after :e and sets VIP_S_MODELINE (vi/vs_msg.c vs_resolve).
// The next vs_paint skips vs_modeline, so the status stays for one
// following command. A paint while more mapped keys wait clears the flag
// without redrawing, so a second command replaces the row. A scroll of
// less than half a screen (vs_sm_1up / vs_deleteln), a line delete on the
// screen, r's refresh before its character, and the first change's
// recovery busy message blank the row themselves. The wording is govi's
// file line (D193); only whether it is shown is nvi's.
func TestMapFileStatusOneCommand(t *testing.T) {
	cases := []struct {
		tail string
		keep bool
	}{
		{"20G", true},
		{"5G", true},
		{"G", true},
		{"j", true},
		{"1G", true},
		{"l", true},
		{"k", true},
		{"w", true},
		{"$", true},
		{"2j", true},
		{"3j", true},
		{"21G", true},
		{"23G", true},
		{"40G", true},
		{"X", true},
		{"", true},
		{"jj", false},
		{"jx", false},
		{"xj", false},
		{"x", false},
		{"30G", false},
		{"24G", false},
		{"25G", false},
		{"dd", false},
		{"rZ", false},
		{"~", false},
	}
	for _, c := range cases {
		name := c.tail
		if name == "" {
			name = "e only"
		}
		t.Run(name, func(t *testing.T) {
			e := mapPlaceFixture(t, "a.txt")
			if err := e.exExecute("map Q :e b.txt\x16\r" + c.tail); err != nil {
				t.Fatal(err)
			}
			drive(e, "Q")
			got := msgOf(e)
			shown := strings.Contains(got, "b.txt")
			if shown != c.keep {
				t.Fatalf("status %q, keep %v", got, c.keep)
			}
		})
	}
}

// TestMapFileStatusInsert is the text-input half of the same rule. v_txt
// force-paints as insert starts (v_txt.c), which consumes VIP_S_MODELINE
// without drawing, so an insert that is still waiting on its first
// character keeps the file status. The refresh when the input next waits
// for a key (no mapped key left) replaces the row, as does leaving insert.
func TestMapFileStatusInsert(t *testing.T) {
	cases := []struct {
		tail string
		keep bool
		mode Mode
	}{
		{"i", true, ModeInsert},
		{"i\x1b", false, ModeCommand},
		{"iX", false, ModeInsert},
		{"iX\x1b", false, ModeCommand},
	}
	for _, c := range cases {
		name := strings.ReplaceAll(c.tail, "\x1b", "ESC")
		t.Run(name, func(t *testing.T) {
			e := mapPlaceFixture(t, "a.txt")
			if err := e.exExecute("map Q :e b.txt\x16\r" + c.tail); err != nil {
				t.Fatal(err)
			}
			drive(e, "Q")
			if e.scr.mode != c.mode {
				t.Fatalf("mode %v, want %v", e.scr.mode, c.mode)
			}
			shown := strings.Contains(msgOf(e), "b.txt")
			if shown != c.keep {
				t.Fatalf("status %q, keep %v", msgOf(e), c.keep)
			}
		})
	}
}

// TestMapFileStatusTypedStillClears: a command typed after :e is not
// protected. The flag is consumed by the refresh that shows the status,
// and the typed command's paint replaces the row.
func TestMapFileStatusTypedStillClears(t *testing.T) {
	e := mapPlaceFixture(t, "a.txt")
	typeColon(e, "e b.txt")
	if !strings.Contains(msgOf(e), "b.txt") {
		t.Fatalf("after :e, status %q", msgOf(e))
	}
	drive(e, "j")
	if got := msgOf(e); got != "" {
		t.Fatalf("typed j left %q", got)
	}
}

// TestMapFileStatusSecondChangeKeeps: rcv_init runs only on the first
// change of a file. An x after :e of a file that is already modified
// (still open in another screen) does not busy-clear the status, and one
// command keeps it.
func TestMapFileStatusSecondChangeKeeps(t *testing.T) {
	e := mapPlaceFixture(t, "a.txt")
	typeColon(e, "e b.txt")
	drive(e, "x")
	if !e.scr.modified || e.scr.recoverPath == "" {
		t.Fatalf("modified %v recovery %q", e.scr.modified, e.scr.recoverPath)
	}
	// The other screen keeps b.txt's file, so :e b.txt shares it instead
	// of reading a fresh copy (file_init, same device and inode).
	typeColon(e, "E a.txt")
	if err := e.exExecute("map Q :e b.txt\x16\rx"); err != nil {
		t.Fatal(err)
	}
	drive(e, "Q")
	if got := msgOf(e); !strings.Contains(got, "b.txt") {
		t.Fatalf("second change cleared %q", got)
	}
}
