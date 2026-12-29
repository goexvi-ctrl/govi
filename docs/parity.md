# govi vs nvi — feature parity

Tracks what **nvi** — Keith Bostic's original 4.4BSD nex/vi (the 1.81.x
reference) — provides, against **govi**, this Go reimplementation. The **nvi**
column always refers to that original nvi.

This matrix is an independent re-derivation of parity, built by reading the
authoritative tables in both source trees:

- **nvi** commands from `nvi/vi/v_cmd.c` (`vikeys[]`), `nvi/ex/ex_cmd.c`
  (`cmds[]`), and options from `nvi/common/options.c` (`optlist[]`).
- **govi** from `engine/vi.go` + `engine/vimotion*.go` (vi dispatch),
  `engine/ex.go` (`exCmds[]`), and `engine/options.go` (`optDefs[]`).

govi ships two frontends over one shared engine, so each gets its own column:

- **govi** — the terminal editor.
- **GoVi.app** — the native macOS GUI (renders the same engine grid).

The iPad app (`gui/ios`) uses the same engine and grid. It has no column here;
[`GOVI-ON-THE-IPAD.md`](../GOVI-ON-THE-IPAD.md) says what it lacks.

Editing behavior is identical between the two; the columns diverge only for
frontend-specific features (job control, redraw, GUI-only options).

What nvi itself does decides every row. Its manual is in [`nvi.md`](nvi.md), and
[`nvi-index.md`](nvi-index.md) maps the commands and options to their lines
there. `scripts/nvi-manual.py` makes that file from the manual's source,
`docs/vi.ref` in the nvi tree.

**Status legend**

| Status | Meaning |
|--------|---------|
| ✅ | Implemented; matches nvi (apart from deliberate differences, noted in Notes) |
| 🟡 | Implemented with at least one open difference from nvi (see Notes) |
| ⚙️ | Settable/recognized but does not drive behavior (inert) |
| ❌ | Not implemented |
| — | Not applicable to this frontend |

The Notes column marks differences from nvi by their entry in
[`NVI_OPERATIONS_DIVERGENCES.md`](../NVI_OPERATIONS_DIVERGENCES.md), which gives
the keys, the nvi result and the govi result. "Deliberate difference (Dnnn)"
is behavior govi keeps on purpose; it does not lower a row below ✅. "Open: Dnnn"
is a divergence still to be fixed or decided; it marks the row 🟡 (an inert or missing option keeps its ⚙️ or ❌).

---

## 1. Vi command-mode commands

### Control keys

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `^A` | yes | ✅ | ✅ | search forward for cursor word |
| `^B` | yes | ✅ | ✅ | scroll up by screens |
| `^C` | yes | ✅ | ✅ | interrupt. Both frontends cancel a partial `:` line and abort an in-progress search / `:s` / `:g` / `:!` (kills the child) / `:w`. GoVi.app runs engine input on a serial queue, so a ^C reaches `Engine.Interrupt` while a command is running |
| `^D` | yes | ✅ | ✅ | scroll down half screen (sets count) |
| `^E` | yes | ✅ | ✅ | scroll down by lines |
| `^F` | yes | ✅ | ✅ | scroll down by screens |
| `^G` | yes | ✅ | ✅ | file status. Deliberate difference (D193): govi has no "N files to edit" on file entry, so the first `^G` with several files adds it. Deliberate difference (D597): adds "changed on disk" when another program changed the file since it was read |
| `^H` | yes | ✅ | ✅ | move left; arrives as Backspace (normalizeKey->`h`). A raw Ctrl-`h` rune is unbound |
| `^J` | yes | ✅ | ✅ | move down by lines |
| `^L` | yes | ✅ | — | force full redraw (tcell `Sync()`), recovering a tty another program corrupted. GUI has no tty to corrupt |
| `^M` | yes | ✅ | ✅ | move down to first non-blank |
| `^N` | yes | ✅ | ✅ | move down by lines |
| `^P` | yes | ✅ | ✅ | move up by lines |
| `^R` | yes | ✅ | — | force full redraw (alias of `^L`). GUI has no tty to corrupt |
| `^T` | yes | ✅ | ✅ | tag pop. Deliberate difference (D395): after `:Ta` in a new screen, govi pops back to the line where `:Ta` was typed, nvi to line 1 |
| `^U` | yes | ✅ | ✅ | scroll up half screen (sets count) |
| `^V` | yes | ✅ | ✅ | literal character input (insert mode); `^V` DEL enters `^?` in the terminal too since tcell v2.13.16 (D050) |
| `^W` | yes | ✅ | ✅ | switch to next split screen |
| `^Y` | yes | ✅ | ✅ | scroll up by lines |
| `^Z` | yes | ✅ | — | suspend; GUI has no job control (Suspender unimplemented) |
| `^[` | yes | ✅ | ✅ | escape / cancel partial command (clears a pending operator, register, or count; bells for a count-only or idle `^[`). |
| `^\` | yes | 🟡 | 🟡 | switch to ex mode; same as `Q`. Open: D532 cursor column after `vi` back from ex mode |
| `^]` | yes | ✅ | ✅ | tag push for cursor word |
| `^^` | yes | ✅ | ✅ | switch to alternate file. Deliberate difference (D193, D194): file-entry status text and the refusal message for a modified buffer are govi's wording |

### Punctuation and digits

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `<space>` | yes | ✅ | ✅ | move right by columns |
| `!` | yes | 🟡 | 🟡 | filter lines through a command (operator). Open: D014 `!n` / `!N` prompt for a command where nvi reruns the last one. Deliberate difference (D547): with no sentence end before the end of the file `!)` from column 0 includes the last line, nvi leaves it out. Deliberate differences: D205 govi echoes the expanded command; D236 `^C` aborts the filter and keeps the range (nvi deletes it) |
| `"` | yes | ✅ | ✅ | select a buffer for the next yank, delete or put |
| `#` | yes | ✅ | ✅ | increment/decrement number under cursor. Deliberate difference (D589): when it fails after skipping blanks, nvi leaves the cursor on the character after them; govi does not move it |
| `$` | yes | ✅ | ✅ | move to last column |
| `%` | yes | ✅ | ✅ | move to match |
| `&` | yes | ✅ | ✅ | repeat last substitution |
| `'` | yes | ✅ | ✅ | move to mark (first non-blank) |
| `(` | yes | ✅ | ✅ | move back sentence. Deliberate difference (D058, D378): as an operator target from column 0 that ends inside a line, govi does not copy nvi's `d(` `y(` `c(` underflow, which crashes nvi on an indented line |
| `)` | yes | ✅ | ✅ | move forward sentence. Deliberate difference (D547): with no sentence end before the end of the file `d)` from column 0 includes the last line, nvi leaves it out (also `>)` `c)` `y)`). Deliberate difference (D418): nvi crashes on `d)` from a blank-only last line |
| `+` | yes | ✅ | ✅ | move down to first non-blank |
| `,` | yes | ✅ | ✅ | reverse last F/f/T/t. Deliberate difference (D063): after a failed t/T, govi repeats in the right direction and type |
| `-` | yes | ✅ | ✅ | move up to first non-blank |
| `.` | yes | ✅ | ✅ | repeat last change |
| `/` | yes | ✅ | ✅ | search forward. Deliberate differences: D144 `<CR>` after a partial incremental match runs the whole search; D190 after an invalid pattern `n` repeats the last valid one; D201 "Search wrapped" is not shown for type-ahead; D291 `^C` on the line keeps the cursor column |
| `0` | yes | ✅ | ✅ | move to first column |
| `:` | yes | 🟡 | 🟡 | ex command line. Open: D554 when one command gives two messages govi shows one. Deliberate differences: D105 `^W` redraws at once; D291 `^C` keeps the cursor column; D470 a tab wider than the screen; D514 `^V^@` is kept in the line (nvi ends it at the NUL) |
| `;` | yes | ✅ | ✅ | repeat last F/f/T/t. Deliberate difference (D063): see `,` |
| `<` | yes | ✅ | ✅ | shift left (operator). Deliberate difference (D547): with no sentence end before the end of the file `<)` from column 0 includes the last line, nvi leaves it out |
| `>` | yes | ✅ | ✅ | shift right (operator). Deliberate difference (D547): with no sentence end before the end of the file `>)` from column 0 includes the last line, nvi leaves it out |
| `?` | yes | ✅ | ✅ | search backward. Deliberate differences: see `/` |
| `@` | yes | ✅ | ✅ | execute buffer |
| `[[` | yes | ✅ | ✅ | move back section |
| `]]` | yes | ✅ | ✅ | move forward section |
| `^` | yes | ✅ | ✅ | move to first non-blank |
| `_` | yes | ✅ | ✅ | move to first non-blank (count-1 lines down) |
| `` ` `` | yes | ✅ | ✅ | move to mark (exact column) |
| `{` | yes | ✅ | ✅ | move back paragraph. Deliberate difference (D518): after `:set para= sect=` nvi keeps its last non-empty macro list, govi counts only blank lines |
| `\|` | yes | ✅ | ✅ | move to column |
| `}` | yes | ✅ | ✅ | move forward paragraph. Deliberate difference (D518): see `{` |
| `~` | yes | 🟡 | 🟡 | reverse case. Open: D157 with `tildeop`, the cursor after `~<motion>` (nvi stays at the start, govi uses the yank rule; not decided) |

### Letters

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `A` | yes | 🟡 | 🟡 | append at end of line. Input mode: see the note below the tables. |
| `B` | yes | ✅ | ✅ | move back bigword. Deliberate difference (D057): see `b` |
| `C` | yes | 🟡 | 🟡 | change to end of line. Deliberate difference (D253): a count spanning lines keeps the blank before the cursor (nvi loses it). Input mode: see the note below the tables. |
| `D` | yes | ✅ | ✅ | delete to end of line |
| `E` | yes | ✅ | ✅ | move to end of bigword |
| `F` | yes | ✅ | ✅ | backward char search in line |
| `G` | yes | ✅ | ✅ | move to line. Deliberate difference (D200): govi adds "Movement past the end-of-file" where nvi is silent |
| `H` | yes | ✅ | ✅ | move to top of screen |
| `I` | yes | 🟡 | 🟡 | insert before first non-blank. Input mode: see the note below the tables. |
| `J` | yes | ✅ | ✅ | join lines. On the last line with `nofixeol` (govi only) it removes the final newline (D600) |
| `L` | yes | ✅ | ✅ | move to bottom of screen. Deliberate difference (D475): `L` with a count on a screen the file does not fill counts back from the last real line |
| `M` | yes | ✅ | ✅ | move to middle of screen |
| `N` | yes | ✅ | ✅ | reverse last search. Deliberate differences: see `/` |
| `O` | yes | 🟡 | 🟡 | open line above. Open: D216 an insert above a partly shown top line shows that line from its first row (nvi keeps it cut). Input mode: see the note below the tables. |
| `P` | yes | 🟡 | 🟡 | paste before cursor. Open: D216 see `O` |
| `Q` | yes | 🟡 | 🟡 | switch to ex mode. Open: D532 cursor column after `-` or a search address, then `vi`. Deliberate difference (D178): keys typed after `Q` in the same burst run in govi, nvi drops them |
| `R` | yes | 🟡 | 🟡 | replace characters. Deliberate differences: D043 counted `R` with erased text; D533 and D536 (nvi bugs: a lost character at the wrap margin, a NUL after `$2R`); D590 (nvi bug: `^T` loses text at the end of the line). Input mode: see the note below the tables. |
| `S` | yes | 🟡 | 🟡 | substitute line(s). Input mode: see the note below the tables. |
| `T` | yes | ✅ | ✅ | backward to-char search in line. Deliberate differences: D063 see `,`; D064 `dT` `cT` `yT` with the target next to the cursor |
| `U` | yes | ✅ | ✅ | restore current line. Deliberate differences: D503 `U` after a filter restores the cursor line; D504 the report counts only the line it changed |
| `W` | yes | ✅ | ✅ | move to next bigword |
| `X` | yes | ✅ | ✅ | delete char before cursor |
| `Y` | yes | ✅ | ✅ | yank line |
| `ZZ` | yes | ✅ | ✅ | write (if modified, or, unlike nvi, if the last write failed: D523) and exit; a failed write keeps govi running. `ZQ` is not an nvi command; both say "Usage: ZZ" |
| `a` | yes | 🟡 | 🟡 | append after cursor. Input mode: see the note below the tables. |
| `b` | yes | ✅ | ✅ | move back word. Deliberate difference (D057): as an operator target reaching a previous line, `db` `cb` `yb` do not copy nvi's column-0 adjustment |
| `c` | yes | ✅ | ✅ | change to motion (operator). Deliberate difference (D547): with no sentence end before the end of the file `c)` from column 0 includes the last line, nvi leaves it out. Deliberate differences: D057, D058, D064, D253. Input mode: see the note below the tables. |
| `d` | yes | ✅ | ✅ | delete to motion (operator). Deliberate difference (D547): with no sentence end before the end of the file `d)` from column 0 includes the last line, nvi leaves it out. Deliberate differences: D057 `db`; D058, D378 `d(` from column 0; D064 `dT` next to the target; D418 |
| `e` | yes | ✅ | ✅ | move to end of word |
| `f` | yes | ✅ | ✅ | forward char search in line |
| `h` | yes | ✅ | ✅ | move left |
| `i` | yes | 🟡 | 🟡 | insert before cursor. Input mode: see the note below the tables. |
| `j` | yes | ✅ | ✅ | move down |
| `k` | yes | ✅ | ✅ | move up |
| `l` | yes | ✅ | ✅ | move right |
| `m` | yes | ✅ | ✅ | set mark |
| `n` | yes | ✅ | ✅ | repeat last search. Deliberate differences: see `/` |
| `o` | yes | 🟡 | 🟡 | open line below. Input mode: see the note below the tables. |
| `p` | yes | 🟡 | 🟡 | paste after cursor. Open: D017 a multi-line characterwise counted `p` is off by one (needs a decision). Deliberate difference (D017): govi's counted characterwise `p` is clean, nvi's interleaves the copies (an nvi bug) |
| `r` | yes | 🟡 | 🟡 | replace one char. Open: D550 `rx` on an empty file rings 2 bells (nvi 1). Deliberate difference (D316): `rZ` on an empty file rings where nvi shows "Error: unable to retrieve line 1" |
| `s` | yes | 🟡 | 🟡 | substitute char. Input mode: see the note below the tables. |
| `t` | yes | ✅ | ✅ | forward to-char search in line. Deliberate difference (D063): see `,` |
| `u` | yes | ✅ | ✅ | undo (toggles undo/redo like nvi). Deliberate difference (D579): undoing an insert into a file that a command emptied leaves no line; nvi leaves an empty one, which stays at the end when the rest is undone |
| `w` | yes | ✅ | ✅ | move to next word |
| `x` | yes | ✅ | ✅ | delete char |
| `y` | yes | ✅ | ✅ | yank to motion (operator). Deliberate difference (D547): with no sentence end before the end of the file `y)` from column 0 includes the last line, nvi leaves it out. Deliberate differences: D057, D058, D064 |
| `z` | yes | ✅ | ✅ | reposition screen (`z<CR>`/`z.`/`z-`) |

**govi-only vi commands:** with the `gopls` option on, `gr`, `gc`, `gi` and
`gd` go to the references, callers, implementations and definition of the Go
name at the cursor, as `:gopls r`, `c`, `i` and `d` do (govi-only ex commands,
below), and `gn` and `gp` to the next and previous of the places found, as
`:tagnext` and `:tagprev` do. They take no count and no buffer and are no
motions. A map that begins with `g` comes first. With the option off `g` is no
command, as in nvi.

*Not bound in nvi (so absent from govi too, correctly): `g` (`v_cmd.c:407` is
`{NULL}`; both say "g isn't a vi command"), `K`, `v`, `V`, `^O`, `^_`, `=`.*

**Input mode** (`i a A I o O c C s S R` and the other commands that enter it).
Open: D538 typing exactly to the right margin leaves `~` on the wrapped row
(blank in nvi); D553 typing a long wrapped line near the bottom scrolls only as
far as the text (nvi keeps a row for the cursor); D226 with `list`, nvi leaves a
blank cell before `$` while typing at the end of a line (kept for now).
Deliberate differences:
D056 erased characters are redrawn at once (nvi leaves them drawn); D222 `^S`
is inserted (nvi's tty takes it); D223 in insert mode Del, Insert, PgUp, PgDn,
Home and End act as cursor keys or are ignored (nvi ends the insert); D285
`^W` / `^U` after `^T` stop at the insert start (nvi erases earlier text); D051
`^X` takes up to 6 hex digits unless `nounicode`; D042 with `verbose`, at the
start of the first line nvi shows two messages for `^W` and `^U`, govi one;
D371 `A)<Esc>` in one write flashes showmatch; D594 pasted text goes in as it was
copied: autoindent, `wrapmargin`, `wraplen`, showmatch, abbreviations and `:map!`
do not act on it, and an `<Esc>` in it does not end the insert; D150 a tab typed over a change
that holds tabs.

**Not tied to one key.** Open: D539 `^S` in command mode says "^S isn't a vi
command" (nvi shows nothing); D554 see `:`. Deliberate differences: D597 the
first edit of a file that another program has changed says "File changed on disk
since it was read"; D200 govi
adds "Movement past the end-of-file" for counts past the end; D208 govi repaints
while a command is pending (two-key commands, a bare count, `"`), nvi leaves a
stale screen; D030 a count above 2^63-1 is refused with "Number larger than ..."
(nvi accepts up to 2^64-1).

---

## 2. Ex commands

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `^D` (scroll) | yes | ✅ | ✅ | prints a screenful after the current line and stays in ex mode, in the vi overlay and in `Q` mode |
| `!` | yes | 🟡 | 🟡 | filter/run shell command. Open: D526 (nvi passes the output of `!cmd` through raw; govi drops blank-only output and trailing blank lines, turns a CR into a line break and adds a final newline); D531 (`:!pwd` after `:cd` prints the physical path in nvi, the logical one in govi). Deliberate differences: govi echoes the expanded command on the status row (D205); ^C during a filter, or an interrupted `:%!`, leaves the lines in place where nvi deletes them (D236, D449); a filter whose shell cannot be started leaves the lines (D413); a relative `shell` name is found through PATH (D412); a command run after the directory of a `:cd` was removed fails (D578). In GoVi.app the output of `:!cmd` is always captured into the editor (D307) |
| `#` | yes | ✅ | ✅ | display numbered lines. Deliberate difference (D327): nvi prints the last line again after a print with flags (`1,2p l`); govi prints the range once |
| `&` | yes | ✅ | ✅ | repeat substitution |
| `*` | yes | ✅ | ✅ | execute buffer (alias of `@`). Deliberate difference (D494, D084): govi accepts an address (`:2*a` runs like `:2@a`) where nvi says "Usage: * [buffer]", and bare `:*a` runs the buffer where nvi fails ("unable to retrieve line 0") on a vi-yanked line |
| `<` | yes | ✅ | ✅ | shift left |
| `=` | yes | ✅ | ✅ | print line number |
| `>` | yes | ✅ | ✅ | shift right |
| `@` | yes | ✅ | ✅ | execute buffer. Deliberate difference (D415): a multi-line buffer runs top to bottom; nvi runs its lines bottom first |
| `append` | yes | 🟡 | 🟡 | buffer result correct. Open: D101, D500 (in vi nvi scrolls the whole screen for the ex input display, govi keeps the vi screen; nvi flushes typeahead sent with the command; BS and ^T follow the tty settings in nvi). Deliberate difference (D346): in a script the lines of the text count as script lines, so error line numbers differ |
| `abbreviate` | yes | 🟡 | 🟡 | Open: D537 (an expansion that exceeds the limit, `:ab aa aa x`: govi leaves a stale character and keeps the message after <Esc>) |
| `args` | yes | ✅ | ✅ | list correct, also when it is too long for one line |
| `bg` | yes | ✅ | ✅ | background current screen |
| `change` | yes | 🟡 | 🟡 | same ex-input display differences as `append` (D101, D500); see `append` |
| `cd` | yes | 🟡 | 🟡 | Open: D531 (after `:cd` the later `:!pwd` prints the logical path; nvi the physical one). Deliberate difference (D392): nvi crashes on `cd` in a startup script (EXINIT, .exrc); govi runs it |
| `chdir` | yes | 🟡 | 🟡 | see `cd` (D531, D392) |
| `copy` | yes | ✅ | ✅ | |
| `cscope` | yes | ✅ | ✅ | add/find/reset/kill/help + `:display connections`. Deliberate differences: `:cs find` with no match answers "No matches for query" where nvi hangs (D314); `q` at a "Press any key" page of a cscope preamble drops the connection where nvi hangs (D490) |
| `delete` | yes | ✅ | ✅ | |
| `display` | yes | ✅ | ✅ | buffers / connections / screens / tags all answer as in nvi |
| `edit` | yes | 🟡 | 🟡 | govi only: `\ ` in a file name, here and in every command that takes one, is a blank in the name (D607); nvi has only `^V` for that. after a failed write, refuses without `!` (catalog D523; see `quit`). Open: D557 (a file locked by another editor: the message and its prompt differ; govi: "NAME: already locked, session is read-only", no prompt). Deliberate differences: a modified buffer is refused with "No write since last change (use :e! to override)" (D194); the file-entry status is "NAME: N lines, M characters" (D193); `:e` of an unreadable file is refused ("Permission denied") where nvi opens an empty read-only buffer (D308) |
| `ex` | yes | ✅ | ✅ | alias of `:edit` (nvi `:ex` = `ex_edit`, not a mode switch); added to `exCmds` |
| `exusage` | yes | ✅ | ✅ | |
| `file` | yes | 🟡 | 🟡 | Open: D540 (the "N files to edit" text is repeated on the first `:f` after every `:n`; nvi shows it only on the first `:f` after startup). Deliberate difference (D193): `^G` and `:f` with several arguments differ in the "N files to edit" text. Deliberate difference (D597): adds "changed on disk" when another program changed the file since it was read |
| `fg` | yes | ✅ | ✅ | foreground a backgrounded screen |
| `global` | yes | 🟡 | 🟡 | Open: D552 (`q` at the more prompt of `:g/line/p` shows "Interrupted" in govi, nvi rings the bell); D466 (a vi-mode file switch inside `:g` shows the global message without its period) |
| `help` | yes | ✅ | ✅ | |
| `insert` | yes | 🟡 | 🟡 | same ex-input display differences as `append` (D101, D500); see `append` |
| `join` | yes | ✅ | ✅ | On the last line, or as `:$join`, with `nofixeol` (govi only) it removes the final newline, but not in a `:g` (D600) |
| `k` | yes | ✅ | ✅ | set mark (alias of `mark`). Deliberate difference (D472): a non-ASCII mark name is accepted; nvi's byte-only build refuses it |
| `list` | yes | ✅ | ✅ | |
| `move` | yes | ✅ | ✅ | lines that are moved keep their marks. Deliberate differences (D524): nvi loses the marks of lines moved up; an undo in nvi can bring a deleted mark back on the wrong line; in govi it stays deleted |
| `mark` | yes | ✅ | ✅ | Deliberate difference (D472): a non-ASCII mark name is accepted; nvi's byte-only build refuses it |
| `map` | yes | 🟡 | 🟡 | A cursor, editing or function key can be mapped by typing it after a `^V`, as in nvi (D608). Open: D551 (nvi's listing also shows the terminal key maps, `#N` maps and a continue prompt; govi lists only user maps, and its cursor keys are not maps); D549 (nvi takes only ^V-quoted bytes as control characters in a map left side, so `:map ^A x` typed as caret and A differs). Deliberate difference (D159): with `noremap`, keys typed ahead in the same burst are mapped in govi, not in nvi. Deliberate difference (D514): `^V^@` on the colon line is part of the map; nvi ends the line there |
| `mkexrc` | yes | 🟡 | 🟡 | write current settings to a file as nvi does. Open: D558 (govi writes `set noprint=` for the empty `print` option). Deliberate differences (D128): govi leaves out `set nosecure` (nvi writes it and its own `:set` then refuses it) and writes no `modeline` line (no such option, D139) |
| `next` | yes | ✅ | ✅ | after a failed write, refuses without `!`, as do `:prev` and `:rew` (catalog D523; see `quit`). Deliberate differences (D194, D193): the refusal and file-entry wording, as for `edit` |
| `number` | yes | ✅ | ✅ | |
| `open` | yes | ❌ | ❌ | out of scope (also unimplemented in nvi) |
| `perl` | yes | ❌ | ❌ | out of scope (scripting) |
| `perldo` | yes | ❌ | ❌ | out of scope (scripting) |
| `preserve` | yes | ✅ | ✅ | snapshot goes to `recdir` and survives a clean exit for `-r` recovery. Deliberate differences: govi's own recovery-file format and names, no companion recover-mail file (D244); a recovered buffer holds the text where the oracle's is empty (D132) |
| `previous` | yes | ✅ | ✅ | |
| `print` | yes | ✅ | ✅ | Deliberate difference (D327): nvi prints the last line again after a print with flags (`1,2p l`); govi prints the range once |
| `put` | yes | ✅ | ✅ | |
| `quit` | yes | ✅ | ✅ | Deliberate differences: (D194) a modified buffer is refused with "No write since last change (use ! to override)" instead of nvi's "File modified since last complete write; write or use ! to override". A temporary buffer (no file named) that holds text refuses `:q`, `:wq`, `:x` and `ZZ` with "File is a temporary; exit will discard modifications", as nvi does for `:wq`; for `:q` nvi says "File modified since last complete write". An empty one, or `:wq!`, exits silently (nvi first shows the message). (D523, user decision) after any failed write -- whole buffer or a range, this file or another, append or not -- `:q`, and the other commands that leave the buffer (`:e`, `:n`, `:prev`, `:rew`, the tag commands, `^^`, `:recover`), refuse without `!` with "The last write of NAME failed; write or use ! to override", even when the buffer had no changes; nvi lets them go ahead (after a truncated write the file's text is then lost). A later successful write of the whole buffer clears this. A refused write (read-only, file exists, partial range, newer on disk, backup failure, no safety copy) does not count, as it leaves the file alone. GoVi.app's close-window warning covers it too. Not covered (D523): `:cd`'s refusal and the `:!` "modified" warning ignore it, and `^G` and showmode still call such a buffer unmodified |
| `read` | yes | 🟡 | 🟡 | Open: D365 (in vi, `:r !` with an empty `shell` option shows its message on the status row; nvi on the screen with a continue prompt). Deliberate difference (D322): nvi adds "read lock was unavailable" on `:r` of the current file; govi does not. In vi, `:r !cmd` read from the terminal shows only ":" on the bottom row while a pasted command line is read (D318) |
| `recover` | yes | ✅ | ✅ | govi extension: `:recover` also takes the path of a recovery file (`:recover /var/tmp/vi.recover/recover.f.txt.123`) and recovers that one; nvi accepts only a file name (catalog D353, kept). Deliberate differences: opening a file that has a recovery file says "recovery file exists; use :recover % to restore it" (D352); recovery-file names and format are govi's own (D244, D132); files in `recdir` that belong to another user are not used (D603) |
| `resize` | yes | ✅ | ✅ | grow/shrink current split |
| `rewind` | yes | ✅ | ✅ | |
| `s` (substitute) | yes | 🟡 | 🟡 | Open: D090 (the case escapes convert Unicode letters in govi, ASCII only in nvi); D535 (a failed `:s` whose pattern holds an alternation `\|` rings the bell in nvi, not in govi). Deliberate differences: (D090) a mode `\U` / `\L` after a pending one-shot `\u` / `\l` keeps the one-shot, so `\u\L&` capitalizes (`hELLO` -> `Hello`) and `\l\UBAR` gives `bAR`; nvi keeps one case state, so the mode drops the one-shot (`hello`, `BAR`); the rest is nvi's: a one-shot after a mode ends the mode (`\Ubar\ubaz` -> `BARBaz`, `\L\uXX\E!` -> `XX!`), `\e` / `\E` end a mode and a pending one-shot alike, and a later one-shot or mode replaces an earlier one of the same kind. Where nvi has bugs govi keeps its own result: a flag directly after a count (`s/a/b/ 1g`) works (D273, D402); a count of 0 matches nothing (D299); a count of 2^32 or more is not wrapped (D403); `\>` matches at the start of a later match of a `g` substitution (D338); the cursor after `y` at a `c` prompt stays on the last change (D233); govi also accepts `:sub`...`:substitute` (D130) |
| `script` | yes | ❌ | ❌ | out of scope (scripting windows) |
| `set` | yes | 🟡 | 🟡 | Open: D559 (a trailing backslash in a sourced `set` line is an error in nvi, accepted in govi); D542 (in `ex -s`, a `set` error is printed after the output of later commands). Deliberate differences: `filec` defaults to <Tab> and `:set all` lists govi-only options after nvi's, with no `modeline` entry (D141); `lisp`, `sourceany`, `modeline`, `msgcat` and the baud-rate options `w300` `w1200` `w9600` are out of scope (D139, D137) |
| `shell` | yes | ✅ | ✅ | interactive shell (both frontends implement RunShell). Deliberate difference (D412): a relative `shell` name is found through PATH where nvi fails |
| `source` | yes | 🟡 | 🟡 | Open: D559 (a trailing backslash in a sourced `set` line is an error in nvi, accepted in govi) |
| `stop` | yes | ✅ | — | job control; terminal only |
| `suspend` | yes | ✅ | — | job control; terminal only |
| `t` (copy) | yes | ✅ | ✅ | |
| `tag` | yes | 🟡 | 🟡 | Open: D520 (`:tagprev` after a jump to another file goes to the repointed file in nvi, the match's own file in govi); D125 (nvi ignores a one-character tags file name). Deliberate differences: `:Ta tag` then `:tagpop` returns to the line where `:Ta` was typed, nvi to line 1 (D395); an empty tags file gives only "tag not found" (D497) |
| `tagnext` | yes | ✅ | ✅ | |
| `tagpop` | yes | ✅ | ✅ | Deliberate difference (D395): after `:Ta tag` then `:tagpop`, govi returns to the line where `:Ta` was typed, nvi to line 1 |
| `tagprev` | yes | 🟡 | 🟡 | Open: D520 (see `tag`) |
| `tagtop` | yes | ✅ | ✅ | |
| `tcl` | yes | ❌ | ❌ | out of scope (scripting) |
| `undo` | yes | ✅ | ✅ | |
| `unabbreviate` | yes | ✅ | ✅ | |
| `unmap` | yes | ✅ | ✅ | |
| `v` (vglobal) | yes | ✅ | ✅ | Deliberate difference (D130): govi also accepts `:vg`...`:vglobal`, which nvi does not know |
| `version` | yes | ✅ | ✅ | Deliberate difference (D481): in ex mode and startup files the text has no final period; govi's version text is its own (D135) |
| `visual` / `vi` | yes | 🟡 | 🟡 | ex->vi switch; vi-mode `:vi[sual] file` edits that file (nvi C_VISUAL_VI is `ex_edit`), `:Vi` opens it in a split. Open: D521 (after ex's `vi`, nvi shows no output for the first colon command, govi shows it with a continue prompt); D532 (back in vi from `Q`, the cursor column after `-` or a search address: nvi on the first nonblank or the match, govi at column 0) |
| `viusage` | yes | ✅ | ✅ | |
| `vsplit` | yes | ✅ | ✅ | |
| `write` | yes | 🟡 | 🟡 | Deliberate difference (D525): `:w ./f` is a write of the current file `f`; nvi refuses it with "exists, not written". Open: D526 (the output of `:w !cmd` is shown raw by nvi, re-lined by govi; see `!`). Deliberate difference (D322): nvi adds "write lock was unavailable" on `:w!` of the current file. Writes into the file itself, as nvi does: a link stays a link, hard links see the new text, and the inode, owner and mode are kept (catalog D522). Deliberate differences: (1) before it truncates an existing regular file, govi writes a safety copy of the text to `recdir` in its recovery-file format (option `writecopy`; for another file or an unnamed buffer the copy is named for the target, so `vi -r TARGET` recovers it); if the copy cannot be made the write is refused, saying why ("NAME: no safety copy (WHY), not written; use ! to override"), and `w!` writes without it -- nvi truncates regardless. (2) When a write fails after the truncation, nvi's "NAME: WARNING: FILE TRUNCATED" is followed by "The text is in a recovery file; recover it with vi -r NAME", and that copy is kept, even across `:q!` and a clean exit, until a later write of the whole buffer to that file succeeds. (3) A ^C before the truncation leaves the file untouched; a ^C during the write is reported as a failed write (nvi counts an interrupted write as a success). (4) A forced write (`w!`) of a file without write permission replaces it and keeps its mode (catalog D110, user decision; nvi: Permission denied); only this case uses a temp file and rename. (5) Any failed write makes leaving the buffer need `!` (see `quit`; catalog D523) |
| `wn` | yes | 🟡 | 🟡 | write and go to next file. Open: D113 (when `:wn>>` or a range write fails to switch, govi joins the write message and the refusal with "; " where nvi shows two lines) |
| `wq` | yes | ✅ | ✅ | the write is as `write` (safety copy, catalog D522); a failed write keeps govi running. Deliberate difference (D194): `:wq` on an empty temporary buffer exits without nvi's "File is a temporary" message; see `quit` |
| `xit` | yes | ✅ | ✅ | writes if the buffer is modified or, unlike nvi, if the last write failed (catalog D523); the write is as `write` |
| `yank` | yes | ✅ | ✅ | |
| `z` | yes | ✅ | ✅ | window of lines around a line (`-` `.` `+` `^` `=`, count, `#` `l` `p` flags), sized by the `window` option as in nvi; in vi the lines go to the output overlay. Deliberate differences: nvi drops one character where it wraps long output in the vi overlay (D488); the rows behind the overlay are scrolled in govi, not in nvi (D489) |
| `~` | yes | ✅ | ✅ | |

**Missing ex commands:** `open`, `perl`, `perldo`, `script`, `tcl` (out of
scope by design; nvi answers "not yet implemented" or "Vi was not loaded with
...", govi "The NAME command is unknown": D135). `:script` does work in nvi's vi
mode; in ex mode both editors say it is only available in vi mode.

**govi-only ex commands:** `:gopls[!] c[allers] | d[efinition] |
i[mplementations] | r[eferences]` asks gopls (see the `gopls` option, which it
does not need) about the name at the cursor in a Go file and goes to the first
of the places it gives, in the order of file and line. They are a tag group:
`:tagnext` and `:tagprev` step through them, finding a line that has moved by
its text, and `^T` returns. `:Gopls` does so in a new screen, and `!` leaves a
modified buffer. The callers are the places in functions where the name is
called; calls through a function value are not known. `:gr[!]`, `:gc[!]`,
`:gi[!]` and `:gd[!]` (and `:Gr`, `:Gc`, `:Gi`, `:Gd`) are short for `:gopls r`,
`c`, `i` and `d`. They exist only while the `gopls` option is on; when it is off
they are unknown commands, as in nvi. `:tn[!]` and `:tp[!]` are `:tagnext` and
`:tagprev` (`:tagp` is `:tagpop`), and need no option. `:gui [front | new | pick]` hands the session to
GoVi.app (the front window, a new one, or one picked from a list; the default is
the app's "Open files in" setting), and
`:vr[esize] [+-]columns` sets, widens or narrows the width of a `:vsplit`
screen as `:resize` does the height (D598; also in GoVi.app).

**Ex addressing, scripts and output (all commands).**
Open: D528 (the `\/` and `\?` addresses are not recognized); D541 (a huge line
number is "Illegal address: only N lines" where nvi says "Address value
overflow"); D544 (the initial `''` mark in ex batch mode is line 1, the last
line in nvi); D555 (a default-address command on an emptied buffer says
"Illegal address: the file is empty" where nvi says it "doesn't permit an
address of 0"); D554 (when one command gives two messages, govi shows one; nvi
shows both with a continue prompt).
A command goes on in the next line after a backslash, as in nvi; the line number of an
error after one is the file's in govi, and off in nvi (D543).
Deliberate differences: a `/RE/` address starts at the next line, not at the
cursor column (D077); a script line that holds only an address, and `set list`
or `1p` lines, do not abort the script as they do in nvi (nvi bugs) (D175, D331); the exit
status of a script that ends without `q` (nvi exits 1 in some cases, D345); a failing command whose argument holds a
`|` gives no "pending commands discarded" (D336, D358).

---

## 3. Options (`:set`)

Functional = the engine reads the option and it changes behavior. Inert (⚙️) =
settable so `:set all` still matches nvi, but nothing reads it yet. Classified by
auditing reads of each name outside `engine/options.go`.

| Option | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `altwerase` | yes | ✅ | ✅ | `^W` word erase in insert mode: three classes (word characters, other non-blanks, blanks), the first erased character's class ignored; setting it clears `ttywerase` and the other way round. Deliberate difference (D056): nvi leaves erased characters drawn until `<Esc>` |
| `autoindent` | yes | ✅ | ✅ | Deliberate difference (D594): does not act on text pasted in insert mode |
| `autoprint` | yes | ✅ | ✅ | ex `<`, `>`, `copy`, `delete`, `join`, `move`, `put`, `t`, `u`, `undo` print the current line; off in ex batch mode (`-s`) |
| `autowrite` | yes | 🟡 | 🟡 | honored by the nvi `file_m1` family (`:n`/`:prev`/`:rew`, tag jumps/pop/push, `^^`), by suspend and by `:!`. After a failed write it also writes an unmodified buffer again (catalog D523). Open: D567 the write before `:!` shows its "N lines, M characters" message; nvi writes silently |
| `backup` | yes | ✅ | ✅ | `:w` first copies the old file to the named backup; the value is expanded as a file name argument is (`%`, `#`, quotes, `~`, `$VAR`). Deliberate difference (D530): a current or alternate file name with a blank or a shell character in it is used as it is; nvi then refuses the write |
| `beautify` | yes | 🟡 | 🟡 | drops control characters (except tab and form feed) from vi input. Open: D562 ex-mode command lines and `:a`/`:i`/`:c` input keep them; nvi drops them |
| `cdpath` | yes | ✅ | ✅ | |
| `cedit` | yes | ✅ | ✅ | colon-line edit char; history, `<CR>` run and `:q` in the edit window match. govi only: it works at the `/` and `?` prompts too, on a history of searches (D601). Deliberate difference (D155): the edit window is named `[Command edit window]` in the status line; nvi shows its temp file |
| `columns` | yes | 🟡 | 🟡 | Open: D142 with split screens nvi backgrounds the other screens; a value set in a startup file is overridden by the terminal size. Deliberate difference (D506): a value larger than the terminal is not laid out wider than the terminal |
| `comment` | yes | ✅ | ✅ | vi starts on the first line after a leading `#` or `//` comment, or on the line that ends a leading `/* */` comment (D240) |
| `directory` | yes | ✅ | 🟡 | temp-file directory; default follows `$TMPDIR` like nvi, an unusable one gives the same error. Open: D242 GoVi.app's launcher still makes its temp file in `$TMPDIR` |
| `edcompatible` | yes | ✅ | ✅ | `:&` and `:s` without a pattern remember the `c` and `g` flags (a given flag toggles it); a new pattern unsets them |
| `errorbells` | yes | ⚙️ | ⚙️ | nvi never reads it either |
| `escapetime` | yes | ✅ | ✅ | times an `<Esc>` that may begin a terminal key sequence, as nvi times its terminal key maps (0 or `notimeout`: no limit), and a `:map` starting with `<Esc>`; GoVi.app gets keys as events, so a lone `<Esc>` is taken at once there. |
| `exrc` | yes | ✅ | ✅ | |
| `extended` | yes | ✅ | ✅ | extended regular expressions for search and `:s` |
| `filec` | yes | ✅ | ✅ | file-name completion char; completion verified equal. Deliberate differences: govi defaults it to `<tab>` (completion on out of the box) where nvi's default is empty (D141); it completes only where a command takes a file name, or `:fg` a screen's, and is an ordinary character elsewhere, where nvi completes any word on the `:` and `!` lines (D595). Deliberate difference (D594): a pasted tab does not complete. A blank in a completed name gets a backslash (D607) |
| `fileencoding` | yes | ⚙️ | ⚙️ | stored (default from the locale); no conversion. nvi built without wide-character support omits it (D138) |
| `flash` | yes | ✅ | ✅ | on by default: a bell flashes the screen, or beeps if the terminal cannot flash. Deliberate differences (D602): inside tmux, which drops the flash, the bell is rung; bells in quick succession give one flash, and typing does not wait for it. GoVi.app shows the window in inverse video for a moment |
| `hardtabs` | yes | ⚙️ | ⚙️ | nvi never reads it either |
| `iclower` | yes | ✅ | ✅ | ignore case in a search or `:s` pattern that has no upper-case letter |
| `ignorecase` | yes | ✅ | ✅ | |
| `inputencoding` | yes | ⚙️ | ⚙️ | stored (default from the locale); no conversion |
| `keytime` | yes | ✅ | ✅ | map-prefix wait in tenths of a second (default 6); after it the typed prefix is used as is; 0 never times out |
| `leftright` | yes | 🟡 | 🟡 | one screen row per line, the screen shifted sideways to the cursor in steps of `sidescroll` (nvi vs_paint 7e); a shifted row draws no line number, and no `~` past the end of the file; the colon line scrolls the same way on its one row. Open: D143 a burst of keys shifts per key (nvi skips the refresh while keys wait); tabs when the width is not a multiple of `tabstop` use govi's column rule; `wrapmargin` does not use nvi's column rule; incremental search does not shift the match into view. Deliberate difference (D492, D493): nvi hangs on a long line of tabs, and repaints text rows without line numbers while a shifted colon line is typed |
| `lines` | yes | 🟡 | 🟡 | Open: D142 with split screens nvi backgrounds the other screens; a value set in a startup file is overridden by the terminal size |
| `lisp` | yes | ⚙️ | ⚙️ | out of scope (barely in nvi); setting or clearing it says "The lisp option is not implemented", as in nvi. Open: D556 in batch mode `-e -l` nvi prints that message, govi prints nothing |
| `list` | yes | 🟡 | 🟡 | Open: D226 while typing at the end of a line nvi leaves a blank cell before the `$` (kept, ask first) |
| `lock` | yes | 🟡 | 🟡 | Open: D557 the message and prompt for a file another editor holds ("already locked, session is read-only") differ. Deliberate difference (D322): nvi adds "read lock was unavailable" on `:r` and `:w!` of the file it is editing |
| `magic` | yes | ✅ | ✅ | |
| `matchtime` | yes | ✅ | ✅ | |
| `mesg` | yes | ⚙️ | ⚙️ | nvi turns the terminal's write permission on or off; govi does not |
| `msgcat` | yes | ⚙️ | ⚙️ | message catalogs not used. Deliberate difference (D139): nvi reports an unreadable catalog path; govi stores it silently |
| `noprint` | yes | 🟡 | 🟡 | characters listed show as `\xNN` (`\ooo` with `octal`) on the screen and in `:p`, `:l`, `:#`; control characters stay `^X`; not applied to messages or the colon line. Open: D140 `print` has no effect, so with a character in both strings nvi shows it as is; D558 `:mkexrc` writes `set noprint=` for the empty value, nvi writes no line |
| `number` | yes | ✅ | ✅ | |
| `octal` | yes | 🟡 | 🟡 | with `noprint` or a non-printable character, shows `\ooo` instead of `\xNN` (C1 characters: `\205`). Open: D566 an invalid UTF-8 byte shows as `\xff` in govi and `\377` in nvi (nvi works by bytes, so there a valid multibyte character also comes out as octal bytes) |
| `open` | yes | ⚙️ | ⚙️ | out of scope |
| `optimize` | yes | ⚙️ | ⚙️ | out of scope (terminal draw hint) |
| `paragraphs` | yes | ✅ | ✅ | `{`/`}` stop at these macros and the `sections` ones. Deliberate difference (D518): with both options empty govi stops at no macro; nvi keeps the last non-empty list |
| `path` | yes | ✅ | ✅ | directories searched for a relative file name that is not in the current one, whenever a file is edited (`:e`, `:n`, file arguments, tags), but not on `:r`, as in nvi. Deliberate difference (D241): nvi passes over a directory with a one-letter name |
| `print` | yes | ⚙️ | ⚙️ | printable-char display is hardcoded, not driven by this option. Open: D140 nvi sends the characters in `print` to the terminal raw |
| `prompt` | yes | 🟡 | 🟡 | `noprompt` drops the ex `:` prompt. Open: D560 `:set noprompt` typed in a running ex session: nvi keeps showing the prompt, because ex only ever sets its prompt flag; govi drops it at once. Set with `-c` before the session starts, both drop it |
| `readonly` | yes | ✅ | ✅ | set at open for a file with no write permission. Deliberate difference (D110): `:w!` of such a file replaces it and keeps its mode; nvi says "Permission denied" |
| `recdir` | yes | ✅ | ✅ | recovery directory; also holds the safety copies a write makes before it truncates a file (see `writecopy`, catalog D522). Deliberate difference (D244, D132): recovery file names, the missing mail file and the recovered-file format differ |
| `redraw` | yes | ⚙️ | ⚙️ | out of scope (terminal draw hint) |
| `remap` | yes | ✅ | ✅ | on (the default): a map's RHS is mapped again as it is read, as nvi does (an RHS that begins with its own LHS does not map those keys again); a map that never ends runs until ^C, as in nvi, which has no limit. off: the RHS is sent literally. A cursor-key string in an RHS is that key, as in nvi (D517), and in command mode a map of `k` is for the Up key as well (D609). Deliberate difference (D159): with `noremap`, nvi does not map keys typed ahead in the same burst (an nvi bug); govi maps them |
| `report` | yes | ✅ | ✅ | |
| `ruler` | yes | ✅ | ✅ | |
| `scroll` | yes | 🟡 | 🟡 | the line count of ex `^D`; nvi's vi `^D`/`^U` use `defscroll` (a `^D` count), not this option, and nvi's `:z` is sized by `window`. `:set all` shows the nvi-derived default (window/2). Open: D564 with `scroll=0` ex `^D` prints nothing in nvi, one line in govi |
| `searchincr` | yes | ✅ | ✅ | incremental `/` and `?`. Deliberate difference (D144): `<CR>` after a pattern that is only partly matched runs the full search; nvi keeps the partial match |
| `sections` | yes | ✅ | ✅ | `[[`/`]]` stop at these macros, `{` and ^L lines |
| `secure` | yes | ✅ | ✅ | |
| `shell` | yes | 🟡 | 🟡 | shell for `:!`, filters and `:sh`. Deliberate difference (D412, D413): a relative shell name is searched on `$PATH` (nvi does not search); a filter whose shell cannot start leaves the lines in place (nvi deletes them). Open: D365 with an empty `shell`, `:r !` shows the message on the status row; nvi shows it on the screen with the continue prompt |
| `shellmeta` | yes | ✅ | ✅ | |
| `shiftwidth` | yes | ✅ | ✅ | |
| `showmatch` | yes | 🟡 | ✅ | Open: D371 `A)<Esc>` sent in one write still rings the bell for an unmatched `)` (the tcell frontend holds the `<Esc>`) |
| `showmode` | yes | ✅ | ✅ | Deliberate difference (D208): govi repaints at once while a command is pending (after `"`, a count, the first key of `d`), where nvi leaves the screen stale |
| `sidescroll` | yes | ✅ | ✅ | the step of the `leftright` shift; a large value puts the cursor column at the left of the screen |
| `slowopen` | yes | ⚙️ | ⚙️ | out of scope |
| `sourceany` | yes | ⚙️ | ⚙️ | Deliberate difference (D139): nvi refuses `:set sourceany` ("may never be turned on"); govi stores it |
| `tabstop` | yes | ✅ | ✅ | Deliberate difference (D470): with a `tabstop` larger than the screen, a tab on the colon line is cut at the margin; nvi leaves the screen unscrolled |
| `taglength` | yes | ✅ | ✅ | |
| `tags` | yes | ✅ | ✅ | Deliberate difference (D497): for an empty tags file nvi adds "Error: tags: Invalid argument" |
| `term` | yes | ⚙️ | ⚙️ | frontend owns the terminal type. Open: D139 `:set term=foo` ends the session in nvi ("foo: No such file or directory"); govi stores the value |
| `terse` | yes | ⚙️ | ⚙️ | nvi never reads it either |
| `tildeop` | yes | ✅ | ✅ | |
| `timeout` | yes | 🟡 | 🟡 | a map prefix times out after `keytime`. Open: D563 with `notimeout` nvi also holds a lone `<Esc>` (and a map that ends in one) until the next key; govi acts on it at once |
| `ttywerase` | yes | ✅ | ✅ | `^W` word erase in insert mode, tty style (blank and non-blank classes); setting it clears `altwerase`. Deliberate difference (D056): nvi leaves erased characters drawn until `<Esc>` |
| `verbose` | yes | 🟡 | 🟡 | vi errors that nvi only rings for show their message ("Search wrapped", "Already at end-of-file", "No changes to undo" and so on). Open: D565 no message for a failed `f` `F` `t` `T` ("x not found"), `;` `,` with no previous search, `'x` or `` `x `` for an unset mark, `%` with no match ("No match character on this line" / "Matching character not found") |
| `warn` | yes | ✅ | ✅ | `:!` and `!` with a modified buffer say "File modified since last write." (not in `-s` batch mode, not with `autowrite`) |
| `window` | yes | 🟡 | 🟡 | `:set window=N` resizes the vi map immediately (small-screen growth like `z<count>`) and drives the `^F`/`^B` page distance (`count*window-2`); tracks the terminal on resize unless explicitly set. Open: D529 `:set window=0` is stored as 1; nvi keeps 0 |
| `windowname` | yes | ✅ | ⚙️ | the terminal window's title is the file name, as it was given. Deliberate difference (D596): the title the window had comes back when the editor leaves the screen (nvi often leaves it empty), and terminals other than `xterm` are covered. GoVi.app's title bar always shows the file name |
| `wraplen` | yes | ✅ | ✅ | wraps lines at this many columns while typing in vi and in `:a` input (`wrapmargin` wins when both are set). Deliberate difference (D533): `R` crossing the margin loses one original character in nvi (an nvi bug); govi keeps it |
| `wrapmargin` | yes | ✅ | ✅ | Deliberate difference (D534): a value as large as the screen width wraps at every word; nvi never wraps then |
| `wrapscan` | yes | ✅ | ✅ | Deliberate difference (D201): where "Search wrapped" appears differs when keys are typed ahead |
| `writeany` | yes | ✅ | ✅ | |

### Options nvi has that govi omits entirely  *(5)*

| Option | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `combined` | yes | ❌ | ❌ | internal combined-char display flag (`OPT_NOSET`). nvi says "the combined option may never be turned on"; govi says "no combined option" (D561) |
| `modeline` | yes | ❌ | ❌ | deprecated/off in nvi; not ported. nvi says "the modeline option may never be turned on", govi "no modeline option"; its missing place shifts the later `:set all` columns by one (D139, D141, D298) |
| `w300` | yes | ❌ | ❌ | baud-rate window alias (`OPT_NDISP`); omitted. nvi accepts it silently; govi says "no w300 option" (D137, out of scope) |
| `w1200` | yes | ❌ | ❌ | baud-rate window alias (`OPT_NDISP`); omitted. nvi accepts it silently; govi says "no w1200 option" (D137, out of scope) |
| `w9600` | yes | ❌ | ❌ | baud-rate window alias (`OPT_NDISP`); omitted. nvi accepts it silently; govi says "no w9600 option" (D137, out of scope) |

### govi-only extension options (not in nvi)

This table is the register of every option govi has that nvi does not. Each new
govi-only option gets a row here (and in README.md's options table) when it is
added, for the planned annotated edition of the nvi reference manual. In the code
these options carry `govi: true` in engine/options.go: they are found by full
name or abbreviation only, never by a prefix.

| Option | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `foreground` | no | ⚙️ | ✅ | GUI text color; inert in terminal |
| `background` | no | ⚙️ | ✅ | GUI background color; inert in terminal |
| `mode` | no | ⚙️ | ✅ | GUI selection mode (terminal/gui/contextual) |
| `refresh` | no | ✅ | — | tcell repaint-throttle interval; GUI drives its own repaint |
| `tooltip` | no | — | ✅ | GUI word tooltips: off, hover, manual (default hover; nothing shows until `tooltipfile` is set); inert in terminal |
| `tooltipdelay` | no | — | ✅ | GUI tooltip hover delay in milliseconds (default 500) |
| `tooltipfile` | no | — | ✅ | GUI tooltip definitions file (gui/README.md) |
| `unicode` | no | ✅ | ✅ | On (default): `^X` takes up to 6 hex digits and enters a Unicode code point. Off: `^X` hex entry as in nvi, at most 2 digits entering a byte (0x80-0xff as a raw byte) |
| `bangcapture` | no | ✅ | ✅ (always on) | Off (terminal default): `:!cmd` runs on the terminal as in nvi -- the normal screen, the terminal as its input and output (interactive programs work), then the continue prompt there, where `:` runs another ex command; `:r !cmd` reads the terminal (its output still goes into the file), with the full-screen display kept and no prompt, as nvi's FILTER_READ; if it ends with a message (a utility killed by a signal; a nonzero exit fails silently, as in nvi) the message is written on the terminal and the continue prompt waits there. On: govi's capture -- the output is shown in the editor's output area over the screen, and `:r !cmd` gets an empty input. GoVi.app has no terminal to give (its host implements no `TerminalRunner`): always on, `:set nobangcapture` gives "set: the bangcapture option may not be turned off". `:mkexrc` writes it only when it is on in the terminal |
| `writecopy` | no | ✅ | ✅ | Number, default 256. A write goes into the file itself, as nvi's does (a link stays a link; owner, mode and inode are kept; devices can be written). Before it truncates an existing regular file, govi writes a safety copy of the text being written to the recovery directory, in its recovery-file format, so that if the write fails or is cut short `vi -r NAME` recovers the text; the failure message says so. `writecopy` is the largest text, in megabytes, that is copied: larger writes, and every write when it is 0, are made without the copy. When the copy cannot be made the write is refused, saying why, and `w!` writes without it. `:set all` lists it among govi's own options as `writecopy=256`; `:mkexrc` does not write it (D522) |
| `fixeol` | no | ✅ | ✅ | On (default): a write ends the file with a newline, as nvi's does. Off: a last line that was read without a newline is written without one. That goes for that line only: a line added after it gives both a newline, deleting it leaves a last line that has one, and undo brings the missing newline back. Then `J` and `:join` on the last line, and `:$join`, remove its newline (D600); nothing else takes one away. Whatever the setting, such a file is marked "[noeol]" on the line shown when it opens, by `^G` and `:f`, and by a write that leaves the newline out. `:set all` lists it among govi's own options; `:mkexrc` writes it only when it is off (D599) |
| `inverseerrors` | no | ✅ | ✅ | On (default): error messages are in inverse video, as nvi shows them -- on the status row (only the message text; in a row of messages joined with "; ", only the errors), in the output area, in ex mode (Q) and the startup output (the terminal's standout, as nvi: only when standard input is a terminal), and on the terminal after a `:!`. GoVi.app draws them the same way; selected text keeps the selection color. Off: they look like any other message. `:set all` lists it among govi's own options as `inverseerrors` / `noinverseerrors`; `:mkexrc` writes it only when it is off |
| `gopls` | no | ✅ | ✅ | Off (default): `^]` looks the word up in the tags files, as nvi does. On: `^]` in a file named `*.go` asks [gopls](https://go.dev/gopls), the Go language server, for the definition of the name under the cursor, so it finds the right one of several with the same name. The jump is a tag jump: `^T` returns, and a modified buffer is not left for another file. gopls sees the text of modified buffers, not the files. `:gopls` asks its other questions (govi-only ex commands, above). The option also turns on `:gr`, `:gc`, `:gi`, `:gd` and the vi commands `gr`, `gc`, `gi`, `gd`, `gn`, `gp` (govi-only vi commands, above). `:tag` and other files use the tags files as before; when gopls has no answer `^]` says so and does not try them. It is found in `PATH`, `$GOBIN`, `$GOPATH/bin` or `~/go/bin`, started by the first `^]` or `:gopls` for each module (the nearest `go.work`, else `go.mod`), and ended when the editor quits or by `:set nogopls` once no other screen has the option on; it takes several hundred megabytes. `^C` stops the wait for an answer. Refused with `secure` (gopls runs the go command). Not possible on the iPad, where no program can be run. `:set all` lists it among govi's own options; `:mkexrc` writes it only when it is on |

---

## 4. Command-line invocation

nvi parses `[-eFlRrSsv] [-c command] [-t tag] [-w size] [file ...]`
(`common/main.c`), plus the historic forms `+cmd` (= `-c cmd`) and a bare `-`
(= `-s`), and keys the startup mode off argv[0]: `ex`/`nex` start in ex mode,
`view`/`nview` start readonly.

| Invocation | nvi | govi | Notes |
|---|---|---|---|
| `file ...` args | yes | ✅ | multiple files build the args list. Deliberate differences: the file-entry status line reads "f: 5 lines, 30 characters" where nvi says "f: unmodified: line 1", with no "N files to edit" (D193); on an unreadable file govi exits with `govi: Error: ...` where nvi opens the editor and shows the error (D310) |
| no file | yes | ✅ | throwaway `$TMPDIR/vi.*` buffer, removed on exit |
| argv[0] `ex`/`nex` -> ex mode | yes | ✅ | govi adds the `goex` spelling (symlink/hardlink to the binary) |
| `-e` (ex mode) / `-v` (vi mode) | yes | 🟡 | with both, the last one wins, as in nvi. Open: D545 `vi -v f` with stdin a pipe: nvi refuses ("Vi's standard input and output must be a terminal", exit 1); govi tries /dev/tty and, with none, prints `cannot initialize terminal` and exits 0 |
| argv[0] `view`/`nview` -> readonly | yes | ✅ | govi adds the `goview` spelling |
| `-R` readonly | yes | ✅ | sets the functional `readonly` option. Deliberate difference (D193): on a missing file the status line says "new file: line 1", nvi "new file, readonly: line 1" |
| `-r` recover (list / named file) | yes | ✅ | same two forms. Deliberate differences: the list is sorted by recovery-file name, nvi lists in directory order (D354); the status line after `-r name` follows govi's file-entry text (D193); other users' recovery files are neither listed nor used (D603) |
| `-c command` / `+cmd` | yes | ✅ | runs after the file loads; may exit (`-c wq`); one -c only, like nvi. With a `-t` tag that is found, vi runs it as a colon command once vi starts (output and errors on the status row, as nvi). Deliberate difference (D411): in ex mode govi runs it on the tag line, where nvi drops it |
| `-t tag` | yes | ✅ | excludes `-r`, like nvi; with file args the args list matches nvi's. See `-c` for a `-t` together with `-c` (D411) |
| `-w size` | yes | ✅ | records the size pre-terminal; the first resize clamps and applies it (nvi f_window) |
| `-s` batch/silent (ex only) | yes | 🟡 | headless ex script on stdin, no prompts; implied by redirected stdin in ex mode (nvi G_SCRIPTED); errors in vi mode like nvi. Verified against the oracle binary-to-binary by `internal/conformance` TestExBatchBinaryConformance. Open: D485 with redirected stdin nvi also reads vi keys from that stdin. Deliberate difference (D330): with no TERM, or an unknown one, a script runs in govi; nvi stops with "unknown terminal type" and exit 1 |
| `-S` secure | yes | ✅ | sets the functional `secure` option |
| `-l` lisp + showmatch | yes | 🟡 | `showmatch` functional; `lisp` inert in both editors, and setting it says "The lisp option is not implemented" as in nvi. Open: D556 with `-e -l` and a piped stdin nvi prints that message at startup, govi prints nothing |
| `-F` (no snapshot) | error msg | ✅ | prints the same "no longer supported" warning and continues |
| `-` (= `-s`) historic | yes | ✅ | translated like `+cmd` (nvi v_obsolete) |
| `-n` skip startup files/EXINIT | no | ✅ | govi extension (nvi has no such flag; its `-s` also skips startup as part of batch mode, as does govi's) |
| `-N` skip the open-time recovery check | no | ✅ | govi extension: govi looks for a recovery file when it opens a file (nvi only for `-r`/`:recover`) and says "recovery file exists" (D352); `-N` turns that off. The look reads only headers of `recover.<name>.*`, says "Looking for recovery files; ^C to stop" after a second, and ^C stops it. Terminal only (GoVi.app always looks); never in ex batch mode |
| `-h`, `--help` | no | ✅ | govi extension: prints a summary of the flags and exits (nvi: "illegal option -- h", exit 1) |
| `-g` / `-G` GUI launch | no | ✅ | govi extensions (GoVi.app); `-G` = launch and wait |

---

## 5. Frontend-specific summary

| Feature | govi | GoVi.app | Notes |
|---|---|---|---|
| Split screens (`^W`, `:vsplit`, `:E`, `:resize`) | ✅ | ✅ | multi-pane rendering added to the grid frontend. Deliberate differences: `:Ta tag` then `:tagpop` in the new screen returns to the line where `:Ta` was typed, nvi to line 1 (D395); the rows behind the overlay are scrolled in govi, not in nvi, when ex output scrolls up over a screen not at the top of the file (D489) |
| Job control (`^Z`, `:stop`, `:suspend`) | ✅ | — | GUI does not implement `Suspender` |
| Shell escape (`:!`, `:shell`, `!` filter) | ✅ | 🟡 | both frontends implement `RunShell`; the terminal gives `:!cmd` the terminal (`TerminalRunner`) and `:r !cmd` the terminal as its input (`TermReader`), GoVi.app shows its captured output (`bangcapture` always on; nvi has no GUI, so there is no catalog entry). Open: D526 nvi passes the output of `!cmd` and `w !cmd` through raw, govi re-lines it; D531 `:!pwd` after `:cd` prints the logical path in govi, the physical one in nvi |
| Screen backgrounding (`:bg`/`:fg`) | ✅ | ✅ | engine-level screen management |
| Redraw (`^L`/`^R`) | ✅ | — | terminal forces a full `Sync()` to recover a corrupted tty; ordinary paints still diff to changed cells and coalesce bursts (`refresh`). GUI has no tty to corrupt. Deliberate difference (D437, D105): after a wrapped colon line is shortened the terminal keeps the extra blank row until the command ends and GoVi.app drops it, where nvi leaves the erased glyphs drawn |
| GoVi.app windows | — | 🟡 | Open: D441 a macOS window closed from another window's step skips its close prompt (the engine stays safe) |

---

## 6. Other known differences

Differences that belong to no single command or option above.

| Area | Difference | Status |
|---|---|---|
| Regular expressions | Deliberate difference (D359): `[\<]` and `[\>]` inside a bracket expression -- nvi rewrites `\<` there and fails with "RE error: invalid character class" (an nvi bug); govi takes `\` and `<` as members of the bracket | ✅ |
| Regular expressions | Deliberate difference (D460): `\>$`, `\<^` and `\<\<` -- nvi (Spencer's engine) steps the assertions one at a time and finds no match where the position satisfies both; govi matches (an nvi bug) | ✅ |
| File contents | Deliberate difference (D243): bytes that are not valid UTF-8 survive editing and `:w` unchanged, as in nvi, but govi draws each as `\xNN` (4 columns), so after `j` the cursor can land on another character than in nvi | ✅ |
| Ex addresses | Deliberate difference (D591): after a failed command with an address past the end of the file before `;` (`:9;1p`), nvi goes to line 1 and takes the next key to dismiss its messages; govi goes to the last line and takes the key as a command | ✅ |
| Locale | Deliberate difference (D575): the terminal and the file are UTF-8 whatever character set `LC_ALL`, `LC_CTYPE` or `LANG` names. Bytes typed reach the file unchanged, as in nvi; nvi shows non-ASCII text as `\xNN` in the C locale and converts in others | ✅ |
| Startup files | Open: D323 with `EXINIT='set lines=6|...'` nvi starts on row 5, govi on the terminal's last row; D356 an `EXINIT` `set lines=` does not survive the first screen (`:set lines?` says 24 in govi, the set value in nvi) | 🟡 |
| Startup prompt | Deliberate differences: a `:` or `/` line as the first command at the "Press Enter to continue" prompt shows "Interrupted" alone where nvi shows a two-line page, and nvi blanks the status text after `^G` (D342, as D291); keys typed ahead at that prompt echo `:1p` on its own row where nvi overwrites the prompt (D482, D178) | ✅ |

---

## Bottom line

- **Vi command mode:** complete. Every key nvi binds is implemented, including
  `^L`/`^R` (force full redraw via tcell `Sync()`, for recovering a tty another
  program corrupted). Of the 102 vi-command rows in section 1, 78 match nvi and
  24 are marked 🟡: each has at least one open difference, listed in its Notes by its
  catalog number.
- **Ex commands:** 73 of the 78 ex-command rows are implemented, 50 matching nvi
  and 23 marked 🟡 for open differences. The 5 not implemented are out of scope
  by design: `:open`, `:perl`, `:perldo`, `:script`, `:tcl`. `^D` scroll and
  `:mkexrc` are implemented.
- **Options:** 76 nvi options are settable: 61 are functional (45 match nvi, 16
  have an open difference) and 15 are inert placeholders (several inert by
  design: scripting/terminal-optimization hints). 5 nvi options are omitted
  entirely (`combined`, `modeline` and the `w300`/`w1200`/`w9600` baud-rate window
  aliases), so govi's `:set all` is not a literal superset of nvi's. govi adds 13
  options of its own, for the GUI, the renderer, `^X` hex entry, `:!` capture,
  safe writes, the final newline, error display and gopls.
- **Command line:** every nvi flag is accepted (section 4), including ex batch
  `-s`, the `ex`/`view` program names (plus `goex`/`goview` spellings) and the
  historic `+cmd`/`-` forms; 3 rows (`-v`, `-s`, `-l`) carry an open difference.
  govi adds `-h` (help), `-n` (skip startup files), `-N` (skip the govi-only look for recovery
  files on open) and the `-g`/`-G` GUI launchers.
- **Catalog:** `NVI_OPERATIONS_DIVERGENCES.md` holds 609 entries (D001-D609).
  464 are fixed or closed (they match nvi now, apart from remainders noted in
  Notes), 109 are deliberate (kept on purpose, or out of scope, wholly or in
  part) and 36 are open. Every open one is cited above by its number.
- **Evidence:** each difference named here points to its catalog entry, which
  records the keys, the nvi result and the govi result. The rows were first
  verified against nvi 1.81.6 through the goterm harness (or by source reading
  where the PTY model cannot drive a feature); see the historical
  [`parity-review.md`](../historical/parity-review.md) for the row-by-row
  evidence of that review.
