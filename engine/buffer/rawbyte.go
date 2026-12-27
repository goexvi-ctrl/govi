package buffer

import "unicode/utf8"

// Raw bytes. govi holds buffer text as runes, but a file need not be valid
// UTF-8 (a Latin-1 file, a binary). nvi keeps a line's bytes verbatim and
// writes them back unchanged (ex/ex_write.c ex_writefp: db_get + INT2FILE +
// fwrite), so a plain :w never alters bytes the user did not edit. govi gets
// the same lossless round trip with a "surrogate escape" style mapping at every
// place text crosses between bytes and runes (file read/write, :r, filters,
// :w !cmd, recovery files):
//
//   - decoding maps each byte b that is not part of a valid UTF-8 sequence to
//     the rune RawByteBase+b, one rune per byte;
//   - encoding maps such a rune back to the single byte b.
//
// The reserved runes are the last 128 code points, U+10FF80..U+10FFFF
// (Supplementary Private Use Area-B). Unlike UTF-16 surrogates they are valid
// Unicode scalar values, so they survive Go string conversion, registers, undo
// and the JSON session handoff unchanged. To keep the mapping lossless, a valid
// UTF-8 sequence that decodes INTO the reserved range is escaped byte by byte
// as well (it is F4 8F BE xx / F4 8F BF xx), so a reserved rune in the buffer
// always stands for exactly one raw byte.

// RawByteBase is added to a raw byte value (0x80..0xFF) to form its rune.
const RawByteBase rune = 0x10FF00

// rawByteMin is the first reserved rune (raw byte 0x80).
const rawByteMin = RawByteBase + 0x80

// RawByte reports whether r stands for a raw (undecodable) byte, and which.
func RawByte(r rune) (byte, bool) {
	if r >= rawByteMin && r <= RawByteBase+0xFF {
		return byte(r - RawByteBase), true
	}
	return 0, false
}

// DecodeBytes converts file bytes to buffer runes, mapping every byte that is
// not valid UTF-8 (and every byte of a sequence that decodes into the reserved
// range) to its raw-byte rune. EncodeRunes(DecodeBytes(b)) == b for any b.
func DecodeBytes(b []byte) []rune {
	return decode(nil, b)
}

// decode is DecodeBytes with the memory for the runes from slab.
func decode(slab *runeSlab, b []byte) []rune {
	if isASCII(b) {
		out := slab.room(len(b))
		for i, c := range b[:len(out)] {
			out[i] = rune(c)
		}
		return out
	}
	// The room is what a line takes that has no reserved rune in it.
	out := slab.room(utf8.RuneCount(b))[:0]
	for i := 0; i < len(b); {
		c := b[i]
		if c < utf8.RuneSelf {
			out = append(out, rune(c))
			i++
			continue
		}
		// b[i:] is non-empty, so n >= 1; an invalid byte gives (RuneError, 1).
		r, n := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && n == 1 || r >= rawByteMin {
			for k := 0; k < n; k++ {
				out = append(out, RawByteBase+rune(b[i+k]))
			}
			i += n
			continue
		}
		out = append(out, r)
		i += n
	}
	return out
}

// DecodeString is DecodeBytes for a string holding file bytes (e.g. the output
// of a shell command).
func DecodeString(s string) []rune {
	return DecodeBytes([]byte(s))
}

// AppendEncoded appends the file bytes for runes to dst: UTF-8, except that a
// raw-byte rune becomes its single byte.
func AppendEncoded(dst []byte, runes []rune) []byte {
	for _, r := range runes {
		dst = appendRune(dst, r)
	}
	return dst
}

func appendRune(dst []byte, r rune) []byte {
	if r < utf8.RuneSelf {
		return append(dst, byte(r))
	}
	if c, ok := RawByte(r); ok {
		return append(dst, c)
	}
	return utf8.AppendRune(dst, r)
}

// EncodeRunes returns the file bytes for runes (see AppendEncoded).
func EncodeRunes(runes []rune) []byte {
	return AppendEncoded(make([]byte, 0, len(runes)), runes)
}

// EncodeString is EncodeRunes as a string (which may hold invalid UTF-8),
// for text handed to a shell command.
func EncodeString(runes []rune) string {
	return string(EncodeRunes(runes))
}
