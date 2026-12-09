package engine

import (
	"fmt"
	"testing"
)

// bufNameChars are the characters nvi takes as a buffer name after '"' and
// @ in vi mode (vi/vi.c KEY: any key v_key returns): every character but
// <escape>, which cancels the command, ^C, which interrupts it, and ^V and
// ^Q, which quote the next key (^Q with the tty's flow control off, as
// govi's always is: D366). Each was checked against the nvi oracle
// (yank, delete, put and @); the two non-ASCII ones against a wide-character
// nvi's rules (the oracle is a byte build).
func bufNameChars() []rune {
	var rs []rune
	for r := rune(0); r < 0x80; r++ {
		switch r {
		case 0x1b, 0x03, 0x16, 0x11:
			continue
		}
		rs = append(rs, r)
	}
	return append(rs, 'é', 'É')
}

func bufKey(r rune) string {
	if r >= '1' && r <= '9' {
		return fmt.Sprintf("%q", r)
	}
	return fmt.Sprintf("%U", r)
}

// D287 / D303: every character nvi accepts names a buffer of its own, apart
// from the default buffer ('"' included), and an uppercase ASCII letter
// appends to its lowercase buffer.
func TestBufferNameEveryChar(t *testing.T) {
	const four = "one\ntwo\nthree\nfour\n"
	for _, r := range bufNameChars() {
		n := string(r)
		numbered := r >= '1' && r <= '9'
		t.Run(bufKey(r), func(t *testing.T) {
			// Yank, then a plain delete, which fills the default buffer
			// (digits are left to TestBufferNameDigits: the delete shifts
			// the numbered buffers).
			if !numbered {
				e, _, _ := newTestEngine(t, four)
				driveTerm(e, `"`+n+"yy"+"jdd"+`"`+n+"p")
				if got, want := bufText(e), "one\nthree\none\nfour"; got != want {
					t.Errorf("yank/put: got %q, want %q", got, want)
				}
			}

			// Delete into the buffer and put it at the end.
			e, _, _ := newTestEngine(t, four)
			driveTerm(e, "j\""+n+"dd"+"G"+"\""+n+"p")
			if got, want := bufText(e), "one\nthree\nfour\ntwo"; got != want {
				t.Errorf("delete/put: got %q, want %q", got, want)
			}

			// Execute the buffer: "x<newline>" deletes a character and
			// moves down. @@ and @* run the previous buffer instead.
			if r == '@' || r == '*' {
				return
			}
			e, _, _ = newTestEngine(t, "x\ntwo\nthree\nfour\n")
			driveTerm(e, `"`+n+"yy"+"j"+"@"+n)
			if got, want := bufText(e), "x\nwo\nthree\nfour"; got != want {
				t.Errorf("@: got %q, want %q", got, want)
			}
			if e.scr.cursor.Line != 3 || e.scr.msg != "" {
				t.Errorf("@: cursor %v msg %q, want line 3 and no message", e.scr.cursor, e.scr.msg)
			}

			// An empty buffer: the put fails with nvi's message.
			e, fe, _ := newTestEngine(t, four)
			driveTerm(e, `"`+n+"p")
			want := "Buffer " + keyDisplay(r) + " is empty"
			if !numbered && (e.scr.msg != want || fe.bells != 0) {
				t.Errorf("empty put: msg %q bells %d, want %q", e.scr.msg, fe.bells, want)
			}
		})
	}
}

// Digits name the numbered buffers.
func TestBufferNameDigits(t *testing.T) {
	for r := '1'; r <= '9'; r++ {
		e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
		driveTerm(e, `"`+string(r)+"yyj"+`"`+string(r)+"p")
		if got, want := bufText(e), "one\ntwo\none\nthree"; got != want {
			t.Errorf("%c: got %q, want %q", r, got, want)
		}
	}
	// A plain delete goes to buffer 1 and shifts 1 into 2.
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	driveTerm(e, "ddddG\"2p\"1p")
	if got, want := bufText(e), "three\none\ntwo"; got != want {
		t.Errorf("numbered shift: got %q, want %q", got, want)
	}
}

// An uppercase ASCII letter appends to the lowercase buffer, in vi and in
// the ex commands; any other character is a buffer of its own.
func TestBufferNameAppend(t *testing.T) {
	for r := 'a'; r <= 'z'; r++ {
		l, u := string(r), string(r-'a'+'A')
		e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
		driveTerm(e, `"`+l+"yyj\""+u+"yyG\""+l+"p")
		if got, want := bufText(e), "one\ntwo\nthree\none\ntwo"; got != want {
			t.Errorf("%s: vi append: got %q, want %q", u, got, want)
		}
		e, _, _ = newTestEngine(t, "one\ntwo\nthree\n")
		driveTerm(e, ":y "+l+"\rj:y "+u+"\rG:pu "+l+"\r")
		if got, want := bufText(e), "one\ntwo\nthree\none\ntwo"; got != want {
			t.Errorf("%s: ex append: got %q, want %q", u, got, want)
		}
	}
	// No folding outside ASCII.
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	driveTerm(e, "\"éyyj\"ÉyyG\"ép")
	if got, want := bufText(e), "one\ntwo\nthree\none"; got != want {
		t.Errorf("é/É: got %q, want %q", got, want)
	}
}

// The ex commands that take a buffer (:yank, :delete, :put, :@, :*) take
// the same names, a control character quoted with ^V; digits are not ex
// buffer names, '|' separates commands, and for :delete + - ^ # are flags.
func TestBufferNameEx(t *testing.T) {
	for _, r := range bufNameChars() {
		switch {
		case r >= '0' && r <= '9', r == '|', r == 0, r == '\r', r == '\n',
			r == 0x15, r == 0x17, r == '\b', r == 0x7f:
			continue
		}
		n := string(r)
		if r < 0x20 {
			n = "\x16" + n
		}
		t.Run(bufKey(r), func(t *testing.T) {
			e, _, _ := newTestEngine(t, "one\ntwo\nthree\nfour\n")
			driveTerm(e, ":y "+n+"\rj:pu "+n+"\r")
			if got, want := bufText(e), "one\ntwo\none\nthree\nfour"; got != want {
				t.Errorf(":y/:pu: got %q, want %q", got, want)
			}
			// :d into the buffer, then run it with :@.
			switch r {
			case '+', '-', '^', '#', ' ', '\t', '"', '@', '*':
				return
			}
			e, _, _ = newTestEngine(t, "one\ns/o/O/\nthree\n")
			driveTerm(e, ":2d "+n+"\r:1\r:@"+n+"\r")
			if got, want := bufText(e), "One\nthree"; got != want {
				t.Errorf(":d/:@: got %q, want %q", got, want)
			}
		})
	}
}

// The keys that end a buffer name without naming one, and ^V.
func TestBufferNameCancelAndQuote(t *testing.T) {
	cases := []struct{ name, keys, want, msg string }{
		// <escape> cancels; the next command runs as usual.
		{"esc", "\"\x1bdd", "two\nthree", ""},
		// A quoted <escape> cancels too (nvi KEY tests K_ESCAPE).
		{"^V esc", "\"\x16\x1bdd", "two\nthree", ""},
		// ^C interrupts.
		{"^C", "\"\x03dd", "two\nthree", ""},
		// A quoted ^C names buffer ^C.
		{"^V ^C", "\"\x16\x03yyjdd\"\x16\x03p", "one\nthree\none", ""},
		// ^V quotes the next key, which keeps its meaning: a second ^V
		// quotes again, so the name is the key after it.
		{"^V^V", "\"\x16\x16ayyjdd\"ap", "one\nthree\none", ""},
		{"^V a", "\"\x16ayyjdd\"ap", "one\nthree\none", ""},
		// '"' is a buffer of its own, not the default buffer.
		{"quote", "\"\"yyjdd\"\"p", "one\nthree\none", ""},
		{"quote empty", "yy\"\"p", "one\ntwo\nthree", "Buffer \" is empty"},
		// ^@ is a buffer of its own.
		{"nul", "\"\x00yyjdd\"\x00p", "one\nthree\none", ""},
		{"nul empty", "yy\"\x00p", "one\ntwo\nthree", "Buffer ^@ is empty"},
	}
	for _, c := range cases {
		e, fe, _ := newTestEngine(t, "one\ntwo\nthree\n")
		driveTerm(e, c.keys)
		if got := bufText(e); got != c.want || e.scr.msg != c.msg && c.name != "^C" {
			t.Errorf("%s: got %q msg %q, want %q msg %q", c.name, got, e.scr.msg, c.want, c.msg)
		}
		if c.name != "^C" && fe.bells != 0 {
			t.Errorf("%s: %d bells, want none", c.name, fe.bells)
		}
	}
}
