package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// D559: a backslash at the end of a :set quotes the <newline> or '|' that ends
// it, which joins the last word; a message after it names its own line. All
// checked against nvi.
func TestSetQuotedLineEnd(t *testing.T) {
	const discard = "Ex command failed: pending commands discarded"
	noOpt := func(name string) string {
		return "set: no " + name + " option: 'set all' gives all option values"
	}
	for _, c := range []struct {
		script string
		line   string // the line the messages name
		err    string
		tags   string
		nu     bool
	}{
		{"set ai\\\nset nu", "1", noOpt("ai^J"), "tags", false},
		{"set ts=4\\\nset nu", "1", "set: ts option: 4^J is an illegal number", "tags", false},
		{"set ai \\\nset nu", "1", noOpt("^J"), "tags", false},
		{"set ai\\|set nu", "1", noOpt("ai|"), "tags", false},
		{"set tags=a\\\nset nu", "", "", "a\n", true},
		{"set tags=a\\|set nu", "", "", "a|", true},
		{"set tags=a\\ b\nset nu", "", "", "a b", true},
		{"set tags=a\\\nzork", "2", "The zork command is unknown", "a\n", false},
		{"set nu tags=a\\\nset ai\\\nzork", "2", noOpt("ai^J"), "a\n", true},
		{"map x dd\\\nzork", "2", "The zork command is unknown", "tags", false},
		{"ab x y\\\nab z w\\\nset nu\nzork", "4", "The zork command is unknown", "tags", true},
	} {
		check := func(where string, e *Engine, got, place string) {
			t.Helper()
			want := ""
			if c.err != "" {
				want = place + c.line + ": " + c.err + "\n" + place + c.line + ": " + discard
			}
			if got != want {
				t.Errorf("%s %q: %q, want %q", where, c.script, got, want)
			}
			if v := e.scr.opts.Str("tags"); v != c.tags || e.scr.opts.Bool("number") != c.nu {
				t.Errorf("%s %q: tags %q number %v, want %q %v", where, c.script, v, e.scr.opts.Bool("number"), c.tags, c.nu)
			}
		}
		// A :source'd file.
		f := filepath.Join(t.TempDir(), "x.ex")
		if err := os.WriteFile(f, []byte(c.script+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		e, _, _ := newTestEngine(t, "one\n")
		got := ""
		if err := e.RunEx("so " + f); err != nil {
			got = err.Error()
		}
		check("so", e, got, f+", ")

		// A startup file, followed by a line that a failure discards.
		e, _, _ = newTestEngine(t, "one\n")
		if err := e.runStartupScript("rc", c.script+"\nset sw=3\n"); err != nil {
			t.Fatal(err)
		}
		check("startup", e, strings.Join(e.TakeStartupOutput(), "\n"), "rc, ")

		// -c.
		e, _, _ = newTestEngine(t, "one\n")
		e.RunStartupCmd(c.script+"\nset sw=3", false)
		check("-c", e, strings.Join(e.TakeStartupOutput(), "\n"), "-c option, ")
	}

	// A script's error names the line the failing command stands on.
	e, _, _ := newTestEngine(t, "one\n")
	e.SetBatchMode()
	e.EnterEx()
	e.SetScriptLine(5)
	_, err := e.ExBatchLine("set tags=a\\\nzork")
	if err == nil || e.ScriptLine() != 6 {
		t.Errorf("script: error %v at line %d, want one at line 6", err, e.ScriptLine())
	}
	// The body of a :global does not move it.
	e.SetScriptLine(7)
	out, err := e.ExBatchLine("g/one/set nu\\\nset nu?")
	if err != nil || e.ScriptLine() != 7 || !reflect.DeepEqual(out, []string{"number"}) {
		t.Errorf("g: output %q, error %v, line %d", out, err, e.ScriptLine())
	}
}
