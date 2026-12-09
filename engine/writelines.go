package engine

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"syscall"

	"govi/engine/buffer"
)

// writeLinesTo writes buffer lines [l1,l2] to f, each followed by a newline,
// and closes f. It is nvi's ex_writefp (ex/ex_write.c): the lines go through
// a buffer (nvi uses stdio), every write is checked, and the data is flushed,
// fsync'ed when f is a regular file, and the file closed, each step checked.
// A failure at any step is returned with the counts of the lines and bytes
// that were handed to the buffer, and f is closed. An interrupt flushes what
// was buffered and returns errInterrupted, so an interrupted append keeps the
// lines before it, as nvi's loop breaks and still flushes.
func (e *Engine) writeLinesTo(f *os.File, l1, l2 int64) (lines, bytes int64, err error) {
	s := e.scr
	w := bufio.NewWriterSize(f, 64<<10)
	var lineBuf []byte
	fail := func(err error) (int64, int64, error) {
		f.Close()
		return lines, bytes, err
	}
	for i := l1; i <= l2; i++ {
		if e.Interrupted() {
			w.Flush()
			return fail(errInterrupted)
		}
		line, gerr := s.store.Get(i)
		if gerr != nil {
			return fail(gerr)
		}
		// Raw-byte runes go back to the bytes they came from.
		lineBuf = buffer.AppendEncoded(lineBuf[:0], line)
		lineBuf = append(lineBuf, '\n')
		if _, werr := w.Write(lineBuf); werr != nil {
			return fail(werr)
		}
		bytes += int64(len(lineBuf))
		lines++
	}
	if err := w.Flush(); err != nil {
		return fail(err)
	}
	if err := fsyncRegular(f); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		return lines, bytes, err
	}
	return lines, bytes, nil
}

// fsyncRegular fsyncs f when it is a regular file, as nvi's ex_writefp does
// ("I don't trust NFS"); a device or FIFO is not synced. It is a plain
// fsync(2), as nvi's: Go's File.Sync on Darwin is F_FULLFSYNC, which is much
// slower and more than nvi asks for.
func fsyncRegular(f *os.File) error {
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	if cerr := rc.Control(func(fd uintptr) {
		for {
			serr = syscall.Fsync(int(fd))
			if serr != syscall.EINTR {
				return
			}
		}
	}); cerr != nil {
		return cerr
	}
	if serr != nil {
		return &os.PathError{Op: "fsync", Path: f.Name(), Err: serr}
	}
	return nil
}

// errFileTruncated marks a failed write that had already truncated the
// destination file, so part of its old contents is lost: only the in-place
// fallback (writeLinesInPlace) can do that, as the temp+rename write leaves
// the old file untouched until the rename.
type errFileTruncated struct{ err error }

func (t errFileTruncated) Error() string { return t.err.Error() }
func (t errFileTruncated) Unwrap() error { return t.err }

// writeFailErr is the message for a failed write of the file name: nvi's
// M_SYSERR "Error: name: reason" from ex_writefp, then, when the file was
// truncated, file_write's "name: WARNING: FILE TRUNCATED" (common/exf.c).
// nvi truncates the file in place before writing, so it always adds the
// warning to a failed write that is not an append; govi's temp+rename write
// leaves the old file whole, and says so only when it did truncate it.
func writeFailErr(name string, err error) error {
	// A buffer line that could not be read is reported as nvi's db_err
	// does (common/vi_db1.c), not as a failure of the file written.
	var re *buffer.ReadError
	if errors.As(err, &re) {
		return fmt.Errorf("Error: unable to retrieve line %d", re.Line)
	}
	msg := fileSysErr(name, err)
	var t errFileTruncated
	if errors.As(err, &t) {
		return fmt.Errorf("%s\n%s: WARNING: FILE TRUNCATED", msg.Error(), name)
	}
	return msg
}
