package engine

import "testing"

// D476: undo and redo of a counted insert report the lines nvi's log counts.
// txt_resolve db_sets only the first line of the input and appends the rest
// (vi/v_txt.c), and o/O has already appended the opened line (vi/v_itxt.c io).
// common/log.c counts a change for the db_set and a delete or add for every
// appended line. The messages below are what nvi prints (report defaults to
// 5; report=0 shows the counts).
func TestUndoReportCountedInsertD476(t *testing.T) {
	const fx = "alpha beta gamma\none two three\n"
	r0 := ":set report=0\r"
	cases := []struct{ keys, msg string }{
		{"w3ox\x1bu", ""},
		{"w3ox\x1buu", ""},
		{"w3ox\ry\x1bu", "1 line changed; 6 lines deleted"},
		{"w3ox\ry\x1buu", "6 lines added; 1 line changed"},
		{"w3Ox\x1bu", ""},
		{"w3Ox\ry\x1bu", "1 line changed; 6 lines deleted"},
		{"3Aa\rb\x1bu", ""},
		{"3Aa\rb\x1buu", ""},
		{"3ia\rb\x1bu", ""},
		{"3ia\rb\x1buu", ""},
		{"6o\x1bu", "1 line changed; 6 lines deleted"},
		{"6o\x1buu", "6 lines added; 1 line changed"},
		{"3o\x1bu", ""},
		{r0 + "w3ox\x1bu", "1 line changed; 3 lines deleted"},
		{r0 + "w3ox\x1buu", "3 lines added; 1 line changed"},
		{r0 + "w3ox\ry\x1bu", "1 line changed; 6 lines deleted"},
		{r0 + "w3ox\ry\x1buu", "6 lines added; 1 line changed"},
		{r0 + "w3Ox\x1bu", "1 line changed; 3 lines deleted"},
		{r0 + "3Aa\rb\x1bu", "1 line changed; 3 lines deleted"},
		{r0 + "3Aa\rb\x1buu", "3 lines added; 1 line changed"},
		{r0 + "3ia\rb\x1bu", "1 line changed; 3 lines deleted"},
		{r0 + "3ia\rb\x1buu", "3 lines added; 1 line changed"},
		{r0 + "6o\x1bu", "1 line changed; 6 lines deleted"},
		{r0 + "6o\x1buu", "6 lines added; 1 line changed"},
		{r0 + "2o\x1bu", "1 line changed; 2 lines deleted"},
		{r0 + "3o\x1bu", "1 line changed; 3 lines deleted"},
		{r0 + "o\x1bu", "1 line changed; 1 line deleted"},
		{r0 + "o\x1buu", "1 line added; 1 line changed"},
		{r0 + "A\rx\x1bu", "1 line changed; 1 line deleted"},
		{r0 + "i\rx\x1bu", "1 line changed; 1 line deleted"},
		{r0 + "cc\x1bu", "1 line added; 1 line changed; 1 line deleted"},
		{r0 + "S\x1bu", "1 line added; 1 line changed; 1 line deleted"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, fx)
		e.Resize(24, 80)
		driveTerm(e, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%q: msg %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
}

// An empty file has no line for io to append. txt_resolve db_sets line 1
// and appends the repetitions, so undo changes that line and deletes the rest.
func TestUndoReportEmptyFileOpenD476(t *testing.T) {
	e, _, _ := newTestEngine(t, "")
	e.Resize(24, 80)
	driveTerm(e, ":set report=0\r3o\x1bu")
	const want = "1 line changed; 2 lines deleted"
	if e.scr.msg != want {
		t.Fatalf("msg %q, want %q", e.scr.msg, want)
	}
}
