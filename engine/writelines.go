package engine

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"govi/engine/buffer"
)

// writeLinesTo writes buffer lines [l1,l2] to f, each followed by a newline
// (but the last with noeol set), and closes f. It is nvi's ex_writefp (ex/ex_write.c): the lines are written
// many at a time (buffer.WriteLines; nvi uses stdio), every write is checked,
// and the data is fsync'ed when f is a regular file, and the file closed, each
// step checked.
// A failure at any step is returned with the counts of the lines and bytes
// that were written, and f is closed. An interrupt returns errInterrupted
// after whole lines, so an interrupted append keeps the lines before it, as
// nvi's loop breaks and still flushes.
func (e *Engine) writeLinesTo(f *os.File, l1, l2 int64, noeol bool) (lines, bytes int64, err error) {
	lines, bytes, err = e.writeLinesOn(f, e.writeInterrupted, l1, l2, noeol)
	if err == nil {
		err = fsyncRegular(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return lines, bytes, err
}

// writeLinesOn writes the lines to f, until stop returns true.
func (e *Engine) writeLinesOn(f io.Writer, stop func() bool, l1, l2 int64, noeol bool) (lines, bytes int64, err error) {
	lines, bytes, err = buffer.WriteLines(e.scr.store, f, l1, l2, noeol, stop)
	if err == buffer.ErrStopped {
		err = errInterrupted
	}
	return lines, bytes, err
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

// writeFailErr is the message for a failed write of the file name: nvi's
// M_SYSERR "Error: name: reason" from ex_writefp, then, when the file was
// truncated, file_write's "name: WARNING: FILE TRUNCATED" (common/exf.c).
// nvi adds the warning to every failed write that is not an append; govi
// adds it when the file was truncated (writeLines), which is every failure
// after the file was opened, and then says where the text is safe when a
// safety copy was made (D522).
func writeFailErr(name string, err error) error {
	// A buffer line that could not be read is reported as nvi's db_err
	// does (common/vi_db1.c), not as a failure of the file written.
	var msg error
	var re *buffer.ReadError
	if errors.As(err, &re) {
		msg = fmt.Errorf("Error: unable to retrieve line %d", re.Line)
	} else {
		msg = fileSysErr(name, err)
	}
	var t errFileTruncated
	if errors.As(err, &t) {
		m := fmt.Sprintf("%s\n%s: WARNING: FILE TRUNCATED", msg.Error(), name)
		if t.copyName != "" {
			m += "\nThe text is in a recovery file; recover it with vi -r " + t.copyName
		}
		return errors.New(m)
	}
	return msg
}
