<img src="icon.png" alt="GoVi Icon" width="128">

# GoVi

GoVi is a reimplementation of Keith Bostic's nvi, written in Go, with parts ported
directly from nvi's C source. Not vim, not a "vi-like" — nvi specifically, down
to the ex semantics and the `.exrc` security rules. The same editor core drives
three front ends: a terminal editor (`govi`), a native macOS app (`GoVi.app`)
and an experimental iPad app.

If you already know vi, you already know GoVi. That's the whole point. `h j k l`,
operators and motions, `:` for ex commands, `Q` to drop into the ex line editor.
Your fingers won't notice the difference.

## A note on how this got built

Full disclosure, because it's the interesting part: GoVi started as an
experiment in how far Claude (and Grok) can be driven to write a genuinely hard
piece of software. nvi is a hard target — crash recovery, about 80 `:set`
options, regex substitution, register and mark handling — so it made a good
test.

In less than two weeks it was a working editor, in the terminal and in a Mac
app, and good enough for most everyday editing. The
[list below](#after-two-weeks) is what it could do by then.
The work since has gone into the details: matching nvi more exactly, speed on
large files, and the additions listed after that.

To keep it honest I didn't eyeball the output. I had Claude build a headless
virtual terminal — a screen that lives entirely in memory and is never drawn — and
then ran *real nvi* and GoVi inside it side by side, feeding both the same
keystrokes and diffing the resulting screens cell for cell. So where GoVi claims
parity, that parity is measured against the actual editor, not against my memory of
it.

I've been impressed with how well it worked. Make of that what you will.

## After two weeks

By then govi had the following, in the terminal and in the Mac app:

- vi command mode: motions, operators, counts, search
- ex mode (`Q`), with the substitute command and its flags
- insert / replace / colon modes
- marks and registers
- split screens — `^W`, `:vsplit`, `:bg` / `:fg`, `:resize`
- tags and cscope — `:tag`, `^]`, `:cscope`
- crash recovery (`govi -r`)
- `.nexrc` / `.exrc` startup files, following nvi's security model
- 73 of nvi's `:set` options (76 today) — `autoindent`, `tabstop`,
  `shiftwidth`, `number`, `list`, and the rest (a lot of them exist purely
  for compatibility, same as in nvi)
- built-in help: `:help`, `:viusage`, `:exusage`, `:version`

## What it adds to nvi

govi also does some things nvi does not. The main ones:

- a safety copy before each write, so that a write cut short by a full disk
  or a crash does not cost you the file
- a notice when a file you open has a recovery file waiting, and a warning
  when another program changes the file you are editing
- pasting that puts text in as it was copied, with `autoindent` on or off
- jumps in Go code to a name's definition, its references, its callers or
  its implementations, answered by gopls, the Go team's language server
- **GoVi.app**, a Mac app with tabs, the mouse, the system clipboard and spell
  checking; [`GOVI-THE-MAC-APP.md`](GOVI-THE-MAC-APP.md) is its guide
- `:gui`, which moves a running terminal session into the app, unsaved
  changes and undo history included
- an experimental **iPad app** that edits files from the Files app in place;
  [`GOVI-ON-THE-IPAD.md`](GOVI-ON-THE-IPAD.md) is its guide

[`GOVI-ENHANCEMENTS.md`](GOVI-ENHANCEMENTS.md) covers these and the rest: a
few lines on each addition, then how to use it.

See [Limitations](#limitations) for known limitations.

The chapters below are the reference: install, command-line flags, the main
commands and options, and crash recovery. **`:exusage`**, **`:viusage`** and
**`:set all`** in the editor give the complete lists.

---

## Requirements

- **Go 1.25 or newer** to build any of the front ends.
- A **Unix-like system** (Linux, macOS, *BSD) for the terminal editor.
- For the macOS GUI (**GoVi.app**): **macOS** with the **Swift toolchain**
  (`swiftc`) from Xcode or the Command Line Tools.
- For the iPad app (`gui/ios`): **full Xcode** (the iOS SDKs).

Build from a checkout of the govi repository.

---

## Quick start

### Terminal

**GoVi** for the terminal only requires the Go toolchain:

```sh
cd cmd/govi        # location of package main
go build           # build govi
./govi file.txt    # edit a file
```

It can also be built from the top level directory with make:

```sh
make govi          # build ./govi
./govi file.txt    # edit a file
make install       # install ~/bin/govi (on macOS, GoVi.app as well)
```

Inside the editor: **`i`** to insert, **Esc** to return to command mode, **`:w`** to
save, **`:q`** to quit. **`:help`** points you at the built-in command lists.

### macOS GUI

Download the latest `GoVi-<version>-macos-universal.dmg` from the
[releases page](https://github.com/goexvi-ctrl/govi/releases). It holds
**GoVi.app** and the **`govi`** terminal editor. Or run `make` in a checkout,
which builds both. [`GOVI-THE-MAC-APP.md`](GOVI-THE-MAC-APP.md) has the steps
to install the app, and is the guide to using it.

### iPad

The iPad app is not in the App Store. You build it with Xcode on a Mac and
install it on your own iPad; [`gui/ios/README.md`](gui/ios/README.md) has the
steps. [`GOVI-ON-THE-IPAD.md`](GOVI-ON-THE-IPAD.md) is the guide to using it,
from the first launch on.

---

## Command-line options (`govi`)

```
govi [-eFGghlNnRrSsv] [-c command] [-t tag] [-w size] [file ...]
```

The flag set matches nvi's (plus the GUI extensions), including the historic
forms: `+command` is `-c command`, and a bare `-` is `-s`.

| Flag | Meaning |
|------|---------|
| **`-c command`** | Run the ex *command* once the first file is loaded (historic **`+command`** also works, e.g. `govi +10 file`) |
| **`-e`** | Start in **ex mode** (also selected by invoking the binary as `goex`, `ex`, or `nex` — e.g. via a symlink); **`:vi`** switches to the vi screen |
| **`-v`** | Start in **vi mode** (overrides an ex program name) |
| **`-F`** | Historic no-snapshot option; prints nvi's "no longer supported" warning |
| **`-g`** | Open the files in **GoVi.app** (macOS) instead of the terminal |
| **`-G`** | Like **`-g`**, and block until the tabs/windows for *these* files are closed (useful as an `EDITOR`); requires at least one file |
| **`-h`**, **`--help`** | Print a summary of the flags |
| **`-l`** | Set the `showmatch` option (and `lisp`, which neither govi nor nvi implements; ex says so) |
| **`-N`** | Do not look for a recovery file when opening a file |
| **`-n`** | Do not read startup files or `EXINIT`/`NEXINIT` |
| **`-R`** | Set the `readonly` option in the first screen, not in the ones that `:E` and the like open (also selected by invoking the binary as `goview`, `view`, or `nview`) |
| **`-r`** | List recoverable files (`govi -r`) or recover a named file (`govi -r file`) |
| **`-S`** | Set the `secure` option: shell access disabled |
| **`-s`** | **Ex batch mode**: run the ex commands on standard input headlessly (ex only, e.g. `goex -s file < script`; implied when stdin is not a terminal) |
| **`-t tag`** | Start editing at *tag* |
| **`-w size`** | Set the `window` option to *size* lines |
| **`file ...`** | Files to edit. With multiple files, **`:n`** / **`:prev`** move through the argument list |

**`-G`**, **`-g`**, **`-h`**, **`-N`** and **`-n`** are govi's own; nvi has none
of them.
[Command-line flags](GOVI-ENHANCEMENTS.md#command-line-flags) has the details.

**`govi [-g]` with no file** opens a *temporary* buffer (backed by a `vi.XXXXXX`
file in the temp directory, like nvi), which is **deleted when govi exits**.
Because the temporary file is discarded, **`:wq`/`:x`/`ZZ`/`:q` warn
("File is a temporary; exit will discard modifications") instead of quitting**,
and so do **`:e`/`:n`/`:tag`** and the other commands that go to another file —
save your work with **`:w file`** (which adopts that name), or discard it with
**`:q!`**.

---

## Modes

| Mode | How you get there | What you do |
|------|-------------------|-------------|
| **Command** | Default; **Esc** from insert | Motions, operators, **`:`** ex line, **`/`** search |
| **Insert** | **`i` `a` `I` `A` `o` `O` `c` `C` `s` `S`** … | Type text; **Esc** ends insert |
| **Replace** | **`R`** | Overtype; **Esc** ends |
| **Colon** | **`:`** in command mode | One ex command on the status line |
| **Ex (line)** | **`Q`** in command mode | Line-at-a-time ex editor; **`:visual`** returns to vi |
| **Ex input** | **`:append`**, **`:insert`**, **`:change`** (or from the colon line) | Type lines; a lone **`.`** on a line ends input |

The bottom line of the screen is the **status/message line**. Errors and file
information appear there.

---

## Getting help inside the editor

| Command | Shows |
|---------|-------|
| **`:help`** | Pointers to the usage commands |
| **`:exusage`** | List of all ex commands |
| **`:exusage cmd`** | Detailed usage for one ex command (e.g. **`:exusage s`** for substitute) |
| **`:viusage`** | List of vi keys (command and insert mode) |
| **`:viusage key`** | Detailed usage for one key (e.g. **`:viusage d`**) |
| **`:version`** | Editor version string |

These are the complete references; the tables below are the main part of them.

---

## Vi command-mode keys

> **New to govi?** The reference tables in this and the next two sections follow
> the built-in **`:viusage`** and **`:exusage`** help. To just start editing,
> follow [Quick start](#quick-start) above, then skip ahead to
> [Options](#options-set) and [Startup files](#startup-files) — and come back
> to these tables as a reference.

### Movement

| Key | Action |
|-----|--------|
| **`h`** **`^H`** | Left |
| **`j`** **`^J`** **`^N`** | Down (logical line) |
| **`k`** **`^P`** | Up |
| **`l`** **space** | Right |
| **`w` `b` `e`** | Word forward / backward / end of word |
| **`W` `B` `E`** | WORD (blank-delimited) motions |
| **`0`** | Start of line |
| **`^`** | First non-blank on line |
| **`$`** | End of line |
| **`\|` *n*** | Column *n* |
| **`G`** *n* | Go to line *n* (default: last line) |
| **`H` `M` `L`** | Top / middle / bottom screen line |
| **`+`** **`^M`** | Next line, first non-blank |
| **`-`** | Previous line, first non-blank |
| **`%`** | Matching bracket |
| **`f` `F` `t` `T`** *char* | Find character forward / backward / before / after |
| **`;` `,`** | Repeat / reverse last **`f` `F` `t` `T`** |
| **`(` `)`** | Sentence backward / forward |
| **`{` `}`** | Paragraph backward / forward |
| **`[[` `]]`** | Section backward / forward |
| **`` ` `` `'`** *mark* | To mark (exact / line) |
| **`_`** | First non-blank (count-1 lines down) |

### Scrolling

| Key | Action |
|-----|--------|
| **`^F`** | Page forward |
| **`^B`** | Page backward |
| **`^D`** | Half page down |
| **`^U`** | Half page up |
| **`^E`** | Scroll down one line |
| **`^Y`** | Scroll up one line |
| **`z`** *type* | Reposition screen (**`z.`** **`z-`** **`z^M`**, etc.) |

### Search

| Key | Action |
|-----|--------|
| **`/`** *pat* | Search forward |
| **`?`** *pat* | Search backward |
| **`n`** | Repeat search |
| **`N`** | Repeat search, opposite direction |
| **`^A`** | Search for word under cursor |
| **`&`** | Repeat last substitute |

### Editing operators

| Key | Action |
|-----|--------|
| **`d`** *motion* | Delete |
| **`c`** *motion* | Change (delete, then insert) |
| **`y`** *motion* | Yank |
| **`>`** **`<`** *motion* | Shift lines right / left |
| **`~`** | Toggle the case of the character (with a count, of several); takes a *motion* with **`:set tildeop`** |
| **`!`** *motion* *cmd* | Filter through shell |
| **`dd` `cc` `yy`** | Line delete / change / yank |
| **`D` `C`** | Delete / change to end of line |
| **`Y`** | Yank the whole line (as **`yy`**) |
| **`x` `X`** | Delete char under / before cursor |
| **`s` `S`** | Substitute character(s) / whole line |
| **`r`** *char* | Replace character |
| **`R`** | Enter replace mode |
| **`J`** | Join lines |
| **`p` `P`** | Put after / before cursor |
| **`u`** | Undo |
| **`U`** | Undo all changes on current line |
| **`.`** | Repeat last change |
| **`@`** *reg* | Execute register as vi commands |

### Insert entry

| Key | Action |
|-----|--------|
| **`i` `a`** | Insert before / after cursor |
| **`I` `A`** | Insert at first non-blank / end of line |
| **`o` `O`** | Open line below / above |

### Other

| Key | Action |
|-----|--------|
| **`:`** | Ex command line |
| **`m`** *a-z* | Set mark |
| **`#`** **`#+`** **`#-`** | Increment / decrement number at cursor |
| **`^G`** | File information |
| **`^^`** | Alternate file |
| **`^]`** **`^T`** | Tag push / pop (ctags) |
| **`gr`** **`gc`** **`gi`** **`gd`** **`gn`** **`gp`** | govi only, with **`:set gopls`**: [Go code navigation](GOVI-ENHANCEMENTS.md#go-code-navigation) |
| **`Q`** | Ex (line) mode (also **`^\`**) |
| **`^W`** | Next split screen |
| **`^C`** | Interrupt a command |
| **`ZZ`** | Write if modified and quit |
| **`^L` `^R`** | Repaint (terminal; GUI repaints automatically) |
| **`^Z`** | Suspend editor (Unix terminal only) |

### Insert-mode keys

| Key | Action |
|-----|--------|
| **Esc** | End insert |
| **`^H`** erase | Delete previous character |
| **`^W`** | Delete previous word |
| **`^U`** | Erase the input typed on this line; at the start of a typed line, back up onto the previous one (never past where the insert began) |
| **`^V`** | Quote next character |
| **`^D` `^T`** | Shift the indent left / right |
| **`^X`** *hex* | Insert a character by its hex code. In govi that is a Unicode code point of up to 6 digits: [Entering Unicode characters](GOVI-ENHANCEMENTS.md#entering-unicode-characters) |
| **`^@`** (NUL) | Replay previous insertion |
| **`^Z`** | Inserted literally, as in nvi (suspend from command mode) |

With **`autoindent`** (**`:set ai`**), new lines inherit the current line's
leading whitespace.

Text pasted in insert mode goes in exactly as it was copied, where nvi reads
it as typed keys: see [Pasting](GOVI-ENHANCEMENTS.md#pasting).

---

## Ex commands

Ex commands are entered on the **`:`** line or in **ex (Q)** mode. Many accept a
**line address** before the command:

| Address | Meaning |
|---------|---------|
| **`.`** | Current line |
| **`$`** | Last line |
| **`%`** | Entire file |
| **`'a`** | Line with mark *a* |
| **`/pat/`** | Next line matching *pat* |
| **`10`** | Line 10 |
| **`10,20`** | Lines 10 through 20 |
| **`.,$`** | Current line through end |

On the colon line, **Tab** (the **`filec`** character) completes a file name:
see [File-name completion](GOVI-ENHANCEMENTS.md#file-name-completion).
A space in a file name is typed `\ `: `:e my\ file.txt`.

### Buffer and file

| Command | Summary |
|---------|---------|
| **`:write`** **`[:range] w[rite][!] [file]`** | Write buffer (or range) to file |
| **`:write !cmd`** **`[:range] w[rite] !cmd`** | Pipe the lines (default whole file) to a shell command's input; buffer unchanged |
| **`:wq`** | Write and quit |
| **`:xit`** | Write if modified and quit |
| **`:quit`** **`:q[uit][!]`** | Quit |
| **`:read`** **`:[line] r[ead] file`** | Read file after line |
| **`:read !cmd`** **`:[line] r[ead] !cmd`** | Insert a shell command's output after the line (the command reads the terminal) |
| **`:edit`** **`:e[dit][!] [file]`** | Edit a file |
| **`:file`** **`:f[ile] [name]`** | Show or set the buffer name |
| **`:args`** | Display the argument list |
| **`:next`** **`:n[ext][!] [file ...]`** | Edit the next file in args, or a new list of files |
| **`:wn`** **`[:range] wn[!] [file]`** | Write, and edit the next file |
| **`:previous`** **`:prev[ious][!]`** | Edit previous file |
| **`:Next`** **`:N[ext][!] [file ...]`** | Edit the next file in a new split screen |
| **`:rewind`** **`:rew[ind][!]`** | Edit first file in args |
| **`:cd`** **`:cd[!] [directory]`** | Change the current directory (also **`:chd[ir]`**) |

### Line editing

| Command | Summary |
|---------|---------|
| **`:undo`** **`:u[ndo]`** | Undo the last change |
| **`:delete`** **`[:range] d[elete] [buffer]`** | Delete lines |
| **`:yank`** **`[:range] y[ank] [buffer]`** | Yank lines to register |
| **`:put`** **`:[line] pu[t] [buffer]`** | Put buffer after line |
| **`:copy`** **`[:range] co[py] address`** | Copy lines |
| **`:t`** **`[:range] t address`** | Copy lines (synonym) |
| **`:move`** **`[:range] m[ove] address`** | Move lines |
| **`:join`** **`[:range] j[oin]`** | Join lines |
| **`:<`** **`[:range] < [count]`** | Shift left |
| **`:>`** **`[:range] > [count]`** | Shift right |
| **`:substitute`** **`[:range] s/pat/repl/[flags]`** | Substitute (see below) |
| **`:&`** | Repeat last substitute |
| **`:global`** **`[:range] g/pat/ cmds`** | Execute on matching lines |
| **`:vglobal`** **`[:range] v/pat/ cmds`** | Execute on non-matching lines |
| **`:append`** **`:[line] a[ppend]`** | Append text after line |
| **`:insert`** **`:[line] i[nsert]`** | Insert text before line |
| **`:change`** **`[:range] c[hange]`** | Change lines |
| **`:mark`** **`:[line] ma[rk] a`** | Set mark *a* (also **`:k a`**) |
| **`:@`** **`:@ [buffer]`** | Execute a buffer (also **`:*`**) |

### Display

| Command | Summary |
|---------|---------|
| **`:print`** **`[:range] p[rint]`** | Print lines |
| **`:number`** **`[:range] nu[mber]`** | Print with line numbers (also **`:#`**) |
| **`:list`** **`[:range] l[ist]`** | Print with visible characters |
| **`:z`** **`:[line] z [type] [count]`** | Print a window of lines |
| **`:=`** **`:[line]=`** | Display line number |

### Options, maps, abbreviations

| Command | Summary |
|---------|---------|
| **`:set`** **`[:se[t] [option[=value]] ...]`** | Show or set options |
| **`:map`** **`:map[!] lhs rhs`** | Map keys in command mode (**`:map!`**: in text input). Type a control key after **`^V`**: `^` and a letter are two keys, as in nvi. Alone, list the maps; the cursor and editing keys, which are maps in nvi, are not in the list |
| **`:unmap`** **`:unm[ap][!] lhs`** | Unmap keys |
| **`:abbreviate`** **`:ab[breviate] lhs rhs`** | Define abbreviation |
| **`:unabbreviate`** **`:una[bbreviate] lhs`** | Remove abbreviation |
| **`:source`** **`:so[urce] file`** | Read and execute ex commands from a file |
| **`:mkexrc`** **`:mk[exrc][!] file`** | Write the current settings to a file |

### Shell and recovery

| Command | Summary |
|---------|---------|
| **`:[range] !cmd`** **`:!cmd`** | Filter lines through shell / run shell command (on the terminal) |
| **`:shell`** **`:sh[ell]`** | Run an interactive shell |
| **`:preserve`** **`:pre[serve]`** | Flush recovery file |
| **`:recover`** **`:rec[over][!] file`** | Recover *file* (**`%`** for the current one). In govi, also the path of a recovery file |
| **`:suspend`** **`:su[spend][!]`** | Suspend session (terminal) |
| **`:stop`** **`:st[op][!]`** | Same as **`:suspend`** |
| **`:gui`** [**`front`** \| **`new`** \| **`pick`**] | govi only. Move this session into **GoVi.app**: [Moving a terminal session into the app](GOVI-THE-MAC-APP.md#moving-a-terminal-session-into-the-app) |

### Screens (split windows)

| Command | Summary |
|---------|---------|
| **`:vsplit`** **`:vs[plit] [file]`** | Split into a new screen |
| **`:bg`** / **`:fg`** | Background / foreground a screen |
| **`:resize`** **`:res[ize] [+/-]n`** | Grow or shrink the current split; without a sign, set its height to *n* rows |
| **`:vresize`** **`:vr[esize] [+/-]n`** | govi only. The same for the width of a **`:vsplit`** screen: [Resizing side-by-side screens](GOVI-ENHANCEMENTS.md#resizing-side-by-side-screens) |

In vi mode, **`^W`** switches to the next screen. A **capitalized** ex command
(**`:Edit`**, **`:Next`**, **`:Tag`**, …) opens its target in a new split screen.

### Tags and cscope

| Command | Summary |
|---------|---------|
| **`:tag`** **`:ta[g] tag`** | Jump to a ctags tag (**`^]`** jumps to the word under the cursor) |
| **`:tagpop`** **`:tagp[op]`** | Pop the tag stack (**`^T`**) |
| **`:tagnext`** **`:tagn[ext]`** / **`:tagprev`** | Next / previous match for the current tag. **`:tn`** / **`:tp`** are short for them (govi only) |
| **`:tagtop`** **`:tagt[op]`** | Pop the entire tag stack |
| **`:display tags`** | Show the tag stack (also **`:display buffers`** / **`screens`** / **`connections`**) |
| **`:cscope`** **`:cs[cope] cmd`** | cscope connections and queries: add / find / reset / kill / help |
| **`:gopls`**, **`:gr`** **`:gc`** **`:gi`** **`:gd`** | govi only. Definitions, references, callers and implementations in Go code, through gopls: [Go code navigation](GOVI-ENHANCEMENTS.md#go-code-navigation) |

### Misc

| Command | Summary |
|---------|---------|
| **`:visual`** **`:vi[sual]`** | Return to vi mode from ex mode |
| **`:help`** **`:he[lp]`** | Help pointers |
| **`:exusage`** **`:exu[sage] [command]`** | Ex command usage |
| **`:viusage`** **`:viu[sage] [key]`** | Vi key usage |
| **`:version`** **`:ve[rsion]`** | Version |

### Substitute

```
:[range] s/pattern/replacement/[flags]
```

| Flag | Meaning |
|------|---------|
| **`g`** | Global — all matches on each line (default: first only) |
| **`c`** | Confirm each replacement |
| **`r`** | Use the last search pattern (**`:s`** without a pattern, and **`:&`**) |

A count of lines, and **`#`**, **`l`** or **`p`** to print the last line changed, may
follow the flags.

Replacement text supports **`&`** (matched text), **`~`** (previous replacement),
and **`\1`–`\9`** (parenthesized submatches). Case toggles **`\u` `\l` `\U` `\L` `\E`**
work as in nvi. For a line break in the replacement, type **`^V`** and then Enter;
**`\n`** there is a plain `n`.

---

## Options (`:set`)

Type **`:set`** to see options that differ from defaults. **`:set all`** lists
every option. Boolean options: **`:set option`** / **`:set nooption`**. Query:
**`:set option?`**. Unique prefixes work (e.g. **`:set tabs=4`** sets **`tabstop`**), except for
govi's own options, which need the full name.

### Options that affect editing

| Option | Abbr | Default | Effect |
|--------|------|---------|--------|
| **autoindent** | ai | off | Carry leading whitespace on new lines |
| **ignorecase** | ic | off | Case-insensitive search/substitute |
| **magic** | | on | Regex metacharacters in patterns |
| **wrapscan** | ws | on | Searches wrap around the file |
| **tabstop** | ts | 8 | Tab width (display and indent) |
| **shiftwidth** | sw | 8 | Indent step for **`<` `>`** and **`^T`/`^D`** |
| **cedit** | | | A key that opens the history of **`:`** commands in a small window at the **`:`** prompt: edit it with **`vi`** commands, **`<CR>`** runs the line under the cursor, **`:q`** closes the window. The history begins when **cedit** is set. In govi the key also works at the **`/`** and **`?`** prompts: [A history of searches](GOVI-ENHANCEMENTS.md#a-history-of-searches). Example: **`:set cedit=^E`**, with **`^E`** typed as **`^V^E`** |
| **comment** | | off | Start past a comment at the top of the file, such as a license: on the first line after a **`#`** or **`//`** comment, or on the line that ends a **`/* */`** one. A file edited before still opens where you left it |
| **flash** | | on | A bell flashes the screen; with **`:set noflash`**, or if the terminal cannot flash, it beeps. Inside tmux govi always beeps, as tmux does not pass the flash on |
| **tildeop** | | off | **`~`** takes a motion |
| **number** | nu | off | Line number gutter |
| **list** | | off | Show tabs as **`^I`**, ends with **`$`**, controls visible |
| **showmatch** | sm | off | Briefly flash matching bracket (see **matchtime**) |
| **matchtime** | | 7 | Showmatch flash duration (tenths of a second) |
| **ruler** | | off | Line,column ruler on the status line (when no message) |
| **showmode** | smd | off | Mode indicator on the status line (**Command**, **Insert**, …); **\*** when modified |
| **tags** | tag | tags | ctags file path |
| **path** | | | Directories, separated by **`:`**, searched for a file to edit whose name is not found in the current directory (**`:e`**, **`:n`**, file arguments, tags; not **`:r`**). A name starting with **`/`**, **`./`** or **`../`** is not searched for, and **`~`** is not expanded |
| **shell** | sh | `$SHELL` | Shell for **`!`** and **`:shell`** (from `$SHELL`; **`/bin/sh`** if unset) |
| **filec** | | tab | File-name completion trigger on the colon line; empty disables |
| **readonly** | ro | off | Treat buffer as read-only |
| **windowname** | | off | Show the file name in the terminal window's title. The old title comes back on exit, and during **`^Z`**, **`:sh`** and **`Q`**, if the terminal can save titles (xterm and most others can). GoVi.app's title bar always shows the name |
| **exrc** | ex | off | Read **`.exrc`** in the current directory at startup |
| **recdir** | | /var/tmp/vi.recover | Recovery file directory |
| **scroll** | scr | half the window | Lines shown by the ex command **`^D`**. As in nvi, **`^D`/`^U`** in vi do not use it: they scroll half the window, or the last count given to them |
| **sections** | sect | NHSHH… | nroff section macros (two-character groups) where **`[[` `]]`** stop, besides **`{`** and ^L lines; **`{` `}`** stop at them too |
| **paragraphs** | para | IPLPPPQPP… | nroff paragraph macros (two-character groups) where **`{` `}`** stop, besides blank and ^L lines |

govi has 13 options of its own, among them **bangcapture**, **fixeol**,
**gopls**, **unicode** and **writecopy**, and the ones that set GoVi.app's
colors, selection mode and tooltips. The
[New options](GOVI-ENHANCEMENTS.md#odds-and-ends) table lists them, with the
section that explains each.

The table above is a selection. govi accepts all of nvi's options, and
**`:set all`** lists the ones that nvi's does. Many are inert in govi — they
exist for compatibility, so that an existing `.exrc` can be read, but do not
change behavior. See
[`docs/parity.md`](docs/parity.md) for the full parity matrix.

---

## Startup files

Unless you pass **`-n`**, or run an ex script (**`-s`**, or ex with its input
redirected), startup ex commands are read **before** the file to edit is opened,
in this order:

1. **`/etc/vi.exrc`** (must be owned by root or you)
2. **`NEXINIT`** or **`EXINIT`** environment variable (if set, even to an empty
   value, home startup is skipped; an empty `NEXINIT` also skips `EXINIT`)
3. **`$HOME/.nexrc`**, or **`$HOME/.exrc`** if `.nexrc` is missing
4. **`./.nexrc`** or **`./.exrc`** in the current directory — only if **`:set exrc`**
   is in effect (from an earlier startup file or default), and not when it is the
   home file itself (started in `$HOME`)

Startup files contain **ex** commands, not vi keystrokes. Unsafe startup files
(group-writable or not owned by you) are rejected. As in nvi, a startup command
that edits a file (`:e file`, `:n file`, `:tag name`) makes it the first file, with
the command-line files after it; a `:!` command, or `set lisp` ("The lisp option
is not implemented"), makes the terminal ask for Enter before the first screen.

**GoVi.app** follows the same rules when a tab is created. Application **Settings**
defaults for foreground/background are applied first; startup files and **`:set`**
can override them per tab.

Example **`~/.nexrc`**:

```
set autoindent
set shiftwidth=4
set tabstop=4
set background=wheat
```

---

## Registers and marks

| Registers | Use |
|-----------|-----|
| **`a`–`z`** | Named yank/delete buffers |
| **`A`–`Z`** | Append to named buffer |
| **`1`–`9`** | Numbered delete buffers (shift on each delete of whole lines or across a line end) |
| **`"`** | Unnamed (last yank/delete) |

Marks **`a`–`z`** are set with **`ma`** and used with **`` `a ``** or **`'a`**.

---

## Crash recovery

While a file has unsaved changes, govi maintains a recovery file in the directory
named by the **`recdir`** option (default **`/var/tmp/vi.recover`**).

| Action | Command |
|--------|---------|
| List recoverable sessions | **`govi -r`** |
| Recover a file | **`govi -r filename`** |
| Force recovery sync | **`:preserve`** |
| Recover from inside the editor | **`:recover file`** |

Recovery files use govi's own format (not binary nvi recovery). The first
change is written to it at once, later ones every so often and whenever typing
pauses.

govi does more than nvi to keep your text. It makes a safety copy before each
write, it will not leave a file whose last write failed, it tells you when a
file you open has a recovery file, and it warns you when another program has
changed the file. These are described under
[Keeping your text safe](GOVI-ENHANCEMENTS.md#keeping-your-text-safe).

---

## Regular expressions

Searches (**`/`**, **`?`**) and the **`:s`** pattern use POSIX **Basic Regular
Expressions** (BRE), matched by a Go engine that follows the Henry Spencer
engine nvi uses. The ERE
metacharacters **`+`  `?`  `|`  `(`  `)`  `{`  `}`** are ordinary literals in a
BRE; the operator forms are backslash-escaped instead. `\t` and `\n` in a
pattern are the plain letters `t` and `n`, never tab/newline (use a bracket
collating name — below — to match a real tab).

| Pattern | Matches |
|---------|---------|
| **`.`** | any single character |
| **`*`** | zero or more of the preceding item |
| **`^`  `$`** | start / end of line |
| **`[...]`  `[^...]`** | bracket expression (any / none of the listed characters) |
| **`\(  \)`** | grouping; **`\1`**–**`\9`** backreference a group |
| **`\{n\}`  `\{n,\}`  `\{n,m\}`** | interval: exactly / at least / between n and m |
| **`\<`  `\>`** | start / end of word (also spelled `[[:<:]]` / `[[:>:]]`) |
| **`\.`  `\*`  `\[`** … | a backslash makes a metacharacter literal |

Case is honored unless **`:set ignorecase`** is on; **`:set nomagic`** demotes
`.` `*` `[` to literals unless backslash-escaped (as in nvi).

### Bracket expressions

Inside **`[...]`** a **`]`** is literal if it comes first (`[]ab]`), and a `-`
is literal if it comes first or last (`[-a]`, `[a-]`). Three POSIX-named forms
are also understood:

- **`[[:class:]]`** — a named character class. Accepted: `alpha`, `digit`,
  `alnum`, `upper`, `lower`, `space`, `blank`, `punct`, `cntrl`, `xdigit`,
  `print`, `graph`. Example: `[[:digit:]]` is any digit.
- **`[[.name.]]`** — a *collating element*: a symbolic name for one character.
- **`[[=name=]]`** — an *equivalence class*: in the C locale, the same as the
  named character itself.

A collating name is the readable way to put a hard-to-type character into a
pattern — for example **`[[.tab.]]`** matches a tab and **`[[.comma.]]`** a
`,`. A name also works as a range endpoint: `[[.space.]-[.tilde.]]` is every
printable ASCII character. A single character between the delimiters stands for
itself (`[[.-.]]` is a literal `-`); an unrecognized name is an error.

### Collating element names

`[[.name.]]` (and `[[=name=]]`) accept these names:

| Name(s) | Char | Name(s) | Char |
|---------|------|---------|------|
| `space` | (space) | `question-mark` | `?` |
| `exclamation-mark` | `!` | `commercial-at` | `@` |
| `quotation-mark` | `"` | `left-square-bracket` | `[` |
| `number-sign` | `#` | `backslash`, `reverse-solidus` | `\` |
| `dollar-sign` | `$` | `right-square-bracket` | `]` |
| `percent-sign` | `%` | `circumflex`, `circumflex-accent` | `^` |
| `ampersand` | `&` | `underscore`, `low-line` | `_` |
| `apostrophe` | `'` | `grave-accent` | `` ` `` |
| `left-parenthesis` | `(` | `left-brace`, `left-curly-bracket` | `{` |
| `right-parenthesis` | `)` | `vertical-line` | `\|` |
| `asterisk` | `*` | `right-brace`, `right-curly-bracket` | `}` |
| `plus-sign` | `+` | `tilde` | `~` |
| `comma` | `,` | `zero` … `nine` | `0`–`9` |
| `hyphen`, `hyphen-minus` | `-` | `colon` | `:` |
| `period`, `full-stop` | `.` | `semicolon` | `;` |
| `slash`, `solidus` | `/` | `less-than-sign` | `<` |
| `equals-sign` | `=` | `greater-than-sign` | `>` |

Control characters are named too, by their ASCII abbreviation and (where one
exists) a long form: `NUL`, `SOH`, `STX`, `ETX`, `EOT`, `ENQ`, `ACK`,
`BEL`/`alert`, `BS`/`backspace`, `HT`/`tab`, `LF`/`newline`, `VT`/`vertical-tab`,
`FF`/`form-feed`, `CR`/`carriage-return`, `SO`, `SI`, `DLE`, `DC1`–`DC4`, `NAK`,
`SYN`, `ETB`, `CAN`, `EM`, `SUB`, `ESC`, `IS4`/`FS`, `IS3`/`GS`, `IS2`/`RS`,
`IS1`/`US`, and `DEL`.

---

## Building and testing

```sh
make              # govi (on macOS, GoVi.app as well)
make test         # go test ./...
make clean        # remove build artifacts
```

---

## Other documents

- [`GOVI-ENHANCEMENTS.md`](GOVI-ENHANCEMENTS.md): what govi adds to nvi, and
  how to use each addition
- [`GOVI-THE-MAC-APP.md`](GOVI-THE-MAC-APP.md): the guide to GoVi.app
- [`GOVI-ON-THE-IPAD.md`](GOVI-ON-THE-IPAD.md): the guide to the iPad app
- [`gui/README.md`](gui/README.md) and
  [`gui/ios/README.md`](gui/ios/README.md): how the Mac and iPad apps are
  built, and how they are put together
- [`docs/parity.md`](docs/parity.md): every nvi command and option, and
  whether govi matches it
- [`docs/nvi.md`](docs/nvi.md): the nvi manual
- [`NOTES.md`](NOTES.md): the architecture, and the boundary between the
  editor engine and a front end

---

## Limitations

govi aims for nvi-compatible editing, not a byte-for-byte clone of every nvi
feature. Notable gaps:

- Text is taken to be **UTF-8**; other encodings are not converted. Bytes that
  are not valid UTF-8 are kept as they are and shown as `\xNN`
- **Suspend** (**`^Z`**, **`:suspend`**) — Unix terminal only; not in GoVi.app
- Some legacy options are **settable but inert**. Most are in nvi too, but
  **mesg**, **msgcat**, **print** and **term** do something there (see
  [`docs/parity.md`](docs/parity.md))
- **`foreground`** / **`background`** colors — **GoVi.app** only

For day-to-day editing, the vi/ex command set above is fully usable in all of the
front ends.

---

## Acknowledgements

**govi** is inspired by BSD **nvi** — the 4.4BSD **ex**/**vi** implementation and
reference manual by **Keith Bostic** (University of California, Berkeley). The
editor semantics, command set, and much of the documentation lineage trace to
that work and to **The Regents of the University of California**.

As in [`docs/nvi.md`](docs/nvi.md), credit also belongs to the people who built
the historic **ex**/**vi** line and **nvi** itself, including **Bruce Englar**,
**Peter Kessler**, **Bill Joy**, **Mark Horton**, **Steve Kirkendall**,
**Henry Spencer**, **Ken Arnold**, **Elan Amir**, **George Neville-Neil**,
**Sven Verdoolaege**, and **Rob Mayoff**.

The **govi** program has been written mainly by
[Claude Code](https://claude.com/product/claude-code) and
[Grok Build](https://x.ai).

---

## License

GoVi is distributed under the 3-clause BSD license; see [`LICENSE`](LICENSE).

Parts of GoVi are ported from **nvi**, and [`docs/nvi.md`](docs/nvi.md) is nvi's
own manual. Those are covered by nvi's license, in [`LICENSE.nvi`](LICENSE.nvi).
The regular expression engine follows the library by **Henry Spencer** that nvi
includes; its notice is in the same file.

The binaries also include Go and several Go packages. Their licenses are in
[`THIRD_PARTY_LICENSES`](THIRD_PARTY_LICENSES), which
`scripts/third-party-licenses.sh` regenerates when a dependency changes.
