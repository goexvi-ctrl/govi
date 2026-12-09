package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D078: an address missing before or after ',' or ';' is the current line
// (nvi ex/ex.c ex_range), and ';' makes the address before it the current
// line. Results verified against nvi in vi and in batch.
func TestExRangeMissingAddress(t *testing.T) {
	const five = "a\nb\nc\nd\ne\n"
	cases := []struct{ cmd, want string }{
		{",d", "a\nc\nd\ne"},
		{";d", "a\nc\nd\ne"},
		{",$d", "a"},
		{";$d", "a"},
		{",+1d", "a\nd\ne"},
		{"2,;d", "a\nc\nd\ne"},
		{"1,,d", "a\nc\nd\ne"},
		{",;d", "a\nc\nd\ne"},
		{" , $ d", "a"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, five)
		e.exExecute("2") // the current line is 2
		if err := e.exExecute(c.cmd); err != nil {
			t.Errorf("%q: %v", c.cmd, err)
			continue
		}
		if got := bufText(e); got != c.want {
			t.Errorf("%q: got %q, want %q", c.cmd, got, c.want)
		}
	}
}

// The resolved addresses, with the current line on 5 (as at the start of an
// ex script).
func TestExRangeResolved(t *testing.T) {
	cases := []struct {
		cmd    string
		a1, a2 int64
		n      int
	}{
		{",$", 5, 5, 2},
		{",p", 5, 5, 2},
		{"%;p", 5, 5, 2},
		{" %  ;  p", 5, 5, 2},
		{"2,4;p", 4, 4, 2},
		{"2,;p", 5, 5, 2},
		{"2;+1p", 2, 3, 2},
		{"2;;p", 2, 2, 2},
		{"2,%p", 1, 5, 2},
		{"1;/d/p", 1, 4, 2},
		{"$;-1p", 5, 4, 2}, // reversed: rejected below
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, "a\nb\nc\nd\ne\n")
		e.gotoLine(5)
		cmd, err := e.parseEx(c.cmd)
		if c.a2 < c.a1 {
			if err == nil || err.Error() != "The second address is smaller than the first" {
				t.Errorf("%q: err = %v, want the reversed-range error", c.cmd, err)
			}
			continue
		}
		if err != nil || cmd == nil {
			t.Errorf("%q: %v, %v", c.cmd, cmd, err)
			continue
		}
		if cmd.addr1 != c.a1 || cmd.addr2 != c.a2 || cmd.addrCount != c.n {
			t.Errorf("%q: addresses %d,%d (%d), want %d,%d (%d)",
				c.cmd, cmd.addr1, cmd.addr2, cmd.addrCount, c.a1, c.a2, c.n)
		}
	}
	// ",3" from line 5 is 5,3.
	e, _, _ := newTestEngine(t, "a\nb\nc\nd\ne\n")
	e.gotoLine(5)
	if _, err := e.parseEx(",3p"); err == nil || err.Error() != "The second address is smaller than the first" {
		t.Errorf(",3p from line 5: err = %v", err)
	}
}

// A ';' moves the cursor to the address before it, with that address's
// column, even when the command then fails (nvi sets sp->lno / sp->cno in
// ex_range).
func TestExRangeSemicolonMovesCursor(t *testing.T) {
	const text = "line1\n   two\n  three foo\nline4\nline5\n"
	cases := []struct {
		setup, cmd string
		want       Pos
	}{
		{"4", "2;zz", Pos{Line: 2, Col: 0}},
		{"4", "2;/nomatch/p", Pos{Line: 2, Col: 0}},
		{"4", "1,3;zz", Pos{Line: 3, Col: 0}},
		{"5", "/foo/;zz", Pos{Line: 3, Col: 8}},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, text)
		e.exExecute(c.setup)
		if err := e.exExecute(c.cmd); err == nil {
			t.Errorf("%q: no error", c.cmd)
		}
		if e.scr.cursor != c.want {
			t.Errorf("%q: cursor %+v, want %+v", c.cmd, e.scr.cursor, c.want)
		}
	}
	// A mark address keeps the mark's column.
	e, _, _ := newTestEngine(t, text)
	drive(e, "3G4|ma")
	e.exExecute("5")
	e.exExecute("'a;zz")
	if want := (Pos{Line: 3, Col: 3}); e.scr.cursor != want {
		t.Errorf("'a;zz: cursor %+v, want %+v", e.scr.cursor, want)
	}
	// In ex mode the current line moves the same way.
	e, _, _ = newTestEngine(t, text)
	e.EnterEx()
	if _, err := e.ExBatchLine("2;zz"); err == nil {
		t.Error("ex 2;zz: no error")
	}
	if out, _ := e.ExBatchLine(".="); strings.Join(out, "|") != "2" {
		t.Errorf("ex 2;zz then .=: %q, want 2", out)
	}
}

// In an empty file a missing address is still the current line (1), so the
// command fails with nvi's message.
func TestExRangeMissingAddressEmptyFile(t *testing.T) {
	for _, cmd := range []string{",d", ";p", ",p"} {
		e, _, _ := newTestEngine(t, "")
		err := e.exExecute(cmd)
		if err == nil || err.Error() != "Illegal address: the file is empty" {
			t.Errorf("%q: err = %v", cmd, err)
		}
	}
	e, _, _ := newTestEngine(t, "")
	if err := e.exExecute("0;0r !echo x"); err != nil {
		t.Fatalf("0;0r: %v", err)
	}
	if got := bufText(e); got != "x" {
		t.Errorf("0;0r !echo x: %q", got)
	}
}

// D129: ":r!cmd" (no blank) is the filter form; a bare ":r" reads the
// current file. Verified against nvi.
func TestExReadForms(t *testing.T) {
	cases := []struct {
		cmd, want string
		cur       Pos
	}{
		{"r!echo hi", "a\nhi\nb", Pos{Line: 2}},
		{"r! echo hi", "a\nhi\nb", Pos{Line: 2}},
		{"r!echo a|tr a b", "a\nb\nb", Pos{Line: 2}},
		{"r", "a\na\nb\nb", Pos{Line: 2}},
		{"2r", "a\nb\na\nb", Pos{Line: 3}},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, "a\nb\n")
		if err := e.exExecute(c.cmd); err != nil {
			t.Errorf("%q: %v", c.cmd, err)
			continue
		}
		if got := bufText(e); got != c.want {
			t.Errorf("%q: got %q, want %q", c.cmd, got, c.want)
		}
		if e.scr.cursor != c.cur {
			t.Errorf("%q: cursor %+v, want %+v", c.cmd, e.scr.cursor, c.cur)
		}
	}
	for _, cmd := range []string{"r!", "r! ", "r !"} {
		e, _, _ := newTestEngine(t, "a\nb\n")
		err := e.exExecute(cmd)
		if err == nil || err.Error() != "Usage: [line] r[ead] [!cmd | [file]]" {
			t.Errorf("%q: err = %v", cmd, err)
		}
	}
	// An unnamed buffer: nvi reads its empty temporary file, so no error and
	// no change.
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	if err := e.exExecute("r"); err != nil {
		t.Errorf("unnamed :r: %v", err)
	}
	if got := bufText(e); got != "" {
		t.Errorf("unnamed :r: %q", got)
	}
}

// The cursor after :r (nvi ex_read.c, ex_filter.c). vi: a file read goes to
// the first line read and keeps the column; a filter read goes to its first
// nonblank; with nothing read, to the address. ex: the last line read.
func TestExReadCursor(t *testing.T) {
	const text = "line1\n   two\n  three foo\nline4\nline5\n"
	dir := t.TempDir()
	ind := filepath.Join(dir, "i.txt")
	empty := filepath.Join(dir, "e.txt")
	os.WriteFile(ind, []byte("   ib1\n  ib2\n"), 0o644)
	os.WriteFile(empty, nil, 0o644)
	vi := []struct {
		keys, cmd string
		want      Pos
	}{
		{"1G$", "3r " + ind, Pos{Line: 4, Col: 4}},
		{"3G$", "r " + ind, Pos{Line: 4, Col: 5}},
		{"3G$", "0r " + ind, Pos{Line: 1, Col: 5}},
		{"1G$", "3r " + empty, Pos{Line: 3, Col: 4}},
		{"1G$", "3r !true", Pos{Line: 3, Col: 2}},
		{"1G$", "3r !echo '   hi'", Pos{Line: 4, Col: 3}},
		// A filter read goes to the last line read, as nvi does (POSIX says
		// the first; decided 2026-12-07 to follow nvi, D129).
		{"1G$", "3r !printf '  a\\n   b\\n'", Pos{Line: 5, Col: 3}},
		{"3G$", "0r !printf '  a\\n   b\\n'", Pos{Line: 2, Col: 3}},
	}
	for _, c := range vi {
		e, _, _ := newTestEngine(t, text)
		drive(e, c.keys)
		if err := e.exExecute(c.cmd); err != nil {
			t.Errorf("vi %q: %v", c.cmd, err)
			continue
		}
		if e.scr.cursor != c.want {
			t.Errorf("vi %s :%s: cursor %+v, want %+v", c.keys, c.cmd, e.scr.cursor, c.want)
		}
	}
	ex := []struct {
		cmd  string
		want string
	}{
		{"2r " + ind, "4"},
		{"0r " + ind, "2"},
		{"2r !printf 'a\\nb\\n'", "4"},
		{"0r !printf 'a\\nb\\n'", "2"},
		{"3r !true", "3"},
		{"3r " + empty, "3"},
		{"1r", "6"},
	}
	for _, c := range ex {
		e, _, _ := newTestEngine(t, text)
		e.EnterEx()
		exLines(t, e, c.cmd)
		if out, _ := e.ExBatchLine(".="); strings.Join(out, "|") != c.want {
			t.Errorf("ex %q then .=: %q, want %s", c.cmd, out, c.want)
		}
	}
}
