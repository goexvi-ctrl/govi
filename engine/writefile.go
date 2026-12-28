package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"govi/engine/buffer"
)

// Writing a file (D522).
//
// A write goes into the file itself, as nvi's file_write does (common/exf.c:
// open(2) with O_CREAT|O_WRONLY and O_TRUNC or O_APPEND): a symbolic link
// stays a link and its target is written, every hard link sees the new text,
// the file keeps its inode, owner, group, mode, ACLs and extended
// attributes, a device such as /dev/null can be written, and so can a
// writable file in a directory the user cannot write.
//
// Writing in place loses the file's old text the moment it is truncated, so
// before an existing regular file is truncated govi makes a safety copy of
// the text being written, in the recovery directory and in the recovery
// file format (govi's own; nvi makes none). If the write then fails or is
// cut short (a full disk, a crash, a kill, a power loss), "vi -r NAME"
// recovers the text. The writecopy option sets the largest text, in
// megabytes, that is copied; 0 turns the copy off. When the copy cannot be
// made the write is refused, and a forced write (w!) goes on without it.
//
// The one write that still replaces the file is a forced write of a file
// the user may not write (D110, decided 2026-12-07): it cannot be opened for
// writing, so the text goes to a temporary file beside it that is renamed
// over it, keeping its mode.

// writeReq describes one write of buffer lines to a file.
type writeReq struct {
	path   string // the file, resolved against the current directory
	shown  string // the file's name as given, for messages and for vi -r
	l1, l2 int64  // the lines written
	append bool   // :w >> file (nvi FS_APPEND)
	force  bool   // :w! (nvi FS_FORCE)
	own    bool   // the buffer's own file, and the buffer is named
	noeol  bool   // l2 is written without a newline (noEOLWrite)
	hint   string // ends a refusal the ! overrides ("; use ! to override")
}

// writeCopy is the safety copy made before a write truncates a file.
type writeCopy struct {
	path string // the recovery file holding the text
	name string // the name it is recovered by (vi -r name)
	own  bool   // it is the buffer's own recovery file (exf.recoverPath)
	made bool   // it did not exist before the write
}

// copyRefusedError refuses a write whose safety copy could not be made. It
// is a refusal, like "Read-only file, not written": the file is untouched,
// and the write does not count as a failed write (D523).
type copyRefusedError struct{ msg string }

func (c *copyRefusedError) Error() string { return c.msg }

// errFileTruncated marks a failed write that had already truncated the
// destination file, so its old contents are lost. copyName, when set, is the
// name a safety copy of the text can be recovered by (vi -r copyName).
type errFileTruncated struct {
	err      error
	copyName string
}

func (t errFileTruncated) Error() string { return t.err.Error() }
func (t errFileTruncated) Unwrap() error { return t.err }

// testWriteFault, when set by a test, is called once a write has truncated
// its file and before it writes the text; an error it returns fails the
// write there (a full disk or a crash, which a test cannot easily make).
var testWriteFault func(path string) error

// noEOLWrite reports whether a write of lines up to l2 leaves out the final
// newline (the fixeol option, D599): fixeol is off, the file was read without
// one, and l2 is the last line of the buffer. An empty last line keeps its
// newline: without it the line would not be in the file. An append always ends
// with one, so that the next append starts a line.
func (e *Engine) noEOLWrite(l2 int64, appended bool) bool {
	s := e.scr
	n := s.store.Lines()
	return s.noeol && !appended && !s.opts.Bool("fixeol") && n > 0 && l2 >= n && len(s.lineRunes(n)) > 0
}

// writeLines writes buffer lines [r.l1, r.l2] to r.path and returns the
// line and byte counts written, and whether the file was replaced by a
// rename (the D110 case), which gives it a new inode.
func (e *Engine) writeLines(r writeReq) (lines, bytes int64, replaced bool, err error) {
	s := e.scr
	fi, statErr := os.Stat(r.path)
	existed := statErr == nil
	// The range is addressed against lineCount(), which reports a phantom
	// blank line for an emptied store; clamp to the real line count so
	// writing an emptied buffer produces 0 bytes, not a spurious "\n".
	if n := s.store.Lines(); r.l2 > n {
		r.l2 = n
	}
	if existed && fi.Mode()&os.ModeNamedPipe != 0 {
		// Nothing to truncate, and a wait for the reader that a ^C ends.
		f, err := e.openFIFO(r.path, os.O_WRONLY)
		if err != nil {
			return 0, 0, false, err
		}
		lines, bytes, err = e.writeLinesOn(f, e.stopWaiting, r.l1, r.l2, r.noeol)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return lines, bytes, false, err
	}
	if r.append {
		// 0666: a missing file gets 0666 less the umask, as nvi's open(2)
		// in common/exf.c:file_write. An append truncates nothing, so it
		// needs no safety copy.
		f, err := os.OpenFile(r.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0666)
		if err != nil {
			return 0, 0, false, err
		}
		lines, bytes, err = e.writeLinesTo(f, r.l1, r.l2, r.noeol)
		return lines, bytes, false, err
	}
	// The file is opened without O_TRUNC: it is truncated only once the
	// safety copy is made. O_CREAT with 0666 gives a new file 0666 less
	// the umask, as nvi's open(2).
	f, err := os.OpenFile(r.path, os.O_WRONLY|os.O_CREATE, 0666)
	if err != nil {
		if r.force && existed && fi.Mode().IsRegular() && errors.Is(err, os.ErrPermission) {
			// D110: a forced write of a file without write permission
			// replaces it, keeping its mode. Its old text stays whole
			// until the rename, so no safety copy is needed. If that
			// fails too, the open's error is the one reported.
			if lines, bytes, rerr := e.replaceFile(r.path, r.l1, r.l2, r.noeol); rerr == nil {
				return lines, bytes, true, nil
			}
		}
		return 0, 0, false, err
	}
	ofi, err := f.Stat()
	if err != nil {
		f.Close()
		return 0, 0, false, err
	}
	regular := ofi.Mode().IsRegular()
	var cp *writeCopy
	want := false
	if regular && existed {
		// A line that cannot be read (D431) fails the write here, before
		// the file is touched.
		if want, err = e.wantCopy(r.l1, r.l2); err != nil {
			f.Close()
			return 0, 0, false, err
		}
	}
	if want {
		var why error
		cp, why = e.safetyCopy(r)
		if why != nil {
			msg := fmt.Sprintf("%s: no safety copy (%s)", r.shown, why.Error())
			if !r.force {
				f.Close()
				return 0, 0, false, &copyRefusedError{msg + ", not written" + r.hint}
			}
			// w! writes without the copy, and says so, as a forced
			// write reports a failed backup and goes on.
			e.msgErrQueued(msg)
		}
	}
	// A ^C that came before the file was touched stops the write there,
	// and leaves the file as it was.
	if e.writeInterrupted() {
		f.Close()
		e.dropCopy(cp)
		return 0, 0, false, errInterrupted
	}
	// A device or FIFO is not truncated (O_TRUNC has no effect on one).
	if regular {
		if err := f.Truncate(0); err != nil {
			f.Close()
			e.dropCopy(cp)
			return 0, 0, false, err
		}
	}
	// From here a failure loses the file's old text, as nvi's failed write
	// does (FILE TRUNCATED): the safety copy, if made, is kept.
	if testWriteFault != nil {
		if ferr := testWriteFault(r.path); ferr != nil {
			f.Close()
			return 0, 0, false, e.truncatedErr(r.path, cp, ferr)
		}
	}
	lines, bytes, err = e.writeLinesTo(f, r.l1, r.l2, r.noeol)
	if err != nil {
		return 0, 0, false, e.truncatedErr(r.path, cp, err)
	}
	e.dropCopy(cp)
	return lines, bytes, false, nil
}

// truncatedErr is the error of a write that failed after it truncated path.
// The safety copy cp, if any, is kept for good (keepCopy), and the error
// names it.
func (e *Engine) truncatedErr(path string, cp *writeCopy, err error) error {
	t := errFileTruncated{err: err}
	if cp != nil {
		e.keepCopy(path, cp)
		t.copyName = cp.name
	}
	return t
}

// wantCopy reports whether a write of lines [l1,l2] makes a safety copy:
// the writecopy option is not 0 and the text is no larger than it, in
// megabytes. Measuring the text reads every line, so a line that cannot be
// read is found here and returned, before the file is truncated.
func (e *Engine) wantCopy(l1, l2 int64) (bool, error) {
	limit := int64(e.scr.opts.Int("writecopy"))
	if limit <= 0 {
		return false, nil
	}
	limit <<= 20
	_, _, err := buffer.WriteLines(e.scr.store, &sizeLimit{limit}, l1, l2, false, nil)
	if err == errOverLimit {
		return false, nil
	}
	return err == nil, err
}

var errOverLimit = errors.New("over the limit")

// sizeLimit is a writer that keeps nothing and fails once more than left
// bytes have been written.
type sizeLimit struct{ left int64 }

func (s *sizeLimit) Write(p []byte) (int, error) {
	if s.left -= int64(len(p)); s.left < 0 {
		return 0, errOverLimit
	}
	return len(p), nil
}

// safetyCopy writes the safety copy of a write (see the top of this file)
// and fsyncs it. For the buffer's own file it is the buffer's recovery file,
// brought up to date, or made when the buffer has none (an unmodified
// buffer): it holds the whole buffer, which also covers a write of part of
// it, and "vi -r NAME" finds it by the buffer's name. For any other file,
// and for an unnamed buffer, it is a recovery file of its own, holding the
// lines written and recorded as the text of the file written, so "vi -r
// FILE" recovers exactly what the file was to hold. It returns why the copy
// could not be made.
func (e *Engine) safetyCopy(r writeReq) (*writeCopy, error) {
	x := e.scr.exf
	if r.own && !x.recoverOff {
		return e.ownSafetyCopy(x)
	}
	// A buffer whose recovery is off gets a copy of its own, named for it.
	name := r.shown
	l1, l2, noeol := r.l1, r.l2, r.noeol
	if r.own {
		name = x.name
		l1, l2, noeol = 1, x.store.Lines(), x.noeol
	}
	if strings.Contains(name, "\n") {
		return nil, errors.New("Files with newlines in the name are unrecoverable")
	}
	dir, err := e.copyDir()
	if err != nil {
		return nil, err
	}
	path, err := newRecoveryText(dir, recoveryFilePrefix(name), name, x.store, l1, l2, noeol)
	if err != nil {
		return nil, copyErr(e.recdirShown(dir), err)
	}
	return &writeCopy{path: path, name: name, made: true}, nil
}

// ownSafetyCopy brings x's recovery file up to date as the safety copy of a
// write of x's own file, making it when x has none. As syncRecovery does, a
// recovery file named for an old name of the buffer is replaced by one named
// for the current one.
func (e *Engine) ownSafetyCopy(x *exf) (*writeCopy, error) {
	prefix := recoveryFilePrefix(x.name)
	old := x.recoverPath
	if old != "" && strings.HasPrefix(filepath.Base(old), prefix) {
		if err := x.writeRecovery(old); err != nil {
			return nil, copyErr(old, err)
		}
		x.recoverDirty = false
		x.recoverSync = time.Now()
		return &writeCopy{path: old, name: x.name, own: true}, nil
	}
	var dir string
	if old != "" {
		dir = filepath.Dir(old)
	} else {
		var err error
		if dir, err = e.copyDir(); err != nil {
			return nil, err
		}
	}
	path, err := x.newRecovery(dir, prefix)
	if err != nil {
		return nil, copyErr(e.recdirShown(dir), err)
	}
	if old != "" {
		os.Remove(old)
	}
	x.recoverPath = path
	x.recoverDirty = false
	x.recoverSync = time.Now()
	return &writeCopy{path: path, name: x.name, own: true, made: old == ""}, nil
}

// copyDir returns the recovery directory for a safety copy, making it (mode
// 0700) when it is missing, or why it cannot be used.
func (e *Engine) copyDir() (string, error) {
	shown := e.scr.opts.Str("recdir")
	if shown == "" {
		return "", errors.New("No recdir edit option specified")
	}
	dir := e.resolvePath(shown)
	fi, err := os.Stat(dir)
	if os.IsNotExist(err) {
		if err = os.Mkdir(dir, 0o700); err == nil {
			return dir, nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("%s: %s", shown, sysErrString(err))
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%s: %s", shown, sysErrText(syscall.ENOTDIR))
	}
	return dir, nil
}

// copyErr says why a safety copy could not be written: shown names where it
// was to go -- the recovery directory as the recdir option gives it, or the
// existing recovery file that could not be brought up to date. A new file
// that could not be written is not named: it is gone.
func copyErr(shown string, err error) error {
	var pf *preserveFailed
	if errors.As(err, &pf) {
		err = pf.err
	}
	return fmt.Errorf("%s: %s", shown, sysErrString(err))
}

// dropCopy removes the safety copy cp once it is not needed (the write
// succeeded, or failed before it touched the file), when it was made for the
// write: a copy of its own, or a recovery file the buffer would not have
// had, as it is unmodified. A recovery file the buffer already had is left.
func (e *Engine) dropCopy(cp *writeCopy) {
	if cp == nil || !cp.made {
		return
	}
	if cp.own {
		if x := e.scr.exf; !x.modified && x.recoverPath == cp.path {
			x.removeRecovery()
		}
		return
	}
	os.Remove(cp.path)
}

// keepCopy keeps the safety copy cp of a write to path that failed after it
// truncated the file: the text it holds may now be nowhere else on disk. It
// is never removed by this session -- not by a clean exit, nor by :q! -- so
// the "vi -r" the failure message points to works; it goes only when a later
// write of the whole buffer to path succeeds (dropKeptCopies). The buffer's
// own recovery file is let go of: a later change makes a new one.
func (e *Engine) keepCopy(path string, cp *writeCopy) {
	x := e.scr.exf
	if cp.own && x.recoverPath == cp.path {
		x.recoverPath = ""
		x.recoverDirty = x.modified
	}
	// Recover does not take it over as a buffer's own recovery file
	// (ownRecovery), which a later write or exit would remove.
	e.preserved = append(e.preserved, cp.path)
	x.keptCopies = append(x.keptCopies, keptCopy{target: path, path: cp.path})
}

// keptCopy is a safety copy kept after a write to target failed (keepCopy).
type keptCopy struct {
	target string // the file the write was to, resolved
	path   string // the recovery file
}

// dropKeptCopies removes the safety copies x kept after failed writes to
// target, once the whole buffer has been written there.
func (x *exf) dropKeptCopies(target string) {
	kept := x.keptCopies[:0]
	for _, k := range x.keptCopies {
		if k.target == target {
			os.Remove(k.path)
			continue
		}
		kept = append(kept, k)
	}
	x.keptCopies = kept
}

// replaceFile writes lines [l1,l2] to a temporary file beside path and
// renames it over path, giving it path's mode: the forced write of a file
// without write permission (D110). The temporary file is 0600 until it is
// written, so a private file's text is never readable through it. When path is
// a symbolic link the file it leads to is replaced, and the link stays.
func (e *Engine) replaceFile(path string, l1, l2 int64, noeol bool) (lines, bytes int64, err error) {
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return 0, 0, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".govi-*")
	if err != nil {
		return 0, 0, err
	}
	tmpName := tmp.Name()
	// A failed or interrupted write removes the partial temp file, so the
	// original is left untouched.
	lines, bytes, err = e.writeLinesTo(tmp, l1, l2, noeol)
	if err == nil {
		mode := info.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid)
		err = os.Chmod(tmpName, mode)
	}
	if err == nil {
		err = os.Rename(tmpName, path)
	}
	if err != nil {
		os.Remove(tmpName)
		return 0, 0, err
	}
	return lines, bytes, nil
}
