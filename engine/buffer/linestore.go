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

	// Set replaces line lno with a copy of line and returns that stored copy.
	// The returned slice is owned by the store and is immutable: later edits
	// never mutate it in place, so the caller may retain it read-only (the undo
	// log does this to record the after-image without an extra copy). It must
	// not be modified.
	Set(lno int64, line []rune) []rune

	// Extend appends a copy of suffix to line lno and returns the stored
	// result (same ownership rules as Set). It is Set(lno, line+suffix)
	// without the caller having to build the whole new line: a store may grow
	// the line in place, into spare capacity that it has never handed out, so
	// typing at the end of a long line costs amortized O(len(suffix)), not
	// O(len(line)). Slices handed out earlier are unaffected: they end before
	// the appended runes. Returns nil if lno is not in [1, Lines()].
	Extend(lno int64, suffix []rune) []rune

	// Insert inserts a copy of line before line lno (so it becomes the new
	// line lno) and returns that stored copy (same ownership rules as Set).
	// Insert at Lines()+1 is equivalent to Append after the last line.
	Insert(lno int64, line []rune) []rune

	// InsertShared is Insert without the copy: the store keeps line itself,
	// which must never be modified from then on, like a slice from View.
	// A put, a copy and an undo insert such slices.
	InsertShared(lno int64, line []rune) []rune

	// Append inserts a copy of line after line lno and returns that stored copy
	// (same ownership rules as Set). Append(0, ...) inserts at the very
	// beginning.
	Append(lno int64, line []rune) []rune

	// Delete removes line lno.
	Delete(lno int64)
}
