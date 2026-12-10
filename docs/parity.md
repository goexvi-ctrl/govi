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

Editing behavior is identical between the two; the columns diverge only for
frontend-specific features (job control, redraw, GUI-only options).

The authoritative behavior spec is the official manual in [`nvi.md`](nvi.md);
[`nvi-index.md`](nvi-index.md) maps every command/option to its line there, so a
parity row can be checked against the source description quickly.

**Status legend**

| Status | Meaning |
|--------|---------|
| ✅ | Implemented; matches nvi |
| 🟡 | Implemented with a known gap/simplification |
| ⚙️ | Settable/recognized but does not drive behavior (inert) |
| ❌ | Not implemented |
| — | Not applicable to this frontend |

---

## 1. Vi command-mode commands

### Control keys

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `^A` | yes | ✅ | ✅ | search forward for cursor word |
| `^B` | yes | ✅ | ✅ | scroll up by screens |
| `^C` | yes | ✅ | ✅ | interrupt. Both frontends cancel a partial `:` line and abort an in-progress search / `:s` / `:g` / `:!` (kills the child) / `:w`. GoVi.app runs engine input on a serial queue, so a ^C reaches `Engine.Interrupt` while a command is running |
| `^D` | yes | ✅ | ✅ | scroll down half screen (sets count) |
| `^E` | yes | 🟡 | 🟡 | scroll down by lines; matches nvi on non-wrapping files, but scrolls by logical line rather than screen row, so wrapped lines differ (GOTERM_DIVERGENCES #44) |
| `^F` | yes | ✅ | ✅ | scroll down by screens |
| `^G` | yes | 🟡 | 🟡 | file status; a message too long for one line lands truncated on govi's status line where nvi pages it into a `+=+=` overlay (info-message pagination, GOTERM_DIVERGENCES "Inconclusive") |
| `^H` | yes | ✅ | ✅ | move left; arrives as Backspace (normalizeKey->`h`). A raw Ctrl-`h` rune is unbound |
| `^J` | yes | ✅ | ✅ | move down by lines |
| `^L` | yes | ✅ | — | force full redraw (tcell `Sync()`), recovering a tty another program corrupted. GUI has no tty to corrupt |
| `^M` | yes | ✅ | ✅ | move down to first non-blank |
| `^N` | yes | ✅ | ✅ | move down by lines |
| `^P` | yes | ✅ | ✅ | move up by lines |
| `^R` | yes | ✅ | — | force full redraw (alias of `^L`). GUI has no tty to corrupt |
| `^T` | yes | ✅ | ✅ | tag pop |
| `^U` | yes | ✅ | ✅ | scroll up half screen (sets count) |
| `^V` | yes | ✅ | ✅ | literal character input (insert mode) |
| `^W` | yes | ✅ | ✅ | switch to next split screen |
| `^Y` | yes | 🟡 | 🟡 | scroll up by lines; same wrapped-line granularity gap as `^E` (GOTERM_DIVERGENCES #44) |
| `^Z` | yes | ✅ | — | suspend; GUI has no job control (Suspender unimplemented) |
| `^[` | yes | ✅ | ✅ | escape / cancel partial command (clears a pending operator, register, or count; bells for a count-only or idle `^[`) |
| `^\` | yes | 🟡 | 🟡 | switch to ex mode; same ex-screen layout difference as `Q` |
| `^]` | yes | ✅ | ✅ | tag push for cursor word |
| `^^` | yes | ✅ | ✅ | switch to alternate file |

### Punctuation and digits

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `<space>` | yes | ✅ | ✅ | move right by columns |
| `!` | yes | ✅ | ✅ | filter lines through a command (operator) |
| `#` | yes | ✅ | ✅ | increment/decrement number under cursor |
| `$` | yes | ✅ | ✅ | move to last column |
| `%` | yes | ✅ | ✅ | move to match |
| `&` | yes | ✅ | ✅ | repeat last substitution |
| `'` | yes | ✅ | ✅ | move to mark (first non-blank) |
| `(` | yes | ✅ | ✅ | move back sentence |
| `)` | yes | ✅ | ✅ | move forward sentence |
| `+` | yes | ✅ | ✅ | move down to first non-blank |
| `,` | yes | ✅ | ✅ | reverse last F/f/T/t |
| `-` | yes | ✅ | ✅ | move up to first non-blank |
| `.` | yes | ✅ | ✅ | repeat last change |
| `/` | yes | ✅ | ✅ | search forward |
| `0` | yes | ✅ | ✅ | move to first column |
| `:` | yes | ✅ | ✅ | ex command line |
| `;` | yes | ✅ | ✅ | repeat last F/f/T/t |
| `<` | yes | ✅ | ✅ | shift left (operator) |
| `>` | yes | ✅ | ✅ | shift right (operator) |
| `?` | yes | ✅ | ✅ | search backward |
| `@` | yes | ✅ | ✅ | execute buffer |
| `[[` | yes | ✅ | ✅ | move back section |
| `]]` | yes | ✅ | ✅ | move forward section |
| `^` | yes | ✅ | ✅ | move to first non-blank |
| `_` | yes | ✅ | ✅ | move to first non-blank (count-1 lines down) |
| `` ` `` | yes | ✅ | ✅ | move to mark (exact column) |
| `{` | yes | ✅ | ✅ | move back paragraph |
| `\|` | yes | ✅ | ✅ | move to column |
| `}` | yes | ✅ | ✅ | move forward paragraph |
| `~` | yes | ✅ | ✅ | reverse case |

### Letters

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `A` | yes | ✅ | ✅ | append at end of line |
| `B` | yes | ✅ | ✅ | move back bigword |
| `C` | yes | ✅ | ✅ | change to end of line |
| `D` | yes | ✅ | ✅ | delete to end of line |
| `E` | yes | ✅ | ✅ | move to end of bigword |
| `F` | yes | ✅ | ✅ | backward char search in line |
| `G` | yes | ✅ | ✅ | move to line |
| `H` | yes | ✅ | ✅ | move to top of screen |
| `I` | yes | ✅ | ✅ | insert before first non-blank |
| `J` | yes | ✅ | ✅ | join lines |
| `L` | yes | ✅ | ✅ | move to bottom of screen |
| `M` | yes | ✅ | ✅ | move to middle of screen |
| `N` | yes | ✅ | ✅ | reverse last search |
| `O` | yes | ✅ | ✅ | open line above |
| `P` | yes | ✅ | ✅ | paste before cursor |
| `Q` | yes | 🟡 | 🟡 | switch to ex mode; works, but govi clears to a `:` prompt screen where nvi keeps the buffer text visible (GOTERM_DIVERGENCES #29 cosmetic note) |
| `R` | yes | ✅ | ✅ | replace characters |
| `S` | yes | ✅ | ✅ | substitute line(s) |
| `T` | yes | ✅ | ✅ | backward to-char search in line |
| `U` | yes | ✅ | ✅ | restore current line |
| `W` | yes | ✅ | ✅ | move to next bigword |
| `X` | yes | ✅ | ✅ | delete char before cursor |
| `Y` | yes | ✅ | ✅ | yank line |
| `ZZ` | yes | ✅ | ✅ | write (if modified, or, unlike nvi, if the last write failed: catalog D523) and exit; a failed write keeps govi running. `ZQ` is not an nvi command; govi bells |
| `a` | yes | ✅ | ✅ | append after cursor |
| `b` | yes | ✅ | ✅ | move back word |
| `c` | yes | ✅ | ✅ | change to motion (operator) |
| `d` | yes | ✅ | ✅ | delete to motion (operator) |
| `e` | yes | ✅ | ✅ | move to end of word |
| `f` | yes | ✅ | ✅ | forward char search in line |
| `h` | yes | ✅ | ✅ | move left |
| `i` | yes | ✅ | ✅ | insert before cursor |
| `j` | yes | ✅ | ✅ | move down |
| `k` | yes | ✅ | ✅ | move up |
| `l` | yes | ✅ | ✅ | move right |
| `m` | yes | ✅ | ✅ | set mark |
| `n` | yes | ✅ | ✅ | repeat last search |
| `o` | yes | ✅ | ✅ | open line below |
| `p` | yes | ✅ | ✅ | paste after cursor |
| `r` | yes | ✅ | ✅ | replace one char |
| `s` | yes | ✅ | ✅ | substitute char |
| `t` | yes | ✅ | ✅ | forward to-char search in line |
| `u` | yes | ✅ | ✅ | undo (toggles undo/redo like nvi) |
| `w` | yes | ✅ | ✅ | move to next word |
| `x` | yes | ✅ | ✅ | delete char |
| `y` | yes | ✅ | ✅ | yank to motion (operator) |
| `z` | yes | ✅ | ✅ | reposition screen (`z<CR>`/`z.`/`z-`) |

*Not bound in nvi (so absent from govi too, correctly): `g` (`v_cmd.c:407` is
`{NULL}`; govi bells "g isn't a vi command"), `K`, `v`, `V`, `^O`, `^_`, `=`.*

---

## 2. Ex commands

| Command | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `^D` (scroll) | yes | ❌ | ❌ | ex-mode line scroll; not implemented |
| `!` | yes | ✅ | ✅ | filter/run shell command |
| `#` | yes | ✅ | ✅ | display numbered lines |
| `&` | yes | ✅ | ✅ | repeat substitution |
| `*` | yes | ✅ | ✅ | execute buffer (alias of `@`). Deliberate difference: nvi's bare `:*` carries no default address, so address-taking buffer contents fail ("address of 0"); govi runs the buffer like `:@` |
| `<` | yes | ✅ | ✅ | shift left |
| `=` | yes | ✅ | ✅ | print line number |
| `>` | yes | ✅ | ✅ | shift right |
| `@` | yes | ✅ | ✅ | execute buffer |
| `append` | yes | 🟡 | 🟡 | buffer result correct; nvi enters its scrolled "ex input mode" display, govi keeps the vi screen (GOTERM_DIVERGENCES #28) |
| `abbreviate` | yes | ✅ | ✅ | |
| `args` | yes | 🟡 | 🟡 | list correct; a list too long for one line meets the info-message pagination gap (see `^G`) |
| `bg` | yes | ✅ | ✅ | background current screen |
| `change` | yes | 🟡 | 🟡 | same ex-input display difference as `append` (#28) |
| `cd` | yes | ✅ | ✅ | |
| `chdir` | yes | ✅ | ✅ | |
| `copy` | yes | ✅ | ✅ | |
| `cscope` | yes | ✅ | ✅ | add/find/reset/kill/help + `:display connections` |
| `delete` | yes | ✅ | ✅ | |
| `display` | yes | 🟡 | 🟡 | buffers / connections / screens / tags all answer; `screens` matches, but `buffers` omits nvi's default-buffer row and mode annotations, and `tags` omits the origin stack frame and aligns differently |
| `edit` | yes | ✅ | ✅ | after a failed write, refuses without `!` (catalog D523; see `quit`) |
| `ex` | yes | ✅ | ✅ | alias of `:edit` (nvi `:ex` = `ex_edit`, not a mode switch); added to `exCmds` |
| `exusage` | yes | ✅ | ✅ | |
| `file` | yes | 🟡 | 🟡 | same long-message pagination caveat as `^G` |
| `fg` | yes | ✅ | ✅ | foreground a backgrounded screen |
| `global` | yes | ✅ | ✅ | |
| `help` | yes | ✅ | ✅ | |
| `insert` | yes | 🟡 | 🟡 | same ex-input display difference as `append` (#28) |
| `join` | yes | ✅ | ✅ | |
| `k` | yes | ✅ | ✅ | set mark (alias of `mark`) |
| `list` | yes | ✅ | ✅ | |
| `move` | yes | ✅ | ✅ | |
| `mark` | yes | ✅ | ✅ | |
| `map` | yes | 🟡 | 🟡 | with no argument lists the maps as nvi does, but not nvi's terminal cursor-key entries (govi's cursor keys are not maps) or the terminal key a `#N` map is bound to |
| `mkexrc` | yes | ❌ | ❌ | write current settings to `.exrc`; not implemented |
| `next` | yes | ✅ | ✅ | after a failed write, refuses without `!`, as do `:prev` and `:rew` (catalog D523; see `quit`) |
| `number` | yes | ✅ | ✅ | |
| `open` | yes | ❌ | ❌ | out of scope (also unimplemented in nvi) |
| `perl` | yes | ❌ | ❌ | out of scope (scripting) |
| `perldo` | yes | ❌ | ❌ | out of scope (scripting) |
| `preserve` | yes | ✅ | ✅ | snapshot goes to `recdir` and survives a clean exit for `-r` recovery; govi writes no companion recover-mail file (nvi's second entry) |
| `previous` | yes | ✅ | ✅ | |
| `print` | yes | ✅ | ✅ | |
| `put` | yes | ✅ | ✅ | |
| `quit` | yes | ✅ | ✅ | Deliberate difference (catalog D523, user decision): after any failed write -- whole buffer or a range, this file or another, append or not -- `:q`, and the other commands that leave the buffer (`:e`, `:n`, `:prev`, `:rew`, the tag commands, `^^`, `:recover`), refuse without `!` with "The last write of NAME failed; write or use ! to override", even when the buffer had no changes; nvi lets them go ahead (after a truncated write the file's text is then lost). A later successful write of the whole buffer clears this. A refused write (read-only, file exists, partial range, newer on disk, backup failure, no safety copy) does not count, as it leaves the file alone. GoVi.app's close-window warning covers it too. Not yet: `:cd`'s refusal and the `:!` "modified" warning ignore it, and `^G` and showmode still call such a buffer unmodified |
| `read` | yes | ✅ | ✅ | |
| `recover` | yes | ✅ | ✅ | govi extension: `:recover` also takes the path of a recovery file (`:recover /var/tmp/vi.recover/recover.f.txt.123`) and recovers that one; nvi accepts only a file name (catalog D353, kept) |
| `resize` | yes | ✅ | ✅ | grow/shrink current split |
| `rewind` | yes | ✅ | ✅ | |
| `s` (substitute) | yes | ✅ | ✅ | Deliberate difference in the replacement's case escapes (catalog D090): a mode `\U` / `\L` after a pending one-shot `\u` / `\l` keeps the one-shot, so `\u\L&` capitalizes (`hELLO` -> `Hello`) and `\l\UBAR` gives `bAR`; nvi keeps one case state, so the mode drops the one-shot (`hello`, `BAR`). The rest is nvi's: a one-shot after a mode ends the mode (`\Ubar\ubaz` -> `BARBaz`, `\L\uXX\E!` -> `XX!`), `\e` / `\E` end a mode and a pending one-shot alike, and a later one-shot or mode replaces an earlier one of the same kind |
| `script` | yes | ❌ | ❌ | out of scope (scripting windows) |
| `set` | yes | ✅ | ✅ | |
| `shell` | yes | ✅ | ✅ | interactive shell (both frontends implement RunShell) |
| `source` | yes | ✅ | ✅ | |
| `stop` | yes | ✅ | — | job control; terminal only |
| `suspend` | yes | ✅ | — | job control; terminal only |
| `t` (copy) | yes | ✅ | ✅ | |
| `tag` | yes | ✅ | ✅ | |
| `tagnext` | yes | ✅ | ✅ | |
| `tagpop` | yes | ✅ | ✅ | |
| `tagprev` | yes | ✅ | ✅ | |
| `tagtop` | yes | ✅ | ✅ | |
| `tcl` | yes | ❌ | ❌ | out of scope (scripting) |
| `undo` | yes | ✅ | ✅ | |
| `unabbreviate` | yes | ✅ | ✅ | |
| `unmap` | yes | ✅ | ✅ | |
| `v` (vglobal) | yes | ✅ | ✅ | |
| `version` | yes | ✅ | ✅ | |
| `visual` / `vi` | yes | ✅ | ✅ | ex->vi switch; vi-mode `:vi[sual] file` edits that file (nvi C_VISUAL_VI is `ex_edit`), `:Vi` opens it in a split |
| `viusage` | yes | ✅ | ✅ | |
| `vsplit` | yes | ✅ | ✅ | |
| `write` | yes | ✅ | ✅ | Writes into the file itself, as nvi does: a link stays a link, hard links see the new text, and the inode, owner and mode are kept (catalog D522). Deliberate differences: (1) before it truncates an existing regular file, govi writes a safety copy of the text to `recdir` in its recovery-file format (option `writecopy`; for another file or an unnamed buffer the copy is named for the target, so `vi -r TARGET` recovers it); if the copy cannot be made the write is refused, saying why ("NAME: no safety copy (WHY), not written; use ! to override"), and `w!` writes without it -- nvi truncates regardless. (2) When a write fails after the truncation, nvi's "NAME: WARNING: FILE TRUNCATED" is followed by "The text is in a recovery file; recover it with vi -r NAME", and that copy is kept, even across `:q!` and a clean exit, until a later write of the whole buffer to that file succeeds. (3) A ^C before the truncation leaves the file untouched; a ^C during the write is reported as a failed write (nvi counts an interrupted write as a success). (4) A forced write (`w!`) of a file without write permission replaces it and keeps its mode (catalog D110, user decision; nvi: Permission denied); only this case uses a temp file and rename. (5) Any failed write makes leaving the buffer need `!` (see `quit`; catalog D523) |
| `wn` | yes | ✅ | ✅ | write and go to next file |
| `wq` | yes | ✅ | ✅ | the write is as `write` (safety copy, catalog D522); a failed write keeps govi running |
| `xit` | yes | ✅ | ✅ | writes if the buffer is modified or, unlike nvi, if the last write failed (catalog D523); the write is as `write` |
| `yank` | yes | ✅ | ✅ | |
| `z` | yes | ✅ | ✅ | window of lines around a line (`-` `.` `+` `^` `=`, count, `#` `l` `p` flags), sized by the `window` option as in nvi; in vi the lines go to the output overlay |
| `~` | yes | ✅ | ✅ | |

**Missing ex commands:** `^D`, `mkexrc` (two real gaps); plus
`open`, `perl`, `perldo`, `script`, `tcl` (out of scope by design).

---

## 3. Options (`:set`)

Functional = the engine reads the option and it changes behavior. Inert (⚙️) =
settable so `:set all` still matches nvi, but nothing reads it yet. Classified by
auditing reads of each name outside `engine/options.go`.

| Option | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `altwerase` | yes | ⚙️ | ⚙️ | word-erase variant not wired |
| `autoindent` | yes | ✅ | ✅ | |
| `autoprint` | yes | ⚙️ | ⚙️ | ex auto-print not wired |
| `autowrite` | yes | ✅ | ✅ | honored by the nvi `file_m1` family (`:n`/`:prev`/`:rew`, tag jumps/pop/push, `^^`) and suspend; the historic `:!`-warns-first corner is not wired. After a failed write it also writes an unmodified buffer again (catalog D523) |
| `backup` | yes | ⚙️ | ⚙️ | |
| `beautify` | yes | ⚙️ | ⚙️ | |
| `cdpath` | yes | ✅ | ✅ | |
| `cedit` | yes | ⚙️ | ⚙️ | colon-line edit char not wired |
| `columns` | yes | ✅ | ✅ | |
| `comment` | yes | ⚙️ | ⚙️ | |
| `directory` | yes | ⚙️ | ⚙️ | temp-file dir not wired; default follows `$TMPDIR` like nvi |
| `edcompatible` | yes | ⚙️ | ⚙️ | |
| `errorbells` | yes | ⚙️ | ⚙️ | govi always signals errors |
| `escapetime` | yes | ✅ | ✅ | times an `<Esc>` that may begin a terminal key sequence, as nvi times its terminal key maps (0 or `notimeout`: no limit), and a `:map` starting with `<Esc>`; GoVi.app gets keys as events, so a lone `<Esc>` is taken at once there |
| `exrc` | yes | ✅ | ✅ | |
| `extended` | yes | ⚙️ | ⚙️ | extended-regex toggle not wired |
| `filec` | yes | ✅ | ✅ | file-name completion char; completion verified equal, but govi defaults it to `<tab>` (completion on out of the box) where nvi's default is empty |
| `flash` | yes | ⚙️ | ⚙️ | visual bell not wired |
| `hardtabs` | yes | ⚙️ | ⚙️ | |
| `iclower` | yes | ⚙️ | ⚙️ | |
| `ignorecase` | yes | ✅ | ✅ | |
| `keytime` | yes | ⚙️ | ⚙️ | |
| `leftright` | yes | ✅ | ✅ | one screen row per line, the screen shifted sideways to the cursor in steps of `sidescroll` (nvi vs_paint 7e); a shifted row draws no line number, and no `~` past the end of the file; the colon line scrolls the same way on its one row |
| `lines` | yes | ✅ | ✅ | |
| `lisp` | yes | ⚙️ | ⚙️ | out of scope (barely in nvi); setting or clearing it says "The lisp option is not implemented", as in nvi |
| `list` | yes | ✅ | ✅ | |
| `lock` | yes | ✅ | ✅ | |
| `magic` | yes | ✅ | ✅ | |
| `matchtime` | yes | ✅ | ✅ | |
| `mesg` | yes | ⚙️ | ⚙️ | |
| `msgcat` | yes | ⚙️ | ⚙️ | message catalogs not used |
| `number` | yes | ✅ | ✅ | |
| `octal` | yes | ⚙️ | ⚙️ | |
| `open` | yes | ⚙️ | ⚙️ | out of scope |
| `optimize` | yes | ⚙️ | ⚙️ | out of scope (terminal draw hint) |
| `paragraphs` | yes | ✅ | ✅ | `{`/`}` stop at these macros and the `sections` ones. With both options empty govi stops at no macro; nvi keeps the last non-empty list |
| `path` | yes | ⚙️ | ⚙️ | |
| `print` | yes | ⚙️ | ⚙️ | option value never read; printable-char display is hardcoded, not driven by this option |
| `prompt` | yes | ⚙️ | ⚙️ | ex `:` prompt always shown |
| `readonly` | yes | ✅ | ✅ | |
| `recdir` | yes | ✅ | ✅ | recovery directory; also holds the safety copies a write makes before it truncates a file (see `writecopy`, catalog D522) |
| `redraw` | yes | ⚙️ | ⚙️ | out of scope (terminal draw hint) |
| `remap` | yes | 🟡 | 🟡 | on (the default): a map's RHS is mapped again as it is read, as nvi does (an RHS that begins with its own LHS does not map those keys again); a map that never ends runs until ^C, as in nvi, which has no limit. off: the RHS is sent literally. A cursor-key string in an RHS is not turned into the key (nvi's terminal keys are maps) |
| `report` | yes | ✅ | ✅ | |
| `ruler` | yes | ✅ | ✅ | |
| `scroll` | yes | ⚙️ | ⚙️ | matches nvi in vi mode anyway: nvi's `^D`/`^U` use `defscroll` (a `^D` count), not this option; nvi reads `scroll` only in ex contexts govi lacks (ex `^D`); nvi's `:z` is sized by `window`, not `scroll`. `:set all` shows the nvi-derived default (window/2) |
| `searchincr` | yes | ✅ | ✅ | incremental `/` and `?`. `<CR>` after a pattern that is only partly matched runs the full search; nvi keeps the partial match (D144, awaiting a decision) |
| `sections` | yes | ✅ | ✅ | `[[`/`]]` stop at these macros, `{` and ^L lines |
| `secure` | yes | ✅ | ✅ | |
| `shell` | yes | ✅ | ✅ | |
| `shellmeta` | yes | ✅ | ✅ | |
| `shiftwidth` | yes | ✅ | ✅ | |
| `showmatch` | yes | ✅ | ✅ | |
| `showmode` | yes | ✅ | ✅ | |
| `sidescroll` | yes | ✅ | ✅ | the step of the `leftright` shift; a large value puts the cursor column at the left of the screen |
| `slowopen` | yes | ⚙️ | ⚙️ | out of scope |
| `sourceany` | yes | ⚙️ | ⚙️ | |
| `tabstop` | yes | ✅ | ✅ | |
| `taglength` | yes | ✅ | ✅ | |
| `tags` | yes | ✅ | ✅ | |
| `term` | yes | ⚙️ | ⚙️ | frontend owns the terminal type |
| `terse` | yes | ⚙️ | ⚙️ | |
| `tildeop` | yes | ✅ | ✅ | |
| `timeout` | yes | ⚙️ | ⚙️ | |
| `ttywerase` | yes | ⚙️ | ⚙️ | |
| `verbose` | yes | ⚙️ | ⚙️ | |
| `warn` | yes | ⚙️ | ⚙️ | |
| `window` | yes | ✅ | ✅ | `:set window=N` resizes the vi map immediately (small-screen growth like `z<count>`) and drives the `^F`/`^B` page distance (`count*window-2`); tracks the terminal on resize unless explicitly set |
| `windowname` | yes | ⚙️ | ⚙️ | |
| `wraplen` | yes | ⚙️ | ⚙️ | `wrapmargin` is used instead |
| `wrapmargin` | yes | ✅ | ✅ | |
| `wrapscan` | yes | ✅ | ✅ | |
| `writeany` | yes | ✅ | ✅ | |

### Options nvi has that govi omits entirely  *(8)*

| Option | nvi | govi | GoVi.app | Notes |
|---|---|---|---|---|
| `combined` | yes | ❌ | ❌ | internal combined-char display flag (`OPT_NOSET`) |
| `fileencoding` | yes | ❌ | ❌ | encoding support not ported |
| `inputencoding` | yes | ❌ | ❌ | encoding support not ported |
| `modeline` | yes | ❌ | ❌ | deprecated/off in nvi; not ported |
| `noprint` | yes | ❌ | ❌ | companion to `print`; not ported |
| `w300` | yes | ❌ | ❌ | baud-rate window alias (`OPT_NDISP`); omitted |
| `w1200` | yes | ❌ | ❌ | baud-rate window alias (`OPT_NDISP`); omitted |
| `w9600` | yes | ❌ | ❌ | baud-rate window alias (`OPT_NDISP`); omitted |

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
| `inverseerrors` | no | ✅ | ✅ | On (default): error messages are in inverse video, as nvi shows them -- on the status row (only the message text; in a row of messages joined with "; ", only the errors), in the output area, in ex mode (Q) and the startup output (the terminal's standout, as nvi: only when standard input is a terminal), and on the terminal after a `:!`. GoVi.app draws them with its highlight. Off: they look like any other message. `:set all` lists it among govi's own options as `inverseerrors` / `noinverseerrors`; `:mkexrc` writes it only when it is off |

---

## 4. Command-line invocation

nvi parses `[-eFlRrSsv] [-c command] [-t tag] [-w size] [file ...]`
(`common/main.c`), plus the historic forms `+cmd` (= `-c cmd`) and a bare `-`
(= `-s`), and keys the startup mode off argv[0]: `ex`/`nex` start in ex mode,
`view`/`nview` start readonly.

| Invocation | nvi | govi | Notes |
|---|---|---|---|
| `file ...` args | yes | ✅ | multiple files build the args list |
| no file | yes | ✅ | throwaway `$TMPDIR/vi.*` buffer, removed on exit |
| argv[0] `ex`/`nex` -> ex mode | yes | ✅ | govi adds the `goex` spelling (symlink/hardlink to the binary) |
| `-e` (ex mode) / `-v` (vi mode) | yes | ✅ | with both, govi lets `-v` win (nvi: last one wins) |
| argv[0] `view`/`nview` -> readonly | yes | ✅ | govi adds the `goview` spelling |
| `-R` readonly | yes | ✅ | sets the functional `readonly` option |
| `-r` recover (list / named file) | yes | ✅ | same two forms |
| `-c command` / `+cmd` | yes | ✅ | runs after the file loads; may exit (`-c wq`); one -c only, like nvi. With a `-t` tag that is found, vi runs it as a colon command once vi starts (output and errors on the status row, as nvi); in ex govi runs it on the tag line, where nvi drops it (D411) |
| `-t tag` | yes | ✅ | excludes `-r`, like nvi; with file args nvi puts the tag file first in the args list, govi jumps after opening them |
| `-w size` | yes | ✅ | records the size pre-terminal; the first resize clamps and applies it (nvi f_window) |
| `-s` batch/silent (ex only) | yes | ✅ | headless ex script on stdin, no prompts; implied by redirected stdin in ex mode (nvi G_SCRIPTED); errors in vi mode like nvi. Verified against the oracle binary-to-binary by `internal/conformance` TestExBatchBinaryConformance |
| `-S` secure | yes | ✅ | sets the functional `secure` option |
| `-l` lisp + showmatch | yes | ✅ | `showmatch` functional; `lisp` inert in both editors |
| `-F` (no snapshot) | error msg | ✅ | prints the same "no longer supported" warning and continues |
| `-` (= `-s`) historic | yes | ✅ | translated like `+cmd` (nvi v_obsolete) |
| `-n` skip startup files/EXINIT | no | ✅ | govi extension (nvi has no such flag; its `-s` also skips startup as part of batch mode, as does govi's) |
| `-N` skip the open-time recovery check | no | ✅ | govi extension: govi looks for a recovery file when it opens a file (nvi only for `-r`/`:recover`) and says "recovery file exists"; `-N` turns that off. The look reads only headers of `recover.<name>.*`, says "Looking for recovery files; ^C to stop" after a second, and ^C stops it. Terminal only (GoVi.app always looks); never in ex batch mode |
| `-g` / `-G` GUI launch | no | ✅ | govi extensions (GoVi.app); `-G` = launch and wait |

---

## 5. Frontend-specific summary

| Feature | govi | GoVi.app | Notes |
|---|---|---|---|
| Split screens (`^W`, `:vsplit`, `:E`, `:resize`) | ✅ | ✅ | multi-pane rendering added to the grid frontend |
| Job control (`^Z`, `:stop`, `:suspend`) | ✅ | — | GUI does not implement `Suspender` |
| Shell escape (`:!`, `:shell`, `!` filter) | ✅ | 🟡 | both frontends implement `RunShell`; the terminal gives `:!cmd` the terminal (`TerminalRunner`) and `:r !cmd` the terminal as its input (`TermReader`), GoVi.app shows its captured output (`bangcapture` always on) |
| Screen backgrounding (`:bg`/`:fg`) | ✅ | ✅ | engine-level screen management |
| Redraw (`^L`/`^R`) | ✅ | — | terminal forces a full `Sync()` to recover a corrupted tty; ordinary paints still diff to changed cells and coalesce bursts (`refresh`). GUI has no tty to corrupt |

---

## Bottom line

- **Vi command mode:** complete. Every key nvi binds is implemented, including
  `^L`/`^R` (force full redraw via tcell `Sync()`, for recovering a tty another
  program corrupted). Normal editing still uses diffed, burst-coalesced paints.
  The 🟡 rows above are display-layer differences (wrapped-line scrolling,
  ex-screen layout, info-message pagination), not behavior gaps.
- **Ex commands:** 72 of 74 in-scope commands done. Genuine gaps: `^D` scroll,
  `:mkexrc`. Out of scope: `:open`, `:perl`, `:perldo`, `:script`,
  `:tcl`. `:display` answers all four subcommands in nvi's formats.
- **Options:** all 73 shared nvi options are settable; ~31 are functional and ~42
  are inert placeholders (several inert by design: scripting/terminal-optimization
  hints). 8 nvi options are omitted entirely (encoding, a couple
  internal/deprecated flags, and the `w300`/`w1200`/`w9600` baud-rate window
  aliases), so govi's `:set all` is not a literal superset of nvi's. govi adds 4
  options of its own for the GUI/renderer.
- **Command line:** full nvi parity (section 4): every nvi flag including ex
  batch `-s`, the `ex`/`view` program names (plus `goex`/`goview` spellings),
  and the historic `+cmd`/`-` forms. govi adds `-n` (skip startup files),
  `-N` (skip the govi-only look for recovery files on open) and the `-g`/`-G`
  GUI launchers.
- **Evidence:** every row of this matrix was verified against nvi 1.81.6 through
  the goterm harness (or by source reading where the PTY model cannot drive a
  feature) in the 2026-07 review; see the historical
  [`parity-review.md`](../historical/parity-review.md) for the row-by-row
  evidence and what the review fixed.
