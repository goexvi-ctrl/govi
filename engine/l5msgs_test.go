package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Level 5 message texts ported from nvi (catalog D036, D133, D195, D206,
// D207, D209, D184, D251, D205, D112, D134, D135). Each expected text was
// checked against the nvi oracle; govi keeps its convention of no trailing
// period (D192).

// wantMsg fails unless the status message is want and no bell rang since
// bells0.
func wantMsg(t *testing.T, e *Engine, fe *captureFrontend, what, want string, bells0 int) {
	t.Helper()
	if e.scr.msg != want {
		t.Errorf("%s: message %q, want %q", what, e.scr.msg, want)
	}
	if fe.bells != bells0 {
		t.Errorf("%s: %d bells, want none", what, fe.bells-bells0)
	}
}

// D036: z followed by a key that is not a type is z's usage, with no bell
// (nvi v_z).
func TestZUnknownTypeIsUsage(t *testing.T) {
	const usage = "Usage: [line]z[window_size][-|.|+|^|<CR>]"
	for _, keys := range []string{"zx", "z=", "z!", "3zx", "z5x"} {
		e, fe, _ := newTestEngine(t, "a\nb\nc\n")
		b := fe.bells
		drive(e, keys)
		wantMsg(t, e, fe, keys, usage, b)
	}
}

// D133: Z followed by anything but Z is Z's usage, with no bell, and the
// editor stays (nvi vi.c v_cmd).
func TestZOtherThanZZIsUsage(t *testing.T) {
	for _, keys := range []string{"ZQ", "Zq", "Zx", "xZQ"} {
		e, fe, _ := newTestEngine(t, "a\nb\n")
		b := fe.bells
		drive(e, keys)
		wantMsg(t, e, fe, keys, "Usage: ZZ", b)
		if e.ShouldQuit() {
			t.Errorf("%s quit", keys)
		}
	}
}

// D195: an operating-system error names the file as the user gave it, in
// nvi's M_SYSERR form "Error: name: reason", and never govi's temp file.
func TestOSErrorsNameTheFile(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	dir := filepath.Dir(path)
	e.cwd = dir
	cases := []struct{ cmd, want string }{
		{"w nodir/x", "Error: nodir/x: No such file or directory"},
		{"w! nodir/x", "Error: nodir/x: No such file or directory"},
		{"1w nodir/x", "Error: nodir/x: No such file or directory"},
		{"w >> nodir/x", "Error: nodir/x: No such file or directory"},
		{"r nonexist", "Error: nonexist: No such file or directory"},
		{"so nonexist", "Error: nonexist: No such file or directory"},
		{"cs add nonexist", "Error: nonexist: No such file or directory"},
		{"cs add .", "Error: ./cscope.out: No such file or directory"},
	}
	for _, c := range cases {
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Errorf(":%s: %v, want %q", c.cmd, err, c.want)
		}
	}
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	ro := filepath.Join(dir, "ro")
	if err := os.Mkdir(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(ro, 0o755)
	unread := writeTemp(t, dir, "unread.txt", "hi\n")
	if err := os.Chmod(unread, 0); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ cmd, want string }{
		{"w ro/new.txt", "Error: ro/new.txt: Permission denied"},
		{"1,2w ro/new.txt", "Error: ro/new.txt: Permission denied"},
		{"r unread.txt", "Error: unread.txt: Permission denied"},
		{"so unread.txt", "Error: unread.txt: Permission denied"},
		// The failed writes above make :e refuse to leave the buffer
		// without ! (D523).
		{"e unread.txt", "The last write of ro/new.txt failed; write or use ! to override"},
		{"e! unread.txt", "Error: unread.txt: Permission denied"},
	} {
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Errorf(":%s: %v, want %q", c.cmd, err, c.want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(ro, ".govi-*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

// D206: when no tag matches, a tags file that cannot be read is reported
// after "tag not found", once (nvi ctag_slist, TAGF_ERR_WARN).
func TestTagMissingTagsFile(t *testing.T) {
	e := tagFixture(t)
	mustEx(t, e, "set tags=nosuch\\ tags")
	const both = "zzz: tag not found\nError: nosuch: No such file or directory"
	if err := e.exExecute("ta zzz"); err == nil || err.Error() != both {
		t.Fatalf(":ta zzz: %v, want %q", err, both)
	}
	if err := e.exExecute("ta zzz"); err == nil || err.Error() != "zzz: tag not found" {
		t.Fatalf("second :ta zzz: %v", err)
	}
	// Setting the option to another value warns again.
	mustEx(t, e, "set tags=nosuch")
	e.Resize(24, 80)
	drive(e, ":ta zzz\r")
	if want := "zzz: tag not found; Error: nosuch: No such file or directory."; e.scr.msg != want {
		t.Fatalf(":ta zzz in vi: %q, want %q", e.scr.msg, want)
	}
}

// D206: a tag address that fails in the file the jump entered is shown
// before that file's status line: "; "-joined after ^], as a listing after
// a colon command.
func TestTagAddressErrorThenStatus(t *testing.T) {
	e := tagFixture(t)
	writeTemp(t, ".", "t.c", "int f()\n")
	writeTemp(t, ".", "tags", "miss\tt.c\t/^nothere$/\nnof\tt.c\t99\n")
	writeTemp(t, ".", "m.txt", "miss nof\n")
	e.Resize(24, 80)
	mustEx(t, e, "e m.txt")
	ctrl(e, ']')
	if want := "miss: search pattern not found; t.c: 1 lines, 8 characters"; e.scr.msg != want || e.scr.name != "t.c" {
		t.Fatalf("^]: in %s, message %q, want %q", e.scr.name, e.scr.msg, want)
	}
	drive(e, ":e main.txt\r:ta nof\r")
	lines, div, prompt := page(e)
	if !div || len(lines) != 2 || lines[0] != "nof: the tag's line number is past the end of the file." ||
		lines[1] != "t.c: 1 lines, 8 characters" || prompt != promptContinue {
		t.Fatalf(":ta nof: divider %v lines %q prompt %q", div, lines, prompt)
	}
}

// D207: ^^ with no alternate file (nvi v_switch).
func TestCtrlCaretNoAlternate(t *testing.T) {
	e, fe, _ := newTestEngine(t, "a\n")
	b := fe.bells
	ctrl(e, '^')
	wantMsg(t, e, fe, "^^", "No previous file to edit", b)
}

// D209: :m into its own range (nvi ex_move).
func TestMoveIntoItself(t *testing.T) {
	e, _, _ := newTestEngine(t, "1\n2\n3\n4\n")
	for _, cmd := range []string{"2,3m2", "2,3m3", "2,4m3"} {
		if err := e.exExecute(cmd); err == nil || err.Error() != "Destination line is inside move range" {
			t.Errorf(":%s: %v", cmd, err)
		}
	}
}

// D184: the secure option's refusals name the form or the command (nvi
// EXM_SECURE_F "That form of %s", EXM_SECURE "The %s command").
func TestSecureMessages(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	mustEx(t, e, "set secure")
	for _, c := range []struct{ cmd, want string }{
		{"r !ls", "That form of read is not supported when the secure edit option is set"},
		{"r !", "That form of read is not supported when the secure edit option is set"},
		{"w !cat", "That form of write is not supported when the secure edit option is set"},
		{"w !", "That form of write is not supported when the secure edit option is set"},
		{"stop", "The stop command is not supported when the secure edit option is set"},
		{"st", "The stop command is not supported when the secure edit option is set"},
		{"sus", "The suspend command is not supported when the secure edit option is set"},
		{"!ls", "The ! command is not supported when the secure edit option is set"},
	} {
		if err := e.exExecute(c.cmd); err == nil || err.Error() != c.want {
			t.Errorf(":%s: %v, want %q", c.cmd, err, c.want)
		}
	}
	ctrl(e, 'z')
	if want := "The ^Z command is not supported when the secure edit option is set"; e.scr.msg != want {
		t.Errorf("^Z: %q", e.scr.msg)
	}
}

// D251: a command that fails with more commands pending also reports "Ex
// command failed: pending commands discarded" (nvi ex_cmd): after a '|',
// in a :g body, in a sourced file, in an ex @ buffer. A failure in the last
// command of a line does not.
func TestPendingCommandsDiscarded(t *testing.T) {
	const pd = "\n" + pendingDiscardedMsg
	for _, c := range []struct{ cmd, want string }{
		{"zzz|1p", "The zzz command is unknown" + pd},
		{"zzz/a|b/", "The zzz command is unknown" + pd},
		{"5,2p|1p", "The second address is smaller than the first" + pd},
		{"s/qqq/r/|1p", "No match found" + pd},
		{"g/x/'ad", "Mark a: not set" + pd},
		{"1,2g/./zzz", "The zzz command is unknown" + pd},
		{"1p|zzz", "The zzz command is unknown"},
		{"zzz|", "The zzz command is unknown"},
		{"zzz\x16|1p", "The zzz command is unknown"},
	} {
		e, _, _ := newTestEngine(t, "x one\ntwo\nx three\n")
		e.EnterEx()
		if _, err := e.ExBatchLine(c.cmd); err == nil || err.Error() != c.want {
			t.Errorf(":%q: %v, want %q", c.cmd, err, c.want)
		}
	}

	// A sourced file: even its last line (the file is still queued).
	e := sourceEngine(t, "a\nb\n", "1p\nzzz\n")
	if err := e.exExecute("so s.ex"); err == nil || err.Error() != "s.ex, 2: The zzz command is unknown\ns.ex, 2: "+pendingDiscardedMsg {
		t.Errorf(":so s.ex: %v", err)
	}

	// An ex @ buffer.
	e, _, _ = newTestEngine(t, "zzz\nb\n")
	mustEx(t, e, "1y a")
	if err := e.exExecute("@a"); err == nil || err.Error() != "The zzz command is unknown"+pd {
		t.Errorf(":@a: %v", err)
	}

	// In vi it is an M_BERR message: the bell, unless verbose is set.
	e, fe, _ := newTestEngine(t, "a\nb\n")
	e.Resize(24, 80)
	b := fe.bells
	drive(e, ":zzz|1p\r")
	if e.scr.msg != "The zzz command is unknown." || fe.bells != b+1 {
		t.Errorf("vi :zzz|1p: %q, %d bells", e.scr.msg, fe.bells-b)
	}
	drive(e, ":set verbose\r:zzz|1p\r")
	if want := "The zzz command is unknown; " + pendingDiscardedMsg + "."; e.scr.msg != want {
		t.Errorf("verbose :zzz|1p: %q, want %q", e.scr.msg, want)
	}
}

// D205: :! with no command is the command's usage; <CR> on an empty vi !
// prompt does nothing (nvi v_filter, TERM_CR).
func TestBangEmptyCommand(t *testing.T) {
	e, fe, _ := newTestEngine(t, "a\nb\n")
	for _, cmd := range []string{"!", "2!"} {
		if err := e.exExecute(cmd); err == nil || err.Error() != "Usage: [line [,line]] ! command" {
			t.Errorf(":%s: %v", cmd, err)
		}
	}
	if err := e.exExecute("0!echo"); err == nil || err.Error() != "The ! command doesn't permit an address of 0" {
		t.Errorf(":0!echo: %v", err)
	}
	b := fe.bells
	drive(e, "!!\r")
	wantMsg(t, e, fe, "!!<CR>", "", b)
	if got := bufText(e); got != "a\nb" {
		t.Errorf("buffer %q", got)
	}
}

// D112: a write filter always waits after the utility, even with no output
// (nvi ex_write SC_EX_WAIT_YES); :w ! with no command is :write's usage.
func TestWriteFilterWaits(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	e.Resize(24, 80)
	drive(e, ":w !true\r")
	if lines, _, prompt := page(e); len(lines) != 0 || prompt != promptLastPage {
		t.Fatalf(":w !true: lines %q prompt %q", lines, prompt)
	}
	if err := e.exExecute("w !"); err == nil || err.Error() != "Usage: "+writeUsage {
		t.Errorf(":w !: %v", err)
	}
}

// D135: :recover needs one file; :resize 0 is refused by the parser; a
// resize that cannot be done only rings the bell unless verbose is set (nvi
// vs_resize M_BERR); :version is in nvi's form.
func TestRecoverResizeVersionMessages(t *testing.T) {
	e, fe, _ := newTestEngine(t, "a\n")
	for _, cmd := range []string{"recover", "recover a b"} {
		if err := e.exExecute(cmd); err == nil || err.Error() != "Usage: recover[!] file" {
			t.Errorf(":%s: %v", cmd, err)
		}
	}
	e.Resize(24, 80)
	for _, cmd := range []string{"resize 0", "resize +0"} {
		if err := e.exExecute(cmd); err == nil || err.Error() != "Count may not be zero" {
			t.Errorf(":%s: %v", cmd, err)
		}
	}
	b := fe.bells
	drive(e, ":resize +99\r")
	if e.scr.msg != "" || fe.bells != b+1 {
		t.Errorf(":resize +99: %q, %d bells", e.scr.msg, fe.bells-b)
	}
	drive(e, ":set verbose\r:resize +99\r")
	if e.scr.msg != "The screen cannot grow." {
		t.Errorf("verbose :resize +99: %q", e.scr.msg)
	}
	drive(e, ":resize -99\r")
	if e.scr.msg != "The screen can only shrink to 1 rows." {
		t.Errorf("verbose :resize -99: %q", e.scr.msg)
	}
	// govi does not come from the CSRG at Berkeley, so :version does not
	// carry nvi's attribution.
	if v := VersionString(); !strings.HasPrefix(v, "Version govi-") ||
		strings.Contains(v, "CSRG") || strings.Contains(v, "Berkeley") {
		t.Errorf("version %q", v)
	}
}

// D134: :exusage and :viusage use nvi's tables and layout: right-aligned
// names, a capital letter for the new-screen form, the first command
// starting with the argument, and "no current meaning" for [ and ].
func TestExusageViusageNvi(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	out := func(cmd string) string {
		t.Helper()
		e.scr.pendingOutput = nil
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf(":%s: %v", cmd, err)
		}
		return strings.Join(e.scr.pendingOutput, "\n")
	}
	list := strings.Split(out("exusage"), "\n")
	// :gc, :gd, :gi and :gr are there only with the gopls option.
	if len(list) != len(exUsageTable)-4 || list[0] != "          ^D: scroll lines" ||
		list[20] != "     [Ee]dit: begin editing another file" {
		t.Errorf("exusage list: %d lines, %q ... %q", len(list), list[0], list[20])
	}
	for cmd, want := range map[string]string{
		"exusage se":     "Command: set options (use \":set all\" to see all options)\n  Usage: se[t] [option[=[value]]...] [nooption ...] [option? ...] [all]",
		"exusage s":      "Command: substitute on lines matching an RE\n  Usage: [line [,line]] s [[/;]RE[/;]repl[/;] [cgr] [count] [#lp]]",
		"exusage Next":   "Command: edit (and optionally specify) the next file\n  Usage: [Nn][ext][!] [+cmd] [file ...]",
		"exusage Visual": "The Visual command is unknown",
		"exusage script": "Command: run a shell in a screen\n  Usage: sc[ript][!] [file]",
		"exusage zzz":    "The zzz command is unknown",
		"viusage a":      "  Key: a append after cursor\nUsage: [count]a",
		"viusage Z":      "  Key: ZZ save file and exit\nUsage: ZZ",
		"viusage \x1c":   "  Key: ^\\ switch to ex mode\nUsage: ^\\",
		"viusage [":      "The [ key has no current meaning",
		"viusage q":      "The q key has no current meaning",
		"viusage ~":      "  Key: ~ reverse case\nUsage: [count]~",
	} {
		if got := out(cmd); got != want {
			t.Errorf(":%s = %q, want %q", cmd, got, want)
		}
	}
	vis := out("exusage visual")
	if strings.Count(vis, "Command: ") != 2 {
		t.Errorf("exusage visual shows both forms: %q", vis)
	}
	mustEx(t, e, "set tildeop")
	if got := out("viusage ~"); got != "  Key: ~ change case to motion\nUsage: [count]~[count]motion" {
		t.Errorf("viusage ~ with tildeop: %q", got)
	}
	vl := strings.Split(out("viusage"), "\n")
	if len(vl) != 101 || vl[0] != "^A search forward for cursor word" || vl[len(vl)-1] != " ~ change case to motion" {
		t.Errorf("viusage list: %d lines, %q ... %q", len(vl), vl[0], vl[len(vl)-1])
	}
	for _, cmd := range []string{"exusage set unset", "viusage ab"} {
		if err := e.exExecute(cmd); err == nil || !strings.HasPrefix(err.Error(), "Usage: [") {
			t.Errorf(":%s: %v", cmd, err)
		}
	}
}
