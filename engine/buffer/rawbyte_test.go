package buffer

import (
	"bytes"
	"math/rand/v2"
	"testing"
	"unicode/utf8"
)

// TestRawByteEveryHighByte: each byte 0x80..0xFF on its own is invalid UTF-8,
// decodes to exactly one raw-byte rune, and encodes back to itself.
func TestRawByteEveryHighByte(t *testing.T) {
	for b := 0x80; b <= 0xFF; b++ {
		in := []byte{'a', byte(b), 'z'}
		r := DecodeBytes(in)
		if len(r) != 3 || r[0] != 'a' || r[2] != 'z' {
			t.Fatalf("byte %#x: decoded %U", b, r)
		}
		if c, ok := RawByte(r[1]); !ok || c != byte(b) {
			t.Fatalf("byte %#x: middle rune %U is not raw byte %#x", b, r[1], b)
		}
		if out := EncodeRunes(r); !bytes.Equal(out, in) {
			t.Fatalf("byte %#x: round trip %q -> %q", b, in, out)
		}
	}
}

// TestRawByteRoundTrip covers mixed valid/invalid input, including the cases
// that must be escaped although some of their bytes look like UTF-8.
func TestRawByteRoundTrip(t *testing.T) {
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	cases := []struct {
		name string
		in   []byte
		want []rune // nil: only check the round trip
	}{
		{"latin1", []byte("caf\xe9"), []rune{'c', 'a', 'f', RawByteBase + 0xe9}},
		{"valid", []byte("café 日\U0001F600"), []rune("café 日\U0001F600")},
		{"mixed", []byte("a\x80b\xffcé"), []rune{'a', RawByteBase + 0x80, 'b', RawByteBase + 0xff, 'c', 0xe9}},
		{"truncated", []byte("x\xe6\x97"), []rune{'x', RawByteBase + 0xe6, RawByteBase + 0x97}},
		{"surrogate", []byte("\xed\xa0\x80"), []rune{RawByteBase + 0xed, RawByteBase + 0xa0, RawByteBase + 0x80}},
		{"overlong", []byte("\xc0\xaf"), []rune{RawByteBase + 0xc0, RawByteBase + 0xaf}},
		// A valid sequence for a reserved rune (U+10FF80, U+10FFFF) is escaped
		// byte by byte, or writing it would emit a single byte.
		{"reserved", []byte("\xf4\x8f\xbe\x80|\xf4\x8f\xbf\xbf"), []rune{
			RawByteBase + 0xf4, RawByteBase + 0x8f, RawByteBase + 0xbe, RawByteBase + 0x80, '|',
			RawByteBase + 0xf4, RawByteBase + 0x8f, RawByteBase + 0xbf, RawByteBase + 0xbf}},
		// The code point just below the reserved range is ordinary text.
		{"below", []byte("\xf4\x8f\xbd\xbf"), []rune{0x10FF7F}},
		{"all", all, nil},
	}
	for _, c := range cases {
		r := DecodeBytes(c.in)
		if c.want != nil && string(r) != string(c.want) {
			t.Errorf("%s: DecodeBytes(%q) = %U, want %U", c.name, c.in, r, c.want)
		}
		if out := EncodeRunes(r); !bytes.Equal(out, c.in) {
			t.Errorf("%s: round trip %q -> %q", c.name, c.in, out)
		}
		if s := EncodeString(DecodeString(string(c.in))); s != string(c.in) {
			t.Errorf("%s: string round trip %q -> %q", c.name, c.in, s)
		}
	}
}

// TestRawByteRandom round-trips random byte strings biased toward high bytes.
func TestRawByteRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 5000; i++ {
		in := make([]byte, rng.IntN(40))
		for j := range in {
			if rng.IntN(3) == 0 {
				in[j] = byte(rng.IntN(0x80))
			} else {
				in[j] = byte(0x80 + rng.IntN(0x80))
			}
		}
		if out := EncodeRunes(DecodeBytes(in)); !bytes.Equal(out, in) {
			t.Fatalf("round trip %q -> %q", in, out)
		}
	}
}

// TestRawByteStringConversion: raw-byte runes are valid scalar values, so
// they survive Go string conversion (registers, undo, session JSON).
func TestRawByteStringConversion(t *testing.T) {
	for b := 0x80; b <= 0xFF; b++ {
		r := RawByteBase + rune(b)
		if !utf8.ValidRune(r) {
			t.Fatalf("%U is not a valid rune", r)
		}
		if got := []rune(string([]rune{r})); len(got) != 1 || got[0] != r {
			t.Fatalf("%U lost in string conversion: %U", r, got)
		}
	}
}

// TestPagedKeepsRawBytes: lines read from a paged original carry raw-byte
// runes, and encoding the lines reproduces the file.
func TestPagedKeepsRawBytes(t *testing.T) {
	in := []byte("caf\xe9\nx\na\x80b\xffc\n\xfe\xff\n")
	p := NewPagedBytes(in)
	var out []byte
	for i := int64(1); i <= p.Lines(); i++ {
		ln, err := p.Get(i)
		if err != nil {
			t.Fatal(err)
		}
		out = AppendEncoded(out, ln)
		out = append(out, '\n')
	}
	if !bytes.Equal(out, in) {
		t.Fatalf("paged round trip %q -> %q", in, out)
	}
}
