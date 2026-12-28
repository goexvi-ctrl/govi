# What govi adds to nvi

govi is a modern editor written for users of nvi. Its keys, ex commands,
options and messages are nvi's, checked against the real editor, so what you
already know works here unchanged. This document is about the rest: the things
govi does that nvi does not.

The additions keep to one rule. Nothing you already type in nvi means something
else in govi. Each addition is a new option, a new ex command, a new
command-line flag, or a message where nvi says nothing. The only new vi keys
are the `g` commands for Go code, and they exist only while an option is on.
For the same reason govi's own options must be named in full. nvi lets you cut
an option name short (`:set wrapm=8`), and a new option that answered to a
prefix could take one away from an nvi option. So it is `:set nofixeol`, not
`:set nofix`.

The [summary](#summary) gives each addition a few lines, enough to tell whether
you care. Its title links to a section further down that says how to use it.
Unless a section says otherwise, an addition works the same in the terminal
editor, in GoVi.app on the Mac and in the iPad app.

Places where govi only differs from nvi (the wording of a message, an nvi bug
that was not copied) are not here. They are in
[docs/parity.md](docs/parity.md).

## Summary

### Keeping your text safe

**[A safety copy before each write](#a-safety-copy-before-each-write):**
nvi and govi both save a file by emptying it and filling it again. A full disk
or a crash in between leaves the file cut short. govi first puts a copy of the
text in the recovery directory, and `govi -r file` gets it back.

**[Protection after a failed write](#after-a-failed-write):**
After a write fails, nvi still lets you `:q`, and what is on disk may be half a
file. govi refuses to leave the file until a write succeeds or you add `!`.

**[A notice when a recovery file is waiting](#recovery-files):**
After a crash nvi keeps your unsaved text, but only tells you so if you think
to run `vi -r`. govi says "recovery file exists" when you next open the file.
It also ignores recovery files that other users left in the shared directory.

**[An early warning when another program changes the file](#when-the-file-changes-on-disk):**
nvi notices that the file changed under you only when you try to write it. govi
says so as you make your first change, before you put work into an old copy.

**[Files with no final newline](#keeping-a-missing-final-newline):**
nvi adds a newline to the end of any file that lacks one. That is usually
right, and it is wrong for a test fixture or a config file that is compared
byte for byte. `:set nofixeol` leaves such a file as it was. With or without
it, govi shows `[noeol]` beside the name of a file that has no final newline.

### Editing

**[Pasting](#pasting):**
Paste indented code into nvi with `autoindent` on and each line lands further
right than the one before, because nvi cannot tell a paste from typing. govi
can, and puts pasted text in exactly as it was copied. There is nothing to
set.

**[File-name completion with Tab](#file-name-completion):**
Type `:e src/ma` and press Tab. nvi has this but ships with it turned off, and
when it is on, Tab completes everywhere on the `:` line. In govi it is on, and
it acts only where a file name goes, so a Tab in `:s/a/<Tab>/` is still a tab.

**[A history of searches](#a-history-of-searches):**
nvi's `cedit` option opens your earlier `:` commands in a small window, where
you can change one with vi commands and run it again. govi does the same for
`/` and `?` searches, which is the easy way to fix a long pattern that was
almost right.

**[Unicode characters by number](#entering-unicode-characters):**
Wherever you type text, `^X` followed by hex digits enters a character by its
code: `^X2014` is an em dash. nvi's `^X` takes two digits and enters one byte.

**[The width of side-by-side screens](#resizing-side-by-side-screens):**
nvi can split the screen left and right with `:vsplit` but has no command to
move the divider. `:vresize` does for width what `:resize` does for height.

**[Navigation in Go code](#go-code-navigation):**
A tags file knows names, so `^]` on `Close` takes you to some function called
`Close`, not necessarily yours. With `:set gopls` govi asks gopls instead: a
program from the Go team, installed separately, that reads code the way the
compiler does. `^]` then goes to the right one. It also adds what tags cannot
do at all: every use of a name, every caller of a function, every type that
implements an interface.

### Outside the terminal

**[GoVi.app, a Mac application](#goviapp):**
This is the same editor in a native Mac window, with tabs, the mouse, the
system clipboard, spell checking, fonts and colors, and input of accented and
non-Latin text. It is still vi inside. The mouse and the menus are extra, not
a replacement.

**[Moving a terminal session into the app](#moving-a-session-into-goviapp):**
`:gui` takes the session you are in (unsaved changes, undo history, marks,
cursor) and continues it in GoVi.app. Nothing is written to your files on the
way.

**[Tooltips for words you define](#word-tooltips):**
In GoVi.app, rest the pointer on a word and a note about it pops up. The notes
come from a plain text file that you write: a project's jargon, its function
names, its config keys.

**[An iPad app](#the-ipad-app):**
The iPad app is experimental, and you build it yourself with Xcode. It edits
files from the Files app in place and has its own small shell, since an iPad
cannot run `/bin/sh`.

### Odds and ends

**[Command output inside the editor](#shell-output-inside-the-editor):**
`:!ls` in nvi, and by default in govi, leaves the editor screen and runs on the
terminal. With `:set bangcapture` the output appears over the bottom of the
editor screen, and your file stays in view.

**[Smaller additions](#smaller-additions):**
These include marks that stay on a line when `:move` moves it, a `^C` that
stops a filter without deleting your lines, and a way to turn off inverse
video for error messages. The section also compares govi and nvi on very
large files, where govi is much the faster and nvi much the smaller.

The three tables below list every option, ex command and command-line flag
that govi has and nvi does not, each with the section that explains it.

**New options:**

| Option | Default | What it is for | Explained in |
|---|---|---|---|
| `background`, `bg` | none | Background color of a tab in the app | [GoVi.app](#goviapp) |
| `bangcapture` | off | Show `:!` output inside the editor | [Shell output inside the editor](#shell-output-inside-the-editor) |
| `fixeol` | on | Off: leave a file without a final newline that way | [Keeping a missing final newline](#keeping-a-missing-final-newline) |
| `foreground`, `fg` | none | Text color of a tab in the app | [GoVi.app](#goviapp) |
| `gopls` | off | Jump around Go code by asking gopls | [Go code navigation](#go-code-navigation) |
| `inverseerrors` | on | Off: error messages look like other messages | [Smaller additions](#smaller-additions) |
| `mode` | `contextual` | What typing does to a mouse selection in the app | [GoVi.app](#goviapp) |
| `refresh` | `20ms` | How often the terminal screen is repainted during fast input | [Smaller additions](#smaller-additions) |
| `tooltip` | `hover` | When the app shows a tooltip | [Word tooltips](#word-tooltips) |
| `tooltipdelay` | `500` | How long the pointer must rest first | [Word tooltips](#word-tooltips) |
| `tooltipfile` | none | The file of tooltip notes | [Word tooltips](#word-tooltips) |
| `unicode` | on | `^X` enters a Unicode character, not a byte | [Entering Unicode characters](#entering-unicode-characters) |
| `writecopy` | `256` | Largest text, in megabytes, that gets a safety copy | [A safety copy before each write](#a-safety-copy-before-each-write) |

Two of nvi's own options do more in govi: `filec` is set to Tab from the
start ([File-name completion](#file-name-completion)), and `cedit` also works
at the search prompts ([A history of searches](#a-history-of-searches)).

**New ex commands:**

| Command | What it does | Explained in |
|---|---|---|
| `:gopls d`, `r`, `c`, `i` | Go to the definition, references, callers or implementations of the Go name at the cursor | [Go code navigation](#go-code-navigation) |
| `:gd`, `:gr`, `:gc`, `:gi` | Short for the four above; they exist while the `gopls` option is on | [Go code navigation](#go-code-navigation) |
| `:gui` | Move this terminal session into GoVi.app | [Moving a session into GoVi.app](#moving-a-session-into-goviapp) |
| `:tn`, `:tp` | Short for `:tagnext` and `:tagprev` | [Smaller additions](#smaller-additions) |
| `:vresize`, `:vr` | Set or change the width of a side-by-side screen | [Resizing side-by-side screens](#resizing-side-by-side-screens) |

The only new vi commands are `gd`, `gr`, `gc`, `gi`, `gn` and `gp`, which also
exist only while `gopls` is on ([Go code navigation](#go-code-navigation)).
Two of nvi's ex commands take more: `:recover` accepts the path of a recovery
file ([Recovery files](#recovery-files)), and `:substitute` and `:vglobal` can
be spelled out ([Smaller additions](#smaller-additions)).

**New command-line flags:**

| Flag | What it does | Explained in |
|---|---|---|
| `-G` | Open the files in GoVi.app and wait until they are closed, which makes `govi -G` usable as `$EDITOR` | [Command-line flags](#command-line-flags) |
| `-g` | Open the files in GoVi.app | [Command-line flags](#command-line-flags) |
| `-h`, `--help` | Print a summary of the flags | [Command-line flags](#command-line-flags) |
| `-N` | Do not look for a recovery file when opening a file | [Recovery files](#recovery-files) |
| `-n` | Do not read startup files | [Command-line flags](#command-line-flags) |

---

## A safety copy before each write

When you type `:w`, nvi opens the file, cuts it to nothing and writes the
buffer into it. govi writes the same way, on purpose: a symbolic link stays a
link, hard links see the new text, and the file keeps its owner, its mode and
its inode. The price is a moment when the file on disk is empty or half
written. If the disk fills up, or the machine goes down, that is what is left.

So before govi cuts an existing file to nothing, it writes the text to a file
in the recovery directory (the `recdir` option, `/var/tmp/vi.recover` unless
you changed it). Once the write has worked, the copy is removed. You will not
notice any of this unless a write fails. Then the error is followed by nvi's
warning, with a line added:

    notes.txt: WARNING: FILE TRUNCATED
    The text is in a recovery file; recover it with vi -r notes.txt

and `govi -r notes.txt` brings the text back. The copy is kept until a later
write of the whole buffer to that file succeeds, even if you leave with `:q!`.
The copy is named for the file being written, so after `:w other.txt`, or a
write from a buffer that has no name yet, it is `govi -r other.txt`.

The copy costs one extra write of the text. The `writecopy` option limits
that: it is the largest text, in megabytes, that gets a copy. The default is
256, and anything larger is written without one. `:set writecopy=0` turns the
copies off, and writes are then exactly nvi's.

If the copy cannot be made (the recovery directory is missing or full, say),
govi does not write at all, and gives the reason in the parentheses:

    notes.txt: no safety copy (...), not written; use ! to override

`:w!` then writes without the copy.

## After a failed write

In nvi a write that fails does not change what `:q` does. If the buffer had no
unsaved changes, `:q` quits, although the file on disk may now be empty.

In govi, after any write fails, the commands that leave the file refuse:

    The last write of notes.txt failed; write or use ! to override

That goes for `:q`, `:e`, `:n`, `:prev`, `:rew`, `^^`, the tag commands and
`:recover`. `ZZ`, `:x` and `autowrite`, which normally write only a modified
buffer, write again. The state clears when a write of the whole buffer
succeeds, and `!` overrides it as usual. In GoVi.app the warning on closing a
window covers it too.

A write that govi *refused* does not count, because it did not touch the file:
a read-only file, "file exists", a file that changed on disk.

## Recovery files

Like nvi, govi keeps a recovery file while a buffer has unsaved changes, and
`govi -r file` or `:recover file` restores from it after a crash. govi adds
three things.

**It tells you.** When govi opens a file that has a recovery file, it says so:

    notes.txt: recovery file exists; use :recover % to restore it

Type `:recover %` to take it, or carry on editing to ignore it. The check is
quick, since it reads only the first lines of the recovery files named for
that file. If it does take more than a second (a recovery directory on a slow
network disk, say) govi shows "Looking for recovery files; ^C to stop", and
`^C` gives up and opens the file. `govi -N file` skips the check altogether.
An ex script run with `-s` never checks, and a file that another editor has
locked is not checked either.

**`:recover` takes a recovery file's path.** nvi's `:recover` takes only the
name of the file that was being edited. govi's also takes the path of the
recovery file itself:

    :recover /var/tmp/vi.recover/recover.notes.txt.123

**Other people's recovery files are left alone.** Every user of a machine
shares `/var/tmp/vi.recover`. nvi will recover from any file there that it can
open, whoever put it there. govi uses only files you own. If you do need
another user's file (as root, for example), give `:recover` its path.

## When the file changes on disk

Suppose you open a file, and then `git pull` or another editor rewrites it.
Both nvi and govi catch this when you write:

    notes.txt: file modified more recently than this copy; use ! to override

By then you may have been editing the old text for an hour. govi also looks at
the file once as you start to change a buffer that has no unsaved changes, and
if the file is no longer the one it read, says:

    File changed on disk since it was read

`^G` and `:f` add "changed on disk" to the status line for as long as it is
true.

govi does not read the file again by itself. `:e` rereads it. If you have
already made changes that you do not want, `:e!` drops them and rereads.

## Keeping a missing final newline

Every line vi writes ends with a newline, so a file whose last line had none
gains one the first time you save it. `git diff` then shows a change you did
not mean to make, and a test that compares the file byte for byte fails.

Whatever the setting, govi tells you when a file has no final newline. The
line shown when the file opens carries `[noeol]`, and so does the message of
a write that leaves the newline off. `^G` and `:f` show it at any time:

    fixture.json: unmodified [noeol]: line 1 of 12 [8%]

To keep the newline off, turn off `fixeol`:

    :set nofixeol

Set it before the first `:w` of the file; in `.exrc` it covers every file.
With it:

*  If the last line had no newline when the file was read, it is written
   without one.
*  That holds for as long as it is the last line. Add a line after it and
   both lines get a newline, as any line you add does. Undo takes that back.
*  Files that had a final newline, and new files, still get one.

To *remove* a final newline, use join on the last line: `J` or `:join` with
the cursor there, or `:$join` from anywhere. With `nofixeol` set that takes
the newline away. Nothing else does.

## Pasting

nvi reads a paste as if you had typed it very fast. In insert mode that goes
wrong in familiar ways: `autoindent` indents lines that are already indented,
`wrapmargin` breaks long lines, abbreviations expand, and an escape character
in the pasted text ends the insert, after which the rest of the paste runs as
commands.

In govi, text pasted in insert or replace mode goes in as it was copied.
`autoindent`, `wrapmargin`, `wraplen`, `showmatch`, abbreviations and `:map!`
maps leave it alone, and control characters in it are inserted, not obeyed.
`.` repeats the paste the same way.

A paste in command mode, or on the `:` line, still runs as if typed. That is
deliberate: you can paste a command. One exception is that a pasted tab never
starts file-name completion.

There is no option and no "paste mode". In a terminal this relies on bracketed
paste, the convention by which a terminal marks where a paste begins and ends.
Nearly every current terminal has it, and so does tmux. In GoVi.app and on the
iPad it always works.

## File-name completion

On the `:` line, press Tab after part of a file name.

*  If one file matches, the name is filled in. A directory gets a `/` after
   it, ready for the next part.
*  If several match, they are listed, and the name grows as far as they agree.

This works in every command that takes a file name: `:e`, `:n`, `:r`, `:w`,
`:vsplit`, `:source`, `:cd`, `:cscope add`, the capitalized forms such as
`:E` that open a new screen, and shell commands after `!`. After `:fg` it
completes the names of the screens you put in the background with `:bg`.

How this differs from nvi:

*  nvi's `filec` option, which names the completion key, is empty by default,
   so there is no completion until you set it. govi sets it to Tab.
*  nvi completes the word before the cursor wherever you are on the `:` line.
   govi completes only where a file name belongs. In `:s/a/<Tab>/`, or in a
   search, Tab is a tab.

To put a real tab in a file name or a shell command, type `^V` before it.
`:set filec=` turns completion off.

## A history of searches

This builds on nvi's `cedit` option. Set it to some key, for example `^E`:

    :set cedit=^E

(type `^V` before the `^E` to enter it). From then on, pressing that key at the
`:` prompt opens a small window that holds the `:` commands you have run. It is
an ordinary vi window. Move to a line, change it with any vi command, and
press Return to run it. `:q` closes the window without running anything.

govi does the same at the `/` and `?` prompts, with a separate history that
holds your searches. Type `/` and then the `cedit` key, find the pattern that
was nearly right, fix it and press Return. It works after an operator as well,
as in `d/`.

Two things to know:

*  The histories start when `cedit` is set, so put the `set cedit` line in
   your `.exrc`.
*  If your `cedit` key is Escape, it opens the window at the `:` prompt only.
   At a search prompt Escape runs the search, as it always has.

## Entering Unicode characters

`^X` is nvi's key for entering a character by its hex value, and it works
wherever you type text: insert mode, `R`, the `:` line, a search, ex mode. In
nvi it takes two digits and enters that byte.

In govi it takes up to six digits and enters that Unicode code point:

| Typed | Result |
|---|---|
| `^Xe9` | é |
| `^X2014` | — (em dash) |
| `^X1f600` | 😀 |

The entry ends at the sixth digit, or at the first key that is not a hex
digit, and that key is then taken as usual. So `^Xe9` followed by a space
gives "é ". If the next thing you want to type is itself a hex digit (the
"a" of "éa"), type a space to end the number, backspace over it, and go on:
`^Xe9`, space, backspace, `a`.

`:set nounicode` brings back nvi's form, at most two digits entering one byte,
so that `^X414` gives "A4".
A value from `80` to `ff` is then that raw byte in the file, shown on screen
as `\xNN`.

## Resizing side-by-side screens

`:vsplit` puts two screens next to each other. nvi's `:resize` changes only a
screen's height. govi adds `:vresize`, short form `:vr`, for the width of the
current screen:

| Command | Effect |
|---|---|
| `:vresize 60` | Make this screen 60 columns wide |
| `:vr +10` | 10 columns wider |
| `:vr -10` | 10 columns narrower |

A screen cannot be made narrower than 20 columns. `^W` still switches screens
as in nvi. In GoVi.app you can also drag the divider.

## Go code navigation

### What it is

vi's way to jump to a definition is the tags file: a list of names and where
they are, made by running `ctags`. `^]` looks up the word under the cursor.
It works on names alone. If five types have a `Close` method, the tags file
has five entries called `Close`, and it cannot know which one this line calls.
It can also be out of date.

[gopls](https://go.dev/gopls) is the Go team's "language server": a program
that loads a Go project the way the compiler does and answers questions about
it. It is what gives VS Code and other editors their "go to definition". govi
can ask it the same questions, and shows the answers the way vi shows tags.

### Setting up

Install gopls once:

    go install golang.org/x/tools/gopls@latest

govi finds it in your `PATH`, in `$GOBIN`, in `$GOPATH/bin` or in `~/go/bin`.
Then turn the option on, in `.exrc` if you want it always:

    :set gopls

### The commands

With the cursor on a name in a `.go` file:

| vi | ex | Goes to |
|---|---|---|
| `^]` or `gd` | `:gd` | The definition of the name |
| `gr` | `:gr` | The references: every place the name is used |
| `gc` | `:gc` | The callers: every place the function is called |
| `gi` | `:gi` | The implementations: for an interface or one of its methods, the types that implement it |
| `gn` | `:tn` or `:tagnext` | The next place in the list |
| `gp` | `:tp` or `:tagprev` | The previous place |
| `^T` | `:tagpop` | Back to where you asked from |

`gr`, `gc` and `gi` usually find several places. govi goes to the first, in
order of file and line, and `gn` and `gp` step through the rest. Each of these
is a tag jump like any other in vi, so `^T` returns from it.

The usual nvi variations apply:

*  A capital letter opens the answer in a new screen and leaves this one where
   it is: `:Gr`, `:Gc`, `:Gi`, `:Gd`.
*  `!` leaves a modified buffer behind: `:gr!`.

If you would rather not turn the option on, the long form is always there:
`:gopls d`, `:gopls r`, `:gopls c` and `:gopls i` (or `definition`,
`references`, `callers`, `implementations` spelled out), and `:Gopls` for a
new screen. The option is what adds the `g` keys, the short ex names and the
new meaning of `^]`.

### Things to know

*  **It sees unsaved changes.** gopls is given the text of your modified
   buffers, so you need not write a file before asking about it.
*  **The first lookup is slow.** That is when gopls starts and loads the
   project; "Waiting for gopls..." shows meanwhile, and `^C` gives up the wait.
   Later ones are quick.
*  **It is big.** gopls takes several hundred megabytes of memory. It runs
   until you quit the editor or turn the option off with `:set nogopls`.
*  **Only Go files change.** In any other file `^]` uses the tags file as
   before, and `:tag name` always does.
*  **It does not fall back on tags.** If gopls has no answer, `^]` says so. It
   does not then try the tags file, which would put you somewhere wrong
   without saying so.
*  **Callers has a limit.** A call through a function value (a function stored
   in a variable or passed as an argument) is not found.
*  **Your maps win.** If you have a `:map` that begins with `g`, it still
   works. With the option off, `g` is not a command at all, as in nvi.
*  **It is not available everywhere.** With the `secure` option set, every
   one of these commands is refused, because gopls runs the `go` command.
   None of it works on the iPad, where an app cannot run other programs.

## Shell output inside the editor

`:!cmd` runs a shell command. In nvi, and in govi unless you say otherwise,
the editor steps aside: the terminal shows its normal screen, the command runs
there with the keyboard as its input, and you press a key to come back. That is
what makes `:!less file` or `:!git add -p` work.

    :set bangcapture

changes that. The command's output is collected and shown in the editor's
output area, over the bottom of the screen, the way the output of `:set all`
is. Your file stays in view above it. The cost is that the command cannot read
the keyboard, so interactive programs will not work. The same goes for
`:r !cmd`, which normally lets the command read what you type.

Use it if most of your `:!` commands are of the `:!ls` and `:!make` kind and
you dislike the screen switching away.

In GoVi.app and on the iPad there is no terminal to step aside to, so the
output is always captured, and `:set nobangcapture` is refused.

## GoVi.app

GoVi.app is a Mac application around the same editor engine as the terminal
`govi`. Every vi and ex command behaves the same, ex mode (`Q`) included. The
app adds what a terminal cannot.

**Windows and tabs:** Each tab is its own editing session. Cmd-N is a new
window, Cmd-T a new tab, Cmd-O opens files. Tabs drag between windows as in
any Mac app. The tabs of a window share their yank and delete buffers, so you
can `yy` in one tab and `p` in another.

**The mouse:** Click to move the cursor. Drag to select, double-click for a
word, triple-click for a line, Option-drag for a rectangle. The wheel or the
trackpad scrolls. Split screens get their own scroll bars, and the divider
between two of them can be dragged.

**The clipboard:** Cmd-C, Cmd-X and Cmd-V work with the system clipboard.

**Selections:** The `mode` option says what typing does to a selection:

| Setting | Behavior |
|---|---|
| `:set mode=terminal` | A selection is only for copying. Keys are vi commands, as in a terminal. |
| `:set mode=gui` | Typing or pasting replaces the selection, as in other Mac apps. |
| `:set mode=contextual` | The default: `gui` while you are in insert mode, `terminal` in command mode. |

Typing replaces a selection only when all of it is text of the file. A
selection that takes in the status line, the line numbers or the output of a
command is for copying, whatever the mode. A paste with nothing selected goes
in as if typed: on the `:` line it runs as a command, in insert mode it is
inserted.

**Spell checking:** Misspelled words are underlined in red. Right-click one for
suggestions, to ignore or learn the word, or to look it up. Turn checking on
or off under Edit ▸ Spelling ▸ Check Spelling While Typing; the choice is
remembered.

**Other languages:** Option-key accents, dead keys and the input methods
for Chinese, Japanese, Korean and others work as they do elsewhere on the Mac.
Control keys are still vi commands.

**Colors and fonts:** The font, the cursor and the default colors are in
Settings (Cmd-,). Two options set a tab's colors from the `:` line or from
`.exrc`:

    :set background=wheat foreground=#001122

They take `#RGB`, `#RRGGBB` or a color name, and can be shortened to `bg` and
`fg`. An empty value gives the system's color. The terminal `govi` accepts
both options and ignores them, so one `.exrc` serves both.

**Installing:** Download the `.dmg` from the
[releases page](https://github.com/goexvi-ctrl/govi/releases), or run `make`
in a checkout. The [README](README.md#goviapp-macos-gui) has the reference
tables: the keyboard shortcuts, every mouse action and every Settings item.

`^Z` does not suspend the app, since there is no shell underneath to return
to.

## Moving a session into GoVi.app

You are in a terminal, some way into an edit, and you want the app instead:
for the mouse, for spell checking, for the system clipboard. Type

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

The words can be cut short (`:gui n`). In the list that `:gui pick` shows,
selecting a window brings it to the front so that you can see which it is;
the arrow keys, Cmd-` and a click on a window select too. Return moves the
session into the window selected, and Escape leaves it in its new one. The
list does not appear when no other window is open.

If the app already has one of the files open, it does not replace that tab,
which may hold changes of its own. It brings that tab to the front. If the
terminal had unsaved changes to the file, they open in a second tab marked
"(from terminal)", so you can compare the two. That second tab is read-only
while the first has the file locked; `:w!` writes it anyway.

`:gui` is for macOS. Anywhere else it says there is no GUI, and the session
continues in the terminal. GoVi.app must have been started once from the
Finder first, which is how macOS learns that it exists.

The session travels in a file that only you can read, in a directory that
belongs to the app. The app deletes the file as soon as it has loaded it.

## Word tooltips

GoVi.app can show a short note when the pointer rests on a word. You write the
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

Point govi at the file, in `.exrc` or on the `:` line:

    set tooltipfile=~/.govi.tips

Nothing shows until `tooltipfile` is set. The file is read again whenever it
changes, so you can add to it while you work.

| Option | Default | Meaning |
|---|---|---|
| `tooltipfile` | (none) | The file of notes |
| `tooltip` | `hover` | `hover`: show when the pointer rests on a word. `manual`: show only when asked. `off`: never. |
| `tooltipdelay` | `500` | How long the pointer must rest, in milliseconds |

To ask for a tooltip, Command-click the word, or right-click it and choose
Show Tooltip. That works in `hover` mode too. A tooltip stays while the
pointer is on the word, and any key, click or scroll removes it.

The terminal `govi` accepts these options and does nothing with them.

## The iPad app

The iPad app is experimental and is not in the App Store. You build it with
Xcode and install it on your own iPad;
[gui/ios/README.md](gui/ios/README.md) says how. It is the same engine again,
so vi and ex work as they do everywhere else.

It opens files from the Files app and writes them back where they are, each
in a tab. It works with a hardware keyboard or the on-screen one, and with
touch, a trackpad or a mouse. iPadOS does not let an app run other programs,
so there is no `/bin/sh`; govi carries a small shell of its own, with the
common tools built in, for `:!`, filters and `:shell`.

[GoVi on the iPad](GOVI-ON-THE-IPAD.md) is the guide to all of this. It also
lists what the iPad app does not do, such as tooltips and `gopls`.

## Command-line flags

`govi` takes all of nvi's flags, and these besides:

| Flag | Meaning |
|---|---|
| `-n` | Do not read startup files (`/etc/vi.exrc`, `~/.nexrc`, `~/.exrc`) or the `EXINIT` and `NEXINIT` variables. Useful when a setting of your own may be the cause of a problem. |
| `-N` | Do not look for a recovery file when opening a file. See [Recovery files](#recovery-files). Terminal only; the app always looks. |
| `-g` | Open the files in GoVi.app. `govi` returns at once. macOS only. |
| `-G` | The same, but wait until the tabs for those files are closed. It needs at least one file. |
| `-h`, `--help` | Print a summary of the flags. |

`-g` and `-G` reach the app through macOS, which learns about GoVi.app the
first time you start it from the Finder. Do that once after installing it.

`-G` is what lets programs that start an editor and wait for it use the app:

    export EDITOR='govi -G'

`git commit` then opens its message in a GoVi.app tab and continues when you
close the tab.

nvi starts in ex mode when it is run under the name `ex`, and read-only as
`view`. govi does the same, and also answers to `goex` and `goview`, for
systems where `ex` and `view` are already something else.

## Smaller additions

**Options:**

*  `:set noinverseerrors` shows error messages as ordinary text. By default
   they are in inverse video, as in nvi, which has no way to turn that off.
*  `refresh` is the shortest time between two repaints of the terminal screen
   while keys are arriving fast, such as during a long paste or a map. The
   default is `20ms`. `:set refresh=0` repaints after every key. GoVi.app and
   the iPad app repaint in their own way and ignore it.

**Commands:**

*  `:tn` and `:tp` are short for `:tagnext` and `:tagprev`.
*  `:substitute` and `:vglobal` may be spelled out, or cut short to `:sub` and
   `:vg`. nvi knows them only as `:s` and `:v`.

**Behavior:**

*  A line moved with `:move` keeps its marks, whichever way it moves. In nvi a
   line moved up loses them.
*  `^C` during a filter such as `!}fmt` stops the command and leaves your lines
   alone. nvi deletes them.
*  `:w!` on a file you may not write, in a directory you may, replaces the
   file and keeps its mode. nvi says "Permission denied".
*  A `shell` option without a slash in it, such as `:set shell=zsh`, is looked
   up in `PATH`.
*  With `windowname` set, the terminal's old title comes back when govi exits.
   nvi often leaves it empty.
*  `flash` works inside tmux, by ringing the bell instead, since tmux does not
   pass a screen flash on.
*  The terminal is taken to be UTF-8 whatever `LANG` and `LC_ALL` say. In the
   C locale nvi shows every non-ASCII character as `\xNN`. Bytes that are not
   valid UTF-8 are shown that way in govi too, and are written back unchanged.

**Size and speed:**

govi keeps the file in memory, where nvi keeps it in a database on disk. On a
50 MB file of a million lines, on an M1 Max, govi opens in 29 ms against 1.3
seconds for nvi 1.81.6, and whole-file commands such as `:g/pat/d` and
`:%s/a/b/` are faster as well. nvi uses much less memory, usually under 10 MB
whatever the file.

A number of commands that crash or hang nvi (`d(` on an indented line, a
`:cscope find` with no match, a long line of tabs with `leftright`) do not in
govi. [docs/parity.md](docs/parity.md) lists them under "Deliberate
difference".
