package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// D542: in ex a :set writes its error messages before the options it lists,
// wherever they stand in the command (nvi opts_set), and the command fails.
func TestSetErrorsBeforeList(t *testing.T) {
	const (
		ts    = "set: ts option: 3x is an illegal number"
		zork  = "set: no zork option: 'set all' gives all option values"
		lisp  = "The lisp option is not implemented"
		rest  = "Ex command failed: pending commands discarded"
		place = "script, 2: "
	)
	for _, c := range []struct {
		cmd  string
		want []string // the output, then the error the host prints
		err  string
	}{
		{"set nu? ts=3x", []string{ts, "nonumber"}, ""},
		{"1p|set ts=3x zork nu?|1p", []string{"one", ts, zork, "nonumber"}, "\n" + rest},
		{"set lisp ts=3x nu?", []string{lisp, ts, "nonumber"}, ""},
		{"set ts=3x", nil, ts},
	} {
		e, _, _ := newTestEngine(t, "one\n")
		e.SetBatchMode()
		e.scr.mode = ModeExText
		e.SetScriptLine(2)
		got, err := e.ExBatchLine(c.cmd)
		for i, w := range c.want {
			if w != "one" && w != "nonumber" {
				c.want[i] = place + w
			}
		}
		if err == nil || !reflect.DeepEqual(got, c.want) || trimNL(err.Error()) != trimNL(c.err) {
			t.Errorf("script %q: output %q, error %v; want %q, %q", c.cmd, got, err, c.want, c.err)
		}

		e, _, _ = newTestEngine(t, "one\n")
		drive(e, "Q")
		want := []string{}
		for _, w := range c.want {
			want = append(want, trimPlace(w, place))
		}
		if m := trimNL(c.err); m != "" {
			want = append(want, m)
		}
		if got := e.ExFeedLine(c.cmd); !reflect.DeepEqual(got, want) {
			t.Errorf("ex mode %q: %q, want %q", c.cmd, got, want)
		}
	}
}

func trimNL(s string) string {
	for len(s) > 0 && s[0] == '\n' {
		s = s[1:]
	}
	return s
}

func trimPlace(s, place string) string {
	if len(s) > len(place) && s[:len(place)] == place {
		return s[len(place):]
	}
	return s
}

// The messages of a file a -c command sources name the file's line only.
func TestStartupCmdSourceErrorPlace(t *testing.T) {
	f := filepath.Join(t.TempDir(), "so")
	if err := os.WriteFile(f, []byte("set nu?\nset ts=3x nu? list?\n1p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, _, _ := newTestEngine(t, "one\n")
	e.RunStartupCmd("so "+f, false)
	out := e.TakeStartupOutput()
	want := []string{
		"nonumber",
		f + ", 2: set: ts option: 3x is an illegal number",
		"nolist          nonumber",
		f + ", 2: Ex command failed: pending commands discarded",
	}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("output %q, want %q", out, want)
	}
}
