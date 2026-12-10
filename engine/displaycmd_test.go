package engine

import (
	"reflect"
	"strings"
	"testing"
)

// displayOut runs :display arg and returns the output lines it collected.
func displayOut(t *testing.T, e *Engine, arg string) []string {
	t.Helper()
	e.scr.pendingOutput = nil
	if err := e.RunEx("display " + arg); err != nil {
		t.Fatalf(":display %s: %v", arg, err)
	}
	out := e.scr.pendingOutput
	e.scr.pendingOutput = nil
	return out
}

// TestDisplayBuffersNvi is D119: :display buffers lists the named buffers,
// then the numbered ones, each newest created first (nvi's cutq), and last
// the default buffer, each under a "**********" header with its mode, the
// text with control characters as ^X (nvi ex_display.c bdisplay, db).
func TestDisplayBuffersNvi(t *testing.T) {
	const file = "one\ntwo\nthree\nfour\nfive\n"
	for _, c := range []struct {
		name, content, keys string
		want                []string
	}{
		{"mixed", file, `yyjdd"ayy`, []string{
			"********** a (line mode)", "three",
			"********** 1 (line mode)", "two",
			"********** default buffer (line mode)", "three",
		}},
		{"yy", file, "yy", []string{"********** default buffer (line mode)", "one"}},
		{"dd", file, "dd", []string{
			"********** 1 (line mode)", "one",
			"********** default buffer (line mode)", "one",
		}},
		{"3yy", file, "3yy", []string{"********** default buffer (line mode)", "one", "two", "three"}},
		{"yw", file, "yw", []string{"********** default buffer (character mode)", "one"}},
		{"x-into-b", file, `x"bx`, []string{
			"********** b (character mode)", "n",
			"********** default buffer (character mode)", "n",
		}},
		{"control", "a\tb\x01c\nnext\n", "yy", []string{"********** default buffer (line mode)", "a^Ib^Ac"}},
		// b is created first, so a comes first; "B appends to b, and
		// the default buffer holds only the text cut last.
		{"order", file, `"byy"ayy"Byyj"ayy`, []string{
			"********** a (line mode)", "two",
			"********** b (line mode)", "one", "one",
			"********** default buffer (line mode)", "two",
		}},
		// "3 is created before "1; the rotation renames it "4 in place.
		{"numbered-order", file, `"3yydd`, []string{
			"********** 1 (line mode)", "one",
			"********** 4 (line mode)", "one",
			"********** default buffer (line mode)", "one",
		}},
		{"control-name", file, "\"\x01yy", []string{
			"********** ^A (line mode)", "one",
			"********** default buffer (line mode)", "one",
		}},
		{"append-new", file, `"Qyyj"Qyw`, []string{
			"********** q (line mode)", "one", "two",
			"********** default buffer (character mode)", "two",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _, _ := newTestEngine(t, c.content)
			e.Resize(12, 60)
			keys(e, c.keys)
			if got := displayOut(t, e, "b"); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q\nwant %q", got, c.want)
			}
		})
	}

	// Ten deletes: buffers 1 to 9, the oldest cut gone.
	var content strings.Builder
	for i := 1; i <= 14; i++ {
		content.WriteString("l" + string(rune('a'+i)) + "\n")
	}
	e, _, _ := newTestEngine(t, content.String())
	keys(e, strings.Repeat("dd", 10))
	got := displayOut(t, e, "b")
	var want []string
	for i := 1; i <= 9; i++ {
		want = append(want, "********** "+string(rune('0'+i))+" (line mode)", "l"+string(rune('a'+11-i)))
	}
	want = append(want, "********** default buffer (line mode)", "lk")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ten deletes: got %q\nwant %q", got, want)
	}

	// Nothing cut: a message, and the abbreviations of the argument.
	e, _, _ = newTestEngine(t, file)
	for _, arg := range []string{"b", "bu", "buffers"} {
		if out := displayOut(t, e, arg); out != nil || e.scr.msg != "No cut buffers to display" {
			t.Errorf(":display %s: out %q msg %q", arg, out, e.scr.msg)
		}
	}
	for _, arg := range []string{"", "x", "B", "buffersx"} {
		if err := e.RunEx("display " + arg); err == nil || err.Error() != "Usage: display b[uffers] | c[onnections] | s[creens] | t[ags]" {
			t.Errorf(":display %s: %v", arg, err)
		}
	}
}

// TestDisplayBuffersVi is D119 on the screen: after a plain yy, the default
// buffer is listed in the overlay, not "No cut buffers to display".
func TestDisplayBuffersVi(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	e.Resize(12, 60)
	keys(e, "yy:di b\r")
	lines, divider, prompt := page(e)
	if !divider || !containsSeq(lines, []string{"********** default buffer (line mode)", "one"}) ||
		!strings.HasPrefix(prompt, "Press any key to continue") {
		t.Errorf("overlay %q divider %v prompt %q; msg %q", lines, divider, prompt, e.scr.msg)
	}
}

// containsSeq reports whether want appears as consecutive rows of got.
func containsSeq(got, want []string) bool {
	for i := 0; i+len(want) <= len(got); i++ {
		if reflect.DeepEqual(got[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

// TestDisplayTagsNvi is D125's :display tags: the tag queue newest first,
// every entry with a '*' after its current match's file, the starting
// location last, and the tag only where nvi has room for it (nvi
// ex_tag_display).
func TestDisplayTagsNvi(t *testing.T) {
	e := tagFixture(t)
	mustEx(t, e, "ta bar")
	mustEx(t, e, "ta baz")
	want := []string{
		" 1                             c.txt*    baz",
		" 2                             b.txt*    bar",
		" 3                          main.txt*",
	}
	if got := displayOut(t, e, "t"); !reflect.DeepEqual(got, want) {
		t.Errorf("two jumps: got %q\nwant %q", got, want)
	}
	mustEx(t, e, "tagp")
	if got, want := displayOut(t, e, "tags"), []string{
		" 1                             b.txt*    bar",
		" 2                          main.txt*",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("after a pop: got %q\nwant %q", got, want)
	}

	// Narrow screens: no tag below 55 columns, nothing at 34 or fewer.
	e.Resize(12, 54)
	if got := displayOut(t, e, "t"); !reflect.DeepEqual(got, []string{
		" 1                             b.txt*",
		" 2                          main.txt*",
	}) {
		t.Errorf("54 columns: %q", got)
	}
	e.Resize(12, 34)
	if got := displayOut(t, e, "t"); got != nil || e.scr.msg != "Display too small." || e.scr.msgKind != MsgError {
		t.Errorf("34 columns: out %q msg %q kind %v", got, e.scr.msg, e.scr.msgKind)
	}
}

// TestDisplayTagsGroups: every match of a tag group is listed, numbered on
// its first line only. A jump made while a match was current names it by the
// file that jump left from then on, as nvi's tagq_push repoints the TAG.
func TestDisplayTagsGroups(t *testing.T) {
	e := tagFixture(t)
	writeTemp(t, ".", "tags2", "bar\tc.txt\t1\n")
	mustEx(t, e, "set tags=tags\\ tags2")
	mustEx(t, e, "ta bar")
	if got, want := displayOut(t, e, "t"), []string{
		" 1                             b.txt*    bar",
		"                               c.txt",
		" 2                          main.txt*",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("group: got %q\nwant %q", got, want)
	}
	mustEx(t, e, "e main.txt")
	mustEx(t, e, "ta baz")
	mustEx(t, e, "tagp")
	mustEx(t, e, "tagn")
	if got, want := displayOut(t, e, "t"), []string{
		" 1                          main.txt     bar",
		"                               c.txt*",
		" 2                          main.txt*",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("after leaving and popping: got %q\nwant %q", got, want)
	}
}

// TestFormatTagLine checks nvi's columns: long file names keep their last 26
// characters after "...", and the tag is cut to the screen width less 35.
func TestFormatTagLine(t *testing.T) {
	long := "averyveryverylongdirectoryname/anotherlongname.txt"
	tag := "abcdefghijklmnopqrstuvwxyz0123"
	for _, c := range []struct {
		num       int
		first     bool
		file, tag string
		current   bool
		cols      int
		want      string
	}{
		{1, true, long, "qux", true, 80, " 1    ... ryname/anotherlongname.txt*    qux"},
		{2, true, "b.txt", tag, false, 55, " 2                             b.txt     abcdefghijklmnopqrst"},
		{2, true, "b.txt", tag, true, 60, " 2                             b.txt*    abcdefghijklmnopqrstuvwxy"},
		{3, false, "c.txt", "bar", true, 80, "                               c.txt*"},
		{3, true, "c.txt", "", true, 80, " 3                             c.txt*"},
	} {
		if got := formatTagLine(c.num, c.first, c.file, c.tag, c.current, c.cols); got != c.want {
			t.Errorf("formatTagLine(%d, %v, %q, %q, %v, %d)\n got %q\nwant %q",
				c.num, c.first, c.file, c.tag, c.current, c.cols, got, c.want)
		}
	}
}

// TestDisplayTagsCscopeQuery: a cscope group shows its query, the type
// letter and the pattern, as nvi's create_cs_cmd stores it (D125).
func TestDisplayTagsCscopeQuery(t *testing.T) {
	e, _ := cscopeEngine(t)
	if err := e.RunEx("cscope find g add"); err != nil {
		t.Fatal(err)
	}
	got := displayOut(t, e, "t")
	if len(got) != 2 || !strings.HasPrefix(got[0], " 1 ") || !strings.HasSuffix(got[0], "foo.c*    g add") {
		t.Errorf("got %q", got)
	}
}

// TestDisplayTagsTooSmallBatch: in a script, "Display too small." is printed
// with the script's place, and the script goes on (nvi msgq prints M_ERR in
// silent mode; ex_tag_display returns success).
func TestDisplayTagsTooSmallBatch(t *testing.T) {
	e := tagFixture(t)
	mustEx(t, e, "ta bar")
	e.Resize(12, 30)
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	e.SetScriptLine(4)
	out, err := e.ExBatchLine("di t")
	if err != nil || !reflect.DeepEqual(out, []string{"script, 4: Display too small."}) {
		t.Errorf("got %q, %v", out, err)
	}
}
