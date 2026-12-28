package engine

import (
	"strings"
	"testing"
)

// cclLines returns the colon history buffer's lines as strings.
func cclLines(e *Engine) []string {
	if e.colonHist.store == nil {
		return nil
	}
	var out []string
	for i := int64(1); i <= e.colonHist.store.Lines(); i++ {
		r, _ := e.colonHist.store.Get(i)
		out = append(out, string(r))
	}
	return out
}

func setCedit(e *Engine, s string) { e.scr.opts.s["cedit"] = s }

func TestCeditLogsColonCommands(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	setCedit(e, "\x1b")

	typeColon(e, "set nu")
	typeColon(e, "set nonu")

	got := cclLines(e)
	want := []string{":set nu", ":set nonu"}
	if len(got) != len(want) {
		t.Fatalf("history = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("history[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestCeditLogSkipsConsecutiveDuplicates(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")

	typeColon(e, "set nu")
	typeColon(e, "set nu")
	if got := cclLines(e); len(got) != 1 || got[0] != ":set nu" {
		t.Fatalf("history = %q, want one :set nu", got)
	}

	// A non-consecutive repeat is logged again (nvi only compares against
	// the last line).
	typeColon(e, "set nonu")
	typeColon(e, "set nu")
	if got := cclLines(e); len(got) != 3 {
		t.Fatalf("history = %q, want 3 entries", got)
	}
}

func TestCeditNoLogWhenUnset(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	typeColon(e, "set nu")
	if e.colonHist.store != nil {
		t.Fatalf("history created with cedit unset: %q", cclLines(e))
	}
}

func TestCeditLogsFailingCommand(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	typeColon(e, "bogus")
	if got := cclLines(e); len(got) != 1 || got[0] != ":bogus" {
		t.Fatalf("history = %q, want [:bogus]", got)
	}
}

func TestCeditLogsBareColon(t *testing.T) {
	// nvi's v_ecl_log appends the TEXT buffer whole; a bare ":<CR>" has just
	// the prompt at lb[0], so a lone ":" is logged.
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	typeColon(e, "")
	if got := cclLines(e); len(got) != 1 || got[0] != ":" {
		t.Fatalf("history = %q, want [:]", got)
	}
}

func TestCeditGlobalBodyNotLogged(t *testing.T) {
	// Only the :g command itself goes through the vi colon prompt; its body
	// commands run via exExecute directly (as in nvi, where they bypass
	// v_ex's prompt loop).
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	setCedit(e, "\x1b")
	typeColon(e, "g/o/s/o/O/")
	got := cclLines(e)
	if len(got) != 1 || got[0] != ":g/o/s/o/O/" {
		t.Fatalf("history = %q, want just the :g line", got)
	}
}

// findComedit returns the displayed comedit screen, or nil.
func findComedit(e *Engine) *screen {
	for _, sc := range e.screens {
		if sc.comedit {
			return sc
		}
	}
	return nil
}

// openCedit types ":" then the ESC trigger.
func openCedit(e *Engine) {
	e.Input(KeyEvent{Rune: ':'})
	e.Input(KeyEvent{Key: KeyEscape})
}

func TestCeditTriggerOpensWindow(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	setCedit(e, "\x1b")
	typeColon(e, "set nu")
	typeColon(e, "set nonu")

	openCedit(e)
	if len(e.screens) != 2 {
		t.Fatalf("screens = %d, want 2", len(e.screens))
	}
	w := findComedit(e)
	if w == nil {
		t.Fatal("no comedit screen")
	}
	if e.scr != w {
		t.Fatal("comedit window should be focused")
	}
	if w.store != e.colonHist.store || w.log != e.colonHist.log {
		t.Fatal("window must attach the shared history buffer")
	}
	// Always below the parent (nvi vs_split ccl=1 never splits up).
	parent := w.ccl.parent
	if parent == nil || w.roff <= parent.roff {
		t.Fatalf("window roff %d not below parent %+v", w.roff, parent)
	}
	// Cursor on the last history line.
	if w.cursor.Line != 2 || w.cursor.Col != 0 {
		t.Fatalf("cursor = %+v, want line 2 col 0", w.cursor)
	}
	if got := string(w.lineRunes(2)); got != ":set nonu" {
		t.Fatalf("last line = %q", got)
	}
}

func TestCeditWindowAlwaysBelowAndCapped(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\nfour\nfive\nsix\nseven\n")
	e.Resize(40, 80)
	setCedit(e, "\x1b")
	drive(e, "G") // cursor in the bottom half: a normal split would go on top
	openCedit(e)
	w := findComedit(e)
	if w == nil {
		t.Fatal("no comedit window")
	}
	if w.roff <= w.ccl.parent.roff {
		t.Fatal("ccl window must open below")
	}
	// nvi caps the ccl window at 6 display rows -> 5 text rows.
	if w.rows != 5 {
		t.Fatalf("window rows = %d, want 5", w.rows)
	}
}

func TestCeditPartialTextLoggedNotExecuted(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	e.Input(KeyEvent{Rune: ':'})
	for _, r := range "xyzzy" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyEscape})
	if len(e.screens) != 2 {
		t.Fatalf("screens = %d, want 2 (window open)", len(e.screens))
	}
	got := cclLines(e)
	if len(got) != 1 || got[0] != ":xyzzy" {
		t.Fatalf("history = %q, want [:xyzzy]", got)
	}
	// xyzzy was never executed: no error message on the parent (it carries
	// the transient split status instead).
	if parent := e.scr.ccl.parent; parent.msgKind == MsgError {
		t.Fatalf("partial text was executed: %q", parent.msg)
	}
}

func TestCeditCRExecutesInParent(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	typeColon(e, "set nu")
	parent := e.scr
	openCedit(e)
	e.Input(KeyEvent{Key: KeyEnter})
	if len(e.screens) != 1 {
		t.Fatalf("screens = %d, want 1 (window closed)", len(e.screens))
	}
	if e.scr != parent {
		t.Fatal("parent screen must be focused after <CR>")
	}
	if !e.scr.opts.Bool("number") {
		t.Fatal(":set nu from the history did not run in the parent")
	}
}

func TestCeditEditThenExecPersists(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	typeColon(e, "set nu")
	openCedit(e)
	// Replace the line with :set nonu, then execute it.
	drive(e, "cc")
	for _, r := range ":set nonu" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyEscape})
	e.Input(KeyEvent{Key: KeyEnter})
	if len(e.screens) != 1 {
		t.Fatal("window should have closed")
	}
	if e.scr.opts.Bool("number") {
		t.Fatal("edited command :set nonu did not run")
	}
	// The edit persists in the shared history across close/reopen.
	openCedit(e)
	if got := string(e.scr.lineRunes(1)); got != ":set nonu" {
		t.Fatalf("history line = %q, want the edited text", got)
	}
}

func TestCeditEmptyBufferAndEmptyLineMessages(t *testing.T) {
	// Both failures are M_BERR (nvi v_emsg VIM_EMPTY, v_ecl_exec). Without
	// verbose only the bell rings and the window stays open; verbose shows
	// the text and does not ring.
	e, fe, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	openCedit(e) // no history yet
	b := fe.bells
	e.Input(KeyEvent{Key: KeyEnter})
	if len(e.screens) != 2 {
		t.Fatal("window must stay open on the empty-buffer error")
	}
	if e.scr.msg != "" || fe.bells != b+1 {
		t.Fatalf("no verbose: msg %q bells %d, want a bell and no message", e.scr.msg, fe.bells-b)
	}
	// Add an empty line and try to execute it.
	drive(e, "o")
	e.Input(KeyEvent{Key: KeyEscape})
	b = fe.bells
	e.Input(KeyEvent{Key: KeyEnter})
	if len(e.screens) != 2 {
		t.Fatal("window must stay open on the empty-line error")
	}
	if e.scr.msg != "" || fe.bells != b+1 {
		t.Fatalf("empty line, no verbose: msg %q bells %d", e.scr.msg, fe.bells-b)
	}

	e, fe, _ = newTestEngine(t, "one\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	setCedit(e, "\x1b")
	openCedit(e)
	b = fe.bells
	e.Input(KeyEvent{Key: KeyEnter})
	if len(e.screens) != 2 {
		t.Fatal("window must stay open on the empty-buffer error")
	}
	if msg, k := e.scr.msg, e.scr.msgKind; k != MsgError || msg != "The file is empty" || fe.bells != b {
		t.Fatalf("verbose empty buffer: msg %q/%v bells %d", msg, k, fe.bells-b)
	}
	drive(e, "o")
	e.Input(KeyEvent{Key: KeyEscape})
	b = fe.bells
	e.Input(KeyEvent{Key: KeyEnter})
	if len(e.screens) != 2 {
		t.Fatal("window must stay open on the empty-line error")
	}
	if msg, k := e.scr.msg, e.scr.msgKind; k != MsgError || msg != "No ex command to execute" || fe.bells != b {
		t.Fatalf("verbose empty line: msg %q/%v bells %d", msg, k, fe.bells-b)
	}
}

func TestCeditCtrlWRefused(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	typeColon(e, "set nu")
	openCedit(e)
	e.Input(KeyEvent{Rune: 'w', Mods: ModCtrl})
	if e.scr != findComedit(e) {
		t.Fatal("^W must not leave the comedit window")
	}
	want := "Enter <CR> to execute a command, :q to exit"
	if msg, k := e.scr.msg, e.scr.msgKind; k != MsgError || msg != want {
		t.Fatalf("msg = %q/%v, want %q", msg, k, want)
	}
}

func TestCeditQuitSilentDespiteEdits(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	typeColon(e, "set nu")
	parent := e.scr
	openCedit(e)
	drive(e, "x") // dirty the history buffer
	typeColon(e, "q")
	if len(e.screens) != 1 || e.scr != parent {
		t.Fatal(":q must close the window and focus the parent")
	}
	if e.scr.msgKind == MsgError {
		t.Fatalf(":q raised %q; comedit quits silently", e.scr.msg)
	}
	if e.ShouldQuit() {
		t.Fatal(":q in the window must not exit the editor")
	}
}

func TestCeditInWindowColonCommandsNotLogged(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	typeColon(e, "set nu")
	openCedit(e)
	typeColon(e, "set list") // runs on the window screen; must not be logged
	typeColon(e, "q")
	got := cclLines(e)
	if len(got) != 1 || got[0] != ":set nu" {
		t.Fatalf("history = %q, want just [:set nu]", got)
	}
}

func TestCeditLiteralNextInsertsTrigger(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\x1b")
	e.Input(KeyEvent{Rune: ':'})
	e.Input(KeyEvent{Rune: 'v', Mods: ModCtrl})
	e.Input(KeyEvent{Key: KeyEscape})
	if len(e.screens) != 1 {
		t.Fatal("^V-quoted trigger must insert, not open the window")
	}
	if e.scr.mode != ModeExColon || len(e.scr.colon) != 1 || e.scr.colon[0] != 0x1b {
		t.Fatalf("colon = %q, want a literal ESC", string(e.scr.colon))
	}
}

func TestCeditEscapeCancelsWhenUnset(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	e.Input(KeyEvent{Rune: ':'})
	e.Input(KeyEvent{Key: KeyEscape})
	if len(e.screens) != 1 || e.scr.mode != ModeCommand {
		t.Fatal("ESC with cedit unset must just cancel the colon line")
	}
}

func TestCeditTabSharedWithFilec(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	setCedit(e, "\t") // filec defaults to tab too
	typeColon(e, "set nu")

	// Tab on an empty colon line: cedit wins, the window opens.
	e.Input(KeyEvent{Rune: ':'})
	e.Input(KeyEvent{Key: KeyTab})
	if len(e.screens) != 2 || findComedit(e) == nil {
		t.Fatal("tab on an empty colon line must open the history window")
	}
	typeColon(e, "q")

	// Tab after text: file completion wins, no window.
	e.Input(KeyEvent{Rune: ':'})
	for _, r := range "e nosuchprefix" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyTab})
	if len(e.screens) != 1 {
		t.Fatal("tab after text must fall through to file completion")
	}
	if e.scr.mode != ModeExColon {
		t.Fatal("still on the colon line after completion attempt")
	}
	e.Input(KeyEvent{Key: KeyEscape})
}

func TestCeditSearchNotInColonHistory(t *testing.T) {
	// The / and ? prompts have a history of their own (D601).
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	setCedit(e, "\x1b")
	e.Input(KeyEvent{Rune: '/'})
	for _, r := range "two" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyEnter})
	if e.colonHist.store != nil {
		t.Fatalf("search logged to colon history: %q", cclLines(e))
	}
}

// D155: the cedit window's status line names the window, not a file (nvi
// shows the name of its temporary history file).
func TestCeditWindowStatusName(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	e.Resize(24, 80)
	setCedit(e, "\x1b")
	typeColon(e, "set nu")
	openCedit(e)
	w := findComedit(e)
	if w == nil {
		t.Fatal("no comedit screen")
	}
	if got, want := w.msg, "[Command edit window]: unmodified: line 1"; got != want {
		t.Errorf("split status = %q, want %q", got, want)
	}
	if got := e.fileStatus(); !strings.HasPrefix(got, "[Command edit window]: ") {
		t.Errorf("^G status = %q", got)
	}
}

// searchEngine edits text with cedit set to ^E.
func searchEngine(t *testing.T, text string) *Engine {
	t.Helper()
	e := optionEngine(t, writeTemp(t, t.TempDir(), "f", text))
	e.Resize(24, 80)
	setCedit(e, "\x05")
	return e
}

// cedit at the / and ? prompts (D601): <CR> in the window runs the line as if
// it had been typed at the prompt.
func TestCeditSearch(t *testing.T) {
	const text = "foo one\nbar two\nfoo three\nbar four\n"
	for _, tt := range []struct {
		name, keys string
		want       Pos
		text       string // "" = unchanged
	}{
		{"last search again", "/bar\r/\x05\r", Pos{Line: 4, Col: 0}, ""},
		{"older search", "/bar\r/foo\r1G/\x05k\r", Pos{Line: 2, Col: 0}, ""},
		{"backward", "/bar\r?foo\r4G/\x05\r", Pos{Line: 3, Col: 0}, ""},
		{"at the ? prompt", "/bar\r1G?\x05\r", Pos{Line: 2, Col: 0}, ""},
		{"typed text moves in", "/thr\x05Aee\x1b\r", Pos{Line: 3, Col: 4}, ""},
		{"prompt character gone", "/bar\r1G/\x05x\r", Pos{Line: 2, Col: 0}, ""},
		{"prompt character gone, ?", "/bar\r1G?\x05x\r", Pos{Line: 4, Col: 0}, ""},
		{"offset", "/foo/+1\r1G/\x05\r", Pos{Line: 4, Col: 0}, ""},
		{"trailing blank", "/r \r1G/\x05\r", Pos{Line: 2, Col: 2}, ""},
		{"closed", "/bar\r1G/\x05:q\r", Pos{Line: 1, Col: 0}, ""},
		{"n afterwards", "/bar\r1G/\x05\rn", Pos{Line: 4, Col: 0}, ""},
		{"escape still runs", "/bar\x1b", Pos{Line: 2, Col: 0}, ""},
		{"d", "/three\r1Gd/\x05\r", Pos{Line: 1, Col: 0}, "three\nbar four\n"},
		{"c", "/two\r1Gc/\x05\rX \x1b", Pos{Line: 1, Col: 1}, "X two\nfoo three\nbar four\n"},
		{"d closed", "/three\r1Gd/\x05:q\r", Pos{Line: 1, Col: 0}, ""},
		{"d closed, then a search", "/three\r1Gd/\x05:q\r/two\r", Pos{Line: 2, Col: 4}, ""},
	} {
		e := searchEngine(t, text)
		drive(e, tt.keys)
		if len(e.screens) != 1 {
			t.Errorf("%s: %d screens", tt.name, len(e.screens))
			continue
		}
		want := tt.text
		if want == "" {
			want = text
		}
		if got := bufText(e) + "\n"; got != want {
			t.Errorf("%s: text %q, want %q", tt.name, got, want)
		}
		if e.scr.cursor != tt.want {
			t.Errorf("%s: cursor %v, want %v (message %q)", tt.name, e.scr.cursor, tt.want, e.scr.msg)
		}
	}
}

// '.' repeats an operator whose search came from the window.
func TestCeditSearchDot(t *testing.T) {
	e := searchEngine(t, "a, b, c, d\n")
	drive(e, "/,\r0d/\x05\r..")
	if got := bufText(e); got != ", d" {
		t.Errorf("text %q, want %q", got, ", d")
	}
}

func TestCeditSearchHistory(t *testing.T) {
	e := searchEngine(t, "foo\nbar\n")
	drive(e, "/bar\r/bar\r/\r?foo\r/none\r:set nu\r")
	if got := strings.Join(e.searchHist.lines(), " "); got != "/bar ?foo /none" {
		t.Errorf("search history %q", got)
	}
	if got := strings.Join(e.colonHist.lines(), " "); got != ":set nu" {
		t.Errorf("colon history %q", got)
	}
	drive(e, "/\x05")
	w := e.scr
	if !w.comedit || w.store != e.searchHist.store || w.cursor != (Pos{Line: 3}) {
		t.Fatalf("not in the search window: %v", w.cursor)
	}
	if want := "[Search edit window]: "; !strings.HasPrefix(w.msg, want) || !strings.HasPrefix(e.fileStatus(), want) {
		t.Errorf("status %q, ^G %q", w.msg, e.fileStatus())
	}
	drive(e, "\x17")
	if want := "Enter <CR> to run a search, :q to exit"; !strings.HasPrefix(e.scr.msg, want) || e.scr != w {
		t.Errorf("^W: %q", e.scr.msg)
	}
	// A search of the history is not added to it.
	drive(e, "1G/foo\r")
	if e.scr != w || w.cursor != (Pos{Line: 2, Col: 1}) || len(e.searchHist.lines()) != 3 {
		t.Errorf("search in the window: %v, history %q", w.cursor, e.searchHist.lines())
	}
	drive(e, ":q\r")

	// The windows nest: a search in the command window, picked from its own.
	drive(e, ":\x05/nu\x05\r")
	if w = e.scr; len(e.screens) != 2 || w.ccl.prompt != ':' || w.cursor != (Pos{Line: 1, Col: 5}) {
		t.Fatalf("nested: %d screens, cursor %v, message %q", len(e.screens), w.cursor, w.msg)
	}
	drive(e, "\r")
	if len(e.screens) != 1 || !e.scr.opts.Bool("number") {
		t.Errorf("command window after the nested one: %d screens", len(e.screens))
	}

	// Nothing is kept with cedit unset.
	e = searchEngine(t, "foo\nbar\n")
	setCedit(e, "")
	drive(e, "/bar\r")
	if got := e.searchHist.lines(); got != nil {
		t.Errorf("history without cedit: %q", got)
	}
}

// With cedit set to <escape>, <escape> goes on running a search; with a tab,
// a tab after some text is text, as at the ':' prompt.
func TestCeditSearchTrigger(t *testing.T) {
	e := searchEngine(t, "foo\nb\tr\n")
	setCedit(e, "\x1b")
	drive(e, "/b\x1b")
	if len(e.screens) != 1 || e.scr.cursor.Line != 2 {
		t.Errorf("escape: %d screens, cursor %v", len(e.screens), e.scr.cursor)
	}
	e = searchEngine(t, "foo\nb\tr\n")
	setCedit(e, "\t")
	drive(e, "/b\tr\r")
	if len(e.screens) != 1 || e.scr.cursor.Line != 2 {
		t.Errorf("tab in a pattern: %d screens, cursor %v", len(e.screens), e.scr.cursor)
	}
	drive(e, "/\t")
	if len(e.screens) != 2 {
		t.Error("tab at an empty search prompt did not open the window")
	}
}

// The cursor of an incremental search goes back when the window opens.
func TestCeditSearchIncremental(t *testing.T) {
	e := searchEngine(t, "foo\nbar\n")
	ex(t, e, "set searchincr")
	drive(e, "/ba\x05:q\r")
	if e.scr.cursor != (Pos{Line: 1}) || e.scr.isrch != nil {
		t.Errorf("cursor %v", e.scr.cursor)
	}
	drive(e, "/ba\x05\r")
	if e.scr.cursor != (Pos{Line: 2}) {
		t.Errorf("run: cursor %v", e.scr.cursor)
	}
}

func TestCeditSearchAcrossGui(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f", "foo\nbar\n")
	e := optionEngine(t, path)
	setCedit(e, "\x05")
	drive(e, "/bar\r?foo\r")
	got := guiHandOver(t, e, path)
	if h := strings.Join(got.searchHist.lines(), " "); h != "/bar ?foo" {
		t.Errorf("history %q", h)
	}
}
