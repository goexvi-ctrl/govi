//go:build unix

package engine

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"govi/engine/mark"
)

// writeBigFile writes big.txt, "line 1" to "line 30", and a tags file whose
// tag big15 is its line 15, in the current directory.
func writeBigFile(t *testing.T) {
	t.Helper()
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	if err := os.WriteFile("big.txt", []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("tags", []byte("big15\tbig.txt\t15\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// D427: what the commands of a startup source write -- their output, their
// messages, the autoprint and the report of a change -- is startup output,
// which the host shows before the first screen with "Press Enter to
// continue", as nvi writes it on its ex screen (common/main.c SC_SCR_EX).
// An error message the command gives without failing has the source's place
// in front and is in inverse video. The status line of a file a command
// entered is not part of it, nor is a bare address printed (E_NOPRDEF).
func TestStartupOutputD427(t *testing.T) {
	for _, c := range []struct {
		exinit string
		want   []ExLine
	}{
		{"args", []ExLine{{"EXINIT, 1: No file list to display", true}}},
		{"args|zzz", []ExLine{
			{"EXINIT, 1: No file list to display", true},
			{"EXINIT, 1: The zzz command is unknown", true},
		}},
		{"display b", []ExLine{{"No cut buffers to display", false}}},
		{"mk! x.exrc", []ExLine{{"New exrc file: x.exrc", false}}},
		{"tagpr", []ExLine{{"The tags stack is empty", false}}},
		{"set ts?", []ExLine{{"tabstop=8", false}}},
		{"e g.txt\nd", []ExLine{{"gg1", false}}},
		{"e g.txt|d", []ExLine{{"gg1", false}}},
		{"e g.txt\n=", []ExLine{{"2", false}}},
		{"e g.txt\n1p", []ExLine{{"gg1", false}}},
		{"e g.txt\nw", []ExLine{{"g.txt: 2 lines, 8 characters", false}}},
		{"e g.txt\n1", nil},
		{"e g.txt", nil},
		{"e big.txt|1,10d", []ExLine{{"10 lines deleted", false}, {"line 11", false}}},
	} {
		t.Run(c.exinit, func(t *testing.T) {
			startupDir(t)
			writeBigFile(t)
			e := loadWith(t, c.exinit)
			t.Cleanup(func() { e.removeRecovery() })
			if got := e.TakeStartupLines(); !reflect.DeepEqual(got, c.want) {
				t.Errorf("startup output %+v, want %+v", got, c.want)
			}
			// A file a command entered keeps its status line for vi.
			if strings.HasPrefix(c.exinit, "e ") {
				name := strings.Fields(c.exinit)[1]
				name = strings.Split(name, "|")[0]
				if s := e.scr; e.statusMsg == "" || s.msg != e.statusMsg || !strings.HasPrefix(s.msg, name+": ") {
					t.Errorf("status %q, message %q", e.statusMsg, s.msg)
				}
			}
		})
	}
	// Output of many lines: the usage texts.
	for _, cmd := range []string{"help", "exu", "viu"} {
		startupDir(t)
		e := loadWith(t, cmd)
		if got := e.TakeStartupOutput(); len(got) < 5 {
			t.Errorf("%s: startup output %q", cmd, got)
		}
	}
	startupDir(t)
	e := loadWith(t, "help")
	if got := e.TakeStartupOutput(); got[0] != `To see the list of vi commands, enter ":viusage<CR>"` {
		t.Errorf("help: %q", got)
	}
}

// D357: a -c command that edits a file does not write the file's status line
// on the startup ex screen: nvi's file_init only sets SC_STATUS, and the
// first vi screen shows the line (cut to fit), so there is no "Press Enter".
// What the rest of the command writes is still startup output.
func TestStartupCmdFileStatusD357(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		want []string
	}{
		{"e g.txt", nil},
		{"e g.txt|p", []string{"gg2"}},
		{"e g.txt|zzz", []string{"-c option, 1: The zzz command is unknown"}},
	} {
		startupDir(t)
		e := newBareEngine(t)
		if err := e.Open("f.txt"); err != nil {
			t.Fatal(err)
		}
		e.RunStartupCmd(c.cmd, false)
		if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("-c %q: startup output %q, want %q", c.cmd, got, c.want)
		}
		if s := e.scr; s.name != "g.txt" || s.msg != e.statusMsg || s.msg != "g.txt: 2 lines, 8 characters" {
			t.Errorf("-c %q: in %s, message %q, status %q", c.cmd, s.name, s.msg, e.statusMsg)
		}
		e.Close()
	}
	// A command that enters no file leaves the first file's status line.
	startupDir(t)
	e := newBareEngine(t)
	t.Cleanup(func() { e.Close() })
	if err := e.Open("f.txt"); err != nil {
		t.Fatal(err)
	}
	e.RunStartupCmd("set ai", false)
	if s := e.scr; s.msg != "f.txt: 2 lines, 8 characters" || e.statusMsg != s.msg {
		t.Errorf("-c 'set ai': message %q, status %q", s.msg, e.statusMsg)
	}
}

// D360: a -c read filter writes ex's "!" on the startup ex screen, ahead of
// the utility's failure or the autoprinted line, also when the utility reads
// the terminal (nvi ex_read.c writes it in ex whatever happens next). It is
// written before the utility runs (D631).
func TestStartupReadFilterBangD360(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		want []string
	}{
		{"r !echo a; false", []string{"-c option, 1: echo a; false: exited with status 1"}},
		{"r !echo a", []string{"a"}},
	} {
		startupDir(t)
		fe := &termStub{}
		e := New(fe, Options{})
		if err := e.Open("f.txt"); err != nil {
			t.Fatal(err)
		}
		e.RunStartupCmd(c.cmd, false)
		if got := fe.tr.String(); got != "<startup>!\n<read></read>" {
			t.Errorf("-c %q: on the terminal %q", c.cmd, got)
		}
		if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("-c %q: startup output %q, want %q", c.cmd, got, c.want)
		}
		e.removeRecovery()
		e.Close()
	}
}

// D411: in vi, the -c command of a session whose -t tag was found runs as a
// colon command once vi starts, on the tag line: its output or error is on
// the status row, nothing is written before the first screen, and the
// file's status line is gone. The previous-context mark is where nvi's
// file_cinit put it, the last line.
func TestStartupColonAfterTagD411(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		msg  string
		kind MessageKind
		line string // line 15 afterward
	}{
		{"p", "line 15", MsgInfo, "line 15"},
		{"zzz", "-c option, 1: The zzz command is unknown.", MsgError, "line 15"},
		{"s/line/LINE/", "", MsgNone, "LINE 15"},
	} {
		startupDir(t)
		writeBigFile(t)
		e := newBareEngine(t)
		if ok, err := e.StartupTag("big15", nil); !ok || err != nil {
			t.Fatalf("-t big15: %v %v", ok, err)
		}
		e.QueueStartupColon(c.cmd)
		if out := e.TakeStartupOutput(); out != nil {
			t.Errorf("-c %q: startup output %q", c.cmd, out)
		}
		e.Resize(11, 60)
		var msg string
		var kind MessageKind
		e.WithView(func(v View) { msg, kind = v.Message() })
		if msg != c.msg || kind != c.kind {
			t.Errorf("-c %q: message %q (%v), want %q (%v)", c.cmd, msg, kind, c.msg, c.kind)
		}
		s := e.scr
		if s.cursor.Line != 15 || string(s.lineView(15)) != c.line {
			t.Errorf("-c %q: cursor line %d, line 15 %q", c.cmd, s.cursor.Line, string(s.lineView(15)))
		}
		if m, ok := s.marks.Get(mark.PrevContext); !ok || m.Line != 30 || m.Col != 0 {
			t.Errorf("-c %q: previous context %+v %v, want line 30", c.cmd, m, ok)
		}
		e.removeRecovery()
		e.Close()
	}
}

// D430: a -t tag that is not found, in vi with no -c command, is reported on
// the first screen ahead of the status line of the file edited instead.
func TestStartupTagNotFoundD430(t *testing.T) {
	startupDir(t)
	e := newBareEngine(t)
	t.Cleanup(func() { e.Close() })
	_, err := e.StartupTag("nosuch", []string{"f.txt"})
	if err == nil {
		t.Fatal("-t nosuch: found")
	}
	if err := e.OpenArgs([]string{"f.txt"}); err != nil {
		t.Fatal(err)
	}
	e.ShowStartupTagError(err.Error())
	e.Resize(11, 80)
	var msg string
	e.WithView(func(v View) { msg, _ = v.Message() })
	if want := "nosuch: tag not found; f.txt: 2 lines, 8 characters"; msg != want {
		t.Errorf("message %q, want %q", msg, want)
	}
}

// TestStartupTagFirstPromptD519: after a -t start, the first command's
// continue prompt is the plain one, "Press any key to continue: ", where ':'
// only dismisses it: the tag lookup's SC_FSWITCH stays set until vi's first
// command is done (ex/ex_tag.c ex_tag_nswitch, vi/vi.c), and vs_ex_resolve
// then waits with SCROLL_W. The next colon command, and one after any
// other first command, has the usual prompt (D519).
func TestStartupTagFirstPromptD519(t *testing.T) {
	for _, c := range []struct {
		keys, prompt string
	}{
		{":1,2p\r", promptContinue},
		{":1,2p|3p\r", promptContinue},
		{":1,2p\r\r:1,2p\r", promptLastPage},
		{"j:1,2p\r", promptLastPage},
		{"\x1b:1,2p\r", promptLastPage},
		{":set ruler\r:1,2p\r", promptLastPage},
	} {
		startupDir(t)
		writeBigFile(t)
		e := newBareEngine(t)
		if ok, err := e.StartupTag("big15", nil); !ok || err != nil {
			t.Fatalf("-t big15: %v %v", ok, err)
		}
		e.Resize(11, 60)
		drive(e, c.keys)
		if _, _, prompt := page(e); prompt != c.prompt {
			t.Errorf("%q: prompt %q, want %q", c.keys, prompt, c.prompt)
		}
		e.removeRecovery()
		e.Close()
	}
	// With no -t the first prompt is the usual one.
	startupDir(t)
	writeBigFile(t)
	e := newBareEngine(t)
	if err := e.Open("big.txt"); err != nil {
		t.Fatal(err)
	}
	e.Resize(11, 60)
	drive(e, ":1,2p\r")
	if _, _, prompt := page(e); prompt != promptLastPage {
		t.Errorf("no -t: prompt %q, want %q", prompt, promptLastPage)
	}
	e.removeRecovery()
	e.Close()
}

// TestStartupFilePromptD357: a -c command, EXINIT or an exrc file that enters
// a file leaves the first command's prompt the short one, as -t does (D519).
// A ':' that is given up counts as the first command.
func TestStartupFilePromptD357(t *testing.T) {
	for _, c := range []struct {
		cmd, exinit, keys, prompt string
	}{
		{"e g.txt", "", ":1,2p\r", promptContinue},
		{"n g.txt", "", ":1,2p\r", promptContinue},
		{"e", "", ":1,2p\r", promptContinue},
		{"e g.txt|zzz", "", ":1,2p\r", promptContinue},
		{"", "e g.txt", ":1,2p\r", promptContinue},
		{"2", "e g.txt", ":1,2p\r", promptContinue},
		{"e g.txt", "", ":1,2p\r\r:1,2p\r", promptLastPage},
		{"e g.txt", "", "j:1,2p\r", promptLastPage},
		{"e g.txt", "", ":\x1b:1,2p\r", promptLastPage},
		{"e g.txt", "", ":a\x7f\x7f:1,2p\r", promptLastPage},
		{"E g.txt", "", ":1,2p\r", promptLastPage},
		{"set nu", "", ":1,2p\r", promptLastPage},
	} {
		startupDir(t)
		e := newBareEngine(t)
		if c.exinit != "" {
			if err := e.runStartupScript("EXINIT", c.exinit); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.Open("f.txt"); err != nil {
			t.Fatal(err)
		}
		if c.cmd != "" {
			e.RunStartupCmd(c.cmd, false)
		}
		e.TakeStartupOutput()
		e.Resize(11, 60)
		drive(e, c.keys)
		if _, _, prompt := page(e); prompt != c.prompt {
			t.Errorf("-c %q EXINIT %q, %q: prompt %q, want %q", c.cmd, c.exinit, c.keys, prompt, c.prompt)
		}
		e.removeRecovery()
		e.Close()
	}
}
