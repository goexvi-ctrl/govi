package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubBatchStop replaces the batch stop (a SIGTSTP to the process group,
// which would stop the test binary) with a counter for the test.
func stubBatchStop(t *testing.T) *int {
	t.Helper()
	n := 0
	old := batchStop
	batchStop = func() { n++ }
	t.Cleanup(func() { batchStop = old })
	return &n
}

// D130, D369: in a batch script :stop and :suspend (and their abbreviations
// and ! forms) stop the job as nvi's cl_suspend does in ex, and the script
// goes on when it is continued: no "Suspend not supported", no exit 1.
// :stop writes a modified file first when autowrite is set, as in vi; with
// readonly set it does not write, the command fails with an M_INFO message
// the script does not show, and the script stops (D362).
func TestRun_exBatchStopGoesOn(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	cases := []struct {
		name, script string
		code         int
		stdout, file string
		stops        int
	}{
		{"stop", "stop\n1p\nsu\n2p\nsuspend!\nst\n%p\n", 0, "a\nb\na\nb\n", "a\nb\n", 4},
		{"autowrite", "set aw\n1s/a/A/\nstop\n1p\nq!\n", 0, "A\n", "A\nb\n", 1},
		{"autowrite-readonly", "set aw ro\n1s/a/A/\nstop\n1p\nq!\n", 1, "", "a\nb\n", 0},
		{"forced-readonly", "set aw ro\n1s/a/A/\nstop!\n1p\nq!\n", 0, "A\n", "a\nb\n", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stops := stubBatchStop(t)
			file := writeFixture(t, "a\nb\n")
			code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, c.script)
			if code != c.code || stdout != c.stdout {
				t.Errorf("exit %d stdout %q, want %d %q (stderr %q)", code, stdout, c.code, c.stdout, stderr)
			}
			if *stops != c.stops {
				t.Errorf("%d stops, want %d", *stops, c.stops)
			}
			if got, _ := os.ReadFile(file); string(got) != c.file {
				t.Errorf("file %q, want %q", got, c.file)
			}
		})
	}
}

// D369: a batch "sh" runs "<shell> -i" as nvi does, with the editor's own
// standard input, output and error, after nvi's newline. A short script has
// been read already, so the shell sees the end of its input, exits 0, and
// the script goes on. A shell that fails stops the script with proc_wait's
// message; one that cannot be run gives nvi's two lines (D364); an empty
// shell option is refused (D365).
func TestRun_exBatchShell(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	cases := []struct {
		name, script string
		code         int
		stdout       string
	}{
		{"goes-on", "set shell=/bin/sh\nsh\n1p\n", 0, "\na\n"},
		{"fails", "set shell=/usr/bin/false\nsh\n1p\n", 1,
			"\nscript, 2: /usr/bin/false -i: exited with status 1\n"},
		{"missing", "set shell=/no/such/sh\nsh\n1p\n", 1,
			"\nError: script, 2: execl: /no/such/sh: No such file or directory\n" +
				"script, 2: /no/such/sh -i: exited with status 127\n"},
		{"missing-bang", "set shell=/no/such/sh\n!echo hi\n1p\n", 0,
			"Error: script, 2: execl: /no/such/sh: No such file or directory\n" +
				"script, 2: echo hi: exited with status 127\na\n"},
		{"empty", "set shell=\nsh\n1p\n", 1, "script, 2: No shell edit option specified\n"},
		{"empty-bang", "set shell=\n!echo hi\n1p\n", 0, "script, 2: No shell edit option specified\na\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := writeFixture(t, "a\nb\n")
			code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, c.script)
			if code != c.code || stdout != c.stdout {
				t.Errorf("exit %d stdout %q, want %d %q (stderr %q)", code, stdout, c.code, c.stdout, stderr)
			}
		})
	}
}

// D447: a batch ":cd" then ":sh" starts the shell in the directory :cd set.
// The wrapper ignores its arguments (the editor runs it as "wrap -c wrap -i")
// and cats a file that exists only in that directory.
func TestRun_exBatchShellCwd(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "marker"), []byte("here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	wrap := filepath.Join(dir, "wrap")
	body := "#!/bin/sh\ncat marker > '" + out + "'\n"
	if err := os.WriteFile(wrap, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	file := writeFixture(t, "a\nb\n")
	script := "set shell=" + wrap + "\ncd " + sub + "\nsh\n1p\n"
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, script)
	if code != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "here\n" {
		t.Fatalf("batch shell wrote %q, %v", b, err)
	}
}

// D369: the shell of a batch "sh" reads what the editor has not read of the
// script, as nvi's does: with the script a file longer than the editor's
// read buffer, the shell gets the rest of it as its commands (here "1p",
// which it does not know), and the shell's failing status stops the script.
// Where the split falls depends on the read buffer (nvi's stdio buffer, Go's
// bufio), so only its shape is checked.
func TestRun_exBatchShellReadsRestOfScript(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	script := filepath.Join(t.TempDir(), "script")
	body := "set shell=/bin/sh\nsh\n" + strings.Repeat("1p\n", 4000)
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(script)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	file := writeFixture(t, "a\nb\n")
	var stdout, stderr strings.Builder
	code := runIO("goex", []string{"-s", file}, false, in, &stdout, &stderr)
	if code != 1 || stdout.String() != "\nscript, 2: /bin/sh -i: exited with status 127\n" {
		t.Errorf("exit %d stdout %q", code, stdout.String())
	}
	if !strings.Contains(stderr.String(), "1p") {
		t.Errorf("the shell did not read the rest of the script; stderr %q", stderr.String())
	}
}
