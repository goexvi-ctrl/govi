package engine

import (
	"os"
	"strings"
	"testing"
)

// D100: nvi's empty file has 0 lines (db_last == 0). vi still shows one empty
// line with the cursor on it, but the ex layer -- addresses, line numbers,
// filters and writes -- sees no lines.

// exLines runs ex commands in ex mode the way a batch script does, failing on
// the first error.
func exLines(t *testing.T, e *Engine, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if _, err := e.ExBatchLine(l); err != nil {
			t.Fatalf("%q: %v", l, err)
		}
	}
}

// A filter with no output, or a :c with no text, empties the file; :w must
// then write 0 bytes, not "\n" (nvi ex_filter / ex_change leave 0 lines).
func TestEmptyFileFilterAndChangeWrite(t *testing.T) {
	cases := []struct {
		content string
		lines   []string
	}{
		{"a\nb\n", []string{"%!true", "w"}},
		{"a\nb\n", []string{"%c", ".", "w"}},
		{"", []string{"c", ".", "w"}},
		{"", []string{"a", ".", "w"}},
		{"", []string{"i", ".", "w"}},
	}
	for _, c := range cases {
		e, _, path := newTestEngine(t, c.content)
		e.EnterEx()
		exLines(t, e, c.lines...)
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Errorf("%q: wrote %q, want an empty file", c.lines, got)
		}
		if n := e.scr.store.Lines(); n != 0 {
			t.Errorf("%q: %d lines, want 0", c.lines, n)
		}
	}

	// Undo brings the filtered lines back; vi :%!true leaves the same 0 lines.
	e, _, path := newTestEngine(t, "a\nb\n")
	if err := e.exExecute("%!true"); err != nil {
		t.Fatal(err)
	}
	if n := e.scr.store.Lines(); n != 0 {
		t.Fatalf("vi :%%!true: %d lines, want 0", n)
	}
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "" {
		t.Fatalf("vi :%%!true then :w wrote %q", got)
	}
	if err := e.exExecute("u"); err != nil {
		t.Fatal(err)
	}
	if got := bufText(e); got != "a\nb" {
		t.Fatalf("undo after :%%!true: buffer = %q", got)
	}
}

// :c on an empty file appends at line 0 and deletes nothing, so its undo
// leaves the file empty again.
func TestEmptyFileChangeUndo(t *testing.T) {
	e, _, _ := newTestEngine(t, "")
	e.EnterEx()
	exLines(t, e, "c", "x", ".")
	if got := bufText(e); got != "x" || e.scr.store.Lines() != 1 {
		t.Fatalf("buffer = %q (%d lines)", got, e.scr.store.Lines())
	}
	exLines(t, e, "u")
	if n := e.scr.store.Lines(); n != 0 {
		t.Fatalf("after undo: %d lines, want 0", n)
	}
}

// In an empty file '.', '$' and % are 0, so := prints 0 (nvi ex_line,
// ex_equal).
func TestEmptyFileLineNumber(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	if err := e.exExecute("%d"); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{".=", "$=", "=", "%=", "0="} {
		e.scr.msg = ""
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf(":%s: %v", cmd, err)
		}
		if e.scr.msg != "0" {
			t.Errorf(":%s printed %q, want 0", cmd, e.scr.msg)
		}
	}
}

// The address checks nvi applies to an empty file (ex.c addr_verify,
// ex_badaddr), checked against the nvi binary in batch mode.
func TestEmptyFileAddresses(t *testing.T) {
	const empty = "Illegal address: the file is empty"
	zero := func(name string) string { return "The " + name + " command doesn't permit an address of 0" }
	cases := []struct{ cmd, want string }{
		{"p", empty},
		{"1p", empty},
		{"1,$p", "The second address is smaller than the first"},
		{"%p", zero("print")},
		{".p", zero("print")},
		{"$p", zero("print")},
		{"0p", zero("print")},
		{"d", empty},
		{"1d", empty},
		{"%d", zero("delete")},
		{"d 2", empty},
		{"1a", empty},
		{"%c", zero("change")},
		{"%!true", zero("!")},
		{"g/x/d", zero("global")},
		{"v/x/d", zero("v")},
		{"s/x/y/", empty},
		{"j", empty},
		{"0j", zero("join")},
		{">", empty},
		{"0>", zero(">")},
		{"y", empty},
		{".y", zero("yank")},
		{"1pu", empty},
		{"ma a", empty},
		{"m0", empty},
		{"t0", empty},
		{"l", empty},
		{"nu", empty},
		{"#", empty},
		{"@a", empty},
		{"1=", empty},
		{"%w", zero("write")},
		{"1w", empty},
		{".", zero("print")},
		{"$", zero("print")},
		{"0", zero("print")},
		{"1", empty},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, "")
		e.EnterEx()
		_, err := e.ExBatchLine(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Errorf(":%s err = %v, want %q", c.cmd, err, c.want)
		}
	}

	// Accepted: the commands whose default (or explicit) address may be 0.
	for _, lines := range [][]string{
		{"a", "x", "."}, {"0a", "x", "."}, {".a", "x", "."}, {"i", "x", "."},
		{"0i", "x", "."}, {"c", "x", "."}, {"!true"}, {"w"}, {"=", "0="},
	} {
		e, _, _ := newTestEngine(t, "")
		e.EnterEx()
		exLines(t, e, lines...)
	}

	// vi: a bare address of 0 just moves (E_USELASTCMD); line 1 still does
	// not exist.
	e, _, _ := newTestEngine(t, "")
	for _, cmd := range []string{"0", ".", "$", "%"} {
		if err := e.exExecute(cmd); err != nil {
			t.Errorf("vi :%s: %v", cmd, err)
		}
	}
	if err := e.exExecute("1"); err == nil || err.Error() != empty {
		t.Errorf("vi :1 err = %v, want %q", err, empty)
	}
	if err := e.exExecute("p"); err == nil || err.Error() != empty {
		t.Errorf("vi :p err = %v, want %q", err, empty)
	}
}

// D126: a file that deletes a line and sources itself stops when the file is
// empty, at nvi's "Illegal address: the file is empty".
func TestExSourceEmptiesFile(t *testing.T) {
	e := sourceEngine(t, "one\ntwo\nthree\n", "1d\nso s.ex\n")
	err := e.exExecute("so s.ex")
	if err == nil || err.Error() != "s.ex, 1: Illegal address: the file is empty\ns.ex, 1: "+pendingDiscardedMsg {
		t.Fatalf("err = %v", err)
	}
	if n := e.scr.store.Lines(); n != 0 {
		t.Fatalf("%d lines left, want 0", n)
	}
}

// :pu and :r with no address put the lines after line 0 of an empty file
// (E_ADDR_ZERODEF), and undo empties it again.
func TestEmptyFilePutRead(t *testing.T) {
	e, _, path := newTestEngine(t, "a\nb\n")
	e.EnterEx()
	exLines(t, e, "%d", "pu")
	if got := bufText(e); got != "a\nb" {
		t.Fatalf(":pu into an empty file: buffer = %q", got)
	}
	exLines(t, e, "u")
	if n := e.scr.store.Lines(); n != 0 {
		t.Fatalf("undo :pu: %d lines, want 0", n)
	}
	exLines(t, e, "r "+path)
	if got := bufText(e); got != "a\nb" {
		t.Fatalf(":r into an empty file: buffer = %q", got)
	}
	exLines(t, e, "u")
	if n := e.scr.store.Lines(); n != 0 {
		t.Fatalf("undo :r: %d lines, want 0", n)
	}
}

// A command that reads an empty file gets nothing, not a newline (nvi
// ex_writefp); a file of one empty line is a newline.
func TestEmptyFileToCommandD100(t *testing.T) {
	for _, tc := range []struct{ text, keys, want string }{
		{"", ":w !cat > OUT\r", ""},
		{"a\nb\n", ":%d\r:w !cat > OUT\r", ""},
		{"a\n", "dd:w !cat > OUT\r", ""},
		{"", "!!cat > OUT\r", ""},
		{"\n", ":w !cat > OUT\r", "\n"},
		{"\n", "!!cat > OUT\r", "\n"},
		{"a\n\n", ":2w !cat > OUT\r", "\n"},
	} {
		e, _, path := newTestEngine(t, tc.text)
		out := path + ".out"
		drive(e, strings.ReplaceAll(tc.keys, "OUT", out))
		got, err := os.ReadFile(out)
		if err != nil || string(got) != tc.want {
			t.Errorf("%q on %q: %q, %v; want %q", tc.keys, tc.text, got, err, tc.want)
		}
	}
}
