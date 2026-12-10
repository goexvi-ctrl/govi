//go:build unix

package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// TestRun_exBatchLongLine covers G-13: a script line longer than 64 KiB is
// read whole, as nvi's ex reads it; a bufio.Scanner stopped at its 64 KiB
// limit and the rest of the script, wq too, was dropped with exit 0.
func TestRun_exBatchLongLine(t *testing.T) {
	file := writeFixture(t, "start\n")
	long := strings.Repeat("X", 70000)
	script := "set recdir=" + t.TempDir() + "\na\n" + long + "\n.\nwq\n"
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true, script)
	if code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, _ := os.ReadFile(file); string(got) != "start\n"+long+"\n" {
		t.Errorf("file is %d bytes, want the appended %d-byte line", len(got), len(long))
	}
}

// errReader returns its text, then a read error.
type errReader struct {
	text string
	err  error
}

func (r *errReader) Read(p []byte) (int, error) {
	if r.text == "" {
		return 0, r.err
	}
	n := copy(p, r.text)
	r.text = r.text[n:]
	return n, nil
}

// A failed read of the script is an error, not the end of the script: nvi's
// cl_read reports it as M_SYSERR "input" (cl/cl_read.c), and ex exits 1.
func TestRun_exBatchReadError(t *testing.T) {
	file := writeFixture(t, "a\n")
	in := &errReader{"1p\n", &fs.PathError{Op: "read", Path: "/dev/stdin", Err: syscall.EIO}}
	var stdout, stderr bytes.Buffer
	code := runIO("goex", []string{"-s", file}, true, in, &stdout, &stderr)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if want := "a\nError: input: Input/output error\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

const batchWriteFailEnv = "GOVI_BATCH_WRITEFAIL_HELPER"

// TestRun_exBatchWriteFail covers G-1 in a script: under a 512-byte file
// size limit (SIGXFSZ ignored, so the write fails with EFBIG), "wq" on a
// 2000-byte file stops the script with exit 1 and leaves the file as it
// was. nvi reports "Error: script, 2: name: File too large" and has already
// truncated the file to 512 bytes ("WARNING: FILE TRUNCATED"). govi writes
// into the file as nvi does, but first makes a safety copy of the text in
// the recovery directory (D522); that is over the limit too, so the write is
// refused and the file is not touched. The limit is set in a child process
// (TestRun_exBatchWriteFailHelper).
func TestRun_exBatchWriteFail(t *testing.T) {
	if os.Getenv(batchWriteFailEnv) != "" {
		t.Skip("in the helper process")
	}
	big := strings.Repeat(strings.Repeat("A", 99)+"\n", 20)
	file := writeFixture(t, big)
	cmd := exec.Command(os.Args[0], "-test.run=^TestRun_exBatchWriteFailHelper$", "-test.count=1")
	cmd.Env = append(os.Environ(), batchWriteFailEnv+"="+file, "GOTERM_ORACLE_PRESERVE="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
	// The first change's recovery file is over the limit too: it is
	// reported, and recovery is turned off (nvi rcv_init, D435). The
	// temporary file the report names is random.
	got := string(out)
	for _, want := range []string{
		`code=1 stdout="Error: script, 1: Preservation failed: `,
		`: File too large\nscript, 1: Modifications not recoverable if the session fails\n`,
		strings.Trim(fmt.Sprintf("%q", "script, 2: "+file+": no safety copy ("), `"`),
		`: File too large), not written; use ! to override\n"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("helper output:\n%s\nwant %s", out, want)
		}
	}
	if got, _ := os.ReadFile(file); string(got) != big {
		t.Errorf("file is %d bytes after the failed write, want the original %d", len(got), len(big))
	}
}

func TestRun_exBatchWriteFailHelper(t *testing.T) {
	file := os.Getenv(batchWriteFailEnv)
	if file == "" {
		t.Skip("run by TestRun_exBatchWriteFail")
	}
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	lim := syscall.Rlimit{Cur: 512, Max: old.Max}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	code := runIO("goex", []string{"-s", file}, true, strings.NewReader("1s/A/B/\nwq\n"), &stdout, io.Discard)
	syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old)
	// The parent checks this line.
	fmt.Printf("code=%d stdout=%q\n", code, stdout.String())
}
