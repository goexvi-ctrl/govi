package engine

import (
	"strings"
	"testing"
)

// tagBigFixture is D393's fixture: big.txt holds "line 1" .. "line 30",
// f6.txt six lines, f.txt mentions big15; the tags file is sorted. It
// returns an engine with no file loaded yet (as at startup); the 11-row
// screen size is still to come.
func tagBigFixture(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "big.txt", numberedText(30))
	writeTemp(t, dir, "f6.txt", "a1\na2\na3\na4\na5\na6\n")
	writeTemp(t, dir, "f.txt", "start big15 here\nbar\n")
	writeTemp(t, dir, "tags", "bar\tf6.txt\t4\nbig03\tbig.txt\t3\nbig15\tbig.txt\t15\n"+
		"big25\tbig.txt\t25\nbig30\tbig.txt\t30\nbigpat\tbig.txt\t/^line 27$/\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	return e
}

func wantTop(t *testing.T, e *Engine, what string, top, line int64) {
	t.Helper()
	if e.scr.top != top || e.scr.cursor.Line != line {
		t.Errorf("%s: top %d, line %d; want top %d, line %d", what, e.scr.top, e.scr.cursor.Line, top, line)
	}
}

// TestStartupTagCentersLine is D393: vi -t puts the tag line in the middle
// of the first screen (nvi ex_tag_first sets SC_SCR_CENTER), and line 1
// stays at the top when the tag line is near the start of the file.
func TestStartupTagCentersLine(t *testing.T) {
	for _, c := range []struct {
		tag       string
		top, line int64
	}{
		{"big15", 10, 15}, {"big25", 20, 25}, {"big30", 25, 30},
		{"bigpat", 22, 27}, {"big03", 1, 3}, {"bar", 1, 4},
	} {
		e := tagBigFixture(t)
		ok, err := e.StartupTag(c.tag, nil)
		if !ok || err != nil {
			t.Fatalf("-t %s: %v %v", c.tag, ok, err)
		}
		e.Resize(11, 60)
		wantTop(t, e, "-t "+c.tag, c.top, c.line)
	}
}

// TestStartupTagThenCmd is the -c part of D393: nvi only queues the -c
// command when the tag's file is read (file_cinit), so it runs after the
// tag search, on the tag line, not on the last line; ex mode also starts on
// the tag line.
func TestStartupTagThenCmd(t *testing.T) {
	e := tagBigFixture(t)
	if ok, err := e.StartupTag("big15", nil); !ok || err != nil {
		t.Fatalf("-t big15: %v %v", ok, err)
	}
	if !e.RunStartupCmd("set nu", false) {
		t.Fatal("-c 'set nu' failed")
	}
	e.Resize(11, 60)
	wantTop(t, e, "-t big15 -c 'set nu'", 10, 15)

	e = tagBigFixture(t)
	e.StartupTag("big15", nil)
	e.RunStartupCmd("s/line/LINE/", false)
	if got := string(e.scr.lineRunes(15)); got != "LINE 15" {
		t.Errorf("-t big15 -c s/line/LINE/: line 15 is %q, want the tag line changed", got)
	}

	e = tagBigFixture(t)
	e.StartupTag("big15", nil)
	e.RunStartupCmd("5", false)
	e.Resize(11, 60)
	wantTop(t, e, "-t big15 -c 5", 1, 5)

	e = tagBigFixture(t)
	e.StartupTag("big15", nil)
	e.EnterEx()
	if e.scr.cursor.Line != 15 {
		t.Errorf("ex -t big15: line %d, want 15", e.scr.cursor.Line)
	}
}

// TestTagIntoOtherFileCenters is the in-session part of D393: :tag and ^]
// into another file center the tag line (ex_tag_nswitch), and a pop back
// to another file centers the line it returns to (tag_pop FR_CURSORSET,
// file_cinit SC_SCR_CENTER).
func TestTagIntoOtherFileCenters(t *testing.T) {
	open := func() *Engine {
		e := tagBigFixture(t)
		if err := e.OpenArgs([]string{"f.txt"}); err != nil {
			t.Fatal(err)
		}
		e.Resize(11, 60)
		return e
	}
	e := open()
	typeColon(e, "tag big15")
	wantTop(t, e, ":tag big15", 10, 15)

	e = open()
	typeColon(e, "tag bar")
	wantTop(t, e, ":tag bar", 1, 4)

	e = open()
	drive(e, "w")
	ctrlKey(e, ']')
	wantTop(t, e, "^] on big15", 10, 15)

	e = open()
	typeColon(e, "tag big25")
	typeColon(e, "tag bar")
	ctrlKey(e, 't')
	if e.scr.name != "big.txt" {
		t.Fatalf("^T: in %s, want big.txt", e.scr.name)
	}
	wantTop(t, e, "^T back to big.txt", 20, 25)
}

// tagAddrFixture is D396's fixture, with more address forms: a search that
// is followed by more text (";/g5/"), the bare delimiter "$", an empty
// pattern "//", other delimiters, and an escaped delimiter.
func tagAddrFixture(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "g.txt", "g1\ng2 func2\ng3 funcx\ng4 fun\ng5\na/b\n")
	writeTemp(t, dir, "tags", "dol\tg.txt\t$\nempty\tg.txt\t//\nesc\tg.txt\t/^a\\/b$/\n"+
		"fun\tg.txt\t/^g4 fun$/;/g5/\nfune\tg.txt\t?g3?\nfunf\tg.txt\t:g2:\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"g.txt"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(11, 60)
	mustEx(t, e, "set tags=tags")
	return e
}

// TestTagAddressForms is D396: nvi's ctag_search reads a search address
// with f_search's SEARCH_PARSE, so the first character is the delimiter,
// whatever it is, the text after the closing delimiter is ignored, and an
// address that is only a delimiter or an empty pattern searches for the
// last search pattern.
func TestTagAddressForms(t *testing.T) {
	e := tagAddrFixture(t)
	for _, c := range []struct {
		tag  string
		line int64
	}{{"fun", 4}, {"fune", 3}, {"funf", 2}, {"esc", 6}} {
		drive(e, "1G")
		mustEx(t, e, "tag "+c.tag)
		if e.scr.cursor.Line != c.line || e.scr.msgKind == MsgError {
			t.Errorf(":tag %s: line %d, message %q; want line %d, no error", c.tag, e.scr.cursor.Line, e.scr.msg, c.line)
		}
	}

	// "$" and "//" with no previous search pattern: two messages.
	for _, tag := range []string{"dol", "empty"} {
		e = tagAddrFixture(t)
		drive(e, "j")
		mustEx(t, e, "tag "+tag)
		var msgs []string
		for _, q := range e.msgQueue {
			msgs = append(msgs, q.text)
		}
		msgs = append(msgs, e.scr.msg)
		want := "No previous search pattern; " + tag + ": search pattern not found"
		if got := strings.Join(msgs, "; "); got != want || e.scr.cursor.Line != 2 {
			t.Errorf(":tag %s: messages %q, line %d; want %q, line 2", tag, got, e.scr.cursor.Line, want)
		}
	}

	// With a previous search pattern they search for it from line 1.
	for _, tag := range []string{"dol", "empty"} {
		e = tagAddrFixture(t)
		drive(e, "/g5\r1G")
		mustEx(t, e, "tag "+tag)
		if e.scr.cursor.Line != 5 || e.scr.msgKind == MsgError {
			t.Errorf(":tag %s after /g5: line %d, message %q; want line 5", tag, e.scr.cursor.Line, e.scr.msg)
		}
	}
}

func TestTagParsePattern(t *testing.T) {
	for _, c := range []struct {
		addr, pat string
		prev      bool
	}{
		{"/abc/", "abc", false},
		{"/abc", "abc", false},
		{"/^g4 fun$/;/g5/", "^g4 fun$", false},
		{`/^void foo(int a)$/;"	f`, "^void foo(int a)$", false},
		{`/a\/b/`, "a/b", false},
		{`/a\.b/`, `a\.b`, false},
		{`?a\?b?`, "a?b", false},
		{":g2:", "g2", false},
		{"$", "", true},
		{"//", "", true},
		{"??", "", true},
	} {
		pat, prev := tagParsePattern(c.addr)
		if pat != c.pat || prev != c.prev {
			t.Errorf("tagParsePattern(%q) = %q, %v; want %q, %v", c.addr, pat, prev, c.pat, c.prev)
		}
	}
}

// tagNFixture is D397's fixture: foo's pattern only matches through nvi's
// cheap fallback (the address cut at its last '(').
func tagNFixture(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "f.txt", "alpha\nvoid foo(int a, int b)\nx = a*b;\ncost $5 (net)\ntail\n")
	writeTemp(t, dir, "v.txt", "a\nv1\nx\nv2\ny\nv3\n")
	writeTemp(t, dir, "tags", "bad\tf.txt\t/^nomatch$/\nfoo\tf.txt\t/^void foo(int a)$/\nvv\tv.txt\t/^v/\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"f.txt"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(11, 60)
	mustEx(t, e, "set tags=tags")
	return e
}

// TestTagSetsSearchPattern is D397: a tag search becomes the last search
// pattern -- the fallback's pattern when that is what matched -- so n and N
// repeat it; a found tag sets the direction only when no search has; and a
// tag search that fails as the first search leaves no direction, so n says
// "No previous search pattern" (nvi v_search NOTSET).
func TestTagSetsSearchPattern(t *testing.T) {
	e := tagNFixture(t)
	mustEx(t, e, "tag foo")
	if e.scr.cursor.Line != 2 || e.scr.lastPattern != "^void foo" {
		t.Fatalf(":tag foo: line %d, pattern %q; want 2, ^void foo", e.scr.cursor.Line, e.scr.lastPattern)
	}
	for _, c := range []struct{ keys, msg string }{
		{"n", "Search wrapped"}, {"N", "Search wrapped"}, {"1Gn", ""},
	} {
		drive(e, c.keys)
		if e.scr.cursor.Line != 2 || e.scr.msg != c.msg {
			t.Errorf("%s after :tag foo: line %d, message %q; want line 2, %q", c.keys, e.scr.cursor.Line, e.scr.msg, c.msg)
		}
	}

	e = tagNFixture(t)
	drive(e, "/zzz\r")
	mustEx(t, e, "tag foo")
	drive(e, "1Gn")
	if e.scr.cursor.Line != 2 {
		t.Errorf("/zzz, :tag foo, 1Gn: line %d, want 2", e.scr.cursor.Line)
	}

	// A backward search keeps its direction across a tag jump.
	e = tagNFixture(t)
	mustEx(t, e, "e v.txt")
	drive(e, "G?a\r")
	mustEx(t, e, "tag vv")
	drive(e, "n")
	if e.scr.cursor.Line != 6 {
		t.Errorf("?a, :tag vv, n: line %d, want 6 (backward)", e.scr.cursor.Line)
	}
	e = tagNFixture(t)
	mustEx(t, e, "e v.txt")
	mustEx(t, e, "tag vv")
	drive(e, "n")
	if e.scr.cursor.Line != 4 {
		t.Errorf(":tag vv, n: line %d, want 4 (forward)", e.scr.cursor.Line)
	}

	// A failed first tag search saves its pattern but no direction.
	e = tagNFixture(t)
	mustEx(t, e, "tag bad")
	if e.scr.lastPattern != "^nomatch$" {
		t.Errorf(":tag bad: pattern %q, want ^nomatch$", e.scr.lastPattern)
	}
	for _, k := range []string{"n", "N"} {
		drive(e, k)
		if e.scr.msg != "No previous search pattern" {
			t.Errorf(":tag bad, %s: message %q, want No previous search pattern", k, e.scr.msg)
		}
	}
	mustEx(t, e, "tag foo")
	drive(e, "n")
	if e.scr.msg != "Search wrapped" {
		t.Errorf(":tag bad, :tag foo, n: message %q, want Search wrapped", e.scr.msg)
	}
	e = tagNFixture(t)
	mustEx(t, e, "tag bad")
	drive(e, "/\rn")
	if e.scr.msg != "Pattern not found" {
		t.Errorf(":tag bad, /, n: message %q, want Pattern not found", e.scr.msg)
	}
}

// TestTaPopReturnsToOrigin pins D395 (kept): after :Tag, :tagpop in the new
// screen returns to the line :Tag was typed on. nvi goes to line 1 there
// because tag_pop marks the wrong file's cursor as set.
func TestTaPopReturnsToOrigin(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "f.txt", "bar here\ntwo\nthree\n")
	writeTemp(t, dir, "g.txt", "g1\nfoo in g\ng3\ng4\ng5\n")
	writeTemp(t, dir, "tags", "bar\tf.txt\t/^bar here$/\nfoo\tg.txt\t/^foo in g$/\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"f.txt"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(11, 60)
	mustEx(t, e, "set tags=tags")
	typeColon(e, "ta foo")
	typeColon(e, "Ta bar")
	if e.scr.name != "f.txt" || len(e.screens) != 2 {
		t.Fatalf(":Ta bar: in %s with %d screens", e.scr.name, len(e.screens))
	}
	typeColon(e, "tagp")
	wantAt(t, e, ":tagp", "g.txt", 2, 0)
	if e.scr.top != 1 {
		t.Errorf(":tagp: top %d, want 1 (line 2 centered)", e.scr.top)
	}
}
