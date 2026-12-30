package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression tests for D456 and D347: commands that write, insert or delete no
// line leave the modified flag, the recovery file and the undo direction alone
// (nvi sets F_MODIFIED, calls rcv_init and clears F_UNDO in db_set/db_append/
// db_insert/db_delete and log_line, not in the commands).

func hasRecoveryFile(recdir string) bool {
	m, _ := filepath.Glob(filepath.Join(recdir, "recover.*"))
	return len(m) > 0
}

func TestNoopCommandsStayUnmodified(t *testing.T) {
	emptyFile := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(emptyFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		file string
		keys string
	}{
		{"s-nomatch-line2", "hello\nworld\n", "j:s/h/j/\r"},
		{"pct-s-nomatch", "hello\nworld\n", ":%s/zzz/y/\r"},
		{"g-nomatch-d", "hello\nworld\n", ":g/zzz/d\r"},
		{"g-p", "hello\nworld\n", ":g/h/p\r\r"},
		{"v-p", "hello\nworld\n", ":v/./p\r"},
		{"g-inner-s-fails", "hello\nworld\n", ":g/o/s/zzz/j/\r"},
		{"s-c-all-n", "hello\nworld\n", ":%s/l/X/gc\rnnn"},
		{"s-c-q", "hello\nworld\n", ":%s/l/X/gc\rq"},
		{"amp-nomatch", "hello\nworld\n", ":s/zzz/y/\r&"},
		{"gamp-nomatch", "hello\nworld\n", ":s/zzz/y/\rg&"},
		{"colon-amp-nomatch", "hello\nworld\n", ":s/zzz/y/\r:&\r"},
		{"tilde-nomatch", "hello\nworld\n", ":s/zzz/y/\r:~\r"},
		{"shift-r-empty-ex", "\nhello\n", ":1>\r"},
		{"shift-r-empty-vi", "\nhello\n", ">>"},
		{"shift-l-unind-ex", "hello\nworld\n", ":1<\r"},
		{"shift-l-unind-vi", "hello\nworld\n", "<<"},
		{"j-last-line-ex", "hello\nworld\n", ":2j\r"},
		{"j-last-line-vi", "hello\nworld\n", "jJ"},
		{"11j-empty", "\nhello\n", ":1,1j\r"},
		{"tilde-digits", "123\nworld\n", "~"},
		{"tilde-3digits", "123\nworld\n", "3~"},
		{"tildeop-word-digits", "123\nworld\n", ":set tildeop\r~w"},
		{"tildeop-line-digits", "123\nworld\n", ":set tildeop\r~~"},
		{"r-esc", "hello\nworld\n", "r\x1b"},
		{"r-empty-file", "hello\nworld\n", ":r " + emptyFile + "\r"},
		{"a-empty", "hello\nworld\n", ":a\r.\r\r"},
		{"i-empty", "hello\nworld\n", ":i\r.\r\r"},
		{"g-s-w", "hello\nworld\n", ":g/h/s/h/j/|w\r"},
		{"filter-empty-file", "", "!!true\r"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, _, recdir := newRecEngine(t, tc.file)
			drive(e, tc.keys)
			if e.scr.dirty() {
				t.Fatalf("%s: dirty=true, want false", tc.name)
			}
			if hasRecoveryFile(recdir) {
				t.Fatalf("%s: recovery file created, want none", tc.name)
			}
			drive(e, ":f\r")
			if msg := msgOf(e); !strings.Contains(msg, "unmodified") {
				t.Fatalf("%s: :f = %q, want unmodified", tc.name, msg)
			}
			// The space ends the wait after a status line of two rows.
			drive(e, " :q\r")
			if !e.ShouldQuit() {
				t.Fatalf("%s: :q refused with %q", tc.name, msgOf(e))
			}
		})
	}
}

func TestNoopLikeCommandsThatModify(t *testing.T) {
	cases := []struct {
		name string
		file string
		keys string
	}{
		{"s-identical", "hello\nworld\n", ":s/h/h/\r"},
		{"g-inner-s-some", "hello\nworld\n", ":g/o/s/h/j/\r"},
		{"s-c-y-then-q", "hello\nworld\n", ":%s/l/X/gc\ryq"},
		{"x-u", "hello\nworld\n", "xu"},
		{"x-w-u", "hello\nworld\n", "x:w\ru"},
		{"x-w-U", "hello\nworld\n", "x:w\rU"},
		{"m-same-place", "hello\nworld\n", ":2m1\r"},
		{"11j-nonempty", "hello\nworld\n", ":1,1j\r"},
		{"12j-empty", "\n\n", ":1,2j\r"},
		{"filter-same", "hello\nworld\n", "!!cat\r"},
		{"i-esc", "hello\nworld\n", "i\x1b"},
		{"a-esc", "hello\nworld\n", "a\x1b"},
		{"I-esc", "hello\nworld\n", "I\x1b"},
		{"A-esc", "hello\nworld\n", "A\x1b"},
		{"R-esc", "hello\nworld\n", "R\x1b"},
		{"r-same", "hello\nworld\n", "rh"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, _, recdir := newRecEngine(t, tc.file)
			drive(e, tc.keys)
			if !e.scr.dirty() {
				t.Fatalf("%s: dirty=false, want true", tc.name)
			}
			if !hasRecoveryFile(recdir) {
				t.Fatalf("%s: no recovery file created", tc.name)
			}
			drive(e, ":f\r")
			if msg := msgOf(e); !strings.Contains(msg, ": modified:") {
				t.Fatalf("%s: :f = %q, want modified", tc.name, msg)
			}
			drive(e, ":q\r")
			if e.ShouldQuit() {
				t.Fatalf("%s: :q exited on modified buffer", tc.name)
			}
		})
	}
}

func TestNoopCommandsPreserveUndoAndDot(t *testing.T) {
	// A no-match :s or :g is not an undoable change: u rings the bell and
	// leaves the buffer unmodified.
	for _, tc := range []struct {
		name string
		keys string
	}{
		{"s-nomatch-u", ":s/zzz/y/\ru"},
		{"g-nomatch-u", ":g/zzz/d\ru"},
		{"g-nomatch-colon-u", ":g/zzz/d\r:u\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, recdir := newRecEngine(t, "hello\nworld\n")
			drive(e, tc.keys)
			if e.bells == 0 {
				t.Fatalf("%s: expected bell for nothing to undo", tc.name)
			}
			if e.scr.dirty() || hasRecoveryFile(recdir) {
				t.Fatalf("%s: dirty=%v rec=%v, want false", tc.name, e.scr.dirty(), hasRecoveryFile(recdir))
			}
		})
	}

	// No-op commands between xu and u must not flip the undo direction
	// (F_UNDO is cleared only by log_line in nvi), so the second u redoes x.
	for _, tc := range []struct {
		name string
		file string
		keys string
		want string
	}{
		{"xu-snomatch-u", "hello\nworld\n", "xu:s/zzz/y/\ru", "ello\nworld"},
		{"xu-gnomatch-u", "hello\nworld\n", "xu:g/zzz/d\ru", "ello\nworld"},
		{"xu-amp-u", "hello\nworld\n", "xu:s/zzz/y/\r&u", "ello\nworld"},
		{"xu-shl-u", "hello\nworld\n", "xu<<u", "ello\nworld"},
		{"xu-shr-empty-u", "\nhello\n", "jxuk>>u", "\nello"},
		{"xu-tilde-digits-u", "123\nworld\n", "xu~u", "23\nworld"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, _ := newRecEngine(t, tc.file)
			drive(e, tc.keys)
			if got := screenText(e.scr); got != tc.want {
				t.Fatalf("%s: text = %q, want %q", tc.name, got, tc.want)
			}
		})
	}

	// Dot preservation: :s/&/:g do not clobber dot, while << and ~ do (V_DOT).
	t.Run("dot-after-snomatch", func(t *testing.T) {
		e, _, _ := newRecEngine(t, "hello\nworld\n")
		drive(e, "x:s/zzz/y/\r&j.")
		if got := screenText(e.scr); got != "ello\norld" {
			t.Fatalf("text = %q, want %q", got, "ello\norld")
		}
	})
	t.Run("dot-after-shl-noop", func(t *testing.T) {
		e, _, _ := newRecEngine(t, "hello\nworld\n")
		drive(e, "x<<j.")
		if got := screenText(e.scr); got != "ello\nworld" {
			t.Fatalf("text = %q, want %q", got, "ello\nworld")
		}
	})
	t.Run("dot-after-tilde-noop", func(t *testing.T) {
		e, _, _ := newRecEngine(t, "123\nabc\n")
		drive(e, "x~j.")
		if got := screenText(e.scr); got != "23\naBc" {
			t.Fatalf("text = %q, want %q", got, "23\naBc")
		}
	})
	t.Run("U-after-gnomatch", func(t *testing.T) {
		e, _, _ := newRecEngine(t, "hello\nworld\n")
		drive(e, "x:g/zzz/d\rU")
		if got := screenText(e.scr); got != "hello\nworld" {
			t.Fatalf("text = %q, want %q", got, "hello\nworld")
		}
	})
}
