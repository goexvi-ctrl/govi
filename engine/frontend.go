// Package engine is the embeddable vi/ex editor core. It has no terminal,
// curses, or GUI dependencies: all interaction with the outside world crosses
// the Frontend / View boundary defined in this file.
//
// A host (terminal program, GUI application, test harness) creates an Engine,
// feeds it input via Engine.Input and geometry via Engine.Resize, and renders
// whatever the engine exposes through the read-only View. The engine pushes a
// ChangeSet to the Frontend whenever presentation state changes so incremental
// renderers can avoid full repaints.
//
// This mirrors nvi's GS->scr_* function-pointer table (common/gs.h), but turns
// the "push cells at a terminal" model into a semantic document model: the
// engine publishes buffer text, cursor, mode, viewport, and messages as data,
// and the frontend decides how to draw them.
package engine

import (
	"os"
	"os/exec"
)

// Mode is the editor's current interaction mode, as the user perceives it.
type Mode int

const (
	ModeCommand Mode = iota // vi command mode
	ModeInsert              // vi insert mode (showmode "Insert")
	ModeReplace             // vi replace mode (R), showmode "Replace"
	ModeExColon             // colon line is being entered from vi
	ModeExText              // line-oriented ex mode (the "ex"/Q editor)
)

// Pos is a position in the buffer. Line is 1-based to match vi's line numbers;
// Col is a 0-based rune index within the line (not a display column).
type Pos struct {
	Line int64
	Col  int
}

// Viewport describes what the engine wants shown and the geometry it was given.
// The engine owns Top because vi scrolling commands (^F, ^B, z, H/M/L, ^E/^Y)
// are part of editor semantics; a GUI may scroll smoothly but must keep Top as
// the logical first visible line for those commands to behave correctly.
type Viewport struct {
	Top     int64 // first buffer line the engine wants visible (1-based)
	TopSub  int   // wrapped rows of line Top above the screen: row 0 shows its row TopSub (nvi HMAP->soff - 1)
	Rows    int   // full text rows available, as last set via Engine.Resize
	MapRows int   // active map height (nvi t_rows); 0 means use Rows
	Cols    int   // columns available, as last set via Engine.Resize

	// LeftRight is the leftright option: every line takes one row, shifted
	// LeftCol columns to the left (nvi HMAP->coff), and is laid out by
	// LeftRightLayout with this Tabstop.
	LeftRight bool
	LeftCol   int
	Tabstop   int
}

// MessageKind classifies the status/message line content, mirroring nvi's
// mtype_t (msg.h).
type MessageKind int

const (
	MsgNone MessageKind = iota
	MsgInfo
	MsgError
	MsgBell // informational, frontend may also ring the bell
)

// Style is a display attribute applied to a run of runes within a DisplayLine.
type Style uint8

const (
	StyleNormal  Style = 0
	StyleReverse Style = 1 << iota // inverse video (e.g. search highlight)
	StyleBold
	StyleUnderline
)

// Span applies a Style to runes [Start, End) (rune indices) of a DisplayLine.
type Span struct {
	Start, End int
	Style      Style
}

// InSpans reports whether rune index i lies in one of spans.
func InSpans(spans []Span, i int) bool {
	for _, sp := range spans {
		if i >= sp.Start && i < sp.End {
			return true
		}
	}
	return false
}

// DisplayLine is one buffer line presented for rendering. Text holds the raw
// runes; Widths[i] is the display width (cells) of Text[i] so frontends can do
// column math without a wcwidth of their own. Spans carries any styling. A nil
// Spans means the whole line is StyleNormal.
type DisplayLine struct {
	Text   []rune
	Widths []int32
	Spans  []Span
	List   bool // :set list; a trailing $ is shown after Text
	// InputCell is set on the line text is being typed at the end of: a
	// blank cell for the cursor comes after Text (nvi's CH_CURSOR), so the
	// cursor has a row of its own when the text ends at the right margin.
	// With List the $ comes after it.
	InputCell bool
	// Print is the noprint option's characters, drawn in \xNN form; nil
	// when noprint is empty.
	Print *PrintSet
}

// View is the read-only semantic document model the frontend renders. All
// methods are valid to call only from within Frontend.Render (or while the
// host otherwise holds the engine quiescent); the engine does not mutate state
// concurrently with a Render call.
type View interface {
	// LineCount returns the number of lines in the active buffer (>= 1).
	LineCount() int64
	// Line returns display data for 1-based line lno.
	Line(lno int64) DisplayLine
	// Cursor returns the current cursor position.
	Cursor() Pos
	// Mode returns the current interaction mode.
	Mode() Mode
	// Viewport returns the engine's desired top line and current geometry.
	Viewport() Viewport
	// Message returns the status/message line text and its kind.
	Message() (text string, kind MessageKind)
	// MessageInverse returns the runs (rune indexes) of the Message text
	// that are error messages, which nvi writes in inverse video; nil when
	// there are none, or with the noinverseerrors option.
	MessageInverse() []Span
	// Name returns the display name of the active buffer (file path or "").
	Name() string
	// WindowTitle returns the title the windowname option wants for the
	// terminal's window: the active screen's file name as it was given,
	// control characters in display form. It is "" with the option off, when
	// the window keeps the title it had.
	WindowTitle() string
	// Modified reports whether the active buffer has unsaved changes.
	Modified() bool
	// Number reports whether line numbers should be shown (:set number).
	Number() bool
	// List reports whether list mode is on (:set list).
	List() bool
	// ExTranscript returns the scrolling ex-mode output lines; non-nil only
	// while Mode() == ModeExText.
	ExTranscript() []string
	// ExTranscriptInverse reports which ExTranscript lines are error
	// messages, which nvi's ex writes in inverse video; a line past the end
	// of the slice is not. nil with the noinverseerrors option.
	ExTranscriptInverse() []bool
	// PendingOutput returns the current page of multi-line command output shown
	// as a screen overlay; nil when there is none.
	PendingOutput() []string
	// PendingOutputPrompt is the continue message on the overlay's last row.
	PendingOutputPrompt() string
	// PendingOutputInverse reports, for each line PendingOutput returns, the
	// runs (rune indexes) that are error messages, which nvi writes in
	// inverse video; nil with the noinverseerrors option.
	PendingOutputInverse() [][]Span
	// PendingOutputFirst reports whether the first overlay page is showing, so
	// the frontend draws the "+=+=" divider only where the ex output begins.
	PendingOutputFirst() bool
	// PendingOutputInput reports that the overlay is the ex input screen of
	// an a/i/c typed from vi: its last row is the line being typed, and the
	// cursor belongs at the end of it.
	PendingOutputInput() bool
	// MatchHighlight returns the position of the matching bracket to flash
	// (showmatch) and whether one is active; while active the frontend shows the
	// cursor there instead of at the insertion point.
	MatchHighlight() (Pos, bool)
	// SearchIncrCursor reports that, while a / or ? line is typed with
	// searchincr set, the cursor is on the text matched so far: the frontend
	// shows it at Cursor() instead of at the end of the prompt line.
	SearchIncrCursor() bool
	// ColonLiteralNext reports that a ^V (or ^Q) is pending on the line
	// being typed (Message, or PendingOutputPrompt on the ex input screen):
	// the line ends with the '^' that shows it, and the cursor is on that
	// '^', not after it, as in nvi. See ColonCursorText.
	ColonLiteralNext() bool
	// Split reports whether more than one screen is displayed. When true the
	// frontend draws each screen's status line in reverse video as a divider.
	Split() bool
	// Screens enumerates every displayed screen (split window) in display order
	// with its geometry and active state. A single-screen session returns one
	// active pane. The single-screen View accessors above report the active
	// screen, so a frontend that ignores splits still renders correctly.
	Screens() []ScreenView
}

// ScreenView is one screen (split window) within the display: a per-screen View
// plus its placement (Roff/Coff row/column offsets, Rows/Cols extent) and
// whether it currently has the cursor (Active). Its View accessors report that
// screen's own buffer, cursor, viewport, and status line.
type ScreenView interface {
	View
	Roff() int
	Coff() int
	Rows() int
	Cols() int
	Active() bool
}

// LineRange is an inclusive 1-based range of buffer lines.
type LineRange struct {
	First, Last int64
}

// ChangeSet is an incremental-render hint passed to Frontend.Render describing
// what changed since the previous render. A frontend may ignore the hints and
// repaint everything; they exist so a GUI can repaint minimally.
type ChangeSet struct {
	Full           bool        // repaint everything
	Sync           bool        // discard the cached screen and repaint from scratch (^L/^R, tty-corruption recovery)
	DirtyLines     []LineRange // buffer lines whose content changed
	CursorMoved    bool
	ModeChanged    bool
	MessageChanged bool
	Scrolled       bool // Viewport.Top changed
}

// ShellRunner is implemented by frontends that can run an interactive shell for
// :shell. The engine passes the shell program from the shell option and the
// editor's current directory (the one :cd last set). :cd does not chdir the
// process -- one process holds many editors -- so the child starts in the
// launch directory unless the host uses cwd. inExMode is true when ex line
// mode already owns the terminal (no extra suspend needed). GUI hosts may
// open an external terminal or report that the command is unavailable.
type ShellRunner interface {
	RunShell(shell, cwd string, inExMode bool) error
}

// BangRunner runs :!cmd when no line range is given, for a host that runs the
// command itself: ex batch mode hands it the editor's own streams, so what it
// writes is not seen by the engine and not changed (nvi ex_exec_proc, D526).
// Tests may stub it. A host with neither BangRunner nor TerminalRunner has no terminal
// to give a command, so the engine captures the output in a pty
// (bangpty_unix.go) and the bangcapture option is always on.
type BangRunner interface {
	RunBang(shell, cmd, cwd string) error
}

// ExWriter is a line host whose commands write to the same output as ex does.
// ExWrite is called before such a command with the ex output the command line
// has given so far, so that it comes first (nvi flushes its own output there).
type ExWriter interface {
	ExWrite(lines []string)
}

// TermLineEnd says how the ex command line typed after ":" at the continue
// prompt of a terminal :! (TerminalRunner.TermLine) ended.
type TermLineEnd int

const (
	TermLineEnter     TermLineEnd = iota // <CR> or <Esc> with a command: run it
	TermLineEmpty                        // <CR> or <Esc> on an empty line: prompt again
	TermLineCancel                       // erased past the ":": back to the editor
	TermLineInterrupt                    // ^C: back to the editor, "Interrupted"
)

// BusyIndicator is implemented by a frontend that can show a message while a
// long operation runs inside the engine, before the operation returns and
// the next Render: the slow open-time look for recovery files
// (recoveryScanMsg). ShowBusy is called on the engine's input goroutine, in
// the middle of a command and possibly before the screen is up (a file named
// on the command line); it must show msg at once, and take it down when msg
// is "". nvi has busy messages of its own (vi/vs_msg.c vs_busy), on the last
// line of the screen. A frontend without it shows nothing.
type BusyIndicator interface {
	ShowBusy(msg string)
}

// TerminalRunner is implemented by frontends that can give the terminal to a
// :!cmd, as nvi's ex_exec_proc does (ex/ex_shell.c): the full-screen display
// is left for the terminal's normal screen, the command runs with the
// terminal as its standard input, output and error, and the continue prompt
// is shown there (nvi vs_ex_resolve, vs_wait). The engine drives the sequence
// through these calls; all are made on the engine's input goroutine. A host
// without it (GoVi.app) cannot hand over a terminal: the output is captured
// and shown in the editor, and the bangcapture option cannot be turned off.
type TerminalRunner interface {
	// TermLeave leaves the full-screen display for the terminal's normal
	// screen, in cooked mode (nvi scr_screen(SC_EX) and SA_ALTERNATE off). It
	// does nothing when ex line mode already owns the terminal.
	TermLeave() error
	// TermWrite writes s on the terminal as it is ("\n" ends a line).
	TermWrite(s string)
	// TermRun runs c with the terminal as its standard input, output and
	// error and waits for it. A ^C typed meanwhile goes to the command; the
	// editor is not stopped by it, and interrupted reports it, with err how
	// the command ended (nvi proc_wait's message in ex mode, D458).
	TermRun(c *exec.Cmd) (interrupted bool, err error)
	// TermKey writes prompt where the cursor is, cut to the terminal's width
	// and clearing the rest of the line, and reads one key in raw mode (nvi
	// vs_wait). As nvi reads its input
	// queue, the key is the next the editor already has: from queued (the
	// rest of a map's expansion or an @ buffer; false when there is none),
	// then any the frontend has read ahead, then the terminal's.
	TermKey(prompt string, queued func() (rune, bool)) (rune, error)
	// TermLine replaces the prompt line with ":" and reads an ex command
	// line in raw mode, echoing it (nvi's colon line after ':' at the
	// continue prompt), its keys taken as TermKey takes one. After
	// TermLineEnter the cursor stays at the end of the line: the engine
	// writes the newline when something follows (nvi's output scrolls the
	// line up), or else the next prompt over the line. After TermLineEmpty
	// it is at the start of the ":" line.
	TermLine(queued func() (rune, bool)) (string, TermLineEnd, error)
	// StartupWrite writes lines on the terminal before any screen has
	// started: the first call moves to the terminal's last row, as nvi's ex
	// screen does. The host then waits for Enter before the first screen,
	// even with nothing left to show.
	StartupWrite(lines []ExLine)
	// TermReturn goes back to the full-screen display; the next Render
	// paints it whole. It does nothing when TermLeave did nothing.
	TermReturn()
}

// TermReader is implemented by a TerminalRunner that can give the terminal to
// a read filter, :r !cmd, as its standard input, as nvi's ex_filter does for
// FILTER_READ (ex/ex_filter.c: "the utility reads from the terminal (e.g. :r!
// cat works)"); the command's output still goes into the buffer, through a
// pipe.
type TermReader interface {
	// TermRead runs c with the terminal as its standard input and waits
	// for it; the caller has set c's standard output and error. In vi the
	// full-screen display is not left for the normal screen (nvi ex_read.c
	// does not switch out of the alternate screen for a filter read): the
	// cursor goes to the start of the bottom row and the terminal is put in
	// cooked mode, so what is typed is echoed there (nvi scr_screen(SC_EX)).
	// The display stays set aside, as after TermLeave, until TermReturn
	// paints it whole again (nvi vs_ex_resolve): a message can be written
	// on the terminal first. In ex line mode, or at the continue prompt of
	// a :! run on the terminal, the terminal is already the editor's. A ^C
	// typed meanwhile goes to the command, and interrupted reports it, as
	// TermRun's does.
	TermRead(c *exec.Cmd) (interrupted bool, err error)
}

// TermHolder is implemented by a host whose terminal a command run through
// pipes may still use: a filter, :w !cmd, a shell file-name expansion, which
// nvi runs in vi with its terminal as it is (ex/ex_filter.c, ex_argv.c
// argv_sexp). nvi is blocked reading the command's output meanwhile and does
// not read the terminal, so the command can open /dev/tty and read what is
// typed there (`:w !sudo tee %` asks for a password so) (D459).
type TermHolder interface {
	// TermHold stops reading the terminal, so that the command gets what
	// is typed, and leaves it in vi's mode with the signal keys on, as
	// nvi's is: a ^C is the terminal's SIGINT, to the command and the
	// editor both (Engine.InterruptSignal). The cursor goes to the start
	// of the bottom row. tty is the terminal, for a command that takes it
	// as its standard input, or nil when the host has none to give;
	// release puts the terminal back and goes on reading it, and must be
	// called once the command has ended. Keys typed after the command
	// ended are read then.
	TermHold() (tty *os.File, release func())
}

// TypeaheadReporter is implemented by a host that reads keys in bursts and
// can tell whether keys the user typed are already read and waiting behind
// the one being handled. nvi's KEYS_WAITING counts them (they are in its
// input queue), and text input then skips the showmatch flash.
type TypeaheadReporter interface {
	KeysTypedAhead() bool
}

// TermStandout is implemented by a TerminalRunner that can write in inverse
// video, as nvi writes an error message on the terminal (vi/vs_msg.c vs_msg
// with SA_INVERSE, cl/cl_funcs.c cl_attr: the terminal's standout mode).
type TermStandout interface {
	// TermWriteStandout writes s as TermWrite does, in standout mode when
	// the terminal has one.
	TermWriteStandout(s string)
}

// Suspender is implemented by terminal frontends that can job-control suspend
// (^Z, :suspend, :stop). GUI hosts do not implement this.
type Suspender interface {
	Suspend() error
}

// Frontend is implemented by the host. The engine calls these methods
// synchronously from the goroutine that drives Engine.Input; a GUI host should
// marshal the work onto its UI thread. A Frontend must never call back into the
// Engine from within these methods.
type Frontend interface {
	// Render is invoked when presentation state changes. The frontend pulls
	// what it needs from v, guided by cs.
	Render(v View, cs ChangeSet)
	// Bell signals an error/alert (visual or audible). A frontend that can
	// flash the screen instead is also a Flasher.
	Bell()
	// SetTitle tells a host whose window always shows the file's name (a GUI
	// title bar) that :f or Save As changed it. A terminal's title follows
	// View.WindowTitle instead.
	SetTitle(title string)
}

// Flasher is implemented by a frontend that can flash the screen. Flash is then
// called for a bell while the flash option is on, as in nvi, and Bell only
// while it is off (or in ex mode).
type Flasher interface {
	Flash()
}
