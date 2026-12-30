package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// areaText is the text of the message area's rows, without the divider.
func areaText(e *Engine) []string {
	if a := e.scr.marea; a != nil {
		return a.pages[a.cur].lines
	}
	return nil
}

// TestSourceShowsEveryMessageD127: each line of a :so file, a :@ buffer or a
// '|' line shows what it says, in the order it was made (nvi vs_msg writes
// it at once). The results are nvi's.
func TestSourceShowsEveryMessageD127(t *testing.T) {
	for _, tc := range []struct {
		script string
		want   []string
	}{
		{"set ts?\nset sw?\nset wm?\n", []string{"tabstop=8", "shiftwidth=8", "wrapmargin=0"}},
		{"=\n$=\n", []string{"5", "5"}},
		{"=\np\n", []string{"5", "a"}},
		{"1p\nset ts?\n2p\n=\n", []string{"a", "tabstop=8", "b", "5"}},
		{"set ts?\n\n\" comment\ng/[ab]/=\n", []string{"tabstop=8", "5", "5"}},
		{"set ts?\nso t.ex\nset wm?\n", []string{"tabstop=8", "shiftwidth=8", "5", "wrapmargin=0"}},
		{"=\nbogus\n1d\n", []string{"5", "s.ex, 2: The bogus command is unknown."}},
	} {
		e, _, path := newTestEngine(t, "a\nb\nc\nd\ne\n")
		e.Resize(24, 200)
		dir := filepath.Dir(path)
		for name, text := range map[string]string{"s.ex": tc.script, "t.ex": "set sw?\n=\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		drive(e, ":cd "+dir+"\r")
		drive(e, ":so s.ex\r")
		if got := areaText(e); !slices.Equal(got, tc.want) {
			t.Errorf("so %q:\n got %q\nwant %q", tc.script, got, tc.want)
		}
	}
}

func TestMessagesInOrderD127(t *testing.T) {
	for _, tc := range []struct {
		keys string
		want []string
	}{
		{":=|p\r", []string{"5", "a"}},
		{":1p|set ts?|2p|=\r", []string{"a", "tabstop=8", "b", "5"}},
		{":set ts?|g/[ab]/=\r", []string{"tabstop=8", "5", "5"}},
		// The next line of output goes on from the end of a message.
		{":mark x|w! a1|p\r", []string{"a1: new file: 5 lines, 10 charactersa"}},
	} {
		e, _, path := newTestEngine(t, "a\nb\nc\nd\ne\n")
		e.Resize(24, 200)
		drive(e, ":cd "+filepath.Dir(path)+"\r")
		drive(e, tc.keys)
		got := areaText(e)
		if got == nil {
			got = []string{e.scr.msg}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q:\n got %q\nwant %q", tc.keys, got, tc.want)
		}
	}
	e, _, _ := newTestEngine(t, "set ts?\nset sw?\na\n")
	e.Resize(24, 80)
	drive(e, "1G\"b2yy:@b\r")
	if got, want := areaText(e), []string{"tabstop=8", "shiftwidth=8"}; !slices.Equal(got, want) {
		t.Errorf(":@b: got %q, want %q", got, want)
	}
}

// TestSourceMessagesPageD127: one-line answers count toward a full screen, so
// q at the prompt they bring up drops the rest of the file.
func TestSourceMessagesPageD127(t *testing.T) {
	for _, tc := range []struct {
		key  string
		want int64
	}{{"q", 3}, {"  ", 2}} {
		e, _, path := newTestEngine(t, "a\nb\nc\n")
		dir := filepath.Dir(path)
		script := strings.Repeat("set ts?\n", 12) + "1d\n"
		if err := os.WriteFile(filepath.Join(dir, "s"), []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		drive(e, ":cd "+dir+"\r")
		drive(e, ":so s\r")
		if e.scr.marea == nil {
			t.Fatal("no prompt")
		}
		drive(e, tc.key)
		if n := e.scr.store.Lines(); n != tc.want {
			t.Errorf("after %q: %d lines, want %d", tc.key, n, tc.want)
		}
	}
}
