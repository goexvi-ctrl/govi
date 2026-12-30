package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setShown runs a :set from the colon line and returns what it showed: the
// message line, or the lines of the output overlay.
func setShown(t *testing.T, e *Engine, cmd string) string {
	t.Helper()
	e.clearPendingOutput()
	e.scr.msg = ""
	drive(e, ":"+cmd+"\r")
	if lines := (view{e.scr}).PendingOutput(); lines != nil {
		shown := strings.Join(lines, "\n")
		drive(e, " ")
		return shown
	}
	return e.scr.msg
}

// D136: :set queries (nvi common/options.c opts_set, opts_dump). The queried
// options are shown together, in option order, in columns; "noXXX?" queries
// XXX; a bare non-boolean name shows its value; "?" may be a word of its own.
func TestSetQueries(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	for _, c := range []struct{ cmd, want string }{
		{"set ai? sw? ts?", "noautoindent    shiftwidth=8    tabstop=8"},
		{"set ts? sw?", "shiftwidth=8    tabstop=8"},
		{"set ic? ts? sw? ai?", "noautoindent    noignorecase    shiftwidth=8    tabstop=8"},
		{"set nowrapscan?", "wrapscan"},
		{"set nowrapsc?", "wrapscan"},
		{"set sw", "shiftwidth=8"},
		{"set tags", `tags="tags"`},
		{"set wraplen", "wraplen=0"},
		{"set ts?sw?", "tabstop=8"},
		{"set ic ?", "noignorecase"},
		{"set paragraphs? sections?", "paragraphs=\"IPLPPPQPP LIpplpipbp\"\nsections=\"NHSHH HUnhsh\""},
	} {
		if got := setShown(t, e, c.cmd); got != c.want {
			t.Errorf(":%s showed %q, want %q", c.cmd, got, c.want)
		}
	}
	e.exExecute("set ic")
	if got := setShown(t, e, "set ic ?"); got != "ignorecase" {
		t.Errorf(":set ic ? showed %q, want ignorecase", got)
	}
}

// D136: in ex mode (and batch) the queries are output, not a message.
func TestSetQueryExOutput(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	drive(e, "Q")
	out, err := e.ExBatchLine("set ai? sw? ts?")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0] != "noautoindent    shiftwidth=8    tabstop=8" {
		t.Fatalf("output %q", out)
	}
}

// D137: :set splits its words as nvi's argv_exp3 does after ex.c turns each
// backslash into a literal-next: a backslash quotes the next character.
func TestSetBackslashQuotes(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	for _, c := range []struct{ cmd, want string }{
		{`set tags=a\ b`, "a b"},
		{`set tags=p\q`, "pq"},
		{`set tags=x\\y`, `x\y`},
		{"set tags=a\x16 b", "a b"},
		{`set tags=x\`, "x"},
	} {
		if err := e.exExecute(c.cmd); err != nil {
			t.Fatalf("%s: %v", c.cmd, err)
		}
		if got := e.scr.opts.Str("tags"); got != c.want {
			t.Errorf("%s: tags=%q, want %q", c.cmd, got, c.want)
		}
	}
	if got := setArgs(`ai  tags=a\ b ts=4`); strings.Join(got, "|") != "ai|tags=a b|ts=4" {
		t.Errorf("setArgs = %q", got)
	}
}

// D137: nvi has no "name!" toggle and :set has no ! flag: "ai!", "ws!" and
// the "!" of ":set!" are unknown option names; the other words still apply.
// :set takes no address.
func TestSetBangAndAddress(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	for _, c := range []struct{ cmd, want string }{
		{"set ai!", "set: no ai! option: 'set all' gives all option values"},
		{"set ws!", "set: no ws! option: 'set all' gives all option values"},
		{"set! ai", "set: no ! option: 'set all' gives all option values"},
		{"1set ai", setUsage},
		{"set =", setUsage},
		{"set ts =4", setUsage},
	} {
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Errorf(":%s: err = %v, want %q", c.cmd, err, c.want)
		}
	}
	if !e.scr.opts.Bool("autoindent") {
		t.Error(":set! ai did not set ai")
	}
	if !e.scr.opts.Bool("wrapscan") {
		t.Error(":set ws! changed wrapscan")
	}
}

// D137: each bad word is reported, and the good ones still apply; two
// messages are shown together in the output overlay, the first with its
// period (nvi vs_msg).
func TestSetSeveralErrors(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	got := setShown(t, e, "set ts= 4")
	want := "set: ts option:  is an illegal number.\nset: no 4 option: 'set all' gives all option values."
	if got != want {
		t.Fatalf("shown %q, want %q", got, want)
	}
	// A query with an error: the list follows the message.
	got = setShown(t, e, "set bogus ts?")
	want = "set: no bogus option: 'set all' gives all option valuestabstop=8"
	if got != want {
		t.Fatalf("shown %q, want %q", got, want)
	}
	if err := e.exExecute("set ai bogus sw=2"); err == nil {
		t.Fatal("want an error")
	}
	if !e.scr.opts.Bool("autoindent") || e.scr.opts.Int("shiftwidth") != 2 {
		t.Fatal("the words around the bad one were not applied")
	}
}

// D138: names are looked up as nvi's opts_search does: its abbreviation list
// first, then full names, then a unique prefix; an ambiguous prefix is no
// option at all. A failed "noXXX" reports XXX.
func TestSetOptionNames(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	e.scr.opts.s["term"] = "goterm"
	for _, c := range []struct{ cmd, want string }{
		{"set ex?", "noexrc"},
		{"set li?", "lines=24"},
		{"set tag?", `tags="tags"`},
		{"set wi?", "window=23"},
		{"set w?", "window=23"},
		{"set tty?", `term="goterm"`},
		{"set ttytype?", `term="goterm"`},
		{"set to?", "timeout"},
		{"set tabs?", "tabstop=8"},
		{"set no", `noprint=""`},
		{"set auto?", "set: no auto option: 'set all' gives all option values."},
		{"set s?", "set: no s option: 'set all' gives all option values."},
		{"set nosuch", "set: no such option: 'set all' gives all option values."},
		{"set nonop", "set: nop option isn't a boolean."},
	} {
		if got := setShown(t, e, c.cmd); got != c.want {
			t.Errorf(":%s showed %q, want %q", c.cmd, got, c.want)
		}
	}
}

// D139 (and the D210 texts on the same path): values nvi rejects are
// refused with its messages, and the option keeps its value.
func TestSetRejectedValues(t *testing.T) {
	for _, c := range []struct{ cmd, opt, want string }{
		{"set ts=-1", "tabstop", "set: ts option: -1 is an illegal number"},
		{"set ts=+4", "tabstop", "set: ts option: +4 is an illegal number"},
		{"set ts=4x", "tabstop", "set: ts option: 4x is an illegal number"},
		{"set ts=99999999999999999999", "tabstop", "set: ts option: 99999999999999999999: value overflow"},
		{"set report=-3", "report", "set: report option: -3 is an illegal number"},
		{"set sw=0", "shiftwidth", "set: the sw option may never be set to 0"},
		{"set sidescroll=0", "sidescroll", "set: the sidescroll option may never be set to 0"},
		{"set columns=0", "columns", "Screen columns too small, less than 20"},
		{"set columns=501", "columns", "Screen columns too large, greater than 500"},
		{"set lines=0", "lines", "Screen lines too small, less than 1"},
		{"set lines=501", "lines", "Screen lines too large, greater than 500"},
		{"set paragraphs=abc", "paragraphs", "The paragraph option must be in two character groups"},
		{"set sections=a", "sections", "The section option must be in two character groups"},
		{"set nonumber=1", "number", "set: [no]number option doesn't take a value"},
		{"set ai=1", "autoindent", "set: [no]ai option doesn't take a value"},
		{"set nosw", "shiftwidth", "set: sw option isn't a boolean"},
		{"set notags", "tags", "set: tags option isn't a boolean"},
	} {
		e, _, _ := newTestEngine(t, "x\n")
		before := e.optDisplay(optByName[c.opt])
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Errorf(":%s: err = %v, want %q", c.cmd, err, c.want)
		}
		if after := e.optDisplay(optByName[c.opt]); after != before {
			t.Errorf(":%s changed %s to %s", c.cmd, before, after)
		}
	}
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("set ts=010 paragraphs=abcd"); err != nil {
		t.Fatal(err)
	}
	if e.scr.opts.Int("tabstop") != 10 || e.scr.opts.Str("paragraphs") != "abcd" {
		t.Fatal("good values not stored")
	}
}

// D140: noprint is an option, and its characters show as \xNN (\ooo with
// octal) on the screen and in :p output; a <tab> still expands.
func TestSetNoprintDisplay(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc\tb\x01d\n")
	e.Resize(23, 80)
	if err := e.exExecute("set noprint=b"); err != nil {
		t.Fatal(err)
	}
	cells := func() string {
		var b strings.Builder
		for _, c := range DisplayCells(e.scr.displayLine(1)) {
			b.WriteRune(c.Rune)
		}
		return b.String()
	}
	if got := cells(); got != `a\x62c  \x62^Ad` {
		t.Fatalf("screen line %q", got)
	}
	if got := e.scr.displayWidth(1); got != 15 {
		t.Fatalf("display width %d, want 15", got)
	}
	e.exExecute("set octal")
	if got := cells(); got != `a\142c  \142^Ad` {
		t.Fatalf("octal screen line %q", got)
	}
	e.exExecute("set nooctal")
	drive(e, "Q")
	out, err := e.ExBatchLine("l")
	if err != nil || len(out) != 1 || out[0] != `a\x62c^I\x62^Ad$` {
		t.Fatalf(":l output %q, %v", out, err)
	}
	if got := e.optDisplay(optByName["noprint"]); got != `noprint="b"` {
		t.Fatalf("noprint shown as %q", got)
	}
}

// D140: a character in print is shown as it is, also when noprint has it,
// whichever was set last. Control characters stay ^X.
func TestSetPrintDisplay(t *testing.T) {
	for _, c := range []struct{ set, want string }{
		{"noprint=bc", `a\x62\x63^A`},
		{"noprint=bc print=c", `a\x62c^A`},
		{"print=c noprint=bc", `a\x62c^A`},
		{"noprint=b print=b", `abc^A`},
		{"noprint=b print=b print=", `a\x62c^A`},
		{"print=\x01", `abc^A`},
	} {
		e, _, _ := newTestEngine(t, "abc\x01\n")
		e.Resize(23, 80)
		if err := e.exExecute("set " + c.set); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, c := range DisplayCells(e.scr.displayLine(1)) {
			b.WriteRune(c.Rune)
		}
		if b.String() != c.want {
			t.Errorf("set %q: line %q, want %q", c.set, b.String(), c.want)
		}
	}
}

// D147: ttywerase and altwerase exclude each other; the last one set wins
// (nvi common/options_f.c f_altwerase / f_ttywerase).
func TestSetWeraseLastWins(t *testing.T) {
	for _, c := range []struct{ keys, want string }{
		{":set ttywerase altwerase\rA foo.bar,baz\x17x\x1b", "alpha beta gamma foo.bar,x"},
		{":set ttywerase altwerase\rAfoo.bar\x17\x1b", "alpha beta gammafoo."},
		{":set altwerase ttywerase\rAfoo.bar\x17\x1b", "alpha beta gamma"},
	} {
		e, _, _ := newTestEngine(t, "alpha beta gamma\n")
		driveCtl(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%q: got %q, want %q", c.keys, got, c.want)
		}
	}
}

// D148: beautify drops unquoted control characters other than <tab> and
// <ff> typed in vi input (nvi v_txt.c ins_ch); a ^V-quoted one goes in.
func TestBeautifyDropsControls(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.exExecute("set bf")
	driveCtl(e, "Aa\x01b\x02c\x16\x01\x0c\x1b")
	if got := bufText(e); got != "xabc\x01\f" {
		t.Fatalf("got %q, want %q", got, "xabc\x01\f")
	}
	// A control rune that arrives without the control modifier (a paste).
	drive(e, "A\x05d\x1b")
	if got := bufText(e); got != "xabc\x01\fd" {
		t.Fatalf("got %q", got)
	}
	e.exExecute("set nobf")
	driveCtl(e, "A\x01\x1b")
	if got := bufText(e); got != "xabc\x01\fd\x01" {
		t.Fatalf("nobf: got %q", got)
	}
}

// D242: temporary files go in the directory option; a new file cannot be
// edited when none can be made there.
func TestDirectoryOption(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	dir := t.TempDir()
	tmpd := filepath.Join(dir, "tmpd")
	os.Mkdir(tmpd, 0o755)
	if err := e.exExecute("set directory=" + tmpd); err != nil {
		t.Fatal(err)
	}
	name, err := e.MakeTempFile()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(name) != tmpd || !strings.HasPrefix(filepath.Base(name), "vi.") {
		t.Fatalf("temp file %q, want vi.* in %s", name, tmpd)
	}
	os.Remove(name)

	e.exExecute("set directory=" + filepath.Join(dir, "nope"))
	err = e.exExecute("e " + filepath.Join(dir, "new.txt"))
	if want := "Error: Unable to create temporary file: No such file or directory"; err == nil || err.Error() != want {
		t.Fatalf(":e new file: err = %v, want %q", err, want)
	}
	if bufText(e) != "x" {
		t.Fatal(":e replaced the buffer")
	}
	// An existing file needs no temporary file.
	old := filepath.Join(dir, "old.txt")
	os.WriteFile(old, []byte("old\n"), 0o644)
	if err := e.exExecute("e " + old); err != nil {
		t.Fatal(err)
	}
	e.exExecute("set directory=")
	err = e.exExecute("e " + filepath.Join(dir, "new2.txt"))
	if want := "No directory edit option specified"; err == nil || err.Error() != want {
		t.Fatalf(":e with no directory: err = %v, want %q", err, want)
	}
}

// :set lists only the options changed from their defaults; the defaults
// taken from the environment and the screen size are not changes (nvi
// opts_init), and term is always listed (OPT_ADISP).
func TestSetChangedUsesEnvDefaults(t *testing.T) {
	tmp := t.TempDir() + "/"
	t.Setenv("TMPDIR", tmp)
	t.Setenv("SHELL", "/bin/ksh")
	t.Setenv("CDPATH", "/a:/b")
	t.Setenv("TERM", "goterm")
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	if got := e.scr.opts.Str("directory"); got != tmp {
		t.Fatalf("directory = %q, want $TMPDIR as it is", got)
	}
	if got := setShown(t, e, "set"); got != `term="goterm"` {
		t.Fatalf(":set showed %q", got)
	}
	e.exExecute("set ai sw=2 nows ic list ts=4")
	// Seven options in five columns: two rows, filled column by column.
	want := "autoindent      list            tabstop=4       nowrapscan\n" +
		"ignorecase      shiftwidth=2    term=\"goterm\""
	if got := setShown(t, e, "set"); got != want {
		t.Fatalf(":set showed\n%s\nwant\n%s", got, want)
	}
}

// D137: the lines :mkexrc writes (nvi opts_save: a blank or backslash in a
// value escaped with a backslash, numbers left-justified in three columns)
// read back as the values they came from. nvi itself turns the "\\" pair
// into a ^V (its ex.c backslash-to-literal-next rewrite meets argv_exp3), so
// it cannot read back a backslash; govi reads the backslash.
func TestSetReadsMkexrcLines(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	for _, line := range []string{
		`set paragraphs=IPLPPPQPP\ LIpplpipbp`,
		"set shellmeta=~{[*?$`'\"\\\\",
		"set tabstop=4  ",
		"set noprint=",
		`set tags=a\ b\\c`,
	} {
		if err := e.exExecute(line); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
	}
	o := e.scr.opts
	if got := o.Str("paragraphs"); got != "IPLPPPQPP LIpplpipbp" {
		t.Errorf("paragraphs = %q", got)
	}
	if got := o.Str("shellmeta"); got != "~{[*?$`'\"\\" {
		t.Errorf("shellmeta = %q", got)
	}
	if got := o.Int("tabstop"); got != 4 {
		t.Errorf("tabstop = %d", got)
	}
	if got := o.Str("tags"); got != `a b\c` {
		t.Errorf("tags = %q", got)
	}
}

// D137: a <carriage-return> is not a blank to :set (nvi argv_exp3
// isblank): "set ai<CR>" names the option "ai<CR>".
func TestSetCarriageReturnIsNotBlank(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	err := e.exExecute("set ai\r")
	if want := "set: no ai\r option: 'set all' gives all option values"; err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	err = e.exExecute("set ts=4 \r")
	if want := "set: no \r option: 'set all' gives all option values"; err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if e.scr.opts.Int("tabstop") != 4 || e.scr.opts.Bool("autoindent") {
		t.Fatal("wrong option state")
	}
}

// govi's own options (foreground, background, mode, refresh, tooltip*, unicode) are
// found by full name or abbreviation only, never by a prefix, so a prefix
// means what it means in nvi: "h" is hardtabs, "fo" and "ref" are no option.
func TestSetPrefixSkipsGoviOptions(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	for _, c := range []struct{ cmd, want string }{
		{"set h?", "hardtabs=0"},
		{"set fo?", "set: no fo option: 'set all' gives all option values."},
		{"set ref?", "set: no ref option: 'set all' gives all option values."},
		{"set uni?", "set: no uni option: 'set all' gives all option values."},
		{"set unicode?", "unicode"},
		{"set fg?", `foreground=""`},
		{"set refresh?", `refresh="20ms"`},
		{"set too?", "set: no too option: 'set all' gives all option values."},
		{"set tooltipdelay?", "tooltipdelay=500"},
	} {
		if got := setShown(t, e, c.cmd); got != c.want {
			t.Errorf("%s: got %q, want %q", c.cmd, got, c.want)
		}
	}
}
