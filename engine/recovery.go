package engine

import (
	"bufio"
	"fmt"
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

// noteRecovery is called after each change to keep the recovery file current.
// The first change writes it immediately; later changes are throttled and
// otherwise flushed when the editor goes idle (see the frontend).
func (e *Engine) noteRecovery() {
	if e.scr.name == "" {
		return
	}
	e.recoverDirty = true
	if e.recoverPath == "" {
		e.syncRecovery(true)
		return
	}
	e.syncRecovery(false)
}

// NeedsRecoverySync reports that there are changes not yet in the recovery file,
// so a host can flush them with SyncRecovery after a brief idle.
func (e *Engine) NeedsRecoverySync() bool { return e.recoverDirty && e.scr.modified }

// SyncRecovery forces the recovery file up to date if the buffer is modified.
// Hosts may call it on a timer; :preserve calls it too.
func (e *Engine) SyncRecovery() { e.syncRecovery(true) }

func (e *Engine) syncRecovery(force bool) {
	if !e.scr.modified || e.scr.name == "" || !e.recoverDirty {
		return
	}
	if !force && time.Since(e.recoverSync) < recoverInterval {
		return
	}
	if e.recoverPath == "" {
		f, err := os.CreateTemp(e.recdir(), "recover."+filepath.Base(e.scr.name)+".")
		if err != nil {
			return
		}
		e.recoverPath = f.Name()
		f.Close()
	}
	e.writeRecovery(e.recoverPath)
	e.recoverSync = time.Now()
	e.recoverDirty = false
}

func (e *Engine) writeRecovery(path string) error {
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
	n := e.scr.store.Lines()
	var lineBuf []byte
	fmt.Fprintf(w, "%s\nFile: %s\nTime: %d\nLines: %d\n\n", recoverMagic, e.scr.name, time.Now().Unix(), n)
	for i := int64(1); i <= n; i++ {
		line, _ := e.scr.store.Get(i)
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

// removeRecovery deletes this session's recovery file (after a clean save or
// exit). The snapshots :preserve makes are separate files and are not touched:
// they survive for a later vi -r, as in nvi.
func (e *Engine) removeRecovery() {
	if e.recoverPath != "" {
		os.Remove(e.recoverPath)
	}
	e.recoverPath = ""
	e.recoverDirty = false
}

// recoveredFile holds a parsed recovery file.
type recoveredFile struct {
	path  string // recovery file path
	orig  string // the original file's name as edited (the File header)
	mtime int64
	lines [][]rune
}

// parseRecovery reads and parses a recovery file.
func parseRecovery(path string) (*recoveredFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := string(data)
	if !strings.HasPrefix(text, recoverMagic) {
		return nil, fmt.Errorf("%s: not a recovery file", path)
	}
	rec := &recoveredFile{path: path}
	// Split header (up to the first blank line) from the body.
	hdrEnd := strings.Index(text, "\n\n")
	if hdrEnd < 0 {
		return nil, fmt.Errorf("%s: malformed recovery file", path)
	}
	for _, line := range strings.Split(text[:hdrEnd], "\n") {
		switch {
		case strings.HasPrefix(line, "File: "):
			rec.orig = strings.TrimPrefix(line, "File: ")
		case strings.HasPrefix(line, "Time: "):
			rec.mtime, _ = strconv.ParseInt(strings.TrimPrefix(line, "Time: "), 10, 64)
		}
	}
	body := text[hdrEnd+2:]
	if body != "" {
		parts := strings.Split(body, "\n")
		if strings.HasSuffix(body, "\n") {
			parts = parts[:len(parts)-1]
		}
		rec.lines = make([][]rune, len(parts))
		for i, p := range parts {
			rec.lines[i] = buffer.DecodeString(p)
		}
	}
	return rec, nil
}

// RecoveryEntry describes one recoverable file in the recovery directory.
type RecoveryEntry struct {
	Orig  string    // the original file's name as edited
	Mtime time.Time // recovery file modification time
	Path  string    // recovery file path
}

// ListRecoverable scans recdir for recover.* files and returns those that parse
// as govi recovery files. This corresponds to nvi's rcv_list (common/recover.c).
func (e *Engine) ListRecoverable() ([]RecoveryEntry, error) {
	dir := e.recdir()
	matches, err := filepath.Glob(filepath.Join(dir, "recover.*"))
	if err != nil {
		return nil, err
	}
	var out []RecoveryEntry
	for _, m := range matches {
		rec, err := parseRecovery(m)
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

// findRecovery returns the newest recovery file for name, or the recovery
// file name itself names.
//
// As in nvi's rcv_read (common/recover.c), a recovery file is for name when
// its recorded name -- the name the file was edited by -- is the same string
// ("strcmp(file, name)"). The names are not resolved: a file edited as r.txt
// is not found as ./r.txt or by its absolute path, and one edited as f.txt
// in a directory is found as f.txt from any other directory.
func (e *Engine) findRecovery(name string) (*recoveredFile, error) {
	// name may itself be a recovery file (govi only), found from the
	// editor's current directory.
	if rec, err := parseRecovery(e.resolvePath(name)); err == nil {
		return rec, nil
	}
	dir := e.recdir()
	matches, _ := filepath.Glob(filepath.Join(dir, "recover.*"))
	var best *recoveredFile
	for _, m := range matches {
		rec, err := parseRecovery(m)
		if err != nil {
			continue
		}
		if rec.orig == name && (best == nil || rec.mtime > best.mtime) {
			best = rec
		}
	}
	if best == nil {
		return nil, fmt.Errorf("No files named %s, readable by you, to recover", name) // nvi rcv_read
	}
	return best, nil
}

// hasRecovery reports whether a recovery file exists for name (used to warn on
// open).
func (e *Engine) hasRecovery(name string) bool {
	_, err := e.findRecovery(name)
	return err == nil
}

// Recover loads the recovered contents for name into the buffer, leaving it
// modified so the user can write it back to the original file.
func (e *Engine) Recover(name string) error {
	rec, err := e.findRecovery(name)
	if err != nil {
		return err
	}
	// The buffer takes the recorded name, as nvi's does (rcv_read's
	// file_init keeps frp->name, the name that matched).
	e.replaceBuffer(buffer.NewMemFromLines(rec.lines), rec.orig)
	e.scr.modified = true
	e.recoverPath = rec.path // keep editing the same recovery file
	e.recoverSync = time.Now()
	e.scr.msg = fmt.Sprintf("Recovered %q (%d lines); write to save", filepath.Base(rec.orig), len(rec.lines))
	e.scr.msgKind = MsgInfo
	return nil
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
	e.syncRecovery(true)
	dir := e.recdir()
	f, err := os.CreateTemp(dir, "recover."+filepath.Base(e.scr.name)+".")
	if err != nil {
		// nvi rcv_mktemp: M_SYSERR on the directory name.
		return fileSysErr(dir, err)
	}
	snap := f.Name()
	f.Close()
	if err := e.writeRecovery(snap); err != nil {
		os.Remove(snap)
		return fileSysErr(snap, err)
	}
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
