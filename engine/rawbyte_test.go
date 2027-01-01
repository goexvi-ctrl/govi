package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"govi/engine/buffer"
)

// D243: a file that is not valid UTF-8 must be written back byte for byte, as
// nvi does (ex/ex_write.c ex_writefp writes each line's stored bytes). Invalid
// bytes are held as raw-byte runes (engine/buffer/rawbyte.go).

// highBytes returns every byte 0x80..0xFF, a line of raw bytes on its own.
func highBytes() []byte {
	b := make([]byte, 0, 128)
	for c := 0x80; c <= 0xFF; c++ {
		b = append(b, byte(c))
	}
	return b
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// rawFixture mixes valid UTF-8, Latin-1 and every high byte.
func rawFixture() []byte {
	var b bytes.Buffer
	b.WriteString("caf\xe9\n")
	b.WriteString("x\n")
	b.WriteString("a\x80b\xffc é日\n")
	b.Write(highBytes())
	b.WriteString("\n\xed\xa0\x80\xf4\x8f\xbf\xbf\xc0\n")
	return b.Bytes()
}

func TestRawBytesPlainWriteIsLossless(t *testing.T) {
	in := rawFixture()
	e, _, path := newTestEngine(t, string(in))
	out := filepath.Join(filepath.Dir(path), "o.txt")
	if err := e.exExecute("w " + out); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, out); !bytes.Equal(got, in) {
		t.Fatalf(":w o.txt changed the bytes:\n got %q\nwant %q", got, in)
	}
	// A partial range goes through writeRange.
	out2 := filepath.Join(filepath.Dir(path), "o2.txt")
	if err := e.exExecute("3,4w " + out2); err != nil {
		t.Fatal(err)
	}
	want := append([]byte("a\x80b\xffc é日\n"), highBytes()...)
	want = append(want, '\n')
	if got := readBytes(t, out2); !bytes.Equal(got, want) {
		t.Fatalf(":3,4w changed the bytes:\n got %q\nwant %q", got, want)
	}
	// An append write too.
	if err := e.exExecute("1w >> " + out2); err != nil {
		t.Fatal(err)
	}
	want = append(want, "caf\xe9\n"...)
	if got := readBytes(t, out2); !bytes.Equal(got, want) {
		t.Fatalf(":1w >> changed the bytes:\n got %q\nwant %q", got, want)
	}
}

// The D243 repro: jx:w keeps line 1's Latin-1 byte.
func TestRawBytesEditOtherLine(t *testing.T) {
	e, _, path := newTestEngine(t, "caf\xe9\nx\n")
	drive(e, "jx")
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	if got, want := readBytes(t, path), []byte("caf\xe9\n\n"); !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Edits next to and on raw bytes: each raw byte is one character.
func TestRawBytesEditSameLine(t *testing.T) {
	cases := []struct {
		name, keys string
		want       string
	}{
		{"insert before", "3lix\x1b", "a\x80bx\xffc\n"},
		{"insert after", "3lax\x1b", "a\x80b\xffxc\n"},
		{"delete raw byte", "lx", "ab\xffc\n"},
		{"replace raw byte", "3lrZ", "a\x80bZc\n"},
		{"delete word around", "$x", "a\x80b\xff\n"},
		{"yank put", "lyl$p", "a\x80b\xffc\x80\n"},
		{"swap case", "~~~~~", "A\x80B\xffC\n"},
		{"join", "yypkJ", "a\x80b\xffc a\x80b\xffc\n"},
		{"substitute", ":s/b/BB/\r", "a\x80BB\xffc\n"},
	}
	for _, c := range cases {
		e, _, path := newTestEngine(t, "a\x80b\xffc\n")
		drive(e, c.keys)
		if err := e.exExecute("w"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := readBytes(t, path); string(got) != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// The user's examples: "A\x82C" (a continuation byte with no lead) and
// "\xc7B" (a lead byte whose continuation is missing). Only the bytes an edit
// changes may change; the rest of each line, and every other line, keep their
// bytes exactly.
func TestRawBytesUserExamples(t *testing.T) {
	const in = "A\x82C\n\xc7B\nend\n"
	cases := []struct{ name, keys, want string }{
		{"no edit", "", in},
		{"other line", "Gx", "A\x82C\n\xc7B\nnd\n"},
		{"end of line 1", "$x", "A\x82\n\xc7B\nend\n"},
		{"start of line 1", "0iZ\x1b", "ZA\x82C\n\xc7B\nend\n"},
		{"append to line 1", "AZ\x1b", "A\x82CZ\n\xc7B\nend\n"},
		{"case of line 1", "0~~~", "a\x82c\n\xc7B\nend\n"},
		{"after the lead byte", "j0aZ\x1b", "A\x82C\n\xc7ZB\nend\n"},
		{"append to line 2", "j$aZ\x1b", "A\x82C\n\xc7BZ\nend\n"},
		{"replace B", "j$rQ", "A\x82C\n\xc7Q\nend\n"},
		{"delete the lead byte", "j0x", "A\x82C\nB\nend\n"},
		{"join", "J", "A\x82C \xc7B\nend\n"},
		{"copy line", "jyyp", "A\x82C\n\xc7B\n\xc7B\nend\n"},
		{"substitute", ":%s/B/b/\r", "A\x82C\n\xc7b\nend\n"},
		{"undo", "0lxj0x$aZ\x1bu", "AC\nB\nend\n"},
	}
	for _, c := range cases {
		e, _, path := newTestEngine(t, in)
		drive(e, c.keys)
		if err := e.exExecute("w!"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := readBytes(t, path); string(got) != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// Deleting the B of "\xc7B\x82" leaves \xc7\x82: exactly the bytes the
	// edit leaves, even though they now happen to form a valid sequence.
	e, _, path := newTestEngine(t, "\xc7B\x82\n")
	drive(e, "lx")
	if err := e.exExecute("w!"); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, path); string(got) != "\xc7\x82\n" {
		t.Errorf("delete between raw bytes: got %q, want %q", got, "\xc7\x82\n")
	}
}

// :r of a binary file inserts its bytes unchanged.
func TestRawBytesReadFile(t *testing.T) {
	e, _, path := newTestEngine(t, "top\n")
	bin := filepath.Join(filepath.Dir(path), "bin")
	data := make([]byte, 0, 300)
	for c := 0; c < 256; c++ {
		if c != '\n' {
			data = append(data, byte(c))
		}
	}
	data = append(data, '\n')
	data = append(data, highBytes()...)
	data = append(data, '\n')
	if err := os.WriteFile(bin, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("r " + bin); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	want := append([]byte("top\n"), data...)
	if got := readBytes(t, path); !bytes.Equal(got, want) {
		t.Fatalf(":r binary:\n got %q\nwant %q", got, want)
	}
}

// A filter passes raw bytes to the command and back.
func TestRawBytesFilter(t *testing.T) {
	in := rawFixture()
	e, _, path := newTestEngine(t, string(in))
	if err := e.exExecute("%!cat"); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, path); !bytes.Equal(got, in) {
		t.Fatalf(":%%!cat:\n got %q\nwant %q", got, in)
	}
	// :w !cmd sends the bytes, :r !cmd reads them.
	out := filepath.Join(filepath.Dir(path), "piped")
	if err := e.exExecute("w !cat > " + out); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, out); !bytes.Equal(got, in) {
		t.Fatalf(":w !cat:\n got %q\nwant %q", got, in)
	}
	e2, _, path2 := newTestEngine(t, "top\n")
	if err := e2.exExecute("r !printf 'caf\\351\\n\\377\\n'"); err != nil {
		t.Fatal(err)
	}
	if err := e2.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	if got, want := readBytes(t, path2), []byte("top\ncaf\xe9\n\xff\n"); !bytes.Equal(got, want) {
		t.Fatalf(":r !printf: got %q, want %q", got, want)
	}
}

// The recovery file keeps raw bytes, and recovering restores them.
func TestRawBytesRecovery(t *testing.T) {
	e, path, _ := newRecEngine(t, "caf\xe9\nx\n")
	drive(e, "jx")
	e.SyncRecovery()
	rec, err := parseRecovery(e.scr.recoverPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.lines) != 2 || string(buffer.EncodeRunes(rec.lines[0])) != "caf\xe9" {
		t.Fatalf("recovered lines %q", rec.lines)
	}
	crash(e)
	e2 := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e2)
	e2.exExecute("set recdir=" + filepath.Dir(e.scr.recoverPath))
	if err := e2.Recover(path); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(filepath.Dir(path), "rec.txt")
	if err := e2.exExecute("w " + out); err != nil {
		t.Fatal(err)
	}
	if got, want := readBytes(t, out), []byte("caf\xe9\n\n"); !bytes.Equal(got, want) {
		t.Fatalf("recovered write: got %q, want %q", got, want)
	}
}

// Raw bytes display as \xNN (nvi common/key.c v_key_name), four columns wide,
// in the screen, :list and :print.
func TestRawBytesDisplay(t *testing.T) {
	e, _, _ := newTestEngine(t, "caf\xe9!\n")
	dl := e.scr.displayLine(1)
	var cells []rune
	for _, c := range DisplayCells(dl) {
		cells = append(cells, c.Rune)
	}
	if string(cells) != `caf\xe9!` {
		t.Fatalf("cells %q", string(cells))
	}
	if w := DisplayLineWidth(dl); w != 8 {
		t.Fatalf("width %d, want 8", w)
	}
	drive(e, "$")
	if col := e.scr.displayCursorColOf(1, e.scr.cursor.Col); col != 7 {
		t.Fatalf("cursor on ! at display col %d, want 7", col)
	}
	drive(e, "h")
	if col := e.scr.displayCursorColOf(1, e.scr.cursor.Col); col != 6 {
		t.Fatalf("cursor on raw byte at display col %d, want 6 (last cell)", col)
	}
	if got := FormatListLine(e.scr.lineRunes(1)); got != `caf\xe9!$` {
		t.Fatalf(":list %q", got)
	}
	if got := FormatRawBytes(e.scr.lineRunes(1)); got != `caf\xe9!` {
		t.Fatalf(":print %q", got)
	}
}

// Search and regex still work on the valid text around raw bytes.
func TestRawBytesSearch(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\xe9b\ncaf\xe9 x\n")
	drive(e, "/f. x\r")
	if c := e.cursor(); c.Line != 2 || c.Col != 2 {
		t.Fatalf("/f. x: cursor %v, want line 2 col 2", c)
	}
	drive(e, "gg/a[^b]b\r")
	if c := e.cursor(); c.Line != 1 || c.Col != 0 {
		t.Fatalf("/a[^b]b: cursor %v, want line 1 col 0", c)
	}
}

// Raw-byte runes are valid Unicode, so the :gui session file (JSON) carries
// them through the buffer text, registers and undo history unchanged.
func TestRawBytesSessionHandoff(t *testing.T) {
	e, path := newSessionEngine(t, "caf\xe9\nx\n")
	drive(e, "\"ayyjx")
	file := filepath.Join(t.TempDir(), "session.json")
	if err := e.WriteSession(file); err != nil {
		t.Fatal(err)
	}
	s, err := ReadSession(file)
	if err != nil {
		t.Fatal(err)
	}
	e.releaseLocks() // as :gui does before the handoff
	got := receive(t, s, 0, path)
	drive(got, "\"ap") // the yanked line, from the restored register a
	out := filepath.Join(filepath.Dir(path), "o.txt")
	if err := got.exExecute("w " + out); err != nil {
		t.Fatal(err)
	}
	if b, want := readBytes(t, out), []byte("caf\xe9\n\ncaf\xe9\n"); !bytes.Equal(b, want) {
		t.Fatalf("after handoff + p: got %q, want %q", b, want)
	}
	drive(got, "u.") // undo the put, then the x (nvi: . repeats the undo)
	if err := got.exExecute("w! " + out); err != nil {
		t.Fatal(err)
	}
	if b, want := readBytes(t, out), []byte("caf\xe9\nx\n"); !bytes.Equal(b, want) {
		t.Fatalf("after handoff + uu: got %q, want %q", b, want)
	}
}
