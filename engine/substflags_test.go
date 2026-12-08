package engine

import (
	"strings"
	"testing"
)

// fsFixture is the catalog's "fs" fixture (NVI_OPERATIONS_DIVERGENCES.md).
const fsFixture = "foo bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World\n"

// TestSubstFlagForms covers D089 and the ex half of D092: the r flag, the
// ":sg" / ":sr" and ":s g" forms, '!' as a delimiter, the c/g suffix
// toggles, & / ~ flags over a range, and edcompatible. Every case was checked
// against nvi in batch mode (-e -s).
func TestSubstFlagForms(t *testing.T) {
	cases := []struct {
		name    string
		cmds    []string
		wantErr string // error of the last command ("" = none)
		want    string
	}{
		{"r-with-pattern", []string{"%s/foo/X/r"},
			"Regular expression specified; r flag meaningless",
			"foo bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World"},
		{"sg", []string{"s/foo/X/", "2sg"}, "",
			"X bar foo\nX baz\nqux foo foo foo\nnone\nHello World"},
		{"sgg-toggles-off", []string{"s/o/0/", "3sgg"}, "",
			"f0o bar foo\nfoo baz\nqux f0o foo foo\nnone\nHello World"},
		{"sr-uses-last-search", []string{"s/foo/X/", "/qux/", "3sr"}, "",
			"X bar foo\nfoo baz\nX foo foo foo\nnone\nHello World"},
		{"s-blank-g", []string{"s/foo/X/", "2s g"}, "",
			"X bar foo\nX baz\nqux foo foo foo\nnone\nHello World"},
		{"s-blank-r", []string{"s/foo/X/", "/qux/", "3s r"}, "",
			"X bar foo\nfoo baz\nX foo foo foo\nnone\nHello World"},
		{"s-backslash-r", []string{"s/foo/X/", "/qux/", `3s\r`}, "",
			"X bar foo\nfoo baz\nX foo foo foo\nnone\nHello World"},
		{"s-backslash-needs-r", []string{"s/foo/X/", `3s\g`},
			"Usage: [line [,line]] s [[/;]RE[/;]repl[/;] [cgr] [count] [#lp]]",
			"X bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World"},
		{"bang-delimiter", []string{"%s!foo!X!"}, "",
			"X bar foo\nX baz\nqux X foo foo\nnone\nHello World"},
		{"gg-toggles-off", []string{"1s/o/0/gg"}, "",
			"f0o bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World"},
		{"amp-does-not-inherit-g", []string{"1s/o/0/g", "2&"}, "",
			"f00 bar f00\nf0o baz\nqux foo foo foo\nnone\nHello World"},
		{"amp-g-whole-range", []string{"1s/foo/X/", "%&g"}, "",
			"X bar X\nX baz\nqux X X X\nnone\nHello World"},
		{"amp-g-partial-range", []string{"1s/foo/X/", "2,3&g"}, "",
			"X bar foo\nX baz\nqux X X X\nnone\nHello World"},
		{"amp-amp-usage", []string{"1s/foo/X/", "&&"}, "Usage: [line [,line]] & [cgr] [count] [#lp]",
			"X bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World"},
		{"amp-bang-usage", []string{"1s/foo/X/", "2&!"}, "Usage: [line [,line]] & [cgr] [count] [#lp]",
			"X bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World"},
		{"tilde-bang-usage", []string{"1s/foo/X/", "2~!"}, "Usage: [line [,line]] ~ [cgr] [count] [#lp]",
			"X bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World"},
		{"amp-after-search-uses-subst-re", []string{"1s/foo/X/", "/baz/", "&"}, "",
			"X bar foo\nX baz\nqux foo foo foo\nnone\nHello World"},
		{"tilde-after-search-uses-search-re", []string{"1s/foo/X/", "/baz/", "~"}, "",
			"X bar foo\nfoo X\nqux foo foo foo\nnone\nHello World"},
		{"amp-r-uses-search-re", []string{"1s/foo/X/", "/baz/", "2&r"}, "",
			"X bar foo\nfoo X\nqux foo foo foo\nnone\nHello World"},
		{"edcompatible-g-off", []string{"set edcompatible", "1s/o/0/g", "2&g"}, "",
			"f00 bar f00\nf0o baz\nqux foo foo foo\nnone\nHello World"},
		{"edcompatible-g-on", []string{"set edcompatible", "1s/o/0/", "2&g"}, "",
			"f0o bar foo\nf00 baz\nqux foo foo foo\nnone\nHello World"},
		{"edcompatible-inherits", []string{"set edcompatible", "1s/o/0/g", "2&"}, "",
			"f00 bar f00\nf00 baz\nqux foo foo foo\nnone\nHello World"},
		// A line of a :g with no match is not an error (nvi s()).
		{"global-line-without-match", []string{"g/o/s/foo/X/"}, "",
			"X bar foo\nX baz\nqux X foo foo\nnone\nHello World"},
		{"global-amp-g", []string{"1s/foo/X/", "g/o/&g"}, "",
			"X bar X\nX baz\nqux X X X\nnone\nHello World"},
		{"full-s-resets-under-edcompatible", []string{"set edcompatible", "1s/o/0/g", "2s/o/0/"}, "",
			"f00 bar f00\nf0o baz\nqux foo foo foo\nnone\nHello World"},
	}
	for _, tc := range cases {
		e, _, _ := newTestEngine(t, fsFixture)
		var err error
		for i, c := range tc.cmds {
			err = e.exExecute(c)
			if i < len(tc.cmds)-1 && err != nil {
				t.Fatalf("%s: %q: %v", tc.name, c, err)
			}
		}
		gotErr := ""
		if err != nil {
			gotErr = err.Error()
		}
		if gotErr != tc.wantErr {
			t.Errorf("%s: error %q, want %q", tc.name, gotErr, tc.wantErr)
		}
		if got := bufText(e); got != tc.want {
			t.Errorf("%s: %v\n got %q\nwant %q", tc.name, tc.cmds, got, tc.want)
		}
	}
}

// TestSubstScriptPrefixUnknown: "sc" and "scr" are nvi's :script, not ":s"
// with flags; govi has no :script, so they stay unknown commands.
func TestSubstScriptPrefixUnknown(t *testing.T) {
	for _, cmd := range []string{"2sc", "2scr"} {
		e, _, _ := newTestEngine(t, fsFixture)
		if err := e.exExecute("s/foo/X/"); err != nil {
			t.Fatal(err)
		}
		err := e.exExecute(cmd)
		if err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Errorf("%q: err = %v, want an unknown-command error", cmd, err)
		}
	}
}

// TestViAmpRepeat covers D027: vi's & runs :& on the cursor line with no
// flags, so it does not inherit g, and it does not set dot. Checked against
// nvi on the goterm harness.
func TestViAmpRepeat(t *testing.T) {
	viCase(t, "amp-after-g", "foo foo\nfoo foo\nfoo\n", ":s/foo/X/g\rj&", "X X\nX foo\nfoo")
	viCase(t, "amp-dot", "foo foo\nfoo foo\nfoo\n", ":s/foo/X/\rj&j.", "X foo\nX foo\nfoo")
	viCase(t, "amp-dot-repeats-earlier", "foo foo\nfoo foo\nfoo\n", "x:s/oo/X/\rj&.", "X foo\nX foo\nfoo")
	viCase(t, "amp-edcompatible", "foo foo\nfoo foo\nfoo\n", ":set ed\r:s/foo/X/g\rj&", "X X\nX X\nfoo")
	// Kept govi behavior (D027 sub-case, an nvi bug): & after :s//repl/
	// repeats the substitution that was just made.
	viCase(t, "amp-after-empty-pattern", "the jumps\nover jumps\nlazy jumps\n", "/u\r:s//Q/\rj&", "the jQmps\nover jQmps\nlazy jumps")
}
