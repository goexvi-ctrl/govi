package engine

import (
	"reflect"
	"strings"
	"testing"
)

// TestSetBatchMode (D326): batch mode turns off autoprint, prompt, verbose
// and warn, leaving their defaults, so :set lists them; a script that sets
// autoprint again gets it.
func TestSetBatchMode(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc\ndef\n")
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	// verbose is off by default, so it stays unlisted.
	for _, name := range []string{"autoprint", "prompt", "verbose", "warn"} {
		d, _ := resolveOpt(name)
		if e.scr.opts.Bool(name) || e.isDefault(d) != (name == "verbose") {
			t.Errorf("%s: on %v, default %v", name, e.scr.opts.Bool(name), e.isDefault(d))
		}
	}
	out, err := e.ExBatchLine("set")
	all := strings.Join(out, " ")
	if err != nil || !strings.Contains(all, "noautoprint") || !strings.Contains(all, "noprompt") ||
		!strings.Contains(all, "nowarn") || strings.Contains(all, "verbose") {
		t.Errorf("set: %q %v", out, err)
	}
	for _, line := range []string{"set autoprint", "1s/a/A/"} {
		out, err = e.ExBatchLine(line)
	}
	if err != nil || !reflect.DeepEqual(out, []string{"Abc"}) {
		t.Errorf("1s/a/A/ with autoprint: %q %v", out, err)
	}
}

// TestUnabbreviateNotAbbreviation (D328): :unabbr of a word that is not an
// abbreviation is an error (nvi M_ERR): in inverse video in vi and Q, and a
// script stops with it. Its argument is one word.
func TestUnabbreviateNotAbbreviation(t *testing.T) {
	const msg = `"x" is not an abbreviation`
	e := numberedEngine(t, 3)
	keys(e, ":unabbr x\r")
	if v := (view{e.scr}); e.scr.msg != msg+"." || e.scr.msgKind != MsgError || v.MessageInverse() == nil {
		t.Errorf("vi: msg %q kind %v, want an error %q", e.scr.msg, e.scr.msgKind, msg+".")
	}

	e = numberedEngine(t, 3)
	e.EnterEx()
	e.TakeMessage()
	if got, want := e.ExFeed("unabbr x"), []ExLine{{msg, true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Q: got %+v, want %+v", got, want)
	}

	e = numberedEngine(t, 3)
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	cases := []struct{ line, err string }{
		{"ab x y", ""},
		{"unabbr x", ""},
		{"unabbr x", msg},
		{"unabbr x y", "Usage: una[bbrev] word"},
		{"unabbr", "Usage: una[bbrev] word"},
		{"unabbr x|1p", msg + "\n" + pendingDiscardedMsg},
	}
	for _, c := range cases {
		_, err := e.ExBatchLine(c.line)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.err {
			t.Errorf("%s: error %q, want %q", c.line, got, c.err)
		}
	}
	if len(e.scr.maps.abbrev) != 0 {
		t.Errorf("abbreviations left: %v", e.scr.maps.abbrev)
	}
}

// TestVisualBatch (D337): in a batch script :visual does not leave ex; the
// host is told where the line's output was when it ran (BatchVisual). In a
// :global it fails with no message, and in a -c command it changes nothing.
// Ex mode's :visual takes no "!".
func TestVisualBatch(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	out, err := e.ExBatchLine("1p|vi|2p")
	if at, ok := e.BatchVisual(); err != nil || !ok || at != 1 || !reflect.DeepEqual(out, []string{"a", "b"}) || !e.ExActive() {
		t.Errorf("1p|vi|2p: out %q err %v visual %v at %d ex %v", out, err, ok, at, e.ExActive())
	}
	if _, err := e.ExBatchLine("1p"); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.BatchVisual(); ok {
		t.Error("BatchVisual still set on the next line")
	}
	if _, err := e.ExBatchLine("vi"); err != nil {
		t.Errorf("vi: %v", err)
	} else if at, ok := e.BatchVisual(); !ok || at != 0 {
		t.Errorf("vi: visual %v at %d", ok, at)
	}
	if _, err := e.ExBatchLine("g/a/vi"); err != errVisualNoTerm {
		t.Errorf("g/a/vi: error %v, want errVisualNoTerm", err)
	}
	if _, err := e.ExBatchLine("vi!"); err == nil || !strings.HasPrefix(err.Error(), "Usage: [line] vi[sual]") {
		t.Errorf("vi!: error %v, want the usage", err)
	}

	e, _, _ = newTestEngine(t, "a\nb\nc\n")
	e.SetBatchMode()
	if !e.RunStartupCmd("vi|2p", true) {
		t.Fatal("-c vi|2p failed")
	}
	if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"b"}) {
		t.Errorf("-c vi|2p: output %q, want b", out)
	}

	e, _, _ = newTestEngine(t, "a\nb\nc\n")
	e.EnterEx()
	e.TakeMessage()
	if got := e.ExFeedLine("vi!"); len(got) != 1 || !strings.HasPrefix(got[0], "Usage: [line] vi[sual]") || !e.ExActive() {
		t.Errorf("Q vi!: %q, ex %v", got, e.ExActive())
	}
}

// TestStartupCmdEndsBatch (D320): a -c command whose own function fails ends
// a batch session; one that fails in its parsing, also inside a :global's
// body, does not.
func TestStartupCmdEndsBatch(t *testing.T) {
	cases := []struct {
		cmd  string
		ends bool
	}{
		{"zzz", false},
		{"5000", false},
		{"zzz|2p", false},
		{"2p|zzz", false},
		{"g/a/zzz", false},
		{"s/zzz/X/", true},
		{"set foo", true},
		{"tagpop", true},
		{"1d|s/zzz/X/", true},
		{"g/\\(/p", true},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, "a\nb\nc\n")
		e.SetBatchMode()
		if e.RunStartupCmd(c.cmd, true) {
			t.Errorf("%s: succeeded", c.cmd)
			continue
		}
		if got := e.StartupCmdEndsBatch(); got != c.ends {
			t.Errorf("%s: ends %v, want %v", c.cmd, got, c.ends)
		}
	}
}
