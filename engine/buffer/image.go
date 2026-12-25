package buffer

import (
	"encoding/binary"
	"strings"
	"unicode/utf8"
)

// Image is the content of a line in the small form the store and the undo log
// keep it in. A []rune takes four bytes a character, which for a change to
// every line of a large file, held once as it was and once as it is, came to
// 20 times the size of the file. An Image takes one byte a character when
// every rune is below U+0100, two when every rune is below U+10000 and four
// otherwise, and an unedited line of the file takes none: its Image only says
// which line of the original it is. Every rune value survives, valid or not.
//
// An Image is immutable, and copying one shares its text. The zero Image is
// an empty line. One that names an original line means something only to the
// store it came from (LineStore.Image, LineStore.Runes).
type Image struct {
	text string
	form int64 // formBytes, formPairs, formQuads, or n > 0: original line n-1
}

const (
	formBytes = 0
	formPairs = -1
	formQuads = -2
)

func originalImage(oln int64) Image { return Image{form: oln + 1} }

// original returns the 0-based original line im stands for, if it does.
func (im Image) original() (oln int64, ok bool) { return im.form - 1, im.form > 0 }

// Pack returns line as an Image of its own.
func Pack(line []rune) Image {
	var all uint32
	for _, r := range line {
		all |= uint32(r)
	}
	form, width := int64(formBytes), 1
	switch {
	case all >= 1<<16:
		form, width = formQuads, 4
	case all >= 1<<8:
		form, width = formPairs, 2
	}
	n := len(line) * width
	if n == 0 {
		return Image{}
	}
	// Each piece is put together on the stack, which for most lines is the
	// whole line.
	var buf [256]byte
	if n <= len(buf) {
		return Image{text: string(packInto(&buf, line, form)), form: form}
	}
	var b strings.Builder
	b.Grow(n)
	for piece := len(buf) / width; len(line) > 0; {
		k := min(piece, len(line))
		b.Write(packInto(&buf, line[:k], form))
		line = line[k:]
	}
	return Image{text: b.String(), form: form}
}

// PackBytes returns the line that the file bytes b are, as DecodeBytes
// reads them.
func PackBytes(b []byte) Image {
	if !isASCII(b) {
		return Pack(DecodeBytes(b))
	}
	return Image{text: string(b)}
}

// PackString is PackBytes for a string, which the Image may share.
func PackString(s string) Image {
	if !isASCII(s) {
		return Pack(DecodeString(s))
	}
	return Image{text: s}
}

func isASCII[T string | []byte](s T) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// packInto writes line to buf, which has room for it, and returns the part
// of buf it took.
func packInto(buf *[256]byte, line []rune, form int64) []byte {
	switch form {
	case formBytes:
		for i, r := range line {
			buf[i] = byte(r)
		}
		return buf[:len(line)]
	case formPairs:
		for i, r := range line {
			binary.LittleEndian.PutUint16(buf[2*i:], uint16(r))
		}
		return buf[:2*len(line)]
	default:
		for i, r := range line {
			binary.LittleEndian.PutUint32(buf[4*i:], uint32(r))
		}
		return buf[:4*len(line)]
	}
}

// Unpack returns the runes of an Image that holds its own text (Pack,
// LineStore.Own), in a new slice.
func (im Image) Unpack() []rune {
	s := im.text
	switch im.form {
	case formBytes:
		line := make([]rune, len(s))
		for i := range line {
			line[i] = rune(s[i])
		}
		return line
	case formPairs:
		line := make([]rune, len(s)/2)
		for i := range line {
			line[i] = rune(s[2*i]) | rune(s[2*i+1])<<8
		}
		return line
	default:
		line := make([]rune, len(s)/4)
		for i := range line {
			line[i] = rune(s[4*i]) | rune(s[4*i+1])<<8 | rune(s[4*i+2])<<16 | rune(s[4*i+3])<<24
		}
		return line
	}
}
