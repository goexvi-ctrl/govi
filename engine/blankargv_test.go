package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sameWords(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSplitExBlanks(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"a\u00a0b c", []string{"a\u00a0b", "c"}},
		{"a\u0085b", []string{"a\u0085b"}},
		{"a\u2028b", []string{"a\u2028b"}},
		{"a\u3000b", []string{"a\u3000b"}},
		{"a\fb", []string{"a\fb"}},
		{"a\vb", []string{"a\vb"}},
		{"a  b", []string{"a", "b"}},
		{"  a\tb  ", []string{"a", "b"}},
		{"", nil},
		{" \t ", nil},
		{"a\nb", []string{"a\nb"}},
	}
	for _, c := range cases {
		got := splitExBlanks(c.in)
		if !sameWords(got, c.want) {
			t.Errorf("splitExBlanks(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
	if got, want := trimExBlanks(" \u00a0x\f\t"), "\u00a0x\f"; got != want {
		t.Fatalf("trimExBlanks = %q, want %q", got, want)
	}
	if got := trimExBlanks("\f"); got != "\f" {
		t.Fatalf("trimExBlanks form feed = %q", got)
	}
}

func TestShellArgv(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"a\u00a0b c\n", []string{"a\u00a0b", "c"}},
		{"a\nb\n", []string{"a\nb"}},
		{"a \n", []string{"a"}},
		{"\n", nil},
		{"   \n", nil},
		{"\f\n", []string{"\f"}},
		{"a\r\n", []string{"a\r"}},
		{"a\r", []string{"a"}},
	}
	e, _, _ := newTestEngine(t, "one\n")
	for _, c := range cases {
		got := e.shellArgv(c.in)
		if !sameWords(got, c.want) {
			t.Errorf("shellArgv(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
}

func TestFileArgKeepsUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	for _, name := range []string{
		"a\u0085b", "a\u00a0b", "a\u2028b", "a\u3000b", "a\fb", "a\vb", "\u00a0ab",
	} {
		if err := e.exExecute("f " + name); err != nil {
			t.Fatalf(":f %q: %v", name, err)
		}
		if e.scr.name != name {
			t.Fatalf(":f %q stored %q", name, e.scr.name)
		}
	}
	err := e.exExecute("f a b")
	if err == nil || !strings.Contains(err.Error(), "Usage") {
		t.Fatalf(":f a b: %v, want usage", err)
	}
}

func TestMarkUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	for _, cmd := range []string{"k a\u00a0b", "k \u00a0", "k \u0085", "k \u2028", "k \u3000"} {
		err := e.exExecute(cmd)
		if err == nil || err.Error() != "Mark names must be a single character" {
			t.Fatalf("%q: %v", cmd, err)
		}
	}
	if err := e.exExecute("k \f"); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.scr.marks.Get('\f'); !ok {
		t.Fatal("form feed was not stored as a mark")
	}
	if err := e.exExecute("k \u00e9"); err != nil {
		t.Fatalf(":k e-acute: %v", err)
	}
	if _, ok := e.scr.marks.Get('\u00e9'); !ok {
		t.Fatal("e-acute was not stored as a mark")
	}
}

func TestSetBlankSplitUnchanged(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	err := e.exExecute("set ts=\u00a08")
	if err == nil || !strings.Contains(err.Error(), "illegal number") {
		t.Fatalf(":set ts=<nbsp>8: %v", err)
	}
	if err := e.exExecute("set ts=8 ai"); err != nil {
		t.Fatal(err)
	}
	if e.scr.opts.Int("tabstop") != 8 || !e.scr.opts.Bool("autoindent") {
		t.Fatalf("tabstop %d autoindent %v", e.scr.opts.Int("tabstop"), e.scr.opts.Bool("autoindent"))
	}
}

func TestDeleteLeftoverUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	err := e.exExecute("d 2\u00a0")
	if err == nil || !strings.Contains(err.Error(), "Usage") {
		t.Fatalf(":d 2<nbsp>: %v, want usage", err)
	}
	if e.scr.store.Lines() != 3 {
		t.Fatalf("lines after refused delete: %d", e.scr.store.Lines())
	}
	if err := e.exExecute("d \f1"); err != nil {
		t.Fatalf(":d <ff>1: %v", err)
	}
	if got := bufText(e); got != "b\nc" {
		t.Fatalf("after :d <ff>1: %q", got)
	}
}

func TestQuitUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	err := e.exExecute("q \u00a0")
	if err == nil || !strings.Contains(err.Error(), "Usage") {
		t.Fatalf(":q <nbsp>: %v, want usage", err)
	}
	if e.quit {
		t.Fatal(":q <nbsp> quit")
	}
}

func TestExUsageUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	if err := e.exExecute("exu fi\u00a0le"); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(e.scr.pendingOutput, "\n")
	if !strings.Contains(got, "unknown") {
		t.Fatalf(":exu fi<nbsp>le output %q", got)
	}
	err := e.exExecute("viu \u00a0")
	if err == nil || !strings.Contains(err.Error(), "Usage") {
		t.Fatalf(":viu <nbsp>: %v, want usage", err)
	}
}

func TestTagUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	err := e.exExecute("tag a\u00a0b")
	if err == nil || !strings.Contains(err.Error(), "tag not found") || strings.Contains(err.Error(), "Usage") {
		t.Fatalf(":tag a<nbsp>b: %v", err)
	}
	if err := e.exExecute("set tags=a\u00a0b"); err != nil {
		t.Fatal(err)
	}
	err = e.exExecute("tag z")
	if err == nil || !strings.Contains(err.Error(), "a\u00a0b") {
		t.Fatalf("tags option path: %v", err)
	}
}

func TestUnabbreviateUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	err := e.exExecute("una a\u00a0b")
	if err == nil || !strings.Contains(err.Error(), "not an abbreviation") || strings.Contains(err.Error(), "Usage") {
		t.Fatalf(":una a<nbsp>b: %v", err)
	}
}

func TestDisplayFormFeed(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	err := e.exExecute("display \fb")
	if err == nil || !strings.Contains(err.Error(), "Usage") {
		t.Fatalf(":display <ff>b: %v, want usage", err)
	}
}

func TestCscopeUnicodeSpace(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	err := e.exExecute("cs add a\u00a0b")
	if err == nil || strings.Contains(err.Error(), "too many") || !strings.Contains(err.Error(), "a\u00a0b") {
		t.Fatalf(":cs add a<nbsp>b: %v", err)
	}
	err = e.exExecute("cs add\ffoo")
	if err == nil || strings.Contains(err.Error(), "cscope help") || !strings.Contains(err.Error(), "foo") {
		t.Fatalf(":cs add<ff>foo: %v", err)
	}
	e.scr.pendingOutput = nil
	if err := e.exExecute("cs help add\u00a0"); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(e.scr.pendingOutput, "\n")
	if !strings.Contains(got, "doesn't match") {
		t.Fatalf(":cs help add<nbsp>: %q", got)
	}
	err = e.exExecute("cs kill \f1")
	if err == nil || !strings.Contains(err.Error(), "1: no such cscope session") {
		t.Fatalf(":cs kill <ff>1: %v", err)
	}
	err = e.exExecute("cs kill \u00a01")
	if err == nil || !strings.Contains(err.Error(), "\u00a0") {
		t.Fatalf(":cs kill <nbsp>1: %v", err)
	}
}

// ^V quotes a blank in a word (argv_exp3), so a file whose name has a space
// can be named; ^Q does too, but not in a startup file or :source (D606).
func TestWordsLiteralNext(t *testing.T) {
	e, _, path := newTestEngine(t, "one\n")
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"a\x16 b", []string{"a b"}},
		{"a\x11 b c", []string{"a b", "c"}},
		{"a\x16\x16 b", []string{"a\x16", "b"}},
		{"\x16 a", []string{" a"}},
		{"a\x16", []string{"a"}},
		{"\u00e9\x16 \u00e9", []string{"\u00e9 \u00e9"}},
	} {
		if got := e.exWords(c.in); !sameWords(got, c.want) {
			t.Errorf("exWords(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
	e.sourcing++
	if got := e.exWords("a\x11 b"); !sameWords(got, []string{"a\x11", "b"}) {
		t.Errorf("exWords in :source = %#v", got)
	}
	e.sourcing--

	name := filepath.Join(filepath.Dir(path), "a b.txt")
	if err := os.WriteFile(name, []byte("spaced\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	quoted := filepath.Dir(path) + "/a\x16 b"
	// As typed: the first ^V puts the second on the colon line.
	keys(e, ":e "+filepath.Dir(path)+"/a\x16\x16 b.txt\r")
	if e.scr.name != name || bufLine(e, 1) != "spaced" {
		t.Errorf("typed :e: name %q, line %q", e.scr.name, bufLine(e, 1))
	}
	if err := e.exExecute("w " + quoted + "2.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "a b2.txt")); err != nil {
		t.Error(err)
	}
}
