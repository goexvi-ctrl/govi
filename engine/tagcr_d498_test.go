package engine

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// D498: a tag search that misses is an M_ERR and the command succeeds
// (nvi ex_tag.c tag_msg TAG_SEARCH; tagq_push ignores ctag_search). A CR
// before the pattern's closing delimiter stays in the pattern, so /^foo\r$/
// does not match a line "foo". Ex batch and ex -s -t report the miss; vi
// -t already did. The cursor stays where ex put it, the last line.

func tagCRDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("f.txt", []byte("alpha\nfoo\ngamma\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("a.txt", []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Sorted: nvi's tags search assumes a sorted file.
	tags := "bad\tf.txt\t99\n" +
		"crin\tf.txt\t/^foo\r$/\n" +
		"empty\tf.txt\t//\n" +
		"nope\tf.txt\t/^zzz$/\n"
	if err := os.WriteFile("tags", []byte(tags), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tagCREx(t *testing.T) *Engine {
	t.Helper()
	tagCRDir(t)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open("a.txt"); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 60)
	mustEx(t, e, "set tags=tags")
	e.EnterEx()
	e.SetBatchMode()
	e.SetScriptLine(1)
	return e
}

func TestTagSearchMissInExBatch(t *testing.T) {
	e := tagCREx(t)
	out, err := e.ExBatchLine("tag crin")
	if err != nil || !reflect.DeepEqual(out, []string{"script, 1: crin: search pattern not found"}) {
		t.Fatalf("crin: out %q err %v", out, err)
	}
	out, err = e.ExBatchLine("p")
	if err != nil || !reflect.DeepEqual(out, []string{"gamma"}) || e.scr.cursor.Line != 3 {
		t.Fatalf("p: out %q err %v line %d", out, err, e.scr.cursor.Line)
	}

	e = tagCREx(t)
	out, err = e.ExBatchLine("tag nope")
	if err != nil || !reflect.DeepEqual(out, []string{"script, 1: nope: search pattern not found"}) {
		t.Fatalf("nope: out %q err %v", out, err)
	}
	out, err = e.ExBatchLine("p")
	if err != nil || !reflect.DeepEqual(out, []string{"gamma"}) {
		t.Fatalf("nope p: out %q err %v", out, err)
	}

	e = tagCREx(t)
	out, err = e.ExBatchLine("tag empty")
	want := []string{
		"script, 1: No previous search pattern",
		"script, 1: empty: search pattern not found",
	}
	if err != nil || !reflect.DeepEqual(out, want) {
		t.Fatalf("empty: out %q err %v", out, err)
	}
	out, err = e.ExBatchLine("p")
	if err != nil || !reflect.DeepEqual(out, []string{"gamma"}) || e.scr.cursor.Line != 3 {
		t.Fatalf("empty p: out %q err %v line %d", out, err, e.scr.cursor.Line)
	}

	e = tagCREx(t)
	out, err = e.ExBatchLine("tag bad")
	if err != nil || !reflect.DeepEqual(out, []string{"script, 1: bad: the tag's line number is past the end of the file"}) {
		t.Fatalf("bad: out %q err %v", out, err)
	}
}

func TestTagSearchMissOnExStartup(t *testing.T) {
	tagCRDir(t)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(12, 60)
	mustEx(t, e, "set tags=tags")
	e.SetTagExScreen()
	e.SetBatchMode()
	ok, err := e.StartupTag("crin", []string{"f.txt"})
	if !ok || err != nil {
		t.Fatalf("StartupTag: ok %v err %v", ok, err)
	}
	if e.tagExScreen {
		t.Fatal("tagExScreen stayed set")
	}
	if !reflect.DeepEqual(e.startupOut, []string{"crin: search pattern not found"}) || !reflect.DeepEqual(e.startupInv, []bool{true}) {
		t.Fatalf("startup %q inv %v", e.startupOut, e.startupInv)
	}
	if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, []string{"crin: search pattern not found"}) {
		t.Fatalf("TakeStartupOutput %q", got)
	}
	if e.scr.name != "f.txt" || e.scr.cursor.Line != 3 {
		t.Fatalf("at %s line %d, want f.txt line 3", e.scr.name, e.scr.cursor.Line)
	}
	if e.scr.msg == "" || strings.Contains(e.scr.msg, "search pattern") || e.scr.msg != e.statusMsg {
		t.Fatalf("screen message %q, want the file status", e.scr.msg)
	}
}

// vi -t (no -c) keeps the vi screen: the miss is queued ahead of the file
// status, and the cursor stays on line 1.
func TestTagSearchMissOnViStartup(t *testing.T) {
	tagCRDir(t)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(12, 60)
	mustEx(t, e, "set tags=tags")
	ok, err := e.StartupTag("crin", []string{"f.txt"})
	if !ok || err != nil {
		t.Fatalf("StartupTag: ok %v err %v", ok, err)
	}
	if got := e.TakeStartupOutput(); len(got) != 0 {
		t.Fatalf("vi -t startup output %q", got)
	}
	if e.scr.cursor.Line != 1 || e.scr.name != "f.txt" {
		t.Fatalf("at %s line %d, want f.txt line 1", e.scr.name, e.scr.cursor.Line)
	}
	if len(e.msgQueue) != 1 || e.msgQueue[0].text != "crin: search pattern not found" || e.msgQueue[0].kind != MsgError {
		t.Fatalf("queue %+v", e.msgQueue)
	}
	if strings.Contains(e.scr.msg, "search pattern") {
		t.Fatalf("status row %q holds the error", e.scr.msg)
	}
}

// Interactive ex already shows the miss on the message line, once.
func TestTagSearchMissInQ(t *testing.T) {
	tagCRDir(t)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open("a.txt"); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 60)
	mustEx(t, e, "set tags=tags")
	e.EnterEx()
	lines := e.ExFeed("tag crin")
	// The miss replaces the message, then the file status queued by the
	// switch is printed after it (D480). Shown once, as an error.
	if len(lines) != 2 || lines[0].Text != "crin: search pattern not found" || !lines[0].Inverse ||
		lines[1].Text != "f.txt: 3 lines, 16 characters" || lines[1].Inverse {
		t.Fatalf("Q: %+v", lines)
	}
}
