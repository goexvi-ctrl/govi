package buffer

import (
	"bufio"
	"errors"
	"io"
)

// ErrStopped is WriteLines' error when its stop function ended the write.
var ErrStopped = errors.New("write stopped")

// writeRunMax is the most file bytes read at a time to be written as they
// are.
const writeRunMax = 1 << 20

// WriteLines writes lines [l1,l2] of s to w as file bytes, each with a
// newline: raw-byte runes go back to the bytes they came from (rawbyte.go).
// With noeol set line l2 gets no newline, and bytes does not count one.
// It returns how many whole lines and how many bytes it has written, or
// handed to its buffer when a write fails. A line that cannot be read ends it
// with the store's error, after the lines before it. stop, when not nil, is asked before every line or run of lines; when it
// returns true the write ends with ErrStopped.
//
// Lines of a Paged store that are not edited are copied from the file, many
// at a time, without decoding them: a file with few changes is written as
// fast as it can be read, and its text does not go through the cache.
func WriteLines(s LineStore, w io.Writer, l1, l2 int64, noeol bool, stop func() bool) (lines, bytes int64, err error) {
	p, _ := s.(*Paged)
	bw := bufio.NewWriterSize(w, scanChunk)
	defer func() {
		if ferr := bw.Flush(); err == nil || err == ErrStopped && ferr != nil {
			err = ferr
		}
	}()
	buf := make([]byte, 0, scanChunk)
	// write writes buf, which holds n lines; last tells that l2 is among them.
	write := func(n int64, last bool) error {
		if last && noeol {
			buf = buf[:len(buf)-1]
		}
		k, err := bw.Write(buf)
		bytes += int64(k)
		if err == nil {
			lines += n
		}
		return err
	}
	for i := max(l1, 1); i <= l2; {
		if stop != nil && stop() {
			return lines, bytes, ErrStopped
		}
		if p != nil {
			var n int64
			if buf, n = p.rawRun(buf, i, l2-i+1); n > 0 {
				if err := write(n, i+n > l2); err != nil {
					return lines, bytes, err
				}
				i += n
				continue
			}
		}
		// Edited lines, a few pages at a time.
		var n int64
		var rerr error
		buf = buf[:0]
		for ; i <= l2 && len(buf) < scanChunk; i++ {
			if p != nil {
				buf, rerr = p.appendLine(buf, i)
			} else {
				var line []rune
				line, rerr = s.View(i)
				buf = AppendEncoded(buf, line)
			}
			if rerr != nil {
				break
			}
			buf = append(buf, '\n')
			if n++; p != nil && i < l2 && p.isOrig(i+1) {
				i++
				break
			}
		}
		if n > 0 {
			if err := write(n, i > l2 && rerr == nil); err != nil {
				return lines, bytes, err
			}
		}
		if rerr != nil {
			return lines, bytes, rerr
		}
	}
	return lines, bytes, nil
}

// appendLine appends the file bytes of line lno to buf, without decoding the
// line or putting it in the cache.
func (p *Paged) appendLine(buf []byte, lno int64) ([]byte, error) {
	if lno < 1 || lno > p.Lines() {
		return buf, ErrNoSuchLine
	}
	sp, off := locate(p.root, lno-1)
	at := sp.start + off
	if sp.fromAdd {
		if at == p.hot.slot {
			return AppendEncoded(buf, p.hot.runes), nil
		}
		im, ok := *p.slot(at), false
		if at, ok = im.original(); !ok {
			return im.AppendTo(buf), nil
		}
	}
	b, err := p.orig.bytes(at)
	if err != nil {
		return buf, p.readError(lno, err)
	}
	return append(buf, b...), nil
}

// isOrig reports whether line lno is an unedited line of the file.
func (p *Paged) isOrig(lno int64) bool {
	if lno < 1 || lno > p.Lines() {
		return false
	}
	sp, _ := locate(p.root, lno-1)
	return !sp.fromAdd
}

// rawRun reads into buf the file bytes of lines lno and after, at most limit
// of them, while they are consecutive unedited lines, each ending in a
// newline. It returns how many lines that is: 0 when lno is an edited line,
// when the lines are very long, or when they cannot be read, which reading
// them one at a time then tells about.
func (p *Paged) rawRun(buf []byte, lno, limit int64) ([]byte, int64) {
	if lno < 1 || lno > p.Lines() {
		return buf, 0
	}
	sp, off := locate(p.root, lno-1)
	if sp.fromAdd {
		return buf, 0
	}
	return p.orig.raw(buf, sp.start+off, min(limit, sp.count-off))
}

// raw reads the bytes of line oln and up to n-1 lines after it, all in one
// stride block (see Paged.rawRun).
func (o *original) raw(buf []byte, oln, n int64) ([]byte, int64) {
	end := min(oln+n, (oln/o.stride+1)*o.stride, o.nlines)
	from, err := o.start(oln)
	if err != nil {
		return buf, 0
	}
	to := o.size
	switch {
	case end == o.nlines:
	case end%o.stride == 0:
		to = o.checkpoints[end/o.stride]
	default:
		if to, err = o.start(end); err != nil {
			return buf, 0
		}
	}
	size := to - from
	if size > writeRunMax {
		return buf, 0
	}
	if int64(cap(buf)) < size+1 {
		buf = make([]byte, size+1)
	}
	buf = buf[:size]
	if size >= scanChunk/4 {
		if k, err := o.src.ReadAt(buf, from); int64(k) < size || err != nil && err != io.EOF {
			return buf, 0
		}
	} else {
		// A few lines between edited ones: from the block they share.
		for k := int64(0); k < size; {
			chunk, err := o.blockAt(from + k)
			if err != nil || len(chunk) == 0 {
				return buf, 0
			}
			k += int64(copy(buf[k:], chunk))
		}
	}
	if end == o.nlines && !o.lastHasNewline {
		buf = append(buf, '\n')
	}
	return buf, end - oln
}
