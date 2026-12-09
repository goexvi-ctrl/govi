package buffer

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
)

// Paged is a LineStore for arbitrarily large files. Unedited content stays on
// disk in the original (read on demand); edits append whole lines to an
// in-memory add buffer. The current line ordering is held as a balanced tree
// (a treap) of spans, where each span is a contiguous run of lines drawn from
// one source. Positional access, insert, and delete are O(log n) in the number
// of spans, and memory is bounded by the sparse original index plus the edited
// lines -- never the whole file.
//
// This is the large-file counterpart to Mem and replaces nvi's recno DB paging.
type Paged struct {
	orig *original
	// add holds every line written by Set/Insert. It only grows, so span
	// indices into it stay valid forever. Each index is referenced by at most
	// one span: addSpan makes a fresh single-line span per stored line, split
	// never divides a single-line span, and nothing copies a span. So when a
	// line comes from add, its slot is private to that line, and Set may point
	// the slot at a new slice (and Delete may clear it) without affecting any
	// other line. The slices themselves are never modified in place, so a
	// slice handed out by Set/Insert/View stays valid and unchanged.
	//
	// A slot's slice may have spare capacity (Extend grows lines in place).
	// The slot is the only full-capacity reference to it: Set/Insert return
	// exact-size copies and View/Extend clip what they hand out, so the runes
	// past a slot's length have never been visible outside the store.
	add  [][]rune
	root *node

	// rerr is the first failure to read the original since TakeReadErr.
	rerr *ReadError
}

// span is a run of `count` consecutive lines from one source. When fromAdd is
// true the lines are add[start : start+count]; otherwise they are original
// lines start : start+count.
type span struct {
	fromAdd bool
	start   int64
	count   int64
}

func (s span) splitAt(d int64) (span, span) {
	return span{s.fromAdd, s.start, d}, span{s.fromAdd, s.start + d, s.count - d}
}

type node struct {
	sp          span
	prio        uint64
	left, right *node
	lcount      int64 // total lines in this subtree
}

func lc(n *node) int64 {
	if n == nil {
		return 0
	}
	return n.lcount
}

func update(n *node) {
	if n != nil {
		n.lcount = n.sp.count + lc(n.left) + lc(n.right)
	}
}

func newNode(sp span) *node {
	n := &node{sp: sp, prio: rand.Uint64(), lcount: sp.count}
	return n
}

// split divides t into a (first k lines) and b (the rest).
func split(t *node, k int64) (a, b *node) {
	if t == nil {
		return nil, nil
	}
	ls := lc(t.left)
	switch {
	case k <= ls:
		la, lb := split(t.left, k)
		t.left = lb
		update(t)
		return la, t
	case k >= ls+t.sp.count:
		ra, rb := split(t.right, k-ls-t.sp.count)
		t.right = ra
		update(t)
		return t, rb
	default:
		// Split falls inside this node's span.
		within := k - ls
		lsp, rsp := t.sp.splitAt(within)
		ln := newNode(lsp)
		ln.left = t.left
		update(ln)
		rn := newNode(rsp)
		rn.right = t.right
		update(rn)
		return ln, rn
	}
}

// merge concatenates a (whose lines precede b's) into one treap.
func merge(a, b *node) *node {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case a.prio > b.prio:
		a.right = merge(a.right, b)
		update(a)
		return a
	default:
		b.left = merge(a, b.left)
		update(b)
		return b
	}
}

// locate returns the span and the 0-based offset within it for 0-based line k.
func locate(t *node, k int64) (span, int64) {
	for {
		ls := lc(t.left)
		if k < ls {
			t = t.left
			continue
		}
		if k < ls+t.sp.count {
			return t.sp, k - ls
		}
		k -= ls + t.sp.count
		t = t.right
	}
}

// NewPagedBytes builds a paged store over the given file bytes (held in memory).
// Useful for tests and small originals.
func NewPagedBytes(b []byte) *Paged {
	p, _ := newPaged(bytesAt(b), nil) // reading a byte slice cannot fail
	return p
}

// NewPagedFile builds a paged store over the file at path without reading the
// whole file into memory. The store reads from a private snapshot of the file
// taken now (openSnapshot), so the buffer never changes when the file does;
// tmpDirs are the directories, in order of preference, where the snapshot may
// be made. The returned io.Closer releases the snapshot and must be called when
// the store is no longer used. fi describes the file as it was when the
// snapshot was taken (for nvi's "file modified more recently" test).
func NewPagedFile(path string, tmpDirs ...string) (p *Paged, c io.Closer, fi os.FileInfo, err error) {
	snap, err := openSnapshot(path, tmpDirs)
	if err != nil {
		return nil, nil, nil, err
	}
	return &Paged{orig: snap.orig, root: rootFor(snap.orig)}, snap.closer, snap.fi, nil
}

func newPaged(src sourceAt, tee io.Writer) (*Paged, error) {
	o, err := newOriginal(src, tee)
	if err != nil {
		return nil, err
	}
	return &Paged{orig: o, root: rootFor(o)}, nil
}

// rootFor is the tree of a store showing every line of o, unedited.
func rootFor(o *original) *node {
	if o.nlines == 0 {
		return nil
	}
	return newNode(span{fromAdd: false, start: 0, count: o.nlines})
}

// ReadError is a failure to read a line of the file a store was made from:
// the store returns it from Get and View, and keeps the first one for
// TakeReadErr, so the editor can say so (nvi db_err, common/vi_db1.c:
// "Error: unable to retrieve line %lu") instead of showing an empty line.
type ReadError struct {
	Line int64 // the buffer line being read
	Err  error
}

func (e *ReadError) Error() string {
	return fmt.Sprintf("unable to retrieve line %d: %v", e.Line, e.Err)
}

func (e *ReadError) Unwrap() error { return e.Err }

// TakeReadErr returns the first read error since the last call, and clears it.
func (p *Paged) TakeReadErr() *ReadError {
	e := p.rerr
	p.rerr = nil
	return e
}

// origView reads original line oln for buffer line lno, recording a failure.
func (p *Paged) origView(lno, oln int64) ([]rune, error) {
	r, err := p.orig.view(oln)
	if err != nil && err != ErrNoSuchLine {
		re := &ReadError{Line: lno, Err: err}
		if p.rerr == nil {
			p.rerr = re
		}
		return nil, re
	}
	return r, err
}

// addSpan appends a copy of line to the add buffer and returns a single-line
// span referring to it along with the stored copy. Stored slices are never
// mutated, so the returned slice is safe to retain read-only (the undo log
// keeps it as the record's after-image).
func (p *Paged) addSpan(line []rune) (span, []rune) {
	c := cloneRunes(line)
	p.add = append(p.add, c)
	return span{fromAdd: true, start: int64(len(p.add) - 1), count: 1}, c
}

func (p *Paged) Lines() int64 { return lc(p.root) }

func (p *Paged) Get(lno int64) ([]rune, error) {
	if lno < 1 || lno > p.Lines() {
		return nil, ErrNoSuchLine
	}
	sp, off := locate(p.root, lno-1)
	if sp.fromAdd {
		return cloneRunes(p.add[sp.start+off]), nil
	}
	r, err := p.origView(lno, sp.start+off)
	if err != nil {
		return nil, err
	}
	// A private copy: the caller may modify it, and the cached decode must
	// not change.
	return cloneRunes(r), nil
}

// View returns the stored line without copying it (see LineStore.View). An
// edited line is the add buffer's own slice; an unedited one is the original's
// cached decode, which is likewise never modified.
func (p *Paged) View(lno int64) ([]rune, error) {
	if lno < 1 || lno > p.Lines() {
		return nil, ErrNoSuchLine
	}
	sp, off := locate(p.root, lno-1)
	if sp.fromAdd {
		return clip(p.add[sp.start+off]), nil
	}
	r, err := p.origView(lno, sp.start+off)
	return clip(r), err
}

// Set replaces line lno. A line that already lives in the add buffer has a
// slot of its own (see Paged), so the slot is simply pointed at the new copy:
// no tree surgery, and the superseded copy is no longer referenced by the
// store. Repeated edits of one line (typing in insert mode) therefore keep one
// stored copy, not one per edit. An original line is split out of its span and
// replaced by a new add-buffer span.
func (p *Paged) Set(lno int64, line []rune) []rune {
	if lno < 1 || lno > p.Lines() {
		return nil
	}
	if sp, off := locate(p.root, lno-1); sp.fromAdd {
		c := cloneRunes(line)
		p.add[sp.start+off] = c
		return c
	}
	left, rest := split(p.root, lno-1)
	_, right := split(rest, 1) // drop the old single line
	sp, stored := p.addSpan(line)
	p.root = merge(merge(left, newNode(sp)), right)
	return stored
}

// Extend appends suffix to line lno. A line living in the add buffer grows in
// its own slot: the slot's slice is the only full-capacity reference to its
// backing array (everything handed out is clipped to the length at the time),
// so runes past its length have never been seen and appending there cannot
// change any slice handed out earlier. append's geometric growth makes a run
// of single-rune extensions amortized O(1) each. An original line goes through
// Set, which moves it into the add buffer.
func (p *Paged) Extend(lno int64, suffix []rune) []rune {
	if lno < 1 || lno > p.Lines() {
		return nil
	}
	sp, off := locate(p.root, lno-1)
	if !sp.fromAdd {
		cur, err := p.origView(lno, sp.start+off)
		if err != nil {
			return nil
		}
		nl := make([]rune, 0, len(cur)+len(suffix))
		nl = append(append(nl, cur...), suffix...)
		return p.Set(lno, nl)
	}
	l := append(p.add[sp.start+off], suffix...)
	p.add[sp.start+off] = l
	return clip(l)
}

func (p *Paged) Insert(lno int64, line []rune) []rune {
	k := lno - 1
	if k < 0 {
		k = 0
	}
	if k > p.Lines() {
		k = p.Lines()
	}
	left, right := split(p.root, k)
	sp, stored := p.addSpan(line)
	p.root = merge(merge(left, newNode(sp)), right)
	return stored
}

func (p *Paged) Append(lno int64, line []rune) []rune { return p.Insert(lno+1, line) }

func (p *Paged) Delete(lno int64) {
	if lno < 1 || lno > p.Lines() {
		return
	}
	// The deleted line's add slot (if any) is referenced by no other span, so
	// drop the store's reference to its content. An undo re-inserts the line
	// into a fresh slot.
	if sp, off := locate(p.root, lno-1); sp.fromAdd {
		p.add[sp.start+off] = nil
	}
	left, rest := split(p.root, lno-1)
	_, right := split(rest, 1)
	p.root = merge(left, right)
}
