package engine

import "testing"

// driveCtl is drive with control characters sent as control keys (\b is ^H,
// \x15 is ^U, \x17 is ^W, and so on) and \x7f as the Backspace key.
func driveCtl(e *Engine, keys string) {
	for _, r := range keys {
		switch {
		case r == '\x1b':
			e.Input(KeyEvent{Key: KeyEscape})
		case r == '\r':
			e.Input(KeyEvent{Key: KeyEnter})
		case r == '\x7f':
			e.Input(KeyEvent{Key: KeyBackspace})
		case r >= 1 && r <= 26:
			e.Input(KeyEvent{Rune: 'a' + r - 1, Mods: ModCtrl})
		default:
			e.Input(KeyEvent{Rune: r})
		}
	}
}

// insmapF is the insmap fixture F of NVI_OPERATIONS_DIVERGENCES.md.
const insmapF = "alpha beta gamma\n\tindented line\n  two spaces\nlast\n"

type eraseCase struct {
	keys  string
	want  string
	line  int64
	col   int
	bells int
}

func runEraseCases(t *testing.T, cases []eraseCase) {
	t.Helper()
	for _, c := range cases {
		e, fe, _ := newTestEngine(t, insmapF)
		driveCtl(e, c.keys)
		got := bufText(e)
		cur := e.scr.cursor
		if got != c.want || cur.Line != c.line || cur.Col != c.col || fe.bells != c.bells {
			t.Errorf("keys %q:\n got %q cursor (%d,%d) bells %d\nwant %q cursor (%d,%d) bells %d",
				c.keys, got, cur.Line, cur.Col, fe.bells, c.want, c.line, c.col, c.bells)
		}
	}
}

// TestInsertEraseStopsAtInsertStart: <BS>/^H never erase text that was there
// before the insert began, and at column 0 of a line the insert did not open
// they do not join lines; they ring the bell (nvi v_txt.c K_VERASE, D042).
// The expected results are nvi's.
func TestInsertEraseStopsAtInsertStart(t *testing.T) {
	runEraseCases(t, []eraseCase{
		{"A\b\bx\x1b", "alpha beta gammax\n\tindented line\n  two spaces\nlast", 1, 16, 2},
		{"wiX\b\b\by\x1b", "alpha ybeta gamma\n\tindented line\n  two spaces\nlast", 1, 6, 2},
		{"jix\b\b\by\x1b", "alpha beta gamma\ny\tindented line\n  two spaces\nlast", 2, 0, 2},
		{"ox\b\b\by\x1b", "alpha beta gamma\ny\n\tindented line\n  two spaces\nlast", 2, 0, 2},
		{"o\bx\x1b", "alpha beta gamma\nx\n\tindented line\n  two spaces\nlast", 2, 0, 1},
		{"Ax\x7f\x7f\x7f\x7fy\x1b", "alpha beta gammay\n\tindented line\n  two spaces\nlast", 1, 16, 3},
		{"jI\b\bx\x1b", "alpha beta gamma\n\txindented line\n  two spaces\nlast", 2, 1, 2},
		{"wcwX\b\b\by\x1b", "alpha y gamma\n\tindented line\n  two spaces\nlast", 1, 6, 2},
		// The erase keys can take back the autoindent of an o or cc line.
		{":set ai\rjo\b\bx\x1b", "alpha beta gamma\n\tindented line\nx\n  two spaces\nlast", 3, 0, 1},
		{":set ai\rjcc\b\bx\x1b", "alpha beta gamma\nx\n  two spaces\nlast", 2, 0, 1},
		{":set ai\rjS\x15\x15x\x1b", "alpha beta gamma\nx\n  two spaces\nlast", 2, 0, 1},
		// A '.' replay does not ring the bell (nvi TXT_REPLAY).
		{"A\b\bq\x1bj.", "alpha beta gammaq\n\tindented lineq\n  two spaces\nlast", 2, 14, 2},
		// Backing up over a typed <CR> lands where it was typed, and erases on
		// from there down to the insert start.
		{"wi\rX\b\b\by\x1b", "alpha ybeta gamma\n\tindented line\n  two spaces\nlast", 1, 6, 1},
		{"jAfoo\rbar\b\b\b\b\b\b\b\bz\x1b", "alpha beta gamma\n\tindented linez\n  two spaces\nlast", 2, 14, 1},
	})
}

// TestInsertEraseAcrossTypedLines: ^W and ^U at column 0 of a line this
// insert opened back up onto the previous line and go on erasing the text
// inserted there, never past the insert start (nvi K_VWERASE / K_VKILL with
// txt_backup, D047). With autoindent the first ^U stops at the indent.
func TestInsertEraseAcrossTypedLines(t *testing.T) {
	runEraseCases(t, []eraseCase{
		{"Afoo\rbar\x17\x17\x17\x1b", "alpha beta gamma\n\tindented line\n  two spaces\nlast", 1, 15, 1},
		{"Afoo\r\x17x\x1b", "alpha beta gammax\n\tindented line\n  two spaces\nlast", 1, 16, 0},
		{"Afoo\r\x15x\x1b", "alpha beta gammax\n\tindented line\n  two spaces\nlast", 1, 16, 0},
		{"Afoo\r\x15\x15x\x1b", "alpha beta gammax\n\tindented line\n  two spaces\nlast", 1, 16, 1},
		{"A one two\rthree four\x17\x17\x17\x17x\x1b", "alpha beta gamma x\n\tindented line\n  two spaces\nlast", 1, 17, 0},
		{"wiab\rcd\r\x15\x15\x15\x15x\x1b", "alpha xbeta gamma\n\tindented line\n  two spaces\nlast", 1, 6, 2},
		{":set ai\rjA\rfoo\x17\x17\x17x\x1b", "alpha beta gamma\n\tindented linex\n  two spaces\nlast", 2, 14, 1},
		{":set ai\rjA\rfoo\x15x\x1b", "alpha beta gamma\n\tindented line\n\tx\n  two spaces\nlast", 3, 1, 0},
		{":set ai\rjA\rfoo\x15\x15x\x1b", "alpha beta gamma\n\tindented line\nx\n  two spaces\nlast", 3, 0, 0},
		{":set ai\rjA\rfoo\x15\x15\x15x\x1b", "alpha beta gamma\n\tindented linex\n  two spaces\nlast", 2, 14, 1},
		// '.' repeats the erasing.
		{"Afoo\rbar\x15\x15x\x1bjj.", "alpha beta gammax\n\tindented line\n  two spacesx\nlast", 3, 12, 0},
	})
}

// TestReplaceEraseRestores: in R mode ^W, ^U and <BS> put back the characters
// they erase over, and <BS> at column 0 of a line the R typed rejoins it
// (nvi txt_Rresolve and txt_backup, D048).
func TestReplaceEraseRestores(t *testing.T) {
	runEraseCases(t, []eraseCase{
		{"Rab cd\x17\x1b", "ab ha beta gamma\n\tindented line\n  two spaces\nlast", 1, 2, 0},
		{"Rab cd\x15\x1b", insmapF[:len(insmapF)-1], 1, 0, 0},
		{"Rfoo\x15\x1b", insmapF[:len(insmapF)-1], 1, 0, 0},
		{"wRfoo\x15x\x1b", "alpha xeta gamma\n\tindented line\n  two spaces\nlast", 1, 6, 0},
		{"Rxy\r\b\bz\x1b", "xzpha beta gamma\n\tindented line\n  two spaces\nlast", 1, 1, 0},
		{"Rxy\r\bz\x1b", "xyzha beta gamma\n\tindented line\n  two spaces\nlast", 1, 2, 0},
		{"Rxy\r\x17z\x1b", "zlpha beta gamma\n\tindented line\n  two spaces\nlast", 1, 0, 0},
		{"Rxy\rzw\x15\x15q\x1b", "qlpha beta gamma\n\tindented line\n  two spaces\nlast", 1, 0, 0},
		{"Rab\rcd\ref\x15\x15\x15\x15\x15z\x1b", "zlpha beta gamma\n\tindented line\n  two spaces\nlast", 1, 0, 2},
		// Past the original end of line the typed text is deleted, not restored.
		{"jjjRabcdefg\x15\x1b", insmapF[:len(insmapF)-1], 4, 0, 0},
		{"jjjRabcdefg\x17x\x1b", "alpha beta gamma\n\tindented line\n  two spaces\nxast", 4, 0, 0},
		{"$Rxyz\rw\x15\x15q\x1b", "alpha beta gammq\n\tindented line\n  two spaces\nlast", 1, 15, 0},
		{":set ai\rjRab\rcd\b\b\b\bz\x1b", "alpha beta gamma\nazndented line\n  two spaces\nlast", 2, 1, 0},
		{"wRfoo\x15x\x1bj0.", "alpha xeta gamma\nxindented line\n  two spaces\nlast", 2, 0, 0},
	})
}

// TestInsertEraseAfterArrow: an arrow key re-anchors the insert (govi keeps
// the insert going, D223), so the erase keys stop at the new position and do
// not back up over a line break typed before the move.
func TestInsertEraseAfterArrow(t *testing.T) {
	e, fe, _ := newTestEngine(t, insmapF)
	driveCtl(e, "Afoo\rba")
	e.Input(KeyEvent{Key: KeyLeft})
	driveCtl(e, "\x15\b\x17x\x1b")
	want := "alpha beta gammafoo\nbxa\n\tindented line\n  two spaces\nlast"
	if got := bufText(e); got != want || fe.bells != 3 {
		t.Errorf("got %q bells %d, want %q bells 3", got, fe.bells, want)
	}
	e, fe, _ = newTestEngine(t, insmapF)
	driveCtl(e, "Afoo\r")
	e.Input(KeyEvent{Key: KeyUp})
	e.Input(KeyEvent{Key: KeyDown})
	driveCtl(e, "\b\x1b")
	want = "alpha beta gammafoo\n\n\tindented line\n  two spaces\nlast"
	if got := bufText(e); got != want || fe.bells != 1 {
		t.Errorf("got %q bells %d, want %q bells 1", got, fe.bells, want)
	}
}

// TestInsertEraseVerbose: with verbose set, an erase with nothing to erase
// shows nvi's message instead of the bell.
func TestInsertEraseVerbose(t *testing.T) {
	for _, c := range []struct{ keys, msg string }{
		{":set verbose\rA\b", "No more characters to erase"},
		{":set verbose\ro\b", "Already at the beginning of the insert"},
	} {
		e, fe, _ := newTestEngine(t, insmapF)
		driveCtl(e, c.keys)
		if e.scr.msg != c.msg || fe.bells != 0 {
			t.Errorf("keys %q: msg %q bells %d, want %q and no bell", c.keys, e.scr.msg, fe.bells, c.msg)
		}
	}
}

// TestInsertEraseUndo: erasing back over typed line breaks leaves one undo
// step that restores the original text.
func TestInsertEraseUndo(t *testing.T) {
	e, _, _ := newTestEngine(t, insmapF)
	driveCtl(e, "Rxy\rab\ref\x15\x15\x15\x15z\x1bu")
	if got, want := bufText(e), insmapF[:len(insmapF)-1]; got != want {
		t.Errorf("after undo got %q, want %q", got, want)
	}
}
