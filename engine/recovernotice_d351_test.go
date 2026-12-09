package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D351: with more than one recovery file for a name, nvi's rcv_read
// (common/recover.c) says "There are older versions of this file for you
// to recover" (069), and "There are other files for you to recover" (070)
// when the directory holds recovery files for other names too, before the
// file's status line. The status line keeps govi's wording (D193).

const d351Recovered = `Recovered "r.txt" (1 lines); write to save`

// d351Setup makes a short directory with r.txt and a recovery directory
// holding older recovery files for r.txt and others for other.txt.
func d351Setup(t *testing.T, older, others int) (r, rec string) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "d351")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	r = filepath.Join(dir, "r.txt")
	if err := os.WriteFile(r, []byte("orig\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = filepath.Join(dir, "rec")
	if err := os.Mkdir(rec, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < older; i++ {
		writeRecFile(t, rec, "recover.r.txt."+string(rune('a'+i)), r, "saved\n")
	}
	for i := 0; i < others; i++ {
		writeRecFile(t, rec, "recover.other.txt."+string(rune('a'+i)), filepath.Join(dir, "other.txt"), "x\n")
	}
	// Not a recovery file: neither found nor requested.
	if err := os.WriteFile(filepath.Join(rec, "recover.junk"), []byte("junk\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return r, rec
}

func d351Engine(t *testing.T, rec string) *Engine {
	t.Helper()
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.exExecute("set recdir=" + rec); err != nil {
		t.Fatal(err)
	}
	return e
}

// TestRecoverStartupNoticesD351 is vi -r name: the notices and the status
// line are on the first screen, which waits for a key when they take more
// than one line.
func TestRecoverStartupNoticesD351(t *testing.T) {
	for _, tc := range []struct {
		name          string
		older, others int
		want          string // the page; "" means no wait
	}{
		{"both", 2, 1, olderRecoveryMsg + ".\n" + otherRecoveryMsg + ".\n" + d351Recovered},
		{"older", 2, 0, olderRecoveryMsg + ".\n" + d351Recovered},
		{"other", 1, 2, otherRecoveryMsg + ".\n" + d351Recovered},
		{"one", 1, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, rec := d351Setup(t, tc.older, tc.others)
			e := d351Engine(t, rec)
			if err := e.Recover(r); err != nil {
				t.Fatal(err)
			}
			e.Resize(12, 80)
			got, prompt := d455Page(t, e)
			if tc.want == "" {
				if e.scr.marea != nil {
					t.Fatalf("one recovery file waits:\n%s", got)
				}
				if e.scr.msg != d351Recovered {
					t.Fatalf("status = %q", e.scr.msg)
				}
				return
			}
			if got != tc.want {
				t.Fatalf("first screen:\n%s\nwant:\n%s", got, tc.want)
			}
			if prompt != "Press any key to continue: " {
				t.Fatalf("prompt = %q", prompt)
			}
			drive(e, " ")
			if e.scr.marea != nil || e.scr.msg != "" {
				t.Fatalf("after the key: area %v msg %q", e.scr.marea != nil, e.scr.msg)
			}
		})
	}
}

// TestRecoverColonNoticesD351 is :recover in vi: the notices are the
// command's messages and the status line follows them, after the key when
// they fill the area, as nvi's vs_resolve shows SC_STATUS.
func TestRecoverColonNoticesD351(t *testing.T) {
	t.Run("both", func(t *testing.T) {
		r, rec := d351Setup(t, 2, 1)
		e := d351Engine(t, rec)
		if err := e.Open(r); err != nil {
			t.Fatal(err)
		}
		e.Resize(12, 80)
		drive(e, ":recover "+r+"\r")
		got, prompt := d455Page(t, e)
		if want := olderRecoveryMsg + ".\n" + otherRecoveryMsg + "."; got != want {
			t.Fatalf(":recover area:\n%s\nwant:\n%s", got, want)
		}
		if prompt != "Press any key to continue: " {
			t.Fatalf("prompt = %q", prompt)
		}
		drive(e, " ")
		if e.scr.msg != d351Recovered {
			t.Fatalf("status after the key = %q", e.scr.msg)
		}
	})
	t.Run("other", func(t *testing.T) {
		r, rec := d351Setup(t, 1, 1)
		e := d351Engine(t, rec)
		if err := e.Open(r); err != nil {
			t.Fatal(err)
		}
		e.Resize(12, 80)
		drive(e, ":recover "+r+"\r")
		got, prompt := d455Page(t, e)
		if want := otherRecoveryMsg + ".\n" + d351Recovered; got != want {
			t.Fatalf(":recover area:\n%s\nwant:\n%s", got, want)
		}
		if prompt != "Press any key to continue: " {
			t.Fatalf("prompt = %q", prompt)
		}
	})
	t.Run("one", func(t *testing.T) {
		r, rec := d351Setup(t, 1, 0)
		e := d351Engine(t, rec)
		if err := e.Open(r); err != nil {
			t.Fatal(err)
		}
		e.Resize(12, 80)
		drive(e, ":recover "+r+"\r")
		if e.scr.marea != nil || e.scr.msg != d351Recovered {
			t.Fatalf("area %v msg %q", e.scr.marea != nil, e.scr.msg)
		}
	})
	t.Run("ex", func(t *testing.T) {
		r, rec := d351Setup(t, 2, 1)
		e := d351Engine(t, rec)
		if err := e.Open(r); err != nil {
			t.Fatal(err)
		}
		e.Resize(12, 80)
		drive(e, "Q")
		e.scr.exTranscript = nil
		drive(e, "recover "+r+"\r")
		got := strings.Join(e.scr.exTranscript, "\n")
		for _, want := range []string{olderRecoveryMsg, otherRecoveryMsg, d351Recovered} {
			if !strings.Contains(got, want) {
				t.Errorf("ex transcript missing %q:\n%s", want, got)
			}
		}
		if strings.Index(got, otherRecoveryMsg) > strings.Index(got, d351Recovered) {
			t.Errorf("status before the notices:\n%s", got)
		}
	})
}

// TestRecoverByPathNoNoticeD351: a recovery file named by its path (D353)
// is the only one looked at, so there are no notices about the others.
func TestRecoverByPathNoNoticeD351(t *testing.T) {
	r, rec := d351Setup(t, 2, 1)
	e := d351Engine(t, rec)
	if err := e.Recover(filepath.Join(rec, "recover.r.txt.a")); err != nil {
		t.Fatal(err)
	}
	if len(e.recoverMsgs) != 0 || len(e.msgQueue) != 0 {
		t.Fatalf("notices %v %v", e.recoverMsgs, e.msgQueue)
	}
	if e.scr.name != r {
		t.Fatalf("name = %q", e.scr.name)
	}
}
