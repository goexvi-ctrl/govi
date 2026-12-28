package engine

import (
	"os"
	"strings"
	"testing"
)

// exRunVi runs line on the vi colon line of a fresh "a b c" engine and
// returns the error message ("" for none) and the engine.
func exRunVi(t *testing.T, line string) (string, *Engine) {
	t.Helper()
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	typeColon(e, line)
	if e.scr.msgKind != MsgError {
		return "", e
	}
	return strings.TrimSuffix(e.scr.msg, "."), e
}

// exRunBatch runs line as a batch script line on a fresh "a b c" engine.
func exRunBatch(t *testing.T, line string) (string, *Engine) {
	t.Helper()
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	if _, err := e.ExBatchLine(line); err != nil {
		return err.Error(), e
	}
	return "", e
}

// exRunModes runs an ex line in vi and in batch.
var exRunModes = []struct {
	mode string
	fn   func(*testing.T, string) (string, *Engine)
}{{"vi", exRunVi}, {"batch", exRunBatch}}

// TestExCapitalNameD483 (D483): a capital first letter asks for a new
// screen; a command with no new-screen form is then unknown, with the
// capital kept (nvi ex/ex.c ex_cmd, "Test for a newscreen associated with
// this command"), but for print and preserve, which run as usual. Checked
// against the nvi oracle in vi and in batch.
func TestExCapitalNameD483(t *testing.T) {
	unknown := []struct{ line, name string }{
		{"F", "F"}, {"Fi", "Fi"}, {"File x", "File"}, {"Fz", "Fz"},
		{"T x", "T"}, {"2T 3", "T"}, {"Tagn", "Tagn"}, {"Tagp", "Tagp"},
		{"Tagpr", "Tagpr"}, {"Tagt", "Tagt"}, {"Tc", "Tc"},
		{"Nu", "Nu"}, {"2Number", "Number"}, {"Nz", "Nz"},
		{"Pu", "Pu"}, {"2Put", "Put"}, {"Pe", "Pe"}, {"Pz", "Pz"},
		{"V", "V"}, {"Vs", "Vs"}, {"Vsplit", "Vsplit"}, {"Ve", "Ve"},
		{"Viu", "Viu"}, {"Exu", "Exu"}, {"Ez", "Ez"},
	}
	for _, c := range unknown {
		want := "The " + c.name + " command is unknown"
		for _, run := range exRunModes {
			got, e := run.fn(t, c.line)
			if got != want {
				t.Errorf("%s :%s: %q, want %q", run.mode, c.line, got, want)
			}
			if bufText(e) != "a\nb\nc" || len(e.screens) != 1 {
				t.Errorf("%s :%s: buffer %q, %d screens", run.mode, c.line, bufText(e), len(e.screens))
			}
		}
	}
	// Print and preserve drop the new-screen request.
	for _, line := range []string{"P", "2P", "Print", "Pre", "Preserve"} {
		for _, run := range exRunModes {
			got, e := run.fn(t, line)
			if got != "" {
				t.Errorf("%s :%s: %q", run.mode, line, got)
			}
			for _, p := range e.preserved {
				os.Remove(p) // :preserve keeps its file
			}
		}
	}
	// The new-screen commands still split in vi; :Vi too.
	for _, line := range []string{"E", "Edit", "Ex", "Vi", "Visual"} {
		got, e := exRunVi(t, line)
		if got != "" || len(e.screens) != 2 {
			t.Errorf("vi :%s: %q, %d screens", line, got, len(e.screens))
		}
		typeColon(e, "q") // close the new screen, and its recovery file
	}
}

// nviBangCmds are the commands whose syntax string in nvi's ex/ex_cmd.c has
// a '!', the force flag.
var nviBangCmds = map[string]bool{
	"append": true, "change": true, "cd": true, "chdir": true,
	"cscope": true, "global": true, "insert": true, "join": true,
	"map": true, "mkexrc": true, "next": true, "previous": true,
	"quit": true, "recover": true, "rewind": true, "stop": true,
	"suspend": true, "tag": true, "tagnext": true, "tagpop": true,
	"tagprev": true, "tagtop": true, "unmap": true, "write": true,
	"wn": true, "wq": true, "xit": true,
}

// TestExBangSyntaxD486 (D486): '!' is the force flag only for a command
// whose nvi syntax string has one, and for edit, ex, next, vi-mode visual
// and vsplit (ex/ex.c special case 2). For any other command it is left as
// the argument, and that command's usage or argument error follows. Checked
// against the nvi oracle in vi and in batch.
func TestExBangSyntaxD486(t *testing.T) {
	for i := range exCmds {
		d := &exCmds[i]
		if d.nvi == "-" {
			continue
		}
		if d.bang != nviBangCmds[d.full] {
			t.Errorf("%s: bang %v, nvi's syntax says %v", d.full, d.bang, nviBangCmds[d.full])
		}
	}

	cases := []struct{ line, err string }{
		{"2p!", "Usage: [line [,line]] p[rint] [count] [#l]"},
		{"p!", "Usage: [line [,line]] p[rint] [count] [#l]"},
		{"2nu!", "Usage: [line [,line]] nu[mber] [count] [l]"},
		{"2#!", "Usage: [line [,line]] # [count] [l]"},
		{"2l!", "Usage: [line [,line]] l[ist] [count] [#]"},
		{"2>!", "Usage: [line [,line]] >[>...] [count] [flags]"},
		{"2<!", "Usage: [line [,line]] <[<...] [count] [flags]"},
		{"=!", "Usage: [line] = [flags]"},
		{"2co! 0", "! 0: bad line specification"},
		{"2t! 0", "! 0: bad line specification"},
		{"2m! 0", "! 0: bad line specification"},
		{"2k! x", "Usage: [line] k key"},
		{"2k a x", "Usage: [line] k key"},
		{"2ma! x", "Usage: [line] ma[rk] key"},
		{"0z!", "Usage: [line] z [-|.|+|^|=] [count] [flags]"},
		{"50z!", "Usage: [line] z [-|.|+|^|=] [count] [flags]"},
		{"2z!", "Usage: [line] z [-|.|+|^|=] [count] [flags]"},
		{"args!", "Usage: ar[gs]"},
		{"he!", "Usage: he[lp]"},
		{"pre!", "Usage: pre[serve]"},
		{"sh!", "Usage: sh[ell]"},
		{"u!", "Usage: u[ndo]"},
		{"ve!", "Usage: version"},
		{"una!", `"!" is not an abbreviation`},
		{"gui!", "Usage: gui [front | new | pick]"}, // govi's own; its syntax has no '!' either
	}
	for _, c := range cases {
		for _, run := range exRunModes {
			got, e := run.fn(t, c.line)
			if got != c.err {
				t.Errorf("%s :%s: %q, want %q", run.mode, c.line, got, c.err)
			}
			if bufText(e) != "a\nb\nc" {
				t.Errorf("%s :%s: buffer %q", run.mode, c.line, bufText(e))
			}
		}
	}

	// ":2k!" sets mark '!' on line 2: the '!' is the key.
	if got, e := exRunVi(t, "2k!"); got != "" {
		t.Errorf(":2k!: %q", got)
	} else if m, ok := e.scr.marks.Get('!'); !ok || m.Line != 2 {
		t.Errorf(":2k!: mark ! = %+v %v", m, ok)
	}
	// The force flag still works where nvi has it.
	if got, e := exRunVi(t, "2,3j!"); got != "" || bufText(e) != "a\nbc" {
		t.Errorf(":2,3j!: %q, buffer %q", got, bufText(e))
	}
}
