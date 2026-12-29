# GoVi.app — the editor engine embedded in a native macOS application

This is the **embeddability proof** for govi: a native macOS (AppKit) application
with the govi editor engine running **in-process**. nvi is *embedded*, not
exec'd — there is no terminal and no child process. The same `engine` package
that backs the terminal frontend drives a Cocoa window here, demonstrating that
the engine has zero terminal/GUI coupling across its `Frontend`/`View` boundary.

It is also the base for features that go beyond what a terminal can offer, such
as spell checking and tooltips. [`GOVI-THE-MAC-APP.md`](../GOVI-THE-MAC-APP.md) is
the user's guide.

## Architecture

```
  ┌──────────────────────────────────────────────┐
  │  GoVi.app  (Swift / AppKit)                    │
  │                                                │
  │  GoviView : NSView                             │
  │    keyDown ─────────► GoviKeyRune/KeySpecial   │   C ABI
  │    draw(_:) ◄──────── GoviRowText/Cursor*      │ (libgovi.h)
  └───────────────┬────────────────────────────────┘
                  │  cgo c-archive (libgovi.a)
  ┌───────────────▼────────────────────────────────┐
  │  gui/bridge  (package main, //export)           │
  │    GoviStart/Resize/Key.../Compose/...          │
  │    host implements engine.Frontend              │
  └───────────────┬────────────────────────────────┘
                  │
  ┌───────────────▼────────────────────────────────┐
  │  engine  (no terminal/GUI deps)                 │
  │    Engine.Input(Event) ── drives ── View        │
  │  frontend/grid.Compose(View) ► character grid   │
  └─────────────────────────────────────────────────┘
```

- **`engine`** depends on no GUI library: the app uses the same `Frontend`/`View`
  contract as the tcell terminal frontend, and besides it the calls for a
  graphical host in `engine/gui.go` (selections, panes) and
  `engine/closecheck.go` (what a close would lose).
- **`frontend/grid`** lays the semantic `View` out into a flat character grid
  (wrapping, gutter, status line, cursor, showmatch) — all the vi presentation
  logic, shared and unit-tested in pure Go. The Swift side is a "dumb terminal"
  that just paints the grid and forwards keys.
- **`gui/bridge`** compiles the engine into a C archive and exposes a small C
  API (see `build/libgovi.h` after a build). The host pulls a fresh grid after
  each input via `GoviCompose` + `GoviRowText`.
- **`gui/macos`** is the Swift/AppKit app: a window, a `GoviView` that renders
  the grid in a monospaced font and translates `NSEvent` key presses into engine
  events, and timers for map/showmatch/recovery just like the terminal `Run`
  loop.

Each view runs its engine's input on a serial queue of its own (`engineInput`).
While a long command runs, the main thread takes only key events, so that `^C`
can reach `GoviInterrupt`. The bridge's command gate (`gui/bridge/gate.go`) turns
away other calls into an engine that is busy.

## Build

Requires a Go toolchain and the Xcode command-line tools (`swiftc`, `clang`):

```sh
./gui/build.sh
```

This produces `gui/build/GoVi.app`.

## Run

Use the `govi` binary's GUI mode (`govi -g`):

```sh
govi -g file1 file2 ...   # opens the files, in windows or tabs (Settings)
govi -g                   # opens an empty Untitled buffer
govi -G file              # block until no tab has the file open any more
```

Each file gets a window of its own, or a tab of the front window if Settings ▸
Open files in says so. A file that is already open is focused rather than
duplicated.

`govi -g` writes the working directory and the list of files to a payload file in
`~/Library/Application Support/GoVi/launch`, and runs
`open "govi://open?ctx=<token>"` (`cmd/govi/launch_darwin.go`). macOS then starts
GoVi.app or passes the URL to the running one. It has to know the app for that:
start it once from the Finder after installing it.

### Taking over a terminal session (`:gui`)

Typing `:gui` in the terminal editor moves that session into GoVi.app. The
engine writes the whole session -- every buffer's text *including changes never
written to disk*, cursors, undo/redo stacks, marks, registers, the `:` and search
histories, the last search and substitution, the options changed from the startup files' or the defaults, and the file
argument list -- to a session file (`engine/session.go`, JSON with
a version field), and the launcher hands it over on the same `govi://` route
`govi -g` uses:

```
  terminal govi  :gui
        |  engine.WriteSession -> $TMPDIR/govi-session-*.json
        |  cmd/govi/launch_darwin.go: move it to
        |     ~/Library/Application Support/GoVi/launch/state-XXXX
        |     write payload ctx-XXXX (cwd, one file= per session buffer, state=,
        |     active= for the tab to show, window= if :gui was given an argument)
        v  open "govi://open?ctx=ctx-XXXX"
  GoVi.app  validates the token, opens one tab per file= line, and calls
            GoviLoadSession(handle, state, i) on the i'th tab
        |
        v  engine.ApplySession restores buffer i over what was read from disk
```

The tabs are in one window: the front one or a new one (`EditorWindow.openSession`).
For `:gui pick` it is a new one, so the unwritten text is safe in the app before
`macos/WindowPicker.swift` asks which window the tabs should move to.

The session file is validated the same way a launch payload is (a bare
`state-...` name resolving inside the fixed launch dir), is mode 0600 because it
holds unsaved text, and is deleted once the tabs are open. The terminal session
then exits without writing anything: the changes belong to the app now. A file
already open in the app is focused rather than reloaded, so an incoming session
never overwrites a buffer that may have unsaved changes of its own. If the
session has unwritten changes to that file as well, they get a second tab.

Or run the app directly:

```sh
open gui/build/GoVi.app --args /path/to/file   # only on a fresh launch
gui/build/GoVi.app/Contents/MacOS/GoVi /path/to/file
```

Use it like vi: `i` to insert, `Esc`, `:w`, `:q`, `dd`, `/pattern`, etc. All
editing is handled by the embedded engine.

### Ex (Q) mode

Pressing `Q` enters line-oriented ex mode. A terminal leaves the alternate
screen for a scrolling line interface; the GUI equivalent is the window turning
into a scrolling transcript that grows downward — the `:` prompt and the line
you are typing sit just below the previous output (not pinned to the bottom),
and older lines scroll off the top as it fills. `:visual` returns to the editor.

### Windows

The app is multi-window and multi-tab — every window *and* every tab has its own
embedded engine instance:

- **Cmd-N** opens a new empty window.
- **Cmd-T** (or the tab bar's "+") opens a new empty tab in the current window.
- **Cmd-O** opens one or more files (in windows or tabs, as Settings says).
- **Cmd-W** (or `:q`) closes the current tab/window; the app quits when the last
  one closes.

Tabbing uses native macOS window tabbing, so dragging tabs between windows,
merging windows, and "Move Tab to New Window" (in the Window menu) all work with
no extra code: each tab is a separate `NSWindow` sharing a tabbing identifier.

This is enabled by the handle-based libgovi API: `GoviStart` returns a handle for
one editor and every call takes it, so windows and tabs are independent. The one
thing tabs share is the cut buffers, which belong to the window (`bridge/buffers.go`):
the host reports which window each tab is in (`GoviArrangeTabs`,
`macos/TabBuffers.swift`), and the bridge switches the buffers of a tab that moved.

### Spell checking

Standard macOS spell checking (via `NSSpellChecker`):

- Misspelled words on the visible lines get a **red squiggly underline**
  (continuous checking).
- **Right-click / control-click** a word brings up a context menu: spelling
  suggestions plus **Ignore/Learn Spelling** when the word is misspelled, a
  dictionary **Look Up "word"** (the system Dictionary popover), and
  **Cut/Copy/Paste**. The clicked word is selected so those commands act on it.
- **Edit ▸ Spelling ▸ Check Spelling While Typing** toggles it (persisted).

The engine supplies line text and a buffer-position→screen-cell mapping; the
view runs `NSSpellChecker`, draws the underlines, and applies corrections
through the same caret-range primitives as the rest of the GUI. Results are
cached per line text so unchanged lines are not re-checked.

### Tooltips

GoVi.app can show a tooltip for words the user has defined in a **tooltip
file** — hover documentation for a project's jargon, API names, config keys,
etc. Three exrc-settable options control it (they are carried by the engine so
`.exrc`/`.nexrc` or `:set` configures them, but they are **ignored by the
terminal govi** — like the `mode` option, they only affect GoVi.app):

- `tooltip=off|hover|manual` — the mode (unique prefixes work, e.g. `:set
  tooltip=m`):
  - **off** — no tooltips.
  - **hover** (default) — resting the pointer on a known word for
    `tooltipdelay` milliseconds pops the tip up; it stays while the pointer
    remains on the word. The manual triggers below also work.
  - **manual** — only a purposeful request shows a tip: **Command-click** a
    word, or use the **Show Tooltip for "word"** context-menu item
    (right-click / control-click).
- `tooltipdelay=N` — the hover delay in milliseconds (default 500).
- `tooltipfile=path` — the definitions file (a leading `~/` is expanded).
  Unset by default, so nothing shows until it is configured; the file is
  re-read automatically when it changes on disk.

Example exrc lines:

```
set tooltipfile=~/.govi.tips
set tooltipdelay=300
```

The tip is looked up for the word under the pointer using the editor's
double-click word boundaries, on buffer text in the active pane. Any
keystroke, click, scroll, or moving the pointer off the word dismisses it.

#### Tooltip file format

Line-based and indentation-driven, designed to be easy to write by hand:

```
# GoVi tooltip file. '#' in column 0 is a comment.
#
# An entry is one unindented term line -- one or more words separated by
# whitespace, all sharing the same tooltip -- followed by the tooltip body
# on indented lines.
malloc calloc
    Allocate dynamic memory.
    Returns NULL on failure.

free
    Release memory obtained from malloc()/calloc().
    Example:
        free(p);
```

The body's common indentation is stripped (so the `free(p);` example keeps its
relative indent), blank lines inside a body are preserved, and an indented `#`
line is body text, not a comment. Words match exactly (case-sensitive). A word
defined twice keeps the later entry. The parser is lenient and never fails;
malformed text is simply ignored. See `frontend/tips` for the parser and its
tests.

### Settings

**Cmd-,** opens the Settings window (`macos/Settings.swift`): text padding,
default size, font, colors, cursor, initial directory, where opened files go,
selection mode, tab bar, dimensions in the title bar and the warning on close.
[The guide](../GOVI-THE-MAC-APP.md#settings) lists them with their defaults. They
are kept in `UserDefaults`. Most apply at once to all open windows; the default
size and colors and the initial directory apply to new ones. Padding is a pure
rendering concern in the view layer (it offsets every cell↔pixel conversion);
the engine is unaware of it.

### Mouse and clipboard

In addition to vi keys, the window supports the usual GUI text affordances:

- **Wheel / two-finger scroll** moves the viewport like any windowed app; the
  cursor stays put (and may scroll off-screen) until the next edit or motion.
- **Click** moves the cursor when it lands on buffer text. (In `terminal`
  selection mode, below, a click while inserting does not move the insertion
  point — the mouse is purely a copy tool there.)
- **Click-drag** makes one screen-cell selection that can span anything visible —
  buffer text, the status/command line, the `~` filler, the line-number gutter,
  `:!cmd` output, or the ex (Q) transcript — in reading order, like a terminal.
  **Option-click-drag** selects an axis-aligned rectangle instead.
- **Double-click** selects the word under the pointer; **triple-click** selects
  the line of the file, every row it wraps onto (the row, off buffer text).
  Word boundaries use the engine's vi rules on buffer rows and the displayed
  text elsewhere. **Shift-click** extends the selection from where it began.
- **Cmd-C** (Edit ▸ Copy) copies the selection regardless of origin: buffer text
  when the selection is wholly editable (so line numbers are excluded), otherwise
  exactly what is on screen.
- **Cmd-A** selects the whole buffer when editing (including text scrolled off
  screen); in overlay or ex (Q) mode it selects the visible screen.
- The **Delete/Backspace key** sends `^?`: it erases in insert mode but reports
  `^? isn't a vi command` in command mode (matching nvi). With a selection it
  clears (or, when the selection captures input, deletes) it.

#### Selection mode (`:set mode=…`)

Whether typed or pasted input acts on a selection is set by the `mode` option
(default **contextual**; also in Settings ▸ Selection mode):

- **terminal** — the selection is copy-only; input is always handled as if
  nothing were selected (keystrokes stay vi commands / insert-mode text).
- **gui** — typing (Return included) replaces the selection and enters insert mode; pasting
  replaces it and stays in the mode it was in; Cmd-X cuts it.
- **contextual** — gui while in insert mode, terminal in command mode.

Prefixes and aliases (`t`, `passive`, `active`, `hybrid`, …) are accepted when
setting; display always shows the canonical name (`terminal`, `gui`, `contextual`).

An edit only ever applies when the selection lies wholly on editable buffer text;
a selection touching the status line, gutter, `~` filler, or an overlay/ex
transcript (or an Option-drag rectangle) is copy-only and an edit over it beeps.
Paste with no selection (or a copy-only one) is fed through the engine in the
current mode, so pasting on the `:` line runs as an ex command and pasting in
insert mode inserts literally.

### International text input

Typed text goes through the macOS text-input system (`NSTextInputClient` /
`interpretKeyEvents`), so Option-accented characters and dead keys compose
normally: **Option-o** produces `o`-slash, and **Option-u** then **u** produces
`u`-umlaut (the `¨` shows underlined at the cursor as marked text until the next
key composes it). IMEs work the same way. While text is being composed every key
is offered to the input method first (`interpretComposing`), Return, Tab, Escape
and Control keys included; one it does not use comes back through `doCommand`.
Otherwise Control keys (`^F`, `^D`, `^R`, …) are handled directly, so they stay
vi commands rather than triggering Cocoa's built-in Emacs-style key bindings.

These are GUI-layer features (vi has no selection concept). One screen-cell
selection model drives highlight and copy for every mode, in `frontend/grid`
(`ScreenRangeText`, `ScreenLinearRangeText`, `ApplyScreenSel`, `ScreenToBuffer`,
`SelectionEditRange`) and the bridge (`GoviSetScreenSelection`,
`GoviScreenRangeText`, `GoviSelectionEditRange`, `GoviMode`, …). An edit
derives a buffer caret range from the selection and uses engine primitives in
`engine/gui.go` (`MoveCursorTo`, `RangeText`, `DeleteRange`, `ReplaceSelection*`);
no-selection paste feeds text as a mode-aware `StringEvent`. `grid.Locate` backs
click-to-position. The engine core stays free of any selection or clipboard
concept; `mode` is its only selection-related option (GUI-only, like the
terminal-only `refresh`).

## Tested

The engine→grid path the app relies on is covered in pure Go by
`frontend/grid` (composer unit tests and an end-to-end
`TestEngineThroughGrid` that drives a real engine with keystrokes and checks the
composed screen). `gui/bridge` has tests of its own, for the command gate, the
shared buffers, the close check and bad coordinates. The Swift layer is a thin
renderer over that tested path.
