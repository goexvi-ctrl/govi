package engine

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// makeBackup copies the current on-disk contents of the file being written to a
// backup file before the write overwrites it, when the backup option is set
// (nvi common/exf.c file_backup). The option is a name pattern: '%' expands to
// the current file name, '%%' is a literal '%', and a leading 'N' requests a
// versioned backup whose name ends in an incrementing number. It is a no-op
// when backup is unset or the file does not exist yet. given is the file's
// name as the write names it, for messages about reading it.
//
// The backup is opened as nvi opens it, "avoiding lurkers": a name that does
// not exist is created with O_CREAT|O_EXCL, so a dangling symbolic link there
// is "File exists" and nothing is created at its target. A name that exists
// must be (after following any link, as stat does) a regular file owned by
// the user and readable and writable by no one else; it is then truncated
// and rewritten. govi re-makes those tests on the file it opened, so a name
// swapped between the test and the open cannot redirect the write either.
//
// Messages name the backup as the option gives it (nvi's bname): "%.bak: not
// owned by you", "Error: %.bak: File exists". A failure to copy names the
// expanded backup name, and the backup is removed, as nvi does.
func (e *Engine) makeBackup(target, given string) error {
	pat := strings.TrimSpace(e.scr.opts.Str("backup"))
	if pat == "" {
		return nil
	}
	// Open the file first: if it is not there there is nothing to back up
	// (nvi does this before expanding the name).
	src, err := os.Open(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fileSysErr(given, err)
	}
	defer src.Close()
	versioned := strings.HasPrefix(pat, "N")
	if versioned {
		pat = pat[1:]
	}
	name := expandBackupPercent(pat, e.scr.name)
	if name == "" {
		return fmt.Errorf("backup: empty backup file name")
	}
	bname := e.resolvePath(name)
	if versioned {
		n, err := nextBackupVersion(bname)
		if err != nil {
			// nvi names the directory scan's failure by the expanded
			// name, without the number.
			return fileSysErr(name, err)
		}
		v := strconv.Itoa(n)
		bname, name = bname+v, name+v
	}
	dst, err := openBackup(bname, pat)
	if err != nil {
		return err
	}
	_, err = io.Copy(struct{ io.Writer }{dst}, markRead{src})
	if err == nil {
		if err = dst.Close(); err != nil {
			return fileSysErr(name, err)
		}
		return nil
	}
	dst.Close()
	os.Remove(bname)
	var rerr *readErr
	if errors.As(err, &rerr) {
		return fileSysErr(given, rerr.err)
	}
	return fileSysErr(name, err)
}

// readErr marks a failure to read the file being backed up, as opposed to a
// failure to write its backup.
type readErr struct{ err error }

func (r *readErr) Error() string { return r.err.Error() }

// markRead marks its reader's errors as readErr. Being neither a WriterTo
// nor an os.File, it also keeps io.Copy to plain reads and writes.
type markRead struct{ r io.Reader }

func (m markRead) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	if err != nil && err != io.EOF {
		err = &readErr{err}
	}
	return n, err
}

// openBackup opens the backup file path for writing, by nvi's rules (see
// makeBackup). shown is the option's value, which names the backup in the
// messages.
func openBackup(path, shown string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		// Not there (or not reachable): create it, never through a link
		// and never over a file that appeared since the stat.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, fileSysErr(shown, err)
		}
		return f, nil
	}
	if msg := backupRefusal(info, shown); msg != "" {
		return nil, errors.New(msg)
	}
	// Open without O_TRUNC, and without blocking on a FIFO swapped in
	// since the stat, then test the file actually opened before it is
	// truncated.
	f, err := os.OpenFile(path, os.O_WRONLY|backupOpenFlags, 0)
	if err != nil {
		return nil, fileSysErr(shown, err)
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, fileSysErr(shown, err)
	}
	if msg := backupRefusal(fi, shown); msg != "" {
		f.Close()
		return nil, errors.New(msg)
	}
	if err := f.Truncate(0); err != nil {
		f.Close()
		return nil, fileSysErr(shown, err)
	}
	return f, nil
}

// backupRefusal is nvi file_backup's test of an existing backup file: its
// message when the file may not be used, or "".
func backupRefusal(info os.FileInfo, shown string) string {
	switch {
	case !info.Mode().IsRegular():
		return shown + ": not a regular file"
	case !backupOwned(info):
		return shown + ": not owned by you"
	case info.Mode().Perm()&0o066 != 0:
		// S_IRGRP|S_IWGRP|S_IROTH|S_IWOTH: execute bits do not count.
		return shown + ": accessible by a user other than the owner"
	}
	return ""
}

// expandBackupPercent replaces each unescaped '%' in the backup pattern with the
// current file name, and '%%' with a literal '%' (nvi argv_exp2's file-name
// expansion, restricted to the '%' current-file token).
func expandBackupPercent(pat, curName string) string {
	var b strings.Builder
	for i := 0; i < len(pat); i++ {
		if pat[i] != '%' {
			b.WriteByte(pat[i])
			continue
		}
		if i+1 < len(pat) && pat[i+1] == '%' {
			b.WriteByte('%')
			i++
		} else {
			b.WriteString(curName)
		}
	}
	return b.String()
}

// nextBackupVersion returns the number to append to base for the next
// versioned backup: one more than the largest number after base's name in
// base's directory (nvi's leading-'N' versioned backups). A directory that
// cannot be read is an error, as nvi's opendir failure is.
func nextBackupVersion(base string) (int, error) {
	dir, prefix := filepath.Dir(base), filepath.Base(base)
	d, err := os.Open(dir)
	if err != nil {
		return 0, err
	}
	if fi, err := d.Stat(); err == nil && !fi.IsDir() {
		d.Close()
		return 0, &os.PathError{Op: "opendir", Path: dir, Err: syscall.ENOTDIR}
	}
	entries, _ := d.ReadDir(-1) // nvi does not check readdir's errors
	d.Close()
	max := 0
	for _, ent := range entries {
		if n := ent.Name(); strings.HasPrefix(n, prefix) {
			if v, ok := scanDecimal(n[len(prefix):]); ok && v > max {
				max = v
			}
		}
	}
	return max + 1, nil
}

// scanDecimal reads a number the way sscanf's %d does: leading white space,
// an optional sign, then digits; anything after them is ignored.
func scanDecimal(s string) (int, bool) {
	s = strings.TrimLeft(s, " \t\n\v\f\r")
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j == i {
		return 0, false
	}
	v, err := strconv.Atoi(s[:j])
	return v, err == nil
}
