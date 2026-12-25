// Package buffer provides the text storage layer for the editor: a
// line-addressed store matching vi's model (1-based line numbers, whole-line
// get/set/insert/append/delete), with implementations ranging from a simple
// in-memory slice to a paged store for very large files.
//
// This replaces nvi's Berkeley DB recno backend and the db_* API in
// common/vi_db.c, presenting the same line-oriented operations to the rest of
// the engine.
package buffer

import "errors"

// ErrNoSuchLine is returned by Get for an out-of-range line number.
var ErrNoSuchLine = errors.New("buffer: no such line")

// LineStore is the storage abstraction the engine edits through. Line numbers
// are 1-based. A store always contains at least zero lines; an empty file is
// represented by Lines() == 0. Lines hold runes (nvi's CHAR_T), not bytes, so
// callers work in code points and leave encoding to the load/save layer.
//
// Implementations need not be safe for concurrent use; the engine drives a
// single store from one goroutine.
type LineStore interface {
	// Lines returns the number of lines currently stored.
	Lines() int64

	// Get returns a copy of the runes of line lno. The copy belongs to the
	// caller, who may modify or retain it. Returns ErrNoSuchLine if lno is not
	// in [1, Lines()].
	Get(lno int64) ([]rune, error)

	// View returns the store's own copy of line lno without cloning it. The
	// slice is immutable: the store never writes into a slice it has handed
	// out (Set/Insert replace a line with a new slice), so the caller may read
	// it and even retain it read-only, and it stays valid and unchanged after
	// later edits. The caller must never modify it, nor append to it in a way
	// that could write into its backing array; its capacity is clipped to its
	// length so a plain append reallocates. Use Get for a line you intend to
	// modify. Returns ErrNoSuchLine if lno is not in [1, Lines()].
	View(lno int64) ([]rune, error)

	// Image returns the content of line lno in the compact form the undo log
	// keeps: the empty Image if lno is not in [1, Lines()]. It does not read
	// the file, so it cannot fail.
	Image(lno int64) Image

	// Own is Image for a use outside the store, such as a register: the text
	// is in the Image itself, never a line to be read from the file later. It
	// fails when the line cannot be read.
	Own(lno int64) (Image, error)

	// Runes returns the text of an Image this store returned, or of one made
	// by Pack. The slice is immutable, like View's. It fails when the text
	// has to be read from the file and cannot be.
	Runes(im Image) ([]rune, error)

	// Set replaces line lno with a copy of line.
	Set(lno int64, line []rune)

	// SetImage is Set with a line given as an Image.
	SetImage(lno int64, im Image)

	// Extend appends a copy of suffix to line lno. It is Set(lno,
	// line+suffix) without the caller having to build the whole new line: a
	// store may grow the line in place, into spare capacity that it has never
	// handed out, so typing at the end of a long line costs amortized
	// O(len(suffix)), not O(len(line)). Slices handed out earlier are
	// unaffected: they end before the appended runes. It does nothing to a
	// line that cannot be read.
	Extend(lno int64, suffix []rune)

	// Insert inserts a copy of line before line lno (so it becomes the new
	// line lno). Insert at Lines()+1 is equivalent to Append after the last
	// line.
	Insert(lno int64, line []rune)

	// InsertImage is Insert with a line given as an Image.
	InsertImage(lno int64, im Image)

	// Append inserts a copy of line after line lno. Append(0, ...) inserts at
	// the very beginning.
	Append(lno int64, line []rune)

	// Delete removes line lno.
	Delete(lno int64)
}
