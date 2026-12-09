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
	cache *origCache

	// blockBuf caches the most recently read scanChunk-sized block of the
	// original. blockPos is its byte offset and blockLen its valid length. A run
	// of nearby line reads is served from this block, so sequential access issues
	// roughly one syscall per block instead of one per line. The original is
	// immutable, so a cached block never goes stale.
	blockBuf []byte
	blockPos int64
	blockLen int

	// seqValid/seqLine/seqPos form a one-entry sequential cursor: seqPos is the
	// byte offset at which line seqLine begins, set after each read so a
	// subsequent forward read can resume without rescanning from a checkpoint.
	seqValid bool
	seqLine  int64
	seqPos   int64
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
	n, err := o.src.ReadAt(o.blockBuf, pos)
	if err == io.EOF {
		err = nil
	}
	if err == nil && n == 0 {
		// The source is shorter than the size the index was built from:
		// it changed under the store. Never read as an empty line.
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		o.blockLen = 0
		return nil, err
	}
	o.blockPos = pos
	o.blockLen = n
	return o.blockBuf[:n], nil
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
	o := &original{src: src, size: src.Size(), stride: indexStride, cache: newOrigCache()}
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
// trailing newline). See view for how the line is found: it seeks via the
// nearest checkpoint and scans forward, reading at most indexStride lines
// worth of bytes.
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

	// Pick the closest known line start at or before oln: the sparse checkpoint,
	// or the sequential cursor left by the previous read. The cursor makes a
	// forward scan O(1) skips for sequential access (the common :g/:%s and
	// initial-paint pattern), instead of re-scanning from the checkpoint -- which
	// is O(stride) per line, i.e. quadratic across a stride block. Byte offsets
	// into the immutable original never go stale, so the cursor needs no
	// invalidation.
	startLine := (oln / o.stride) * o.stride
	pos := o.checkpoints[oln/o.stride]
	if o.seqValid && o.seqLine <= oln && o.seqLine > startLine {
		startLine = o.seqLine
		pos = o.seqPos
	}
	skip := oln - startLine

	// Skip forward over `skip` newlines to reach the start of line oln, reading
	// through the block cache so a run of nearby lines shares one syscall.
	for skip > 0 {
		chunk, err := o.blockAt(pos)
		if err != nil {
			o.seqValid = false
			return nil, err
		}
		if len(chunk) == 0 {
			break // EOF
		}
		consumed := 0
		for consumed < len(chunk) && skip > 0 {
			if chunk[consumed] == '\n' {
				skip--
			}
			consumed++
		}
		pos += int64(consumed)
	}

	// Read from pos to the next newline or EOF, advancing pos so it ends at the
	// first byte of the next line.
	var content []byte
	for {
		chunk, err := o.blockAt(pos)
		if err != nil {
			o.seqValid = false
			return nil, err
		}
		if len(chunk) == 0 {
			break // EOF
		}
		if idx := bytes.IndexByte(chunk, '\n'); idx >= 0 {
			content = append(content, chunk[:idx]...)
			pos += int64(idx) + 1
			break
		}
		content = append(content, chunk...)
		pos += int64(len(chunk))
	}

	// Leave a sequential cursor at the start of the next line.
	o.seqValid = true
	o.seqLine = oln + 1
	o.seqPos = pos

	// Undecodable bytes become raw-byte runes so a write puts them back
	// unchanged (rawbyte.go).
	decoded := DecodeBytes(content)
	o.cache.put(oln, decoded)
	return decoded, nil
}
