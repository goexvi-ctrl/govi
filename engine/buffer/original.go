package buffer

import (
	"bytes"
	"io"
)

// indexStride controls the sparse line-offset index: one byte offset is kept
// per `indexStride` lines of the original. This keeps the index small even for
// files with hundreds of millions of lines (8 bytes per stride lines) while
// bounding the forward scan needed to reach any line to at most indexStride
// lines of bytes.
const indexStride = 1024

// scanChunk is the read granularity used when scanning/reading the original.
const scanChunk = 64 * 1024

// original is a read-only view of the unedited source file. It is never loaded
// fully into memory: a sparse index of line-start byte offsets is built once,
// and individual line contents are read on demand via the underlying sourceAt.
// For a file being edited the source is a private snapshot taken at open
// (openSnapshot), never the file itself, so nothing done to the file afterwards
// -- another program rewriting it in place, or govi's own in-place write --
// can change what the buffer holds (nvi reads the whole file into its database
// at open, common/vi_db1.c, to the same effect).
type original struct {
	src    sourceAt
	size   int64
	stride int64

	// checkpoints[j] is the byte offset at which line j*stride begins.
	checkpoints []int64
	nlines      int64
	// lastHasNewline reports whether the file's final line is newline
	// terminated; informational, mirroring vi's "incomplete last line".
	lastHasNewline bool

	// cache memoizes decoded lines by original line number. The original is
	// immutable, so cached entries never go stale.
	cache *lineCache

	// blockBuf caches the most recently read scanChunk-sized block of the
	// original. blockPos is its byte offset and blockLen its valid length. A run
	// of nearby line reads is served from this block, so sequential access issues
	// roughly one syscall per block instead of one per line. The original is
	// immutable, so a cached block never goes stale.
	blockBuf []byte
	blockPos int64
	blockLen int

	// lineBuf holds the bytes of the line being read.
	lineBuf []byte

	// tabs holds the line starts of the stride blocks read last, nextTab the
	// one to replace next.
	tabs    [4]lineTab
	nextTab int
}

// lineTab lists where the lines of one stride block begin, as far as they
// have been needed: off[i] is the byte offset of line block*stride+i. With
// it a line is found without scanning, whichever way the reads go; from the
// checkpoint alone every line read on the way backward through a file costs
// a scan of half a block.
type lineTab struct {
	block int64
	off   []int64 // empty: the table is not used
}

// tab returns the table of block, starting it at the block's checkpoint when
// there is none yet.
func (o *original) tab(block int64) *lineTab {
	for i := range o.tabs {
		if t := &o.tabs[i]; t.block == block && len(t.off) > 0 {
			return t
		}
	}
	t := &o.tabs[o.nextTab]
	o.nextTab = (o.nextTab + 1) % len(o.tabs)
	t.block = block
	t.off = append(t.off[:0], o.checkpoints[block])
	return t
}

// blockAt returns the cached bytes starting at file offset pos, loading a fresh
// scanChunk-sized block if pos falls outside the currently cached one. The
// returned slice aliases blockBuf and is only valid until the next blockAt call;
// callers must copy out anything they keep. An empty result with a nil error
// means EOF at pos; a read error other than EOF is returned, so a failed read
// is never mistaken for the end of the file (an empty line).
func (o *original) blockAt(pos int64) ([]byte, error) {
	if o.blockLen > 0 && pos >= o.blockPos && pos < o.blockPos+int64(o.blockLen) {
		return o.blockBuf[pos-o.blockPos : o.blockLen], nil
	}
	if o.blockBuf == nil {
		o.blockBuf = make([]byte, scanChunk)
	}
	if pos >= o.size {
		return nil, nil // the end of the snapshot
	}
	// Blocks start at multiples of their size, so that reads going backward
	// find the lines before pos in the block too.
	start := pos - pos%scanChunk
	n, err := o.src.ReadAt(o.blockBuf, start)
	if err == io.EOF {
		err = nil
	}
	if err == nil && int64(n) <= pos-start {
		// The source is shorter than the size the index was built from:
		// it changed under the store. Never read as an empty line.
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		o.blockLen = 0
		return nil, err
	}
	o.blockPos = start
	o.blockLen = n
	return o.blockBuf[pos-start : n], nil
}

// teeError marks a failure to write the copy newOriginal makes while it
// scans (see newOriginal), as opposed to a failure to read the source.
type teeError struct{ err error }

func (e teeError) Error() string { return e.err.Error() }
func (e teeError) Unwrap() error { return e.err }

// newOriginal scans src once to build the sparse line index. When tee is not
// nil every byte scanned is also written to it, so the caller gets a copy of
// exactly the bytes the index describes (see openSnapshot); a write error is
// returned as a teeError. A read error fails the scan: a file that cannot be
// read is not edited as a shorter one. The index covers the bytes read, which
// is src.Size() unless the source ended early.
func newOriginal(src sourceAt, tee io.Writer) (*original, error) {
	o := &original{src: src, size: src.Size(), stride: indexStride, cache: newLineCache()}
	o.checkpoints = append(o.checkpoints, 0) // line 0 starts at byte 0
	if o.size == 0 {
		return o, nil
	}

	buf := make([]byte, scanChunk)
	var pos int64
	var lineNo int64
	var newlines int64
	var lastByte byte
	for pos < o.size {
		want := buf
		if rest := o.size - pos; rest < int64(len(want)) {
			want = want[:rest]
		}
		n, err := o.src.ReadAt(want, pos)
		if err != nil && err != io.EOF {
			return nil, err
		}
		if tee != nil && n > 0 {
			if _, werr := tee.Write(want[:n]); werr != nil {
				return nil, teeError{werr}
			}
		}
		chunk := want[:n]
		if n > 0 {
			lastByte = chunk[n-1]
		}
		for off := 0; ; {
			idx := bytes.IndexByte(chunk[off:], '\n')
			if idx < 0 {
				break
			}
			off += idx + 1
			newlines++
			lineNo++
			if lineNo%o.stride == 0 {
				o.checkpoints = append(o.checkpoints, pos+int64(off))
			}
		}
		pos += int64(n)
		if err == io.EOF || n == 0 {
			break
		}
	}
	o.size = pos
	if pos == 0 {
		return o, nil
	}

	if lastByte == '\n' {
		o.nlines = newlines
		o.lastHasNewline = true
	} else {
		o.nlines = newlines + 1
		o.lastHasNewline = false
	}
	return o, nil
}

// line returns a copy of the runes of 0-based original line oln (without the
// trailing newline).
func (o *original) line(oln int64) ([]rune, error) {
	r, err := o.view(oln)
	if err != nil {
		return nil, err
	}
	// Hand back a private copy to preserve the Get contract (callers may treat
	// its result as their own) and protect the cached slice from mutation.
	return cloneRunes(r), nil
}

// view is line without the copy: it returns the cache's own decode, which is
// never modified (the cache replaces or drops entries, never edits them), so
// the caller may read it but must not write to it.
func (o *original) view(oln int64) ([]rune, error) {
	if oln < 0 || oln >= o.nlines {
		return nil, ErrNoSuchLine
	}

	// The original is immutable, so a cached decode is always valid.
	if r, ok := o.cache.get(oln); ok {
		return r, nil
	}
	content, err := o.bytes(oln)
	if err != nil {
		return nil, err
	}
	// Undecodable bytes become raw-byte runes so a write puts them back
	// unchanged (rawbyte.go).
	decoded := decode(&o.cache.slab, content)
	o.cache.put(oln, decoded)
	return decoded, nil
}

// image returns original line oln packed by pk, without touching the cache.
func (o *original) image(pk *Packer, oln int64) (Image, error) {
	content, err := o.bytes(oln)
	if err != nil {
		return Image{}, err
	}
	return pk.PackBytes(content), nil
}

// bytes reads the file bytes of original line oln, which must exist. The
// slice is good until the next call, and must not be written to.
func (o *original) bytes(oln int64) ([]byte, error) {
	pos, err := o.start(oln)
	if err != nil {
		return nil, err
	}
	chunk, err := o.blockAt(pos)
	if err != nil {
		return nil, err
	}
	// Most lines lie in the one block; the others are put together.
	content, next := chunk, pos
	if i := bytes.IndexByte(chunk, '\n'); i >= 0 {
		content, next = chunk[:i], pos+int64(i)+1
	} else {
		content = o.lineBuf[:0]
		if next, err = o.scanLine(pos, &content); err != nil {
			return nil, err
		}
		if cap(content) <= scanChunk {
			o.lineBuf = content // for the next line
		}
	}
	// The next line, unless it begins the next block (a checkpoint).
	t, k := o.tab(oln/o.stride), int(oln%o.stride)
	if len(t.off) == k+1 && int64(k+1) < o.stride {
		t.off = append(t.off, next)
	}
	return content, nil
}

// start returns the byte offset at which line oln begins, extending the table
// of its stride block as far as that. Offsets into the immutable original
// never go stale. A read that fails leaves what the table has, which is right.
func (o *original) start(oln int64) (int64, error) {
	t := o.tab(oln / o.stride)
	k := int(oln % o.stride)
	for len(t.off) <= k {
		next, err := o.scanLine(t.off[len(t.off)-1], nil)
		if err != nil {
			return 0, err
		}
		t.off = append(t.off, next)
	}
	return t.off[k], nil
}

// scanLine returns the offset of the line after the one that begins at pos,
// or the end of the source, appending the line's bytes to content when it is
// not nil.
func (o *original) scanLine(pos int64, content *[]byte) (int64, error) {
	for {
		chunk, err := o.blockAt(pos)
		if err != nil {
			return 0, err
		}
		if len(chunk) == 0 {
			return pos, nil // EOF
		}
		idx := bytes.IndexByte(chunk, '\n')
		end := idx
		if idx < 0 {
			end = len(chunk)
		}
		if content != nil {
			*content = append(*content, chunk[:end]...)
		}
		if idx >= 0 {
			return pos + int64(idx) + 1, nil
		}
		pos += int64(len(chunk))
	}
}
