package engine

import "testing"

// D565: a failed character search, mark or % says why with the verbose
// option, in place of the bell; without it there is only the bell (nvi
// M_BERR).
func TestVerboseMotionFailures(t *testing.T) {
	for _, tt := range []struct{ keys, msg string }{
		{"fz", "z not found"},
		{"3Fz", "z not found"},
		{"tz", "z not found"},
		{"Tz", "z not found"},
		{"dfz", "z not found"},
		{"f\x01", "^A not found"},
		{"fo,", "o not found"},
		{";", "No previous F, f, T or t search"},
		{",", "No previous F, f, T or t search"},
		{"'a", "Mark a: not set"},
		{"`a", "Mark a: not set"},
		{"d'a", "Mark a: not set"},
		{"jmadd'a", "Mark a: the line was deleted"},
		{"jmadd`a", "Mark a: the line was deleted"},
		{"%", "No match character on this line"},
		{"d%", "No match character on this line"},
		{"j%", "Matching character not found"},
	} {
		for _, verbose := range []bool{true, false} {
			e, fe, _ := newTestEngine(t, "foo one\nfoo (two\nlast\n")
			want, bells := tt.msg, 0
			if verbose {
				e.exExecute("set verbose")
			} else {
				want, bells = "", 1
			}
			e.scr.msg, fe.bells = "", 0
			drive(e, tt.keys)
			if e.scr.msg != want || fe.bells != bells {
				t.Errorf("%q, verbose %v: message %q, %d bells; want %q, %d", tt.keys, verbose, e.scr.msg, fe.bells, want, bells)
			}
		}
	}
}
