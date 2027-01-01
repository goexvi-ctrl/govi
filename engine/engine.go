package engine

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"govi/engine/buffer"
	"govi/engine/mark"
	"govi/engine/register"
)

// Options configures a new Engine.
type Options struct {
	// LookupEnv is the environment the editor goes by: HOME, TMPDIR, SHELL,
	// TERM, CDPATH, EXINIT and NEXINIT. nil is that of the process, which is
	// not the user's when the editor runs in a shell inside a program.
	LookupEnv func(name string) (string, bool)
}

// Engine is the embeddable editor core. A host constructs one with a Frontend,
// opens a file, sets the viewport geometry, and feeds input events; the engine
// drives the Frontend via Render. It has no terminal or GUI dependency.
type Engine struct {
	lookupEnv func(string) (string, bool) // Options.LookupEnv
	ownEnv    bool                        // it was given

	fe  Frontend
	scr *screen // the active screen; always == screens[cur]
	vi  *vimode

	// screens are the displayed editor screens (split windows), ordered
	// top-to-bottom then left-to-right (nvi's WIN scrq, kept sorted by roff,coff).
	// A single unsplit session has exactly one. cur is the index of the active
	// screen; scr is kept pointing at screens[cur].
	screens []*screen
	cur     int

	// regs is the cut buffers, which every screen points at (Registers).
	regs *register.Set

	// filePos remembers where the cursor was in each file a screen has left,
	// keyed by the file's name as given (nvi's FREF lno/cno with
	// FR_CURSORSET, common/exf.c file_end). Editing that file again -- ^^,
	// :e #, :n, :e! -- returns there (file_cinit).
	filePos map[string]Pos

	// atBufferRunes is set while an @ buffer's runes are dispatched: its
	// <newline>s are ^J (nvi v_at.c), not the <Enter> of a map or a paste.
	atBufferRunes bool
	// atDepth counts the @ buffers being run inside one another, and
	// atAbort is set when that passes maxAtDepth: every replay still running
	// stops, and the flag clears when the outermost @ returns (D279).
	atDepth int
	atAbort bool

	// bg holds backgrounded screens (nvi's GS hidden queue gp->hq): screens
	// removed from the display by :bg or a :fg swap, kept editable and
	// restorable by :fg/:Fg.
	bg []*screen

	// closeAsked and closeScr are the state of a host's walk over the files
	// closing the editor would lose text of (CloseCheckBegin): the files
	// given so far, and the screen of the one given last.
	closeAsked map[*exf]bool
	closeScr   *screen

	// colonHist and searchHist are the lines entered at the ':' and at the
	// / and ? prompts while the cedit option is set (the first is nvi's
	// wp->ccl_sp's buffer, vi/v_ex.c). Shared by every comedit window, never
	// discarded -- the history and any in-window edits to it survive window
	// close.
	colonHist, searchHist cmdHistory

	// termH/termCols are the size the screens are laid out in: termH is the
	// total number of display rows (text rows of all screens plus one status
	// row per screen), termCols the width. termH is 0 until the first Resize.
	termH    int
	termCols int

	// hostLines and hostCols are the terminal's own size, as last given to
	// Resize. setLines and setCols are what :set lines= and columns= asked
	// for, 0 when the terminal's size is used. startSized tells that the host
	// gave the terminal's size before the startup files (SetStartupSize).
	hostLines, hostCols int
	setLines, setCols   int
	startSized          bool

	// msgQueue holds messages an ex command set before a later one replaced
	// screen.msg (queueMsg); statusMsg is the status line of a file just
	// entered, which nvi shows after the command's own messages and cuts to
	// fit (msgq_status MSTAT_TRUNCATE); exWaitYes makes the command's output
	// wait for a key even when it is one line (nvi SC_EX_WAIT_YES).
	msgQueue  []queuedMsg
	statusMsg string
	exWaitYes bool
	// recoverMsgs holds the report of a recovery file that could not be
	// written (recoveryFailed) until it can be shown: with the next ex
	// command's messages, or once a vi command ends in command mode.
	// An open-time report (armRecovery) waits here for the first screen
	// when vi starts with no -c command.
	recoverMsgs []queuedMsg
	// rcvAtStartup: ex, a batch script, or vi -c. The first file is then
	// opened while the screen is still ex's (nvi common/main.c leaves
	// SC_EX set when there is a -c command, and ex never leaves it), so
	// an open-time recovery report is startup output. Vi with no -c shows
	// it on the first screen instead.
	rcvAtStartup bool
	// statusNewFile is the statusMsg of a file entry that said "new file"
	// (see exf.newFile). nvi builds the status line only when it shows it,
	// after the rest of the '|' line, so a :f there says "new file" and
	// the status line does not (fileStatus).
	statusNewFile string
	// batch: an ex batch session (nvi -s, SC_EX_SILENT), which shows no
	// file status line on entry.
	batch bool
	// outAfterMsgs is command output that follows the command's messages
	// (a :set query after an error), which nvi writes on from the end of
	// the last message.
	outAfterMsgs []string
	// colonMsg is the message the last colon command left on the status
	// row, its period already written (D192): viResolve leaves it as it is.
	colonMsg string
	// exResolved is the status-row text exResolve left: nvi's
	// vs_ex_resolve has written it already (ex output up to the full
	// screen width, vs_output), so viResolve must not split it again at
	// the vi message width (D394).
	exResolved string
	// exWrote is nvi's SC_SCR_EXWROTE for a colon command: :! ran on the
	// terminal, so the command's messages are written as they are, with no
	// period (vs_msg's ex path; D192).
	exWrote bool

	// tagWarned holds the tags files whose read error has been reported, so
	// it is shown once (nvi TAGF_ERR_WARN) until the file is read again or
	// the tags option changes (tagWarnOpt is the value it belongs to).
	tagWarned  map[string]bool
	tagWarnOpt string

	// statusIns is set while text input runs, once refreshOtherStatus has
	// looked at the changes the input command made before it.
	statusIns bool

	paste   pasteState // whether the keys that arrive are a paste (paste.go)
	pasteCR bool       // the last pasted character was a <CR>

	mapPending []KeyEvent // typed keys accumulating toward a possible map LHS
	// termKeys are the terminal's key sequences (SetTermKeys), matched
	// like maps against typed keys (nvi cl/cl_term.c installs them as
	// maps): an <escape> that may begin one waits escapetime (D373).
	termKeys   map[string]KeyEvent
	keyStrings map[string]SpecialKey // SetKeyStrings; nil for an xterm's
	queuedKeys int                   // replay runes (map RHS, @ buffer, paste) not yet dispatched
	run        *inputRun             // the event being worked on by a goroutine that can wait (pagewait.go)
	pages      *pagePlayer           // follows the output of the colon command in progress
	replaySrcs []*replaySrc          // the runs of replay runes being dispatched, innermost last
	mappedNext bool                  // the next queued key comes from a map's RHS (see replay)
	curMapped  bool                  // the key being dispatched comes from a map's RHS
	// flushMapped is set when a vi command fails with mapped keys queued
	// after it: the mapped replays drop the rest of their keys (D254).
	flushMapped bool
	// abDepth, abCnt and abFlush track keys fed back by abbreviations
	// (pushAbbrev): how deeply expansions nest, how many keys they have
	// fed in a row, and whether the limit was passed and the rest are
	// being discarded (nvi abcnt, MAX_ABBREVIATION_EXPANSION).
	abDepth int
	abCnt   int
	abFlush bool
	// bells counts the bells rung (bellCounter), so the vi loop can tell a
	// command that failed (nvi vi/vi.c goto err) from one that did not.
	bells int
	// bellSched is nvi's G_BELLSCHED: an M_BERR bell waiting to be rung
	// (berrBell, ringScheduledBell).
	bellSched bool
	// host is the frontend as given to New; fe wraps it to count bells.
	// Optional frontend interfaces are looked up on host.
	host Frontend

	// cscopes are the running cscope subprocess connections (nvi exp->cscq),
	// shared across all screens; cscopeInit records whether the CSCOPE_DIRS
	// environment variable has been consulted yet.
	cscopes    []*cscopeConn
	cscopeInit bool
	// cscopeCont is a :cscope find paused after a screenful of lines that
	// arrived before "cscope: N lines" (nvi parse's msgq, which waits in
	// vs_scroll). Nil when no find is waiting on a key (D469).
	cscopeCont *cscopeCont

	// gopls has the running gopls processes (the gopls option) by the
	// directory of the files they answer for; one may be there under several.
	gopls map[string]*goplsConn

	quit    bool
	exitMsg string // set when a signal caused the exit; printed by the host

	// redrawRequested is set by ^L/^R and consumed by the next diff() so the
	// frontend forces a full physical repaint (nvi v_redraw). This recovers the
	// display after another program has written to the tty; ordinary paints only
	// push changed cells and cannot fix corruption the editor did not cause.
	redrawRequested bool

	// interrupted / interruptCh carry the user's ^C (SIGINT) request across the
	// frontend->engine boundary. They are the one piece of engine state a frontend
	// may touch concurrently with the goroutine driving Input (see Interrupt): a
	// long-running command must be able to observe a ^C that lands while it is
	// still executing, and the engine is otherwise single-threaded. CPU-bound
	// loops poll interrupted; blocking operations select on interruptCh.
	interrupted atomic.Bool
	interruptCh chan struct{} // buffered(1)
	// intrUnseen is set when a command a ^C stopped fails without looking
	// at the interrupt, as nvi's :r !, :w ! and shell expansion do: at a
	// startup command nvi's wait for Enter then ends at once
	// (startupCmdIntr, D458).
	intrUnseen bool
	// startupCmdIntr records that the -c command was interrupted, for the
	// host (TakeStartupInterrupt): startupIntrSeen, or startupIntrUnseen
	// when the interrupt was not looked at (intrUnseen).
	startupCmdIntr int
	// intrBySignal is set when the interrupt came as the terminal's SIGINT
	// (InterruptSignal), which the commands sharing the terminal have had.
	intrBySignal atomic.Bool
	// terminating is set when a fatal signal has arrived (Terminate).
	terminating atomic.Bool

	// startIntr is a ^C typed at the startup "Press Enter to continue"
	// prompt (StartupInterrupted), not yet reported; intrSeen records that
	// the command being run has seen the interrupt (Interrupted) and so
	// reports it itself.
	startIntr bool
	intrSeen  bool

	// intrKey: the last command was stopped by a ^C and said so. The
	// frontend also sends that ^C as a key, which is dropped (dropIntrKey).
	intrKey bool

	// intrEcho is the message of an interrupt that stopped a map's
	// expansion (remapKey). The terminal also sends the ^C as a key once
	// the expansion stops; that key reports intrEcho in place of its
	// plain "Interrupted" (intrMsg).
	intrEcho string

	// startCols is the terminal's width at startup (SetStartupCols), the
	// width messages made before the screen exists are cut to.
	startCols int

	// poller is the frontend's InterruptPoller when it implements one (set at
	// New); pollCount/lastPoll throttle how often Interrupted calls it.
	poller    InterruptPoller
	pollCount int
	lastPoll  time.Time

	wordBoundary WordBoundaryFunc // double-click word selection (GUI hosts)

	// guiHandoff, when set, is the host's hook for :gui: it launches a
	// graphical editor on the session file the engine just wrote. Unset in
	// hosts that have no GUI to hand off to. See exgui.go.
	guiHandoff GUIHandoffFunc

	// preserved holds the snapshots :preserve made in this session. They
	// are never removed by it, not even when one is recovered (Recover).
	preserved []string

	// noRecoveryCheck turns off the open-time look for recovery files
	// (SetRecoveryCheck, govi -N). recScanWarn is how long that look runs
	// before it says so (recoveryScanWarnAfter), and now is the clock it
	// reads; tests replace both.
	noRecoveryCheck bool
	recScanWarn     time.Duration
	now             func() time.Time

	// Line-oriented ex (Q) output: while exLineMode is set, command output is
	// collected into exOut for a line-at-a-time host instead of the transcript.
	exLineMode bool
	exOut      []string
	exOutInv   []bool // which exOut lines are error messages (appendMarked)
	exSilent   bool   // this ex line is a batch script line (ExBatchLine): suppress autoprint etc.
	// silent is nvi's SC_EX_SILENT for the session: -s, or ex whose stdin
	// is not a terminal. It turns the silent options off and drops
	// informational messages. It is not G_SCRIPTED (see scripted): -s at
	// a terminal still enters vi and autoindents.
	silent bool
	// scripted is nvi's G_SCRIPTED: stdin is not a terminal. Ex commands
	// then come from a script (if_name "script"), a failure ends the
	// session, and a/i/c do not autoindent. -s on a terminal is not this.
	scripted bool
	// scriptFailed is set when a scripted ex command failed, so the host
	// exits 1 (nvi ex.c returns 1 when G_SCRIPTED and ex_cmd fails).
	scriptFailed bool
	// statusPending is nvi's SC_STATUS during an ex command line: file_init
	// queued the file-entry line, and ex prints it after the line's other
	// output, before the next prompt (D480). Vi shows it through exResolve.
	statusPending bool
	// skipModeline is nvi VIP_S_MODELINE (vi/vi.h). vs_resolve sets it
	// when one message line is up. The next vs_paint clears it, and
	// skips vs_modeline when that paint redraws, so the message stays
	// for one command. A paint while keys wait clears the flag without
	// redrawing, and the command after that one replaces the line.
	skipModeline bool
	// modelineFresh: a vi command finished and its refresh (the top of
	// the next vi-loop iteration) has not run yet.
	modelineFresh bool
	// rowText is the message LASTLINE is showing. rowKind is its kind.
	// rowResolved is the text vs_resolve already counted. rowEcho is set
	// when s.msg holds that row because we put it back, not because the
	// command posted it again: the same words posted by the next command
	// are a new message (vs_resolve's totalcount). Empty rowText is the
	// modeline, which is blank unless ruler or showmode is set.
	rowText     string
	rowKind     MessageKind
	rowResolved string
	rowEcho     bool
	// mapMsgs are the messages that commands of a map left while more keys
	// of it wait, on screen mapMsgScr (see carryMapMsgs). mapMsgsOnly: the
	// status row shows nothing but those. statusRow is the row's text when
	// it is the status line of a file just entered (nvi SC_STATUS).
	mapMsgs     []mapMsg
	mapMsgScr   *screen
	mapMsgsOnly bool
	statusRow   string
	// exFnFailed is set when an ex command's own function failed, as
	// against its parsing (unknown command, bad address, usage): nvi's
	// ex_cmd ends a scripted session for the first (SC_EXIT_FORCE) but not
	// for the second, which decides what a failing -c does in batch mode.
	exFnFailed  bool
	gBodyFailed bool // the :global that just returned failed in its body
	// batchStartup is set while the -c command of a batch session runs.
	batchStartup bool
	// batchVisual is set when :visual ran in a batch script line, and
	// batchVisualAt is how much of exOut was printed before it: nvi switches
	// to vi at the end of the line, which fails with no terminal, and what
	// the rest of the line prints goes to its message queue (D337).
	batchVisual   bool
	batchVisualAt int

	// ifName and ifLine are where the running ex command came from when the
	// user did not type it: "script" and its line when stdin is not a
	// terminal (nvi G_SCRIPTED; -s on a terminal is not), or a :source'd
	// file and its line (nvi wp->excmd.if_name / if_lno). nvi's msgq puts
	// "name, line: " in front of an error message from such a command.
	// ifName is empty for a command the user typed.
	ifName string
	ifLine int
	// countLines tells the next exExecute that its text is from the place
	// ifName and ifLine give, so that ifLine follows the lines of it.
	countLines bool

	// inColon is set while a command typed on the vi colon line runs
	// (runColon): only then does a :! go to the terminal, because only
	// runColon resolves it (termResolve). termOut is set while that :! has
	// left the full-screen display for the terminal's normal screen (nvi
	// SC_SCR_EXWROTE on the terminal path); termEcho is the bang echo
	// (D205) set on the status row meanwhile, kept there for the return.
	inColon bool
	// inInput is set while input handles an event.
	inInput  bool
	termOut  bool
	termEcho string
	termIntr bool // a command run while termOut was interrupted: no wait
	// readHeld is set while a vi read filter (:r !cmd) has the display set
	// aside (TermReader): runColon either shows the command's message on
	// the terminal with the continue prompt, or goes back at once.
	readHeld bool
	termNL   bool // the ':' line just read ends with no newline yet (termNewline)
	termGap  bool // a prompt went over its ':' line: a blank line comes next
	// exWaitNo is set by :shell: nvi returns from it without the continue
	// prompt (ex_shell.c SC_EX_WAIT_NO), also at the terminal prompt.
	exWaitNo bool

	// lastBang is the previous (expanded) shell command run by :! or :r !,
	// substituted for an unescaped '!' in the next bang argument (nvi
	// exp->lastbcomm). Empty means no previous command.
	lastBang string

	startup   bool // true while reading EXINIT / exrc startup information
	noFileYet bool // no file read in yet (the startup sources): see needFileYet
	// startupFile is set when a startup source edited a file (:e, :n, :tag
	// in EXINIT or an exrc file; nvi sets sp->frp): it is the first file,
	// and the command-line files follow it (see StartupFile).
	startupFile bool
	inGlobal    bool // a :g/:v body is running (nvi SC_EX_GLOBAL)
	// atRangeDepth counts addressed :@ runs (nvi AGV_AT). A file or screen
	// change while it is non-zero fails the command, as it does inside :g/:v.
	atRangeDepth int
	// exAtDepth counts :@ buffers running inside one another.
	exAtDepth int
	// fileScreenChanged is nvi's SC_EXIT, SC_EXIT_FORCE, SC_FSWITCH or
	// SC_SSWITCH after the ex command that just ran. exExecuteOne clears it
	// at the start of each command.
	fileScreenChanged bool
	// exitSet is the SC_EXIT / SC_EXIT_FORCE part of that. A file switch
	// (SC_FSWITCH) sets fileScreenChanged only, so the rest of a '|' line
	// still runs; a quit does not (ex/ex.c rsuccess). Cleared with it.
	exitSet bool
	// motionBerrSet means a vi motion already put its M_BERR text up
	// (verbose). The caller then must not also ring (common/msg.c msgq).
	motionBerrSet bool
	// logCorrectAt, when logCorrectSet, is where nvi's LOG_CORRECT put
	// the undo cursor of the typed command now running: its change set
	// begins there (beginChange), not where the command was typed (D292).
	logCorrectAt  Pos
	logCorrectSet bool
	colonLine     string // the vi colon line being run, for the ex input screen
	sourcing      int    // nesting depth of running :source commands
	launchCtx     LaunchContext
	// startOpts is the options as the startup files left them (noteStartOpts).
	startOpts options
	cwd       string // per-instance working directory (:cd, relative :read/:write)

	// gMsg is the line of output a :g body last put on the vi message line
	// (gMsgSet says it is valid); a second line moves both to the overlay.
	gMsg    string
	gMsgSet bool

	// startupCmdRan records that the -c/+cmd command ran (nvi gp->c_option),
	// which then owns the initial cursor: EnterEx leaves it alone.
	startupCmdRan bool
	// startupTagSet records that a -t tag was found (StartupTag). The tag
	// search, which nvi runs after file_cinit's ex-mode last-line placement,
	// owns the initial cursor, so EnterEx leaves it alone; and nvi only
	// queues the -c command in file_cinit, to run when the editor starts, so
	// it starts on the tag line instead of the last line (D393).
	startupTagSet bool
	// startSwitch is nvi's SC_FSWITCH as the -t lookup at startup leaves
	// it (ex_tag_nswitch), or a -c or startup-file command that entered a
	// file (D357). Nothing clears it until the first command is
	// done (vi/vi.c after each command, ex/ex.c after each ex command
	// line), so when that command is a colon command its last prompt is
	// the plain one, as after any file switch (vs_ex_resolve SCROLL_W):
	// "Press any key to continue: ", where ':' only dismisses it (D519).
	// startSwitchEx notes that ex mode has run a command line since,
	// startSwitchColon that a ':' has been typed in vi.
	startSwitch, startSwitchEx, startSwitchColon bool
	// tagExScreen is set for a -t lookup nvi runs while the screen is still
	// ex's: ex mode, or vi with -c (common/main.c switches to vi before
	// ex_tag_first only when there is no -c). Open then starts on the last
	// line, as file_cinit does in ex, and a search miss is startup output.
	// StartupTag clears it.
	tagExScreen bool
	// inStartupCmd is set while the -c/+cmd command runs on the startup
	// ex screen (runStartupCmdNow): what it writes is startup output,
	// which the host shows before the first screen.
	inStartupCmd bool
	// colonPlace gives the errors of the colon command runColon runs the
	// place msgq gives an ex command the user did not enter (ifName):
	// the -c command run from vi (runStartupColon).
	colonPlace bool
	// startupColon is the -c command of a vi session whose -t tag was
	// found: nvi runs it as a vi colon command once vi starts
	// (RunStartupColon, D411).
	startupColon string
	// startupOut is what the -c/+cmd command printed, for the host to show
	// before the first screen (see RunStartupCmd / TakeStartupOutput).
	startupOut []string
	startupInv []bool // which startupOut lines are error messages
	// startupInWindow: the first screen shows startupOut (ShowStartupOnScreen).
	startupInWindow bool
	// noStartupQuit: a startup file cannot quit the editor (IgnoreStartupQuit).
	noStartupQuit bool
	// deferredCmd is a -c/+cmd command held back because the first file was
	// new; it runs when an existing file is next loaded (runDeferredStartupCmd).
	deferredCmd string
	// noPrintDefault keeps a bare address in ex mode from printing the line
	// (nvi E_NOPRDEF, set by ex_run_str for -c and .exrc commands).
	noPrintDefault bool

	// cmdRunner, when non-nil, runs shell command lines in-process instead of
	// spawning the shell option, for hosts where fork/exec is unavailable
	// (iOS). See CommandRunner and SetCommandRunner.
	cmdRunner CommandRunner

	// inPlaceFallback is what SetInPlaceWriteFallback set. Writes now go
	// into the file itself (D522), so nothing reads it.
	inPlaceFallback bool
}

// SetInPlaceWriteFallback is kept for the iOS host, which calls it. It once
// let a write that could not make its sibling temp file (an iOS
// security-scoped document directory permits writing the opened file but not
// creating a new one beside it) write the file in place instead. Every write
// now goes into the file itself, as nvi's does (writeLines, D522), so the
// setting changes nothing.
func (e *Engine) SetInPlaceWriteFallback(v bool) { e.inPlaceFallback = v }

// New returns an Engine that renders through fe. Call Open and Resize before
// feeding input.
func New(fe Frontend, o Options) *Engine {
	e := &Engine{
		lookupEnv:    o.LookupEnv,
		ownEnv:       o.LookupEnv != nil,
		host:         fe,
		wordBoundary: DefaultWordBoundary,
		interruptCh:  make(chan struct{}, 1),

		noRecoveryCheck: !defaultRecoveryCheck,
		recScanWarn:     recoveryScanWarnAfter,
		now:             time.Now,
	}
	if !e.ownEnv {
		e.lookupEnv = os.LookupEnv
	}
	e.fe = bellCounter{Frontend: fe, e: e}
	e.poller, _ = fe.(InterruptPoller)
	e.setBuffer(buffer.New(), "")
	e.initBangCapture()
	return e
}

// setBuffer creates the initial screen with default editor settings. Used once
// at New.
func (e *Engine) setBuffer(store buffer.LineStore, name string) {
	e.regs = register.New()
	e.scr = &screen{
		regs:          e.regs,
		cursor:        Pos{Line: 1, Col: 0},
		top:           1,
		mode:          ModeCommand,
		showModeLabel: "Command",
		opts:          defaultOptions(e.getenv),
		maps:          newMapTable(),
	}
	attachExf(e.scr, newExf(store, name))
	e.scr.startFileCount = true
	e.screens = []*screen{e.scr}
	e.cur = 0
	e.vi = newVimode()
}

// Registers returns the cut buffers, which all the screens share. The set is
// the same one for the life of the engine, and may be used, shared and
// unshared (register.Set.Share) at any time, a running command included.
func (e *Engine) Registers() *register.Set { return e.regs }

// replaceBuffer swaps the file being edited while preserving editor-global
// state (options, maps, registers) and geometry, as vi does across :e / :n.
func (e *Engine) replaceBuffer(store buffer.LineStore, name string) {
	x := newExf(store, name) // fresh undo log and marks
	// What is on disk under the name now is what the buffer was read from
	// (nvi file_init); openFile replaces it with the status taken with the
	// file's snapshot.
	if name != "" {
		x.disk = stampPath(e.canonicalPath(name))
	}
	e.switchExf(x)
}

// switchExf makes the active screen show file x: a freshly read one, or one
// already open in another screen (nvi file_init sharing an EXF).
func (e *Engine) switchExf(x *exf) {
	s := e.scr
	// A command that switches the file leaves the old text on the screen
	// behind the messages it makes (D332, D206).
	if (e.inColon || e.inInput) && s.stale == nil && s.exf != x {
		s.stale = s.snapshotText()
	}
	if s.exf != x {
		// ":e!" in a temporary buffer reads its file again: it is still the
		// throwaway one.
		if old := s.exf; old != nil && old.tempFile && old.name == x.name {
			x.tempFile = true
			x.tmpPath, old.tmpPath = old.tmpPath, ""
		}
		// The screen leaves its file; the old file (its handle, recovery
		// file and lock) lives on if another screen still shows it (nvi
		// file_end with refcnt > 1).
		e.releaseExf(s)
		attachExf(s, x) // drops the display memo
	}
	s.cursor = Pos{Line: 1, Col: 0}
	s.setTop(1)
	// A file not edited before is drawn from the cursor line at the next
	// refresh (nvi file_init SC_SCR_TOP); restoreFilePos centers instead.
	s.topNext = true
	// The initial column is also the sticky column (common/exf.c
	// file_cinit: sp->rcm = sp->cno).
	s.desiredCol = 0
	s.desiredEOL = false
	// A file switch in ex mode (Q, or ex batch mode) stays in ex mode.
	if s.mode != ModeExText {
		s.mode = ModeCommand
		s.showModeLabel = "Command"
	}
	s.colon = nil
	// Keep the vi state machine across the file switch. nvi's :n reuses the
	// same screen and only swaps the underlying file, so the vi-private state
	// -- the '.' dot replay buffer, f/t char-search repeat, undo direction --
	// survives (v_init.c v_screen_copy: "User can replay the last input").
	// Recreating it here would drop '.' when stepping through :n a/b/c or an
	// argument list like `govi *.go`. The command-building fields (op, count,
	// pending, inserting) are already idle at :n time, so nothing stale leaks.
}

// Open loads path into the active buffer. A missing file starts an empty,
// unsaved buffer named path (vi's "new file"). Large files are paged from disk
// rather than read whole.
//
// Once the file is in, nvi's file_cinit (common/exf.c) places the cursor: in
// ex mode on the last line, at its first nonblank (the file stays in ex mode),
// and a -c command held back for a new first file (RunStartupCmd) runs now if
// this file exists.
func (e *Engine) Open(path string) error {
	e.endPaused()
	if err := e.openFile(path); err != nil {
		return err
	}
	s := e.scr
	// The startup sources run in ex: a file they edit starts on its last
	// line too, and entering vi then centers it (nvi vi.c v_init; D388).
	if e.startup {
		s.centerNext = true
	}
	if s.mode == ModeExText || e.startup || e.tagExScreen {
		if n := s.store.Lines(); n > 0 {
			s.cursor = Pos{Line: n, Col: s.nviNonblank(n)}
			s.desiredCol = s.displayCursorColOf(n, s.cursor.Col)
			s.desiredEOL = false
		}
	}
	if e.deferredCmd != "" && e.fileExists(s.name) {
		e.runDeferredStartupCmd()
	}
	e.initPrevContext(e.scr)
	return nil
}

// initPrevContext sets the previous-context mark (the ' and ` mark) at the
// cursor of a file just loaded, as nvi's common/exf.c file_cinit does
// (ABSMARK1, set with userset 0 so a mark the user or a command has set
// stays), unless the file is empty. So d followed by two quotes right after
// startup deletes the first line (D068).
func (e *Engine) initPrevContext(s *screen) {
	if s.store.Lines() == 0 {
		return
	}
	e.initPrevContextAt(s, s.cursor)
}

// initPrevContextAt sets the previous-context mark of s at p, as file_cinit's
// mark_set(ABSMARK1) does.
func (e *Engine) initPrevContextAt(s *screen, p Pos) {
	s.marks.Restore(mark.PrevContext, mark.Mark{Line: p.Line, Col: p.Col})
}

// queueFileStatus records the file-entry line file_init just set on the
// message line (nvi SC_STATUS). In ex mode it is shown after the rest of
// the command line, not between the '|' commands (D480). A -c command and
// a silent session leave it for the screen, or drop it (D357, SC_EX_SILENT).
func (e *Engine) queueFileStatus() {
	e.statusMsg = e.scr.msg
	if e.inStartupCmd || e.exSilent || e.silent || e.batch {
		return
	}
	if e.scr.mode == ModeExText {
		e.statusPending = true
	}
}

// SetScripted marks the session as nvi's G_SCRIPTED (stdin is not a
// terminal): a later Q reads a script, and a/i/c do not autoindent.
func (e *Engine) SetScripted() { e.scripted = true }

// Scripted reports G_SCRIPTED (SetScripted).
func (e *Engine) Scripted() bool { return e.scripted }

// SilentSession reports nvi's SC_EX_SILENT for the session (SetExSilent or
// the batch host), as opposed to one ExBatchLine.
func (e *Engine) SilentSession() bool { return e.silent || e.batch }

// silentNow reports nvi's SC_EX_SILENT for the command being run: a silent
// session, or a line a host runs silently.
func (e *Engine) silentNow() bool { return e.exSilent || e.SilentSession() }

// infoMsg puts an informative message (nvi M_INFO) on the message line. A
// silent session drops it, in vi too (common/msg.c, SC_EX_SILENT; D485).
func (e *Engine) infoMsg(m string) {
	if e.silentNow() {
		return
	}
	e.scr.msg, e.scr.msgKind = m, MsgInfo
}

// EndScript ends a scripted ex session whose command failed (nvi ex.c
// returns 1 when G_SCRIPTED). The host exits 1.
func (e *Engine) EndScript() {
	e.scriptFailed = true
	e.quit = true
}

// ScriptFailed reports whether EndScript ran.
func (e *Engine) ScriptFailed() bool { return e.scriptFailed }

func (e *Engine) openFile(path string) error {
	// Keep the file name exactly as given (relative or absolute), like nvi's
	// FR_NAME: it is what the status line shows and, crucially, what later file
	// operations re-resolve against the *current* directory. Only the filesystem
	// access below uses the resolved path. Storing the absolute path here would
	// make a :w after a :cd write to the original directory instead of the new one.
	name := e.pathSearch(e.scr, trimExBlanks(path))
	resolved := e.canonicalPath(name)
	// nvi backs a file that does not exist with a temporary file made in the
	// directory option, and the edit fails when it cannot be made (D242).
	if _, err := os.Stat(resolved); isNoFile(err) {
		tmp, err := e.MakeTempFile()
		if err != nil {
			return err
		}
		os.Remove(tmp)
	}
	if e.startup {
		e.startupFile = true // an :e in a startup file reads one in (D388)
	}
	e.noFileYet = false
	// The file we are leaving becomes the alternate file, even when it is
	// the one edited again (nvi file_init FS_SETALT: set_alt_name to the
	// old frp's name), so :e of the current file makes it the alternate.
	// A temporary file is never an alternate name: leaving it clears the
	// alternate. :e and :e! with no name keep it (exEdit).
	if e.scr != nil && e.scr.tempFile {
		e.scr.altFile = ""
	} else if e.scr != nil && e.scr.name != "" {
		e.scr.altFile = e.scr.name
	}
	// A file already open in another screen is shared, not read again
	// (common/exf.c file_init: same device and inode -> postinit).
	if x := e.findExf(e.scr, resolved); x != nil {
		e.switchExf(x)
		setOpenReadonly(e.scr, resolved, true)
		e.homeCursor(e.scr)
		e.restoreFilePos(e.scr)
		e.scr.msg, e.scr.msgKind = e.screenStatusMsg(e.scr), MsgInfo
		e.queueFileStatus()
		return nil
	}
	// nvi file_init (common/exf.c) edits anything that exists but warns when
	// it is not a regular file. Its db layer reads no lines from a directory,
	// so a directory is edited as an empty buffer under its name; reading it
	// here would load the raw directory entries.
	notRegular := ""
	if fi, err := os.Stat(resolved); err == nil && !fi.Mode().IsRegular() {
		notRegular = fmt.Sprintf("Warning: %s is not a regular file", name)
		if fi.IsDir() {
			e.replaceBuffer(buffer.New(), name)
			setOpenReadonly(e.scr, resolved, false)
			e.msgErrQueued(notRegular)
			e.scr.msg, e.scr.msgKind = e.screenStatusMsg(e.scr), MsgInfo
			e.queueFileStatus()
			e.armRecovery(e.scr.exf)
			return nil
		}
	}
	store, fh, fi, err := buffer.NewPagedFile(resolved, e.snapshotDirs(e.scr)...)
	if err != nil {
		if isNoFile(err) {
			e.replaceBuffer(buffer.New(), name)
			setOpenReadonly(e.scr, resolved, false)
			if m := e.notDirMsg(name, err); m != "" {
				e.msgErrQueued("Warning: " + m)
			}
			e.scr.msg = fmt.Sprintf("%s: %snew file: line %d", e.scr.name, e.fileCountText(e.scr), e.scr.cursor.Line)
			e.scr.msgKind = MsgInfo
			e.queueFileStatus()
			// The status line says "new file" once; a silent ex session
			// shows none, so its first :f does (nvi FR_NEWFILE, SC_EX_SILENT).
			e.scr.newFile = e.batch || e.exSilent || e.silent
			e.statusNewFile = e.statusMsg
			e.armRecovery(e.scr.exf)
			// A file never written can have been lost too (D352).
			e.checkRecoveryOnOpen()
			return nil
		}
		return fileSysErr(name, err)
	}
	// replaceBuffer releases the previous file: its handle, lock and
	// recovery file go unless another screen still shows it.
	e.replaceBuffer(store, name)
	e.scr.file = fh
	e.scr.disk = stampOf(fi)
	e.scr.log.NoEOL = store.NoEOL()
	e.homeCursor(e.scr)
	setOpenReadonly(e.scr, resolved, true)
	if notRegular != "" {
		e.msgErrQueued(notRegular)
	}
	// The lock warning goes ahead of the status line, as nvi queues it in
	// file_init (D557).
	if m := e.lockFile(e.scr, resolved); m != "" {
		e.msgInfoQueued(m)
	}
	chars := fi.Size()
	e.scr.msg = fmt.Sprintf("%s: %s%d lines, %d characters", e.scr.name, e.fileCountText(e.scr), store.Lines(), chars) + e.scr.noeolMark()
	e.scr.msgKind = MsgInfo
	e.queueFileStatus()
	// A file edited before returns to where it was left (D041).
	e.restoreFilePos(e.scr)
	// Before the recovery scan: a directory that cannot be used must not
	// be created by it (recdir does, and nvi's rcv_tmp already failed).
	e.armRecovery(e.scr.exf)
	e.checkRecoveryOnOpen()
	return nil
}

// MakeTempFile creates an empty vi.XXXXXX file in the directory option and
// returns its name, as nvi's file_init does for the backing file of an
// unnamed or new file (common/exf.c): an empty directory option and a
// directory that cannot hold the file are errors.
func (e *Engine) MakeTempFile() (string, error) {
	dir := e.scr.opts.Str("directory")
	if dir == "" {
		return "", fmt.Errorf("No directory edit option specified")
	}
	f, err := os.CreateTemp(dir, "vi.")
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		return "", fmt.Errorf("Error: Unable to create temporary file: %s", sysErrText(err))
	}
	name := f.Name()
	f.Close()
	return name, nil
}

// homeCursor puts the cursor of a freshly loaded file on line 1, or with the
// comment option, in vi, on the line that afterComment gives, at nvi's
// nonblank() (common/exf.c file_cinit): the first nonblank, or the last blank
// of an all-blank line. That column is also the desired column for j and k
// ("The initial column is also the most attractive column"). This holds for
// a tab-indented line too (D171, decided 2026-12-07: match nvi).
//
// The line goes to the top of the screen (nvi file_init, SC_SCR_TOP), or, when
// vi is only starting, to the middle (vi/vi.c v_init, SC_SCR_CENTER).
func (e *Engine) homeCursor(s *screen) {
	s.topNext = true
	if e.termH == 0 {
		s.centerNext = true
	}
	line := int64(1)
	if s.opts.Bool("comment") && s.mode != ModeExText {
		line = s.afterComment()
	}
	col := s.nviNonblank(line)
	s.cursor = Pos{Line: line, Col: col}
	s.desiredCol = s.displayCursorColOf(line, col)
	s.desiredEOL = false
}

// afterComment is nvi's file_comment (common/exf.c): the first line after a
// leading "#" or "//" comment, or the line that ends a leading "/*" comment.
// Empty lines may come before the comment, but no blanks. It is line 1 if there
// is no such comment, or if nothing but the comment is in the file.
func (s *screen) afterComment() int64 {
	n := s.store.Lines()
	first := int64(1)
	for first <= n && len(s.lineView(first)) == 0 {
		first++
	}
	starts := func(ln int64, mark ...rune) bool {
		b := s.lineView(ln)
		return len(b) >= len(mark) && slices.Equal(b[:len(mark)], mark)
	}
	var in func(ln int64) bool // line ln is part of the comment
	switch {
	case first > n:
		return 1
	case starts(first, '#'):
		in = func(ln int64) bool { return starts(ln, '#') }
	case starts(first, '/', '/'):
		in = func(ln int64) bool { return starts(ln, '/', '/') }
	case starts(first, '/', '*'):
		in = func(ln int64) bool {
			b := s.lineView(ln)
			for i := 1; i < len(b); i++ {
				if b[i-1] == '*' && b[i] == '/' {
					return false
				}
			}
			return true
		}
	default:
		return 1
	}
	for ln := first; ln <= n; ln++ {
		if !in(ln) {
			return ln
		}
	}
	return 1
}

// setOpenReadonly applies nvi's file_init readonly rule (common/exf.c:396-402)
// to a file just loaded into s: an existing file with no write permission bits,
// or one the process cannot write (access(2)), is edited with `readonly` set,
// so an unforced :w, :wq, :x or ZZ refuses to replace it. Any other file clears
// the option, unless -R / view or :set readonly set it in this screen
// (readonlySet). A file another screen has open is readonly while another
// editor has it locked; nvi forgets the lock there.
func setOpenReadonly(s *screen, resolved string, exists bool) {
	ro := s.exf.lockedOut
	if exists {
		if fi, err := os.Stat(resolved); err == nil && fi.Mode().Perm()&0o222 == 0 {
			ro = true
		} else if !canWriteFile(resolved) {
			ro = true
		}
	}
	s.readonlyFile = ro
	s.opts.b["readonly"] = ro || s.readonlySet
}

// StartupFile reports whether a startup source (EXINIT, NEXINIT, an exrc
// file) edited a file with :e, :n, :tag or the like. That file is then the
// first one edited, and the host gives the command-line files to
// FollowStartupFile instead of opening them (nvi common/main.c: "If the tag
// option or ex startup commands loaded a file, then any file arguments are
// going to come after it"; D388).
func (e *Engine) StartupFile() bool { return e.startupFile }

// FollowStartupFile makes the argument list the file a startup source edited
// followed by files, as nvi's main does. With no files the argument list the
// startup commands left (none after :e, the :n list after :n) stays.
func (e *Engine) FollowStartupFile(files []string) {
	if len(files) == 0 {
		return
	}
	e.scr.argv = append([]string{e.scr.name}, files...)
	e.scr.argIdx = 0
	e.scr.startFileCount, e.scr.fileCountShown = true, false
	e.addFileCount(e.scr)
}

// OpenArgs sets the file argument list and opens the first file. With no
// arguments it leaves the initial empty buffer.
func (e *Engine) OpenArgs(args []string) error {
	e.endPaused()
	e.scr.argv = args
	e.scr.argIdx = 0
	if len(args) == 0 {
		return nil
	}
	return e.Open(args[0])
}

// Close releases any file handles held by the engine's screens, the
// background ones too: a GUI host closes many engines in one process.
func (e *Engine) Close() error {
	e.endPaused()
	e.releaseLocks()
	e.eachExf((*exf).releaseRecovery) // one left behind can be recovered now
	e.eachExf((*exf).removeTemp)
	e.cscopeReset() // terminate any running cscope subprocesses
	e.goplsStop()
	var firstErr error
	for _, screens := range [][]*screen{e.screens, e.bg} {
		for _, s := range screens {
			if s.file != nil {
				if err := s.file.Close(); err != nil && firstErr == nil {
					firstErr = err
				}
				s.file = nil
			}
		}
	}
	return firstErr
}

// lockFile takes the advisory edit lock on the file s has just read in, when
// the lock option is set (nvi common/exf.c file_init, file_lock): a
// non-blocking exclusive lock held on a dedicated fd for as long as some
// screen shows the file. If another process holds it, s's file is edited
// read-only, so the readonly write-guard protects the first session's edits,
// and lockFile returns the warning to show. The lock is keyed on the file, so
// it interoperates with nvi.
func (e *Engine) lockFile(s *screen, resolved string) string {
	if s.opts.Bool("lock") && s.exf.acquireLock(resolved) == lockUnavail {
		s.opts.b["readonly"] = true
		return lockedMsg(s)
	}
	return ""
}

// lockedMsg is nvi's message for a file another editor holds.
func lockedMsg(s *screen) string {
	return s.statusName() + " already locked, session is read-only"
}

// acquireLock takes the advisory edit lock on resolved for x using a dedicated
// fd (nvi keeps a separate lock fd, ep->fd). On success the fd is held in
// x.lockF until released; on LOCK_UNAVAIL/LOCK_FAILED the fd is closed and the
// result is returned so the caller can fall back to read-only.
func (x *exf) acquireLock(resolved string) lockResult {
	x.releaseLock()
	f, err := buffer.OpenNonblock(resolved)
	if err != nil {
		x.lockPath = ""
		return lockFailed
	}
	r := tryFileLock(f)
	x.lockedOut = r == lockUnavail
	if r == lockSuccess {
		x.lockF = f
		x.lockPath = resolved
		return r
	}
	f.Close()
	x.lockPath = ""
	return r
}

// releaseLock drops x's advisory edit lock (closing its fd releases the
// flock).
func (x *exf) releaseLock() {
	if x.lockF != nil {
		x.lockF.Close()
		x.lockF = nil
	}
}

// releaseLocks drops the advisory edit locks of every open file.
func (e *Engine) releaseLocks() {
	e.eachExf((*exf).releaseLock)
}

// relockAfterWrite re-takes x's advisory lock after a temp-file+rename write.
// The rename replaces the inode the lock was held on with a new one, so without
// this the lock would silently evaporate on the first :w (nvi writes in place
// and keeps its lock). Best-effort: only when x already holds the lock and the
// write was to x's own file; a failure leaves it unlocked rather than erroring
// a successful write.
func (x *exf) relockAfterWrite(resolved string) {
	if x.lockF == nil {
		return
	}
	x.acquireLock(resolved)
}

// ShouldQuit reports whether a quit command has been issued; the host event
// loop should stop feeding input and tear down once this is true. It is not
// yet while the output of the command line that quit waits for a key
// (waitQuit).
func (e *Engine) ShouldQuit() bool { return e.quit && !e.Paused() }

// ClearQuit resets the quit flag after the host cancels a close (:q with unsaved
// changes, or a dismissed save sheet).
func (e *Engine) ClearQuit() { e.quit = false }

// RunEx executes an ex command programmatically (e.g. from a GUI menu or host
// configuration), as if typed on the colon line without the leading ':'.
func (e *Engine) RunEx(cmd string) error {
	e.endPaused()
	return e.exExecute(cmd)
}

// curView builds the read-only View over the editor state: a plain single-screen
// view when unsplit, or a renderView enumerating every screen when split. All
// Render calls and WithView use it.
func (e *Engine) curView() View {
	if len(e.screens) <= 1 {
		return view{s: e.scr}
	}
	return renderView{view: view{s: e.scr}, all: e.screens, cur: e.cur}
}

// WithView calls fn with the read-only View of the current editor state. A host
// that pulls state on demand (rather than reacting to Render) uses this to lay
// out a frame between inputs. The View is valid only for the duration of the
// call; the engine is quiescent while fn runs (it must not feed input from fn).
func (e *Engine) WithView(fn func(View)) { fn(e.curView()) }

// MapPending reports whether input is buffered awaiting more keys to resolve a
// possible map. A host can use this to arm a key-timeout (sending a
// TimeoutEvent) so an ambiguous map prefix does not hang.
func (e *Engine) MapPending() bool { return len(e.mapPending) > 0 && !e.Paused() }

// QuotingNext reports whether a ^V quotes the next key: in text input
// (nvi vi/v_txt.c K_VLNEXT) or on the colon line, the input line of an ex
// a/i/c included. nvi's ^V quotes the one character that follows, so for a
// key the terminal sends as an escape sequence it quotes the <escape> and
// the rest of the sequence goes in as text. A terminal host then gives
// such a key as the bytes the terminal sent (D516).
func (e *Engine) QuotingNext() bool {
	if e.scr == nil || len(e.mapPending) > 0 {
		return false
	}
	if e.scr.cmdLiteralNext {
		return true
	}
	m := e.vi
	return m != nil && m.inserting && m.literalNext &&
		(e.scr.mode == ModeInsert || e.scr.mode == ModeReplace)
}

// MapPendingEscape reports whether the key held for a possible map is a
// lone <escape>: MapTimeout is then escapetime, and a terminal host whose
// decoder already held that <escape> for a while can take the time off.
func (e *Engine) MapPendingEscape() bool {
	if len(e.mapPending) != 1 {
		return false
	}
	r, _ := mapKeyRune(e.mapPending[0])
	return r == 0x1b
}

// SetTermKeys gives the engine the key sequences of the host's terminal
// (cursor keys, function keys) and the key each one stands for. A terminal
// host decodes a sequence whose bytes arrive together itself; this table
// covers one whose bytes are split, as on a slow link: nvi installs the
// terminal's key strings as maps (cl/cl_term.c), so an <escape> that may
// begin one waits escapetime tenths of a second for the rest, or for good
// with notimeout or escapetime=0 (common/key.c v_event_get). The keys are
// matched where maps are (command mode and text input, not while a key is
// quoted or read unmapped). Every sequence must begin with <escape>. A GUI
// host, whose keys come as events, sets none, so its <escape> is taken at
// once. D373.
func (e *Engine) SetTermKeys(keys map[string]KeyEvent) { e.termKeys = keys }

// MapTimeout is how long the host waits for another key while MapPending
// before it sends a TimeoutEvent, as nvi's v_event_get sets it (common/
// key.c, D151): escapetime tenths of a second when the pending keys begin
// with <escape>, keytime tenths otherwise. It is 0 -- wait for the next key
// however long it takes -- when the timeout option is off, or the value is
// 0 (nvi's cl_event treats a 0 ms timeout as none).
func (e *Engine) MapTimeout() time.Duration {
	o := e.scr.opts
	if len(e.mapPending) == 0 || !o.Bool("timeout") {
		return 0
	}
	n := o.Int("keytime")
	if r, _ := mapKeyRune(e.mapPending[0]); r == 0x1b {
		n = o.Int("escapetime")
	}
	return time.Duration(n) * 100 * time.Millisecond
}

// MatchPending reports whether a showmatch bracket flash is active, so the host
// can arm a timer (matchtime tenths of a second) to clear it.
func (e *Engine) MatchPending() bool { return e.scr.matchActive && !e.Paused() }

// MatchTime returns the showmatch flash duration in tenths of a second.
func (e *Engine) MatchTime() int { return e.scr.opts.Int("matchtime") }

// RefreshInterval returns the minimum interval between screen repaints during
// fast terminal input (govi extension). Zero disables throttling.
func (e *Engine) RefreshInterval() time.Duration {
	d, err := parseRefresh(e.scr.opts.Str("refresh"))
	if err != nil {
		return defaultRefresh
	}
	return d
}

// Resize sets the viewport geometry and repaints fully. rows is the number of
// text rows for a single full-screen session (terminal height minus the one
// status row); cols the width. The engine tracks the full terminal height
// (rows+1) so it can lay out split screens, each of which carries its own status
// row.
//
// A size set with :set lines= or columns= stays until the terminal's own size
// changes: a host tells the same size again when it comes back from ex mode or
// a :! (nvi restarts the screen from O_LINES and O_COLUMNS each time).
// One set by a startup file is the size of the first screen in a host that
// called SetStartupSize; in a GUI the window's size counts (D142).
func (e *Engine) Resize(rows, cols int) {
	first := e.termH == 0
	changed := rows+1 != e.hostLines || cols != e.hostCols
	if first && !e.startSized || !first && changed {
		e.setLines, e.setCols = 0, 0
	}
	e.hostLines, e.hostCols = rows+1, cols
	e.layout()
	// The first screen shows a recovery report saved at open, with the
	// file status (nvi vs_resolve when SC_SCR_VI is first set).
	if first {
		e.showStartupOnScreen()
		e.showOpenRecovery()
		// Messages saved for the first screen (a -t tag that was not
		// found, D430) go ahead of the file's status line.
		if len(e.msgQueue) > 0 {
			e.viResolve()
		}
		// A -c command queued for vi after a -t jump (D411).
		e.runStartupColon()
	}
	e.fe.Render(e.curView(), ChangeSet{Full: true})
}

// Continued is Resize for a host that comes back from a stop (^Z). The size is
// then the terminal's again, in place of one set with :set lines= or columns=,
// as nvi compares the two there (cl/cl_funcs.c cl_suspend).
func (e *Engine) Continued(rows, cols int) {
	e.hostLines, e.hostCols = 0, 0
	e.Resize(rows, cols)
}

// layout lays the screens out in the terminal, or in the part of it that the
// lines and columns options give; rows past that part stay blank. A value
// larger than the terminal is not laid out larger (D506), and lines=1 still
// has one text row and the status line.
func (e *Engine) layout() {
	first := e.termH == 0
	lines, cols := e.hostLines, e.hostCols
	if e.setLines > 0 {
		lines = min(lines, max(e.setLines, 2))
	}
	if e.setCols > 0 {
		cols = min(cols, e.setCols)
	}
	changed := e.termH != lines || e.termCols != cols
	e.termH, e.termCols = lines, cols
	for _, s := range e.screens {
		e.geomOptions(s)
	}
	if len(e.screens) <= 1 {
		rows := lines - 1
		s := e.scr
		resized := s.rows != rows || s.cols != cols
		s.roff, s.coff = 0, 0
		s.rows = rows
		s.cols = cols
		if first || resized {
			// A host that comes back from ex mode or a :! tells the size
			// again; a smaller window from z stays then.
			s.applyWindowOption()
		}
		switch {
		case first:
			// nvi common/main.c: the default ^D/^U size is (window + 1) / 2,
			// after -w and the startup files had their chance to set window.
			s.defScroll = (s.windowVal() + 1) / 2
		case resized:
			s.defScroll = 0 // re-derive the half-page size from the new height
		}
		s.clampCursor()
		s.scrollToCursor()
	} else if changed {
		e.relayout()
	}
}

// geomOptions stores the size in s's options: lines and columns are what :set
// gave, else the terminal's size, and their defaults are the terminal's, so
// :set lists a set size as changed. nvi derives the scroll option from the
// terminal's size once, before the startup files, and changes it no more; a
// host without that step has it follow the size until it is set.
func (e *Engine) geomOptions(s *screen) {
	o := s.opts
	o.setGeomDefault("lines", e.hostLines)
	o.setGeomDefault("columns", e.hostCols)
	if e.setLines > 0 {
		o.i["lines"] = e.setLines
	}
	if e.setCols > 0 {
		o.i["columns"] = e.setCols
	}
	if !e.startSized && o.i["scroll"] == o.di["scroll"] {
		o.setGeomDefault("scroll", max((e.hostLines-1)/2, 1))
	}
}

// relayout rescales the split layout to the new terminal size, preserving its
// topology: stacked screens stay stacked and side-by-side screens stay side by
// side. Every screen border is mapped proportionally from the old terminal
// rectangle to the new one -- a screen's bottom border is its own status row
// at roff+rows, a vertical border is the sacrificed divider column at
// coff+cols -- so borders shared between screens stay shared and the tiling
// has no gaps or overlaps at the new size. When the new size cannot keep every
// screen at its minimum (a divider would collide), it falls back to stacking
// the screens full-width.
func (e *Engine) relayout() {
	oldH, oldW := 0, 0
	for _, s := range e.screens {
		if b := s.roff + s.rows + 1; b > oldH {
			oldH = b
		}
		if r := s.coff + s.cols; r > oldW {
			oldW = r
		}
	}
	if oldH <= 0 || oldW <= 0 {
		e.relayoutStack()
		return
	}
	mapRow := func(b int) int { return (b*e.termH + oldH/2) / oldH }
	mapCol := func(b int) int { return (b*e.termCols + oldW/2) / oldW }

	type geom struct{ roff, coff, rows, cols int }
	mapped := make([]geom, len(e.screens))
	for i, s := range e.screens {
		top := mapRow(s.roff)
		bot := mapRow(s.roff + s.rows + 1)
		left := 0
		if s.coff > 0 {
			// The screen starts one past the divider column its left border
			// shares with its neighbor; map the divider, not the offset, so
			// both sides agree on where it lands.
			left = mapCol(s.coff-1) + 1
		}
		right := e.termCols
		if s.coff+s.cols < oldW {
			right = mapCol(s.coff + s.cols)
		}
		g := geom{roff: top, coff: left, rows: bot - top - 1, cols: right - left}
		if g.rows < minScreenRows || g.cols < 1 {
			e.relayoutStack()
			return
		}
		mapped[i] = g
	}
	for i, s := range e.screens {
		g := mapped[i]
		s.roff, s.coff, s.rows, s.cols = g.roff, g.coff, g.rows, g.cols
		e.finishRelayout(s)
	}
}

// relayoutStack is the fallback layout when proportional rescaling cannot fit:
// the screens are stacked top to bottom in display order, full-width, keeping
// their relative heights. Any vertical split collapses.
func (e *Engine) relayoutStack() {
	n := len(e.screens)
	tot := 0
	for _, s := range e.screens {
		tot += s.rows + 1
	}
	if tot <= 0 {
		tot = 1
	}
	roff := 0
	for i, s := range e.screens {
		var disp int
		if i == n-1 {
			disp = e.termH - roff // remainder to the last screen
		} else {
			disp = (s.rows + 1) * e.termH / tot
		}
		if disp < 2 {
			disp = 2
		}
		s.roff = roff
		s.coff = 0
		s.cols = e.termCols
		s.rows = disp - 1
		e.finishRelayout(s)
		roff += disp
	}
}

// finishRelayout re-derives a screen's display state after relayout moved or
// resized it.
func (e *Engine) finishRelayout(s *screen) {
	s.applyWindowOption()
	s.defScroll = 0
	e.geomOptions(s)
	s.clampCursor()
	s.scrollToCursor()
}

// snapshot of the presentation-relevant fields, used to compute a ChangeSet.
type snap struct {
	cursor Pos
	top    int64
	topSub int
	mode   Mode
	msg    string
	kind   MessageKind
	// confirm: a :s///c question is up (its prompt is not s.msg).
	confirm bool
	linger  bool
}

func (e *Engine) snap() snap {
	s := e.scr
	return snap{cursor: s.cursor, top: s.top, topSub: s.topSub, mode: s.mode, msg: s.msg, kind: s.msgKind,
		confirm: s.subConfirm != nil, linger: s.lingerShown()}
}

// input is Input's work for one event.
func (e *Engine) input(ev Event) {
	switch v := ev.(type) {
	case PasteEvent:
		e.setPaste(v.Start)
		return
	case StringEvent:
		if e.paste == pasteOff {
			e.setPaste(true)
			defer e.setPaste(false)
		}
	}
	// Discard a leftover interrupt when the command FINISHES, not on entry
	// (nvi's CLR_INTERRUPT). The frontend records a ^C out of band
	// (Engine.Interrupt) on a separate goroutine and can poll it ahead of the
	// main loop (see frontend/tcell forwardInterrupts), so a ^C typed to abort
	// *this* command may already be set before Input begins. Clearing on entry --
	// as an earlier version did -- swallowed such a ^C and let a long search /
	// :s / :g / :! run to completion with no feedback. Deferring the clear lets
	// this command's interruptible loops observe the flag first, then drops only
	// an interrupt left over once the command is done, so it cannot leak into the
	// next command.
	if e.dropIntrKey(ev) {
		return
	}
	defer e.endInput()
	e.inInput = true
	e.flushMapped = false
	switch v := ev.(type) {
	case KeyEvent:
		if !colonInterrupt(v) {
			e.intrEcho = ""
		}
	case StringEvent:
		e.intrEcho = ""
	}
	if e.startIntr {
		switch ev.(type) {
		case KeyEvent, StringEvent:
			// The startup ^C is still set for this command: what it
			// polls stops at once, as in nvi (INTERRUPTED).
			e.interrupted.Store(true)
		}
	}

	before := e.snap()

	// A showmatch bracket flash is cleared by the next real key (which is then
	// processed normally, so the cursor returns and the keystroke takes effect).
	if e.scr.matchActive {
		switch ev.(type) {
		case KeyEvent, StringEvent:
			e.scr.matchActive = false
		}
	}

	// A pending output overlay (e.g. :set all, :exusage) is paged by keypress.
	if e.handlePendingOutput(ev) {
		return
	}
	// A file-name completion list goes at the next key (nvi v_txt).
	if a := e.scr.marea; a != nil && a.filec && !a.waiting() {
		switch ev.(type) {
		case KeyEvent, StringEvent, InterruptEvent:
			e.scr.marea = nil
			e.redrawRequested = true
		}
	}

	keysRan := false // ev brought keys, or ended the wait of keys held for a map
	switch v := ev.(type) {
	case ResizeEvent:
		e.Resize(v.Rows, v.Cols)
		return
	case StringEvent:
		keysRan = true
		// Pasted text: literal in text input, else keys that bypass map
		// expansion.
		if e.paste == pasteText {
			e.pasteRunes([]rune(v.Text))
		} else {
			e.replayRunes([]rune(v.Text))
		}
	case KeyEvent:
		keysRan = true
		if e.paste == pasteText {
			if r, ok := literalRune(v); ok {
				e.pasteRunes([]rune{r})
			}
		} else {
			e.handleKeyEvent(v)
		}
	case InterruptEvent:
		e.flushMapPending()
		e.interrupt()
	case TimeoutEvent:
		if e.scr.matchActive {
			e.scr.matchActive = false // showmatch flash elapsed
		} else {
			keysRan = e.MapPending()
			e.mapTimeout()
		}
	default:
		// SuspendEvent: nothing to do.
	}
	if e.startIntr && keysRan {
		e.reportStartupInterrupt()
	}

	// A message left by a vi command that is wider than the screen is split
	// over several lines and waits for a key (nvi vs_resolve). Output left on
	// the screen under the colon line goes away with the colon line.
	if a := e.scr.marea; a != nil && !a.waiting() && e.scr.mode != ModeExColon {
		e.dismissArea(e.scr)
	}
	e.reportReadErr()
	// A recovery file that could not be written is reported ahead of the
	// command's own message, when the command leaves the screen in command
	// mode with nothing waiting for a key (noteRecovery, SyncRecovery).
	e.noteInsertRecovery()
	e.noteDiskChange()
	e.showRecoveryMsgs()
	e.endMapMsgs()
	if e.scr.msg != before.msg || e.statusMsg != "" || len(e.msgQueue) > 0 {
		e.viResolve()
	}
	e.refreshOtherStatus()
	e.scr.clampCursor()
	// Behind a message area the screen keeps its place: nvi's refresh, which
	// scrolls to the cursor, comes when the area is gone (D411).
	if a := e.scr.marea; a == nil {
		e.scr.stale = nil
		e.scr.scrollToCursor()
	} else {
		e.scr.lrAdjustColon()
	}
	// The refresh at the top of the next vi-loop iteration: the last
	// command of a map, or a command that was typed.
	e.viLoopRefresh()
	e.fe.Render(e.curView(), e.diff(before))
	// Drawing reads lines too: a line that could not be read for the screen
	// is reported at once, not at the next key.
	if e.reportReadErr() {
		e.fe.Render(e.curView(), ChangeSet{MessageChanged: true})
	}
}

// readErrStore is a store that can fail to read a line of its file (a paged
// store reading its snapshot, buffer.Paged).
type readErrStore interface {
	TakeReadErr() *buffer.ReadError
}

// reportReadErr shows nvi's message for a line that could not be read
// (common/vi_db1.c db_err, "Error: unable to retrieve line %lu") when some
// file's store failed a read since the last check; the line itself reads as
// empty. It reports whether there was one.
func (e *Engine) reportReadErr() bool {
	var first *buffer.ReadError
	e.eachExf(func(x *exf) {
		if rs, ok := x.store.(readErrStore); ok {
			if re := rs.TakeReadErr(); re != nil && first == nil {
				first = re
			}
		}
	})
	if first == nil {
		return false
	}
	e.scr.msg = fmt.Sprintf("Error: unable to retrieve line %d", first.Line)
	e.scr.msgKind = MsgError
	return true
}

func (e *Engine) diff(b snap) ChangeSet {
	a := e.snap()
	sync := e.redrawRequested
	e.redrawRequested = false
	return ChangeSet{
		Sync:           sync,
		CursorMoved:    a.cursor != b.cursor,
		Scrolled:       a.top != b.top || a.topSub != b.topSub,
		ModeChanged:    a.mode != b.mode,
		MessageChanged: a.msg != b.msg || a.kind != b.kind || a.confirm != b.confirm || a.linger != b.linger,
	}
}

func (e *Engine) interrupt() {
	s := e.scr
	if s.subConfirm != nil {
		// An interrupt at the confirm prompt quits, as q does (nvi
		// ex_subst.c E_INTERRUPT), and the report of what was changed
		// follows.
		e.endSubstConfirm(confirmQuitErr{})
	}
	if s.exInput != nil {
		e.exInputInterrupt()
	}
	s.exCont = ""
	if s.mode == ModeExColon {
		s.mode = ModeCommand
		s.colon = nil
		s.resetColonEdit()
		s.filterL1, s.filterL2 = 0, 0
		e.cancelIncSearch()
	}
	e.fe.Bell()
}

// dispatchKey routes a single keypress to the current mode's handler. Command,
// insert, and replace modes are handled by the vi state machine (vi.go); the
// command line (':' ex commands and '/' '?' searches) is handled here. Map
// expansion happens upstream in handleKeyEvent.
func (e *Engine) dispatchKey(ev KeyEvent) {
	// While an ex a/i/c command is collecting input, every key feeds the
	// collector regardless of the visual mode it was started from.
	if e.scr.exInput != nil {
		e.exInputKey(ev)
		return
	}
	// While a :s///c confirmation is pending, every key answers the prompt
	// (in ex mode, edits the answer line).
	if sc := e.scr.subConfirm; sc != nil {
		if sc.line {
			e.substConfirmLineKey(ev)
		} else {
			e.substConfirmKey(ev)
		}
		return
	}
	switch e.scr.mode {
	case ModeExColon:
		e.cmdlineKey(ev)
	case ModeExText:
		e.exModeKey(ev)
	default:
		e.vi.key(e, ev)
	}
}

// enterCmdline starts command-line input with the given prompt prefix.
func (e *Engine) enterCmdline(prefix rune) {
	e.scr.mode = ModeExColon
	e.scr.cmdPrefix = prefix
	e.scr.colon = nil
	e.scr.resetColonEdit()
	e.scr.filterL1, e.scr.filterL2 = 0, 0
	e.startPromptInput()
	e.startIncSearch(prefix)
}

// startPromptInput starts the abbreviation and input-map state of a new
// : / ? ! prompt line (nvi v_txt initializes abb and ec_flags per input).
func (e *Engine) startPromptInput() {
	s := e.scr
	e.mapMsgs = nil // the prompt takes the row
	s.cmdAbState, s.cmdAbOff, s.cmdMapOff = e.abStart(), false, false
	s.colonLeft = 0 // the line starts unshifted (v_txt.c: TMAP[1].coff = 0)
}

func (e *Engine) cmdlineKey(ev KeyEvent) {
	s := e.scr
	onEnter := func(line string) {
		prefix := s.cmdPrefix
		s.mode = ModeCommand
		s.colon = nil
		if t, ok := e.endIncSearch(line); ok {
			s.isrchTarget = &t
		}
		if (prefix == '/' || prefix == '?') && s.opts.Str("cedit") != "" {
			e.ceditLogSearch(prefix, line)
		}
		bells := e.bells
		e.runCmdline(prefix, line)
		// A failed search fails the vi command (vi/v_search.c returns
		// the error to the vi loop). A failed ex command is handled
		// in runColon (nvi ex_cmd discards the mapped keys itself).
		if (prefix == '/' || prefix == '?') && (e.bells != bells ||
			e.scr.msgKind == MsgError && e.scr.msg != "" && e.scr.msg != searchWrappedMsg) {
			e.viCommandFailed()
			if e.flushMapped {
				e.settleUndo()
				e.viReport()
			}
		}
	}
	onEscape := func() {
		e.cancelIncSearch()
		s.mode = ModeCommand
		s.colon = nil
		s.filterL1, s.filterL2 = 0, 0
		e.vi.searchOp = 0 // cancel a deferred operator-search (d/pat aborted)
		if s.cmdPrefix == '!' {
			e.filterAbandoned()
		}
	}
	opts := colonEditOpts{
		prompt:                true,
		leaveOnEmptyBackspace: true,
		onBackspaceOut: func() {
			if s.cmdPrefix == '!' {
				e.filterAbandoned()
			}
		},
		onEnter:  onEnter,
		onEscape: onEscape,
		// <escape> runs the line, as historic vi did (nvi v_tcmd sets
		// TXT_ESCAPE). On an empty line it sets TERM_ESC: the search
		// prompts still run (the bare prompt repeats the last pattern, nvi
		// v_exaddr), while v_ex and v_filter do nothing.
		onEscapeLine: func(line string) {
			if line == "" && s.cmdPrefix != '/' && s.cmdPrefix != '?' {
				onEscape()
				return
			}
			onEnter(line)
		},
		filec: s.cmdPrefix == ':' || s.cmdPrefix == '!',
	}
	// The cedit trigger applies to the ':' prompt (nvi passes TXT_CEDIT only
	// in v_ex) and, in govi, to the / and ? prompts (D601).
	if prompt := s.cmdPrefix; prompt == ':' || prompt != '!' && e.ceditAtSearch() {
		opts.onCedit = func(line string) {
			e.cancelIncSearch()
			s.mode = ModeCommand
			s.colon = nil
			s.filterL1, s.filterL2 = 0, 0
			// Text already typed moves into the history, unexecuted (nvi
			// v_ex: TERM_CEDIT with tp->len > 1 logs the partial line).
			if prompt != ':' {
				e.ceditLogSearch(prompt, line)
			} else if line != "" {
				e.ceditLog(line)
			}
			e.ceditOpen(prompt)
		}
	}
	prev := string(s.colon)
	e.colonEditKey(ev, opts)
	if s.mode == ModeExColon {
		e.incSearchStep(prev)
	} else {
		e.cancelIncSearch() // backspaced past the prompt
	}
}

// runCmdline dispatches a completed command line by its prompt prefix.
func (e *Engine) runCmdline(prefix rune, line string) {
	// The ':' / '?' / '!' command finishes here, back in command mode
	// (onEnter already left the prompt). Its refresh is the vi loop's.
	defer e.noteViCommand()
	// An operator with a search motion (d/pat) or the ! operator ends here:
	// log the cursor, the redo cursor of the change it made (nvi vi/vi.c
	// log_cursor after each command, D501), and report what it changed (nvi
	// vs_resolve), unless it went on into text input (c/pat), which does
	// both when the input ends.
	if prefix != ':' {
		defer func() {
			if !e.mappedKeysWaiting() && (e.vi == nil || !e.vi.inserting) {
				e.settleUndo()
				e.viReport()
			}
		}()
	}
	switch prefix {
	case '/':
		if err := e.runSearchLine(line, searchFwd); err != nil {
			e.scr.msg, e.scr.msgKind = err.Error(), MsgError
		}
	case '?':
		if err := e.runSearchLine(line, searchBack); err != nil {
			e.scr.msg, e.scr.msgKind = err.Error(), MsgError
		}
	case '!':
		l1, l2 := e.scr.filterL1, e.scr.filterL2
		e.scr.filterL1, e.scr.filterL2 = 0, 0
		cmd := trimExBlanks(line)
		if line == "" {
			// <CR> on the empty prompt: the user changed their mind
			// (nvi v_filter, TERM_CR), nothing is said.
			e.filterAbandoned()
			return
		}
		if cmd == "" {
			e.scr.msg, e.scr.msgKind = "Usage: "+bangUsage, MsgError
			return
		}
		cmd, err := e.prepBang(cmd)
		if err != nil {
			e.scr.msg, e.scr.msgKind = err.Error(), MsgError
			return
		}
		if err := e.filterLines(l1, l2, cmd); err != nil {
			e.scr.msg, e.scr.msgKind = err.Error(), MsgError
			e.scr.setRCM() // nvi v_exec_ex ends in v_ex_done
			e.scr.desiredEOL = false
			return
		}
		// The vi ! operator finishes here, after its command keys were
		// taken: finish it now so it sets dot (nvi V_DOT on !). A '.'
		// replay finishes in vimode.key.
		if m := e.vi; !m.replaying {
			m.changed = true
			m.finishCommand(e)
		}
	default:
		// While cedit is set, log the command to the colon history before
		// running it (nvi v_ex calls v_ecl_log before pushing the command, so
		// failing commands are kept too). Only this vi ':' prompt path logs:
		// startup files, ex line mode, :g bodies, and direct exExecute calls
		// never come through here, matching nvi's placement in v_ex.
		if e.scr.opts.Str("cedit") != "" {
			e.ceditLog(line)
		}
		// Do not trim here: parseEx skips leading blanks itself, and a substitute
		// keeps trailing blanks that belong to an unclosed replacement (":s/b/<tab>"
		// yields "a<tab>c"). The per-command arg parser trims where appropriate.
		// nvi's ex parser sees the prompt's ':' as part of the line, so the
		// leading colons are stripped before blanks are: ": :2d" is an
		// unknown command and ": \"x" is not a comment (nvi ex.c ex_cmd).
		e.runColon(":" + line)
		// The ex command's cursor is final, and its column becomes the
		// sticky column (nvi vi/v_ex.c v_ex_done sets VM_RCM_SET).
		e.scr.setRCM()
		e.scr.desiredEOL = false
		if e.mapOver() {
			e.settleUndo() // the vi loop after the ':' command (nvi vi/vi.c)
		}
	}
}
