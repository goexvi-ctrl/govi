package tcell

import (
	"os/exec"
	"strings"
	"testing"

	"govi/engine"
)

// The key strings read from terminfo are those infocmp shows (D517).
func TestKeyStrings(t *testing.T) {
	if _, err := exec.LookPath("infocmp"); err != nil {
		t.Skip("no infocmp")
	}
	caps := map[string]engine.SpecialKey{
		"kcuu1": engine.KeyUp, "kcud1": engine.KeyDown, "kcub1": engine.KeyLeft, "kcuf1": engine.KeyRight,
		"khome": engine.KeyHome, "kend": engine.KeyEnd, "kich1": engine.KeyInsert, "kdch1": engine.KeyDelete,
		"kpp": engine.KeyPageUp, "knp": engine.KeyPageDown,
	}
	n := 0
	for _, term := range []string{"xterm-256color", "screen-256color", "linux", "vt220", "ansi", "dumb"} {
		out, err := exec.Command("infocmp", "-1", term).Output()
		if err != nil {
			continue
		}
		n++
		want := map[string]engine.SpecialKey{}
		for _, line := range strings.Split(string(out), "\n") {
			name, s, ok := strings.Cut(strings.TrimSuffix(strings.TrimSpace(line), ","), "=")
			if k, isKey := caps[name]; ok && isKey && strings.HasPrefix(s, `\E`) {
				want[strings.ReplaceAll(s, `\E`, "\x1b")] = k
			}
		}
		got := keyStrings(term)
		if len(got) != len(want) {
			t.Errorf("%s: %d keys, infocmp has %d", term, len(got), len(want))
		}
		for s, k := range want {
			if got[s] != k {
				t.Errorf("%s: %q is key %v, want %v", term, s, got[s], k)
			}
		}
	}
	if n == 0 {
		t.Skip("infocmp knows no terminal")
	}
	if keyStrings("no-such-terminal") != nil {
		t.Error("an unknown terminal has key strings")
	}
}
