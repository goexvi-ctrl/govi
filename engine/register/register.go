// Package register implements vi's cut buffers (registers): the unnamed
// register, the named registers, and the numbered delete registers 1-9. It
// corresponds to nvi's CB/cut machinery (common/cut.c, put.c). As in nvi
// (vi.ref: "any character without another meaning in the position where a
// buffer name is expected"), every character names a buffer: a-z, but also
// '"', '%', a blank or a control character. An upper-case letter names the
// lower-case buffer and appends to it (common/cut.h CBNAME, cut.c). Text is stored linewise or characterwise so puts can
// reproduce vi's p/P behavior exactly.
package register

import (
	"slices"

	"govi/engine/buffer"
)

// Kind distinguishes a linewise register (whole lines, put above/below) from a
// characterwise one (inline text, put before/after the cursor).
type Kind int

const (
	CharWise Kind = iota
	LineWise
)

// Text is register contents. Lines holds the text split on newlines: for a
// linewise register these are whole buffer lines; for a characterwise register
// Lines[0] is the text after the start column and Lines[len-1] the text before
// the end column, with any full lines between.
//
// The lines hold their own text (buffer.LineStore.Own): a register outlives
// the buffer it was cut from. The list is never modified, only replaced, so
// registers share it.
type Text struct {
	Kind  Kind
	Lines []buffer.Image
}

// Chars returns characterwise text.
func Chars(lines ...[]rune) Text {
	t := Text{Kind: CharWise, Lines: make([]buffer.Image, len(lines))}
	for i, ln := range lines {
		t.Lines[i] = buffer.Pack(ln)
	}
	return t
}

// Empty reports whether the register holds nothing.
func (t Text) Empty() bool { return len(t.Lines) == 0 }

// Set holds all registers for one editor.
type Set struct {
	unnamed  Text
	named    map[rune]Text
	numbered [9]Text // index 0 == register "1"
	// order lists the buffers that exist, named and numbered, newest first:
	// nvi keeps its cut buffers on a list (cutq), adding a buffer at the
	// head when a cut first creates it, and :display buffers walks that
	// list. cb_rotate renames the numbered ones in place and drops "9".
	order []rune
}

// New returns an empty register set.
func New() *Set { return &Set{named: make(map[rune]Text)} }

// Get returns the contents of the register named name. name == 0 selects the
// unnamed register; '1'-'9' the numbered ones; any other character the named
// register of that name, an upper-case letter the lower-case one. '"' is a
// buffer name like any other, not the unnamed register (nvi CBNAME).
func (s *Set) Get(name rune) Text {
	switch {
	case name == 0:
		return s.unnamed
	case name >= '1' && name <= '9':
		return s.numbered[name-'1']
	default:
		return s.named[Fold(name)]
	}
}

// NulName is the name of the buffer named by a NUL ("^@yy): 0 means no
// buffer at all.
const NulName rune = -1

// Fold is the buffer an upper-case name refers to: nvi's CBNAME folds
// ISUPPER names with TOLOWER. Only ASCII letters fold; nvi's
// isupper/tolower in the C locale leave other characters alone.
func Fold(name rune) rune {
	if name >= 'A' && name <= 'Z' {
		return name - 'A' + 'a'
	}
	return name
}

// Appends reports whether a cut into buffer name appends to it (nvi cut.c:
// an upper-case name).
func Appends(name rune) bool { return name != Fold(name) }

// StoreYank records a yank. With no name it goes to the unnamed register; with
// a name it goes there too (A-Z appends), leaving the numbered registers
// untouched (matching vi: yanks do not rotate the delete registers).
func (s *Set) StoreYank(name rune, t Text) {
	s.StoreCut(name, t, false)
}

// StoreCut records a cut the way nvi's cut() (common/cut.c) does. When
// numbered is set (nvi CUT_NUMREQ, or CUT_NUMOPT for a cut that is linewise
// or crosses a line), the numbered registers rotate and "1 gets the text,
// whether or not a buffer was named. A named buffer is replaced (nvi
// treats an explicitly named numeric buffer like any other), an upper-case
// one appended to. The unnamed register always holds just the cut text, not the
// whole of a buffer appended to. The set keeps t's list of lines.
func (s *Set) StoreCut(name rune, t Text, numbered bool) {
	s.unnamed = t
	if numbered {
		copy(s.numbered[1:], s.numbered[:8]) // shift 1..8 -> 2..9 (cb_rotate)
		s.rotateOrder()
	}
	s.storeNamed(name, t)
	if name != 0 {
		s.noteBuffer(Fold(name))
	}
	if numbered {
		s.numbered[0] = t
		s.noteBuffer('1')
	}
}

// rotateOrder is cb_rotate's renaming on the buffer list: "1"-"8" become
// "2"-"9" where they stand, and the old "9" is dropped.
func (s *Set) rotateOrder() {
	out := s.order[:0]
	for _, r := range s.order {
		switch {
		case r == '9':
			continue
		case r >= '1' && r <= '8':
			r++
		}
		out = append(out, r)
	}
	s.order = out
}

// noteBuffer puts buffer name at the head of the buffer list unless it is
// there already (nvi cut: a new CB is inserted at the head of cutq).
func (s *Set) noteBuffer(name rune) {
	for _, r := range s.order {
		if r == name {
			return
		}
	}
	s.order = append([]rune{name}, s.order...)
}

// Order returns the names of the existing buffers, named and numbered, in
// nvi's cut buffer list order: the most recently created first. Upper-case
// names are folded; a buffer may be empty.
func (s *Set) Order() []rune { return append([]rune(nil), s.order...) }

func (s *Set) storeNamed(name rune, t Text) {
	switch {
	case name == 0:
	case name >= '1' && name <= '9':
		s.numbered[name-'1'] = t
	case Appends(name):
		s.named[Fold(name)] = appendText(s.named[Fold(name)], t)
	default:
		s.named[name] = t
	}
}

// appendText adds b to a for an A-Z append. nvi (common/cut.c) keeps the
// buffer's text lines and adds b's lines after them, so appended text always
// starts a new line, even when both are characterwise; the result is linewise
// if either part is.
func appendText(a, b Text) Text {
	if a.Empty() {
		return b
	}
	if b.Empty() {
		return a
	}
	out := Text{Kind: a.Kind, Lines: slices.Concat(a.Lines, b.Lines)}
	if b.Kind == LineWise {
		out.Kind = LineWise
	}
	return out
}
