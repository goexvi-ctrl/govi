package engine

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// nviCmdNames is nvi's ex command table (ex/ex_cmd.c), in its order.
var nviCmdNames = []string{"\x04", "!", "#", "&", "*", "<", "=", ">", "@",
	"append", "abbreviate", "args", "bg", "change", "cd", "chdir", "copy",
	"cscope", "delete", "display", "edit", "ex", "exusage", "file", "fg",
	"global", "help", "insert", "join", "k", "list", "move", "mark", "map",
	"mkexrc", "next", "number", "open", "print", "perl", "perldo", "preserve",
	"previous", "put", "quit", "read", "recover", "resize", "rewind", "s",
	"script", "set", "shell", "source", "stop", "suspend", "t", "tag",
	"tagnext", "tagpop", "tagprev", "tagtop", "tcl", "undo", "unabbreviate",
	"unmap", "v", "version", "visual", "viusage", "vsplit", "write", "wn",
	"wq", "xit", "yank", "z", "~"}

// nviNotInGovi are the nvi commands govi leaves out (D135).
var nviNotInGovi = []string{"open", "perl", "perldo", "script", "tcl"}

// TestExCommandLookupNvi (D334): a command name is the first command in
// nvi's table that starts with it (ex/ex.c ex_comm_search), for every prefix
// of every name: ":h" is help, ":b" bg, ":ch" change. Names that stand for
// a command govi does not have are unknown. govi's own longer spellings
// (":sub", ":vg", ":gui") are taken only where nvi finds nothing.
func TestExCommandLookupNvi(t *testing.T) {
	nviSearch := func(name string) string {
		for _, n := range nviCmdNames {
			if strings.HasPrefix(n, name) {
				return n
			}
		}
		return ""
	}
	govi := map[string]string{"s": "substitute", "v": "vglobal"}
	for _, full := range nviCmdNames {
		for i := 1; i <= len(full); i++ {
			name := full[:i]
			want := nviSearch(name)
			if g, ok := govi[want]; ok {
				want = g
			}
			if slices.Contains(nviNotInGovi, want) {
				want = ""
			}
			got := ""
			if d, err := findCmd(name); err == nil {
				got = d.full
			}
			if got != want {
				t.Errorf("findCmd(%q) = %q, want %q", name, got, want)
			}
		}
	}
	for name, want := range map[string]string{
		"h": "help", "b": "bg", "ch": "change", "c": "change", "chd": "chdir",
		"sub": "substitute", "substitute": "substitute", "vg": "vglobal",
		"gui": "gui", "gu": "", "gop": "gopls", "gopls": "gopls", "go": "",
		"gc": "gc", "gd": "gd", "gi": "gi", "gr": "gr", "gre": "", "tn": "tn", "tp": "tp", "tne": "", "vr": "vresize", "vresize": "vresize", "vs": "vsplit", "su": "suspend", "st": "stop",
	} {
		got := ""
		if d, err := findCmd(name); err == nil {
			got = d.full
		}
		if got != want {
			t.Errorf("findCmd(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestExDeleteFlagsAfterName (D334): flags may follow any prefix of
// "delete" at once, and then come before the buffer (nvi ex.c, the 'd'
// case, syntax "1bca1"). Checked against the nvi oracle in batch mode.
func TestExDeleteFlagsAfterName(t *testing.T) {
	for _, c := range []struct{ cmd, out, err, text, reg string }{
		{"2dl", "cc foo bar$", "", "aa foo\ncc foo bar\ndd baz\nee foo\nff qux", ""},
		{"2dp", "cc foo bar", "", "aa foo\ncc foo bar\ndd baz\nee foo\nff qux", ""},
		{"2deletep", "cc foo bar", "", "aa foo\ncc foo bar\ndd baz\nee foo\nff qux", ""},
		{"2dl#", "     2  cc foo bar$", "", "aa foo\ncc foo bar\ndd baz\nee foo\nff qux", ""},
		{"2dpa", "cc foo bar", "", "aa foo\ncc foo bar\ndd baz\nee foo\nff qux", "bb bar\n"},
		{"2dp 2", "dd baz", "", "aa foo\ndd baz\nee foo\nff qux", ""},
		{"2d#a", "     2  cc foo bar", "", "aa foo\ncc foo bar\ndd baz\nee foo\nff qux", "bb bar\n"},
		{"2dela", "", "The dela command is unknown", excmdFq[:len(excmdFq)-1], ""},
		{"2dx", "", "The dx command is unknown", excmdFq[:len(excmdFq)-1], ""},
	} {
		e, _, _ := newTestEngine(t, excmdFq)
		e.EnterEx()
		out, err := exBatch(e, c.cmd)
		if out != c.out || err != c.err || bufText(e) != c.text {
			t.Errorf("%q: out %q err %q text %q; want %q %q %q", c.cmd, out, err, bufText(e), c.out, c.err, c.text)
		}
		if c.reg != "" {
			r := e.scr.regs.Get('a')
			got := ""
			for _, l := range r.Lines {
				got += string(l.Unpack()) + "\n"
			}
			if got != c.reg {
				t.Errorf("%q: buffer a %q, want %q", c.cmd, got, c.reg)
			}
		}
	}
}

// TestFileStatusNewFile (D335): a file that did not exist is a "new file"
// in the next status line shown, and only that one (nvi FR_NEWFILE, cleared
// by msgq_status; a write does not clear it). The file-entry message in vi
// is such a line; a batch script shows none, so its first :f does. On a
// '|' line nvi builds the entry status line last, so ":e nofile|f" has :f
// say "new file" and the status line after it "unmodified".
func TestFileStatusNewFile(t *testing.T) {
	// Batch: the first :f says "new file", the second does not.
	e := barFixture(t)
	if _, err := exBatch(e, "e nofile"); err != "" {
		t.Fatal(err)
	}
	for i, want := range []string{"nofile: new file: empty file", "nofile: unmodified: empty file"} {
		if got := e.fileStatus(); got != want {
			t.Errorf("batch :f #%d: %q, want %q", i+1, got, want)
		}
	}
	// A write leaves it; a change does not hide it.
	e = barFixture(t)
	exBatch(e, "e nofile")
	exBatch(e, "a")
	exBatch(e, "x")
	exBatch(e, ".")
	exBatch(e, "w")
	if got, want := e.fileStatus(), "nofile: new file: line 1 of 1 [100%]"; got != want {
		t.Errorf("after a and w: %q, want %q", got, want)
	}
	// vi: the entry status line used it up.
	e = barFixture(t)
	drive(e, ":e nofile\r")
	if got, want := e.scr.msg, "nofile: new file: line 1"; got != want {
		t.Errorf(":e nofile: %q, want %q", got, want)
	}
	drive(e, "\x07")
	if got, want := e.scr.msg, "nofile: unmodified: empty file"; got != want {
		t.Errorf(":e nofile then ^G: %q, want %q", got, want)
	}
	// ":e nofile|f": the :f first, then the status line.
	e = barFixture(t)
	drive(e, ":e nofile|f\r")
	lines, _, _ := page(e)
	if want := []string{"nofile: new file: empty file.", "nofile: unmodified: line 1"}; !slices.Equal(lines, want) {
		t.Errorf(":e nofile|f: %q, want %q", lines, want)
	}
}

// TestEmptyFileInputMakesLine1 (D324): any text input in an empty file
// leaves line 1, empty when nothing was typed (nvi v_txt.c txt_resolve
// db_set); undo takes the text back but not the line, as nvi's log_line
// takes an empty line for line 1's old text (common/log.c). Checked against
// the nvi oracle (goterm, 129 cases).
func TestEmptyFileInputMakesLine1(t *testing.T) {
	check := func(keys string, lines int64) {
		t.Helper()
		e, fe, _ := newTestEngine(t, "")
		drive(e, keys)
		if n := e.scr.store.Lines(); n != lines || strings.Trim(bufText(e), "\n") != "" || fe.bells != 0 {
			t.Errorf("%q: %d lines %q, %d bells; want %d empty, no bell", keys, n, bufText(e), fe.bells, lines)
		}
		want := fmt.Sprintf(": modified: line %d of %d [100%%]", lines, lines)
		if got := e.fileStatus(); !strings.HasSuffix(got, want) {
			t.Errorf("%q: ^G %q, want %q", keys, got, want)
		}
	}
	for _, in := range []string{"i", "a", "A", "I", "R", "cc", "S", "s", "C", "c$", "3i"} {
		for _, tail := range []string{"\x1b", "\x1bu", "\x1buu", "\x1bU", "\x1b.", "x\x1bu"} {
			check(in+tail, 1)
		}
		e, _, path := newTestEngine(t, "")
		drive(e, in+"\x1b:w\r")
		if data, err := os.ReadFile(path); err != nil || string(data) != "\n" || !strings.HasSuffix(e.scr.msg, ": 1 lines, 1 characters.") {
			t.Errorf("%q then :w: wrote %q (%v), message %q; want \"\\n\", 1 lines, 1 characters", in, data, err, e.scr.msg)
		}
	}
	for _, in := range []string{"o", "O"} {
		for _, tail := range []string{"\x1b", "\x1bu", "\x1buu", "\x1bU", "x\x1bu"} {
			check(in+tail, 1)
		}
	}
	check("2o\x1bu", 1)
	check("2o\x1b", 2) // the count adds a line, as in nvi
	// A file with no lines is still "empty file".
	e, _, _ := newTestEngine(t, "")
	if got := e.fileStatus(); !strings.HasSuffix(got, ": unmodified: empty file") {
		t.Errorf("empty file ^G: %q", got)
	}
}

// TestFileSwitchKeepsOldText (D332): after ":e g.txt|zzz" the message area
// waits over the old file's text, which nvi repaints only once the messages
// are dismissed.
func TestFileSwitchKeepsOldText(t *testing.T) {
	e := barFixture(t)
	drive(e, ":e g.txt|zzz\r")
	v := view{e.scr}
	if got := string(v.Line(1).Text); got != "a1 a2" || v.LineCount() != 4 {
		t.Errorf("under the message area: line 1 %q of %d, want the old \"a1 a2\" of 4", got, v.LineCount())
	}
	drive(e, " ")
	v = view{e.scr}
	if got := string(v.Line(1).Text); got != "gline" || v.LineCount() != 1 {
		t.Errorf("after the key: line 1 %q of %d, want \"gline\" of 1", got, v.LineCount())
	}
	// Nothing waits: the new file is drawn at once.
	e = barFixture(t)
	drive(e, ":e g.txt\r")
	if got := string(view{e.scr}.Line(1).Text); got != "gline" {
		t.Errorf(":e g.txt: line 1 %q, want gline", got)
	}
}

// TestFileSwitchTopLine (D333): a file not edited before is drawn from the
// line the whole command line left the cursor on (nvi file_init
// SC_SCR_TOP, applied by vs_refresh); a file edited before is centered.
func TestFileSwitchTopLine(t *testing.T) {
	for _, c := range []struct {
		keys string
		top  int64
	}{
		{":e m.txt|%s/m/M/\r", 5},
		{":e m.txt|4\r", 4},
		{":e m.txt\r", 1},
		{":e +3 m.txt\r", 3},
		{":e m.txt\r:e #|2\r", 1}, // buf.txt was edited before: centered
	} {
		e := barFixture(t)
		e.Resize(8, 40)
		drive(e, c.keys)
		if e.scr.top != c.top {
			t.Errorf("%q: top %d, want %d", c.keys, e.scr.top, c.top)
		}
	}
}
