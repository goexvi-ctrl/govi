package engine

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// D319: which ex commands a '|' ends, and how ^V quotes it -- nvi's
// ex/ex.c ex_cmd. Each row was checked against nvi in goterm.
func TestBarSplitRule(t *testing.T) {
	type row struct {
		line, cmd, arg, rest string
		force, plus          bool
		plusCmd              string
	}
	rows := []row{
		// The file commands end at a '|': :e, :ex, :n, :vs and vi-mode :vi
		// no longer take the rest of the line.
		{line: "e g.txt|zzz", cmd: "edit", arg: "g.txt", rest: "zzz"},
		{line: "e! g.txt|zzz", cmd: "edit", arg: "g.txt", rest: "zzz", force: true},
		{line: "ex g.txt|zzz", cmd: "ex", arg: "g.txt", rest: "zzz"},
		{line: "n g.txt|zzz", cmd: "next", arg: "g.txt", rest: "zzz"},
		{line: "vs g.txt|zzz", cmd: "vsplit", arg: "g.txt", rest: "zzz"},
		{line: "vi g.txt|zzz", cmd: "visual", arg: "g.txt", rest: "zzz"},
		{line: "w x.txt|zzz", cmd: "write", arg: "x.txt", rest: "zzz"},
		{line: "r f|zzz", cmd: "read", arg: "f", rest: "zzz"},
		{line: "cd dir|zzz", cmd: "cd", arg: "dir", rest: "zzz"},
		{line: "so so.vi|set ts?", cmd: "source", arg: "so.vi", rest: "set ts?"},
		{line: "f new|zzz", cmd: "file", arg: "new", rest: "zzz"},
		{line: "mk mk.rc|zzz", cmd: "mkexrc", arg: "mk.rc", rest: "zzz"},
		{line: "tag foo|zzz", cmd: "tag", arg: "foo", rest: "zzz"},
		{line: "set ts=4|set sw=2", cmd: "set", arg: "ts=4", rest: "set sw=2"},
		{line: "k a|'a", cmd: "k", arg: "a", rest: "'a"},
		{line: "map a b|c", cmd: "map", arg: "a b", rest: "c"},
		{line: "ab a b|c", cmd: "abbreviate", arg: "a b", rest: "c"},
		// A +cmd runs to the first unquoted blank, '|' and all; a ^V
		// quotes a blank there and is dropped; a backslash does not.
		{line: "e +2 g.txt|zzz", cmd: "edit", arg: "g.txt", rest: "zzz", plus: true, plusCmd: "2"},
		{line: "e +1|s/g/G/ g.txt|zzz", cmd: "edit", arg: "g.txt", rest: "zzz", plus: true, plusCmd: "1|s/g/G/"},
		{line: "e +set\x16 ts=3 g.txt", cmd: "edit", arg: "g.txt", plus: true, plusCmd: "set ts=3"},
		{line: `e +set\ ts=3 g.txt`, cmd: "edit", arg: "ts=3 g.txt", plus: true, plusCmd: `set\`},
		{line: "e + g.txt", cmd: "edit", arg: "g.txt", plus: true},
		{line: "n +2 g.txt|zzz", cmd: "next", arg: "g.txt", rest: "zzz", plus: true, plusCmd: "2"},
		// The rest of the line: :!, :g, :v, and the filter forms of :r and
		// :w. :w's '!' must follow a blank: ":w!cmd" and ":w! !cmd" split.
		{line: "g/x/p|p", cmd: "global", arg: "/x/p|p"},
		{line: "v/x/p|p", cmd: "vglobal", arg: "/x/p|p"},
		{line: "!echo a|tr a b", cmd: "!", arg: "echo a|tr a b"},
		{line: "r !echo a|tr a b", cmd: "read", arg: "!echo a|tr a b"},
		{line: "r!echo a|tr a b", cmd: "read", arg: "!echo a|tr a b"},
		{line: "w !tr a b|cat", cmd: "write", arg: "!tr a b|cat"},
		{line: "w!cat|zzz", cmd: "write", arg: "cat", rest: "zzz", force: true},
		{line: "w! !cat|zzz", cmd: "write", arg: "!cat", rest: "zzz", force: true},
		// :s skips its RE and replacement; the flags form has none.
		{line: "s/a/b|c/", cmd: "substitute", arg: "/a/b|c/"},
		{line: "s/a/b/|p", cmd: "substitute", arg: "/a/b/", rest: "p"},
		{line: "s|zzz", cmd: "substitute", arg: "", rest: "zzz"},
		{line: `s\a\b\|zzz`, cmd: "substitute", arg: `\a\b\|zzz`},
		// A backslash quotes no '|'; a ^V does, and is dropped. Before
		// anything else the ^V stays (so ^V^V| is ^V then a quoted |).
		{line: `e g\|h`, cmd: "edit", arg: `g\`, rest: "h"},
		{line: `w x\|y`, cmd: "write", arg: `x\`, rest: "y"},
		{line: `2p\|zzz`, cmd: "print", arg: `\`, rest: "zzz"},
		{line: "e g\x16|h", cmd: "edit", arg: "g|h"},
		{line: "e g\x16\x16|h", cmd: "edit", arg: "g\x16|h"},
		{line: "e g\x11|h", cmd: "edit", arg: "g|h"},
		{line: "w x\x16|y", cmd: "write", arg: "x|y"},
		{line: "set ts=4\x16|set sw=2", cmd: "set", arg: "ts=4|set sw=2"},
		{line: "exusage a\x16|b", cmd: "exusage", arg: "a|b"},
		{line: "map a\x16|b x|map", cmd: "map", arg: "a|b x", rest: "map"},
		{line: "map a b\x16x ", cmd: "map", arg: "a b\x16x "},
		// A <newline> ends a command too, unless a ^V quotes it.
		{line: "map a b\nc", cmd: "map", arg: "a b", rest: "c"},
		{line: "map a b\x16\nc", cmd: "map", arg: "a b\nc"},
	}
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	for _, r := range rows {
		c, err := e.parseEx(r.line)
		if err != nil {
			t.Errorf("%q: %v", r.line, err)
			continue
		}
		if c.def.full != r.cmd || c.arg != r.arg || c.pipeRest != r.rest || c.force != r.force ||
			c.plus != r.plus || c.plusCmd != r.plusCmd {
			t.Errorf("%q: cmd %q arg %q rest %q force %v plus %v %q; want %q %q %q %v %v %q",
				r.line, c.def.full, c.arg, c.pipeRest, c.force, c.plus, c.plusCmd,
				r.cmd, r.arg, r.rest, r.force, r.plus, r.plusCmd)
		}
	}

	// In a startup file, EXINIT, -c or a :source'd file only ^V quotes
	// (nvi E_VLITONLY): a ^Q there is text and the '|' ends the command.
	e.sourcing++
	c, err := e.parseEx("e g\x11|h")
	e.sourcing--
	if err != nil || c.arg != "g\x11" || c.pipeRest != "h" {
		t.Errorf("sourced e g^Q|h: arg %q rest %q err %v; want %q %q", c.arg, c.pipeRest, err, "g\x11", "h")
	}

	// In ex mode :visual is nvi's C_VISUAL_EX: no +cmd, and it splits.
	e.enterExMode()
	c, err = e.parseEx("vi +|p")
	if err != nil || c.def.full != "visual" || c.arg != "+" || c.pipeRest != "p" || c.plus {
		t.Errorf("ex-mode vi +|p: %+v err %v; want arg + rest p, no +cmd", c, err)
	}
}

// barFixture makes buf.txt, g.txt and m.txt in a fresh directory, changes
// into it and edits buf.txt there.
func barFixture(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"buf.txt": "a1 a2\nb|c\nx a y\nlast\n",
		"g.txt":   "gline\n",
		"m.txt":   "m1\nm2\nm3\nm4\nm5\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open("buf.txt"); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 70)
	return e
}

// D319: ":e g.txt|zzz" edits g.txt and then runs zzz, as in nvi; the new
// file's status line comes after the error, behind a continue prompt.
func TestEditBarRunsRest(t *testing.T) {
	for _, cmd := range []string{"e", "e!", "ex", "n", "vi"} {
		e := barFixture(t)
		drive(e, ":"+cmd+" g.txt|zzz\r")
		if e.scr.name != "g.txt" {
			t.Errorf(":%s g.txt|zzz edits %q, want g.txt", cmd, e.scr.name)
		}
		lines, _, prompt := page(e)
		want := []string{"The zzz command is unknown.", "g.txt: 1 lines, 6 characters"}
		if !slices.Equal(lines, want) || prompt != promptContinue {
			t.Errorf(":%s g.txt|zzz: lines %q prompt %q, want %q", cmd, lines, prompt, want)
		}
	}
	// Output after the switch too: the line, then the status line.
	e := barFixture(t)
	drive(e, ":e g.txt|p\r")
	lines, _, prompt := page(e)
	if want := []string{"gline", "g.txt: 1 lines, 6 characters"}; !slices.Equal(lines, want) || prompt != promptContinue {
		t.Errorf(":e g.txt|p: lines %q prompt %q, want %q", lines, prompt, want)
	}
	// A ^V-quoted '|' is part of the name; a backslash quotes nothing.
	e = barFixture(t)
	drive(e, ":e g\x16\x16|h\r")
	if e.scr.name != "g|h" {
		t.Errorf(":e g^V|h edits %q, want g|h", e.scr.name)
	}
	e = barFixture(t)
	drive(e, ":w x\\|y\r")
	// The shell that expands the name makes x of x\ on macOS and leaves it
	// alone on Linux, for nvi too.
	if _, err := os.Stat("x"); err != nil {
		if _, err := os.Stat(`x\`); err != nil {
			t.Errorf(`:w x\|y wrote neither "x" nor "x\": %v`, err)
		}
	}
}

// D319: nvi runs a +cmd by putting it in front of the commands after the
// '|', with nothing between them (ex/ex.c, "Prepend the + command").
func TestEditPlusCmdJoinsRest(t *testing.T) {
	// "1|s/m/M/" + "g": the g is the :s flag, not a :global.
	e := barFixture(t)
	if err := e.RunEx("e +1|s/m/M/ m.txt|g"); err != nil {
		t.Fatalf(":e +1|s/m/M/ m.txt|g: %v", err)
	}
	if got := bufText(e); got != "M1\nm2\nm3\nm4\nm5" {
		t.Errorf(":e +1|s/m/M/ m.txt|g: %q", got)
	}
	// "2" + "zzz" is "2zzz": the zzz command is unknown.
	e = barFixture(t)
	if err := e.RunEx("e +2 m.txt|zzz"); err == nil || err.Error() != "The zzz command is unknown" {
		t.Errorf(":e +2 m.txt|zzz: %v", err)
	}
	// "3" + ",$s/^/Q/" is "3,$s/^/Q/" (run alone, ",$" would start at the
	// last line, where a +cmd starts).
	e = barFixture(t)
	if err := e.RunEx("e +3 m.txt|,$s/^/Q/"); err != nil {
		t.Fatalf(":e +3 m.txt|,$s/^/Q/: %v", err)
	}
	if got := bufText(e); got != "m1\nm2\nQm3\nQm4\nQm5" {
		t.Errorf(":e +3 m.txt|,$s/^/Q/: %q", got)
	}
	// With no +cmd, or a bare "+", the rest runs alone, from line 1.
	e = barFixture(t)
	if err := e.RunEx("e + m.txt|s/m/M/"); err != nil {
		t.Fatalf(":e + m.txt|s/m/M/: %v", err)
	}
	if got := bufText(e); got != "M1\nm2\nm3\nm4\nm5" {
		t.Errorf(":e + m.txt|s/m/M/: %q", got)
	}
	// A +cmd ending in a ^V gets another, so it does not quote the rest.
	c := &exCmd{plusCmd: "s/1/\x16", pipeRest: "|x"}
	if got := e.plusLine(c); got != "s/1/\x16\x16|x" || c.pipeRest != "" {
		t.Errorf("plusLine: %q rest %q", got, c.pipeRest)
	}
}

// After a switch to a new screen nvi runs the rest of the line there and
// shows no status line when the rest wrote something.
func TestNewScreenBarNoStatus(t *testing.T) {
	e := barFixture(t)
	drive(e, ":E g.txt|zzz\r")
	if lines, _, _ := page(e); lines != nil || msgOf(e) != "The zzz command is unknown." {
		t.Errorf(":E g.txt|zzz: lines %q msg %q", lines, msgOf(e))
	}
	e = barFixture(t)
	drive(e, ":E g.txt|p\r")
	if lines, _, _ := page(e); lines != nil || msgOf(e) != "gline" {
		t.Errorf(":E g.txt|p: lines %q msg %q", lines, msgOf(e))
	}
}

// A failed line counts its commands with the same quoting: a ^V-quoted
// '|' does not make a pending command (nvi ex_cmd err:).
func TestExMoreCommandsQuote(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	for line, want := range map[string]bool{
		"zz|p":       true,
		"zz|":        false,
		"zz\x16|p":   false,
		"zz\x11|p":   false,
		"zz\x16\x16": false,
	} {
		if got := e.exMoreCommands(nil, line); got != want {
			t.Errorf("exMoreCommands(%q) = %v, want %v", line, got, want)
		}
	}
	e.sourcing++
	defer func() { e.sourcing-- }()
	if !e.exMoreCommands(nil, "zz\x11|p") {
		t.Error("sourced: a ^Q-quoted | should count as a separator")
	}
}
