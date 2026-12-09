package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govi/engine"
)

// D455 at the host: ex, a batch script and vi -c print the open-time
// recovery report before the screen. Vi with no -c shows it on the first
// screen. A batch script is not asked to press Enter (D320), and its first
// line is not eaten.

func d455Rec(t *testing.T) (file, rec string) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "d455")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	rec = filepath.Join(dir, "r")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(rec, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(rec, 0o700) })
	probe := filepath.Join(rec, "probe")
	if f, err := os.Create(probe); err == nil {
		f.Close()
		os.Remove(probe)
		t.Skip("directory permissions are not enforced (root?)")
	}
	file = filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOTERM_ORACLE_PRESERVE", rec)
	return file, rec
}

func TestRun_recoveryOpenStartupD455(t *testing.T) {
	file, rec := d455Rec(t)
	errLine := "Error: " + rec + ": Permission denied"
	second := "Modifications not recoverable if the session fails"

	t.Run("ex", func(t *testing.T) {
		eng := startEngineAs(t, "govi", []string{"-n", "-e", file})
		got := eng.TakeStartupOutput()
		if len(got) < 2 || got[0] != errLine || got[1] != second {
			t.Fatalf("ex startup = %q", got)
		}
		if msg, _ := eng.TakeMessage(); !strings.Contains(msg, "unmodified") && !strings.Contains(msg, "line") {
			t.Fatalf("ex file status = %q", msg)
		}
	})

	t.Run("vi-c", func(t *testing.T) {
		eng := startEngineAs(t, "govi", []string{"-n", "-c", "set", file})
		got := eng.TakeStartupOutput()
		if len(got) < 2 || got[0] != errLine || got[1] != second {
			t.Fatalf("vi -c startup = %q", got)
		}
		joined := strings.Join(got, "\n")
		if strings.Contains(joined, "Press Enter") {
			t.Fatalf("startup lines include the prompt:\n%s", joined)
		}
	})

	t.Run("vi", func(t *testing.T) {
		eng := startEngineAs(t, "govi", []string{"-n", file})
		if got := eng.TakeStartupOutput(); len(got) != 0 {
			t.Fatalf("vi startup output = %q, want none", got)
		}
		eng.Resize(12, 80)
		eng.WithView(func(v engine.View) {
			got := strings.Join(v.PendingOutput(), "\n")
			if !strings.Contains(got, errLine+".") || !strings.Contains(got, second+".") {
				t.Fatalf("vi screen:\n%s", got)
			}
			if v.PendingOutputPrompt() != "Press any key to continue: " {
				t.Fatalf("prompt = %q", v.PendingOutputPrompt())
			}
		})
	})
}

func TestRun_exBatchRecdirD455(t *testing.T) {
	file, rec := d455Rec(t)
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, "1p\nq\n")
	if code != 0 {
		t.Fatalf("goex -s = %d, stderr %q\n%s", code, stderr, stdout)
	}
	want := "Error: " + rec + ": Permission denied\n" +
		"Modifications not recoverable if the session fails\n" +
		"alpha\n"
	if stdout != want {
		t.Fatalf("batch stdout = %q, want %q", stdout, want)
	}
	if strings.Contains(stdout, "Press Enter") {
		t.Fatalf("batch asked for Enter:\n%s", stdout)
	}
	ents, err := os.ReadDir(rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		t.Fatalf("batch created %v", ents)
	}
}
