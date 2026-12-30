# GoVi, the Mac app

GoVi.app is the vi editor as a Mac application. Inside is the same editor as
the terminal `govi`, so the vi and ex commands work as they do there, ex mode
included. Around it is what a terminal cannot give: windows and tabs, a mouse
that selects and scrolls, the system clipboard, spell checking, and your
choice of font and colors. The few commands that need a terminal are
[listed at the end](#what-the-mac-app-does-not-do).

This guide is about the app, not about vi. It describes what GoVi.app does
that the terminal `govi` does not, or does differently. For vi itself there is
[docs/nvi.md](docs/nvi.md), the manual of nvi, the editor govi is modeled on.
[GOVI-ENHANCEMENTS.md](GOVI-ENHANCEMENTS.md) lists what govi adds to nvi
wherever it runs.

The guide has three parts. [The basics](#the-basics) goes from installing the
app to a saved file. [What is particular to the Mac app](#what-is-particular-to-the-mac-app)
gives a few lines to each thing the app adds or changes. Each of those links
to a fuller description under [In detail](#in-detail), at the end.

## The basics

### Getting the app

Download `GoVi-<version>-macos-universal.dmg` from the
[releases page](https://github.com/goexvi-ctrl/govi/releases) and open it. It
runs on Intel and Apple Silicon Macs with macOS 13 or later. The disk image
holds two things to install:

*  GoVi.app. Drag it onto the Applications shortcut beside it.
*  `govi`, the terminal editor, which is also how you open files in the app
   from a shell. Drag it onto the `usr-local-bin` shortcut, or copy it to any
   directory in your `PATH`:

       cp "/Volumes/GoVi "*/govi /usr/local/bin/

The release is signed and notarized, so macOS opens it without complaint.

Then start GoVi.app once from the Finder, with a double-click in Applications.
That first start is how macOS learns that the app exists. Until then
`govi -g` and `:gui`, described below, have nothing to open.

To build it yourself you need Go and the Swift compiler, which comes with
Xcode or the Command Line Tools. In a checkout of the source:

    make            # builds govi and gui/build/GoVi.app
    make install    # copies both to ~/bin

### The first window

Started on its own, GoVi opens one window on an empty buffer named Untitled.
It is a scratch buffer that belongs to no file yet; see
[Untitled buffers](#untitled-buffers). A new window has 24 lines of 80
columns and the status line below them, unless you change that in
[Settings](#settings).

### Opening a file

There are four ways:

*  File ▸ Open… (Cmd-O). You can choose several files at once.
*  From the Finder, drag a file onto GoVi's icon in the Dock, or right-click
   it and choose Open With ▸ GoVi. GoVi offers itself for every kind of file
   and makes itself the default for none.
*  From a shell, `govi -g notes.txt`.
*  From inside the editor, as in vi: `:e notes.txt`.

The first three give each file a window of its own, or a tab of the front
window if you choose that under Settings ▸ Open files in. A file that is
already open is not opened a second time; its tab comes to the front. `:e`
replaces the file in the tab you are in, as it replaces the file on a
terminal's screen.

### The window

The title bar has the name of the file. At its right end is a small label
such as `Command · hybrid`. The first word is the vi mode you are in: Command,
Insert, Append, Change or Replace, or Ex. The second is the
[selection mode](#selections-and-the-mode-option): `term`, `gui`, or `hybrid`
for the default, contextual.

Below the title bar is the file, laid out as in a terminal. Lines that hold
only a `~` are past the end of it, and the last line of the window is where
messages appear and where you type `:` commands. Error messages are in inverse
video, as in a terminal, unless you `:set noinverseerrors`. A red underline
marks a word the spell checker does not know.

The cursor is a blue box. It is a hollow outline while the window is not the
one you are typing in.

### Saving and closing

`:w` saves, and so does File ▸ Save (Cmd-S). File ▸ Save As… (Shift-Cmd-S)
asks for a name and a folder, writes the text there, and the tab is that file
from then on.

There are two ways to close. `:q` is vi's, and it refuses if there are unsaved
changes; `:wq` or `ZZ` saves first, and `:q!` throws the changes away. Cmd-W,
or the red button, is the Mac's. It closes an unchanged file at once, and for
one with unsaved changes it asks: Save, Don't Save or Cancel.

When the last window closes, GoVi quits. Cmd-Q quits at any time, after asking
about each file with unsaved changes in turn.

### The mouse and the clipboard

Click in the text to put the cursor there. Drag to select, double-click for a
word, triple-click for a line. The wheel, or two fingers on a trackpad,
scrolls. Cmd-C copies the selection and Cmd-V pastes.

Before you paste text into a file, be in insert mode (`i`). In command mode
vi takes pasted text as commands.

More under [The mouse](#the-mouse) and
[Copy, cut and paste](#copy-cut-and-paste).

## What is particular to the Mac app

**[Windows and tabs](#windows-and-tabs):**
Each tab is an editing session of its own, as if it were a separate terminal.
Cmd-N is a new window and Cmd-T a new tab, and tabs drag between windows. The
tabs of a window share vi's yank and delete buffers, so `yy` in one tab and
`p` in another works.

**[Untitled buffers](#untitled-buffers):**
A new window or tab starts on a scratch buffer that belongs to no file. Give
it a name, with Save As or `:w name`, or it is thrown away when it closes.

**[The mouse](#the-mouse):**
Click to move the cursor, drag to select, Option-drag for a rectangle,
Shift-click to extend. The wheel scrolls the text under the pointer and leaves
the cursor where it was.

**[Selections and the `mode` option](#selections-and-the-mode-option):**
Whether typing replaces what is selected, as in other Mac apps, or leaves it
alone, as in a terminal, is set by the `mode` option. By default it replaces
while you are inserting text and not while you are in command mode.

**[Copy, cut and paste](#copy-cut-and-paste):**
Cmd-C, Cmd-X and Cmd-V work with the Mac's clipboard. Anything on the screen
can be copied, messages and command output included. A paste with nothing
selected goes in as if typed, so in command mode it runs as commands.

**[The keyboard](#the-keyboard):**
Control keys are vi commands, not the Emacs-style motions of other Mac text
fields. Option-key accents, dead keys and the input methods for Chinese,
Japanese, Korean and other languages work as they do elsewhere on the Mac.

**[Split screens](#split-screens):**
The screens that `:Edit`, `:vsplit` and their relatives make each get a scroll
bar. Click in one to make it the active screen, and drag the divider between
two to resize them.

**[Spell checking](#spell-checking):**
Misspelled words are underlined in red. Right-click one for corrections, or to
teach the Mac the word.

**[Word tooltips](#word-tooltips):**
Rest the pointer on a word and GoVi shows a note about it, from a file of
notes that you write.

**[Fonts, colors and the cursor](#fonts-colors-and-the-cursor):**
Any fixed-width font on your Mac, at any size; Cmd-= and Cmd-- step the size.
Text and background follow the Mac's light or dark appearance until you set
them, in Settings or with `:set background` and `:set foreground`.

**[Settings](#settings):**
One window, Cmd-, holds the font, the colors, the size of a new window, where
opened files go, and a few preferences. All of it is remembered.

**[`govi -g`: opening files from the shell](#opening-files-from-the-shell):**
`govi -g file` opens the file in the app and returns to the prompt. `govi -G
file` waits until you close the tab, which makes the app usable as `$EDITOR`.

**[`:gui`: moving a terminal session into the app](#moving-a-terminal-session-into-the-app):**
In the terminal editor, `:gui` hands the whole session to GoVi.app, unsaved
changes, undo history and all, and the terminal `govi` exits.

**[Shell commands](#shell-commands):**
The output of `:!cmd` is shown inside the window. `:shell` opens a Terminal
window. Commands run in the tab's working directory, with the environment of
an app and not that of your shell.

**[Long commands and `^C`](#long-commands-and-c):**
`^C` stops a command that is taking too long, as in the terminal, and what you
type while one runs is kept for when it ends.

**[Ex mode](#ex-mode):**
`Q` turns the window into a transcript of ex commands and their output, which
you can select and copy.

**[Startup files](#startup-files):**
Each new tab reads `.exrc` as the terminal editor does. `EXINIT` usually does
not reach the app.

**[Recovery files](#recovery-files):**
The app keeps recovery files in the same place as the terminal `govi`, so
either can recover what the other was editing.

**[Menus and shortcuts](#menus-and-shortcuts):**
A table of every menu command and its key.

**[What the Mac app does not do](#what-the-mac-app-does-not-do):**
`^Z` cannot suspend it, an interactive program cannot run under `:!`, and the
windows that were open are not put back at the next start.

---

## In detail

### Windows and tabs

| To | Do |
|---|---|
| Open a new window | File ▸ New (Cmd-N) |
| Open a new tab in this window | File ▸ New Tab (Cmd-T), or the + at the end of the tab bar |
| Open files | File ▸ Open… (Cmd-O) |
| Close the tab, and the window with its last tab | Cmd-W, or `:q` in the last of its screens |
| Quit | Cmd-Q, or close the last window |

A tab is a whole editor. It has its own options, argument list, split screens,
undo history, maps and working directory, and `:set` in one tab changes
nothing in another. Think of each tab as a separate terminal running `govi`.
[The startup files](#startup-files) are read again for each new tab.

The one thing tabs share is vi's buffers, the places where `y` and `d` put
text and `p` takes it from. All the tabs of a window use one set: the unnamed
buffer, the numbered ones and `"a` to `"z`. So you can yank in one tab and
put in the next, as you can between split screens. The buffers stay with the
window:

*  A tab dragged into another window uses that window's buffers from then on,
   and does not bring its old ones.
*  A tab dragged out into a window of its own takes a copy of them.
*  A new window starts with its buffers empty.

The tabs are the Mac's own, so the usual gestures work. Drag a tab along the
bar to reorder it, onto another window to move it there, or off the bar to
make a window of it. macOS adds its tab commands to the View and Window menus:
Show Tab Bar, Show All Tabs, Move Tab to New Window and Merge All Windows.
The macOS setting "Prefer tabs when opening documents" (System Settings ▸
Desktop & Dock) applies too; set to Always, it turns each new window into a
tab.

A window with a single tab hides the tab bar. Settings ▸ Always show tab bar
keeps it up, + button included.

Where opened files go is your choice. Under Settings ▸ Open files in, "New
window" gives every file opened from the Finder, from Open… or by `govi -g` a
window of its own, and "Tab of front window" adds them to the window you were
last working in.

The tab is labeled with the name of the file you are editing in it, and the
label follows you. Go to another file with `:e other.txt` or `:n`, rename the
buffer with `:f name` or Save As, or click in another
[split screen](#split-screens), and the tab takes that file's name. `:w name`
writes a copy and leaves you in the file you were in, so the label stays.

GoVi also knows which files each tab has open, in any of its split screens
and in those put away with `:bg`. Opening one of them again, from the Finder
or with `govi -g`, brings its tab forward and does not open a second one. If
the file is in a split screen other than the active one, that screen becomes
the active one. If it is only in a background screen the tab comes forward
and no more; `:fg` shows the file. A file can still get into two tabs, when
you `:e` it in a second one. The second is then read-only while the first
holds the file's lock, as it would be in two terminals.

A new window's size is set in Settings as rows and columns. Resize a window
and the text is laid out again to fit, as in a terminal window. With Settings ▸
Show rows×columns in title bar, the title bar shows the current size, such as
`24x80`, with the name.

### Untitled buffers

File ▸ New, File ▸ New Tab, the + button of the tab bar and starting GoVi with
no file all give you a buffer called Untitled. It is vi's temporary file:
there is a scratch file behind it in the system's temporary folder, and that
file is deleted when the tab closes.

To keep what you type there, use File ▸ Save As… (Shift-Cmd-S). It asks for a
name, writes the file, and the tab is that file from then on. `:w name` does
the same from the `:` line.

Plain `:w` and Cmd-S are of no use in an Untitled buffer. They write to the
scratch file, which is thrown away regardless. So vi's commands for leaving,
`:q`, `:wq`, `:x` and `ZZ`, refuse while the buffer holds any text:

    File is a temporary; exit will discard modifications

`:q!` discards the text and closes the tab. Cmd-W asks instead, with Save
As…, Discard and Cancel. An Untitled buffer you have not typed in closes
without a question.

An Untitled tab works in your home directory, or in the directory named under
Settings ▸ Initial directory. That is where `:e name`, `:w name` and `:!ls`
look. The one that `govi -g` opens when given no file works in the directory
of your shell instead.

### The mouse

| Action | Effect |
|---|---|
| Click | Put the cursor there. In a split screen, also make that screen the active one. |
| Drag | Select, in reading order |
| Double-click | Select a word; keep the button down and drag to add whole words |
| Triple-click | Select a line of the file; drag to add whole lines |
| Option-drag | Select a rectangle |
| Shift-click | Move the end of the selection to the click |
| Command-click | Show the [tooltip](#word-tooltips) for the word, if it has one. With `tooltip=off`, an ordinary click. |
| Right-click, or Control-click | Select the word and show the menu |
| Wheel, or two-finger scroll | Scroll the screen under the pointer |

A click moves the cursor only when it lands on text of the file. A click on
the status line, on a `~` line or on the output of a command leaves the cursor
where it is.

Scrolling moves the view and not the cursor, which can go out of sight. vi
commands still start from the cursor, so click where you want to be before you
go on. Each screen also has a scroll bar on its right edge, when the file is
longer than the screen. It appears while you scroll and fades afterwards, and
you can drag it. If macOS is set to show scroll bars always, it stays.

You can select anything you can see: text of the file, line numbers, the
status line, the output of `:!ls` or `:set all`, the transcript of
[ex mode](#ex-mode). A selection made by dragging runs in reading order from
where you pressed to where you let go. One made with Option held is a
rectangle of the screen, for copying a column out of a table.

Shift-click changes a selection without starting over. The point where you
first pressed stays fixed and the other end goes to the click, so you can
click before the selection as well as after it. With nothing selected,
Shift-click selects from the cursor to the click. A selection begun with a
double-click grows by whole words, and one begun with a triple-click by whole
lines. These are lines of the file: a long line that wraps over several rows
of the screen is selected whole. Where there is no file under the pointer, on
the status line or in the output of a command, a triple-click selects the row
of the screen.

A selection of text of the file belongs to the text. Scroll, and the highlight
moves with it. A rectangle, or a selection that takes in anything else, stays
where it is on the screen.

A selection is something to copy, or to type over. It is not the visual mode
of vim, and vi commands do not act on it: select a word, press `d`, and the
selection is dropped and `d` begins a delete command at the cursor as usual.
Escape drops a selection, as does any Control key, Tab or arrow key.

The menu that a right-click brings up has, from the top: corrections for a
misspelled word, with Ignore Spelling and Learn Spelling; Show Tooltip, if the
word has a note; Look Up, which opens the Mac's dictionary on the word; and
Cut, Copy and Paste.

### Selections and the `mode` option

In most Mac apps, typing while text is selected replaces the selection. In a
terminal, a selection is only something to copy, and the keys go on meaning
what they meant. A vi user wants the second in command mode, where every key
is a command, and may well want the first while typing text. The `mode`
option chooses:

| Setting | Behavior |
|---|---|
| `:set mode=terminal` | A selection is only for copying. Keys are vi commands, as in a terminal. |
| `:set mode=gui` | Typing or pasting replaces the selection, as in other Mac apps. |
| `:set mode=contextual` | The default: `gui` while you are in insert mode, `terminal` in command mode. |

The title bar shows which is in force, as `term`, `gui` or `hybrid`. The
option also accepts `hybrid`, `passive` and `active` for contextual, terminal
and gui, and any of the names cut short.

Where the table says a selection is replaced, these act on it:

*  A typed character replaces it. Return replaces it with a line break.
*  Backspace or Delete removes it.
*  Cmd-X cuts it, and Cmd-V replaces it with the clipboard.

Typing over a selection leaves you in insert mode, the replacement begun, and
you carry on typing; Escape ends it, and the whole replacement is one change
to `u`, together with what you had typed before it if you were in insert mode
already. That matters with `mode=gui`, where it happens in command mode too. A
paste over a selection leaves you in the mode you were in.

Everywhere else the selection is dropped, and the key does what it would have
done with nothing selected. Backspace and Delete are the exception: they
remove the highlight and do nothing more. Cmd-X beeps.

Only text of the file can be replaced. A selection that takes in the status
line, a `~` line, or the output of a command is for copying whatever the mode,
and so is a rectangle. Typing over one of these beeps, in the cases where
typing would otherwise have replaced it.

`mode=terminal` changes one more thing. While you are in insert mode, a click
does not move the cursor or change the active screen. The mouse is then purely
a way to copy: select something elsewhere, copy it, paste, and the text lands
where you were typing.

Settings ▸ Selection mode is the setting for new tabs. `set mode=...` in
`.exrc` overrides it, since the startup files are read afterwards. A change of
the Selection mode in Settings is applied to the tabs that are open as well,
over a `:set mode` typed in a tab or read from `.exrc`. The other settings
leave the mode of open tabs alone.

The terminal `govi` accepts the option and does nothing with it.

### Copy, cut and paste

Cmd-C, Cmd-X, Cmd-V and Cmd-A are in the Edit menu, and Cut, Copy and Paste
are also in the menu of a right-click.

What Copy puts on the clipboard depends on what is selected:

*  If the selection is all text of the file, the text as it is in the file. A
   long line that wraps on the screen is copied as one line, and the line
   numbers of `:set number` are left out.
*  Lines of the file selected by triple-click are copied with the newline
   that ends them, so pasting them elsewhere gives whole lines. The last line
   of the file has no line after it and is copied without one.
*  Any other selection, and any rectangle, is copied as it looks on the
   screen.

Cut works where [the `mode` option](#selections-and-the-mode-option) lets
typing replace the selection. Elsewhere it beeps; use Copy, or vi's `d`. Cut
removes what Copy would have copied, so lines selected by triple-click go
whole. Typing over the same lines replaces their text and Backspace removes
it, and both leave the newline that ends the last of them.

Paste follows the same rule as typing. Where the selection would be replaced
by typing, a paste replaces it. Everywhere else, with or without a selection,
the pasted text goes in as if you had typed it:

*  In insert mode it is inserted exactly as it was copied. `autoindent`,
   `wrapmargin`, abbreviations and maps leave it alone, and control characters
   in it are inserted, not obeyed. There is no "paste mode" to set.
*  On the `:` line it is typed into the command, which is a handy way to run a
   command you copied.
*  In command mode it is taken as commands. A paragraph of English is a
   destructive string of vi commands, so be in insert mode before you paste
   text.

Select All (Cmd-A) selects the whole file, the part that is off screen
included. While the output of a command is showing, or in ex mode, it selects
what is on the screen.

The Mac's clipboard and vi's buffers are separate things. `yy` and `p` do not
touch the clipboard, and Cmd-C does not fill a vi buffer.

### The keyboard

Every Control key goes to vi. `^F` and `^B` page, `^D` and `^U` scroll, `^W`
changes screens, `^V` quotes the next character. `^^`, back to the previous
file, is Control-6, with or without Shift. Mac text fields ordinarily take some
of these as Emacs-style cursor motions; GoVi does not.

The Command key belongs to the menus, and the keys with it are listed under
[Menus and shortcuts](#menus-and-shortcuts). The arrow keys, Page Up, Page
Down, Home and End do what they do in the terminal editor: in command mode Home
is `^`, the first nonblank character of the line, and End is `$`. (On a laptop,
Home and End are fn with the Left and Right arrows.) Enter on a numeric keypad
is the same as Return.

Backspace is vi's erase key, `^?`. It erases in insert mode and on the `:`
line. In command mode it is not a command, and vi says so; use `x` or `X`.

The Option key types what it types elsewhere on the Mac. Option-o gives `ø`.
Option-u followed by `u` gives `ü`, and after the first of the two keys the
pending accent is shown underlined at the cursor until the second completes
it. The input methods for Chinese, Japanese, Korean and other languages work
the same way: the text being composed is underlined at the cursor, the list of
candidates opens next to it, and the finished text goes into the file. While
text is being composed, Return, Tab, Escape, the arrows and the Control keys
belong to the input method; one that it has no use for goes to vi. In command
mode the composed character is a vi command like any other key, so compose text
in insert mode.

An error blinks the window in inverted colors for a moment. That is vi's
`flash` option, which is on unless you turn it off; with `:set noflash` an
error beeps instead.

### Split screens

vi's split screens (`:Edit`, `:Next`, `:vsplit` and the rest) all live inside
the one tab, as they do in a terminal. The app draws a thin frame
around each, and a line where a terminal shows a column of `|` between
side-by-side screens. With the frames to separate them, the status lines are
plain text where a terminal has them in inverse video. The screens you are not
in are dimmed a little.

*  Click in a screen to make it the active one. `^W` still works.
*  The wheel scrolls the screen under the pointer, active or not.
*  Each screen has its own scroll bar.
*  Drag the divider between two screens to resize them. Between stacked
   screens the divider is the upper one's status line; between side-by-side
   screens it is the line that separates them. The pointer changes to a resize
   arrow over either.

`:resize` and `:vresize` still set sizes by number. A side-by-side screen
cannot be made narrower than 20 columns, by either means.

Some things work only in the active screen: the red underlines of the spell
checker, tooltips, and the spelling and tooltip entries of the right-click
menu. A right-click does not change the active screen, so click in a screen
first.

Cmd-W closes the whole tab and every screen in it, where `:q` closes one
screen. It asks first about each file in the tab that has unsaved changes,
one at a time: the file in the active screen, then those in the other
screens, then those put away with `:bg`. A screen that is asked about becomes
the active one, so you see the file in question. A background screen stays
where it is, and the question says that the file is in one. Two screens on
one file are asked about once. Cancel stops there and leaves the tab open,
with whatever you had already saved along the way saved. Cmd-Q goes through
every tab the same way.

### Spell checking

GoVi checks the lines on the screen and underlines in red each word the Mac's
spell checker does not know. It is the checker other Mac apps use, with the
same languages and the same learned words.

Right-click an underlined word, and the menu begins with the suggested
corrections. Choose one and it replaces the word, in command mode as well as
insert mode and whatever the `mode` option says. Below them:

*  Ignore Spelling stops marking the word in this tab, until the tab closes.
*  Learn Spelling adds the word to the Mac's dictionary, for every app.

Edit ▸ Spelling ▸ Check Spelling While Typing turns checking on and off, for
all windows. It is on to begin with, and the choice is remembered.

The checker does not know prose from code, so a source file shows a good many
red underlines. Nothing is underlined in [ex mode](#ex-mode).

### Word tooltips

GoVi can show a short note when the pointer rests on a word. You write the
notes, in a plain text file. It suits the things a newcomer to a project keeps
having to look up: what an abbreviation stands for, what a config key does,
what a function returns.

The file looks like this:

    # ~/.govi.tips
    malloc calloc
        Allocate dynamic memory.
        Returns NULL on failure.

    free
        Release memory obtained from malloc() or calloc().

A line that starts in the first column names one or more words, which share
the note. The indented lines below it are the note. `#` in the first column
starts a comment. Blank lines inside a note are kept, and the indentation the
note's lines share is removed, so an indented example keeps its shape. Words
match exactly, upper and lower case included, and a word is what a
double-click would select.

Point GoVi at the file, in `.exrc` or on the `:` line:

    set tooltipfile=~/.govi.tips

Nothing shows until `tooltipfile` is set. The file is read again whenever it
changes, so you can add to it while you work.

| Option | Default | Meaning |
|---|---|---|
| `tooltipfile` | (none) | The file of notes |
| `tooltip` | `hover` | `hover`: show when the pointer rests on a word. `manual`: show only when asked. `off`: never. |
| `tooltipdelay` | `500` | How long the pointer must rest, in milliseconds |

To ask for a tooltip, Command-click the word, or right-click it and choose
Show Tooltip. That works in `hover` mode too. A Command-click neither moves
the cursor nor selects, unless `tooltip` is `off`, when it is an ordinary
click. A tooltip stays while the pointer is on the word, and
any key, click or scroll removes it.

The terminal `govi` accepts these options and does nothing with them.

### Fonts, colors and the cursor

The font is chosen in Settings: the Change… button beside Font opens a panel
that lists every fixed-width font family installed on the Mac, and System
Monospaced, the Mac's own. The panel has the size, from 8 to 72 points, a
sample of the font, and two spacing controls that set the width of a
character cell and the height of a line, from a quarter of the font's own to
three times it. The sample shows your choices; the windows change when you
click OK. The font starts as System Monospaced at 14 points.

View ▸ Increase Font Size (Cmd-=) and Decrease Font Size (Cmd--) change the
size a point at a time. The font and its size are the same in every window,
and they are remembered. When the font changes, each window changes size to
keep the rows and columns it had.

Text and background start as the Mac's own text colors, dark on light or
light on dark with the system appearance. There are two ways to choose your
own.

Settings has a default foreground and a default background. They are used by
tabs opened afterwards, not by the tabs already open.

Two options set the colors of the tab you are in, from the `:` line or from
`.exrc`:

    :set background=wheat foreground=#001122

They can be shortened to `bg` and `fg`. An empty value (`:set background=`)
returns to the system's color. Being options, they are read from `.exrc`
after the Settings defaults are applied, and so override them. The terminal
`govi` accepts both and ignores them, so one `.exrc` serves both.

A color, in Settings or in `:set`, is `#RGB`, `#RRGGBB` or a name. The names
are the X11 ones, nearly six hundred, from `antiquewhite` to `yellowgreen`,
with numbered shades such as `wheat3`. Case does not matter. Settings lists
them all, spelled with spaces (Antique White), and takes either spelling.
Settings refuses a color it does not know, with a beep. `:set` takes any
value, and one it does not know gives the system's color.

The cursor is a box or a thin vertical bar, in blue or a color you name; both
are in Settings and apply to every window. The box becomes an outline when
the window is not the active one.

### Settings

GoVi ▸ Settings… (Cmd-,) opens the one Settings window. A change takes effect
as you make it, except in the Font panel, where nothing changes until you
click OK. All of it is remembered.

| Setting | Effect | Starts as |
|---|---|---|
| Text padding (pixels) | The margin between the edge of the window and the text, in all windows. 0 to 64. Windows change size to keep their rows and columns. | 3 |
| Default rows | Lines of text in a new window, not counting the status line. 8 to 200. | 24 |
| Default columns | Columns in a new window. 20 to 512. | 80 |
| Font | The font, its size and its spacing, in all windows. See [Fonts, colors and the cursor](#fonts-colors-and-the-cursor). | System Monospaced 14 |
| Default foreground (new tabs) | The text color of tabs opened from now on. Empty for the system's. | the system's |
| Default background (new tabs) | The same for the background | the system's |
| Cursor color | In all windows. Empty for blue. | blue |
| Initial directory (new windows) | The working directory of a new Untitled window or tab. Empty for your home directory. | home |
| Open files in | "New window", or "Tab of front window". See [Windows and tabs](#windows-and-tabs). | New window |
| Selection mode | The `mode` option of new tabs, and of the open ones. See [Selections and the `mode` option](#selections-and-the-mode-option). | Contextual |
| Cursor | Box, or Vertical bar | Box |
| Always show tab bar | Show the tab bar in a window with one tab | off |
| Show rows×columns in title bar (not tabs) | Show the size of the text, as `24x80`, with the name in the title bar | off |
| Warn before closing unsaved files | Ask before Cmd-W, the red button or Cmd-Q closes a file with unsaved changes | on |

Each color has a field to type in, a list of the names to choose from, and a
patch that shows the color. The initial directory has a Choose… button. A
color or directory that GoVi cannot use is refused with a beep, and the field
goes back to what it was.

With "Warn before closing unsaved files" on, GoVi also asks about a file
whose last write failed. With it off, Cmd-W and Cmd-Q close without asking and
unsaved changes are lost, Untitled buffers included. `:q` is not affected by
the setting. It refuses to leave unsaved changes either way.

Whether spelling is checked is not in this window. It is under Edit ▸
Spelling.

### Opening files from the shell

    govi -g notes.txt todo.txt

opens the files in GoVi.app and returns to the prompt at once. Things to know:

*  A file that does not exist is created, empty, before the app opens it.
*  With no file, `govi -g` opens an [Untitled buffer](#untitled-buffers).
*  The tab works in the directory you ran `govi` in, so `:e`, `:r` and `:!`
   see the same relative paths as your shell did. A `.exrc` in that directory
   is read, if your `exrc` option allows it.
*  `-n` is passed on: `govi -g -n file` opens the tab without reading startup
   files. The other flags are not. `-c`, `-R` and `-t`, and `+10` before a
   file name, have no effect together with `-g`.
*  You must be the user who is logged in at the Mac's screen. From an `su` or
   `ssh` session as someone else, `govi -g` says so and stops.

`-G` is the same, but `govi` does not return until no tab has those files open
any more. It needs at least one file. This is what lets a program
that starts an editor and waits for it use the app:

    export EDITOR='govi -G'

`git commit` then opens its message in a GoVi.app tab and continues when you
close the tab. Saving is not enough, but going on to another file in the tab,
with `:e` or Save As, is. If several files were named, it waits for all of
them. Other tabs and windows do not matter, and the app need not quit.

Both flags reach the app through macOS, which learns about GoVi.app the first
time it is started from the Finder. Do that once after installing it.

### Moving a terminal session into the app

You are in the terminal `govi`, some way into an edit, and you want the app
instead: for the mouse, for spell checking, for the system clipboard. Type

    :gui

The terminal editor exits and GoVi.app carries on with the same session. This
is a move, not a save and reopen. Nothing is written to your files, and
unsaved changes arrive still unsaved.

What comes along:

*  every file you have open, including those in split screens and in screens
   put away with `:bg`, one tab each
*  unsaved text, and the fact that it is unsaved
*  the cursor, and the part of the file that was on screen
*  the undo history, so `u` in the app undoes what you did in the terminal
*  marks, the last search and the last substitution
*  the `:` and search histories
*  options you changed with `:set`
*  the argument list, so `:n` still goes to the next file
*  the yank and delete buffers, if the session gets a window of its own. Tabs
   added to a window that was already open use that window's buffers instead.

Maps, abbreviations and the tag stack stay behind. The app reads your `.exrc`,
so it has your maps and abbreviations from there. Options that describe the
terminal stay behind too: `lines`, `columns`, `scroll`, `term` and `window`.

The app takes over the lock on each file. If another program changed a file
while you were editing it in the terminal, `:w` in the app refuses to write
over it, as it would have in the terminal.

You can say where the session should go:

| Command | The session's files become |
|---|---|
| `:gui front` | tabs of the front window (a new window if none is open) |
| `:gui new` | a new window |
| `:gui pick` | a new window, and then a list of the other windows lets you move it into one of them |
| `:gui` | `front` or `new`, whichever Settings ▸ Open files in says |

The words can be cut short (`:gui n`). The list that `:gui pick` shows is a
small window titled Move Session to Window. Selecting a window in it brings
that window to the front so that you can see which it is; the arrow keys,
Cmd-` and a click on a window select too. Use This Window, Return, or a
double-click in the list moves the session into the window selected. Keep
New Window, or Escape, leaves it where it is. The list does not appear when
no other window is open.

If the app already has one of the files open, it does not replace that tab,
which may hold changes of its own. It brings that tab to the front. If the
terminal had unsaved changes to the file, they open in a second tab marked
"(from terminal)", so you can compare the two. That second tab is read-only
while the first has the file locked; `:w!` writes it anyway.

Like `govi -g`, `:gui` needs the app to have been started once from the
Finder, and it needs you to be the user logged in at the Mac's screen. If it
cannot hand the session over, it says why and the session continues in the
terminal.

The session travels in a file that only you can read, in a folder that
belongs to the app. The app deletes the file as soon as it has loaded it.

### Shell commands

In a terminal, `:!cmd` steps aside: the editor's screen gives way to the
terminal's, the command runs there, and you press a key to come back. The app
has no terminal to step aside to. The output of the command is collected and
shown in the window, over the bottom of the text, the way the output of `:set
all` is. This is govi's `bangcapture` option, which the app turns on and will
not let you turn off.

The cost is that the command cannot read the keyboard. `:!ls`, `:!make` and
filters such as `:%!sort` are fine. `:!less file` and `:!git add -p` are not.
For those there is `:shell`, which opens a window of the Terminal app with
your shell, already in the tab's working directory.

Every tab has a working directory of its own, and `:cd` changes it for that
tab alone. `:!` commands run there, and it is where relative file names are
looked up. Where it starts depends on how the tab was opened:

*  by `govi -g`, with or without a file: the directory of the shell you typed
   it in
*  by `:gui`: the working directory of the terminal session, a `:cd` made
   there included
*  any other Untitled tab: your home directory, or Settings ▸ Initial
   directory
*  a file opened from the Finder or with Open…: the working directory of the
   tab you were in before, or `/` when the app has only just started. It is
   not the directory of the file.

`:!pwd` shows it.

The environment is another difference from the terminal. GoVi.app is started
by macOS, not by your shell, so it does not have the variables your shell's
startup files set. `PATH` is the short one every app gets, and a program in
`/opt/homebrew/bin` or `~/bin` may not be found by `:!`. Give the full path,
or set `PATH` in a file your shell reads even for a single command; for zsh
that is `~/.zshenv`. govi makes one allowance of its own: it looks for
`gopls` in `~/go/bin`, `$GOPATH/bin` and `$GOBIN` as well as in `PATH`, and
for the `go` command that gopls needs in the usual places it is installed, so
the [Go code navigation](GOVI-ENHANCEMENTS.md#go-code-navigation) commands
work in the app.

### Long commands and `^C`

A search through a large file, a `:g` or `:s` over many lines, or a `:!`
command that takes its time keeps the editor busy. While one runs, GoVi
attends to the keyboard and nothing else:

*  `^C` in that window stops the command, as in the terminal.
*  Other keys you type are held and take effect, in order, when the command
   ends.
*  The mouse, the menus and GoVi's other windows do not respond until then.

The text is not redrawn until the command ends. If the editor has something to
say meanwhile, such as "Looking for recovery files; ^C to stop" when a file is
opened, or "Waiting for gopls..." during a slow lookup, it shows in the title
bar, with the name.

### Ex mode

`Q` leaves vi's screen for ex, the line editor underneath it. In a terminal
ex writes on the terminal as on a roll of paper. In the app the window becomes
that roll: a transcript of your commands and their output. It shows the end of
the roll. What has gone off the top cannot be scrolled back, so copy what you
want while you can see it: select any of it, or Cmd-A for all that is on the
screen. The title bar says `Ex`.

`:visual`, or `:vi`, returns to the vi screen. Split screens, scroll bars and
spelling marks are for the vi screen and are absent here.

### Startup files

Each new tab reads the startup files that the terminal editor reads, in the
same order: `/etc/vi.exrc`, then `~/.nexrc` or, if there is none, `~/.exrc`,
then a `.nexrc` or `.exrc` in the tab's working directory if the `exrc` option
has been set. The Settings defaults for the colors and the selection mode are
applied first, so a `set` line in a startup file overrides them.

A file is read when a tab opens. Edit your `.exrc` and the tabs opened
afterwards have the change; the open ones do not.

If a line in a startup file is wrong, the rest of that file is not run, and the
new tab shows the error with the file's name and the line number. Press a key
to go on to your text. The message comes up in every new tab until the line is
corrected. Anything a startup file prints, such as the output of a `!` command,
is shown the same way.

`EXINIT` and `NEXINIT` are honored if the app has them in its environment. It
usually does not, because they are set in a shell's startup files and the app
is not started by your shell. If you have relied on `EXINIT`, move the
commands into `~/.exrc` (without `EXINIT`, both editors read it).

Lines for the app's own options can go in the same file. The terminal editor
accepts `background`, `foreground`, `mode` and the tooltip options and does
nothing with them, so one `.exrc` serves both.

### Recovery files

As in the terminal, govi keeps a recovery file for every file with unsaved
changes, so that a crash or a power cut does not take your work. The app
brings it up to date two seconds after you stop typing.

The recovery files are in the same directory the terminal editor uses, the
one the `recdir` option names (`/var/tmp/vi.recover` unless you change it). So
it does not matter which of the two you were in. When you open a file that has
a recovery file, in the app or in the terminal, the last line says so:

    notes.txt: recovery file exists; use :recover % to restore it

In the app the name is the full path, unless you opened the file with `:e`.
`:recover %` brings the text back, still unsaved. `govi -r` in a shell lists
the files that can be recovered.

The look for recovery files happens as a file is opened. In a recovery
directory with a great many files it can take a moment; the title bar says
"Looking for recovery files; ^C to stop", and `^C` skips it. The `-N` flag,
which skips the look in the terminal, does not apply to the app.

"Recovery files" and the sections around it in
[GOVI-ENHANCEMENTS.md](GOVI-ENHANCEMENTS.md#recovery-files) describe the rest
of what govi does to keep your text, all of which the app does too.

### Menus and shortcuts

| Menu | Command | Key | What it does |
|---|---|---|---|
| GoVi | About GoVi | | Shows the version of the app |
| | Settings… | Cmd-, | Open [Settings](#settings) |
| | Quit GoVi | Cmd-Q | Quit, asking about unsaved changes |
| File | New | Cmd-N | A new window on an Untitled buffer |
| | New Tab | Cmd-T | A new tab in this window, on an Untitled buffer |
| | Open… | Cmd-O | Choose one or more files to open |
| | Save | Cmd-S | Write the file, as `:w` does |
| | Save As… | Shift-Cmd-S | Ask for a name and write the text there |
| | Close Window | Cmd-W | Close the tab; the window too if it was the last tab |
| Edit | Cut | Cmd-X | Cut the selection, where the `mode` option allows |
| | Copy | Cmd-C | Copy the selection |
| | Paste | Cmd-V | Paste, replacing the selection or as if typed |
| | Select All | Cmd-A | Select the whole file |
| | Spelling ▸ Check Spelling While Typing | | Turn the red underlines on or off |
| View | Increase Font Size | Cmd-= | One point larger, in all windows |
| | Decrease Font Size | Cmd-- | One point smaller |
| Window | Minimize | Cmd-M | Put the window in the Dock |
| | Zoom | | Make the window as large as it usefully can be |

macOS adds its own commands for tabs and for the list of open windows.

Save is `:w`, and refuses what `:w` refuses: a buffer that has the `readonly`
option set, a file changed on disk since you read it, and after `:f name` a
file of that name that already exists. A dialog gives vi's reason, where `:w`
would have put it on the last line. To write regardless, type `:w!`. Save As…
makes none of these checks. Its panel asks before it replaces a file, and
that is the only question.

### What the Mac app does not do

*  `^Z`, `:stop` and `:suspend`. There is no shell underneath to return to,
   and vi says "Suspend not supported".
*  Interactive programs under `:!`, and `:set nobangcapture`. See
   [Shell commands](#shell-commands).
*  Mac editing keys that vi has commands of its own for. There is no Undo in
   the Edit menu and no Find: undo is `u`, and searching is `/`.
*  Hide GoVi (Cmd-H), the Services menu and a Help menu.
*  Putting back the windows and tabs that were open when it last quit.
*  Opening a file dropped on an editor window. Drop it on the Dock icon.
*  A font size or a font for one window. They are the same in all.
*  Changing the colors of open tabs from Settings. Use `:set background` and
   `:set foreground` in the tab.
*  Flags with `govi -g`, other than `-n`.

Not tested: what rests on macOS and not on GoVi's own code. That is Open
With in the Finder and dropping files on the Dock icon; whether the red button
of a window with several tabs closes one tab or all of them; where macOS puts its
tab commands in the menus, and its "Prefer tabs" setting; the scroll bar that
stays when macOS shows scroll bars always; the `PATH` an app is given; and
whether macOS asks for permission the first time `:shell` opens Terminal.
