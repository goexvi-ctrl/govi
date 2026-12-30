package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"

	"govi/engine/buffer"
	"govi/engine/mark"
	"govi/engine/register"
	"govi/engine/undo"
)

// Session transfer. A session file is a complete, self-contained snapshot of an
// edit session: every buffer's text (including changes never written to disk),
// where the cursor and viewport were, the undo/redo stacks, marks, registers,
// the colon command history, the options, and the per-buffer file list. It exists so one
// host can hand its live session to another without going through the file
// system -- the terminal editor's :gui moves the session into GoVi.app, which
// picks up exactly the buffer the user was looking at, unwritten changes and
// all, while the file on disk stays untouched.
//
// The format is JSON with a version field. It is a private interchange format
// between govi and its own GUI host, not an editor file format: it is written
// once, read once, and deleted. Text travels as strings because a buffer line
// is a []rune whose runes are always valid (the loader decodes on read), so the
// conversion is lossless.
//
// This is not crash recovery. A recovery file (engine/recovery.go) preserves
// one buffer's text for a later `govi -r`; a session file preserves the whole
// editing session for an immediate handoff, and carries the state recovery
// deliberately does not.

// sessionVersion is the session file format version. A reader rejects anything
// it does not know how to interpret.
const sessionVersion = 1

// Session is a serialized editor session (see the package comment above).
type Session struct {
	Version int `json:"version"`
	// Cwd is the editor's working directory, so relative file names, :e and
	// :!cmd resolve the same way in the new host.
	Cwd string `json:"cwd,omitempty"`
	// Buffers are the session's buffers: the displayed screens in display
	// order, then any backgrounded ones. Active indexes the one that had the
	// cursor.
	Buffers []SessionBuffer `json:"buffers"`
	Active  int             `json:"active"`
	// Registers are the cut buffers, which vi shares across all screens.
	Registers register.Snapshot `json:"registers,omitempty"`
	// ColonHistory is the shared colon command-line history (the cedit option's
	// buffer), oldest first, each entry including its leading ':'.
	ColonHistory []string `json:"colonHistory,omitempty"`
	// SearchHistory is that of the / and ? prompts, each entry including its
	// leading '/' or '?'.
	SearchHistory []string `json:"searchHistory,omitempty"`
}

// SessionBuffer is one buffer of a session.
type SessionBuffer struct {
	// Name is the file name as the user gave it (possibly relative); Path is
	// that name resolved against the session's working directory, which is what
	// a host with a different working directory must open. Both are empty for
	// an unnamed buffer.
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
	// Modified reports unwritten changes. Lines carries the buffer text when
	// Modified or HasText is set. An unmodified buffer is as a rule exactly its
	// file, so the receiving host reads it from disk instead (a large
	// unmodified file costs nothing to hand over); HasText is set for one that
	// is not (sessionNeedsText).
	Modified bool     `json:"modified,omitempty"`
	HasText  bool     `json:"hasText,omitempty"`
	Lines    []string `json:"lines,omitempty"`
	// Disk is the file on disk as this session last knew it, sent with the
	// text: a change another program made since is still one the receiving
	// host's :w must refuse to write over.
	Disk *SessionStamp `json:"disk,omitempty"`
	// NameChanged marks a buffer that :f renamed: :w does not write over an
	// existing file of the new name.
	NameChanged bool `json:"nameChanged,omitempty"`
	// NoEOL: the file's last line has no newline (undo.Log.NoEOL).
	NoEOL bool `json:"noeol,omitempty"`
	// Temporary marks a throwaway temp-file buffer (govi -g with no file), so
	// the receiving host keeps warning that closing discards it.
	Temporary bool `json:"temporary,omitempty"`
	// Background marks a buffer that was hidden with :bg rather than displayed.
	Background bool `json:"background,omitempty"`

	// Options are the options the receiving host would not come to by itself
	// (sessionOptions), by full name: "true" or "false", a number, or a string.
	Options map[string]string `json:"options,omitempty"`

	Cursor Pos   `json:"cursor"`
	Top    int64 `json:"top,omitempty"`

	// File-list and navigation state (:n / :args / #).
	Argv    []string `json:"argv,omitempty"`
	ArgIdx  int      `json:"argIdx,omitempty"`
	AltFile string   `json:"altFile,omitempty"`

	// Search and substitute state, so n / N / & / ~ continue to work.
	LastPattern    string `json:"lastPattern,omitempty"`
	LastSearchBack bool   `json:"lastSearchBack,omitempty"`
	LastSubstRepl  string `json:"lastSubstRepl,omitempty"`
	LastSubstRE    string `json:"lastSubstRE,omitempty"`
	LastSubstFlags string `json:"lastSubstFlags,omitempty"`

	// Marks are the valid marks, keyed by their single-rune name ("a", "'").
	Marks map[string]Pos `json:"marks,omitempty"`
	// Undo is the buffer's undo and redo stacks.
	Undo undo.Snapshot `json:"undo,omitempty"`
}

// SessionStamp is a diskStamp in a session file.
type SessionStamp struct {
	MtimeNs int64  `json:"mtimeNs"`
	DevSet  bool   `json:"devSet,omitempty"`
	Dev     uint64 `json:"dev,omitempty"`
	Ino     uint64 `json:"ino,omitempty"`
}

// Session captures the whole editor session as a Session value.
func (e *Engine) Session() *Session {
	s := &Session{Version: sessionVersion, Cwd: e.cwd}
	if e.scr != nil && e.scr.regs != nil {
		s.Registers = e.scr.regs.Snapshot()
	}
	for _, sc := range e.screens {
		// The colon command-line edit window is a view of the history buffer,
		// not a document; it travels as ColonHistory or SearchHistory below.
		if sc.comedit {
			continue
		}
		if sc == e.scr {
			s.Active = len(s.Buffers)
		}
		s.Buffers = append(s.Buffers, e.sessionBuffer(sc, false))
	}
	for _, sc := range e.bg {
		s.Buffers = append(s.Buffers, e.sessionBuffer(sc, true))
	}
	s.ColonHistory = e.colonHist.lines()
	s.SearchHistory = e.searchHist.lines()
	return s
}

func (e *Engine) sessionBuffer(sc *screen, background bool) SessionBuffer {
	b := SessionBuffer{
		Name: sc.name,
		Path: e.canonicalPath(sc.name),
		// The file of a failed write may have lost its text, and this
		// buffer the only copy of it, though it is not marked modified (D523).
		Modified:       sc.mustWrite(),
		HasText:        e.sessionNeedsText(sc),
		NameChanged:    sc.nameChanged,
		NoEOL:          sc.log.NoEOL,
		Temporary:      sc.tempFile,
		Background:     background,
		Cursor:         sc.cursor,
		Top:            sc.top,
		Argv:           append([]string(nil), sc.argv...),
		ArgIdx:         sc.argIdx,
		AltFile:        sc.altFile,
		LastPattern:    sc.lastPattern,
		LastSearchBack: sc.lastSearchDir == searchBack,
		LastSubstRepl:  sc.lastSubstRepl,
		LastSubstRE:    sc.lastSubstRE,
		LastSubstFlags: sc.lastSubstFlags,
		Undo:           sc.log.Snapshot(),
		Options:        e.sessionOptions(sc),
	}
	if b.Modified || b.HasText {
		if sc.name != "" && !sc.tempFile {
			b.Disk = &SessionStamp{MtimeNs: sc.disk.mtime.UnixNano(),
				DevSet: sc.disk.devSet, Dev: sc.disk.dev, Ino: sc.disk.ino}
		}
		n := sc.store.Lines()
		b.Lines = make([]string, 0, n)
		for i := int64(1); i <= n; i++ {
			line, err := sc.store.Get(i)
			if err != nil {
				break
			}
			b.Lines = append(b.Lines, string(line))
		}
	}
	for _, name := range sc.marks.Names() {
		mk, ok := sc.marks.Get(name)
		if !ok {
			continue
		}
		if b.Marks == nil {
			b.Marks = make(map[string]Pos)
		}
		b.Marks[string(name)] = Pos{Line: mk.Line, Col: mk.Col}
	}
	return b
}

// sessionNeedsText reports whether sc, which has no unwritten changes, still
// holds another text than the file of its name: :f renamed the buffer, or
// another program changed or removed the file. The receiving host would read
// that text under this buffer's undo history, or none at all.
func (e *Engine) sessionNeedsText(sc *screen) bool {
	if sc.name == "" || sc.dirty() {
		return false
	}
	// The temporary file goes when this session ends, which may be before the
	// receiving host reads it.
	if sc.tempFile {
		return tempPending(sc)
	}
	if sc.nameChanged {
		return true
	}
	fi, err := os.Stat(e.canonicalPath(sc.name))
	if err != nil {
		return sc.store.Lines() > 0
	}
	return sc.disk.changedSince(fi)
}

// WriteSession writes the session to path as a session file. The file is
// written with mode 0600: it holds buffer text that was never saved.
func (e *Engine) WriteSession(path string) error {
	e.endPaused()
	data, err := json.Marshal(e.Session())
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// ReadSession reads a session file written by WriteSession.
func ReadSession(path string) (*Session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: not a govi session file", path)
	}
	if s.Version != sessionVersion {
		return nil, fmt.Errorf("%s: unsupported session version %d", path, s.Version)
	}
	return &s, nil
}

// ApplySession restores buffer i of a session into this engine's active screen,
// along with the session-wide state (working directory, registers, colon
// history). It is the receiving half of the handoff: a GUI host opens one
// editor per session buffer and calls this on each with that buffer's index.
//
// The engine must already be started (the host may have opened the file from
// disk, which is what an unmodified buffer relies on). A buffer that came with
// its text replaces whatever was loaded, so the user sees their unwritten
// changes and the file on disk is left alone.
func (e *Engine) ApplySession(s *Session, i int) error {
	e.endPaused()
	if s == nil {
		return fmt.Errorf("no session")
	}
	if i < 0 || i >= len(s.Buffers) {
		return fmt.Errorf("session buffer %d out of range (%d buffers)", i, len(s.Buffers))
	}
	b := s.Buffers[i]
	if s.Cwd != "" {
		e.SetCwd(s.Cwd)
	}
	sc := e.scr
	// A host may have opened this buffer on a throwaway temp file of its own
	// (GoVi.app does that for a session buffer with no file name, as it does
	// for `govi -g` with no file). Keep both that name and its temp marking:
	// the session's unnamed buffer becomes the host's temp buffer, not a
	// nameless one that could not be written at all.
	wasTemp := sc.tempFile
	// Before replaceBuffer, which forgets that the host found the file locked.
	e.applySessionOptions(b.Options)
	if b.Modified || b.HasText {
		lines := make([][]rune, len(b.Lines))
		for j, ln := range b.Lines {
			lines[j] = []rune(ln)
		}
		name := b.Name
		if name == "" {
			name = sc.name
		}
		// replaceBuffer drops the file handle, marks, undo log, lock and
		// recovery state of whatever the host opened; everything below
		// installs the session's own.
		e.replaceBufferLocked(buffer.NewFromLines(lines), name)
		sc.modified = b.Modified
		sc.nameChanged = b.NameChanged
		sc.log.NoEOL = b.NoEOL
		if d := b.Disk; d != nil {
			sc.disk = diskStamp{mtime: time.Unix(0, d.MtimeNs), devSet: d.DevSet, dev: d.Dev, ino: d.Ino}
		}
	}
	sc.tempFile = b.Temporary || wasTemp
	if b.Modified {
		// The host that sent the session removes its recovery file.
		sc.recoverDirty = true
		if err := e.syncRecovery(sc.exf, true); err != nil {
			e.recoveryFailed(err)
		}
	}
	sc.marks = mark.New()
	for name, pos := range b.Marks {
		r := []rune(name)
		if len(r) != 1 {
			continue
		}
		sc.marks.Set(r[0], mark.Mark{Line: pos.Line, Col: pos.Col})
	}
	sc.log.Restore(b.Undo)
	sc.dlReady = false // the memo is keyed on the log's generation
	sc.argv = append([]string(nil), b.Argv...)
	sc.showFileCount, sc.startFileCount, sc.fileCountShown = false, false, false
	sc.argIdx = b.ArgIdx
	sc.altFile = b.AltFile
	sc.lastPattern = b.LastPattern
	sc.lastSearchDir = searchFwd
	if b.LastSearchBack {
		sc.lastSearchDir = searchBack
	}
	sc.lastSubstRepl = b.LastSubstRepl
	sc.lastSubstRE = b.LastSubstRE
	if sc.lastSubstRE == "" && b.LastSubstRepl != "" {
		sc.lastSubstRE = b.LastPattern // a session saved before LastSubstRE
	}
	sc.lastSubstFlags = b.LastSubstFlags
	if sc.regs != nil {
		sc.regs.Restore(s.Registers)
	}
	e.colonHist.restore(s.ColonHistory)
	e.searchHist.restore(s.SearchHistory)
	// Place the cursor last, clamped into whatever buffer we ended up with: a
	// session written against a file that has since changed on disk must still
	// land somewhere valid.
	sc.cursor = clampPos(sc, b.Cursor)
	setScreenTop(sc, b.Top)
	sc.topNext, sc.centerNext = false, false // where a file just opened goes
	if sc.cursor.Line < sc.top {
		sc.setTop(sc.cursor.Line)
	}
	return nil
}

// replaceBufferLocked is replaceBuffer with the advisory lock on the file
// name: when the buffer being replaced holds it, the new one takes it over
// without letting go of it, and otherwise it is taken now, as when a file is
// opened (lockFile).
func (e *Engine) replaceBufferLocked(store buffer.LineStore, name string) {
	s := e.scr
	resolved := e.canonicalPath(name)
	old := s.exf
	var held *os.File
	if old.lockF != nil && old.lockPath == resolved && s.opts.Bool("lock") && !e.exfShared(s) {
		held, old.lockF = old.lockF, nil // releaseExf would close it
	}
	e.replaceBuffer(store, name)
	if held != nil {
		s.lockF, s.lockPath = held, resolved
		return
	}
	if m := e.lockFile(s, resolved); m != "" {
		// The host's opening of the same file has queued it already.
		e.msgQueue = slices.DeleteFunc(e.msgQueue, func(q queuedMsg) bool { return q.text == m })
		s.msg, s.msgKind = m, MsgInfo
	}
}

// clampPos brings a session position inside the buffer it is being applied to.
func clampPos(sc *screen, p Pos) Pos {
	if p.Line < 1 {
		p.Line = 1
	}
	if n := sc.lineCount(); p.Line > n {
		p.Line = n
	}
	if p.Col < 0 {
		p.Col = 0
	}
	if n := sc.lineLen(p.Line); p.Col > n {
		p.Col = n
	}
	return p
}
