package engine

import "testing"

// undoCursorCase runs keys on initial and checks the 1-based line and 0-based
// rune column of the cursor.
type undoCursorCase struct {
	initial, keys string
	line          int64
	col           int
}

func checkUndoCursor(t *testing.T, cases []undoCursorCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := e.scr.cursor; got.Line != c.line || got.Col != c.col {
			t.Errorf("keys %q: cursor %d,%d, want %d,%d (buffer %q)",
				c.keys, got.Line, got.Col, c.line, c.col, bufText(e))
		}
	}
}

// D009: u of an A append returns to the last character of the restored line
// (nvi v_iA moves there and re-logs the cursor, LOG_CORRECT), and u of a
// linewise c (cc, S, cj) to the first line's column 0, or its first nonblank
// with autoindent (nvi v_change).
func TestUndoCursorAfterAppendAndLinewiseChange(t *testing.T) {
	ab := "abc def\nxyz uvw\n"
	f := "alpha beta gamma\n\tindented line\n  two spaces\nlast\n"
	g := "start \n\tindented line\n  two spaces\nlast\n"
	ind := "  abc def\n    xyz uvw\nlast\n"
	checkUndoCursor(t, []undoCursorCase{
		{ab, "Aabc\x1bu", 1, 6},
		{ab, "w3Aab\x1bu", 1, 6},
		{f, "Aq\x1bu", 1, 15},
		{f, "Aq r\x1bu", 1, 15},
		{g, "jAq\rr\x1bu", 2, 13},
		{g, ":set ai\rjA\rx\ry\x1bu", 2, 13},
		{"\nx\n", "Aabc\x1bu", 1, 0},
		{ab, "wSX\x1bu", 1, 0},
		{ab, "wccX\x1bu", 1, 0},
		{ab, "jwckX\x1bu", 1, 0},
		{ind, ":set ai\rjwSX\x1bu", 2, 4},
		{ind, ":set ai\rjwckX\x1bu", 1, 2},
		// Unchanged: u of i, a and C returns to where the insert began.
		{ab, "wiX\x1bu", 1, 4},
		{ab, "wCX\x1bu", 1, 4},
		// Redo still lands where the change ended.
		{ab, "wAabc\x1buu", 1, 9},
		// Run from inside a map, with more of the map still to come, A and
		// S do not re-log the cursor (nvi LOG_CORRECT checks
		// MAPPED_KEYS_WAITING); as the map's last key they do.
		{ab, ":map X Aabc\rwX\x1bu", 1, 4},
		{ab, ":map X SQ\rwX\x1bu", 1, 4},
		{ab, ":map X A\rwXabc\x1bu", 1, 6},
		{ab, ":map X S\rwXQ\x1bu", 1, 0},
	})
}

// D031: an undo moves the marks back with the lines it reinserts or deletes
// (nvi undo goes through db_insert/db_delete, whose mark_insdel moves them),
// and puts back a mark whose line the undone change deleted (common/log.c
// LOG_MARK), unless the user has set that mark again since.
func TestUndoMovesAndRestoresMarks(t *testing.T) {
	six := "alpha beta\ngamma delta\nthree\nfour\nfive\nsix\n"
	checkUndoCursor(t, []undoCursorCase{
		{six, "jjmakddu'a", 3, 0},
		{six, "jjma1Gddu'a", 3, 0},
		{six, "jjma:1,2d\ru'a", 3, 0},
		{six, "jjmakOnew\x1bu'a", 3, 0},
		// The marked line itself deleted and undone.
		{six, "jjmaddu1G'a", 3, 0},
		{six, "jjllmaddu1G`a", 3, 2},
		{six, "jjllma:3,4d\ru1G`a", 3, 2},
		{six, "jjllmadduuu1G`a", 3, 2},
		// Set again by the user after the delete: the undo only moves it.
		{six, "jjllmaddjmaku1G`a", 5, 0},
		// A redo deletes it again: `a fails and the cursor stays.
		{six, "jjllmadduu1G`a", 1, 0},
		// Deleted by an earlier change that is not undone: still gone.
		{six, "jjllmaddkddu1G`a", 1, 0},
	})
}

// D031 with the undo history carried through a session snapshot (:gui): the
// logged mark survives the round trip.
func TestUndoMarkSurvivesSnapshot(t *testing.T) {
	e, _, _ := newTestEngine(t, "alpha\nbeta\nthree\nfour\n")
	drive(e, "jjllmadd")
	e.scr.log.Restore(e.scr.log.Snapshot())
	drive(e, "u1G`a")
	if got := e.scr.cursor; got.Line != 3 || got.Col != 2 {
		t.Fatalf("cursor %d,%d, want 3,2", got.Line, got.Col)
	}
}

// D031 across two screens on one file: the marks belong to the file, so an
// undo in either screen moves them back.
func TestUndoMovesMarksSharedScreens(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\nfour\nfive\n")
	e.Resize(23, 80)
	drive(e, "4Gma")
	typeColon(e, "Edit")
	drive(e, "1G2ddu")
	ctrlW(e) // back to the first screen
	drive(e, "1G'a")
	if got := e.scr.cursor.Line; got != 4 {
		t.Fatalf("'a on line %d, want 4 (buffer %q)", got, bufText(e))
	}
}

// D266: '.' repeats an undo only as the very next command after u (nvi
// vi/vi.c v_cmd: u_ccnt == ccnt). Any command in between, or a :undo, which
// does not set u_ccnt, makes '.' repeat the last change.
func TestDotAfterUndoAndAnotherCommand(t *testing.T) {
	two := "abc def\nghi jkl\n"
	dotCases(t, []struct{ initial, keys, want string }{
		{two, "xuj.", "abc def\nhi jkl"},
		{two, "xu0.", "bc def\nghi jkl"},
		{two, "xu:undo\r.", "c def\nghi jkl"},
		{two, "xx:undo\r.", "c def\nghi jkl"},
		{two, "xxu:undo\r.", " def\nghi jkl"},
		// Unchanged: '.' right after u (or after a '.' that repeated it)
		// goes on undoing; a count or <Esc> does not end that.
		{two, "xxu.", "abc def\nghi jkl"},
		{two, "xxxu..", "abc def\nghi jkl"},
		{two, "xxxu3.", "bc def\nghi jkl"},
		{two, "xxu\x1b.", "abc def\nghi jkl"},
		{two, "xxuu.", "c def\nghi jkl"},
		{two, "xxU.", "bc def\nghi jkl"},
	})
}

// D267: a buffer given to '.' replaces the dot command's buffer and is kept
// for later dots (nvi vi/vi.c v_cmd: dp->buffer = vp->buffer). A dot command
// typed without a buffer keeps using none (nvi copies the saved command,
// flags and all, over the typed one).
func TestDotBufferReplacesBuffer(t *testing.T) {
	line := "alpha beta gamma delta\n"
	dotCases(t, []struct{ initial, keys, want string }{
		{line, "\"adw\"b.\"bP", "beta gamma delta"},
		{line, "\"adw\"b..\"bP", "gamma delta"},
		{line, "\"adw\"b.\"aP", "alpha gamma delta"},
		{line, "2\"adw\"b.\"bP", "gamma delta"},
		{line, "\"adw\"b3.\"bP", "beta gamma delta"},
		{line, "\"ayw\"bP\"c.\"cP", "alpha alpha beta gamma delta"},
		{line, "dw\"b.\"bP", "gamma delta"},
		{line, "x\"b.\"bP", "pha beta gamma delta"},
		// A repeated numbered put still advances, from the new buffer.
		{"a\nb\nc\nd\ne\n", "dddddd\"1p\"2.", "d\nc\na\ne"},
	})
}
