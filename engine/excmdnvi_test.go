package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture of the catalog's ex command entries ("fq").
const excmdFq = "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\n"

// exBatch runs one batch line and returns its output joined by "|" and its
// error text.
func exBatch(e *Engine, line string) (string, string) {
	out, err := e.ExBatchLine(line)
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	return strings.Join(out, "|"), msg
}

// D131, D118: a command whose nvi table entry takes no address fails with
// its usage when given one, and one whose syntax is "" or "!" fails when
// given an argument (nvi ex/ex.c ex_cmd).
func TestExNoAddressOrArgUsage(t *testing.T) {
	cases := []struct{ cmd, err string }{
		{"1,2f", "Usage: f[ile] [name]"},
		{"1cd sub", "Usage: cd[!] [directory]"},
		{"1chd sub", "Usage: chd[ir][!] [directory]"},
		{"1so s.ex", "Usage: so[urce] file"},
		{"1set ai", "Usage: se[t] [option[=[value]]...] [nooption ...] [option? ...] [all]"},
		{"1version", "Usage: version"},
		{"version x", "Usage: version"},
		{"prev +2", "Usage: [Pp]rev[ious][!]"},
		{"args x", "Usage: ar[gs]"},
		{"1args", "Usage: ar[gs]"},
		{"rew x", "Usage: rew[ind][!]"},
		{"1u", "Usage: u[ndo]"},
		{"u x", "Usage: u[ndo]"},
		{"1q", "Usage: q[uit][!]"},
		{"1map a b", "Usage: map[!] [keys replace]"},
		{"1ab a b", "Usage: ab[brev] [word replace]"},
		{"1help", "Usage: he[lp]"},
		{"help x", "Usage: he[lp]"},
		{"pre x", "Usage: pre[serve]"},
		{"1tagn", "Usage: tagn[ext][!]"},
		{"1display b", "Usage: display b[uffers] | c[onnections] | s[creens] | t[ags]"},
		{"1su", "Usage: su[spend][!]"},
		{"su x", "Usage: su[spend][!]"},
		{"e a b", "Usage: [Ee][dit][!] [+cmd] [file]"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, excmdFq)
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.err {
			t.Errorf("%q: error %v, want %q", c.cmd, err, c.err)
		}
	}
}

// D130: nvi looks a command name up in table order and its substitute entry
// is just "s", so ":su" is suspend and ":st" stop; ":s" and ":sub" stay
// substitute in govi.
func TestExSuspendAbbreviation(t *testing.T) {
	for name, want := range map[string]string{
		"su": "suspend", "sus": "suspend", "st": "stop", "s": "substitute", "sub": "substitute",
	} {
		d, err := findCmd(name)
		if err != nil || d.full != want {
			t.Errorf("findCmd(%q) = %v, %v; want %s", name, d, err, want)
		}
	}
}

// D098: the :g delimiter may be any non-alphanumeric but '\' and '|', so
// ":g!foo!d" (:g! with 'f') is a usage error, while :v has no ! flag and
// ":v!foo!d" uses '!' as the delimiter. With no previous substitute :& and a
// :g running it fail with nvi's "No previous regular expression".
func TestExGlobalDelimiterAndNoPrevious(t *testing.T) {
	const gUsage = "Usage: [line [,line]] g[lobal][!] [;/]RE[;/] [commands]"
	runUaCases(t, excmdFq, 1, []uaCase{
		{"g!foo!d", gUsage, ""},
		{"g", gUsage, ""},
		{"g|a|d", gUsage, ""},
		{"v|a|d", "Usage: [line [,line]] v [;/]RE[;/] [commands]", ""},
		{"v!foo!d", "", "aa foo\ncc foo bar\nee foo"},
		{"g!/foo/d", "", "aa foo\ncc foo bar\nee foo"},
		{"g/foo/&", "No previous regular expression\n" + pendingDiscardedMsg, ""},
		{"&", "No previous regular expression", ""},
		{"s", "No previous regular expression", ""},
		{"g//d", "No previous regular expression", ""},
	})
}

// D088: the # l p flags after a command print the new current line in ex
// mode, + and - move it, and :s prints each changed line once per flag. The
// print commands combine the flags with their own and print once (nvi
// prints "2p #" twice, an nvi bug that is not copied).
func TestExPrintFlags(t *testing.T) {
	cases := []struct{ cmds, out, err string }{
		{"2,3t$ #", "     8  cc foo bar", ""},
		{"2,3t$ l", "cc foo bar$", ""},
		{"2d #", "     2  cc foo bar", ""},
		{"2d a #", "     2  cc foo bar", ""},
		{"2d 2 l", "dd baz$", ""},
		{"1,3j p", "aa foo bb bar cc foo bar", ""},
		{"%s/foo/X/ #", "     1  aa X|     3  cc X bar|     5  ee X", ""},
		{"2s/b/X/ p#l", "Xb bar$|     2  Xb bar|Xb bar", ""},
		{"2s/b/X/ 2 p", "Xb bar|cc foo Xar", ""},
		{"2= #", "2|     6  ff qux", ""},
		{"2p #", "     2  bb bar", ""},
		{"2p 2 #", "     2  bb bar|     3  cc foo bar", ""},
		{"2l #", "     2  bb bar$", ""},
		{"2nu l", "     2  bb bar$", ""},
		{"2p l #", "", "Usage: [line [,line]] p[rint] [count] [#l]"},
		{"2p x", "", "Usage: [line [,line]] p[rint] [count] [#l]"},
		{"2= x", "", "Usage: [line] = [flags]"},
		{"2d -;.=", "|1", ""},
		{"2d ++;.=", "|4", ""},
		{"2s/b/X/ -;.=", "|1", ""},
		{"2,3t0 +;.=", "|3", ""},
		{"1d -", "", "Flag offset to before line 1"},
		{"6p +", "ff qux", "Flag offset past end-of-file"},
		{"2m0 #", "", "Usage: [line [,line]] m[ove] line"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, excmdFq)
		e.SetBatchMode()
		e.EnterEx()
		var outs []string
		errText := ""
		for _, cmd := range strings.Split(c.cmds, ";") {
			out, msg := exBatch(e, cmd)
			outs = append(outs, out)
			if msg != "" {
				errText = msg
				break
			}
		}
		if got := strings.Join(outs, "|"); got != c.out || errText != c.err {
			t.Errorf("%q: output %q error %q, want %q %q", c.cmds, got, errText, c.out, c.err)
		}
	}
}

// D095: inside :g, a / i / c read no input; their text is what follows the
// '|' (nvi ex_append.c ex_aci), so ":g/s/c" deletes the matches and
// ":g/a/a|X" appends X after each (nvi's "Illegal address" abort there is
// the D094 range bug and is not copied). Text after a/i/c itself is a usage
// error. A <newline> in the body has a backslash before it (D543).
func TestExGlobalAppendInsertChange(t *testing.T) {
	const fF = "a line\ntwo spaces\nlast\nmore a\n"
	runUaCases(t, fF, 1, []uaCase{
		{"g/a/a", "", ""},
		{"g/s/c", "", "a line\nmore a"},
		{"g/a/a|X", "", "a line\nX\ntwo spaces\nX\nlast\nX\nmore a\nX"},
		{"g/s/i|Z", "", "a line\nZ\ntwo spaces\nZ\nlast\nmore a"},
		{"g/s/c|Z", "", "a line\nZ\nZ\nmore a"},
		{"g/m/a|X\\\n.\\\n-s/a/A/", "", "a line\ntwo spaces\nlast\nmore A\nX"},
		{"g/m/a|X\\\nY\\\n", "", "a line\ntwo spaces\nlast\nmore a\nX\nY\n"},
		{"g/e/a\\\rX\rY", "Usage: [line] a[ppend][!]\n" + pendingDiscardedMsg, ""},
		{"2i x", "Usage: [line] i[nsert][!]", ""},
		{"2c z", "Usage: [line [,line]] c[hange][!] [count]", ""},
	})
	// In vi the keys after ":g/a/a" are vi commands, not input text.
	e, _, _ := newTestEngine(t, fF)
	drive(e, ":g/a/a\rx")
	if got, want := bufText(e), "a line\ntwo spaces\nlast\nore a"; got != want || e.exInputActive() {
		t.Errorf(":g/a/a then x: %q (input %v), want %q", got, e.exInputActive(), want)
	}
}

// D248: a bare address as the :g body prints that line for each match, as
// nvi does for ":g/x/1|" and ":g/x/ 1". nvi's own ":g/x/1" reads its number
// past the end of the unterminated body copy (ex.c ex_line on the copy made
// at ex.c:2149) and fails with "The  command is unknown" or a bus error.
func TestExGlobalBareAddressBody(t *testing.T) {
	e, _, _ := newTestEngine(t, "1 x\n2\n3 x\n4\n")
	e.EnterEx()
	if out, msg := exBatch(e, "g/x/1"); out != "1 x|1 x" || msg != "" {
		t.Errorf("g/x/1: %q %q", out, msg)
	}
}

// D118: :cd expands its argument like a file name, takes at most one, and
// reports a failure as nvi's system error.
func TestExCdArgument(t *testing.T) {
	e, _, path := newTestEngine(t, excmdFq)
	dir := filepath.Dir(path)
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.SetCwd(dir)
	for _, c := range []struct{ cmd, err string }{
		{"cd %", "Error: " + path + ": Not a directory"},
		{"cd nonexist", "Error: nonexist: No such file or directory"},
		{"cd sub deep", "Usage: cd[!] [directory]"},
	} {
		if err := e.exExecute(c.cmd); err == nil || err.Error() != c.err {
			t.Errorf("%q: error %v, want %q", c.cmd, err, c.err)
		}
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("cd sub"); err != nil || e.Cwd() != filepath.Join(real, "sub") {
		t.Errorf("cd sub: %v, cwd %q", err, e.Cwd())
	}
}

// D282: :args and :f print in a batch script, where ordinary informational
// messages are silenced (nvi prints them through ex_printf and msgq_status).
func TestExBatchArgsAndFile(t *testing.T) {
	// The name as given: a short one, as a long path starts a new line
	// first (nvi ex_args counts the columns).
	e, _, _ := newTestEngine(t, "a\nb\n")
	e.scr.argv, e.scr.argIdx = []string{"f.txt"}, 0
	e.EnterEx()
	if out, msg := exBatch(e, "args"); out != "[f.txt]" || msg != "" {
		t.Errorf("args: %q %q", out, msg)
	}
	if out, msg := exBatch(e, "f"); !strings.HasSuffix(out, ": unmodified: line 2 of 2 [100%]") || msg != "" {
		t.Errorf("f: %q %q", out, msg)
	}
}

// D154: the shell runs with its base name as $0 (nvi execl(shell, name,
// "-c", ...)).
func TestShellCommandArgv0(t *testing.T) {
	c := ShellCommand("/bin/sh", "echo $0")
	out, err := c.Output()
	if err != nil {
		t.Skip(err)
	}
	if got := strings.TrimSpace(string(out)); got != "sh" {
		t.Errorf("$0 = %q, want sh", got)
	}
}

// D106: ^V^J on the colon line ends the command there, and the rest is
// typed as vi commands, so ":s/a/^V^J/" deletes the 'a' without splitting
// the line and "/" then searches for it again (cursor on "lpha"'s 'a').
func TestColonCtrlVCtrlJ(t *testing.T) {
	e, _, _ := newTestEngine(t, "alpha beta\ngamma delta\nthree\nfour\nfive\n")
	driveCtl(e, ":s/a/\x16\n/\r")
	if got := bufText(e); got != "lpha beta\ngamma delta\nthree\nfour\nfive" {
		t.Errorf("buffer %q", got)
	}
	if want := (Pos{Line: 1, Col: 3}); e.cursor() != want {
		t.Errorf("cursor %+v, want %+v", e.cursor(), want)
	}
}

// D284: a buffer named between an operator and its motion fails the
// command, and the keys after it are new commands.
func TestBufferAfterOperator(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc def\nghi\n")
	e.Resize(10, 80) // the message fits on the status row, as at 80 columns
	drive(e, "d\"")
	if e.scr.msg != "Buffers should be specified before the command" {
		t.Errorf("msg %q", e.scr.msg)
	}
	drive(e, "aw\"aP\x1b")
	if got := bufText(e); got != "aw\"aPbc def\nghi" {
		t.Errorf("buffer %q", got)
	}
}
