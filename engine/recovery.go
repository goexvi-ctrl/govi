package engine

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
//	<blank line>
//	<line 1>
//	<line 2>
//	...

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
	os.MkdirAll(dir, 0o700)
	return dir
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
	if x == nil || x.name == "" {
		return
	}
	x.recoverDirty = true
	e.syncRecovery(x, x.recoverPath == "")
}

// NeedsRecoverySync reports that some file has changes not yet in its recovery
// file, so a host can flush them with SyncRecovery after a brief idle.
func (e *Engine) NeedsRecoverySync() bool {
	need := false
	e.eachExf(func(x *exf) {
		if x.recoverDirty && x.modified {
			need = true
		}
	})
	return need
}

// SyncRecovery forces the recovery file of every modified file up to date.
// Hosts may call it on a timer; a fatal signal calls it too.
func (e *Engine) SyncRecovery() {
	e.eachExf(func(x *exf) { e.syncRecovery(x, true) })
}

func (e *Engine) syncRecovery(x *exf, force bool) {
	if !x.modified || x.name == "" || !x.recoverDirty {
		return
	}
	if !force && time.Since(x.recoverSync) < recoverInterval {
		return
	}
	if x.recoverPath == "" {
		f, err := os.CreateTemp(e.recdir(), recoveryFilePrefix(x.name))
		if err != nil {
			return
		}
		x.recoverPath = f.Name()
		f.Close()
	} else if !strings.HasPrefix(filepath.Base(x.recoverPath), recoveryFilePrefix(x.name)) {
		x.renameRecovery()
	}
	x.writeRecovery(x.recoverPath)
	x.recoverSync = time.Now()
	x.recoverDirty = false
}

// renameRecovery gives this session's recovery file a name that matches the
// buffer's name, which has changed since the file was made (:f name, or a
// temporary buffer written to a named file). It is called just before the
// file is written with the new name in its File header, so the file's name
// and header always agree, and a scan that reads only the files named for a
// file (scanRecovery) finds every file a scan of them all would. The file
// stays in its directory. If it cannot be renamed it is replaced by a new one.
func (x *exf) renameRecovery() {
	dir := filepath.Dir(x.recoverPath)
	f, err := os.CreateTemp(dir, recoveryFilePrefix(x.name))
	if err != nil {
		return // keep the old name; the next sync tries again
	}
	newPath := f.Name()
	f.Close()
	if err := os.Rename(x.recoverPath, newPath); err != nil {
		os.Remove(x.recoverPath)
	}
	x.recoverPath = newPath
}

// writeRecovery writes x's text, with its header, to the recovery file path.
func (x *exf) writeRecovery(path string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".rec-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	tmp.Chmod(0o600)
	// A large buffer keeps the per-line writes from turning into many small
	// write(2)s when snapshotting a big buffer.
	w := bufio.NewWriterSize(tmp, 64<<10)
	// The File header is the name as edited, not an absolute path: nvi's
	// X-vi-recover-file header holds sp->frp->name (common/recover.c
	// rcv_mailfile), and rcv_read matches it with strcmp (findRecovery).
	n := x.store.Lines()
	var lineBuf []byte
	fmt.Fprintf(w, "%s\nFile: %s\nTime: %d\nLines: %d\n\n", recoverMagic, x.name, time.Now().Unix(), n)
	for i := int64(1); i <= n; i++ {
		line, _ := x.store.Get(i)
		// Write the line's file bytes: raw-byte runes go back to the bytes
		// they came from (rawbyte.go), so a recovered file keeps them.
		lineBuf = buffer.AppendEncoded(lineBuf[:0], line)
		w.Write(lineBuf)
		w.WriteByte('\n')
	}
	err = w.Flush()
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmpName, path)
	}
	if err != nil {
		os.Remove(tmpName)
	}
	return err
}

// removeRecovery deletes x's recovery file (after a clean save, or when the
// last screen leaves the file: nvi file_end). The snapshots :preserve makes
// are separate files and are not touched: they survive for a later vi -r, as
// in nvi.
func (x *exf) removeRecovery() {
	if x.recoverPath != "" {
		os.Remove(x.recoverPath)
	}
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
// as govi recovery files. This corresponds to nvi's rcv_list (common/recover.c).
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
		rec, err := readRecoveryHeader(m)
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

// scanRecovery returns the header of the newest recovery file for name, or of
// the recovery file name itself names; nil if there is none.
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
			// A FIFO or device is skipped unread; a symbolic link is
			// followed (readRecoveryHeader opens only a regular file).
			if t := ent.Type(); !t.IsRegular() && t&fs.ModeSymlink == 0 {
				continue
			}
			if check() {
				return nil, true
			}
			rec, err := readRecoveryHeader(filepath.Join(dir, ent.Name()))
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

// findRecovery returns the newest recovery file for name, text and all (see
// scanRecovery).
func (e *Engine) findRecovery(name string) (*recoveredFile, error) {
	rec, _ := e.scanRecovery(name, false)
	if rec == nil {
		return nil, fmt.Errorf("No files named %s, readable by you, to recover", name) // nvi rcv_read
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
	defer e.clearInterrupt()
	e.checkRecovery()
}

// checkRecovery looks for a recovery file for the current file, and tells
// the user when there is one, and when a ^C stopped the look. An ex batch
// script shows no informative messages (nvi SC_EX_SILENT), so there it does
// not look at all: the result could never be seen.
func (e *Engine) checkRecovery() {
	if e.batch || e.exSilent || e.scr.name == "" {
		return
	}
	switch rec, intr := e.scanRecovery(e.scr.name, true); {
	case intr:
		e.scr.msg = fmt.Sprintf("%s: search for recovery files interrupted", e.scr.name)
		e.scr.msgKind = MsgInfo
	case rec != nil:
		e.scr.msg = fmt.Sprintf("%s: recovery file exists; use :recover %% to restore it", e.scr.name)
		e.scr.msgKind = MsgInfo
	}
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
// session, or another open file's recovery file -- is only read: the
// recovered text gets a new recovery file of its own, and the file named is
// never removed.
func (e *Engine) Recover(name string) error {
	rec, err := e.findRecovery(name)
	if err != nil {
		return err
	}
	own := e.ownRecovery(rec.path)
	if own && e.scr.exf != nil && sameFile(e.scr.exf.recoverPath, rec.path) {
		// The current file's own recovery file: hand it to the recovered
		// buffer rather than have replaceBuffer delete it with the file it
		// is leaving.
		e.scr.exf.recoverPath = ""
	}
	// The buffer takes the recorded name, as nvi's does (rcv_read's
	// file_init keeps frp->name, the name that matched).
	e.replaceBuffer(buffer.NewMemFromLines(rec.lines), rec.orig)
	x := e.scr.exf
	x.modified = true
	if own {
		x.recoverPath = rec.path // keep editing the same recovery file
		x.recoverSync = time.Now()
	} else {
		x.recoverDirty = true
		e.syncRecovery(x, true)
	}
	e.scr.msg = fmt.Sprintf("Recovered %q (%d lines); write to save", filepath.Base(rec.orig), len(rec.lines))
	e.scr.msgKind = MsgInfo
	return nil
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
	e.syncRecovery(e.scr.exf, true)
	dir := e.recdir()
	f, err := os.CreateTemp(dir, recoveryFilePrefix(e.scr.name))
	if err != nil {
		// nvi rcv_mktemp: M_SYSERR on the directory name.
		return fileSysErr(dir, err)
	}
	snap := f.Name()
	f.Close()
	if err := e.scr.exf.writeRecovery(snap); err != nil {
		os.Remove(snap)
		return fileSysErr(snap, err)
	}
	e.preserved = append(e.preserved, snap)
	e.scr.msg, e.scr.msgKind = "File preserved", MsgInfo
	return nil
}

// exRecover implements :recover [file].
//
// The file name is required, and is expanded like other file arguments; it
// must name exactly one file (nvi ex_cmd.c syntax "!f1r").
func (e *Engine) exRecover(c *exCmd) error {
	arg := strings.TrimSpace(c.arg)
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
	if e.scr.modified && !c.force {
		return fmt.Errorf("No write since last change (use :recover! to override)")
	}
	return e.Recover(name)
}
