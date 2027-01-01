# GoVi on the iPad

GoVi for the iPad is the vi editor as an iPad app. It opens the files you
already have in the Files app (on the iPad, in iCloud Drive, or with another
storage provider), edits them where they are, and saves them back to the same
place. Inside is the same editor as the terminal `govi` and GoVi.app on the
Mac, so the vi and ex commands you know work here. The few that cannot,
because they need a terminal or another program, are
[listed at the end](#what-the-ipad-app-does-not-do).

This guide has three parts. [The basics](#the-basics) goes from the first
launch to a saved file. [What is particular to the iPad](#what-is-particular-to-the-ipad)
gives a few lines to each thing the iPad app does that a terminal vi does not,
or does differently. Each of those links to a fuller description under
[In detail](#in-detail), at the end.

## The basics

### Getting the app

GoVi is not in the App Store. You build it from the source with Xcode on a Mac
and install it on your own iPad; [gui/ios/README.md](gui/ios/README.md) has the
steps. It needs iPadOS 16 or later, and it is for the iPad only. There is no
iPhone version.

### The first launch

GoVi opens on a file browser. It is the browser of the Files app, with the same
Recents, Shared and Browse views, and it shows every place Files does.

The first time, GoVi asks you to choose a start folder:

![The file browser at first launch, asking for a start folder](docs/ipad/start-folder.png)

iPadOS lets an app touch only the files you hand it, one at a time. A start
folder is a whole folder that you hand over, so that vi commands which name
other files have somewhere to work (`:e other.txt`, for one, which opens
`other.txt`). Tap Choose Folder and pick the folder where you keep the text
you work on. Not Now is fine too;
you can set it later, and files you pick in the browser open either way.
[The start folder](#the-start-folder) has the whole story.

### Opening a file

Tap a file in the browser and it opens in the editor. GoVi will open plain
text, source code, and files that Files has no type for, such as `Makefile` or
`.exrc`.

For a new file, tap the browser's + button (New Text File). It makes an empty
`Untitled.txt` and opens it. To give the file a name of your own, close it,
then hold on it in the browser and choose Rename.

The ⓘ button beside the + shows the licenses of GoVi, nvi and the other
software in the app.

### The editor screen

![The editor, with two tabs and a file open](docs/ipad/editor.png)

Across the top, from the left:

*  Files goes back to the browser. Your open files stay open.
*  The folder button changes the start folder.
*  The name in the middle is that of the current tab.
*  The + button opens another existing file without leaving the editor. New
   files are made in the browser.

Below that is a row of tabs, one for each open file. A dot before a name means
the tab holds changes that are not saved. The × closes the tab.

The rest is the file. Lines that hold only a `~` are past the end of it. The
last line of the screen is where messages appear and where you type `:`
commands, which vi calls ex commands. A red underline marks a word the spell
checker does not know.

### The keyboards

vi needs an Escape key, and the on-screen keyboard has none. So when a file is
open, a bar of extra keys sits at the bottom of the screen, above the on-screen
keyboard when that is up:

![The key bar](docs/ipad/key-bar.png)

It has esc, Ctrl, tab, `:`, `/` and the four arrows. Ctrl applies to the next
key you type: tap Ctrl and then `f` for Control-F, which this guide writes as
`^F`.

GoVi turns off the keyboard's auto-correction, auto-capitalization and smart
punctuation. What you type is what the editor gets.

A hardware keyboard works in full, Escape and Control included. See
[Hardware keyboards](#hardware-keyboards).

### Enough vi to get by

If you know vi, skip this. If you do not: vi has two modes. In command mode,
where you start, the keys are commands, so `x` deletes a character and `j`
moves down a line. In insert mode the keys are text. `i` goes from command mode
to insert mode, and esc comes back. When in doubt, tap esc; it does no harm in
command mode.

| Type | What happens |
|---|---|
| `i` | Insert: what you type next goes into the file, before the cursor |
| esc | Back to command mode |
| `h` `j` `k` `l`, or the arrows | Move left, down, up, right |
| `x` | Delete the character under the cursor |
| `dd` | Delete the line |
| `u` | Undo the last change |
| `/ferry` and Return | Go to the next "ferry"; `n` goes to the one after |
| `:w` and Return | Save the file |
| `:q` and Return | Close the file |
| `ZZ` | Save the file if it has changed, and close it |

Backspace erases only in insert mode. In command mode, use `x`.

That is a small part of vi. The full reference is [docs/nvi.md](docs/nvi.md),
the manual of nvi, the editor govi is modeled on.
[GOVI-ENHANCEMENTS.md](GOVI-ENHANCEMENTS.md) lists what govi adds to it.

### Saving and closing

`:w` saves. The text goes straight back into the file you opened, wherever it
lives. GoVi does not save on its own: until you save, the file is as it was.
(Unsaved work is still protected if the app is closed under you; see
[When iPadOS closes GoVi](#when-ipados-closes-govi).)

There are two ways to close a file. `:q` is vi's, and it refuses if there are
unsaved changes; `:wq` or `ZZ` saves first, and `:q!` throws the changes away.
The × on the tab is the iPad's. It closes an unchanged file at once, and for
one with unsaved changes it asks: Save and Close, Discard Changes, or Cancel.

When the last tab closes you are back in the browser.

### Touch

Tap in the text to put the cursor there. Drag up or down to scroll, and pinch
to make the text larger or smaller. To select text, hold a finger on it for a
moment and then drag; or double-tap a word. A menu with Copy appears when you
let go.

Before you paste text into a file, be in insert mode (`i`). In command mode vi
takes pasted text as commands.

More under [Touch, trackpad and mouse](#touch-trackpad-and-mouse) and
[Selecting, copying and pasting](#selecting-copying-and-pasting).

## What is particular to the iPad

**[Files are edited in place](#files-are-edited-in-place):**
GoVi does not import a copy of your file. It opens the file where Files keeps
it, and `:w` writes to that same file, in iCloud Drive as well as on the iPad.

**[The start folder](#the-start-folder):**
Picking a file gives GoVi that file and nothing around it. The start folder is
one folder you grant in full, and inside it `:e other.txt`, `:w new.txt`,
`:r`, `:!ls` and file-name completion work as they do on a desktop. If a name
has a space in it, type `\ ` for the space: `:e my\ file.txt`.

**[Tabs](#tabs):**
Every open file is a tab in one window. `yy` in one tab and `p` in another
works, because the tabs share vi's yank and delete buffers.

**[The key bar](#the-key-bar):**
A bar at the bottom of the screen supplies the keys vi needs and the on-screen
keyboard lacks: esc, Ctrl, tab, `:`, `/` and the arrows.

**[Hardware keyboards](#hardware-keyboards):**
With a keyboard attached, Escape and every Control key reach the editor, keys
repeat when held, and Cmd-C, Cmd-X and Cmd-V use the iPad's clipboard.

**[Touch, trackpad and mouse](#touch-trackpad-and-mouse):**
Tap to move the cursor, drag to scroll, flick to keep scrolling, pinch to
change the text size. A trackpad or mouse behaves as it does on a Mac.

**[Selecting, copying and pasting](#selecting-copying-and-pasting):**
Hold and drag to select; double-tap for a word, triple-tap for a line. A menu
follows with Copy, and with Cut and Paste where they apply. Whether typing,
cutting or pasting replaces what is selected depends on the `mode` option.

**[Links](#links):**
Double-tap a web address, or hold on it, and the menu offers Open URL.

**[Spell checking](#spell-checking):**
Misspelled words are underlined in red as you type. Double-tap one for a list
of corrections.

**[A built-in shell](#the-built-in-shell):**
An iPad app is not allowed to run other programs, so there is no `/bin/sh`.
GoVi has a small shell of its own with more than eighty commands built in, `grep`,
`sed`, `sort` and `find` among them. `:!`, filters such as `:%!sort`, and
`:shell` use it. `open` shows pictures and PDFs or opens a link, and `pbcopy` and
`pbpaste` use the iPad's clipboard.

**[The share sheet](#the-share-sheet):**
GoVi is in the share sheet of other apps. Share a link or some selected text
to it, and the text opens in a tab.

**[Files from iPadSSH](#files-from-ipadssh):**
`vi` in the local shell of iPadSSH opens the file in GoVi, and closing it takes
you back.

**[Recovery when iPadOS closes the app](#when-ipados-closes-govi):**
iPadOS may close an app in the background without asking. GoVi keeps a
recovery file of unsaved changes, and tells you about it when you open the
file again.

**[Text size and colors](#text-size-and-colors):**
Pinch for the text size. The colors follow the iPad's light or dark
appearance, or you set them with `:set background` and `:set foreground`.

**[A startup file](#the-startup-file):**
GoVi reads `~/.exrc` when it opens a file, as vi does. On the iPad that file
lives in GoVi's own folder, and you edit it from inside GoVi.

**[What the iPad app does not do](#what-the-ipad-app-does-not-do):**
There is no gopls navigation, no tooltips, no Settings window and no second
window, and spell checking cannot be turned off.

---

## In detail

### Files are edited in place

When you pick a file, GoVi opens the file itself, where it is: in On My iPad,
in iCloud Drive, or in the storage of any other app that shows up in Files.
Nothing is copied into GoVi. `:w` writes into the same file, and the other apps
that can see the file see the change.

You can also start from the Files app. Hold on a file there, tap Share, and
choose GoVi; it opens in place just the same.

GoVi has a folder of its own, which Files shows as On My iPad ▸ GoVi. Inside
the editor it is `~`, the home directory. Text that arrives through
[the share sheet](#the-share-sheet) is put in its Shared folder.

A file in iCloud Drive can change while you have it open, when another device
saves it. GoVi handles that as it does anywhere else: it warns you as you make
your first change, and `:w` refuses to write over the newer file unless you
add `!`. See "When the file changes on disk" in
[GOVI-ENHANCEMENTS.md](GOVI-ENHANCEMENTS.md#when-the-file-changes-on-disk).

### The start folder

On a desktop, vi can read and write anything your account can. On the iPad,
an app can reach only what you have picked for it. Pick `notes.txt` in the
browser and GoVi may read and write `notes.txt`. It may not list the folder
that file is in, open the file next to it, or create a new one there. So
`:e other.txt`, `:w copy.txt`, `:r header.txt` and `:!ls` would all fail.

iPadOS does allow you to pick a whole folder, and that grants everything in it
and below it. The start folder is such a folder. GoVi asks for it at the first
launch, remembers it from then on, and uses it like this:

*  A file inside the start folder, at any depth, is edited in its own folder.
   File names you type are relative to that folder, as they would be if you
   had run `vi` there.
*  A file anywhere else is edited with the start folder as its working
   directory. `:w` still saves the file itself, but `:e other.txt` means
   `other.txt` in the start folder.

Files in GoVi's own folder (On My iPad ▸ GoVi) count as inside, with or
without a start folder.

Choose the folder that holds your work. If everything you edit is under one
folder in iCloud Drive, choose that one. The first time, the picker starts at
a folder named GoVi in iCloud Drive, if you have made one.

To change the start folder, tap the folder button beside Files in the editor.
Save your work first. GoVi gives up the old folder when it takes the new one:
tabs that were working in the old folder move to the new one, and each can
still save the file it was opened with, but no longer reaches the other files
of the old folder.

If you tapped Not Now at the first launch, GoVi does not ask again; the
same button sets one whenever you are ready.

### Tabs

GoVi has one window, and every open file is a tab in it. Tap a tab to switch
to it. Opening a file that a tab already has takes you to that tab, and to the
split screen it is in; you do not get a second copy. It does not matter whether
you picked the file or reached it inside the tab with `:e` or `:vsplit`.

Each tab is a separate vi session with its own undo history, marks, options
and `:` history. What they share is vi's yank and delete buffers, named ones
included, so you can yank in one tab and put in another. The buffers last
until GoVi quits.

The + button at the top right opens another file in a new tab. The Files
button does the same by way of the full browser, and your tabs are still there
when you come back.

Things to know:

*  A tab is named for the file in its active screen, so the name changes when
   you `:e` a different file.
*  A file in a screen you put away with `:bg` counts as open in that tab.
   Opening it takes you to the tab; `:fg` brings the screen back.
*  Each tab locks its file. If you `:e` or `:vsplit` a file that another tab
   has open, vi says "already locked, session is read-only".
*  vi's own split screens still work inside a tab: `:vsplit`, `:E`, `^W` to
   switch, `:bg` and `:fg`. Tap in a screen to make it the active one.
*  The × closes the whole tab, its split screens and `:bg` screens included.
   It asks about each file in the tab that has unsaved changes, one at a
   time, and makes the screen it is asking about the active one. A file in a
   background screen stays there, and the question says so. The dot on the
   tab counts these files too.
*  Save and Close saves the file as `:w` would. If vi refuses to write it, a
   read-only file for instance, the alert gives vi's reason and the tab stays
   open.

### The key bar

| Key | What it sends |
|---|---|
| esc | Escape |
| Ctrl | Nothing by itself. It turns the next key you type into a control key, then switches off. Tap it again to cancel. |
| tab | A tab. On the `:` line it completes a file name. |
| `:` and `/` | Themselves. They start an ex command and a search, and on the on-screen keyboard they are a layer away. |
| ← ↓ ↑ → | The arrow keys |

Ctrl works with punctuation as well as letters. Ctrl and then `]` is `^]`,
vi's jump to a tag. Ctrl and then `c` is `^C`, which stops a command that is
taking too long, such as a `:g` or `:s` over a very large file, or a shell
command that never ends.

The bar stays at the bottom of the screen when a hardware keyboard is
attached and the on-screen keyboard is hidden.

### Hardware keyboards

Everything on the keyboard does what it does in a terminal vi:

*  Escape, and Control with any letter, reach the editor. So do `^]`, `^[`
   and `^\`, and Control-Space for `^@`. `^^` is Control-6 and `^_` is
   Control-minus, with or without Shift; on a layout that has `^` or `_`
   elsewhere, Control with that key works too.
*  The arrows, Page Up, Page Down, Home and End work.
*  A key held down repeats, so you can hold `j` to run down a file.
*  Cmd-C, Cmd-X, Cmd-V and Cmd-A are Copy, Cut, Paste and Select All, on the
   iPad's clipboard.
*  `^C` interrupts a long-running command.

Some iPad keyboards have no Escape key. `^[` (Control and `[`) is Escape in
every vi, GoVi included. iPadOS can also make Caps Lock act as Escape, under
Settings ▸ General ▸ Keyboard ▸ Hardware Keyboard ▸ Modifier Keys.

The Mac app's shortcuts for windows, tabs and files (Cmd-N, Cmd-T, Cmd-O) are
not here, and the forward Delete key does nothing.

### Touch, trackpad and mouse

With a finger:

| Gesture | Effect |
|---|---|
| Tap | Put the cursor there. In a split screen, also make that screen the active one. |
| Tap on the cursor | Show the menu (Paste, Select All, and corrections for a misspelled word) |
| Drag up or down, one finger or two | Scroll the screen under your finger |
| Flick | Keep scrolling, slowing to a stop. A touch or a key stops it at once. |
| Pinch | Change the text size |
| Hold, then drag | Select text |
| Double-tap | Select a word, or a whole web address |
| Triple-tap | Select a line |

Scrolling moves the view and leaves the cursor on its line. Tap where you want
the cursor to be.

With a trackpad or a mouse, things work as in the Mac app. A click is a tap. A
drag with the button down selects, and Option-drag selects a rectangle.
Two-finger scrolling and the wheel scroll the screen under the pointer, and a
pinch on the trackpad changes the text size. Shift-click extends a selection.

### Selecting, copying and pasting

There are four ways to select:

*  Hold a finger down for a moment and drag. If you reach the top or bottom of
   the screen, it scrolls, so a selection can be longer than a screenful.
*  Double-tap a word.
*  Triple-tap a line. All of a long line that wraps is taken.
*  Drag with a trackpad or mouse. Hold Option for a rectangle.

To change a selection, hold Shift on a hardware keyboard and tap or click. What
you first selected always stays selected. A tap after it moves the selection's
end there, a tap before it moves the start, and a tap inside it goes back to
just that. A selection made by
double-tap grows by whole words, and one made by triple-tap by whole lines;
Shift with a double-tap or a triple-tap does the same to any selection. With
nothing selected, Shift-tap selects from the cursor to the tap.

When you finish selecting, the menu appears. It always has Copy and Select
All. Paste is there when the clipboard holds text, and Cut when the selection
is one that typing would replace (see `mode`, below). Cmd-C, Cmd-X, Cmd-V and
Cmd-A do the same from a keyboard. To paste with nothing selected, tap once on
the cursor to bring up the menu.

You can select anything on the screen, messages and the output of a command
included, and copy it. Only a selection that is all text of the file, and not
a rectangle, can be cut or typed over. From such a selection the line numbers
that `:set number` shows are left out of what is copied. Any other selection
is copied as it looks on the screen.

What typing, Cut and Paste do to a selection is set by the `mode` option, the
same one the Mac app has:

| Setting | Behavior |
|---|---|
| `:set mode=terminal` | A selection is only for copying. Keys are vi commands, as always. |
| `:set mode=gui` | Typing or pasting replaces the selection, as in other iPad apps. |
| `:set mode=contextual` | The default: `gui` while you are in insert mode, `terminal` in command mode. |

Two cautions. First, pasting follows the same rule as typing. Where the table
says a selection is replaced, a paste replaces it. Everywhere else, with or
without a selection, a paste goes in as if you had typed it. In insert mode
that is what you want, and the text arrives exactly as it was copied. In
command mode vi takes the pasted text as commands, and a paragraph of English
is a destructive string of commands. Be in insert mode before you paste. (On
the `:` line a paste is typed into the command, which is a handy way to run a
command you copied.)

Second, the iPad's clipboard and vi's buffers are separate things. `yy` and
`p` do not touch the clipboard, and Cmd-C does not fill a vi buffer.

### Links

GoVi recognizes a web address in the text if it has a scheme and `://` (as in
`https://example.com/a?b=c`), is a `mailto:` address, or starts with `www.`.
Double-tap one, or hold a finger on it, and the whole address is selected,
query string and all. A full stop or closing bracket that belongs to the
sentence around it is left out. The menu then has Open URL at the front, which
hands the address to Safari or whichever app handles it.

Open URL is also offered whenever the text you have selected, by any means, is
exactly one address.

Bare names such as `README.md` are not treated as links. They are far more
often file names than web sites.

### Spell checking

GoVi checks the lines on the screen as you type and underlines in red each
word the iPad's dictionary does not have. To correct one, double-tap it, or
put the cursor on it and tap the cursor. Up to five suggestions appear at the
front of the menu, and tapping one replaces the word.

The dictionary is the one for the first of your iPad's preferred languages
that has a spell checker (Settings ▸ General ▸ Language & Region), or US
English if none has. It does not work out what language a file is written in.
In a split screen, only the active screen is checked.

Checking cannot be turned off, and it does not know prose from code, so a
source file will show a good many red underlines.

### The built-in shell

vi leans on the shell: `:!ls`, `:r !date`, `!}sort` to sort a paragraph. On a
desktop these run `/bin/sh` and whatever programs it finds. iPadOS does not
let an app start another program, so GoVi carries a shell of its own in which
every command is built in. These all use it:

| Command | What it does |
|---|---|
| `:!cmd` | Run `cmd` and show its output |
| `:r !cmd` | Read the output of `cmd` into the file |
| `:w !cmd` | Give the file to `cmd` as its input |
| `:%!cmd`, `:1,5!cmd` | Replace those lines with what `cmd` makes of them |
| `!}cmd`, `!Gcmd`, `!!cmd` | The same, as a vi operator: a paragraph, to the end of the file, one line |
| `:n *.txt` | File-name patterns in ex commands |
| `:shell` | An interactive shell |

The output of `:!` appears at the bottom of the editor screen, and any key
dismisses it, except `:`, which starts another ex command. (On a desktop the `bangcapture` option chooses this; here it is
always on.)

![The output of a grep command at the bottom of the screen](docs/ipad/command-output.png)

The shell is [smsh](https://github.com/goexvi-ctrl/smsh), modeled on ksh. It
has variables, quoting, pipes, redirection, `if`, `for`, `while`, `case`,
functions and arithmetic. Its
[manual](https://github.com/goexvi-ctrl/smsh/blob/main/MANUAL.md) describes
them all, with examples. The commands:

| Kind | Commands |
|---|---|
| Text | `cat` `grep` `sed` `head` `tail` `sort` `uniq` `wc` `tr` `cut` `paste` `comm` `tee` `fmt` `cfmt` `fold` `expand` `unexpand` `rev` `base64` `sha256sum` |
| Files | `ls` `find` `diff` `cp` `mv` `rm` `mkdir` `rmdir` `touch` `mktemp` `ln` `readlink` `realpath` `chmod` `du` `pwd` `cd` `basename` `dirname` |
| Other | `alias` `echo` `printf` `date` `seq` `sleep` `env` `test` `[` `read` `xargs` `sh` `which` `help` `open` `pbcopy` `pbpaste` `addfolder` |

`help` prints the full list, with the scripting commands (`export`, `eval`,
`getopts` and so on). Anything else, such as `awk` or `git`, answers
"command not found (external commands are disabled)", unless it is a script of
yours. There is no `more` either: the output scrolls. A `.smshrc` that is also
used in another app can have `command -v more >/dev/null || alias more=cat`, so
that `| more` works in both.

A shell script runs by its name: `:!report` runs `report` or `report.sh`, if
its first line is `#!/bin/sh` or the like. GoVi looks in `~/bin`, which Files
shows as On My iPad ▸ GoVi ▸ bin once you have made it, and then in the tab's
working directory. These are the directories in `PATH`.

To change `PATH`, or to have aliases and functions of your own in every shell,
put them in `~/.smshrc`, as in `alias ll='ls -l'`. Files leaves out names that
start with a dot, so make it from inside the editor, with `:e ~/.smshrc`.
`:shell` and each `:!` command run it first. Errors in it show only in `:shell`.
Do not put a plain `cd` in it, or `:!ls` lists that directory and not the tab's.

You can set another `HOME` for the shell in `~/.smshrc`. GoVi's own folder is then
still `$APP_HOME/Documents`, and the editor goes on reading the `.exrc` there.
`APP_HOME` is the private folder that iPadOS gives the app. Nothing can be
created at the top of it.

Each command has only its commonest flags, and a wrong one makes it list those
it has. `head` and `tail` have only `-n`, so it is `head -n 5` and not
`head -5`; `chmod` takes octal modes only; `find` has no `-exec` or `-delete`,
so pipe the names to `xargs`; and `sed` has no `-i`.

Some of them are worth knowing in an editor:

*  `sed` changes text by a script: `:%!sed 's/ *$//'` removes the blanks at the
   ends of the lines. It has `s`, `y`, `d`, `p`, `q` and `=`.
*  `grep -rn word .` searches every file below the tab's directory, and
   `find . -name '*.txt'` lists files by name.
*  `:w !diff -u % -` shows what you have changed since the last write.
*  `sh` runs its input as a script. Write a few lines of shell in a file, put
   the cursor on the first, and type `!Gsh`: the lines are replaced by their
   output. `sh` with a file name runs any script from a file, as in
   `:!sh report.sh notes.txt`.
*  `fmt` re-fills paragraphs, as it does on the Mac: `!}fmt` evens the lines of
   the paragraph under the cursor. Lines come out near 65 columns and never
   over 75 unless a single word is longer; `!}fmt -72` fills to 72 instead.
   The options are those of the Mac's `fmt`, and `fmt -h` lists them.
*  `cfmt` re-fills a block comment. With the cursor on the first line of a
   comment, `!}cfmt` reflows the comment to 80 columns and keeps its markers
   (`//`, `#` or `-- `); `-n 72` sets another width. It works like
   [cfmt](https://github.com/pborman/cfmt), without the `--spell` option.
*  `pbcopy` and `pbpaste` connect a command to the iPad's clipboard, as on a Mac:
   `:w !pbcopy` copies the whole file, and `:r !pbpaste` puts what was copied below
   the cursor line. iPadOS may ask whether GoVi can paste from the other app.

Each `:!` command runs in a fresh shell, in the tab's working directory, so a
variable set in one is gone in the next. `:shell` is different. It covers the
editor with a shell pane: your commands and their output scroll above, and you
type at the `smsh$` prompt at the bottom. There, variables, functions and `cd`
last from one line to the next, and an unfinished `for` or `if` continues on
the next line with a `>` prompt. Type `exit`, or tap Done at the top right (a
checkmark on recent versions of iPadOS), to return to the editor. A `cd` made
in the pane does not move the editor. The shell pane has no command history.

Tab in the shell pane completes the word before the cursor: the name of a
command, a file, or a variable after a `$`. With `my notes.txt` in the
directory, `cat my` and Tab gives `cat my\ notes.txt`. If several names fit, Tab
adds what they have in common, and where there is nothing to add it lists them.
Without a hardware keyboard, tap `tab` in the bar above the on-screen one.

The shell reaches only what the editor does: the start folder, GoVi's own
folder (`~`), the files that are open in tabs, and the [folders you
add](#more-folders).

### Opening files and links

`open` shows files and opens links, in `:shell` and after `:!`:

    smsh$ open report.pdf photo.jpg
    smsh$ open https://go.dev

A text file opens in a tab of the editor, whatever its name is. Anything else, and a
picture or a PDF in any case, is shown by Quick Look, as in Files: swipe to see the next
one, and tap Done to go back. What you see there is a copy, as the file was when you
opened it. A link opens in the app for it. `open` cannot show a folder.

When `open` in the shell pane opens a text file, the pane makes way for the editor.
It is not closed, and `:shell` brings it back as you left it, from any tab. Type
`exit` in it, or tap Done, if you want the next `:shell` to start in the directory
of its tab.

### Stopping a command

`^C` stops a shell command that is taking too long, such as a `while` loop
that never ends. If it was a filter, your text stays as it was. In the shell
pane you can also tap Stop, at the top left. While a command runs there, you
can type the next line, but Return does nothing until the command has ended.

### More folders

The start folder is only one folder. To work with others, add them in `:shell`
with `addfolder`. It opens the same dialog as for the start folder, and the one you
choose is then there as `~/Downloads`, or whatever its name is:

    smsh$ addfolder
    ~/Downloads -> /private/var/mobile/Containers/Shared/AppGroup/.../Downloads

It stays until you give it up, also when GoVi has been closed. The editor can use it
as well: `:e ~/Downloads/list.txt` opens a file there, and one that you open from the
browser has its own folder as the working directory.

| Command | What it does |
|---|---|
| `addfolder` | choose a folder; blanks in its name become `-` |
| `addfolder Work` | the same, but call it `Work` |
| `addfolder -l` | list the folders added, and where they are |
| `addfolder -r Work` | give a folder up; nothing happens to what is in it |

The dialog opens where you last were in it.

`$ICLOUD` is iCloud Drive. GoVi can open only those folders in it that you have
added, and can reach them by this path too, such as `$ICLOUD/Projects`.

In `:shell`, `ls` shows the cloud with an arrow that you know from Files after the
name of a file that is not downloaded from iCloud. A command that reads the file downloads it first, which
can take a moment.

`$FOLDERS` is where the links are. If you set another `HOME` in `.smshrc`, `~/Work`
is no longer the way to your folder, but `$FOLDERS/Work` is. `addfolder -r Work`
always gives up that one, even if the current directory has a `Work` too.

`addfolder -l` and `-r` also work after `:!`, but the dialog needs `:shell`.

`~/Work` is a link. Give the folder up with `addfolder -r`: if you only delete the
link, GoVi makes it again the next time it starts. After `-r` GoVi can no longer open
the folder, so first save the files in it that you are editing. If you forget, `:w`
fails, and you can write the text to a file in another folder.

### The share sheet

GoVi appears in the share sheet of other apps for selected text and for links.

Selected text: select text in Safari, Mail or elsewhere, tap Share, and choose
GoVi. The text opens in a tab as `Shared text.txt`, or `Shared text 2.txt` and
so on when that name is taken.

A link: share a link, or the page Safari is showing, and GoVi downloads what
the address points at and opens it. This is how to get a text file from the
web into the editor. A web page arrives as its HTML source. The download is
made without Safari's cookies, so a page behind a login arrives as a stranger
would see it. Only `http` and `https` links are fetched, and anything that is
not text is refused.

Either way the result is saved as an ordinary file in On My iPad ▸ GoVi ▸
Shared, where you can edit it, move it or delete it. iPadOS may ask "Open in
GoVi?" on the way. If you cancel that, the file is not lost; it opens the next
time you bring GoVi forward.

### Files from iPadSSH

The local shell of iPadSSH has a `vi` command, which edits the file in GoVi.
GoVi comes forward with the file in a tab. `:w` saves it, and closing the tab,
with `:wq` or `:q` or with its close button, takes you back to iPadSSH. If you
gave `vi` several files, that happens when the last one is closed.

What you edit is a copy, in a folder that the two apps share, and iPadSSH puts
it in place of the original when you save. So `:!ls` in such a tab does not
show the files around the original, and `:e` does not find them.

### When iPadOS closes GoVi

iPadOS suspends an app that is in the background, and may close it to free
memory without telling it. GoVi does not put your tabs back when it starts
again. Your unsaved changes are kept, though.

As on a desktop, vi keeps a recovery file for every file with unsaved changes.
GoVi brings it up to date a couple of seconds after you stop typing, and again
whenever you leave the app. When you next open the file, the last line of the
screen says so, after the file's path:

    .../notes.txt: recovery file exists; use :recover % to restore it

Type `:recover %` and the text comes back as it was, still unsaved; `:w` then
saves it. If you would rather have the file as it is on disk, carry on
editing and ignore the message.

The recovery files are in GoVi's private storage, not in Files, and they are
deleted with the app.

### Text size and colors

Pinch to change the text size, from 9 to 28 points. It starts at 15. The size
belongs to the tab, and it is not remembered: a newly opened file is at 15
again. The font is the system's fixed-width one.

An error blinks the screen in inverted colors. That is vi's `flash` option, and
`:set noflash` turns it off.

Text and background follow the iPad's light or dark appearance. Two options
set them for a tab:

    :set background=wheat foreground=#001122

They take `#RGB`, `#RRGGBB` or a color name, and can be shortened to `bg` and
`fg`. An empty value (`:set background=`) returns to the system's color. Put
the line in [the startup file](#the-startup-file) to have the colors in every
tab.

### The startup file

vi reads `.exrc` (or `.nexrc`) from your home directory when it starts, and
runs the commands in it: your `set` lines, maps and abbreviations. GoVi on the
iPad does the same each time it opens a tab. Its home directory is its own
folder, On My iPad ▸ GoVi. Files leaves out names that start with a dot, so you
make the file from inside the editor. With any file open, and saved, type

    :e ~/.exrc

Add your lines, without the leading colon, for example

    set number
    set background=wheat

and `:w`. Tabs opened after that use it. The file is deleted with the app, so
keep a copy elsewhere if it grows long. `:w ~/exrc.txt` makes one that you can
see in Files.

If a line in the file is wrong, the lines after it are not run, and each new
tab shows the error, with the line's number, until you correct it. Press any
key to go on to your text. A `q` in the file is such an error here. In a
terminal it would end the editor.

### What the iPad app does not do

*  Go code navigation with gopls, and `:cscope`. Each would have to run
   another program, which an iPad app cannot do.
*  `^Z`, `:stop` and `:suspend`. There is no shell underneath to return to.
*  Word tooltips, and the Settings window of the Mac app.
*  `:gui`, which is for moving a terminal session into the Mac app.
*  More than one window.
*  Dragging the divider between split screens. `:resize` and `:vresize` set
   the sizes.
*  Repainting during a long command. While a big `:g` or `:s`, or a `:!`
   command, runs, the screen stands still. `^C` stops it. What a `:g` or `:s`
   had done so far is kept.
*  Anything in the shell that is not built in, and command history in
   `:shell`.
*  Turning spell checking off.
*  Remembering the text size, or which tabs were open.

Not tested: input methods that build a character in several steps, as for
Chinese, Japanese and Korean.
