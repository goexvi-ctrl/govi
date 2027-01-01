package engine

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"govi/engine/buffer"
)

// Crash recovery. While a buffer has unsaved changes, the engine keeps a
// recovery file in the recovery directory (the recdir option). If the editor or
// system dies, the changes can be recovered with `nvi -r file` or `:recover`.
// This corresponds to nvi's preserve/recover machinery (common/recover.c),
// though the on-disk format is govi's own.
//
// The recovery file is a text file beginning with a small header so it can be
// scanned and matched to its original file:
//
//	govi recovery
//	File: <the file's name as edited>
//	Time: <unix seconds>
//	Lines: <n>
//	Noeol: 1		(only when the file's last line has no newline)
//	<blank line>
//	<line 1>
//	<line 2>
//	...
//
// As in nvi, an editor holds an advisory lock on the recovery file of each
// file it has open (exf.recoverF), and -r, :recover and the look on open pass
// over a locked one: "If it's locked, it's live" (rcv_list, rcv_read).
// Without that a second editor could recover the file of one that is still
// running, and remove it with its own :w or :q!.

// recoverInterval throttles automatic recovery syncs during editing.
const recoverInterval = 30 * time.Second

const recoverMagic = "govi recovery"

// recdir returns (creating if needed) the recovery directory. A relative
// recdir is taken from the editor's current directory, which :cd changes
// (nvi does chdir, and opens the directory by its name).
func (e *Engine) recdir() string {
	dir := e.scr.opts.Str("recdir")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "vi.recover")
	}
	dir = e.resolvePath(dir)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		os.MkdirAll(filepath.Dir(dir), 0o700)
		makeRecdir(dir)
	}
	return dir
}

// makeRecdir creates the recovery directory dir, not its parents, for every
// user of the system: they share the default one. The recovery files are
// readable and writable by their owner only, and the sticky bit keeps other
// users from removing them (nvi rcv_tmp, common/recover.c). The chmod is
// there because the umask cuts down the mode given to mkdir. A directory
// that exists already keeps its mode.
func makeRecdir(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	os.Chmod(dir, 0o777|os.ModeSticky)
	return nil
}

// noteRecovery is called after each change to keep the current file's
// recovery file current. The first change writes it immediately; later
// changes are throttled and otherwise flushed when the editor goes idle (see
// the frontend).
//
// Each file has its own recovery file (exf.recoverPath, nvi ep->rcv_path):
// with several files open in split screens, each one's changes go to its own
// file, and writing or leaving one file does not touch another's.
func (e *Engine) noteRecovery() {
	x := e.scr.exf
	if x == nil || x.name == "" || x.recoverOff {
		return
	}
	// The first change is nvi's rcv_init. It puts a busy message on
	// LASTLINE and BUSY_OFF then clears that line, because vs_resolve
	// has already set totalcount back to 0 (vs_busy). Later changes
	// sync quietly and leave the status row alone.
	first := x.recoverPath == "" || x.recoverEarly
	x.recoverDirty = true
	if err := e.syncRecovery(x, first); err != nil {
		e.recoveryFailed(err)
	}
	x.recoverEarly = false
	if first && e.scr.mode == ModeCommand && e.scr.marea == nil {
		// Not over a message in use (nvi vs_busy: totalcount != 0).
		e.scr.rcvSwept = len(e.mapMsgs) == 0
	}
}

// noteInsertRecovery keeps the recovery file current while text is typed: an
// insert is one change however long it gets, and noteRecovery sees only its
// end. A pause in the typing is the host's to notice (NeedsRecoverySync);
// this is for typing without one.
func (e *Engine) noteInsertRecovery() {
	x := e.scr.exf
	if m := e.scr.mode; (m != ModeInsert && m != ModeReplace) || x == nil || !x.recoverDirty {
		return
	}
	if x.recoverSync.IsZero() {
		x.recoverSync = time.Now() // the interval starts at the first key
		return
	}
	if err := e.syncRecovery(x, false); err != nil {
		e.recoveryFailed(err)
	}
}

// NeedsRecoverySync reports that some file has changes not yet in its recovery
// file, so a host can flush them with SyncRecovery after a brief idle.
func (e *Engine) NeedsRecoverySync() bool {
	if e.Paused() {
		return false // the command that waits is not done
	}
	need := false
	e.eachExf(func(x *exf) {
		if x.recoverDirty && x.modified && !x.recoverOff && x.name != "" {
			need = true
		}
	})
	return need
}

// SyncRecovery forces the recovery file of every modified file up to date.
// Hosts may call it on a timer; a fatal signal calls it too. A file whose
// recovery file cannot be written is reported, and recovery is turned off
// for it (syncRecovery). As a host calls it between keys, it shows the
// report itself.
func (e *Engine) SyncRecovery() {
	if e.Paused() {
		return
	}
	var errs []error
	e.eachExf(func(x *exf) {
		if err := e.syncRecovery(x, true); err != nil {
			errs = append(errs, err)
		}
	})
	if len(errs) == 0 {
		return
	}
	for _, err := range errs {
		e.recoveryFailed(err)
	}
	if e.showRecoveryMsgs() {
		// The report replaces whatever the status row showed.
		s := e.scr
		s.msg, s.msgKind = "", MsgNone
		e.statusMsg = ""
		e.viResolve()
		e.fe.Render(e.curView(), ChangeSet{Full: true})
	}
}

// notRecoverableMsg follows the report of a recovery file that could not
// be made (nvi common/recover.c rcv_init, rcv_tmp).
const notRecoverableMsg = "Modifications not recoverable if the session fails"

// syncRecovery brings x's recovery file up to date when it is behind (at
// once with force, else at most every recoverInterval).
//
// When the file cannot be written, recovery is turned off for x for good,
// as nvi clears F_RCV_ON (common/recover.c), and the messages for it are
// returned. The first write is nvi's rcv_init, made when the file is first
// modified: "Error: <recdir>: <reason>" when no file can be made in the
// recovery directory, "Error: Preservation failed: <name>: <reason>" when
// it cannot be written, each followed by notRecoverableMsg. A later write is
// rcv_sync: "Error: File backup failed: <recovery file>: <reason>". The
// recovery file last written, if any, is kept: it holds the text as it was
// then, and goes when the file is written or left, as it would have.
//
// A recovery file is never left empty or part written: the text is written
// to a temporary file in the same directory and fsynced before it is
// renamed over the recovery file (as nvi fsyncs its backing file), and a
// file that cannot be written is removed.
func (e *Engine) syncRecovery(x *exf, force bool) error {
	if x.recoverOff || !x.modified || x.name == "" || !x.recoverDirty {
		return nil
	}
	if !force && time.Since(x.recoverSync) < recoverInterval {
		return nil
	}
	x.recoverSync = time.Now()
	x.recoverDirty = false
	prefix := recoveryFilePrefix(x.name)
	if x.recoverPath == "" {
		dir := e.recdir()
		if err := x.newRecovery(dir, prefix); err != nil {
			x.recoverOff = true
			var pf *preserveFailed
			if errors.As(err, &pf) {
				return fmt.Errorf("Error: Preservation failed: %s: %s\n%s", pf.path, sysErrString(pf.err), notRecoverableMsg)
			}
			return fmt.Errorf("Error: %s: %s\n%s", e.recdirShown(dir), sysErrString(err), notRecoverableMsg)
		}
		x.recoverEarly = true // noteRecovery clears it
		return nil
	}
	dir := filepath.Dir(x.recoverPath)
	var err error
	if strings.HasPrefix(filepath.Base(x.recoverPath), prefix) {
		err = x.rewriteRecovery()
	} else {
		// The buffer's name changed since the file was made (:f name, or
		// a temporary buffer written to a named file): the text goes to a
		// new file named for it, so a scan that reads only the files
		// named for a file (scanRecovery) finds every file a scan of
		// them all would, and the old one goes once the new one is in
		// place.
		err = x.newRecovery(dir, prefix)
	}
	if err != nil {
		x.recoverOff = true
		return fmt.Errorf("Error: File backup failed: %s: %s", x.recoverPath, sysErrString(err))
	}
	return nil
}

// recoveryFailed reports the messages of a recovery file that could not be
// written (syncRecovery). In ex they are written out at once. In vi they
// are kept in recoverMsgs until they can be shown (showRecoveryMsgs): ahead
// of the command's own message, or of an ex command's (runColon), as nvi's
// message queue shows them.
func (e *Engine) recoveryFailed(err error) {
	for _, m := range strings.Split(err.Error(), "\n") {
		// A change made by a script's command carries its place
		// ("script, N: "), as nvi's msgq gives it.
		m = e.placeMsg(m)
		switch {
		case e.startup:
			e.startupError(m)
		case e.scr.mode == ModeExText:
			e.exEchoMsg(m, MsgError)
		case e.inColon:
			e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: MsgError})
		default:
			e.recoverMsgs = append(e.recoverMsgs, queuedMsg{text: m, kind: MsgError})
		}
	}
}

// showRecoveryMsgs puts the kept report of a recovery file that could not
// be written (recoveryFailed) at the head of the message queue, when the
// screen is in command mode with nothing waiting for a key, and reports
// whether it did.
func (e *Engine) showRecoveryMsgs() bool {
	s := e.scr
	if len(e.recoverMsgs) == 0 || s.mode != ModeCommand || s.marea != nil {
		return false
	}
	e.msgQueue = append(e.recoverMsgs, e.msgQueue...)
	e.recoverMsgs = nil
	return true
}

// ReportRecoveryAtStartup asks that an open-time recovery failure be
// printed before the first screen. The host sets it for ex, a batch
// script, and vi -c: nvi's file_init then still runs on the ex screen
// (common/main.c leaves SC_EX set when there is a -c command).
func (e *Engine) ReportRecoveryAtStartup() { e.rcvAtStartup = true }

// showOpenRecovery shows a recovery report saved at open (armRecovery) on
// the first screen, with the file's status line. nvi's vs_resolve does
// that when SC_SCR_VI is first set.
func (e *Engine) showOpenRecovery() {
	if e.showRecoveryMsgs() {
		e.viResolve()
	}
}

// armRecovery is nvi's rcv_tmp (common/recover.c), called when a file is
// first edited. It does not create a backing file. nvi's vi.XXXXXX is the
// DB store it keeps from open; govi's recovery file is the modification
// snapshot and must not exist until the first change. A missing directory
// is created mode 0700, as recdir creates it, rather than nvi's 01777.
// Failure turns recovery off for this file until it is edited again.
func (e *Engine) armRecovery(x *exf) {
	if x == nil || x.name == "" || x.recoverChk || x.recoverOff {
		return
	}
	x.recoverChk = true
	if err := e.recoveryDirReady(); err != nil {
		x.recoverOff = true
		e.reportRecoveryOpen(err)
		return
	}
	// Newlines delimit the mail headers nvi writes (rcv_tmp). The
	// directory was usable, so this is the failure that is reported.
	if strings.Contains(x.name, "\n") {
		x.recoverOff = true
		e.reportRecoveryOpen(fmt.Errorf("Files with newlines in the name are unrecoverable\n%s", notRecoverableMsg))
	}
}

// recoveryDirReady reports whether the recovery directory can hold a
// recovery file: nvi rcv_tmp's empty-option test, stat and mkdir, before
// it creates vi.XXXXXX. The message names the option as it was given.
func (e *Engine) recoveryDirReady() error {
	shown := e.scr.opts.Str("recdir")
	if shown == "" {
		return fmt.Errorf("No recdir edit option specified\n%s", notRecoverableMsg)
	}
	dir := e.resolvePath(shown)
	fi, err := os.Stat(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			return recoveryDirMsg(shown, err)
		}
		// mkdir of the final component only. A missing parent is
		// "No such file or directory", as nvi's mkdir reports it.
		if mkErr := makeRecdir(dir); mkErr != nil {
			return recoveryDirMsg(shown, mkErr)
		}
		return nil
	}
	if !fi.IsDir() {
		return recoveryDirMsg(shown, syscall.ENOTDIR)
	}
	if werr := recdirWriteErr(dir); werr != nil {
		return recoveryDirMsg(shown, werr)
	}
	return nil
}

// recoveryDirMsg is rcv_tmp's M_SYSERR on the directory plus the line that
// follows every such failure.
func recoveryDirMsg(shown string, err error) error {
	return fmt.Errorf("Error: %s: %s\n%s", shown, sysErrString(err), notRecoverableMsg)
}

// reportRecoveryOpen shows the two lines rcv_tmp queues. A live vi or ex
// session uses the same route as a failed recovery write. At startup, ex,
// a batch script and vi -c print them before the screen; vi with no -c
// keeps them for the first screen (recoveryFailed's default).
func (e *Engine) reportRecoveryOpen(err error) {
	if e.rcvAtStartup && !e.inColon && e.scr.mode != ModeExText && !e.startup {
		for _, m := range strings.Split(err.Error(), "\n") {
			if m == "" {
				continue
			}
			e.startupError(e.placeMsg(m))
		}
		return
	}
	e.recoveryFailed(err)
}

// recdirShown is the recovery directory dir as nvi names it in a message:
// the recdir option's value, as given.
func (e *Engine) recdirShown(dir string) string {
	if v := e.scr.opts.Str("recdir"); v != "" {
		return v
	}
	return dir
}

// preserveFailed is a recovery file that was made but could not be
// written: path names it, err is why.
type preserveFailed struct {
	path string
	err  error
}

func (p *preserveFailed) Error() string { return p.path + ": " + p.err.Error() }
func (p *preserveFailed) Unwrap() error { return p.err }

// newRecovery writes x's text to a new recovery file in dir whose name
// begins with prefix, and makes it x's recovery file, locked, in place of the
// one x has. The text is written and synced first; the name is made only
// then, and the text renamed onto it at once. An error making a file in dir
// is returned as it is; one writing it is a *preserveFailed. Nothing is left
// behind on failure, and x keeps the recovery file it has.
func (x *exf) newRecovery(dir, prefix string) error {
	path, f, err := newRecoveryText(dir, prefix, x.name, x.store, 1, x.store.Lines(), x.log.NoEOL, true)
	if err != nil {
		return err
	}
	if x.recoverPath != "" {
		os.Remove(x.recoverPath)
	}
	x.releaseRecovery()
	x.recoverPath, x.recoverF = path, f
	return nil
}

// newRecoveryText is newRecovery for lines [l1,l2] of store, recorded as the
// text of the file name. A write's safety copy of text that is not a whole
// buffer of that name (writeLines) is made with it. With live set the file
// is locked, and the lock returned, nil where there are none.
func newRecoveryText(dir, prefix, name string, store buffer.LineStore, l1, l2 int64, noeol, live bool) (string, *os.File, error) {
	tmp, err := writeRecoveryTemp(dir, name, store, l1, l2, noeol)
	if err != nil {
		if tmp == "" {
			return "", nil, err
		}
		return "", nil, &preserveFailed{tmp, err}
	}
	f, err := os.CreateTemp(dir, prefix)
	if err != nil {
		os.Remove(tmp)
		return "", nil, err
	}
	path := f.Name()
	f.Close()
	var lock *os.File
	if live {
		lock, _ = lockRecovery(tmp)
	}
	if err := installRecovery(tmp, path); err != nil {
		closeLock(lock)
		os.Remove(path)
		return "", nil, &preserveFailed{path, err}
	}
	return path, lock, nil
}

// rewriteRecovery brings x's recovery file up to date, replacing it only once
// the new text is safely on disk. The new file is locked before it takes the
// name, so at no time is there an unlocked one.
func (x *exf) rewriteRecovery() error {
	tmp, err := writeRecoveryTemp(filepath.Dir(x.recoverPath), x.name, x.store, 1, x.store.Lines(), x.log.NoEOL)
	if err != nil {
		return err
	}
	f, _ := lockRecovery(tmp)
	if err := installRecovery(tmp, x.recoverPath); err != nil {
		closeLock(f)
		return err
	}
	x.releaseRecovery()
	x.recoverF = f
	return nil
}

// lockRecovery takes the lock that marks the recovery file path as that of a
// running editor. It is held until the file returned is closed, which is nil
// unless the result is lockSuccess. It does not depend on the lock option,
// which is about the files that are edited.
func lockRecovery(path string) (*os.File, lockResult) {
	// For writing, as NFS gives an exclusive lock on nothing less.
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, lockFailed
	}
	r := tryFileLock(f)
	if r != lockSuccess {
		f.Close()
		return nil, r
	}
	return f, r
}

// closeLock drops the lock f holds, if any.
func closeLock(f *os.File) {
	if f != nil {
		f.Close()
	}
}

// releaseRecovery drops the lock on x's recovery file, which then counts as
// one left behind.
func (x *exf) releaseRecovery() {
	closeLock(x.recoverF)
	x.recoverF = nil
}

// recoveryLive reports whether path is the recovery file of a file some other
// editor has open now. One of this editor's own does not count: it is for
// :recover to say what becomes of that (ownRecovery).
func (e *Engine) recoveryLive(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if !lockedElsewhere(f) {
		return false
	}
	live := true
	e.eachExf(func(x *exf) {
		if sameFile(x.recoverPath, path) {
			live = false
		}
	})
	return live
}

// writeRecovery writes x's text, with its header, to the recovery file path,
// replacing it only once the new text is safely on disk. The file is not
// locked: it is a snapshot, not the recovery file x keeps.
func (x *exf) writeRecovery(path string) error {
	tmp, err := writeRecoveryTemp(filepath.Dir(path), x.name, x.store, 1, x.store.Lines(), x.log.NoEOL)
	if err != nil {
		return err
	}
	return installRecovery(tmp, path)
}

// installRecovery renames the written temporary file tmp onto path and
// syncs the directory, so the new name survives a crash. tmp is removed if
// it cannot be renamed.
func installRecovery(tmp, path string) error {
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	fsyncDir(filepath.Dir(path))
	return nil
}

// writeRecoveryTemp writes lines [l1,l2] of store, with a header naming
// the file name, to a new temporary file in dir and fsyncs it, returning its
// name. On failure the file is removed; the name is "" when it could not be
// made at all.
func writeRecoveryTemp(dir, name string, store buffer.LineStore, l1, l2 int64, noeol bool) (string, error) {
	tmp, err := os.CreateTemp(dir, ".rec-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	err = writeRecoveryTo(tmp, name, store, l1, l2, noeol)
	if err == nil {
		err = fsyncRegular(tmp)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil && testRecoveryFault != nil {
		err = testRecoveryFault(tmpName)
	}
	if err != nil {
		os.Remove(tmpName)
		return tmpName, err
	}
	return tmpName, nil
}

// testRecoveryFault, when set by a test, is called with each temporary
// recovery file once it is written; an error it returns fails the write
// (a full disk, which a test cannot easily make).
var testRecoveryFault func(tmp string) error

// writeRecoveryTo writes lines [l1,l2] of store, with a header naming the
// file name, to f. The text always ends with a newline; noeol goes in the
// header.
func writeRecoveryTo(f *os.File, name string, store buffer.LineStore, l1, l2 int64, noeol bool) error {
	f.Chmod(0o600)
	// The File header is the name as edited, not an absolute path: nvi's
	// X-vi-recover-file header holds sp->frp->name (common/recover.c
	// rcv_mailfile), and rcv_read matches it with strcmp (findRecovery).
	n := l2 - l1 + 1
	if n < 0 {
		n = 0
	}
	extra := ""
	if noeol {
		extra = "Noeol: 1\n"
	}
	if _, err := fmt.Fprintf(f, "%s\nFile: %s\nTime: %d\nLines: %d\n%s\n", recoverMagic, name, time.Now().Unix(), n, extra); err != nil {
		return err
	}
	for i := max(l1, 1); i <= l2; i++ {
		lines, _, err := buffer.WriteLines(store, f, i, l2, false, nil)
		i += lines
		var re *buffer.ReadError
		switch {
		case err == nil:
			return nil
		case !errors.As(err, &re) && err != buffer.ErrNoSuchLine:
			return err
		}
		// A line that cannot be read is an empty one there.
		if _, err := f.WriteString("\n"); err != nil {
			return err
		}
	}
	return nil
}

// fsyncDir syncs the directory dir, so a file just renamed in it keeps its
// new name after a crash. A failure is ignored: not every file system can
// sync a directory, and the rename itself is done.
func fsyncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	if rc, err := d.SyscallConn(); err == nil {
		rc.Control(func(fd uintptr) {
			for syscall.Fsync(int(fd)) == syscall.EINTR {
			}
		})
	}
}

// sysErrString is the strerror text of the system error in err, for a
// message that names its own file.
func sysErrString(err error) string {
	var pe *fs.PathError
	var le *os.LinkError
	var se *os.SyscallError
	switch {
	case errors.As(err, &pe):
		err = pe.Err
	case errors.As(err, &le):
		err = le.Err
	case errors.As(err, &se):
		err = se.Err
	}
	return sysErrText(err)
}

// removeRecovery deletes x's recovery file (after a clean save, or when the
// last screen leaves the file: nvi file_end). The snapshots :preserve makes
// are separate files and are not touched: they survive for a later vi -r, as
// in nvi.
func (x *exf) removeRecovery() {
	if x.recoverPath != "" {
		os.Remove(x.recoverPath)
	}
	x.releaseRecovery()
	x.recoverPath = ""
	x.recoverDirty = false
}

// removeRecovery deletes the recovery files of every open file, for a clean
// exit of the whole editor.
func (e *Engine) removeRecovery() {
	e.eachExf((*exf).removeRecovery)
}

// recoveredFile holds a parsed recovery file.
type recoveredFile struct {
	path    string // recovery file path
	orig    string // the original file's name as edited (the File header)
	mtime   int64
	noeol   bool     // the file's last line had no newline
	bodyOff int64    // offset of the first text line, past the header
	lines   [][]rune // the text; nil until readRecoveryBody
}

// maxRecoveryHeader bounds how much of a file is read looking for the end of
// a recovery header, so a stray file that happens to start with the magic line
// is not read whole.
const maxRecoveryHeader = 64 << 10

// readRecoveryHeader reads only the header of a recovery file, up to the
// first blank line: enough to match it to a file and list it. Scanning the
// recovery directory reads nothing more; the text is read by readRecoveryBody
// when a file is actually recovered. nvi's rcv_list and rcv_read likewise read
// only the header lines of each file (common/recover.c).
//
// Only a regular file is opened: opening a FIFO would wait for a writer.
func readRecoveryHeader(path string) (*recoveredFile, error) {
	if fi, err := os.Stat(path); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a recovery file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(io.LimitReader(f, maxRecoveryHeader), 4096)
	line, err := br.ReadString('\n')
	if err != nil || strings.TrimSuffix(line, "\n") != recoverMagic {
		return nil, fmt.Errorf("%s: not a recovery file", path)
	}
	rec := &recoveredFile{path: path, bodyOff: int64(len(line))}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("%s: malformed recovery file", path)
		}
		rec.bodyOff += int64(len(line))
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "":
			return rec, nil
		case strings.HasPrefix(line, "File: "):
			rec.orig = strings.TrimPrefix(line, "File: ")
		case strings.HasPrefix(line, "Time: "):
			rec.mtime, _ = strconv.ParseInt(strings.TrimPrefix(line, "Time: "), 10, 64)
		case line == "Noeol: 1":
			rec.noeol = true
		}
	}
}

// readRecoveryBody reads the text of a recovery file whose header rec holds.
func readRecoveryBody(rec *recoveredFile) error {
	f, err := os.Open(rec.path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Seek(rec.bodyOff, io.SeekStart); err != nil {
		return err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	rec.lines = nil
	if body := string(data); body != "" {
		parts := strings.Split(body, "\n")
		if strings.HasSuffix(body, "\n") {
			parts = parts[:len(parts)-1]
		}
		rec.lines = make([][]rune, len(parts))
		for i, p := range parts {
			rec.lines[i] = buffer.DecodeString(p)
		}
	}
	return nil
}

// recoveryOwned reports whether the editor's user owns the file info
// describes: the effective user, which is the one new files belong to. A
// variable for the tests, which cannot make a file of another user's.
var recoveryOwned = func(info os.FileInfo) bool { return ownedBy(info, os.Geteuid()) }

// readRecdirHeader reads the header of ent, a file found in the recovery
// directory dir, if it is one a scan may use.
//
// The directory is shared by every user of the system (makeRecdir), so a file
// that belongs to somebody else is not used: it could hold any text and any
// Time under the name of a file edited here (D603). nvi has no such test, only
// that the file can be opened for writing. The owner looked at is that of the
// directory entry itself. In a sticky directory nobody else can then replace
// it between this and the reading, and a symbolic link the user made is
// followed wherever it goes. A recovery file named by its path (D353) does
// not come through here.
//
// The recovery file of an editor that is running is not used either
// (recoveryLive). A FIFO or device is skipped unread.
func (e *Engine) readRecdirHeader(dir string, ent fs.DirEntry) (*recoveredFile, error) {
	path := filepath.Join(dir, ent.Name())
	if t := ent.Type(); !t.IsRegular() && t&fs.ModeSymlink == 0 {
		return nil, fmt.Errorf("%s: not a recovery file", path)
	}
	info, err := ent.Info() // of the link, not of what it points to
	if err != nil {
		return nil, err
	}
	if !recoveryOwned(info) {
		return nil, fmt.Errorf("%s: not owned by you", path)
	}
	rec, err := readRecoveryHeader(path)
	if err == nil && e.recoveryLive(path) {
		return nil, fmt.Errorf("%s: in use", path)
	}
	return rec, err
}

// parseRecovery reads and parses a whole recovery file, header and text.
func parseRecovery(path string) (*recoveredFile, error) {
	rec, err := readRecoveryHeader(path)
	if err != nil {
		return nil, err
	}
	if err := readRecoveryBody(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// recoveryFilePrefix is how the name of every recovery file for name begins:
// "recover.", the base name, and a ".". syncRecovery keeps a file's name in
// step with the File header it holds (renaming it when the buffer's name
// changes), so a scan for name need only read the files with this prefix. A
// "*" in the base name is changed to "_": os.CreateTemp would put its random
// part there.
func recoveryFilePrefix(name string) string {
	return "recover." + strings.ReplaceAll(filepath.Base(name), "*", "_") + "."
}

// RecoveryEntry describes one recoverable file in the recovery directory.
type RecoveryEntry struct {
	Orig  string    // the original file's name as edited
	Mtime time.Time // recovery file modification time
	Path  string    // recovery file path
}

// ListRecoverable scans recdir for recover.* files and returns those that parse
// as govi recovery files, belong to the user and are not those of a running
// editor (readRecdirHeader). This corresponds to nvi's rcv_list (common/recover.c).
// Only the headers are read.
func (e *Engine) ListRecoverable() ([]RecoveryEntry, error) {
	dir := e.recdir()
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []RecoveryEntry
	for _, ent := range ents {
		if !strings.HasPrefix(ent.Name(), "recover.") {
			continue
		}
		m := filepath.Join(dir, ent.Name())
		rec, err := e.readRecdirHeader(dir, ent)
		if err != nil {
			continue
		}
		mt := time.Unix(rec.mtime, 0)
		if info, err := os.Stat(m); err == nil {
			mt = info.ModTime()
		}
		out = append(out, RecoveryEntry{Orig: rec.orig, Mtime: mt, Path: m})
	}
	return out, nil
}

// recoveryScanWarnAfter is how long the open-time look for recovery files
// (checkRecoveryOnOpen) may run before the editor says it is looking and that
// ^C stops it.
const recoveryScanWarnAfter = time.Second

// recoveryScanMsg is the busy message shown while a slow open-time look for
// recovery files runs (BusyIndicator).
const recoveryScanMsg = "Looking for recovery files; ^C to stop"

// defaultRecoveryCheck is whether a new engine looks for recovery files when
// it opens a file (SetRecoveryCheck). The engine's tests turn it off for the
// whole test binary (TestMain).
var defaultRecoveryCheck = true

// SetRecoveryCheck turns the open-time look for recovery files on or off
// (govi -N turns it off). The look, and its "recovery file exists" message,
// are govi's own: nvi only looks for recovery files for -r and :recover. -r,
// :recover and the writing of recovery files are not affected.
func (e *Engine) SetRecoveryCheck(on bool) { e.noRecoveryCheck = !on }

// scanRecovery returns the header of the user's newest recovery file for name,
// or of the recovery file name itself names; nil if there is none.
//
// As in nvi's rcv_read (common/recover.c), a recovery file is for name when
// its recorded name -- the name the file was edited by -- is the same string
// ("strcmp(file, name)"). The names are not resolved: a file edited as r.txt
// is not found as ./r.txt or by its absolute path, and one edited as f.txt
// in a directory is found as f.txt from any other directory.
//
// With watch set (the open-time check) the scan can be interrupted: it stops
// at a ^C, consumes it, and reports intr. If it is still running after
// e.recScanWarn it shows recoveryScanMsg through the host's BusyIndicator,
// and takes the message down when it ends.
func (e *Engine) scanRecovery(name string, watch bool) (best *recoveredFile, intr bool) {
	// name may itself be a recovery file (govi only), found from the
	// editor's current directory.
	if rec, err := readRecoveryHeader(e.resolvePath(name)); err == nil {
		return rec, false
	}
	var start time.Time
	warned := false
	if watch {
		start = e.now()
		defer func() {
			if warned {
				e.showBusy("")
			}
		}()
	}
	// check is called between steps of the scan: it shows the busy message
	// once the scan is slow, and reports a ^C.
	check := func() bool {
		if !watch {
			return false
		}
		if !warned && e.now().Sub(start) >= e.recScanWarn {
			warned = true
			e.showBusy(recoveryScanMsg)
		}
		if e.Interrupted() {
			e.clearInterrupt() // the ^C stopped the scan, not the command
			return true
		}
		return false
	}
	dir := e.recdir()
	d, err := os.Open(dir)
	if err != nil {
		return nil, false
	}
	defer d.Close()
	prefix := recoveryFilePrefix(name)
	exact := strings.TrimSuffix(prefix, ".") // a file made by hand, with no suffix
	for {
		if check() {
			return nil, true
		}
		ents, err := d.ReadDir(256)
		for _, ent := range ents {
			if n := ent.Name(); !strings.HasPrefix(n, prefix) && n != exact {
				continue
			}
			if check() {
				return nil, true
			}
			rec, err := e.readRecdirHeader(dir, ent)
			if err != nil || rec.orig != name {
				continue
			}
			// The newest wins; a tie goes to the first name in sorted
			// order, as with the sorted listing the scan once used.
			if best == nil || rec.mtime > best.mtime || rec.mtime == best.mtime && rec.path < best.path {
				best = rec
			}
		}
		if err != nil { // io.EOF: the directory is read
			return best, false
		}
	}
}

// noRecoveryError is nvi's rcv_read M_INFO "No files named %s, readable by
// you, to recover" (common/recover.c). Error() is that sentence, so -r and
// any caller that prints the error stays the same. :recover wraps only this
// type with infoFail: a script hides an M_INFO message and still stops.
type noRecoveryError struct{ name string }

func (e *noRecoveryError) Error() string {
	return fmt.Sprintf("No files named %s, readable by you, to recover", e.name)
}

// findRecovery returns the newest recovery file for name, text and all (see
// scanRecovery).
func (e *Engine) findRecovery(name string) (*recoveredFile, error) {
	rec, _ := e.scanRecovery(name, false)
	if rec == nil {
		return nil, &noRecoveryError{name} // nvi rcv_read
	}
	if err := readRecoveryBody(rec); err != nil {
		return nil, fileSysErr(rec.path, err)
	}
	return rec, nil
}

// checkRecoveryOnOpen is the govi-only look for a recovery file for the file
// just opened (nvi looks only for -r and :recover). It does nothing when
// turned off (SetRecoveryCheck, govi -N).
func (e *Engine) checkRecoveryOnOpen() {
	if e.noRecoveryCheck {
		return
	}
	e.checkRecovery()
}

// CheckRecovery runs the open-time look for recovery files for the current
// file now, whether or not the look is turned off. A host that opened the
// file with the look off calls it once it can show the busy message and
// deliver a ^C (GoVi.app, once the window is up). It is not run inside Input,
// so it drops an interrupt left when it is done, as Input does.
func (e *Engine) CheckRecovery() {
	e.endPaused()
	defer e.clearInterrupt()
	e.checkRecovery()
}

// checkRecovery looks for a recovery file for the current file, and tells
// the user when there is one, and when a ^C stopped the look. An ex batch
// script shows no informative messages (nvi SC_EX_SILENT), so there it does
// not look at all: the result could never be seen. Nor does it look for a file
// another editor has locked: the "already locked, session is read-only" warning
// stays (nvi always shows it), and the recovery file is most likely that
// editor's own.
func (e *Engine) checkRecovery() {
	if e.batch || e.exSilent || e.scr.name == "" {
		return
	}
	// recoverOff: the directory could not be used (armRecovery). Scanning
	// would create it (recdir), which nvi's failed rcv_tmp does not.
	if e.scr.exf != nil && (e.scr.exf.recoverOff || e.scr.exf.lockedOut) {
		return
	}
	s, msg := e.scr, ""
	switch rec, intr := e.scanRecovery(s.name, true); {
	case intr:
		msg = fmt.Sprintf("%s: search for recovery files interrupted", s.name)
	case rec != nil && e.othersRecovery(rec.path):
		// Not lost: another screen has this new file, not shared as it is
		// not on the disk yet (findExf).
		return
	case rec != nil:
		msg = fmt.Sprintf("%s: recovery file exists; use :recover %% to restore it", s.name)
	default:
		return
	}
	if a := s.marea; a != nil && a.waiting() {
		// The startup output waits for a key (ShowStartupOnScreen): the
		// notice comes after it, in place of the file's status line.
		a.afterMsg = msg
		return
	}
	s.msg, s.msgKind = msg, MsgInfo
}

// showBusy shows msg as a busy message through the host's BusyIndicator, or
// takes it down when msg is "". A host without one shows nothing.
func (e *Engine) showBusy(msg string) {
	if b, ok := e.host.(BusyIndicator); ok {
		b.ShowBusy(msg)
	}
}

// Recover loads the recovered contents for name into the buffer, leaving it
// modified so the user can write it back to the original file.
//
// nvi goes on keeping the recovered file's changes in the recovery file it
// recovered (rcv_read: file_init with the recovery file as ep->rcv_path), so
// a clean exit or :w then removes it. govi does the same for a file in the
// recovery directory (ownRecovery). Any other file -- one named by its path
// outside recdir (a govi extension, D353), a :preserve snapshot of this
// session, or the recovery file of another open file, here or in another
// editor -- is only read: the
// recovered text gets a new recovery file of its own, and the file named is
// never removed.
func (e *Engine) Recover(name string) error {
	e.endPaused()
	rec, err := e.findRecovery(name)
	if err != nil {
		return err
	}
	e.recoveryNotices(name, rec)
	own := e.ownRecovery(rec.path)
	var lock *os.File
	if x := e.scr.exf; own && x != nil && sameFile(x.recoverPath, rec.path) {
		// The current file's own recovery file: hand it to the recovered
		// buffer rather than have replaceBuffer delete it with the file it
		// is leaving.
		lock = x.recoverF
		x.recoverPath, x.recoverF = "", nil
	} else if own {
		var r lockResult
		if lock, r = lockRecovery(rec.path); r == lockUnavail {
			own = false // another editor has it
		}
	}
	// The buffer takes the recorded name, as nvi's does (rcv_read's
	// file_init keeps frp->name, the name that matched).
	e.replaceBuffer(buffer.NewFromLines(rec.lines), rec.orig)
	e.homeCursor(e.scr)
	x := e.scr.exf
	x.modified = true
	x.log.NoEOL = rec.noeol
	if own {
		x.recoverPath = rec.path // keep editing the same recovery file
		x.recoverF = lock
		x.recoverSync = time.Now()
	} else {
		x.recoverDirty = true
		if err := e.syncRecovery(x, true); err != nil {
			e.recoveryFailed(err)
		}
	}
	// The file status line nvi shows after the recovery (its wording is
	// govi's, D193): a status line, so it follows the notices, and waits
	// behind them when they fill the screen, as nvi's vs_resolve shows
	// SC_STATUS.
	e.scr.msg = fmt.Sprintf("Recovered %q (%d lines); write to save", filepath.Base(rec.orig), len(rec.lines))
	e.scr.msgKind = MsgInfo
	e.statusMsg = e.scr.msg
	return nil
}

// Notices of nvi's rcv_read (common/recover.c) about the recovery files it
// passed over.
const (
	olderRecoveryMsg = "There are older versions of this file for you to recover" // 069
	otherRecoveryMsg = "There are other files for you to recover"                 // 070
)

// recoveryNotices queues rcv_read's notices for a recovery of name that
// found rec: "older versions" when more than one recovery file is for
// name, "other files" when the directory holds recovery files for other
// names too. A recovery file named by its path (D353) is the only one
// looked at, so it has neither.
func (e *Engine) recoveryNotices(name string, rec *recoveredFile) {
	if _, err := readRecoveryHeader(e.resolvePath(name)); err == nil {
		return
	}
	found, requested := e.countRecovery(name)
	if requested > 1 {
		e.recoveryNotice(olderRecoveryMsg)
	}
	if found > requested {
		e.recoveryNotice(otherRecoveryMsg)
	}
}

// countRecovery counts the recovery files in the recovery directory: found
// is every one of the user's that reads as a recovery file, requested the
// ones for name (rcv_read's found and requested).
func (e *Engine) countRecovery(name string) (found, requested int) {
	dir := e.recdir()
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	for _, ent := range ents {
		if !strings.HasPrefix(ent.Name(), "recover.") {
			continue
		}
		rec, err := e.readRecdirHeader(dir, ent)
		if err != nil {
			continue
		}
		found++
		if rec.orig == name {
			requested++
		}
	}
	return found, requested
}

// recoveryNotice shows one of rcv_read's informational messages ahead of
// the file status line. A batch script shows no informational messages
// (nvi SC_EX_SILENT). At startup in ex, a batch script or vi -c they are
// printed before the screen; vi with no -c shows them on the first screen,
// and a :recover in its message area.
func (e *Engine) recoveryNotice(m string) {
	switch {
	case e.batch || e.exSilent:
	case e.scr.mode == ModeExText:
		e.exEchoMsg(m, MsgInfo)
	case e.inColon:
		e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: MsgInfo})
	case e.rcvAtStartup || e.startup:
		e.startupOut, e.startupInv = appendMsg(e.startupOut, e.startupInv, m, MsgInfo)
	default:
		e.recoverMsgs = append(e.recoverMsgs, queuedMsg{text: m, kind: MsgInfo})
	}
}

// ownRecovery reports whether the recovery file path, about to be recovered,
// may become the recovered buffer's own recovery file -- and so be removed by
// a later :w or clean exit, as nvi removes the file it recovered. It must be
// in the recovery directory, not a :preserve snapshot made by this session,
// and not the recovery file of a file open in another screen (or of the
// current file, when another screen shares it).
func (e *Engine) ownRecovery(path string) bool {
	if !sameFile(filepath.Dir(path), e.recdir()) {
		return false
	}
	for _, p := range e.preserved {
		if sameFile(p, path) {
			return false
		}
	}
	own := true
	e.eachExf(func(x *exf) {
		if sameFile(x.recoverPath, path) && (x != e.scr.exf || e.exfShared(e.scr)) {
			own = false
		}
	})
	return own
}

// othersRecovery reports whether path is the recovery file of a file that only
// other screens show.
func (e *Engine) othersRecovery(path string) (others bool) {
	e.eachExf(func(x *exf) {
		others = others || x != e.scr.exf && sameFile(x.recoverPath, path)
	})
	return others
}

// sameFile reports whether the paths a and b name the same existing file.
func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ai, err1 := os.Stat(a)
	bi, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ai, bi)
}

// exPreserve implements :preserve.
//
// As in nvi (ex/ex_preserve.c, common/recover.c rcv_sync with RCV_SNAPSHOT),
// every :preserve copies the buffer to a new recovery file of its own, whether
// or not the buffer is modified -- an unchanged, read-only, new or unnamed
// buffer is preserved too. The copy is never removed by this session, so it
// outlives a later save or exit; the session's own recovery file is kept
// current and is removed on a clean exit as usual.
func (e *Engine) exPreserve(c *exCmd) error {
	if e.scr.name == "" {
		return fmt.Errorf("No current filename to preserve")
	}
	// A file whose recovery file could not be written cannot be preserved
	// either (nvi ex_preserve tests F_RCV_ON), and a failure to bring the
	// recovery file up to date now fails the command (rcv_init, rcv_sync).
	if e.scr.exf.recoverOff {
		return errors.New("Preservation of this file not possible")
	}
	if err := e.syncRecovery(e.scr.exf, true); err != nil {
		return err
	}
	dir := e.recdir()
	f, err := os.CreateTemp(dir, recoveryFilePrefix(e.scr.name))
	if err != nil {
		// nvi rcv_mktemp: M_SYSERR on the directory name, as the option
		// gives it.
		return fileSysErr(e.recdirShown(dir), err)
	}
	snap := f.Name()
	f.Close()
	if err := e.scr.exf.writeRecovery(snap); err != nil {
		os.Remove(snap)
		return fileSysErr(snap, err)
	}
	e.preserved = append(e.preserved, snap)
	e.infoMsg("File preserved")
	return nil
}

// exRecover implements :recover [file].
//
// The file name is required, and is expanded like other file arguments; it
// must name exactly one file (nvi ex_cmd.c syntax "!f1r").
func (e *Engine) exRecover(c *exCmd) error {
	arg := trimExBlanks(c.arg)
	if arg == "" {
		return c.usageError()
	}
	names, err := e.expandFileArgs(arg)
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return c.usageError()
	}
	name := names[0]
	// nvi's ex_recover (ex/ex_preserve.c) makes the name the alternate file
	// before anything else, so it stays the alternate when the buffer is
	// modified or there is nothing to recover. A recovery that works does not
	// change it either: rcv_read's file_init is called without FS_SETALT.
	e.scr.altFile = name
	if e.scr.mustWrite() && !c.force && !e.exfShared(e.scr) {
		return e.scr.leaveErr("No write since last change (use :recover! to override)")
	}
	if err := e.tempExitWarning(c.force); err != nil {
		return err // nvi file_m2 ends in file_m3 (D613)
	}
	if err := e.Recover(name); err != nil {
		var nr *noRecoveryError
		if errors.As(err, &nr) {
			return e.infoFail(err.Error()) // M_INFO: hidden in a script (D321)
		}
		return err
	}
	e.noteFileScreen() // nvi ex_recover sets SC_FSWITCH after file_init
	return nil
}
