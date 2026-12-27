package buffer

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"
	"unsafe"
)

// Image is the content of a line in the small form the store, the undo log
// and the registers keep it in. A []rune takes four bytes a character, which
// for a change to every line of a large file, held once as it was and once as
// it is, came to 20 times the size of the file. An Image takes one byte a
// character when every rune is below U+0100, two when every rune is below
// U+10000 and four otherwise, and an unedited line of the file takes none:
// its Image only says which line of the original it is. Every rune value
// survives, valid or not.
//
// An Image is one pointer, to its bytes: a header, which is a uvarint of the
// form in the low two bits and the number of runes above them (for formLine
// the number of the original line instead), and then the text. The images a
// Packer makes lie one after another in chunks it allocates. A chunk holds no
// pointers, so the garbage collector never looks inside one however many
// lines there are, and it is freed when no Image points into it any more.
// Held as strings instead, the lines of a large file cost 16 bytes more each
// and an object each to be marked.
//
// An Image is immutable, and copying one shares its text. The zero Image is
// an empty line. One that names an original line means something only to the
// store it came from (LineStore.Image, LineStore.Runes). Two Images of the
// same text need not be ==.
type Image struct{ p *byte }

const (
	formBytes = iota // one byte a rune
	formPairs        // two, little-endian
	formQuads        // four, little-endian
	formLine         // an unedited line of the original
)

// width is how many bytes a rune takes in form.
func width(form int) int { return 1 << form }

// header returns the form and the count of a non-zero im, and where its text
// begins.
func (im Image) header() (form int, n uint64, text unsafe.Pointer) {
	p := unsafe.Pointer(im.p)
	c := *im.p
	n = uint64(c & 0x7f)
	for shift := 7; c >= 0x80; shift += 7 {
		p = unsafe.Add(p, 1)
		c = *(*byte)(p)
		n |= uint64(c&0x7f) << shift
	}
	// An Image with no text (formLine) can end its chunk: p must not be moved
	// past it, or it would point at whatever comes next.
	if form = int(n & 3); form != formLine {
		p = unsafe.Add(p, 1)
	}
	return form, n >> 2, p
}

// original returns the 0-based original line im stands for, if it does.
func (im Image) original() (oln int64, ok bool) {
	if im.p == nil {
		return 0, false
	}
	form, n, _ := im.header()
	return int64(n), form == formLine
}

// bytes returns the form of an Image that holds its own text, and the text,
// which must not be written to.
func (im Image) bytes() (form int, b []byte) {
	if im.p == nil {
		return formBytes, nil
	}
	form, n, text := im.header()
	return form, unsafe.Slice((*byte)(text), int(n)*width(form))
}

// Len returns how many runes an Image that holds its own text has.
func (im Image) Len() int {
	if im.p == nil {
		return 0
	}
	_, n, _ := im.header()
	return int(n)
}

// Unpack returns the runes of an Image that holds its own text (Pack,
// LineStore.Own), in a new slice.
func (im Image) Unpack() []rune {
	line := make([]rune, im.Len())
	im.unpackInto(line)
	return line
}

// String returns the text for a message of a test or a debugger. An Image that
// names an original line does not know its text.
func (im Image) String() string {
	if oln, ok := im.original(); ok {
		return fmt.Sprintf("<line %d of the file>", oln+1)
	}
	return string(im.Unpack())
}

// unpackInto writes the runes of im to line, which is im.Len() long.
func (im Image) unpackInto(line []rune) {
	switch form, b := im.bytes(); form {
	case formBytes:
		for i, c := range b[:len(line)] {
			line[i] = rune(c)
		}
	case formPairs:
		for i := range line {
			line[i] = rune(binary.LittleEndian.Uint16(b[2*i:]))
		}
	default:
		for i := range line {
			line[i] = rune(binary.LittleEndian.Uint32(b[4*i:]))
		}
	}
}

// AppendTo appends the file bytes of an Image that holds its own text to dst
// (see AppendEncoded).
func (im Image) AppendTo(dst []byte) []byte {
	form, b := im.bytes()
	if form == formBytes && isASCII(b) {
		return append(dst, b...)
	}
	for w := width(form); len(b) > 0; b = b[w:] {
		var r rune
		switch form {
		case formBytes:
			r = rune(b[0])
		case formPairs:
			r = rune(binary.LittleEndian.Uint16(b))
		default:
			r = rune(binary.LittleEndian.Uint32(b))
		}
		dst = appendRune(dst, r)
	}
	return dst
}

// A Packer makes Images. The zero Packer is ready to use, and a nil one gives
// each Image an allocation of its own.
type Packer struct {
	chunk []byte // the part of the newest chunk not handed out yet
	size  int    // the length of the newest chunk
}

// Chunks double in length up to packChunkMax. An Image keeps its whole chunk,
// so that is also the most one short line kept from a large change can cost.
const (
	packChunkMin = 512
	packChunkMax = 32 << 10
)

// room returns n bytes to be filled with one Image.
func (a *Packer) room(n int) []byte {
	if a == nil {
		return make([]byte, n)
	}
	if n > len(a.chunk) {
		if n > packChunkMax/8 {
			return make([]byte, n) // the rest of the chunk is still good
		}
		a.size = min(max(2*a.size, packChunkMin, 8*n), packChunkMax)
		a.chunk = make([]byte, a.size)
	}
	b := a.chunk[:n:n]
	a.chunk = a.chunk[n:]
	return b
}

// start returns room for an Image of n runes in form, with its header
// written, and the part of it that is for the text.
func (a *Packer) start(form, n int) (im Image, text []byte) {
	h := uint64(n)<<2 | uint64(form)
	size := n * width(form)
	b := a.room(uvarintLen(h) + size)
	binary.PutUvarint(b, h)
	return Image{&b[0]}, b[len(b)-size:]
}

func uvarintLen(v uint64) int {
	n := 1
	for ; v >= 0x80; v >>= 7 {
		n++
	}
	return n
}

// line returns the Image of an unedited original line.
func (a *Packer) line(oln int64) Image {
	h := uint64(oln)<<2 | formLine
	b := a.room(uvarintLen(h))
	binary.PutUvarint(b, h)
	return Image{&b[0]}
}

// Pack returns line as an Image that holds its own text.
func (a *Packer) Pack(line []rune) Image {
	if len(line) == 0 {
		return Image{}
	}
	var all uint32
	for _, r := range line {
		all |= uint32(r)
	}
	switch {
	case all >= 1<<16:
		im, b := a.start(formQuads, len(line))
		for i, r := range line {
			binary.LittleEndian.PutUint32(b[4*i:], uint32(r))
		}
		return im
	case all >= 1<<8:
		im, b := a.start(formPairs, len(line))
		for i, r := range line {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(r))
		}
		return im
	default:
		im, b := a.start(formBytes, len(line))
		for i, r := range line {
			b[i] = byte(r)
		}
		return im
	}
}

// PackBytes returns the line that the file bytes b are, as DecodeBytes
// reads them.
func (a *Packer) PackBytes(b []byte) Image {
	if len(b) == 0 {
		return Image{}
	}
	if !isASCII(b) {
		return a.Pack(DecodeBytes(b))
	}
	im, text := a.start(formBytes, len(b))
	copy(text, b)
	return im
}

// Pack returns line as an Image that shares memory with no other.
func Pack(line []rune) Image { return (*Packer)(nil).Pack(line) }

func isASCII(b []byte) bool {
	for ; len(b) >= 8; b = b[8:] {
		if binary.LittleEndian.Uint64(b)&0x8080808080808080 != 0 {
			return false
		}
	}
	for _, c := range b {
		if c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
