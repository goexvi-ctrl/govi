<img src="icon.png" alt="GoVi Icon" width="128">

# GoVi

GoVi is a reimplementation of Keith Bostic's nvi, written in Go, with parts ported
directly from nvi's C source. Not vim, not a "vi-like" — nvi specifically, down
to the ex semantics and the `.exrc` security rules. The same editor core drives
two front ends: a terminal editor (`govi`) and a native macOS app (`GoVi.app`).

If you already know vi, you already know GoVi. That's the whole point. `h j k l`,
operators and motions, `:` for ex commands, `Q` to drop into the ex line editor.
Your fingers won't notice the difference.

## A note on how this got built

Full disclosure, because it's the interesting part: GoVi is less than two weeks old
and it started as an experiment in how far Claude (and Grok) can be driven to write
a genuinely hard piece of software. nvi is a hard target — crash recovery, 73
`:set` options, regex substitution, register and mark handling — so it made a good
test.

To keep it honest I didn't eyeball the output. I had Claude build a headless
virtual terminal — a screen that lives entirely in memory and is never drawn — and
then ran *real nvi* and GoVi inside it side by side, feeding both the same
keystrokes and diffing the resulting screens cell for cell. So where GoVi claims
parity, that parity is measured against the actual editor, not against my memory of
it.

I've been impressed with how well it worked. Make of that what you will.

## What it can do

- vi command mode: motions, operators, counts, search
- ex mode (`Q`), with the substitute command and its flags
- insert / replace / colon modes
- marks and registers
- split screens — `^W`, `:vsplit`, `:bg` / `:fg`, `:resize`, `:vresize`
- tags and cscope — `:tag`, `^]`, `:cscope`
- crash recovery (`govi -r`)
- `.nexrc` / `.exrc` startup files, following nvi's security model
- 87 `:set` options (76 of nvi's and 11 of govi's own) — `autoindent`,
  `tabstop`, `shiftwidth`, `number`, `list`, and the rest (a lot of them exist
  purely for compatibility, same as in nvi)
- built-in help: `:help`, `:viusage`, `:exusage`, `:version`

The macOS app adds tabbed windows, spell checking, international input, color,
and hover tooltips for words you define.

There is also an experimental **iPad app** (`gui/ios`): the same engine in a
UIKit document-browser host that opens and edits files in place from the Files
app. See `gui/ios/README.md`.

## What it can't (yet)

The honest list:

- UTF-8 text only
- `^Z` suspend works in the terminal, not in the app
- some legacy `:set` options are accepted but inert (same as nvi)

The chapters below are the reference: install, command-line flags, the full command
and option tables, the macOS app, and crash recovery.

---

## Requirements

- **Go 1.25 or newer** to build either frontend.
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

The quickest way to get **GoVi** is a prebuilt release. Download the latest
`GoVi-<version>-macos-universal.dmg` (Intel + Apple Silicon, macOS 13+) from the
[releases page](https://github.com/goexvi-ctrl/govi/releases) and open it. Drag
**GoVi.app** onto the **Applications** shortcut, and copy the bundled **`govi`**
terminal tool onto your `PATH`:

```sh
cp "/Volumes/GoVi "*/govi /usr/local/bin/   # or ~/bin
```

The release is signed with a Developer ID and notarized by Apple, so it opens
normally -- no quarantine workaround needed.

**Launch GoVi.app once from the Finder after installing it** (double-click it in
**Applications**). The first launch registers the app's **`govi://`** URL scheme
with macOS Launch Services, which is how **`govi -g`** reaches it; until it has run
once, `govi -g` has no registered app to open.

Or build it from source:

```sh
make              # builds govi and gui/build/GoVi.app
./govi -g file    # open in GoVi.app (creates the file if missing)
```

Or double-click **GoVi.app**. Use it like vi: **`i`**, **Esc**, **`:w`**, **`:q`**, **`dd`**,
**`/pattern`**, and the rest.

Install to `~/bin`:

```sh
make install      # installs ~/bin/govi and ~/bin/GoVi.app
```

---

## Command-line options (`govi`)

```
govi [-eFGglNnRSsv] [-c command] [-t tag] [-w size] [file ...]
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
| **`-l`** | Set the `showmatch` option (and `lisp`, which neither govi nor nvi implements; ex says so) |
| **`-N`** | Do not look for recovery files when opening files (govi extension; nvi never looks on open). **`-r`**, **`:recover`** and the writing of recovery files are unchanged. Terminal only: GoVi.app (**`-g`**/**`-G`**) always looks |
| **`-n`** | Do not read startup files or `EXINIT`/`NEXINIT` (govi extension; nvi has no such flag) |
| **`-R`** | Set the `readonly` option (also selected by invoking the binary as `goview`, `view`, or `nview`) |
| **`-r`** | List recoverable files (`govi -r`) or recover a named file (`govi -r file`) |
| **`-S`** | Set the `secure` option: shell access disabled |
| **`-s`** | **Ex batch mode**: run the ex commands on standard input headlessly (ex only, e.g. `goex -s file < script`; implied when stdin is not a terminal) |
| **`-t tag`** | Start editing at *tag* |
| **`-w size`** | Set the `window` option to *size* lines |
| **`file ...`** | Files to edit. With multiple files, **`:n`** / **`:prev`** move through the argument list |

With **`-g`**, `govi` does not locate the app bundle itself — it hands the files
to **GoVi.app** through macOS **Launch Services**.  Because it goes through the
**`govi://`** URL scheme, **GoVi.app must be registered with Launch Services
first.** Do this by opening **GoVi** from the finder.  Once this is done `govi -g`
will open that version of **GoVi**.

**`govi [-g]` with no file** opens a *temporary* buffer (backed by a `vi.XXXXXX`
file in the temp directory, like nvi), which is **deleted when govi exits**.
Because the temporary file is discarded, **`:wq`/`:x`/`ZZ`/`:q` warn
("File is a temporary; exit will discard modifications") instead of quitting** —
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
| **`:exusage cmd`** | Detailed usage for one ex command (e.g. **`:exusage substitute`**) |
| **`:viusage`** | List of vi keys (command and insert mode) |
| **`:viusage key`** | Detailed usage for one key (e.g. **`:viusage d`**) |
| **`:version`** | Editor version string |

These are the authoritative references; the summaries below match them.

---

## Vi command-mode keys

> **New to govi?** The reference tables in this and the next two sections mirror
> the built-in **`:viusage`** and **`:exusage`** help. To just start editing,
> follow [Quick start](#quick-start) above, then skip ahead to
> [Options](#options-set), [Startup files](#startup-files), and
> [GoVi.app](#goviapp-macos-gui) — and come back to these tables as a reference.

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
| **`~`** *motion* | Toggle case |
| **`!`** *motion* *cmd* | Filter through shell |
| **`dd` `cc` `yy`** | Line delete / change / yank |
| **`D` `C` `Y`** | Delete / change / yank to end of line |
| **`x` `X`** | Delete char under / before cursor |
| **`s` `S`** | Substitute character(s) / whole line |
| **`r`** *char* | Replace character |
| **`R`** | Enter replace mode |
| **`J`** | Join lines. With **`:set nofixeol`** (govi only), on the last line it removes the final newline |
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
| **`gr`** **`gc`** **`gi`** **`gd`** | govi only, with **`:set gopls`**. References, callers, implementations, definition of the Go name at the cursor; **`gn`** / **`gp`** next / previous |
| **`Q`** | Ex (line) mode |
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
| **`^D` `^T`** | Shift left / right (with autoindent) |
| **`^X`** *hex* | Insert a Unicode code point — up to 6 hex digits (2/4/6 for Latin-1 / BMP / astral); ends at 6 digits or a non-hex key. With **`nounicode`**, nvi's form: up to 2 digits, entering that byte |
| **`^@`** (NUL) | Replay previous insertion |
| **`^Z`** | Inserted literally, as in nvi (suspend from command mode) |

With **`autoindent`** (**`:set ai`**), new lines inherit the current line's
leading whitespace.

Text **pasted in insert mode** goes in exactly as it was copied: `autoindent`,
`wrapmargin`, `wraplen`, `showmatch`, abbreviations and **`:map!`** leave it
alone, and control characters in it are inserted, not obeyed. There is nothing
to set. In a terminal this needs bracketed paste, which nearly all have. A
paste in command mode or on the **`:`** line still runs as if typed, but a
pasted tab never completes a file name. nvi reads every paste as typed keys.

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

On the colon line, press **Tab** (the **`filec`** character) to complete the file
name before the cursor, in every command that takes one: **`:edit`**,
**`:next`**, **`:vsplit`** and the rest, their new-screen forms such as
**`:E`**, the writes, **`:read`**, **`:source`**, **`:cd`**, **`:cscope add`**,
and shell commands after **`!`**. **`:fg`** completes the names of background
screens. A unique match fills in (a directory gains a trailing **`/`**); several
are listed, and the name grows as far as they agree. Anywhere else, as in
**`:s/a/<Tab>/`** or a search, Tab is a tab; type **`^V`** before it to put one in
a file name or a shell command.

### Buffer and file

| Command | Summary |
|---------|---------|
| **`:write`** **`[:range] w[rite][!] [file]`** | Write buffer (or range) to file |
| **`:write !cmd`** **`[:range] w[rite] !cmd`** | Pipe the lines (default whole file) to a shell command's input; buffer unchanged |
| **`:wq`** | Write and quit |
| **`:xit`** | Write if modified and quit |
| **`:quit`** **`[:range] q[uit][!]`** | Quit |
| **`:read`** **`:[line] r[ead] file`** | Read file after line |
| **`:read !cmd`** **`:[line] r[ead] !cmd`** | Insert a shell command's output after the line (the command reads the terminal; see **bangcapture**) |
| **`:edit`** **`:e[dit][!] [file]`** | Edit a file |
| **`:file`** **`:f[ile] [name]`** | Show or set the buffer name |
| **`:args`** | Display the argument list |
| **`:next`** **`:n[ext][!] [file]`** | Edit next file in args |
| **`:previous`** **`:prev[ious][!]`** | Edit previous file |
| **`:Next`** | Same as **`:previous`** |
| **`:rewind`** **`:rew[ind][!]`** | Edit first file in args |

### Line editing

| Command | Summary |
|---------|---------|
| **`:delete`** **`[:range] d[elete] [buffer]`** | Delete lines |
| **`:yank`** **`[:range] y[ank] [buffer]`** | Yank lines to register |
| **`:put`** **`:[line] pu[t] [buffer]`** | Put buffer after line |
| **`:copy`** **`[:range] co[py] [buffer] address`** | Copy lines |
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

### Display

| Command | Summary |
|---------|---------|
| **`:print`** **`[:range] p[rint]`** | Print lines |
| **`:number`** **`[:range] n[umber]`** | Print with line numbers |
| **`:list`** **`[:range] l[ist]`** | Print with visible characters |
| **`:=`** **`:[line]=`** | Display line number |

### Options, maps, abbreviations

| Command | Summary |
|---------|---------|
| **`:set`** **`[:se[t] [option[=value]] ...]`** | Show or set options |
| **`:map`** **`:map[!] lhs rhs`** | Map keys in command mode |
| **`:unmap`** **`:unm[ap][!] lhs`** | Unmap keys |
| **`:abbreviate`** **`:ab[breviate] lhs rhs`** | Define abbreviation |
| **`:unabbreviate`** **`:una[bbreviate] lhs`** | Remove abbreviation |
| **`:source`** **`:so[urce] file`** | Read and execute ex commands from a file |

### Shell and recovery

| Command | Summary |
|---------|---------|
| **`:[range] !cmd`** **`:!cmd`** | Filter lines through shell / run shell command (on the terminal; see **bangcapture**) |
| **`:shell`** **`:sh[ell]`** | Run an interactive shell |
| **`:preserve`** **`:pre[serve]`** | Flush recovery file |
| **`:recover`** **`:rec[over] [file]`** | Recover from recovery directory |
| **`:suspend`** **`:su[spend][!]`** | Suspend session (terminal) |
| **`:stop`** **`:st[op][!]`** | Same as **`:suspend`** |
| **`:gui`** [**`front`** \| **`new`** \| **`pick`**] | Move this session into **GoVi.app** — see [Switching a terminal session to the GUI](#switching-a-terminal-session-to-the-gui) |

### Screens (split windows)

| Command | Summary |
|---------|---------|
| **`:vsplit`** **`:vs[plit] [file]`** | Split into a new screen |
| **`:bg`** / **`:fg`** | Background / foreground a screen |
| **`:resize`** **`:res[ize] [+/-]n`** | Grow or shrink the current split; without a sign, set its height to *n* rows |
| **`:vresize`** **`:vr[esize] [+/-]n`** | govi only. Widen or narrow the current **`:vsplit`** screen; without a sign, set its width to *n* columns (at least 20) |

In vi mode, **`^W`** switches to the next screen. A **capitalized** ex command
(**`:Edit`**, **`:Next`**, **`:Tag`**, …) opens its target in a new split screen.

### Tags and cscope

| Command | Summary |
|---------|---------|
| **`:tag`** **`:ta[g] tag`** | Jump to a ctags tag (**`^]`** jumps to the word under the cursor; in a Go file with **`:set gopls`**, to its definition) |
| **`:tagpop`** **`:tagp[op]`** | Pop the tag stack (**`^T`**) |
| **`:tagnext`** **`:tagn[ext]`** / **`:tagprev`** | Next / previous match for the current tag. **`:tn`** / **`:tp`** are short for them (govi only) |
| **`:tagtop`** **`:tagt[op]`** | Pop the entire tag stack |
| **`:display tags`** | Show the tag stack (also **`:display buffers`** / **`screens`** / **`connections`**) |
| **`:cscope`** **`:cs[cope] cmd`** | cscope connections and queries: add / find / reset / kill / help |
| **`:gopls r`** / **`c`** / **`i`** / **`d`** | govi only. Go to the references, callers, implementations or definition of the Go name at the cursor, as [gopls](https://go.dev/gopls) finds them; **`:tagnext`** goes to the next one and **`^T`** returns. **`:Gopls`** opens a new screen |
| **`:gr`** / **`:gc`** / **`:gi`** / **`:gd`** | govi only, with **`:set gopls`**. Short for **`:gopls r`** / **`c`** / **`i`** / **`d`**; **`:Gr`** and so on open a new screen. In vi mode, **`gr`** **`gc`** **`gi`** **`gd`** do the same without the **`:`**, **`gn`** / **`gp`** go to the next / previous result and **`^T`** returns |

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
| **`c`** | Confirm each replacement (when supported) |

Replacement text supports **`&`** (matched text), **`~`** (previous replacement),
and **`\1`–`\9`** (parenthesized submatches). Case toggles **`\u` `\l` `\U` `\L` `\E`**
and **`\n`** (newline) work as in nvi.

---

## Options (`:set`)

Type **`:set`** to see options that differ from defaults. **`:set all`** lists
every option. Boolean options: **`:set option`** / **`:set nooption`**. Query:
**`:set option?`**. Unique prefixes work (e.g. **`:set tabs=4`** sets **`tabstop`**).

### Options that affect editing

| Option | Abbr | Default | Effect |
|--------|------|---------|--------|
| **autoindent** | ai | off | Carry leading whitespace on new lines |
| **ignorecase** | ic | off | Case-insensitive search/substitute |
| **magic** | | on | Regex metacharacters in patterns |
| **wrapscan** | ws | on | Searches wrap around the file |
| **tabstop** | ts | 8 | Tab width (display and indent) |
| **shiftwidth** | sw | 8 | Indent step for **`<` `>`** and **`^T`/`^D`** |
| **cedit** | | | A key that opens the history of **`:`** commands in a small window at the **`:`** prompt: edit it with **`vi`** commands, **`<CR>`** runs the line under the cursor, **`:q`** closes the window. In govi it opens the history of searches at the **`/`** and **`?`** prompts too, also after an operator (**`d/`**), unless the key is **`<Esc>`**, which runs a search. The histories begin when **cedit** is set. Example: **`:set cedit=^E`**, with **`^E`** typed as **`^V^E`** |
| **comment** | | off | Start past a comment at the top of the file, such as a license: on the first line after a **`#`** or **`//`** comment, or on the line that ends a **`/* */`** one. A file edited before still opens where you left it |
| **flash** | | on | A bell flashes the screen; with **`:set noflash`**, or if the terminal cannot flash, it beeps. Inside tmux govi always beeps, as tmux does not pass the flash on |
| **tildeop** | | off | **`~`** takes a motion |
| **number** | nu | off | Line number gutter |
| **list** | | off | Show tabs as **`^I`**, ends with **`$`**, controls visible |
| **showmatch** | sm | off | Briefly flash matching bracket (see **matchtime**) |
| **matchtime** | | 7 | Showmatch flash duration (tenths of a second) |
| **ruler** | | off | Line,column ruler on the status line (when no message) |
| **showmode** | smd | off | Mode indicator on the status line (**Command**, **Insert**, …); **\*** when modified |
| **tags** | | tags | ctags file path |
| **gopls** | | off | govi only. **`^]`** in a **`.go`** file asks [gopls](https://go.dev/gopls), the Go language server, where the name under the cursor is defined, in place of looking it up in the tags files; **`^T`** returns. It also turns on **`gr`** **`gc`** **`gi`** **`gd`** **`gn`** **`gp`** and **`:gr`** **`:gc`** **`:gi`** **`:gd`** (see [Tags and cscope](#tags-and-cscope)). It sees changes not yet written. Install it with **`go install golang.org/x/tools/gopls@latest`**. The first **`^]`** starts it; it takes several hundred megabytes of memory until the editor quits or **`:set nogopls`** |
| **path** | | | Directories, separated by **`:`**, searched for a file to edit whose name is not found in the current directory (**`:e`**, **`:n`**, file arguments, tags; not **`:r`**). A name starting with **`/`**, **`./`** or **`../`** is not searched for, and **`~`** is not expanded |
| **shell** | sh | `$SHELL` | Shell for **`!`** and **`:shell`** (from `$SHELL`; **`/bin/sh`** if unset) |
| **bangcapture** | | off | govi only. Off, **`:!`** *cmd* runs on the terminal as in nvi: the editor leaves the full screen for the terminal's normal screen, the command reads and writes the terminal (so **`:!less f`** and **`:!read x`** work), and the continue prompt waits there (**`:`** runs another ex command). Off, **`:r !`** *cmd* also reads the terminal as in nvi (**`:r !read x; echo $x`** inserts what is typed), on the full screen. On, the output is captured and shown in the editor's output area over the screen, and **`:r !`** *cmd* gets an empty input. Always on in GoVi.app, which has no terminal to give: **`:set nobangcapture`** is refused there |
| **filec** | | tab | File-name completion trigger on the colon line; empty disables |
| **unicode** | | on | govi only. **`^X`** *hex* in text input (insert, **`R`**, the colon and search lines, ex mode) takes up to 6 hex digits and enters that Unicode code point (written as UTF-8). Off, it works as in nvi: at most 2 hex digits entering a byte, so **`^X414`** gives `A4`; a value of `80`–`ff` is that raw byte, written to the file as is and shown as `\xNN` |
| **inverseerrors** | | on | govi only. Error messages are shown in inverse video, as nvi shows them: on the status row, in the output area, in ex mode and on the terminal after **`:!`**. Off, they look like any other message |
| **readonly** | ro | off | Treat buffer as read-only |
| **windowname** | | off | Show the file name in the terminal window's title. The old title comes back on exit, and during **`^Z`**, **`:sh`** and **`Q`**, if the terminal can save titles (xterm and most others can). GoVi.app's title bar always shows the name |
| **exrc** | | off | Read **`.exrc`** in the current directory at startup |
| **recdir** | | /var/tmp/vi.recover | Recovery file directory |
| **fixeol** | | on | govi only. A write ends the file with a newline even if it had none, as in nvi. With **`:set nofixeol`** a last line that had no newline when the file was read is written without one. Add a line after it and both have one, as any line **`vi`** adds does; undo takes that back. To remove a final newline, use **`J`** or **`:join`** on the last line, or **`:$join`**. Other files, and new ones, keep theirs. It can be set after the file is opened, but before the first **`:w`**. Either way such a file shows **`[noeol]`** when it opens and with **`^G`** |
| **writecopy** | | 256 | govi only. A write goes into the file itself, as in nvi (a symbolic link stays a link; the file keeps its owner, mode and inode). Before it truncates an existing file, govi writes a safety copy of the text to the recovery directory, so that if the write fails or is cut short, **`vi -r`** *name* recovers it. **writecopy** is the largest text, in megabytes, that is copied; 0 turns the copy off. If the copy cannot be made the write is refused, and **`:w!`** writes without it |
| **scroll** | scr | — | Recognized, but **`^D`/`^U`** use a computed half-page (option not yet wired) |
| **sections** | sect | NHSHH… | nroff section macros (two-character groups) where **`[[` `]]`** stop, besides **`{`** and ^L lines; **`{` `}`** stop at them too |
| **paragraphs** | para | IPLPPPQPP… | nroff paragraph macros (two-character groups) where **`{` `}`** stop, besides blank and ^L lines |

### GoVi.app display options

These options are stored per tab in the engine. In **GoVi.app** they change the
text and background colors. In the terminal **`govi`** they are settable but do
not change the display.

| Option | Abbr | Values |
|--------|------|--------|
| **foreground** | fg | `#RGB`, `#RRGGBB`, or a color name (e.g. `wheat`, `cornflowerblue`); empty = system default |
| **background** | bg | Same as **foreground** |

Example: **`:set background=wheat foreground=#001122`**

Also GoVi.app-only, and inert in the terminal, are **mode** (whether a mouse
selection captures typed/pasted input) and the **tooltip** / **tooltipdelay** /
**tooltipfile** options — see [GoVi.app](#goviapp-macos-gui) for all four.

All other nvi options (73 total) are recognized and appear in **`:set all`**. Many
are inert in govi — they exist for compatibility but do not change behavior. See
[`docs/parity.md`](docs/parity.md) for the full parity matrix.

---

## Startup files

Unless you pass **`-s`** to **`govi`**, startup ex commands are read **before** the
file to edit is opened, in this order:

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
| **`1`–`9`** | Numbered delete buffers (shift on each delete) |
| **`"`** | Unnamed (last yank/delete) |
| **`.`** | Last change (for **`.`** repeat) |

Marks **`a`–`z`** are set with **`ma`** and used with **`` `a ``** or **`'a`**.

---

## Crash recovery

While a file has unsaved changes, govi maintains a recovery file in the directory
named by the **`recdir`** option (default **`/var/tmp/vi.recover`**).

**Writes.** A write goes into the file itself, as in nvi, so a symbolic link
stays a link and the file keeps its owner, mode and inode. Before it truncates
an existing file, govi first writes a safety copy of the text to `recdir` (also
when the buffer has no unsaved changes; for a write to another file, or from an
unnamed buffer, the copy is named for the file written). If the write fails or
is cut short (a full disk, a crash, a kill), **`govi -r`** *name* gets the text
back, and the failure message says so; that copy is kept, even after **`:q!`**,
until a later write of the whole buffer to that file succeeds. The **`writecopy`**
option sets the largest text, in megabytes, that is copied (default 256; 0 turns
the copy off). If the copy cannot be made the write is refused, saying why, and
**`:w!`** writes without it.

**After a failed write** (any write, of the whole buffer or a range, to this
file or another), **`:q`**, **`:e`**, **`:n`**, **`:prev`**, **`:rew`**, the
tag commands, **`^^`** and **`:recover`** refuse with "The last write of
*name* failed; write or use ! to override", even if the buffer had no changes;
**`:x`**, **`ZZ`** and **autowrite** write again. A later successful write of
the whole buffer clears this; **`!`** overrides it. nvi does neither (both are
govi additions).

| Action | Command |
|--------|---------|
| List recoverable sessions | **`govi -r`** |
| Recover a file | **`govi -r filename`** |
| Force recovery sync | **`:preserve`** |
| Recover from inside the editor | **`:recover [file]`** (*file* may also be the path of a recovery file, a govi extension) |

Recovery files use govi's own format (not binary nvi recovery). The GUI flushes
recovery data automatically after a short idle period.

Every user of the system shares the default `recdir`, so govi only looks at the
recovery files in it that you own; nvi takes any file it can write to. To recover
from another user's file, as root may want to, give **`:recover`** its path.

When govi opens a file, in the current screen or a new one, it also looks in
`recdir` for a recovery file for it and, if there is one, says "*file*:
recovery file exists; use :recover % to restore it" (a govi extension; nvi
looks only for `-r` and `:recover`). The look reads only the header of the
files named for that file (`recover.<name>.*`), so it is quick; if it still
runs for more than a second the message line says "Looking for recovery files; ^C to stop", and
**^C** stops it: the file opens, and the message says the search was
interrupted. This works at startup too (before the screen is up the message is
written on the terminal's line), in ex mode, and in GoVi.app (the message goes
in the window's subtitle). An ex batch script (`-s`) does not look, since it
shows no informative messages. A file another editor has locked is not looked
up either: the message says it is already locked and read-only. **`govi -N`**
turns the look off.

### When another program changes the file

As in nvi, **`:w`** refuses to write over a file that another program changed
since it was read or last written: "file modified more recently than this copy;
use ! to override". govi also tells you sooner (a govi extension): when you start
to edit a buffer with no unwritten changes, it looks at the file once, and says
"File changed on disk since it was read" if it changed. **`^G`** and **`:f`** say
"changed on disk" at any time. govi never reads the file again by itself; use
**`:e`** for that, or **`:e!`** once you have made changes you do not want.

---

## GoVi.app (macOS GUI)

### Switching a terminal session to the GUI

**`:gui`** hands the running terminal session to **GoVi.app** and exits the
terminal editor. It is a *move*, not a save-and-reopen: **nothing is written to
your files**. Unwritten changes travel with the session, so the app opens on the
buffer exactly as you left it — still modified, still yours to `:w` or throw
away. The app takes over the lock on the file, and if another program changed
the file while you were editing, `:w` in the app refuses to write over it, as it
would have in the terminal.

The session's files become the tabs of one window. You can say which:

| Command | Where the session goes |
|---------|------------------------|
| **`:gui front`** | Tabs of the front window, or a new window if none is open |
| **`:gui new`** | A new window |
| **`:gui pick`** | A new window, and then a list of the other windows asks whether to move it into one |
| **`:gui`** | **`front`** or **`new`**, as **Settings ▸ Open files in** says |

The words can be shortened (**`:gui n`**). In the list of **`:gui pick`**, selecting
a window brings it to the front so that you can see it; nothing moves yet. The
arrow keys, **Cmd-`** and a click on a window select too. **Return** moves the
session to the window selected, and **Escape** leaves it in its new window. The
list does not appear if no other window is open.

What comes across:

- every buffer — the split screens *and* anything `:bg` put away — one per tab
- the text of each modified buffer, along with its modified state
- the cursor, the part of the file on screen, and the file argument list (`:n`)
- **undo and redo history**, so `u` (and `u` then `.`) still walks back through
  changes you made in the terminal
- marks, the last search pattern and substitution, and the histories of `:`
  commands and of searches (**cedit**)
- registers (yank/delete buffers), when the session has a window of its own. In a
  window that was already there it uses [that window's buffers](#windows-and-tabs)
  instead, like any tab moved to another window
- the options you changed with `:set`, and those your terminal's startup set
  (each split screen has its own). Options that describe the terminal stay
  behind: `lines`, `columns`, `scroll`, `term` and `window`

Maps, abbreviations and the tag stack do not come across; the app reads your
`.exrc` for its own.

`:gui` needs GoVi.app registered with Launch Services, exactly like
[`govi -g`](#command-line-options-govi); it travels the same `govi://` route. If
there is no GUI to hand off to (any platform but macOS), `:gui` says so and the
session carries on in the terminal.

A file that is **already open in the app** is focused rather than overwritten —
the app never replaces a buffer someone may have unsaved changes in. If the
terminal has unwritten changes to that file, they open in a second tab, marked
"(from terminal)" and still modified, so you can compare the two. As long as the
other tab has the file locked, the second one is read-only: **`:w`** refuses, and
**`:w!`** writes your terminal's version over the file.

The session travels in a one-shot file in the app's private launch directory,
readable only by you, and is deleted as soon as the app has loaded it.

### Windows and tabs

Each tab is an independent editor session, except that the tabs of a window share
its yank and delete buffers, as split screens do: text yanked in one tab can be
put in another.

| Action | Shortcut / control |
|--------|-------------------|
| New window | **Cmd-N** |
| New tab | **Cmd-T** or tab bar **+** |
| Open files | **Cmd-O** (placement follows Settings) |
| Close tab/window | **Cmd-W** or **`:q`** |
| Quit app | **Cmd-Q** (when last window closes) |

Native macOS tabbing works: drag tabs between windows, merge windows, move a tab
to a new window from the **Window** menu. The buffers stay with the window. A tab
moved to another window uses that window's buffers from then on, and does not
bring its old ones along. A tab moved to a new window of its own takes a copy of
the buffers with it. A new window starts with empty buffers.

### Mouse and clipboard

| Action | How |
|--------|-----|
| Move cursor | Click on buffer text |
| Select text | Click-drag — anything visible, in reading order: buffer text, the status line, `:!` output, the ex (Q) transcript |
| Select a rectangle | **Option**-click-drag (copy-only block selection) |
| Extend a selection | **Shift**-click |
| Select word / line | Double-click / triple-click (drag to extend by whole words / lines) |
| Scroll | Wheel or two-finger scroll (viewport moves; cursor stays until next edit) |
| Copy / cut / paste | **Cmd-C / Cmd-X / Cmd-V** or Edit menu |
| Select all | **Cmd-A** (whole buffer, including text scrolled off screen) |
| Replace selection | Type or paste while text is selected (see selection modes below) |
| Context menu | Right-click or control-click (spelling, tooltip, Look Up, cut/copy/paste) |

Copy takes the buffer text when the selection is wholly editable (line numbers
are excluded), otherwise exactly what is on screen. **Backspace/Delete** with a
selection clears it (or deletes it, when the selection captures input); with no
selection it behaves as vi's **`^?`**.

#### Selection modes (`:set mode=…`)

Whether typing or pasting acts on a selection is the **`mode`** option
(default **contextual**; also in Settings):

| Mode | Behavior |
|------|----------|
| **terminal** | Selection is copy-only; keystrokes stay vi commands, like a terminal |
| **gui** | Typing or pasting replaces the selection; **Cmd-X** cuts it |
| **contextual** | **gui** while in insert mode, **terminal** in command mode |

An edit only applies when the selection lies wholly on editable buffer text; a
selection touching the status line, gutter, or a transcript is copy-only.
Pasting with no selection feeds the text in the current mode — pasting on the
**`:`** line runs it as an ex command, insert mode inserts it literally.

### Split panes

Split screens (**`^W`**, **`:vsplit`**, **`:Edit`**, …) behave like native
subwindows:

- Each pane has its own **overlay scroll bar**; the wheel scrolls the pane
  under the pointer.
- **Click** in a pane to focus it.
- **Drag** the divider between panes (a status row or divider column) to
  resize them; the pointer shows the matching resize cursor.

### Tooltips

GoVi.app can show a tooltip for words you define in a **tooltip file** — hover
documentation for a project's jargon, function names, config keys, and so on.
Three `:set` options control it (put them in your `.nexrc`/`.exrc`; the
terminal `govi` accepts and ignores them):

| Option | Default | Meaning |
|--------|---------|---------|
| **tooltip** | hover | **off**, **hover** (show after the pointer rests on a known word), or **manual** (only on request) |
| **tooltipdelay** | 500 | Hover delay in milliseconds |
| **tooltipfile** | — | The definitions file (`~/` works); nothing shows until this is set |

In **hover** mode, resting the pointer on a defined word pops the tip up; it
stays while the pointer remains on the word, and any keystroke, click, or
scroll dismisses it. In **manual** mode (and also in hover mode),
**Command-click** a word or use the **Show Tooltip for "word"** context-menu
item. The file is re-read automatically when it changes on disk.

Example `~/.nexrc` lines:

```
set tooltipfile=~/.govi.tips
set tooltipdelay=300
```

The tooltip file is plain text: an unindented line names one or more words
(they share the tip), the indented lines after it are the tip's text, and
**`#`** in column 0 is a comment:

```
# ~/.govi.tips
malloc calloc
    Allocate dynamic memory.
    Returns NULL on failure.

free
    Release memory obtained from malloc()/calloc().
```

Words match exactly (case-sensitive), as selected by double-click word
boundaries. Blank lines inside a tip are kept, and the tip's common
indentation is stripped, so indented examples keep their shape.

### Spell checking

Misspelled words on visible lines are underlined in red (macOS **NSSpellChecker**).

- Toggle: **Edit → Spelling → Check Spelling While Typing** (persisted)
- Right-click a word for suggestions, Ignore/Learn Spelling, and Look Up

### International input

Option accents, dead keys, and IME composition work through the macOS text-input
system. Control keys (**`^F`**, **`^D`**, etc.) remain vi commands.

### Settings (Cmd-,)

| Setting | Effect |
|---------|--------|
| **Text padding** | Pixel inset between window edge and text (all windows) |
| **Default rows / columns** | Initial window size for new editors |
| **Font** | Monospaced display font, size, and character/line spacing (all windows) |
| **Default foreground / background** | Colors for **new tabs** only |
| **Cursor color / cursor style** | Block or bar cursor and its color |
| **Initial directory** | Working directory for new windows |
| **Open files in** | New window vs tab of front window |
| **Selection mode** | Default `mode` option for new tabs (terminal / gui / contextual) |
| **Always show tab bar** | Keep the tab bar visible even with a single tab |
| **Show rows×columns in title bar** | Live grid size in the window subtitle |
| **Warn before closing unsaved files** | Save/discard prompt on close |

Per-tab colors after a tab is open: **`:set foreground=...`** and
**`:set background=...`**.

### Ex (Q) mode in the GUI

Press **`Q`** for line-oriented ex mode. The window becomes a scrolling
transcript; **`:visual`** returns to the normal editor view.

---

## Regular expressions

Searches (**`/`**, **`?`**) and the **`:s`** pattern use POSIX **Basic Regular
Expressions** (BRE), driven by the same Henry Spencer engine nvi uses. The ERE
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

Developer-oriented notes about the architecture and embedding boundary are in
[`NOTES.md`](NOTES.md). Feature parity with BSD nvi is tracked in
[`docs/parity.md`](docs/parity.md). The full nvi manual is in [`docs/nvi.md`](docs/nvi.md).

---

## Limitations (summary)

govi aims for nvi-compatible editing, not a byte-for-byte clone of every nvi
feature. Notable gaps:

- **UTF-8** text only
- **Suspend** (**`^Z`**, **`:suspend`**) — Unix terminal only; not in GoVi.app
- Many legacy options are **settable but inert** (see parity doc)
- **`foreground`** / **`background`** colors — **GoVi.app** only

For day-to-day editing, the vi/ex command set above is fully usable in both
frontends.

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

The binaries also include Go and several Go packages. Their licenses are in
[`THIRD_PARTY_LICENSES`](THIRD_PARTY_LICENSES), which
`scripts/third-party-licenses.sh` regenerates when a dependency changes.
