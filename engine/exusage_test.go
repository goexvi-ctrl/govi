package engine

import (
	"strings"
	"testing"
)

// TestExUsageCoverage checks that every govi ex command has an entry in
// nvi's command table (or is govi's own :gui), so :exusage can describe it
// and a usage error can quote it.
func TestExUsageCoverage(t *testing.T) {
	for _, d := range exCmds {
		if exUsageFor(d.full) == nil {
			t.Errorf("exUsageTable has no entry for %q", d.full)
			continue
		}
		if d.summary == "" || d.usage == "" {
			t.Errorf("command %q missing summary/usage after init", d.full)
		}
	}
}

func TestExHelp(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("help"); err != nil {
		t.Fatal(err)
	}
	out := e.scr.pendingOutput
	if len(out) < 4 {
		t.Fatalf("help output = %v", out)
	}
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, "viusage") || !strings.Contains(joined, "exusage") {
		t.Fatalf("help missing usage hints: %q", joined)
	}
}

func TestExUsageList(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("exusage"); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(e.scr.pendingOutput, "\n")
	for _, name := range []string{"delete:", "write:", "help:", "file:"} {
		if !strings.Contains(joined, name) {
			t.Errorf("exusage list missing %q\n%s", name, joined)
		}
	}
}

func TestExUsageCommand(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("exusage write"); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(e.scr.pendingOutput, "\n")
	if joined != "Command: write the file\n  Usage: [line [,line]] w[rite][!] [ !cmd | [>>] [file]]" {
		t.Fatalf("exusage write = %q", joined)
	}
}

func TestViUsageList(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("viusage"); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(e.scr.pendingOutput, "\n")
	for _, key := range []string{"^J move down by lines", "ZZ save file and exit", " ^\\ switch to ex mode", " : ex command"} {
		if !strings.Contains(joined, key) {
			t.Errorf("viusage list missing %q\n%s", key, joined)
		}
	}
}

func TestViUsageKey(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("viusage j"); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(e.scr.pendingOutput, "\n")
	if joined != "  Key: j move down by lines\nUsage: [count]j" {
		t.Fatalf("viusage j = %q", joined)
	}
}

// An unknown key is output, as in nvi (ex_viusage ex_printf), not an error.
func TestViUsageUnknownKey(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("viusage q"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(e.scr.pendingOutput, "\n"); got != "The q key has no current meaning" {
		t.Fatalf("viusage q = %q", got)
	}
}
