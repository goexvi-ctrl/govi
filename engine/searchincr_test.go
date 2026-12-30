package engine

import "testing"

// D144: with searchincr, the cursor follows the pattern as it is typed and
// the view reports it (nvi txt_isrch). Positions are nvi's, from the goterm
// comparison.
func TestSearchIncr(t *testing.T) {
	const o = "alpha beta gamma\nbeta delta\ngamma alpha\n"
	cases := []struct {
		keys  string
		want  Pos
		shown bool // still on the prompt with the cursor on a match
	}{
		{"/del", Pos{2, 5}, true},
		{"/delx\x7f", Pos{2, 5}, true},
		{"/de\x7f\x7f", Pos{1, 0}, false},
		{"?bet", Pos{2, 0}, true},
		{"/gam\x1b", Pos{1, 11}, false},
		{"/gam\r", Pos{1, 11}, false},
		{"/delx\x7f\r", Pos{2, 5}, false},
		{"/zzz", Pos{1, 0}, false},
		{"/del/", Pos{1, 0}, false}, // the delimiter ends the incremental search
		{"/del/+1\r", Pos{3, 0}, false},
		{"/del\x03", Pos{1, 0}, false},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, o)
		drive(e, ":set searchincr\r"+c.keys)
		if e.scr.cursor != c.want || e.curView().SearchIncrCursor() != c.shown {
			t.Errorf("%q: cursor %+v shown %v, want %+v %v", c.keys, e.scr.cursor, e.curView().SearchIncrCursor(), c.want, c.shown)
		}
	}
	// Without searchincr nothing moves until <CR>.
	e, _, _ := newTestEngine(t, o)
	drive(e, "/del")
	if e.scr.cursor != (Pos{1, 0}) || e.curView().SearchIncrCursor() {
		t.Errorf("noincr /del: cursor %+v", e.scr.cursor)
	}
}

// D144: an incremental search used as a motion, and n after it.
func TestSearchIncrMotion(t *testing.T) {
	e, _, _ := newTestEngine(t, "alpha beta gamma\nbeta delta\ngamma alpha\n")
	drive(e, ":set searchincr\rd/del\r")
	if got := string(e.scr.lineView(1)); got != "delta" {
		t.Errorf("d/del: line 1 %q, want \"delta\"", got)
	}
	e, _, _ = newTestEngine(t, "alpha beta gamma\nbeta delta\ngamma alpha\n")
	drive(e, ":set searchincr\r/gam\rn")
	if e.scr.cursor != (Pos{3, 0}) {
		t.Errorf("/gam<CR>n: cursor %+v, want line 3", e.scr.cursor)
	}
}

// D622: / and ? set the column that j and k keep to the match's, or with a
// line offset to the first nonblank's, and end the one $ left (nvi V_RCM_SET).
func TestSearchKeepsColumn(t *testing.T) {
	const text = "one two three\nabcdefghijklmn\n  opqrstuvwxyz\n"
	for _, c := range []struct {
		keys string
		want Pos
	}{
		{"/two\rj", Pos{2, 4}},
		{"/two\x1bj", Pos{2, 4}},
		{"$/abc\rk", Pos{1, 0}},
		{"$?two\rj", Pos{2, 4}},
		{"$/def/+1\rk", Pos{2, 2}},
		{":set searchincr\r/two\rjj", Pos{3, 4}},
		{"2|/zzz\rj", Pos{2, 1}}, // a failed search leaves it
		{"$/zzz\rj", Pos{2, 12}},
		{"$/two/z.\rj", Pos{2, 0}}, // z. goes to the first nonblank
	} {
		e, _, _ := newTestEngine(t, text)
		drive(e, c.keys)
		if e.scr.cursor != c.want {
			t.Errorf("%q: cursor %+v, want %+v", c.keys, e.scr.cursor, c.want)
		}
	}
	// The z command of a search keeps the message of the search.
	e, _, _ := newTestEngine(t, text)
	drive(e, "$/one/z.\r")
	if e.scr.msg != searchWrappedMsg {
		t.Errorf("/one/z.: message %q, want %q", e.scr.msg, searchWrappedMsg)
	}
}
