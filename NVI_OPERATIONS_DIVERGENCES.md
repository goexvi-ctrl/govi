# NVI operations: govi vs nvi divergences

- Date: 2026-12-07
- govi under test: `/Users/claude/bin/govi`, built from govi HEAD `ab94ede`
- nvi oracle: `/Users/claude/src/nvi/build.unix/vi`, nvi commit `ad2ee16e`
- Source: eight independent agent sweeps of `NVI_OPERATIONS.md` (normedit, normmisc,
  insmap, motion, exedit, exfile, options, modesearch), consolidated here as D001-D211.
  Later passes: a recheck of the entries where two agents disagreed; a review for
  [divergences that look like nvi bugs](#nvi-bugs); and a re-test of the older
  divergence documents, whose still-standing items are [section 12](#section-12)
  (D212-D247).
- Fix pass (2026-12-07): the [Most serious](#most-serious) items were fixed, in the
  commits that name their D numbers. Each fixed entry has a `[FIXED]` title tag and a
  "Fixed" bullet giving the rule implemented, what still differs, and the tests.
  Problems found during that pass, and all later finds, are in [section 13](#section-13)
  (D248-D621).
- Research pass (2026-12-08): four research agents covered the "Not tested" items; their
  divergences are D362-D398, with D399 found while re-checking them at HEAD 27ed928.
- Later passes (2026-12-09 to 2026-12-29): a review of `docs/parity.md`, hunts for
  further differences, a stress test, random key sequences run on both editors, and a
  code review. Their entries go up to D621, and each says how it was found. On 2026-12-29
  the open entries were run again on both editors.
- [Fix order](#fix-order): the open divergences ranked by importance to an nvi user,
  the order in which they are to be fixed.

## Method

- **Interactive:** the goterm headless PTY harness starts both editors fresh on
  per-editor copies of a fixture, sends identical keys, and diffs the screen body plus the
  cursor. Where the status row matters, it diffs that row too. Several agents also
  compared the full screen, the bell count, or the files left on disk. The screen is
  24x80 unless an entry says otherwise. Cursor positions are `(row,col)`, 0-based.
- **Key timing:** keys go to the editor in one burst unless an entry says "steps" or
  "separate send". This matters because when an nvi command fails, nvi runs the keys
  that follow it as ordinary commands.
- **Ex mode (Q) and ex text input:** drive them one command per send, with a settle
  between. nvi flushes typeahead when it enters ex mode or `:a`/`:i`/`:c` input, so a
  single burst makes nvi appear to ignore the commands (see [D178](#D178)).
- **Batch:** some entries use the ex batch channel,
  `printf '...' | EXINIT='set nolock' vi -e -s file`, run once per editor on separate
  file copies. An agent confirmed a batch result interactively before calling it
  vi-visible. Results seen only in batch mode have Kind `batch-only`.
- **Reproduction:** every item reproduced at least 3/3 unless its `Reproduced` field
  says otherwise. Items an agent ran only once, or called unverified, are marked
  `1/1 (unverified)`.
- **Independence rule:** the agents were told not to read any existing divergence list
  (GOTERM_DIVERGENCES.md, NVI_CORRECTNESS_*.md, parity-new.md, docs/parity*.md,
  Tasks.md, goterm battery comments). Every finding comes from running the two
  binaries. A later pass re-tested those lists' items; what still stands and was not
  already here is [section 12](#section-12), and cases that fit an existing entry were
  added to that entry.
- **Probe files (scratch, may be cleared at any time):**
  `/private/tmp/claude-507/-Users-claude-src-govi/69b54a0e-dfad-4192-9fc9-d3ab7c97c0c0/scratchpad/<agent>/goterm/probe_<agent>*_test.go`
  (test functions `TestProbe<Agent>...`), where `<agent>` is one of the eight names
  above. The agents' raw findings are in `.../scratchpad/findings/<agent>.md`.
  exedit's batch scripts are in `.../scratchpad/exedit/batch.py` and `c1..c9.py`.

**Kind values**

- `behavioral`: the buffer, the cursor, the files on disk, the mode, or what is drawn on
  the screen differs. This includes layout and display differences.
- `cosmetic`: only the text of a message, a bell, or the status row differs.
- `batch-only`: seen only through `-e -s` batch mode; not confirmed (or not applicable)
  in interactive vi.

**Labels used in entries**

- `CONFLICT -- needs recheck`: two agents' observations disagreed. All seven (D003, D005,
  D064, D092, D133, D159, D189) were re-run and resolved; each entry's Notes says how.
- `Possible nvi bug`: the sweep agent judged nvi's own behavior to be a quirk or bug.
- `nvi-bug review`: a later review of every entry against nvi's source, its documentation
  (vi.ref, vi.man, exref) and POSIX, looking for divergences where nvi is the one that is
  wrong. See [Divergences that look like nvi bugs](#nvi-bugs).
- `NOT REPRODUCED` / `NOT A DIVERGENCE` in a heading: a recheck could not confirm the
  entry. The ID is kept so references stay valid.

## Shared fixtures

Entries refer to these names.

- `ab` (normedit) = `["abc def", "xyz uvw"]`
- `f1` (motion) = `["alpha beta, gamma.delta", "\tTabbed (paren [br] {cb}) x", "", "  indented  word   ", "foo.  Bar baz?  Quux! end", "", "   ", "last)  line  ((unm", "x"]`
- `F` (insmap) = `["alpha beta gamma", "\tindented line", "  two spaces", "last"]`;
  `G` = `["start ", "\tindented line", "  two spaces", "last"]`
- `f5` (exedit) = `a1 .. e5` (5 lines); `f8` = `alpha one .. theta eight` (8 lines);
  `fq` = `["aa foo", "bb bar", "cc foo bar", "dd baz", "ee foo", "ff qux"]`;
  `fs` = `["foo bar foo", "foo baz", "qux foo foo foo", "none", "Hello World"]`.
  exedit's interactive runs used a 12x60 screen.
- `M` / `B` / `C` (exfile) = `main.txt` `"one\ntwo\nthree\n"`, `b.txt` `"bee1\nbee2\n"`,
  `c.txt` `"see1\nsee2\n"`. Each editor runs in its own short /tmp dir with cwd set
  there. "args M B C" means `vi main.txt b.txt c.txt`.
- `a.txt` / `b.txt` (modesearch) = `["alpha one", "beta two", "gamma three", "delta four", "epsilon five"]` / `["bee one", "bee two"]`
- `nl(N)` (options) = `"line 1 text" .. "line N text"`; `numbered N` (normmisc) = `"line 1" .. "line N"`
- `text6` (normmisc) = `["alpha beta gamma delta", "three four five six", "seven", "eight", "nine", "ten"]`

<a id="most-serious"></a>

## Most serious

Crashes, hangs, data loss, and unsafe writes. Each item links to its full entry.

All of these were fixed on 2026-12-07 (D279 was found and fixed later that day); the entries' "Fixed" bullets say what still
differs. D065's `H` and `L`, first left as they were, follow nvi too since 2026-12-09. D126's final message,
which differed because of [D100](#D100), matches since the D100 fix the same day.

- [D248](#D248): a `:g` body with its own address **acts on the wrong line**:
  `:g/x/1d` on line 2 ran `21d`, deleting line 21 of a 30-line file. Fixed.
- [D093](#D093): a nested `:g` (`:g/e/g/o/d`) **panics govi**, killing the editor
  (index out of range in `engine/exsearch.go:586`). nvi reports an error.
- [D126](#D126): a self-recursive `:so` **hangs govi**; the screen freezes and keys are
  ignored. nvi stops with an error.
- [D103](#D103): `!!` after a filter in `-e -s` batch mode **hangs govi**.
- [D109](#D109): `:1,2w`, `:2,3wq`, and `:1,2wn` to the file's own name **overwrite
  the file with only those lines**. nvi refuses with "Partial file, not written".
- [D110](#D110): a **mode-0444 file is overwritten** by `:w`, `:w!`, `:wq`, `:x`, and
  `ZZ`. govi never sets `readonly` at open.
- [D107](#D107): `:q`, `:x`, `:wq`, and `ZZ` **quit with files still left in the
  argument list**. nvi refuses with "N more files to edit".
- [D108](#D108): `:wn` on the last file **does not write** the modified buffer. nvi
  writes it, then reports "No more files to edit".
- [D075](#D075): an **unset mark used as an address resolves to line 1**, so
  `:'ad` silently deletes line 1. nvi errors with "Mark a: not set".
- [D121](#D121): two screens on the same file hold **independent copies**, so
  `:w` from the stale screen writes the old text back over the edits.
- [D112](#D112): `:wq !cmd` **runs the command and exits**. nvi rejects it.
- [D111](#D111): `:0w z.txt` and `:1,9w z.txt` **create the file** instead of erroring.
- [D127](#D127): `:so` **keeps executing after an error**. In the test, a later `3d`
  still deleted a line.
- [D028](#D028): `30G3ZZ` **saves and exits**. nvi says "Usage: ZZ" and stays.
- [D065](#D065): counted line motions clamp instead of failing, so `d150j` /
  `d100j` **delete to the end of the file** where nvi deletes nothing (undoable).
- [D234](#D234): `:9w`, `:5,9w`, `:9wq` with an address past the end **empty the file**;
  `:3x`, `:3wq`, `:3q` quit. nvi errors with "Illegal address".
- [D265](#D265): Tab after an address on the colon line (`:$r f<Tab>`) **panics govi**. Fixed.
- [D279](#D279): a register that runs itself (`"ayy@a` on a line `@a`) **crashed govi** with a Go stack overflow, losing unsaved work. Found after the fix pass; fixed with a nesting limit.
- [D243](#D243): `:w` **rewrites invalid UTF-8 bytes** (e.g. a Latin-1 file) as U+FFFD,
  even with no edit. nvi writes the bytes back unchanged.

<a id="fix-order"></a>

## Fix order (open divergences, most important first)

The open divergences -- not fixed, and not protected by a decision -- in the order
they are to be addressed (user request 2026-12-07). Ranked by a separate review
agent; the level placements are judgments and can be changed. When an entry is fixed,
tag it `[FIXED]` here and in its heading; when a fix shows an entry's rank is wrong,
move it.

As of 2026-12-29 every ranked entry is fixed or decided, apart from the remainders
named in the entries. The open entries are the untagged ones under "Added after the
ranking" (D520 and later).

Ranked on 2026-12-07 from this file at commit 24f8cb6, read in full. Nothing was
re-run: the ranking comes from the entries as written, and the "may be fixed" marks from
the text of today's fix commits (88a2cef .. d6bf973).

### Counts

- Entries in the catalog: 621 (D001-D621). D258-D621 were added after the ranking (see "Added after the ranking"); the counts below are from the ranking. Since then the six level-1 items are fixed (2026-12-07).
- Open and ranked: 218 entries, in 199 items (root-cause groups are one item): level 1: 6, level 2: 27, level 3: 23, level 4: 105, level 5: 38.
  Four of them are leftovers of [FIXED] entries (D112, D126, D187, D248), and 15 are the open rest of an entry whose tag protects only a sub-case (D017, D035, D051, D058, D084, D125, D135, D137, D139, D141, D171, D201, D203, D223, D247).
- Excluded as fixed: 16.
- Excluded as decided ([KEEP], [KEEP - ASK FIRST], [OUT OF SCOPE], [DISCUSS FIRST] on the whole entry): 14.
- Excluded as not reproduced: 1.
- nvi-bug group (matching nvi would copy a bug): 8.

### How the list is ranked

Importance to a long-time nvi user, in five levels: (1) data loss or corruption, wrong file
contents, unsafe writes, crashes and hangs; (2) commonly used commands that leave different
text or act on different lines; (3) commonly used commands that leave a different cursor,
register or mode, so that the next keystroke does something else; (4) differences in less
common commands and options, ex mode, startup flags, maps and abbreviations; (5) visible but
harmless differences in layout, message text, prompts and bells. Within a level the order is
by how often a typical user meets the case (dd, x, p, u, ., cw, :s, :w, :g and searches are
daily; tags, cscope, ex mode and obscure options are rare). Entries that share a root cause
are one item, ranked by its most important member.

Notes on the reading:

- Three placements are judgment calls. D174+D172+D116 is in level 1, not level 4, because
  an ex script that relies on the POSIX start line writes a wrong file with nobody watching.
  D145 (`secure` can be turned off) is in level 1 as a safety property, though it loses no
  data. D216+D218+D033 (wrapped and over-tall lines) is in level 4, not 5, because on a line
  taller than the screen the cursor ends up on the status row.
- The nvi-bug review covered D001-D211 only. D212-D257 were never reviewed; where nvi's
  result in one of those looks like a quirk, the item says "not nvi-bug reviewed".
- An entry the review called a "possible" (not "likely") nvi bug is ranked normally, low,
  with the review's advice on its line (D030, D083, D090, D144, D178, D190).
- "(may be fixed: ...)" marks an item that today's fixes may already have resolved, wholly
  or in part. None of these was tested. They are listed again after the ranked list.
- "Excluded:" on an item names the sub-case its heading tag protects. "Sub-case:" names a
  part that the nvi-bug review judged an nvi bug; do not copy that part.


### Level 1 -- data loss, wrong file contents, unsafe writes, crashes and hangs

1. [FIXED] [D252](#D252) -- New files are created with mode 0600 -- nvi gives 0666 less umask; every file govi creates (`vi newfile`, `:w other`) gets the wrong permissions, silently, daily; small fix (mode of the temp file), the atomic save stays
2. [FIXED] [D174](#D174) + [D172](#D172) + [D116](#D116) -- Ex mode, -c / +cmd and `:e +cmd` start on line 1 (nvi: the last line) -- an `ex -s` script or a -c command with a default or relative address edits the wrong line and writes it (a bare `a` appends after line 1, not at the end; `-c 's/x/y/'` changes line 1); silent wrong file contents, hit only by scripts and -c users. The same entries hold display leftovers (-c output and "Press Enter", `:e +2` and startup `+` placement, `:vs +N`), which are level 5
3. [FIXED] [D100](#D100) + [D126](#D126) -- Empty-buffer model: one empty line (nvi: 0 lines) -- `:%!cmd` with no output then `:w` writes "\n" instead of a 0-byte file; `:.=` prints 1; batch `:p` / `:d` / `:a` on an empty file do not fail. D126 is the [FIXED (hang)] leftover (final message of a self-sourcing file) and the first bullet of D256 has the same cause; rare
4. [FIXED] [D122](#D122) -- `:q` after `:bg` exits the editor -- nvi brings the background screen back; govi quits with it hidden, so a modified file held only by a background screen can be lost (the same-file case is guarded since the D121 fix; another file in the background is untested); `^^` after `:bg` also fails; rare
5. [FIXED] [D113](#D113) -- `:wn>> file` appends, then switches files anyway -- nvi stays because the buffer is still modified; govi leaves it and the unsaved edits to the first file go; very rare (may be fixed: :wn was reworked today for D108/D109; D113 itself is not named, so low confidence)
6. [FIXED] [D145](#D145) -- `secure` can be turned off -- `:set nosecure` undoes -S / `set secure`, so the restriction can be bypassed; a safety property rather than data loss, rare, one-line fix

### Level 2 -- common commands with a different buffer result

7. [FIXED] [D002](#D002) -- cw on a one-letter word, on a word's last letter, or on blanks changes too much -- `cw` on `a` in "a b" also eats the blank and the next word; `cw` is used many times a day and one-letter words are everywhere
8. [FIXED] [D001](#D001) + [D069](#D069) + [D213](#D213) -- dw / cw / yw on the last word of a line eat the line break when the next line is indented; `` d` `` and > ! to a column-0 target -- nvi backs an exclusive motion up to the end of the previous line (and makes `` d` `` linewise); govi joins the lines or includes the target line; daily in indented code. One nvi rule, three gaps: w motions (D001), linewise promotion for `` d` `` (D069, also D068's ``` d`` ``` case), and > ! with / ? { (D213)
9. [FIXED] [D045](#D045) -- autoindent: the indent stays on a line that is left empty -- `o<Esc>`, `<CR><CR>`, `S<Esc>` under `ai` leave a tab where nvi leaves an empty line; puts trailing whitespace into files all day for anyone with `set ai`, and the cursor column differs
10. [FIXED] [D059](#D059) -- { } do not stop at whitespace-only lines -- `}` runs on to the next truly empty line or the end of the file, and `d}` / `y}` / `!}` take everything up to it; `}` is daily and such lines are common (D045 makes more of them)
11. [FIXED] [D042](#D042) + [D047](#D047) + [D048](#D048) -- Insert-mode erase limits: `<BS>` eats text from before the insert and joins lines; ^W / ^U do not cross a typed line break; R-mode ^W / ^U / `<BS>` do not restore -- nvi never erases past the insert start and restores overwritten text; holding `<BS>` in govi destroys existing text; `<BS>` is the most used insert key
12. [FIXED] [D222](#D222) -- ^C in insert mode inserts a literal ^C -- nvi ends the insert like `<Esc>`; in govi the ^C and the commands typed after it go into the text; constant for users who leave insert mode with ^C, never seen by others (the ^S / ^Q sub-case is tty behavior, low value)
13. [FIXED] [D011](#D011) + [D012](#D012) -- `.` and counts: a new count is not kept for later dots, and it multiplies the motion count instead of replacing it -- `x3..` and `d2j3.` act on the wrong amount, and `c2wX<Esc>.` over-deletes even with no count on the dot; dot is daily, counted dots weekly
14. [FIXED] [D044](#D044) + [D043](#D043) -- Counted inserts: `3o<Esc>` opens one line, multi-line text is inserted once, erased text is replayed -- `3o<Esc>` (open N blank lines) and `2oab<CR>cd<Esc>` give fewer lines than nvi; `3ix<BS>y<Esc>` repeats the keys instead of the final text; common idiom
15. [FIXED] [D078](#D078) -- A missing address before or after , and ; -- `:,$d` deletes the whole buffer (nvi: from the current line), `:,d` and `:,+1d` do nothing; classic ex ranges, and the wrong lines go
16. [FIXED] [D129](#D129) -- `:r!cmd` without a blank fails; `:r` with no file; cursor after `:r` -- `:r!date` gives "expanded into too many file names"; that is a very common way to type it. Sub-case: the cursor after a multi-line `:r !cmd` is a possible nvi bug (POSIX agrees with govi): decide
17. [FIXED] [D062](#D062) -- d% / y% / c% over whole lines is not made linewise -- `d%` on a `{` line leaves an empty line and `y%P` pastes inside a line; common in C-style code
18. [FIXED] [D003](#D003) -- dw / cw / yw on an empty line -- `dw` does nothing (nvi removes the line) and `cw` also deletes the next line's first word; hit when repeating `dw`. Sub-case: nvi's register contents and its loss of the last line are nvi bugs; match only the intended effect, and fix govi's own `jcwZ` loss of the last line
19. [FIXED] [D013](#D013) -- `.` after a yank, and after U -- nvi's y sets dot and U does not (V_DOT in nvi's vi/v_cmd.c); govi has it the other way round: after `x yy .` govi deletes again where nvi re-yanks, and after `xxU.` nvi repeats the `x` where govi does nothing; change, yank, dot is an everyday sequence. The entry's "Found by" title ("govi treats them as repeatable") says the opposite of its own outputs; go by the outputs
20. [FIXED] [D061](#D061) -- d} from the last paragraph or the last line -- `4Gd}` leaves an extra empty line, `Gd}` empties the line instead of deleting it, `G$d}` deletes a character; deleting the last paragraph is common. Sub-case: bare `}` at EOF going to column 0 is an nvi bug (keep govi)
21. [FIXED] [D227](#D227) -- J / :j with an indented ")" on the next line; `:j!` strips leading blanks -- joined text differs ("Hello )World" in nvi, "Hello)World" in govi) and `:j!` must append the line verbatim; J is daily and a closing paren on its own line is common in code. Not nvi-bug reviewed: check the ")" rule in nvi's ex_join.c before matching it
22. [FIXED] [D014](#D014) -- `.` does not repeat `!!` / `!motion` -- `!}fmt` then `}.` is a standard idiom; the second paragraph is left unfiltered
23. [FIXED] [D212](#D212) -- `.` after an operator with a search motion (d/pat, d?pat, dn, c/pat) -- `.` does nothing after `d/pat`; after `c/pat` it leaves a stray `/` prompt that takes the next keys; weekly for power users
24. [FIXED] [D089](#D089) -- `:s` with `!` as delimiter, `:sg` / `:sr` / `:sc`, `:s g`, the r flag -- `:%s!a!b!` substitutes nothing and `:2s g` deletes text; `!` is a usual delimiter for paths
25. [FIXED] [D027](#D027) + [D092](#D092) -- & and :& : the g flag is inherited, `&g` over a range, `&.`, `:&&`, edcompatible, & after a search -- `&` after `:s///g` changes every match where nvi changes one; `:%&g` applies g on the first line only. Sub-case: `&` after `:s//repl/` is an nvi bug (keep govi) (may be fixed: only the `3&` sub-case -- & is in today's no-count table, D028)
26. [FIXED] [D023](#D023) -- r\<CR> with autoindent drops the indent -- `r<CR>` to split a line is a common idiom; with `ai` the new line starts at column 0
27. [FIXED] [D046](#D046) -- `<CR>` inside a run of blanks with autoindent keeps a blank -- splitting a line at a double blank leaves a stray blank after the indent; occasional
28. [CLOSED] [NOT REPRODUCED] [D052](#D052) -- ^T / ^D with expandtab and autoindent -- ^T drops the inherited indent and a following ^D is inserted literally; frequent for users of `et ai sw=4`, unseen otherwise
29. [FIXED] [D230](#D230) -- `:g/re/:cmd` with a leading colon does nothing -- silent no-op, a regression of an earlier fix (may be fixed: the D248 rework runs the body as written, and top-level leading colons already matched)
30. [FIXED] [D094](#D094) -- :g iterations: `.,+1j`, `=`, `.=`, `t.` inside :g, final cursor -- wrong lines joined or printed (may be fixed: mostly -- the D248 / D093 rework lists `.,+1j`, `=`, `.=` bodies as matching). Sub-case: nvi's abort in `g/e/t.` is an nvi bug; duplicate each matching line instead
31. [FIXED] [D096](#D096) -- `:g` running `:s` with ^V^M in the replacement does not split the line -- the matched text is deleted and no line break is inserted; occasional
32. [FIXED] [D024](#D024) -- ~ with a count past the end of the line stops there -- nvi goes on into the following lines; `99~` toggles less text; occasional
33. [FIXED (counted P)] [D017](#D017) -- Counted P of a characterwise buffer -- `yw3P` gives "abcabcabc   abc def" (nvi: "abc abc abc abc def"); occasional. Excluded: counted p ([KEEP], and an nvi bug)

### Level 3 -- common commands that leave a different cursor, register or mode

34. [FIXED] [D005](#D005) -- Cursor after a linewise yank or delete (yy, Y, yj, yk, y'a, dj, d+, dG) -- nvi leaves the column alone, govi jumps to column 0 or the first nonblank; `yy` is used constantly and the next `i` / `x` / `w` lands elsewhere; also D068's `y'a` case (may be fixed: only the failing-`yk`-on-line-1 sub-case, by D065)
35. [FIXED] [D006](#D006) -- D and C leave the sticky column at end-of-line -- after `D`, `j` / `k` go to the end of the next line as if `$` had been typed, so `Dj.` deletes one character instead of the tail; daily
36. [FIXED] [D009](#D009) -- Cursor after u of an A append, and of S -- nvi returns to the end of the restored line, govi to column 0; `A...<Esc>u` is daily
37. [FIXED] [D041](#D041) -- ^^ does not return to the alternate file's cursor line -- switching back lands on line 1; for anyone working in two files this is every switch
38. [FIXED] [D031](#D031) -- Marks are not moved back by an undo -- after `dd` above a mark and `u`, `'a` is one line off, and so is every range that uses it; marks plus undo is ordinary use
39. [FIXED] [D025](#D025) -- Cursor column after J -- off by one when no blank is inserted, after ".", or with an empty line; J is daily. Sub-case: `["","cd"]` is a possible nvi bug (keep govi's column 0)
40. [FIXED] [D034](#D034) -- Cursor column after ^E / ^Y push the cursor line, and after z\<CR> z. z- -- nvi goes to column 0 or the first nonblank, govi keeps the column; all common keys
41. [FIXED] [D082](#D082) -- `:ya A` / `:d A` replace the buffer instead of appending; a count after the buffer name is ignored -- `:g/pat/ya A` (collect the matching lines) keeps only the last one, and after `:ya A` vi's `"ap` finds buffer a empty; well-known idiom
42. [FIXED] [D019](#D019) -- A count before the register prefix (`3"a3yy`) -- the yank is lost (p: "The default buffer is empty"); both orders are normal vi
43. [FIXED] [D086](#D086) -- Cursor after `:>` / `:<` over a range -- nvi keeps a cursor that is inside the range, govi moves to the last line; `:.,+3>` is common in code (nvi's rule is deliberate, see the entry's review)
44. [FIXED] [D007](#D007) -- Cursor after > < ! with a backward motion or mark, and after `$<<` -- nvi stays on the original line; govi moves to the first line of the range
45. [FIXED] [D171](#D171) -- Startup cursor is at column 0, not the first nonblank of line 1 -- the first `x` / `i` after opening a file with an indented first line hits another character. Excluded: the tab-indented case is [KEEP - ASK FIRST], though it is the same fix and the recorded reason was wrong: ask
46. [FIXED] [D018](#D018) -- Cursor after a counted linewise P -- nvi is on the first inserted line, govi on the last
47. [FIXED] [D015](#D015) -- What goes into "1 -- in-line deletes with ( ) % `` ` `` / ? n N { } and deletes into a named buffer should fill "1, and cc / S should not; matters to users of `"1p`
48. [FIXED] [D016](#D016) -- "A append of two characterwise yanks or deletes -- nvi makes the appended text a new line, govi concatenates; `"ap` gives other text
49. [FIXED] [D008](#D008) -- Cursor column after dM and after a redo of dd -- on the tab or column 0 instead of the first nonblank
50. [FIXED] [KEEP (cursor after y)] [D233](#D233) -- `:s///gc`: cursor after the last confirmed match; "Interrupted" on q -- the column differs after a confirm session
51. [FIXED] [D076](#D076) -- `:N` / `:.` to the current line moves to the first nonblank -- nvi does not move the cursor
52. [FIXED] [D066](#D066) -- `+ - _ G`, `d_` and `D` on a whitespace-only line -- nvi lands on the last blank, govi on column 0
53. [FIXED] [D021](#D021) -- r with a count larger than the rest of the line -- nvi fails before reading the character, so the next key runs as a command; govi swallows it, and after `3r<Esc>` the count leaks into the next command
54. [FIXED] [D020](#D020) -- A failed counted put leaves its count pending -- `3p<CR>` with an empty buffer moves 3 lines instead of 1
55. [FIXED] [D039](#D039) -- @buffer: the newline of a linewise buffer acts as + (nvi: ^J); a self-referencing register -- the cursor column after `@a` differs
56. [FIXED] [D187](#D187) -- `3dn`: a count on the operator before n / N -- leftover of the [FIXED: counted / ? n N] entry; govi still takes the Nth match (not fixed today, per its Fixed bullet); rare

### Level 4 -- less common commands and options, ex mode, startup flags, maps and abbreviations

57. [FIXED] [D160](#D160) -- A map whose rhs has ^V\<CR> (or a plain `<CR>`) is not executed -- `:map x :s/a/b/^V^M` leaves the command typed on the ex line; ex commands in maps are the main use of :map (only the interactively typed form was tested, not an .exrc)
58. [FIXED] [D164](#D164) -- The character argument of r, m, ' and of operators goes through :map -- with `:map x dd`, `rx` replaces with "d" and `dx` deletes the line; bites anyone who maps a letter key
59. [FIXED] [D254](#D254) -- Mapped keys are not discarded after a failed command -- after a failing search in a map the rest (say `dd`) still runs, on the wrong line; from nvi's source, not run
60. [FIXED] [D114](#D114) -- `:n file ...` does not replace the argument list; `+cmd` is ignored -- acts as a plain `:next`; `:n *.c` is the classic way to load a new file list
61. [FIXED] [D010](#D010) -- U (undo line changes) -- after `dd`, `o...<Esc>`, `J`, `yyjp` the result of U differs, and the cursor after `xxxU`. Sub-case: `ccU` / `SU` is an nvi bug (keep govi)
62. [FIXED] [D136](#D136) -- `:set` queries -- `:set sw` (a bare name) is an error instead of showing the value, several queries show only the last, `:set noXXX?` and `ic ?` fail; `:se ts` is old habit
63. [FIXED] [D137](#D137) -- `:set` parsing: stops at the first error, backslash-blank in values, `ai!`, a range -- `set ai bogus sw=2` leaves sw unset and `tags=a\ b` is stored wrong; changes what an .exrc line does. Excluded: w300 / w1200 / w9600 ([OUT OF SCOPE])
64. [FIXED] [D183](#D183) -- Errors in EXINIT / .exrc are silently ignored and the rest still runs -- nvi reports the error and drops the rest of the file; option state differs with no hint (not fixed by today's :so rewrite: per commit 224efcb only :so left the startup-file path)
65. [FIXED] [D115](#D115) -- A directory as file argument or in `:e dir` is loaded as raw bytes -- garbage on screen instead of nvi's warning and an empty buffer; `vi somedir` by mistake is easy
66. [FIXED] [D185](#D185) -- `<Esc>` at a / ? : prompt cancels (nvi runs the line) -- historic vi behavior; `/pat<Esc>` and `d/pat<Esc>` do nothing in govi; harmless in the other direction
67. [FIXED] [D189](#D189) -- ^A / ^] on a non-word character, a blank or an empty line -- includes a regression: ^A on `#include`, `^foo`, `-foo` gives "Pattern not found", and RE errors under `extended`
68. [FIXED] [D074](#D074) -- `:ka` (mark name attached to the command) is not accepted -- "The ka command is unknown" and the mark is not set, so a later `'a` fails; old ex habit, also used inside `:g`
69. [KEEP (O/P above a cut top line)] [FIXED] [D216](#D216) + [D218](#D218) + [D033](#D033) -- Wrapped lines and lines taller than the screen: viewport, cursor, scrolling by screen rows -- govi positions the screen by logical line: on a line taller than the screen `$` shows the head with the cursor on the status row, ^E / ^D / ^F jump, and `:set nu` / `ts` shift the top; common with prose and logs; architectural (no screen-row map), a large fix
70. [FIXED] [D071](#D071) + [D215](#D215) + [D196](#D196) + [D197](#D197) -- Ex output and long messages in vi mode: overlay, paging and prompt -- one line of `:p` / `:nu` / `:#` output waits at "Press any key" where nvi shows it on the status row, so the next key is spent on the prompt; over 22 lines pages instead of scrolling; long messages are cut to one row; prompt cursor column. One output path (presentExLines) (may be fixed: only D196's :wn two-message sub-case, with D108)
71. [FIXED] [D080](#D080) -- Addresses and counts past the end of the file, or 0 -- `:1t9` / `:1m7` silently go to the end instead of failing, `:ya 9` and `:5s/o/0/ 2` fail instead of clamping, `:0g`, `:0r`, `:0mark` are accepted. Sub-case: nvi's "unable to retrieve line N" for `:2d 9` is an nvi bug; clamp instead
72. [FIXED] [D085](#D085) -- `:j` counts, a single-line range, the error at $ -- `:j 3` joins 3 lines (nvi: 4) and `:2,2j` joins (nvi: nothing); wrong number of lines joined
73. [FIXED] [D058](#D058) -- ) and ( as operator targets -- `$d)` across an empty line and `d3)` over a whitespace-only line give other text. Excluded: backward d( / y( from column 0 ([KEEP], user 2026-12-08: nvi crashes, D378); the nvi-bug sub-cases `d(` at the start of the file and `d<count>)` to EOF (do not copy)
74. [FIXED] [D026](#D026) -- # increment / decrement: number selection, format, overflow -- govi takes the next whole number and drops leading zeros and hex; nvi parses from the cursor and keeps the format (documented); overflow wraps in govi
75. [FIXED (incremental search)] [KEEP (`<CR>` after a partial match)] [D144](#D144) -- searchincr has no effect -- no incremental search for users who set it. Sub-case: accepting a partial match on `<CR>` is a possible nvi bug; decide when implementing
76. [FIXED] [D055](#D055) -- wrapmargin / wraplen: autoindent, ^W at a wrapped line, blanks at the break -- wrapped lines lose the indent and keep stray blanks; for `wm` users that is every paragraph
77. [FIXED] [D151](#D151) -- keytime, timeout and escapetime are not honored -- fixed map and escape timeout; slow links and `notimeout` users notice (the timing cases are unverified, 1/1)
78. [FIXED] [D138](#D138) -- Option names: prefix matching, "ambiguous" errors, wrong option chosen -- `:set to` resolves to tildeop (nvi: timeout); `:set tag?`, `li?`, `wi?` are ambiguous
79. [FIXED] [D158](#D158) + [D169](#D169) + [D165](#D165) -- `:map` and `:ab` listings, and the map / unmap / abbreviate error messages, are missing -- `:map` and `:ab` print nothing; bad definitions fail silently
80. [FIXED] [D124](#D124) -- `:tag!` / `:tagpop!` / ^] do not override a modified buffer -- "No write since last change" where nvi forces; the safe direction
81. [FIXED] [D237](#D237) -- autowrite is not honored by ^T / :tagpop -- regression; govi refuses instead of writing and popping
82. [FIXED] [D125](#D125) -- Tags: paths relative to the tags file, `:tagp` arguments, the stack after `:Ta`, unsorted files, line past EOF -- a tags file in another directory resolves against cwd and opens a nonexistent file. Excluded: the `:display t` format ([DISCUSS FIRST])
83. [FIXED] [D123](#D123) -- A new screen from :Next / :Edit does not inherit the argument list -- `:args`, `:rew`, `:q` behave as if there were no list
84. [FIXED] [D117](#D117) -- `:f` does not expand # or %, or check its arguments -- `:f #` names the buffer "#"; `:f a b` is accepted
85. [FIXED] [D128](#D128) -- `:mkexrc` is not implemented -- "The mkexrc command is unknown"
86. [FIXED] [D229](#D229) -- [[:graph:]] matches a blank -- wrong `:s` and search results with that class; regression; small fix
87. [FIXED] [D188](#D188) -- With nomagic, \[ \] are not bracket expressions -- "Pattern not found"; nomagic users only
88. [FIXED] [D186](#D186) -- Search offsets: /pat/0, ++, blanks, out-of-range, `e` / `b` offsets -- line offsets land elsewhere, range errors are missing, and govi accepts vim-style `/pat/e` (an earlier decision supports removing it). Sub-case: a failing `;` chain moving the cursor is an nvi bug (keep govi)
89. [FIXED] [D049](#D049) -- Backslash does not quote the erase / kill characters -- `\` then `<BS>` inserts ^H in nvi (historic); govi erases, and `\^U` kills the line
90. [FIXED] [D221](#D221) -- Insert mode drops ^Z and ^_; `:s` turns ^_ into NUL -- wrong character stored; rare input
91. [FIXED] [D050](#D050) -- ^V `<DEL>` inserts ^H; ^V ^Q; pending ^V display -- wrong byte for ^V DEL
92. [FIXED] [D022](#D022) -- r with ^V or a control character -- `r^V^A` replaces with "v" and then runs ^A; bare control characters become letters
93. [FIXED] [D166](#D166) -- An abbreviation at the insert start, right after a word character, is not expanded -- nvi expands it (it looks only at the inserted text)
94. [FIXED] [D167](#D167) -- Abbreviations with a count, dot repeat, chaining, self-reference, a non-word first character -- `.` re-inserts the unexpanded word; no chaining. Sub-case: `3Ateh<Esc>` not expanding is an nvi bug: decide, do not copy
95. [FIXED] [D168](#D168) -- Abbreviations do not expand on the ex command line or in :a text -- nvi expands them there
96. [FIXED] [D225](#D225) -- Abbreviations in Replace mode and with wrapmargin / wraplen -- the expansion is inserted instead of overwriting; wrapping uses the unexpanded width
97. [FIXED] [D170](#D170) -- A map! rhs containing an abbreviation drops its trailing blank -- rare
98. [FIXED] [D161](#D161) -- map! with a ^V-quoted control-character lhs; ^V before a mapped key -- such maps never fire, and ^V does not suppress a map
99. [FIXED] [D162](#D162) -- Input maps do not apply on the ex command line -- nvi applies `map!` there
100. [FIXED (#N maps)] [D163](#D163) -- `#N` function-key maps and unrecognized escape sequences -- terminal dependent, low value
101. [FIXED] [D095](#D095) -- `:g` with a / i / c -- text input and the `:g/s/c` result differ. Sub-case: nvi's error after `:g/a/a|X` is an nvi bug; append after every match without the error
102. [FIXED] [D097](#D097) -- `:g//` after a :g that ran an :s reuses the wrong pattern -- the lines are left untouched
103. [FIXED] [D091](#D091) -- `:s` and `:&` with a count -- the count is ignored on `&`; past EOF it is an error instead of clamping
104. [FIXED] [D232](#D232) -- `:g` running an `:s` with an unclosed replacement drops its trailing blanks -- `:g/b/s/b/  ` loses the blanks
105. [FIXED] [D214](#D214) -- `:pu` of a characterwise buffer opens a new line -- nvi puts it after the cursor character like p. Not nvi-bug reviewed: nvi's `:0pu` "unable to retrieve line 0" looks like a quirk, do not copy it
106. [FIXED (:pu!)] [D083](#D083) -- `:pu` leaves the cursor on the last put line (nvi: the first); `:pu!` is accepted -- possible nvi bug (POSIX agrees with govi): user decides
107. [FIXED] [D084](#D084) -- `:@` cannot run a buffer filled by ex `:ya` / `:d`; `:@A`; `:@a x` -- "Buffer a is empty" although `:pu a` works. Excluded: `:*a` ([KEEP], and an nvi bug)
108. [FIXED] [D079](#D079) -- Adjacent or combined addresses are not rejected -- `.1d` deletes the current line (nvi: the next); `$$`, `%1`, `1/foo/` are accepted
109. [FIXED] [D250](#D250) -- A bare ' address with no mark name is accepted -- nvi: "No mark name supplied"
110. [FIXED] [D248](#D248) -- `:g/pat/1` (a bare address as the body) prints the line -- leftover of the [FIXED] entry; nvi says "The  command is unknown", which looks like a quirk: check before matching. Checked 2026-12-07: an nvi bug (a read past the end of the body), keep govi (nvi-bug table)
111. [FIXED] [D102](#D102) -- `:a` / `:i` / `:c` ignore autoindent; ^D in Q-mode input -- ex text input is flush left
112. [FIXED] [D101](#D101) -- `:a` / `:i` / `:c` from vi: no ex input screen; erase keys and `<Esc>` act as in vi -- the resulting text matches in normal use
113. [FIXED (^X, long lines, `<Esc>`)] [D104](#D104) -- `:` line editing: ^X, ^Q, ^S, arrow keys, long lines -- ^X eats the next character; arrows edit the line where nvi's ESC runs it; long lines scroll sideways instead of wrapping
114. [FIXED] [D106](#D106) -- ^V^J inside a `:s` replacement splits the line -- nvi keeps the line whole
115. [FIXED] [D177](#D177) -- Ex mode: `e file` and `vi file` switch to vi; `<Esc>`; `s` -- nvi stays in ex mode
116. [FIXED] [D173](#D173) -- -c N / +N past the end of the file -- silently goes to the last line; nvi reports and does not move
117. [FIXED] [D179](#D179) -- -t with file arguments, a second -t, `:tagpop` after -t -- the file arguments are dropped
118. [FIXED] [D182](#D182) -- Command-line usage errors: exit code 2 (nvi: 1) and text -- matters to scripts that test the exit code
119. [FIXED] [D180](#D180) -- -w with a non-numeric size refuses to start -- nvi starts and shows an error
120. [FIXED] [D181](#D181) -- -v -e: -v always wins (nvi: the last flag) -- rare
121. [FIXED] [D152](#D152) + [D219](#D219) -- `window` smaller than the screen: ^B, G, NG, ^D, ^U -- govi pages and places by the full screen
122. [FIXED] [D220](#D220) -- z with a window size after it (z3. z3- z3+ z3^) -- the size is ignored
123. [FIXED] [D035](#D035) -- z+ and z^ with the window option and near the end of the file -- top line and cursor differ
124. [FIXED] [D032](#D032) -- ^D / ^U in a split screen scroll one line more -- half-window rounding
125. [FIXED] [D238](#D238) -- `` ` `` to a mark whose column no longer exists -- nvi treats it as ' (linewise for operators), govi clamps the column
126. [FIXED] [D068](#D068) -- The initial '' mark, ``` d`` ``` ranges, the cursor after ``` d`` ``` -- `d''` right after startup deletes line 1 in nvi and nothing in govi (may be fixed: the counted ' and `` ` `` sub-cases, via today's D028 rule; the ``` d`` ``` extra line belongs to D069 and the `y'a` cursor to D005)
127. [FIXED] [D067](#D067) -- | with a count that lands inside a tab -- govi uses the character index, also for the sticky column
128. [FIXED] [D228](#D228) -- ^A as an operator motion (d^A, y^A, c^A) -- the operator is cancelled
129. [FIXED] [D239](#D239) -- `.` in a new :E screen repeats the last change -- nvi: "No command to repeat"
130. [KEEP] [D253](#D253) -- `2C` / `c2$` spanning lines keeps the blank before the cursor -- "abc X" where nvi gives "abcX"; not nvi-bug reviewed and nvi's result looks odd: check before matching (checked 2026-12-07: an nvi bug, nvi actually gives "abcX "; proposed keep govi, in the nvi-bug table)
131. [FIXED] [D029](#D029) -- d^F, d^], dz: non-motions after an operator -- govi scrolls or pushes a tag; nvi reports an error
132. [FIXED] [D037](#D037) -- DEL in normal mode acts like h -- nvi: "^? isn't a vi command"
133. [FIXED] [D053](#D053) -- 0^D and ^^D in a counted insert; cursor after ^^D -- the repeated lines differ
134. [FIXED] [D224](#D224) -- ^T in Replace mode inserts the indent instead of overwriting -- rare
135. [FIXED] [D054](#D054) -- showmatch with a counted insert: final cursor -- two columns off
136. [FIXED] [D147](#D147) -- ttywerase and altwerase both set -- nvi: the last one set wins
137. [FIXED] [D148](#D148) -- beautify does not strip control characters -- the option has no effect on vi input
138. [KEEP (control characters in print)] [FIXED] [D140](#D140) -- print / noprint options -- `noprint` is unknown, `print` has no effect
139. [FIXED (one screen)] [D142](#D142) -- `:set lines=` / `columns=` do not resize the screen -- the value is only stored
140. [FIXED] [D139](#D139) -- Option values nvi rejects are stored silently -- `ts=-1`, `sidescroll=0`, `columns=0`, `paragraphs=abc`, `term=foo`. Excluded: lisp, sourceany, modeline, msgcat ([OUT OF SCOPE]; copying nvi's messages for them was never decided: ask)
141. [FIXED] [D242](#D242) -- The directory option is not implemented -- temp files ignore it
142. [FIXED] [D155](#D155) -- cedit: history recall and the ESC form -- unverified (1/1)
143. [FIXED] [D156](#D156) -- filec: file-name completion display on the ex line -- unverified (1/1)
144. [FIXED] [D154](#D154) -- shell: $0 of the shell that runs :! commands -- "/bin/sh" where nvi gives "sh"
145. [FIXED (buffer)] [D157](#D157) -- tildeop: `"a~w` should be refused; cursor after `~b` -- Sub-cases: `~j` / `~k` starting mid-line is an nvi bug (keep govi); the `~b` cursor is a possible one (decide)
146. [FIXED] [D130](#D130) -- `:su` is parsed as substitute, not suspend -- "No previous substitution"
147. [FIXED] [D131](#D131) -- Ex file commands accept ranges and arguments nvi rejects -- `:1,2f`, `:1cd`, `:1set`, `:version x`, `:prev +2` (may be fixed: only the `:1so` sub-case, with D127)
148. [FIXED] [D118](#D118) -- `:cd` does not expand %, and accepts a range or extra arguments -- rare
149. [FIXED] [D099](#D099) -- Ex `:u`: cursor after a redo; `:u` inside `:g` -- line 1 where nvi is on line 2
150. [FIXED] [D088](#D088) -- Print flags (# l p) after s & m t j > d are ignored -- no output. Sub-case: nvi printing the line twice for `2p #` is an nvi bug (keep govi)
151. [FIXED] [D098](#D098) -- `g/foo/&` with no previous substitute; `g!foo!d` -- batch-only
152. [FIXED] [D051](#D051) -- ^X hex entry: `^X g`, `^X<Esc>`, pending display -- Excluded: more than 2 hex digits ([KEEP]); the `R ^X 41` sub-case is an nvi bug (keep govi)
153. [KEEP (arrow keys)] [D223](#D223) -- Del, Insert, PgUp, PgDn, Home, End in insert mode -- nvi treats them as `<Esc>` plus keys; the entry says to ask before changing these. Excluded: arrow keys ([KEEP], user-approved)
154. [FIXED] [D245](#D245) -- Q from a split screen, then vi -- both screens remain; uncertain, may be an oracle quirk
155. [FIXED] [D235](#D235) -- Under secure, the vi ! command is refused only after its line is typed -- visible only in a burst
156. [FIXED] [D038](#D038) -- ^C in normal mode does not flush typeahead -- visible only in a burst
157. [FIXED] [D231](#D231) -- `: :2d` (a blank between colons) is accepted -- nvi: "Unknown command name"
158. [FIXED] [D090](#D090) -- `:s` case modifiers \u\L and \L\u -- possible nvi bug, rare input: user decides
159. [KEEP] [D190](#D190) -- After an invalid regex, n repeats the earlier valid pattern -- possible nvi bug, and govi's behavior is the more useful
160. [FIXED] [D030](#D030) -- Huge counts: overflow -- possible nvi bug in the overflow check; decide one policy, do not copy the wrap (may be fixed: partly -- `d<huge>j` and `<huge>j` now fail via D065)
161. [KEEP] [D178](#D178) -- Keys typed in the same burst as Q are processed -- possible nvi bug (a tty artifact): keep govi

### Level 5 -- visible but harmless: layout, message text, prompts, bells

162. [FIXED] [D191](#D191) -- report: "N lines deleted / yanked / added / changed / joined / shifted / moved" is never printed -- no feedback after every large delete, yank, put, `:s`, `:g` or undo, and the `report` option does nothing; the most visible message gap (includes D065's `d99j` leftover)
163. [KEEP] [D193](#D193) -- File-entry status message and "N files to edit" -- seen at every file open and switch: "a.txt: 5 lines, 55 characters" where nvi says "a.txt: unmodified: line 1"
164. [FIXED] [D192](#D192) -- Trailing period and program prefix on messages -- cross-cutting; one pass over the message texts (includes the period leftovers of D075 and D093)
165. [FIXED] [D150](#D150) -- showmode: the "*" appears too early; cw has no "$" marker -- the cw end marker is a visible vi habit
166. [FIXED] [D176](#D176) -- Ex mode (Q, ^\, -e): output grows down from the top instead of scrolling up from the bottom -- the whole ex-mode screen layout; the contents match
167. [FIXED] [D202](#D202) -- Empty-register and @ messages -- `p` with an empty buffer and `@@` say nothing
168. [FIXED] [D199](#D199) -- Missing "No command to repeat", "No following lines to join" and # messages -- silent failures
169. [KEEP] [D194](#D194) -- Refusing a modified buffer: message text -- "No write since last change" where nvi says "File modified since last complete write; ..."
170. [FIXED] [D198](#D198) -- No-match, no-previous-pattern and RE error texts -- wording
171. [FIXED] [D036](#D036) + [D133](#D133) -- z or Z followed by an unknown key (incl. ZQ): a bell instead of the usage message -- wording
172. [FIXED] [D203](#D203) -- "X isn't a vi command" is missing for some unbound keys -- gf gt gT ^O ^X ^K ^@ ^_ ^?. Excluded: the bell-versus-message policy at boundaries ([KEEP - ASK FIRST]); counted k / - at the start of the file now ring anyway (D065 fix)
173. [FIXED (verbose, ! prompt)] [D201](#D201) -- "Search wrapped" shown on dn / cn / dN, missing on j^A; verbose shows one message of two -- Excluded: the typeahead rule ([KEEP]); `G/x` / `G^A` is an nvi bug (keep govi)
174. [FIXED] [D204](#D204) -- "Interrupted" on ^C at prompts; ^C at the more-prompt shows the next page -- nvi ends the listing
175. [FIXED] [D195](#D195) -- OS error messages, incl. a leaked temp-file name -- `:e nonexist`, `:w nodir/x`, `:w /tmp`
176. [FIXED (except -S -c wq message position)] [D211](#D211) -- Miscellaneous file-command messages -- `:r file` prints nothing; `:w>>`, `:vi`
177. [FIXED] [D205](#D205) -- ! filter messages -- echo of the expanded command; `:0!`
178. [FIXED] [D206](#D206) -- Tag error messages; taglength in the "tag not found" text -- wording
179. [FIXED] [D207](#D207) -- ^^ and `:e #` messages -- wording
180. [FIXED] [D209](#D209) -- :co / :t / :m, :k and usage-string texts -- wording
181. [FIXED] [D210](#D210) -- `:set` error texts -- wording
182. [FIXED] [D184](#D184) -- -S (secure) message for `:r !cmd` -- wording
183. [FIXED] [D249](#D249) -- `:t'a` / `:m'a` with an unset mark: message -- wording
184. [FIXED] [D251](#D251) -- "Ex command failed: pending commands discarded" is never printed -- the discarding itself matches
185. [FIXED] [D134](#D134) -- :exusage / :viusage text -- wording and command set
186. [FIXED (except :pre, :cs find)] [D135](#D135) -- :help, :version, :preserve, :recover, :resize, :cscope messages -- wording. Excluded: :open :perl :perldo :tcl :script ([OUT OF SCOPE] as commands)
187. [FIXED] [D141](#D141) -- `:set` and `:set all` listings -- `:set` lists cdpath, directory, scroll and shell as changed and so pages; column layout. Excluded: the filec default ([KEEP]); the w300 / modeline / sourceany lines (out of scope)
188. [FIXED] [D072](#D072) -- Ex print of control characters and tabs -- show ^A / ^I forms and expand tabs by tabstop. Sub-case: nvi omitting "`$`" under `list` is an nvi bug (keep govi's "`$`")
189. [FIXED] [D146](#D146) -- `number` is ignored by ex print commands -- no line numbers on `:p` output
190. [FIXED] [D217](#D217) -- A tab that crosses the right margin of a wrapped line -- the drawn text and the cursor column differ on the continuation row
191. [FIXED] [D070](#D070) -- Screen position after dH / dL -- same text, other top line
192. [FIXED] [D246](#D246) -- Split screens: a long file name is not shortened on the left status row -- layout
193. [FIXED] [D255](#D255) -- Splits: the old screen's view after the new screen takes the top -- govi recenters
194. [FIXED (status refresh, empty file)] [D256](#D256) -- Other split-screen differences seen while fixing D121 -- status text (the first bullet follows from D100), stale status lines, ^W in insert mode
195. [FIXED (warning, wait)] [D149](#D149) -- warn: "File modified since last write." before :! -- the entry's own correction says the direction is unclear: recheck first
196. [FIXED] [D153](#D153) -- tabstop larger than the screen width -- unverified (1/1)
197. [KEEP] [D208](#D208) -- Display while a command is pending -- visible only mid-command (includes D028's leftover: "Usage: ZZ" is cleared by the next key)
198. [FIXED] [D112](#D112) -- `:wq !cat` (one word) message and the `:w !cmd` prompt -- leftover of the [FIXED] entry; message / prompt only
199. [CLOSED] [NOT REPRODUCED] [D247](#D247) -- `ex -F` prints a message nvi does not -- Excluded: -l lisp ([OUT OF SCOPE])

### Added after the ranking

Entries found after the ranking was made. Each has the level it would get; place it in the
numbered list when the list is next renumbered.

- [FIXED] level 3: [D259](#D259) -- a filter does not save the replaced lines into the default buffer -- `yy:%!cmd` then `p` puts the wrong text
- [FIXED] level 4: [D258](#D258) -- `:w other` does not clear the modified flag, so `:n` / `:q` refuse where nvi allows them -- decided: follow nvi
- [FIXED] level 4: [D260](#D260) -- `-c` on a file that does not exist runs on the empty buffer instead of waiting for the next file
- [FIXED] level 3: [D261](#D261) -- `w` stops on an empty line where nvi skips it
- [FIXED] level 4: [D262](#D262) -- `{` `}` do not stop at a ^L line
- [FIXED] level 4: [D263](#D263) -- `^T^D` at the end of an unindented line inserts a literal ^D
- [FIXED] level 4: [D264](#D264) -- `cw` in an empty buffer inserts text
- [FIXED] level 1: [D265](#D265) -- Tab after an address on the colon line panics govi
- [FIXED] level 3: [D266](#D266) -- `.` after `u` and another command undoes again
- [FIXED] level 3: [D267](#D267) -- a register given to `.` is ignored
- [FIXED] level 4: [D268](#D268) -- `d/re/+0` with the match on the cursor's line does nothing
- [FIXED] level 4: [D269](#D269) -- `3d$` from an empty line deletes the wrong lines
- [FIXED] level 4: [D270](#D270) -- an operator with `` ` `` to a mark at the cursor acts instead of failing
- [FIXED] level 5: [D271](#D271) -- ^@ in insert mode does not ring the bell -- [FIXED] 2026-12-08
- [FIXED] level 4: [D272](#D272) -- `.` expands abbreviations again
- [KEEP] nvi-bug group: [D273](#D273) -- `:s/o/0/3g`: nvi drops the g after a count; keep govi
- [FIXED] level 4: [D274](#D274) -- `>>`, `:>`, `:<` and `:c` do not save the replaced lines into the default buffer -- a later `p` puts older text
- [FIXED] level 4: [D275](#D275) -- an ex command does not reset the sticky column -- `ll:3<CR>j` lands in column 2, nvi column 0
- [FIXED] level 4: [D276](#D276) -- cursor after a linewise P that starts on an all-blank line -- column 0 instead of the last blank
- [FIXED] level 4: [D277](#D277) -- a command run from a map sets dot -- `:map X x`, then `wXj.` deletes a character; nvi leaves the line alone
- [FIXED] level 4: [D278](#D278) -- `>` / `<` leave lines of only blanks unshifted -- nvi shifts every non-empty line
- [FIXED] level 1: [D279](#D279) -- a register that runs itself (`"ayy@a` on a line `@a`) crashes govi with a Go stack overflow -- unsaved work is lost; nvi loops until killed. Fixed with a nesting limit (user decision)
- [FIXED] level 4: [D280](#D280) -- keys run by `@` are not map-expanded -- `:map Q dd` and a buffer holding Q: nvi deletes a line, govi enters ex mode
- [FIXED] level 4: [D281](#D281) -- `r<Esc>` becomes the dot command in nvi -- `rxw3r<Esc>.` replaces three characters in nvi, one in govi; `r<Esc>.` writes a NUL in nvi (likely nvi bug)
- [FIXED] level 4: [D282](#D282) -- in `-e -s` batch mode `:args`, `:f` and `:set ts?` print nothing -- nvi prints them
- [FIXED] level 4: [D283](#D283) -- `u` after a map undoes only the map's last change -- nvi undoes everything the map did and puts the cursor where the map was typed
- [FIXED] level 4: [D284](#D284) -- a register named after an operator (`d"aw`) is accepted -- nvi fails with "Buffers should be specified before the command"
- [KEEP] nvi-bug group: [D285](#D285) -- `A^Tx^W^W` under ai erases text from before the insert in nvi; keep govi
- [FIXED] level 4: [D286](#D286) -- buffer names other than a-z and 1-9 are dropped -- `:1ya *` then `:2pu *` works in nvi, fails in govi; `:ya!` / `:d!` take `!` as a force flag
- [FIXED] level 5: [D287](#D287) -- `""p` puts the default buffer -- nvi says 'Buffer " is empty' -- [FIXED] 2026-12-08
- [FIXED] level 5: [D288](#D288) -- ^D at the `:` prompt in terminal Q mode goes back to vi -- nvi scrolls -- fixed 2026-12-08
- [FIXED] level 4: [D289](#D289) -- the cursor column after `:a` / `:i` / `:c` -- nvi keeps the column, govi goes to column 0 (related to [D275](#D275))
- [FIXED] level 4: [D290](#D290) -- a buffer name before a command that takes none (`"aj`, `"a>>`, `"aiX`) is ignored -- nvi refuses the command with its usage message
- [KEEP (cursor)] [FIXED] level 5: [D291](#D291) -- ^C on the `:` or `/` line -- nvi says "Interrupted" and moves the cursor to column 0; govi leaves it -- fixed 2026-12-08
- [FIXED] level 4: [D292](#D292) -- the cursor after `u` of an o / O / c / I insert -- nvi uses its LOG_CORRECT position, govi where the command was typed. [D009](#D009)'s note that o matches holds only from column 0
- [FIXED] level 5: [D293](#D293) -- `<Esc>` and DEL arriving together in the terminal: govi drops the `<Esc>` -- fixed 2026-12-08 with the tcell change of [D037](#D037)
- [FIXED] level 5: [D294](#D294) -- `:ab x` and `:ab` with none defined show nothing -- nvi gives a usage message and "No abbreviations to display" -- [FIXED] 2026-12-08
- [FIXED] level 4: [D295](#D295) -- `:map` with no arguments lists nothing -- nvi lists every map
- [FIXED] level 5: [D296](#D296) -- `:r file` shows no "N lines, M characters" message -- [FIXED] 2026-12-08
- [FIXED] level 5: [D297](#D297) -- ex output in a split screen is drawn at the bottom of the terminal, not inside the screen; the divider is not in reverse video -- fixed 2026-12-08
- [FIXED] level 5: [D298](#D298) -- a prefix of an option name (`:set fo?`) found a govi-only option -- fixed 2026-12-08
- [KEEP] level 5: [D299](#D299) -- `:s/a/b/ 0` -- nvi runs to the last line, govi substitutes nothing
- [FIXED] level 5: [D300](#D300) -- `:s` with an overflowing count -- nvi says "Count overflow", govi nothing -- [FIXED] 2026-12-08
- [FIXED] level 4: [D301](#D301) -- a failing `:w !cmd` / `:r !cmd` does not stop a batch script in govi -- [FIXED] 2026-12-08
- [CLOSED] level 5: [D302](#D302) -- `:!false` in vi mode -- matches nvi at HEAD (2026-12-08)
- [FIXED] level 3: [D303](#D303) -- a yank or delete into a punctuation buffer (`"%yy`) is lost: "Buffer % is empty" -- [FIXED] 2026-12-08
- [FIXED] level 5: [D304](#D304) -- error messages are not in reverse video -- [FIXED] 2026-12-08 (option `inverseerrors`)
- [FIXED] level 4: [D305](#D305) -- batch mode ignores COLUMNS; scroll is 0 -- [FIXED] 2026-12-08
- [FIXED] level 5: [D306](#D306) -- Q then `vi` rings a bell -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 3: [D307](#D307) -- `:!cmd` in vi mode does not run on the terminal: no input, no interactive programs -- fixed 2026-12-08
- [KEEP] level 4: [D308](#D308) -- `:e` of an unreadable file: nvi opens an empty read-only buffer, govi refuses -- decided: keep govi
- [FIXED] level 4: [D309](#D309) -- `:w!` into a read-only directory fails in govi (safe write needs a temp file) -- decided: keep govi, research writing in place
- [KEEP] level 4: [D310](#D310) -- starting on an unreadable file: govi exits, nvi edits -- decided: keep govi
- [FIXED] level 5: [D311](#D311) -- `!!<CR>` then `.`: message text -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 5: [D312](#D312) -- a ^V-quoted `|` in `:exusage` / `:map` arguments (unverified) -- decided: follow nvi -- [FIXED] 2026-12-08 (with D319)
- [FIXED] level 5: [D313](#D313) -- `:pre` on an unchanged buffer -- decided: follow nvi -- [FIXED] 2026-12-08
- [KEEP] level 5: [D314](#D314) -- `:cs find` with no match: nvi hangs (nvi bug, keep govi) -- decided: keep govi
- [FIXED] level 5: [D315](#D315) -- cscope buffer names, `:recover` alternate name, D251 bell timing -- decided: follow nvi (parts 1, 2); part 3 to look at -- [FIXED] parts 1, 2 (2026-12-08)
- [FIXED] level 4: [D316](#D316) -- `f^A` searches for "a"; bells and messages for [x, #x, U, u, ~ and o in corner cases -- [FIXED] 2026-12-08
- [FIXED] level 3: [D317](#D317) -- `-c 2,4d` (any -c / +cmd with a comma) is refused: "only one -c command may be specified" -- fixed 2026-12-10 without a getopt change
- [FIXED] level 4: [D318](#D318) -- `:r !cmd`: the utility gets an empty stdin, not the terminal -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 4: [D319](#D319) -- `:e file|cmd` takes "file|cmd" as the file name -- [FIXED] 2026-12-08
- [FIXED] level 5: [D320](#D320) -- batch `-e -s -c zzz`: no "Press Enter to continue" after the error -- decided: no prompt, run the script -- [FIXED] 2026-12-08
- [FIXED] level 5: [D321](#D321) -- batch `tagpop` on an empty stack: govi reports an error, nvi an M_INFO the -s flag silences -- [FIXED] 2026-12-08
- [KEEP] nvi-bug group: [D322](#D322) -- nvi reports its own file lock on `:r`/`:w!` of the current file; keep govi -- decided: keep govi
- [FIXED] level 5: [D323](#D323) -- startup messages (-c, EXINIT, exrc, -w) at the top of the terminal instead of the bottom rows -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 4: [D324](#D324) -- a text input in an empty file does not create line 1 (`i<Esc>:w` writes 0 bytes) -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 5: [D325](#D325) -- `^D` in a script: nvi prints a blank line first -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 4: [D326](#D326) -- batch mode does not clear autoprint, prompt, verbose and warn -- decided: follow nvi -- [FIXED] 2026-12-08
- [KEEP] nvi-bug group: [D327](#D327) -- nvi prints the last line again after `1,2p l`; keep govi -- decided: keep govi
- [FIXED] level 5: [D328](#D328) -- `:unabbr` of a word that is not an abbreviation succeeds -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 4: [D329](#D329) -- a failing `:r !cmd` in vi mode moves the cursor (from the source) -- decided: follow nvi -- [FIXED] 2026-12-08
- [KEEP] level 5: [D330](#D330) -- no TERM or an unknown one: nvi refuses to run a batch script -- decided: keep govi
- [KEEP] nvi-bug group: [D331](#D331) -- nvi aborts on `set list`, `1p`, `1`, `2,3p` in a script; keep govi -- decided: keep govi
- [FIXED] level 5: [D332](#D332) -- after `:e f|cmd`, the message block is drawn over the new file's text, not the old one's -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 4: [D333](#D333) -- `:e f|%s/.../` leaves the screen at the top instead of putting the cursor line first -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 4: [D334](#D334) -- `:h` is not taken as `:help` -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 5: [D335](#D335) -- `:f` after editing a missing file says "unmodified", not "new file" -- decided: follow nvi -- [FIXED] 2026-12-08
- [KEEP] level 5: [D336](#D336) -- no "pending commands discarded" after a quoted `|` in a failing argument (nvi quirk) -- decided: keep govi
- [FIXED] level 5: [D337](#D337) -- batch `:vi` does nothing; nvi fails with exit 1 -- decided: follow nvi -- [FIXED] 2026-12-08
- [KEEP] nvi-bug group: [D338](#D338) -- `\>` at the start of a later `:s///g` match never matches in nvi; keep govi -- decided: keep govi
- [FIXED] level 4: [D339](#D339) -- `:recover` matches by absolute path, not nvi's recorded name; the recovered buffer gets an absolute name -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 3: [D340](#D340) -- `:recover` after `:cd` looks in the launch directory (govi bug) -- decided: fix -- [FIXED] 2026-12-08
- [FIXED] level 5: [D341](#D341) -- cscope's "older than the database" check uses sub-second times -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 3: [D342](#D342) -- ^C at the startup "Press Enter to continue" kills govi -- decided: fix -- [FIXED] 2026-12-08
- [FIXED] level 5: [D343](#D343) -- no bell for other keys at the startup prompt -- decided: follow nvi -- [FIXED] 2026-12-08
- [FIXED] level 5: [D344](#D344) -- the `-c wq` exit message is not shortened to fit one row -- decided: follow nvi -- [FIXED] 2026-12-08
- [KEEP] level 5: [D345](#D345) -- a script that ends without `q` exits 1 in nvi (looks like an nvi bug)
- [KEEP] level 5: [D346](#D346) -- a/i/c input lines are counted as script lines in govi's error prefix
- [FIXED] level 3: [D347](#D347) -- any `:g` leaves the buffer modified, so a script's `q` fails (govi bug)
- [FIXED] level 5: [D348](#D348) -- `noopen` does not block `:visual`
- [FIXED] level 4: [D349](#D349) -- ex-mode `:bg`, `:fg`, `:resize`, `:vsplit`, `:E` do not fail as vi-only commands
- [FIXED] level 4: [D350](#D350) -- `:e #` after re-editing the same file fails; the temp file becomes the alternate
- [FIXED] level 5: [D351](#D351) -- `vi -r` success message differs; no "older versions" notice
- [KEEP] level 5: [D352](#D352) -- govi-only "recovery file exists" warning when opening a file -- kept; now cheap, interruptible, and off with -N
- [KEEP] level 5: [D353](#D353) -- `:recover` accepts a recovery file's path (govi extension)
- [KEEP] level 5: [D354](#D354) -- `-r` listing order
- [FIXED] level 5: [D355](#D355) -- Q after the startup prompt writes over the prompt row
- [FIXED] level 4: [D356](#D356) -- `lines`/`columns` during startup are 24x80, not the terminal's
- [FIXED] level 5: [D357](#D357) -- `-c 'e file'` shows the file status at a Press Enter prompt
- [KEEP] level 5: [D358](#D358) -- no "pending commands discarded" for a `|` inside a failing argument (same nvi scan as D336)
- [KEEP] nvi-bug group: [D359](#D359) -- `[\<]` is an RE error in nvi (re_conv rewrites inside brackets); keep govi -- decided: keep govi
- [FIXED] level 5: [D360](#D360) -- `-c 'r !cmd'` that fails prints no "!"
- [FIXED] level 4: [D361](#D361) -- `:r !` in EXINIT runs; nvi refuses ("no file read in yet")
- [FIXED] level 2: [D362](#D362) -- autowrite writes a file whose `readonly` option is set (^Z, :stop, :suspend, :!) -- nvi refuses with "File readonly, modifications not auto-written" -- decided: follow nvi
- [FIXED] level 5: [D363](#D363) -- `:sh` exit status: nvi prints "/bin/sh -i: exited with status N" on the normal screen, govi on the vi status row -- decided: follow nvi
- [FIXED] level 5: [D364](#D364) -- `shell` naming a missing program: Go's "fork/exec ..." text instead of nvi's "Error: execl: ..." -- decided: follow nvi
- [FIXED] level 4: [D365](#D365) -- an empty `shell` option: nvi refuses ("No shell edit option specified"), govi runs /bin/sh -- decided: follow nvi
- [FIXED] level 4: [D366](#D366) -- with `stty -ixon`, ^Q is nvi's literal-next character; govi inserts it -- decided: follow nvi (^Q literal-next)
- [FIXED] level 5: [D367](#D367) -- `Q` and `sh` in ex mode: nvi writes a blank row first, govi overwrites the shell's last row -- decided: follow nvi
- [FIXED] level 5: [D368](#D368) -- Q `stop` with autowrite: the write message comes after the resume -- decided: follow nvi
- [FIXED] level 5: [D369](#D369) -- batch `sh`: nvi runs the shell, govi says "Shell not available" and stops -- decided: follow nvi
- [FIXED] level 5: [D370](#D370) -- `matchtime=0`: nvi holds the showmatch flash until the next key -- decided: follow nvi
- [FIXED] level 5: [D371](#D371) -- showmatch with no matching bracket: nvi rings the bell ("Unmatched )" with verbose), govi is silent -- decided: follow nvi
- [FIXED] level 5: [D372](#D372) -- showmatch with the match above the screen: govi parks the cursor in the corner for matchtime -- decided: follow nvi
- [FIXED] level 4: [D373](#D373) -- `escapetime` / `notimeout` ignored for a lone `<Esc>` and the terminal's cursor keys (the "Left" part of D151) -- decided: follow nvi; GoVi.app differs
- [FIXED] level 3: [D374](#D374) -- `d0 d^ y0 y^ c0 c^ >0 <0` with an empty range: nvi fails with a bell, govi acts (`c0X<Esc>` inserts) -- decided: follow nvi
- [FIXED] level 5: [D375](#D375) -- `dG dH dL dM d} d'a yG <G >G` in an empty file: nvi bells, govi is silent -- decided: follow nvi
- [FIXED] level 5: [D376](#D376) -- `)` on a last line that is empty or blank: nvi is silent, govi rings -- decided: follow nvi
- [FIXED] level 4: [D377](#D377) -- `y]]` / `d99999]]` with no later section: nvi is linewise, govi characterwise -- decided: follow nvi
- [KEEP] nvi-bug group: [D378](#D378) -- nvi crashes (SIGBUS) on `d(` `y(` `c(` from column 0 of an indented line; keep govi -- decided: keep govi
- [FIXED] level 5: [D379](#D379) -- a count before `'` or `` ` ``: nvi says "Usage: '['a-z]", govi nothing -- decided: follow nvi
- [FIXED] level 5: [D380](#D380) -- searches in an empty file: different messages, and nvi does not remember the pattern -- decided: follow nvi, keep govi for `` `a ``
- [FIXED] level 5: [D381](#D381) -- bad count or buffer on an empty file: nvi reports the argument error first (`:ya`, `:d`, `:>`, `:<`, `:j`, `:co`, `:k`) -- decided: follow nvi
- [FIXED] level 4: [D382](#D382) -- `w W e E` and word operators on a whitespace-only last line act from column 0 in nvi (last-line sibling of D003) -- decided: follow nvi
- [FIXED] level 4: [D383](#D383) -- `:s///c` in ex mode (batch, `-e`, Q): govi has no line-based confirm; the answers run as commands -- decided: follow nvi
- [FIXED] level 2: [D384](#D384) -- `:g/pat/s//rep/c`: govi ignores the c flag inside `:g` and substitutes everything -- decided: follow nvi
- [FIXED] level 5: [D385](#D385) -- the first `:s///c` prompt ends with a period -- decided: follow nvi
- [FIXED] level 5: [D386](#D386) -- `:s///c` with one candidate: the prompt stays on the status row -- decided: follow nvi
- [FIXED] level 4: [D387](#D387) -- cwd is HOME: govi sources the home .exrc / .nexrc twice -- decided: follow nvi
- [FIXED] level 4: [D388](#D388) -- `e` `n` `tag` `so`+`e` `r file` in EXINIT / .exrc: nvi runs them, govi ignores them silently -- decided: follow nvi
- [FIXED] level 5: [D389](#D389) -- `!cmd` in EXINIT / .exrc: nvi shows "!" and "Press Enter to continue" -- decided: follow nvi
- [FIXED] level 5: [D390](#D390) -- startup error text: `Error:` prefix placement and the "no file read in yet" wording -- decided: follow nvi
- [FIXED] level 5: [D391](#D391) -- an unreadable .exrc: Go's open error with the path twice -- decided: follow nvi
- [KEEP] nvi-bug group: [D392](#D392) -- nvi crashes (SIGSEGV) on `cd` in EXINIT / a startup script; keep govi -- decided: keep govi
- [FIXED] level 4: [D393](#D393) -- `-t tag` (and `:tag` into another file): nvi centers the tag line, govi puts it on the first row -- decided: follow nvi
- [FIXED] level 5: [D394](#D394) -- a message exactly as wide as the screen fits in nvi, wraps into the overlay in govi -- decided: follow nvi; keep govi for the dropped character at cols+1
- [KEEP] level 4: [D395](#D395) -- `:Ta tag` then `:tagpop`: nvi returns to line 1, govi to the line it was on -- decided: trace nvi first; keep govi unless nvi intends line 1 -- kept after the trace (nvi bug)
- [FIXED] level 4: [D396](#D396) -- tag addresses `/pat/;/pat2/` and `$`: govi fails a tag nvi finds -- decided: follow nvi
- [FIXED] level 4: [D397](#D397) -- a tag jump sets the last search pattern: nvi `n` / `N` repeat it, govi says "Pattern not found" -- decided: follow nvi
- [FIXED] level 5: [D398](#D398) -- `:set lisp` / `nolisp`: nvi says "The lisp option is not implemented.", govi is silent -- decided: follow nvi
- [FIXED] level 4: [D399](#D399) -- an empty NEXINIT / EXINIT counts as set in nvi: it suppresses EXINIT and the home startup files -- decided: follow nvi
- [FIXED] level 4: [D400](#D400) -- `:g` was quadratic in the number of matched lines (Gemini G-33)
- [FIXED] level 4: [D401](#D401) -- `:0s/pat/rep/ count` range from address 0 now follows nvi (Gemini G-10)
- [KEEP] nvi-bug group: [D402](#D402) -- nvi skips the character after a `:s` count (`1p`, `1g`); keep govi -- decided: keep govi
- [KEEP] nvi-bug group: [D403](#D403) -- nvi wraps a `:s` count of 2^32 or more; keep govi -- decided: keep govi
- [FIXED] level 1: [D404](#D404) -- a failed write was ignored and replaced the file with a truncated one; now reported, old file kept (Gemini G-1, G-34)
- [FIXED] level 4: [D405](#D405) -- a batch script line over 64 KiB ended the script silently (Gemini G-13)
- [FIXED] level 4: [D406](#D406) -- SIGXFSZ ignored by the parent: the terminal editor dies instead of reporting the write error (part of Gemini G-15)
- [FIXED] level 1: [D407](#D407) -- split screens shared one recovery file and lock; a :w in one deleted the other's recovery file (Gemini G-3)
- [FIXED] level 1: [D408](#D408) -- `:recover <path>` deleted the file it named (Gemini G-21)
- [FIXED] level 5: [D409](#D409) -- ^V or ^Q alone in command mode: govi says "^V isn't a vi command", nvi says nothing
- [FIXED] level 5: [D410](#D410) -- verbose text-input messages ("No more characters to erase") are not erased by the next key
- [FIXED (vi mode)] [KEEP (ex mode)] level 5: [D411](#D411) -- `-t tag -c cmd`: nvi shows the command's output on the status row, govi on the startup screen with Press Enter
- [KEEP] level 5: [D412](#D412) -- a relative `shell` name: nvi's execl fails ("No such file or directory"), govi finds it through PATH
- [FIXED] level 4: [D413](#D413) -- a filter with a missing shell: nvi replaces the lines with the empty output, govi leaves them
- [FIXED] level 3: [D414](#D414) -- `:s///c|cmd` ran the rest of the line before the answers
- [KEEP] nvi-bug group: [D415](#D415) -- nvi runs a multi-line `:@` buffer in reverse order; keep govi -- decided: keep govi
- [FIXED] level 5: [D416](#D416) -- with verbose a failed motion rings the bell as well as showing the message (nvi: message only)
- [FIXED] level 4: [D417](#D417) -- `]]` as an operator target stops at (and includes) a `}` line in nvi
- [KEEP] nvi-bug group: [D418](#D418) -- nvi crashes on `d)` `y)` `c)` from the middle of a blank last line; keep govi -- decided: keep govi
- [FIXED] level 5: [D419](#D419) -- the ruler column for a cursor on a tab: nvi shows the screen column, govi the character position
- [FIXED] level 1: [D420](#D420) -- file-name completion crashed when the longest name rounded up to the screen width (Gemini G-4)
- [FIXED] level 4: [D421](#D421) -- a tab wider than 127 columns was drawn as width 0 (Gemini G-5)
- [FIXED] level 1: [D422](#D422) -- the crash handler replaced the Go runtime's fault handling; no build without cgo (Gemini G-15; not an nvi divergence)
- [FIXED] level 5: [D423](#D423) -- TestPtyBangOnTerminal failed with SHELL=ksh (Gemini G-29; test only)
- [FIXED] level 5: [D424](#D424) -- a tab on the colon line is not cut at the right margin
- [FIXED] level 4: [D425](#D425) -- a ^V-quoted tab in a `:set` value is not stored (seen once)
- [FIXED] level 5: [D426](#D426) -- ex-only and screen commands in startup scripts give other messages ("command not available in ex mode" in nvi)
- [FIXED] level 5: [D427](#D427) -- output and informational messages from startup commands are not shown (nvi shows them and Press Enter)
- [FIXED] level 4: [D428](#D428) -- `stop` in EXINIT: nvi suspends, govi says "no suitable screen available"
- [FIXED] level 5: [D429](#D429) -- `:so` of a directory: "Input/output error" in nvi, "Is a directory" in govi
- [FIXED] level 5: [D430](#D430) -- `-t` with a missing tag: nvi adds the file status after the error
- [FIXED] level 1: [D431](#D431) -- the buffer reads the open file lazily: another program rewriting it in place (or govi's own in-place `:w` on iOS) blanks or shifts lines, and `:w` saves the damage
- [FIXED] level 2: [D432](#D432) -- `:w` does not refuse when the file changed on disk since it was read ("file modified more recently than this copy")
- [FIXED] level 2: [D433](#D433) -- a dangling backup symlink makes `:w` create the file it points to; nvi uses O_EXCL
- [FIXED] level 3: [D434](#D434) -- `:so /dev/zero` reads until memory runs out; nvi refuses files over 1 MB
- [FIXED] level 2: [D435](#D435) -- a failed recovery write is silent and clears the dirty flag; no fsync before the rename ("File backup failed" in nvi)
- [FIXED] level 4: [D436](#D436) -- the line cache is bounded by runes only: 5M empty lines take 373 MB
- [FIXED] level 4: [D437](#D437) -- GoVi.app: a long colon line is cut off and the cursor goes off the grid; the terminal wraps it
- [FIXED] level 5: [D438](#D438) -- GoVi.app draws at the window size after `:set co` / `:set li`
- [FIXED] level 4: [D439](#D439) -- wide characters on the status and colon lines are drawn one column each: the terminal drops characters
- [FIXED] level 1: [D440](#D440) -- GoVi.app crashes (all windows) when a selection starting past the right margin is copied
- [FIXED] level 2: [D441](#D441) -- GoVi.app: a tooltip reads engine state during a long command (macOS data race); closing a tab mid-command on iOS empties the buffer
- [FIXED] level 4: [D442](#D442) -- `govi -g`/`:gui`: a failed launch leaves its payload, which the next GoVi.app launch replays; newlines in names inject payload lines
- [FIXED] level 5: [D443](#D443) -- `:gui` releases the lock after launching GoVi.app (rare read-only open)
- [FIXED] level 5: [D444](#D444) -- a failed GoviStart leaves a vi.XXXXXX temp file
- [FIXED] level 3: [D445](#D445) -- ^C during a filter kills only the shell; `sleep` and other children keep running
- [FIXED] level 3: [D446](#D446) -- ^C cannot stop a backtick file-name expansion (`` :e `sleep 38` ``)
- [FIXED] level 5: [D447](#D447) -- `:sh` from a startup file ignores an earlier `:cd`
- [FIXED] level 4: [D448](#D448) -- Linux (untested): a captured `:!` may end with an I/O error (pty EIO)
- [KEEP] level 4: [D449](#D449) -- an interrupted `:%!` keeps the lines; nvi deletes them ("Interrupted; 30 lines deleted") -- proposed keep govi -- decided (user 2026-12-09): keep govi
- [FIXED] level 3: [D450](#D450) -- file-name completion splits a multibyte character (`:e caf<Tab>` with cafe-acute and cafe-grave inserts U+FFFD)
- [FIXED] level 5: [D451](#D451) -- C1 control characters are drawn as a blank column; nvi shows `\x80`
- [FIXED] level 5: [D452](#D452) -- `:cs kill` hangs when cscope is still writing
- [FIXED] level 1: [D453](#D453) -- regex `*` recurses once per character: `:s/.*/x/` on a 5M-character line kills govi with a stack overflow; `.*X` is quadratic
- [FIXED] level 4: [D454](#D454) -- an appended or partial-range write makes no backup (nvi backs up on every write)
- [FIXED] level 5: [D455](#D455) -- an unwritable recovery directory is reported at the first change, not when the file is opened
- [FIXED] level 3: [D456](#D456) -- a `:s` or `:g` that changes nothing marks the buffer modified, so `:q` refuses (vi mode; scripts are D347)
- [FIXED] level 4: [D457](#D457) -- regex patterns over 4096 NFA instructions (large counted repeats of nullable groups) fall back to the exponential backtracker
- [FIXED] level 5: [D458](#D458) -- an interrupted shell command in ex mode or -c shows only "Interrupted" (nvi adds proc_wait's messages)
- [FIXED] level 4: [D459](#D459) -- a filter that reads /dev/tty does not get the typed keys (govi's reader takes them)
- [KEEP] level 5: [D460](#D460) -- regex `\>$` matches in govi only; Spencer's one-step assertions fail it -- proposed keep govi (nvi bug) -- decided (user 2026-12-09): keep govi
- [FIXED] level 4: [D461](#D461) -- U+0085 and U+00A0 split file-name arguments (strings.Fields); nvi splits on blanks only
- [FIXED] level 5: [D462](#D462) -- completion fails again after completing an NFD name (the colon line is normalized to NFC)
- [FIXED] level 5: [D463](#D463) -- a tab on the second row of a wrapped colon line counts from the start of the line
- [FIXED] level 5: [D464](#D464) -- combining marks take a blank column of their own; the accent is lost
- [FIXED] level 5: [D465](#D465) -- `u` with nothing to undo rings the bell under verbose; nvi says "No changes to undo"
- [FIXED] level 4: [D466](#D466) -- `:q` (or another file/screen change) inside `:g` runs; nvi fails it ("Global/v command running when the file/screen changed")
- [FIXED] level 4: [D467](#D467) -- a colon line taller than the screen shows its start; nvi scrolls to keep the cursor on the last row
- [FIXED] level 4: [D468](#D468) -- a cscope that exits mid-query reports EOF and keeps its connection; nvi reports an I/O error and drops it
- [FIXED] level 4: [D469](#D469) -- cscope lines before the count line are discarded; nvi shows them (endless output never returns in govi)
- [KEEP] level 5: [D470](#D470) -- a tabstop larger than the screen on the colon line: govi cuts the tab and scrolls; nvi refills and leaves the cursor after `:`
- [FIXED] level 5: [D471](#D471) -- `:E` of another file with an unusable recdir: the overlay lacks nvi's file line and status
- [KEEP] level 5: [D472](#D472) -- `:k` with a non-ASCII mark name: nvi's byte-only build refuses it, govi sets the mark
- [FIXED] level 5: [D473](#D473) -- `vi -e -s` on a terminal is treated as a script (prefix "script, N:", exit 1); nvi decides by isatty(stdin)
- [FIXED] level 4: [D474](#D474) -- `w` does not move off a letter that has a combining mark (lands on the mark and snaps back)
- [KEEP] nvi-bug group: [D475](#D475) -- `[count]L` on a screen the file does not fill jumps back in nvi; keep govi
- [FIXED] level 5: [D476](#D476) -- the undo report after a counted `o` ("3 lines changed; 3 lines deleted" where nvi says nothing)
- [FIXED] level 4: [D477](#D477) -- a new split screen starts with no alternate file name; nvi copies it (screen_init)
- [FIXED] level 5: [D478](#D478) -- `-c` with a `-t` tag that is not found: the tag error is missing from the startup output
- [FIXED] level 5: [D479](#D479) -- `vi -e -t nosuch`: no Press Enter prompt after the tag error
- [FIXED] level 5: [D480](#D480) -- Q mode `e file|p`: govi prints the status line before the command's output
- [KEEP] level 5: [D481](#D481) -- `:version` outside vi mode lacks nvi's final period
- [FIXED] level 4: [D482](#D482) -- keys typed ahead across the startup prompt and `Q` are lost
- [FIXED] level 5: [D483](#D483) -- a capitalized name for a command without a new-screen form (`:F`, `:T x`) is accepted
- [FIXED] level 4: [D484](#D484) -- with `ignorecase`, a back-reference matches text of the other case (nvi compares it exactly)
- [FIXED] level 5: [D485](#D485) -- `vi -e -s` at a terminal runs headless: `:vi` fails and text input does not autoindent
- [FIXED] level 4: [D486](#D486) -- `!` is taken as a force flag on ex commands that have none (`:2p!`, `:2co! 0`, `:2k! x` run in govi; nvi gives usage errors)
- [FIXED] level 5: [D487](#D487) -- cursor after a pending ^V on the colon line (nvi puts it on the `^`)
- [KEEP] level 5: [D488](#D488) -- nvi drops a character where it wraps long output in the vi overlay (nvi bug)
- [KEEP] level 5: [D489](#D489) -- text behind the overlay when ex output scrolls up over a scrolled screen (nvi leaves the rows where they were)
- [KEEP] level 5: [D490](#D490) -- `q` at a cscope preamble page drops the connection (nvi keeps reading and hangs)
- [FIXED] level 5: [D491](#D491) -- a cscope that exits after the count line, before its prompt: govi says "\<dir>: EOF" and keeps the connection
- [KEEP] level 5: [D492](#D492) -- `leftright` with a long line of tabs hangs nvi (govi draws it)
- [KEEP] level 5: [D493](#D493) -- `leftright` + `number`: a shifted colon line makes nvi repaint the text without numbers
- [KEEP] level 5: [D494](#D494) -- `:*` accepts an address (nvi: "Usage: * [buffer]")
- [FIXED] level 1: [D495](#D495) -- a successful `q` / `wq` / `x` still runs the rest of a `|` line (`wq!|d|w` rewrites the file)
- [FIXED] level 5: [D496](#D496) -- `:recover <name>` in a script prints the M_INFO "No files named" message
- [KEEP] level 5: [D497](#D497) -- an empty tags file: nvi adds "Error: tags: Invalid argument" (nvi bug)
- [FIXED] level 4: [D498](#D498) -- a CR inside a tag pattern: ex-mode `:tag` and `ex -t` miss silently (nvi: "search pattern not found")
- [FIXED] level 2: [D499](#D499) -- an empty insert (`i<Esc>`) does not set the dot command, so `.` repeats the change before it (`x` ... `i<Esc>` ... `.` deletes text)
- [FIXED] level 5: [D500](#D500) -- `:c` and `:d|a` (a command line ending in ex text input) lose their "N lines deleted" report
- [FIXED] level 4: [D501](#D501) -- the redo cursor after a filter (`!!sort` then `uu`)
- [FIXED] level 4: [D502](#D502) -- `U` after an insert that typed a `<CR>` rewrites the new line (nvi leaves it)
- [KEEP] level 4: [D503](#D503) -- `U` after a filter restores the cursor line in govi; nvi does nothing
- [KEEP] level 5: [D504](#D504) -- `U`'s report counts lines it did not change in nvi
- [FIXED] level 4: [D505](#D505) -- `leftright`: a sidescroll step past the cursor crashes nvi; govi draws a window without the cursor
- [KEEP] level 5: [D506](#D506) -- `:set columns=` wider than the terminal (nvi garbles the screen)
- [FIXED] level 4: [D507](#D507) -- `:vs` with no file: the new screen keeps the cursor column (nvi: column 0)
- [FIXED] level 5: [D508](#D508) -- a file switch inside a map, `@` buffer or tag jump, then motions: the screen placement
- [FIXED] level 5: [D509](#D509) -- a failed command in a map rings the bell twice
- [FIXED] level 4: [D510](#D510) -- `^^` and `^]` replayed from a map or `@` buffer are "not a vi command"
- [FIXED] level 5: [D511](#D511) -- the file status after a split screen closes gets a trailing period
- [FIXED] level 5: [D512](#D512) -- `:Ta` and `:E +cmd` report line 1 in the new screen's status
- [FIXED] level 5: [D513](#D513) -- a file switch in a map followed by one command leaves the status row blank (nvi keeps the file status)
- [KEEP] level 5: [D514](#D514) -- `^V^@` on the colon line ends the line in nvi (nvi bug) -- decided: keep govi
- [FIXED] level 4: [D515](#D515) -- govi only: the first ex line typed after SIGQUIT is lost
- [FIXED] level 5: [D516](#D516) -- `^V` before a cursor key's escape sequence on the colon line: govi decodes the key first
- [FIXED] level 5: [D517](#D517) -- a cursor-key string in a map's right side is not the cursor key
- [KEEP] level 5: [D518](#D518) -- `{ }` after `:set para= sect=`: nvi keeps the last non-empty macro list (nvi bug) -- decided: keep govi
- [FIXED] level 5: [D519](#D519) -- the first "Press any key" prompt after `vi -t` lacks nvi's shorter form
- [KEEP] level 5: [D520](#D520) -- `:tagprev` after a jump away goes to the wrong file in nvi (nvi bug) -- decided: keep govi
- [KEEP] level 5: [D521](#D521) -- the first colon command's output after ex's `vi` (nvi shows nothing; nvi bug) -- decided: keep govi
- [FIXED] level 2: [D522](#D522) -- `:w` replaces the file (temp + rename): breaks symlinks and hard links, refuses /dev/null, fails in a read-only directory (decided: write in place after a safety copy)
- [FIXED] level 2: [D523](#D523) -- after a failed write, `:q` quits without `!` (decided: refuse and say the write failed)
- [FIXED] level 2: [D524](#D524) -- A mark follows a line moved by :m in nvi (govi dropped it). KEEP: govi's marks also follow lines moved up; nvi loses them
- [KEEP] level 2: [D525](#D525) -- :w ./f onto the current file by another spelling (nvi refuses, govi writes) -- decided: keep govi
- [FIXED] level 3: [D526](#D526) -- Output of !cmd and w !cmd passed through raw by nvi (govi re-lines it)
- [FIXED] level 2: [D527](#D527) -- `> >` and `< <` with a space (nvi usage error, govi double shift)
- [FIXED] level 3: [D528](#D528) -- \/ and \? addresses not recognized by govi (documented in vi.ref)
- [KEEP] level 3: [D529](#D529) -- :set window=0 stored as 1 in govi -- decided: keep govi
- [FIXED] level 2: [D530](#D530) -- backup option value shell-expanded in nvi (quotes removed)
- [FIXED] level 3: [D531](#D531) -- :!pwd after :cd physical vs logical path (benign, symlinked /tmp only)
- [FIXED] level 3: [D532](#D532) -- cursor column back in vi after Q and `-` or a search address
- [KEEP] level 5: [D533](#D533) -- R crossing wraplen loses an original character in nvi (nvi bug) -- decided: keep govi
- [FIXED] level 5: [D534](#D534) -- wrapmargin larger than the screen: nvi never wraps (nvi accident)
- [KEEP] level 3: [D535](#D535) -- failed :s with \| bells in nvi only (bell count) -- decided: keep govi
- [KEEP] level 5: [D536](#D536) -- counted R from the last character leaves a NUL in nvi (nvi bug) -- decided: keep govi
- [FIXED] level 4: [D537](#D537) -- abbreviation expansion overflow: stale char (kept) and message lifetime
- [FIXED] level 4: [D538](#D538) -- typing exactly to the right margin: blank row vs ~
- [KEEP] level 5: [D539](#D539) -- ^S in command mode message (tty IXON swallows it in nvi) -- decided: keep govi
- [FIXED] level 5: [D540](#D540) -- :f after :n repeats "N files to edit" (message)
- [KEEP] level 5: [D541](#D541) -- huge line number: Address value overflow (wording) -- decided: keep govi
- [FIXED] level 3: [D542](#D542) -- ex -s error printed after later commands' output in govi
- [FIXED] level 2: [D543](#D543) -- backslash-newline continuation not honored by govi (variant of D095/D106)
- [FIXED] level 2: [D544](#D544) -- initial '' mark in ex batch mode (variant of D068)
- [KEEP] level 3: [D545](#D545) -- vi -v with piped stdin: exit 1 vs 0 (variant of D337; harness-dependent) -- decided: govi uses the terminal when there is one; without one it fails as nvi does (fixed)
- [FIXED] level 2: [D546](#D546) -- "aX failing at column 0 leaves the buffer prefix pending in govi (variant of D290)
- [KEEP] level 2: [D547](#D547) -- d) >) c) y) running to the last line without a sentence end (variant of D058) -- decided: keep govi
- [FIXED] level 2: [D548](#D548) -- \<Esc>O / \<Esc>[ in one burst swallowed by govi (variant of D373; timing)
- [FIXED] level 3: [D549](#D549) -- :map ^A typed as caret+A: govi expanded caret notation (variant of D161)
- [KEEP] level 3: [D550](#D550) -- rx on an empty file: 2 bells vs 1 -- the difference settled in [D316](#D316)
- [KEEP] level 4: [D551](#D551) -- :map listing: default maps, #N maps, Press any key prompt (variant of D158) -- decided: keep govi (#N maps listed: fixed)
- [FIXED] level 4: [D552](#D552) -- Interrupted after q at the more prompt of :g/../p (variant of D204)
- [FIXED] level 4: [D553](#D553) -- scrolling when typing a long wrapped line (variant of D216)
- [FIXED] level 4: [D554](#D554) -- two messages from one command: govi shows one, nvi both with a prompt (variant of D196)
- [KEEP] level 5: [D555](#D555) -- default-address command on an emptied buffer: message (variant of D100) -- decided: keep govi
- [FIXED] level 5: [D556](#D556) -- -l prints nothing in govi on the -e path (variant of D398)
- [FIXED] level 5: [D557](#D557) -- already locked, session is read-only message and prompt (variant of D196)
- [FIXED] level 3: [D558](#D558) -- :mkexrc wrote `set noprint=` in govi (uncovered part of the old U33)
- [FIXED] level 3: [D559](#D559) -- trailing backslash in a sourced set line: error in nvi, was silent in govi
- [KEEP] level 5: [D560](#D560) -- `:set noprompt` in a running ex session: nvi keeps the prompt, govi drops it -- decided: keep govi
- [FIXED] level 5: [D561](#D561) -- `:set combined` refusal message
- [FIXED] level 3: [D562](#D562) -- beautify was not applied to ex command lines and ex text input
- [KEEP] level 3: [D563](#D563) -- notimeout: nvi holds a lone `<Esc>`, govi acts at once -- decided: keep govi for the `<Esc>` that ends a map; a typed one is held as in nvi
- [FIXED] level 5: [D564](#D564) -- scroll=0: ex ^D prints a line in govi, nothing in nvi
- [FIXED] level 5: [D565](#D565) -- verbose: no message for failed f/t/;/,/mark/% in govi
- [FIXED] level 4: [D566](#D566) -- octal: invalid byte shown as \xNN in govi, \ooo in nvi
- [FIXED] level 5: [D567](#D567) -- autowrite before :! shows a write message in govi

These were not given a level:

- [FIXED] [D568](#D568) -- `.` with a count and nothing to repeat: the count stayed, and could crash govi
- [FIXED] [D569](#D569) -- undo of a change of all the lines adds an empty line
- [FIXED] [D570](#D570) -- a typed byte that is not valid UTF-8 hung govi
- [FIXED] [D571](#D571) -- the text of an unfinished insert was not in the recovery file
- [FIXED] [D572](#D572) -- a FIFO froze govi
- [FIXED] [D573](#D573) -- `:sh`: govi was deaf after its shell was killed
- [FIXED] [D574](#D574) -- `^C` did not stop a put with a count
- [FIXED] [KEEP] [D575](#D575) -- the locale's character set
- [FIXED] [D576](#D576) -- `>(` from column 0 shifted the cursor's line too
- [FIXED] [D577](#D577) -- `:s` with `%` as the whole replacement
- [FIXED] [KEEP] [D578](#D578) -- shell commands after the working directory was removed
- [KEEP] [D579](#D579) -- undo after emptying a file left an extra empty line
- [FIXED] [D580](#D580) -- a failed `"ax` left its buffer for the next command
- [FIXED] [D581](#D581) -- `~` on an empty line did not become the `.` command
- [FIXED] [D582](#D582) -- searches that match at the end of a line
- [FIXED] [D583](#D583) -- `:p` moved the cursor to column 0
- [FIXED] [D584](#D584) -- `:0,1d2`: a count replaces a first address of 0
- [FIXED] [D585](#D585) -- `:g` did not always set the previous context mark
- [FIXED] [D586](#D586) -- `H` typed right behind an `<Esc>` used the old screen
- [FIXED] [D587](#D587) -- the cursor's column after `:g/x/d`
- [FIXED] [D588](#D588) -- `^T` and `^D` after control and wide characters
- [KEEP] [D589](#D589) -- a `#` that fails after skipping blanks moves nvi's cursor
- [KEEP] [D590](#D590) -- `^T` in `R` loses text at the end of the line in nvi
- [KEEP] [D591](#D591) -- an address past the end of the file before `;`
- [FIXED] [D592](#D592) -- `:undo` does not set the previous context mark
- [FIXED] [D593](#D593) -- `''` as an ex address after its line was deleted: govi uses the current line
- [KEEP] [D594](#D594) -- a paste in insert mode is literal text; nvi reads it as typed keys
- [FIXED] [KEEP (only where a name goes)] [D595](#D595) -- filec completes file names in some commands only, and in a search and `:a` text
- [FIXED] [KEEP (the title restored, more terminals)] [D596](#D596) -- windowname did nothing; the old title comes back
- [KEEP] [D597](#D597) -- the first edit says when the file changed on disk; nvi waits for `:w`
- [KEEP] [D598](#D598) -- `:vresize` changes the width of a `:vsplit` screen; nvi has no way to
- [KEEP] [D599](#D599) -- `[noeol]` marks a file without a final newline, and `nofixeol` keeps it so
- [KEEP] [D600](#D600) -- with `nofixeol`, `J` and `:join` on the last line remove the final newline
- [KEEP] [D601](#D601) -- `cedit` works at the `/` and `?` prompts, on a history of searches
- [FIXED] [KEEP] [D602](#D602) -- `flash` was ignored: a bell always beeped
- [FIXED] [KEEP] [D603](#D603) -- `-r` and `:recover` took a recovery file another user had put in `recdir`
- [FIXED] [D604](#D604) -- a count or a buffer before a key that is no vi command stayed for the next command
- [FIXED] [D605](#D605) -- a key typed right after `Q` could be lost
- [FIXED] [D606](#D606) -- `^V` did not quote a blank in a file name or other ex word
- [KEEP] [D607](#D607) -- a backslash quotes a blank in a file name
- [FIXED] [D608](#D608) -- a map of an arrow or another special key did nothing
- [FIXED] [D609](#D609) -- a map of `k` was not run by `<Up>`
- [KEEP] level 5: [D610](#D610) -- a name below a regular file (`f/x`) opens as a new file, as in nvi, with a warning that nvi does not give -- decided: govi's warning
- [FIXED] level 3: [D611](#D611) -- ex `vi`'s position and window size (`50vi -`, `50vi .5`) were ignored by govi
- [KEEP] level 5: [D612](#D612) -- `:1,3p|!cmd`: govi shows the printed lines above the command's output, nvi loses them -- decided: keep govi
- [FIXED] level 2: [D613](#D613) -- leaving a buffer with no file name after `:w`: nvi refuses `:e`, `:n` and `:tag` without `!`, govi switches and the text is lost
- [FIXED] level 5: [D614](#D614) -- the message of a command that failed in a map stays for one key more than in nvi
- [FIXED] level 3: [D615](#D615) -- `:E` and `:vsplit` with no name, from a buffer with no file name: nvi opens a new empty one, govi a second copy of the same temporary file
- [FIXED] level 3: [D616](#D616) -- `u` in one screen, `^W`, then `u` in the other does nothing: govi keeps the direction of `u` once, nvi for each file
- [FIXED] level 4: [D617](#D617) -- after `:set ro`, a new screen (`:E g`, `:N`, `:vsplit g`) is readonly too in govi, not in nvi
- [FIXED] level 4: [D618](#D618) -- in ex mode, `^D` twice after typed text leaves ex mode and drops the text; nvi ignores the `^D`s
- [KEEP] level 5: [D619](#D619) -- `:w|!cmd` from vi: govi shows the write message above the command's output, nvi loses it -- decided: keep govi
- [KEEP] level 4: [D620](#D620) -- a filter whose command is killed by a signal: nvi replaces the lines with what it wrote, govi keeps the lines -- decided: keep govi
- [FIXED] level 5: [D621](#D621) -- the message of a vi command in a map is lost when the map goes on

### nvi-bug group

The nvi-bug review judged these to be likely nvi bugs for the whole entry (for D132 and
D159: for everything a decision tag does not already cover). Matching nvi would copy the
bug. They are not in the ranked list.

- [CLOSED] [D040](#D040) -- ^^ in a new `:E` screen re-edits the screen's own file (nvi) vs "No alternate file" (govi) -- user decides: keep "No alternate file" or make the alternate the file the split came from; do not match nvi
- [D057](#D057) -- db / dB / cb / yb from column 0 reaching the previous line -- keep govi (nvi's start column wraps below 0: it deletes the whole last line or yanks the whole next line)
- [D063](#D063) -- ; and , after a failed t / T -- keep govi (nvi repeats an f / F search)
- [D064](#D064) -- dT / cT / yT with the target right next to the cursor -- keep govi (nvi builds a reversed range and deletes the target)
- [D077](#D077) -- A /RE/ address starts searching at the cursor column -- keep govi (POSIX and exref: search from the next line); nvi has done this since 1993; the user decided to keep govi, 2026-12-10
- [D132](#D132) -- :preserve / :recover: recovered content -- keep govi (the oracle build's :preserve leaves an empty backing file; nvi 1.81.6 recovers the text like govi); also covered by [KEEP (format)], and reproduced only 1/1
- [D159](#D159) -- noremap: a map typed in the same burst does not fire in nvi -- keep govi for this sub-case (stale pointer in nvi's key.c). The rest of the entry, recursive `remap`, was decided 2026-12-10: follow nvi (fixed b6fcc29)
- [D175](#D175) -- A batch script line that is only an address stops nvi's script -- keep govi (nvi aborts with SIGABRT); ideally apply the last p / l / # format to the bare address

### Appendix: excluded entries

Every D001-D257 is in exactly one of the lists of this section: the ranked list, the
nvi-bug group, or this appendix. D258-D621 are in "Added after the ranking". Entries whose tag has a parenthesis are in the ranked list (or the nvi-bug
group), with the protected part named on their line.

#### Fixed (16)

- [D004](#D004) -- fixed
- [D028](#D028) -- fixed -- leftover (nvi keeps "Usage: ZZ" on screen while the next key waits) is covered by D208
- [D065](#D065) -- fixed; H / L decided 2026-12-09: follow nvi; the `d99j` message leftover is covered by D191
- [D075](#D075) -- fixed -- leftovers are covered by D192 (period, fixed), D249, D250
- [D093](#D093) -- fixed -- the period leftover is covered by D192 (fixed)
- [D103](#D103) -- fixed -- its Notes (not its Fixed bullet) mention an uninvestigated status-row difference for interactive `:!!` after a filter; not ranked
- [D107](#D107) -- fixed
- [D108](#D108) -- fixed
- [D109](#D109) -- fixed
- [D110](#D110) -- fixed, and [KEEP (forced write)] -- a forced write still replaces a read-only file and the atomic save stays, as the user decided
- [D111](#D111) -- fixed
- [D121](#D121) -- fixed -- leftovers are covered by D255, D256
- [D127](#D127) -- fixed -- the ex-overlay display leftover is covered by D071
- [D234](#D234) -- fixed
- [D243](#D243) -- fixed, and [KEEP] -- byte preservation, decided by the user
- [D257](#D257) -- fixed

#### Decided (14)

- [D056](#D056) -- [KEEP] (2026-12-09) -- erased characters stay drawn in nvi
- [FIXED] [D060](#D060) -- decided 2026-12-10: follow nvi; implemented -- nroff macros, paragraphs / sections options
- [FIXED] [D073](#D073) -- decided 2026-12-09: implement :z (low importance); implemented c3044ab
- [FIXED] [D081](#D081) -- ex ^D scroll (re-checked 2026-12-09: matches nvi)
- [D105](#D105) -- [KEEP] (2026-12-09) -- ^W on the colon line leaves text drawn in nvi
- [FIXED] [D119](#D119) -- decided 2026-12-10: follow nvi; implemented -- :display b format
- [FIXED] [D120](#D120) -- decided 2026-12-10: follow nvi; matched already -- :display c / s
- [FIXED] [D143](#D143) -- decided 2026-12-09: implement leftright / sidescroll (low importance); implemented 7972816
- [D200](#D200) -- [KEEP] (2026-12-09) -- "Movement past the end-of-file"; today's fixes changed j k + - $ _ only, not the G / dd / >> cases of this entry
- [FIXED] [D226](#D226) -- decided 2026-12-29: follow nvi -- blank cell before "$" under list
- [D236](#D236) -- [KEEP] (2026-12-09) -- ^C during a filter
- [FIXED] [D240](#D240) -- [FIXED] -- comment option; done at the user's request, 2026-12-28
- [FIXED] [KEEP (one-letter directories)] [D241](#D241) -- [FIXED] -- path option; done at the user's request, 2026-12-27
- [D244](#D244) -- [KEEP] -- recovery file names, no mail file

#### Not reproduced (1)

- [CLOSED] [D087](#D087) -- NOT REPRODUCED -- :> in batch mode, 8 blanks vs a tab

<a id="accepted"></a>

## Decided differences (read before fixing)

Earlier work decided to keep some of these differences, or not to implement some nvi
features. A fix that "matches nvi" must not undo them. Each affected entry has a tag in
its heading and a **Decided** bullet giving the scope, who decided, and the source.
The sources are the old catalogs (now `historical/`), `qa/VIMISMS.md`,
`qa/CORNERS.md` (Part C), `qa/CEDIT.md`, `qa/REPORT.md`, `docs/parity.md`, `NOTES.md`,
`README.md`, commit messages, and code comments; they were searched on 2026-12-07.

Tags:

- `[KEEP]` -- keep govi's behavior; do not change it to nvi's. The question is settled:
  do not raise it again.
- `[KEEP - ASK FIRST]` -- an earlier decision exists but is weak (no reason recorded),
  disputed by today's review, or only a general principle. Keep govi's behavior unless
  the user decides otherwise.
- `[OUT OF SCOPE]` -- the nvi feature was declared out of scope; do not implement it
  without asking. Message text for it may still be matched.
- `[DISCUSS FIRST]` -- deliberately deferred with "do NOT fix without discussion". No
  entry has this tag any more.
- `[FIXED]` and `[CLOSED]` -- settled: govi matches nvi, or there was no difference. With
  `[KEEP]` beside it, a part was fixed and the rest is kept.
- A tag with a parenthesis applies only to that sub-case; the rest of the entry is an
  ordinary divergence.

The user's decisions are the rows marked "user" in the table, and the "**Decided
(user, date):**" bullets in the entries. The others were made by earlier sessions with no
recorded user sign-off; they stand until the user says otherwise.

The table does not list every kept entry, the later ones least of all. The heading of an
entry decides: `[KEEP]` there protects it whether or not it has a row here.

| Entry | Tag | Applies to | Decided by |
|---|---|---|---|
| [D223](#D223) | KEEP | arrow keys | user |
| [D110](#D110) | KEEP | a forced write replaces a read-only file; keep the atomic save | user (2026-12-07) |
| [D243](#D243) | KEEP | only bytes the user edits may change | user (2026-12-07) |
| [D043](#D043) | KEEP | counted R: erased text is not kept (nvi bug) | user (2026-12-07) |
| [D222](#D222) | KEEP | ^S is inserted (tty flow control in nvi); ^Q is literal-next as in nvi since 2026-12-08 ([D366](#D366)) | user (2026-12-07, 2026-12-08) |
| [D233](#D233) | KEEP | cursor after a `y` in `:s///c` (nvi bug) | user (2026-12-07) |
| [D051](#D051) | KEEP | ^X takes up to 6 digits by default (`unicode`); nvi's 2-digit byte entry with `nounicode` | user (2026-12-08) |
| [D155](#D155) | KEEP | the cedit window's status line names the window, not nvi's temporary file | user (2026-12-08) |
| [D144](#D144) | KEEP | `<CR>` after a partial incremental match runs the whole search ("Pattern not found") | user (2026-12-08) |
| [D193](#D193) | KEEP | file-entry message "a.txt: 5 lines, 55 characters", also after `vi -r name` ([D351](#D351)) | user (2026-12-08) |
| [D194](#D194) | KEEP | "No write since last change" wording | user (2026-12-08) |
| [D205](#D205) | KEEP | echo of the expanded ! command | user (2026-12-08) |
| [D208](#D208) | KEEP | repaint while a command is pending | user (2026-12-08) |
| [D291](#D291) | KEEP | cursor stays after ^C on the : / line | user (2026-12-08) |
| [D299](#D299) | KEEP | `:s` count 0 substitutes nothing | user (2026-12-08) |
| [D308](#D308) | KEEP | `:e` of an unreadable file is refused | user (2026-12-08) |
| [D309](#D309) | FIXED | superseded by [D522](#D522): a write goes into the file itself, after a safety copy | user (2026-12-10) |
| [D310](#D310) | KEEP | starting on an unreadable file exits | user (2026-12-08) |
| [D314](#D314) | KEEP | `:cs find` with no match (nvi hangs) | user (2026-12-08) |
| [D322](#D322) | KEEP | no lock message on `:r` / `:w!` of the current file (nvi bug) | user (2026-12-08) |
| [D051](#D051) | KEEP | multi-digit ^X | earlier session |
| [D141](#D141) | KEEP | filec default | earlier session |
| [D017](#D017) | KEEP | counted p | earlier session |
| [D084](#D084) | KEEP | :*a | earlier session |
| [D058](#D058) | KEEP | column-0 underflow (nvi crashes, D378) | user (2026-12-08) |
| [D035](#D035) | (superseded) | z^ count: the user decided on 2026-12-08 to follow nvi | earlier session |
| [D201](#D201) | KEEP | typeahead | earlier session |
| [D244](#D244) | KEEP | whole entry | earlier session |
| [D132](#D132) | KEEP | format | earlier session |
| [D200](#D200) | KEEP (2026-12-09) | whole entry | earlier session |
| [D203](#D203) | (withdrawn) | bell vs message: the user decided on 2026-12-08 to follow nvi | earlier session |
| [D065](#D065) | follow nvi (2026-12-09) | H/L | earlier session |
| [D236](#D236) | KEEP (2026-12-09) | whole entry | earlier session |
| [D056](#D056) | KEEP (2026-12-09) | whole entry | earlier session |
| [D105](#D105) | KEEP (2026-12-09) | whole entry | earlier session |
| [D135](#D135) | OUT OF SCOPE | :open :perl :perldo :tcl :script | unclear |
| [D128](#D128) | KEEP | `set nosecure` is accepted while `secure` is off (nvi refuses it, and stops in its own :mkexrc file) | user (2026-12-29) |
| [D139](#D139) | OUT OF SCOPE | what lisp, sourceany, modeline and msgcat do ([D398](#D398) and [D561](#D561) copy the messages of lisp and modeline) | unclear |
| [D247](#D247) | OUT OF SCOPE | -l lisp | unclear |
| [D137](#D137) | OUT OF SCOPE | w300/w1200/w9600 do nothing (accepted since [D561](#D561)) | user (slow dialup lines are gone) |
| [D240](#D240) | FIXED | was out of scope | user, 2026-12-28 |
| [D241](#D241) | FIXED | was out of scope | user, 2026-12-27 |
| [D060](#D060) | follow nvi | whole entry | user (2026-12-10) |
| [D143](#D143) | implement (2026-12-09) | whole entry | earlier session |
| [D159](#D159) | follow nvi (remap); KEEP (noremap burst) | remap, loop limit; the noremap burst case | user (2026-12-10) |
| [D081](#D081) | DISCUSS FIRST (now FIXED, 2026-12-09) | whole entry | earlier session |
| [D073](#D073) | implement (2026-12-09) | whole entry | earlier session |
| [D119](#D119) | follow nvi | whole entry | user (2026-12-10) |
| [D120](#D120) | follow nvi | whole entry | user (2026-12-10) |
| [D125](#D125) | follow nvi | :display t | user (2026-12-10) |
| [D077](#D077) | KEEP | /RE/ address starts at the next line (nvi bug) | user (2026-12-10) |
| [D253](#D253) | KEEP | `2C` across lines (nvi bug) | user (2026-12-10) |
| [D497](#D497) | KEEP | empty tags file: no EINVAL line (nvi bug) | user (2026-12-10) |
| [D503](#D503) | KEEP | `U` after a filter restores the line (as D010) | user (2026-12-10) |
| [D504](#D504) | KEEP | `U` reports only the line it changed (nvi bug) | user (2026-12-10) |
| [D506](#D506) | KEEP | `:set columns=` wider than the terminal | user (2026-12-10) |
| [D514](#D514) | KEEP | `^V^@` on the colon line (nvi bug) | user (2026-12-29) |
| [D518](#D518) | KEEP | `{ }` with `paragraphs` and `sections` empty (nvi bug) | user (2026-12-29) |
| [D525](#D525) | KEEP | `:w ./f` writes the current file `f` | user (2026-12-29) |
| [D529](#D529) | KEEP | `:set window=0` is stored as 1 (nvi keeps 0 and crashes in vi) | user (2026-12-29) |
| [D535](#D535) | KEEP | no bell, or "pending commands discarded", for a failed command with a `\|` in its own pattern or text (nvi bug) | user (2026-12-29) |
| [D545](#D545) | KEEP | vi mode with standard input or output redirected uses the terminal (`xargs vi`); nvi refuses | user (2026-12-29) |
| [D551](#D551) | KEEP | `:map` lists only the user's maps; nvi's maps of the cursor and editing keys are not maps in govi | user (2026-12-29) |
| [D563](#D563) | KEEP | with `notimeout`, an `<Esc>` that ends a map or `@` buffer takes effect at once | user (2026-12-29) |
| [D547](#D547) | KEEP | `d)` `y)` `c)` `>)` to the end of the file include the last line (nvi bug) | user (2026-12-29) |
| [D533](#D533) | KEEP | `R` across the `wraplen` margin (nvi bug) | user (2026-12-29) |
| [D536](#D536) | KEEP | counted `R` past the end of the line (nvi bug) | user (2026-12-29) |
| [D539](#D539) | KEEP | `^S` in command mode says "^S isn't a vi command" | user (2026-12-29) |
| [D541](#D541) | KEEP | a line number past 32 bits: "Illegal address: only N lines in the file" | user (2026-12-29) |
| [D555](#D555) | KEEP | in ex, a buffer emptied by `%d` is treated like a file that was always empty (message, `c`, `u`) | user (2026-12-29) |
| [D560](#D560) | KEEP | `:set noprompt` typed in ex drops the `:` at once | user (2026-12-29) |
| [D520](#D520) | KEEP | `:tagprev` after a jump to another file goes to the match's own file; nvi goes to the file that was left | user (2026-12-29) |
| [D521](#D521) | KEEP | the first colon command after ex's `vi` shows its output; nvi wipes it at once | user (2026-12-29) |
| [D610](#D610) | KEEP | a name below a regular file (`f/x`) opens with a warning that `f` is not a directory; a write to it says the same | user (2026-12-29) |
| [D612](#D612) | KEEP | `:1,3p\|!cmd` from vi: the printed lines are shown above the output of the command; nvi loses them | user (2026-12-29) |
| [D619](#D619) | KEEP | `:w\|!cmd` from vi: the write message is shown, above the output of the command; nvi loses it | user (2026-12-29) |
| [D620](#D620) | KEEP | a filter whose command is killed by a signal leaves the lines in place; nvi replaces them with what it wrote | user (2026-12-29) |

Not in any entry: visual mode `v`/`V` exists in govi (nvi has none; accepted, out of
the comparison), and govi-only flags and options (`-n`, `-N`, `-g`/`-G`, `-h`; the 13 options listed
in `docs/parity.md`, section 3) are documented extensions. `"0`/`"-` and
`\|`, also on the old accepted list, no longer differ.

Earlier decisions that do **not** protect an entry: [D186](#D186) (an old decision
supports removing `/pat/e`) and [D229](#D229) (a stale "deliberate divergence" comment).

<a id="nvi-bugs"></a>

## Divergences that look like nvi bugs

A review of all 211 entries (three reviewers, nb1-nb3) looked for cases where nvi,
not govi, is wrong. The evidence used: nvi contradicting its own documentation (vi.ref,
vi.man, exref) or a comment in its own source, a plain source defect (off-by-one, an
unsigned column wrapping below 0, a flag tested against the wrong field, a stale pointer),
nvi being inconsistent between two paths meant to be equivalent, or POSIX ex/vi stating
the opposite. "Historic vi did it" with a documented reason is not counted as a bug. Where
the reviewers checked the old nvi 1.81.6, the behavior was the same (long-standing), except
for D132. Each entry has an `nvi-bug review` line with the evidence (file:line) and a
proposed course.

Most of these concern only one sub-case of the entry; the rest of the entry still stands
as a govi divergence to fix. "Keep govi" means govi's current behavior for that sub-case
is the right one and the divergence should be accepted, not fixed. Where the last column
says "decide", the entry has the decision by now, except for D083 and D157.

| Entry | nvi defect (sub-case) | Verdict, confidence | Course for govi |
|---|---|---|---|
| [D175](#D175) | batch: a bare-address line after `p` makes nvi abort (SIGABRT, exit 134) | likely, high | keep govi |
| [D043](#D043) | counted R keeps text typed and then erased (`3Rxy<BS><Esc>` gives `xxxypha`, unlike `3Rx<Esc>`) | confirmed, user decided 2026-12-07 | keep govi |
| [D225](#D225) | R mode with an abbreviation shorter than its word: nvi drops characters from the end of the line | likely (fix agent, from the source: txt_abbrev does not move the overwrite characters) | keep govi |
| [D167](#D167) | `.` after an abbreviation word edited while typing or ended with ^V^J, and ^C right after an abbreviation | likely (fix agent) | keep govi |
| [D189](#D189) | `^A` under nomagic never matches: v_searchw's `[[:<:]]` / `[[:>:]]` go through re_conv, which escapes their `[` (`:set nomagic` `5G^A` on d.txt: nvi "Pattern not found", govi finds it) | likely (fix agent, from the source) | keep govi |
| [D285](#D285) | `^W` / `^U` after `^T` under autoindent erase text from before the insert (`A^Tx^W^W` on `foo` leaves `f`) | likely (fix agent) | keep govi |
| [D248](#D248) | `:g/x/1`: nvi reads the number past the end of its copy of the body ("The  command is unknown"; a bus error in batch); its own `:g/x/ 1` prints line 1 per match, as govi does | likely (fix agent, from the source) | keep govi |
| [D022](#D022) | after `r^V<CR>`, `.` splits the line instead of entering ^M again | likely (fix agent) | keep govi |
| [D281](#D281) | `r<Esc>.` with no earlier r character writes a NUL into the line (vip->rlast is 0) | likely (fix agent, from the source) | keep govi (bell) |
| [D253](#D253) | `2C` / `c2$` spanning lines: the text goes in one column early ("abcX "), a repaint clamp in vs_line.c meant for edits from another screen | likely (fix agent, from the source) | keep govi |
| [D233](#D233) | `:s///c`: after a `y` the cursor column omits the search offset (on "four score" `y`,`y` ends on the unchanged "s") | likely (fix agent, from the source), user decided 2026-12-07 | keep govi |
| [D003](#D003) | `dw`/`yw`/`cw` on an empty line: the register gets the whole next line, and the last line is lost when the empty line is next-to-last | likely, high | decide: copy only the intended effect (remove the line break). govi has the same last-line loss on `cw` (`["abc","","def"]` `"jcwZ"`), a govi bug to fix |
| [D010](#D010) | `U` after `cc`/`S` empties the line instead of restoring it | likely, high | keep govi for `ccU`/`SU` |
| [D017](#D017) | counted `p` with a characterwise buffer interleaves the copies (stale column) | likely, high | keep govi's `p`; fix govi's `P` to match nvi |
| [D027](#D027) | `&` after `:s//repl/` (empty pattern) uses an older pattern or fails | likely, medium-high | keep govi for this sub-case |
| [D040](#D040) | `^^` in a new `:E` screen re-edits the screen's own file | likely, medium | decide ("No alternate file", or alternate = the original file); do not copy |
| [D051](#D051) | `R` + `^X` hex entry shortens the line by 2 characters | likely, high | keep govi for the `R` sub-case |
| [D057](#D057) | `db`/`dB` from column 0: start column wraps below 0, deleting the whole last line or yanking the whole next line | likely, high | keep govi |
| [D058](#D058) | `d(` at start of file deletes a character; `jd(` loses the last line; `d<count>)` to EOF keeps the last sentence | likely, high/medium | decide; do not copy the data loss |
| [D061](#D061) | bare `}` at EOF goes to column 0 (wrong length variable); `wd}` leaves a tail | likely, high | keep govi for bare `}`; match nvi for `Gd}`/`G$d}` |
| [D063](#D063) | `;`/`,` after a failed `t`/`T` repeat an `f`/`F` search | likely, medium-high | keep govi |
| [D064](#D064) | `dT`/`cT`/`yT` with an adjacent target build a reversed range and delete the target | likely, high | keep govi |
| [D072](#D072) | `:p` with `list` set omits the trailing `$` | likely, medium-high | keep govi's `$`; still adopt nvi's `^I` escaping |
| [D077](#D077) | a `/RE/` address starts at the cursor column, not the next line | likely, medium-high | keep govi |
| [D080](#D080) | `:2d 9`, `:2>9`, `:2ya 9` fail with "unable to retrieve line" instead of clamping | likely, high | decide: clamp, as nvi's comment and POSIX say |
| [D084](#D084) | `:*a` runs the buffer on line 0 (missing table flag) | likely, high | keep govi for `:*` |
| [D088](#D088) | `2p #` / `2p l` print the line twice | likely, high | keep govi |
| [D094](#D094) | `:g/e/t.` walks off the end ("Illegal address") | likely, high | fix govi to duplicate each matching line (its current result is also wrong) |
| [D095](#D095) | `:g/a/a\|X` errors (same range-shift defect as D094) | likely, high | fix govi to append after every match without error |
| [D132](#D132) | oracle's `:preserve` leaves an empty backing file, so `:recover` is empty (1.81.6 is fine) | likely, medium | keep govi |
| [D159](#D159) | with `noremap`, whether a map fires depends on burst vs slow typing (stale pointer) | likely, high | keep govi's single-level map; recursive `remap` is still a govi gap |
| [D167](#D167) | `3Ateh<Esc>` skips the abbreviation (`Ateh<Esc>` expands) | likely, medium | decide; do not copy |
| [D157](#D157) | with `tildeop`, `~j`/`~k` start mid-line on the first line; `~b` cursor ignores the yank rule | likely, high / possibly, medium | keep govi for `~j`/`~k`; decide the `~b` cursor |
| [D186](#D186) | a failing `/a/;/zzz` chain still moves the cursor (its own comment says it must not) | likely, high | keep govi |
| [D201](#D201) | no "Search wrapped" when a search starts on the last character of the file | likely, high | keep govi |
| [D025](#D025) | `J` on `["","cd"]` leaves the cursor at col 1 (doc says col 0) | possibly, low-medium | keep govi for this sub-case |
| [D030](#D030) | count overflow check misses some wraps | possibly, medium | decide one policy; do not copy the wrap |
| [D083](#D083) | `:pu` cursor on the first put line (POSIX: last) | possibly, medium | decide (govi matches POSIX) |
| [D090](#D090) | `:s` `\u\L` / `\L\u` share one case state | possibly, medium/low | [FIXED] split rule (mode after one-shot: govi; one-shot after mode: nvi) |
| [D129](#D129) | cursor after multi-line `:r !cmd` on the last line (POSIX: first) | possibly, low-medium | decide (govi matches POSIX) |
| [D144](#D144) | `searchincr`: `<CR>` accepts a partial match, doc says it beeps | possibly, low | keep govi (user, 2026-12-08) |
| [D178](#D178) | keys typed in the same burst as `Q` are discarded | possibly, low | keep govi |
| [D190](#D190) | an invalid regex replaces the last good pattern | possibly, low | decide; govi's behavior is more useful |

Reviewed and judged **not** nvi bugs although they looked odd: [D026](#D026)
(documented number parsing), [D085](#D085) and [D086](#D086) (deliberate, with source
comments), [D187](#D187) (`/ ? n N` take no count; the rest of the burst runs as
commands). The reviewers' full notes, including the entries judged historic or correct,
are in `.../scratchpad/findings/nvibug-nb{1,2,3}.md`.

## 1. Normal-mode editing commands

<a id="D001"></a>

### D001 -- d/c/y w across a line end when the next line is indented [FIXED]
- Kind: behavioral
- Operation(s): `d` `c` `y` with `w` `W` (and `.` repeats of them)
- Fixture: `["a b", "  c d", "e f"]` (normedit); `["abc def", "  ghi jkl"]` (motion)
- Keys: `"wdw"` ; `"d2w"` ; `"wcwX\x1b"` ; `"wywP"` ; motion fixture: `"wdw"`
- nvi: `"wdw"` -> line 0 `"a"`, cursor (0,1). `"d2w"` -> line 0 `""` kept, line 1 `"  c d"`. `"wcwX"` -> `"a X"`. `"wywP"` -> `"a bb"`. Motion fixture: deletes only `"def"`, line 2 untouched, cursor (0,3).
- govi: `"wdw"` -> `"a c d"` (newline and indent eaten, cursor (0,2)). `"d2w"` -> `"c d"`. `"wcwX"` -> `"a X d"`. `"wywP"` -> `"a b"` plus a line break (the yank included the newline). Motion fixture: `"abc ghi jkl"`, cursor (0,4).
- Sub-cases: across an empty line, fixture `["abc def", "", "x"]` `"wd2w"` (also `"d3w"`): nvi leaves `"abc"` only; govi leaves a second line `"x"`. `"wc2wZ\x1b"` on the same fixture and `"wc2eZ\x1b"` on `["abc def","ghi","jkl"]`: nvi `"abcZ"` cursor (0,3); govi `"abc Z"` cursor (0,4). Also seen via `"dw."`, `"2dw."`, `"dw3.."`, `"2d2w"`, `"d10w"`, `"$bdw"`, `"$dw"`, `"$ywP"`, `"d3W"` on f1.
- Reproduced: 3/3
- Notes: with an unindented next line both editors agree. In nvi, an exclusive motion that ends at or before the first nonblank of a later line is backed up to the end of the previous line (v_wordw clips the operator to the starting line). govi applies only the "ends at col 0" case.
- Fixed (2026-12-07): every operator's w/W target runs nvi's fword (opWordForward in engine/viword.go), so the last word never leaves its line and dw / yw / d2w / >w / !w keep the line break even when the next line is indented. All repros match nvi except `wc2wZ` / `wc2eZ`, which hit an nvi bug in v_change (vs_line clamps sp->cno during the multi-line delete, so the text lands one column early and a stale blank stays; see [D253](#D253)); govi gives the intended result. The f1 `dw3..` cases were D011, fixed the same day. Test: engine/opcol0_test.go TestOpWordLineEnd.
- Found by: normedit "d/c/y w -- motion ends at first NONBLANK (not col 0) of next line"; motion "dw/cw/yw/dW (w as operator target) -- crossing a line break" and "cw / cW on whitespace" (related c2w/c2e)

<a id="D002"></a>

### D002 -- cw on a one-letter word, on the last letter of a word, or on a run of blanks [FIXED]
- Kind: behavioral
- Operation(s): `cw` `cW` `c<count>w`
- Fixture: `["a b"]` ; `["abc def"]` ; `["a   b"]` ; `["abc def ghi"]` ; `["a b c d e"]` ; motion: `["ab   cd"]`
- Keys: `"cwX\x1b"` ; `"llcwX\x1b"` ; `"lcwX\x1b"` ; `"llc2wX\x1b"` ; `"c3wX\x1b"` ; motion: `"llcwZ\x1b"` (also `"lllcWZ\x1b"`)
- nvi: `"X b"` ; `"abX def"` ; `"aX  b"` ; `"abX ghi"` ; `"X d e"` ; `"abZ  cd"` (only one blank changed)
- govi: `"X"` ; `"abX"` ; `"aXb"` ; `"abX"` ; `"X e"` ; `"abZcd"` (all blanks changed)
- Reproduced: 3/3
- Notes: govi acts like `ce` (through the next word) on a 1-char word or a last char, and changes the whole blank run.
- Fixed (2026-12-07): operator w/W targets for `c` follow nvi's fword (vi/v_word.c) through opWordForward in engine/viword.go, instead of turning cw into ce: the last word of the count stops at the end of that word, and cw on a blank changes only that blank. All repros match nvi, as do c2w, c3w, cW, c2W, line ends, trailing blanks and `.` repeats. Also fixes D001's `wcwX` case. Tests: engine/opword_test.go TestChangeWordNvi, TestChangeWordRegister.
- Found by: normedit "cw -- on one-letter word, last letter of word, or on blanks govi changes too much"; motion "cw / cW on whitespace"

<a id="D003"></a>

### D003 -- dw / cw / yw on an empty line [FIXED]
- Kind: behavioral
- Operation(s): `dw` `cw` `yw` from an empty line
- Fixture: `["", "c d", "e"]` (cursor on line 0) ; `["", "c d"]` ; `["a", "", "c d"]` ; `["a", "", "c"]` ; motion: `["abc", "", "def"]`, f1
- Keys: `"dw"` ; `"cwX\x1b"` ; `"ywp"` ; `"jdw"` ; `"jywp"` ; motion: `"jdw"`, f1 `"5jdw"` `"6jdw"` `"6jcwZZ\x1b"`
- nvi: `"dw"` removes the empty line (`["c d","e"]`; on `["", "c d"]` leaves `[""]`). `"cwX"` -> `"Xc d"` (joined with the next line). `"ywp"` yanks the line break (an extra line appears). `["a","","c"]` `"jywp"` puts a line `"c"` after. Motion fixture `"jdw"` deletes the empty line.
- govi: `"dw"` makes no change. `"cwX"` -> `"X d"` (deleted the next word `c`). `"ywp"` differs. `"jywp"` puts nothing visible. Motion fixture `"jdw"` keeps the empty line. f1 cases differ.
- Reproduced: 3/3
- Notes: nvi treats the empty line as a word: the operator covers the line break and ends at the start of the next word, so `dw` removes the empty line, `cw` joins the typed text to the next line, and `yw` yanks the break. Exception: when the next line is the last line of the file, nvi's range runs to the end of that line (`["a","","c d"]` `"jdw"` -> `["a",""]`; `"jcwX"` -> `"X"`). govi: `dw` does nothing; `cw` also deletes the next line's first word. Resolved conflict (recheck 3/3, burst and separate keys alike): motion's `["abc","","def"]` `"jcwZ"` matched because the next word is on the last line, the one case where both editors give `"Z"`. With the next line not last (`["","c d","e"]`, `["a","","c d","e"]`), `cw` diverges. `dw` diverges even when the next line is last. f1 `"6j..."` lands on the whitespace-only line `"   "`, not an empty line.
- nvi-bug review (nb1): **likely nvi bug (the register contents and the last-line case; not the removal of the empty line itself)**, confidence high. nvi bug (also in 1.81.6): the exclusive end at col 0 becomes cno (size_t)-1. cut() then yanks the whole next line (`"dwP"` doubles it), and del() deletes the whole last line when the empty line is next-to-last (`["abc","","def"] "jdw"` / `"jcwZ"` lose "def"; govi shares the cw case). Match only the intended effect: remove the line break. Recommendation: needs a decision. govi should match nvi's intended effect (dw on an empty line removes the line break, and the register holds just the line break), but it should NOT copy the whole-next-line register or the last-line deletion. Note that govi already has the last-line loss on the cw path: `["abc","","def"]` `"jcwZ<Esc>"` gives `["abc","Z"]` in govi too (`":%p"` confirms). That is the CONFLICT "jcwZ matched". It is data loss in govi and should be fixed, not kept.
- Fixed (2026-12-07): from an empty or all-blank line, dw / cw / yw (and W) run nvi's fword (opWordForward): the motion skips the line break, further empty lines and leading blanks and ends just before the next word, so dw removes the line break and cw joins the text to the next line. The nvi bugs are not copied: the register holds just the line break (not the whole next line), and when the next line is the last it is kept (`["a","","c d"]` `jdw` gives ["a","c d"]; nvi ["a",""]). govi's own `["abc","","def"]` `jcwZ` loss of "def" is fixed ("Zdef"). Test: engine/opword_test.go TestWordOpEmptyLine.
- Re-checked (research agent r3motion, 2026-12-08; catmerge, HEAD 27ed928): the whitespace-only-line cases that are not on the last line agree with this entry; the last-line sibling is [D382](#D382).
- Found by: normedit "dw/cw/yw -- on an EMPTY line"; motion "dw/cw on an empty line"

<a id="D004"></a>

### D004 -- 3C / 3S with a count past the end of the buffer [FIXED]
- Kind: behavioral
- Operation(s): `C` `S` with a count
- Fixture: `ab`
- Keys: `"w3CX\x1b"` ; `"3SX\x1b"`
- nvi: error; no change.
- govi: changes the existing lines: `3C` -> `"abc X"` with line 2 gone; `3S` -> `"X"`.
- Reproduced: 3/3
- Notes: counts on `dd` `yy` `>>` `cc` past the end match. See [D065](#D065) for counted j/k targets and [D200](#D200) for govi's extra message.
- Fixed (2026-12-07): `C` is `c$` and `S`/`Y` are `c_`/`y_` (nvi vi.c v_alias), so the [D065](#D065) rule applies: `3C`, `3S`, `3Y` past the end ring the bell and change nothing. Probes `w3CX`, `3SX`, `3YP` match. Tests: engine/vicount_test.go.
- Found by: normedit "d/y/c/>/< with j k and counts past the buffer -- nvi fails, govi clamps"

<a id="D005"></a>

### D005 -- Cursor after a linewise yank or delete (yy, yj, Y, yk, y+, dj ...) [FIXED]
- Kind: behavioral
- Operation(s): `yy` `Y` `yj` `yk` `y+` `y-` `y_` `dj` `d2j` `d+` `dG` `dL`
- Fixture: `["ab cd", "ef"]` (normedit); f1 (motion)
- Keys: `"wyyix\x1b"` ; `"wyjix\x1b"` ; f1: `"6lyy"` `"6lY"` `"6lyj"` `"j6lyk"` `"j6ly+"` `"j6ly-"` `"j6ly_"` `"j6ldj"` `"4j6ld2j"` `"4j6ld+"` `"4j6ldG"` `"4j6ldL"`
- nvi: the cursor stays where it was: `"wyyix"` -> `"ab xcd"`. f1: `"6lyy"` (0,6); `"j6lyk"` (0,13), the same screen column; `"j6ly+"` etc. keep col 13; `"j6ldj"` (1,13); `"4j6ld2j"` (4,6); `"4j6ld+"`/`dG`/`dL` (4,2).
- govi: moves to col 0 or the first nonblank: `"xab cd"`; (0,0); (0,0); (1,8); (1,0); (4,0); (4,0).
- Reproduced: 3/3
- Notes: resolved conflict (recheck 3/3, burst and steps): `yk`, `y-`, `y2k`, and `y'a` diverge the same way as `yy`/`yj` (nvi keeps the column, govi goes to column 0 or the first nonblank), also on plain ASCII lines: `["ab cd","ef gh"]` `"jwykix\x1b"` -> nvi (0,3) `"ab xcd"`, govi (0,0) `"xab cd"`. `yG`, `yH`, `y}`, and `y{` match. normedit's "yk matched" used `"jyk$"` (the `$` hides the column) and a 1-character line above (column clamps to 0). A failing `yk` on line 1 also moves govi's cursor to col 0 (nvi: bell, cursor stays).
- Fixed (2026-12-07): a linewise y or d over a motion ends on the first line of the range in the sticky column and leaves the sticky column alone (nvi VM_RCM); yy does not move the cursor; dd, and G / H / M / L targets (also d} to the end of the file and [[ from column 0), go to nonblank() (vi/v_scroll.c goto_adjust). The `yk` on line 1 sub-case already matched; the entry's `dG` / `dL` row is 3, not 4. Test: engine/opcursor_test.go TestLinewiseYankDeleteCursor.
- Found by: normedit "yy / yj -- cursor afterwards"; motion "linewise y / d cursor position"

<a id="D006"></a>

### D006 -- D and C leave the sticky column at end-of-line [FIXED]
- Kind: behavioral
- Operation(s): `D` `C`, then `j` `k` `.`
- Fixture: `ab`
- Keys: `"wDj"` ; `"wCX\x1bjix\x1b"` ; `"jwDkix\x1b"` ; `"wDj."`
- nvi: after `wD` the cursor is at (0,3), and `j` goes to (1,3). `"wCX^[j"` -> (1,4). `"jwDk"` inserts at col 3 (`"abcx def"`). `"wDj."` -> `"xyz"`.
- govi: `j`/`k` go to the end of the next line, as if the column were `$`: (1,6), `"abc dexf"`. `"wDj."` deletes only one char (`"xyz uv"`).
- Reproduced: 3/3
- Notes: `"wd$j"` matches, so only the D/C aliases set the end-of-line column in govi.
- Fixed (2026-12-07): D and C no longer set the end-of-line sticky column; their $ is the operator's motion (nvi's v_alias / v_motion drops the motion's VM_RCM flags). Test: engine/nonblank_test.go TestStickyColumnAfterDC.
- Found by: normedit "D / C -- sticky column afterwards behaves like $"

<a id="D007"></a>

### D007 -- > < ! with a backward motion or mark: cursor afterwards [FIXED]
- Kind: behavioral
- Operation(s): `>k` `<k` `>'a` `<<`
- Fixture: `["a b","c d","e"]` ; `["  a b","  c d"]` ; an indented fixture (normedit's "neText") ; `["\t\ta b"]`
- Keys: `"jw>k"` ; `"jw<k"` ; `"majj>'a"` ; `"jjjj$<k"` ; `"$<<"` on `["\t\ta b"]`
- nvi: the cursor stays on the original line, e.g. (1,10), (1,0), (2,0). `"$<<"`: col 9.
- govi: the cursor moves to the first line of the range: (0,8), (0,0), (0,8). `"$<<"`: col 10.
- Reproduced: 3/3
- Notes: forward forms (`>j`, `>}`) match.
- Fixed (2026-12-07): > and < follow ex/ex_shift.c: a cursor whose line is in the range stays on that line, its column moved by the change in indent; otherwise it goes to the first nonblank of the last line. `$<<` copies nvi's one-column-early result (vs_line clamps the column to the shorter line before the shift subtracts the removed indent); the code comment says so. Test: engine/opcursor_test.go TestShiftCursor.
- Found by: normedit "linewise > < ! with backward motion / mark -- cursor afterwards"

<a id="D008"></a>

### D008 -- dM, and redo of dd: cursor column [FIXED]
- Kind: behavioral
- Operation(s): `dM`; `dd` then `uu`
- Fixture: `["a","b","c","\tfoo","\tbar","e","f"]` ; `["a","  b","c"]`
- Keys: `"dM"` ; `"dduu"`
- nvi: the cursor lands on the first nonblank: (0,8) ; (0,2)
- govi: (0,7) (on the tab character) ; (0,0)
- Reproduced: 3/3
- Notes: plain `dd` matches.
- Fixed (2026-12-07): dM goes to the first nonblank; a linewise d places the cursor before the change is logged, so a redo restores it (dduu, djuu, dGuu). Test: engine/opcursor_test.go TestLinewiseYankDeleteCursor.
- Found by: normedit "dM and redo of dd -- cursor column after linewise delete"

<a id="D009"></a>

### D009 -- u after A (append) and after S: cursor [FIXED]
- Kind: behavioral
- Operation(s): `u` after `A`, after a multi-line `A`, and after `S`
- Fixture: `ab` ; `F` ; `G`
- Keys: `"Aabc\x1bu"` ; `"wSX\x1bu"` ; `"Aq\x1bu"` ; `"Aq r\x1bu"` ; `":set ai\rjA\rx\ry\x1bu"` ; `"jAq\rr\x1bu"`
- nvi: after undoing `A`, the cursor is at the end of the restored line: (0,6) on `ab`, (0,15) on `F`, (0,5) on `G`, (1,20) for the multi-line cases. `"wSX\x1bu"`: (0,0).
- govi: after undoing `A`, the cursor goes to col 0, or col 7 (the first character after the tab). `"wSX\x1bu"`: (0,4).
- Reproduced: 3/3
- Notes: `u` after `i`, `a`, `I`, `o`, `3o`, `3i`, `R`, and `C` matches. The buffer text always matches.
- Fixed (2026-12-07): A and linewise c (cc, S, cj) record the undo cursor a second time just before the change, as nvi's LOG_CORRECT does: the last character for A, and column 0 (or the autoindent nonblank) for c. This is skipped for a command that comes from inside a map (MAPPED_KEYS_WAITING); @ buffers and pastes are not maps. Test: engine/undodot_test.go TestUndoCursorAfterAppendAndLinewiseChange.
- Found by: normedit "u after A/I-type insert, and after S -- cursor restore"; insmap "u after an A (append-at-EOL) insert -- cursor"

<a id="D010"></a>

### D010 -- U (undo line changes) [FIXED]
- Kind: behavioral
- Operation(s): `U`
- Fixture: `ab`
- Keys / nvi / govi:
  - `"ddU"`: nvi leaves `["xyz uvw"]`; govi re-inserts `"abc def"`.
  - `"oabc\x1bU"`: nvi keeps the opened line, now `""`; govi removes it.
  - `"JU"`: nvi restores `"abc def"`; govi leaves `"abc def xyz uvw"`.
  - `"ccX\x1bU"`: nvi line is `""`; govi has `"abc def"`.
  - `"yyjpU"`: nvi keeps the put line, cursor (2,0); govi removes it, cursor (1,0).
  - `"wxxxU"`, `"wDU"`: the text matches; cursor nvi (0,0), govi (0,4).
- Reproduced: 3/3
- Notes: plain `"xxxU"`, `"xxxjU"`, `U` twice, and `U` then `u` match.
- nvi-bug review (nb1): **likely nvi bug (the `"ccX\x1bU"` sub-case, and `S`)**, confidence high. The ccU/SU sub-case is an nvi bug: vi.ref says U restores the line "to its state before the cursor last moved to it", and `0c$X<Esc>U` does restore it. nvi's cc deletes and re-inserts the line, so U sees a new empty line. govi's restore is correct here. Other sub-cases: match nvi. Recommendation: govi keeps its current behavior for `ccU`/`SU` (it restores `"abc def"`). The other D010 sub-cases should match nvi.
- Fixed (2026-12-07): U restores only the current line's text as it was before the newest run of changes that ended on it (nvi log_setline): ddU and yyjpU keep the line count, `oabc<Esc>U` empties the opened line, JU brings back "abc def", and the cursor goes to column 0; `wxxxU` matches, cursor included. ccU / SU keep govi's restore (nvi-bug review). Not copied (nvi bug; the user may decide otherwise): after a U that left inserted or deleted lines, nvi's u replays the whole change again (ddUu deletes a second line, yyjpUu puts twice, JUu fails with "unable to delete line 2"); govi's u undoes the U. Not done: nvi's U also restores marks recorded with the line. Test: engine/undoaddr_test.go TestULineText.
- Also (hunt1, 2026-12-10): confirmed for `ccU`, `3ccU`, `SU`, `3SU`, `cjU`, `S<Esc>U`, `cc<Esc>U`. Related new entries: [D502](#D502) (`U` after an insert with `<CR>`), [D503](#D503) (`U` after a filter), [D504](#D504) (`U`'s report).
- Found by: normedit "U -- many cases"

<a id="D011"></a>

### D011 -- . does not remember a new count for later dots [FIXED]
- Kind: behavioral
- Operation(s): `.` with a count
- Fixture: `["a1 b2 c3 d4 e5 f6 g7 h8 i9 j0 k1 l2 m3 n4 o5 p6"]` ; `["1".."9"]`, one number per line
- Keys: `"x3.."` ; `"dw3.."` ; `"2dd3.."`
- nvi: `"3 d4 ..."` ; `"h8 i9 ..."` ; leaves `"9"` (the second dot repeats with the count 3)
- govi: `" c3 d4 ..."` ; `"f6 g7 ..."` ; leaves `"8"` (the second dot repeats with count 1)
- Reproduced: 3/3
- Notes: explicit counts on every dot (`"3dw.."`, `"2dw3.2."`) match.
- Fixed (2026-12-07): a count on `.` replaces the dot command's count and is kept for later dots (dotWithCount in engine/vi.go rewrites the recorded keys and stores them; nvi vi/vi.c v_cmd `dp->count = vp->count`). The counted-insert dots `3ix<Esc>2..` and `ix<Esc>3..` now match too. Test: TestDotNewCountIsKept (engine/dotrepeat_test.go).
- Found by: normedit ". -- a new count is not remembered for later dots"

<a id="D012"></a>

### D012 -- . with a count multiplies the original motion count instead of replacing it [FIXED]
- Kind: behavioral
- Operation(s): `.` after `d2j`, `d2w`, `c2w`, `>2j`, etc.
- Fixture: `numbered 100`; `["alpha beta gamma delta", "three four five six", ...]`
- Keys: `"d2j3."` ; `"2d2j3."` ; `"2d2j3.4."` ; `"d2w1."` ; `"d3l2."` ; `"c2wX\x1b."` ; `"2c2wX\x1b."` ; `">2j2."` ; `"2>2j3."`
- nvi: the count given to `.` replaces the original counts. `"d2j3."` deletes 3 lines, then 4 (top line `"line 8"`). `"d2w1."` leaves `"delta"`. `"c2wX<Esc>."` -> `"X delta"`. `">2j2."` shifts only the first lines.
- govi: the counts multiply. `"d2j3."` leaves top `"line 11"`. `"d2w1."` leaves `""`. `"c2wX<Esc>."` -> `"X"`; even with no count on the `.` it over-deletes. `">2j2."` shifts two extra lines.
- Reproduced: 3/3
- Notes: `"2dd3."`, `"d2j."`, and `"2d2j."` match.
- Fixed (2026-12-07): a count on `.` sets the motion count to 1 (nvi `DOTMOTION->count = 1`), so `d2j3.` is `3dj`. `D` repeats as `d$` (nvi v_alias), so `D3.` is `3d$`. `c2wX<Esc>.` without a count already matched. Test: TestDotCountReplacesMotionCount.
- Found by: normmisc ". (repeat) with a count after a command that already had a motion count"

<a id="D013"></a>

### D013 -- . after a yank, or after U [FIXED]
- Kind: behavioral
- Operation(s): `.` following `yy`, `yw`, or `U`
- Fixture: `ab`
- Keys: `"xyy."` ; `"xxU."` ; `"xU."` ; `"ddyy."` ; `"dwyw."`
- nvi: `"xyy."` -> `"bc def"` ; `"xxU."` -> `"bc def"` (normedit: "dot repeats the previous change")
- govi: `"xyy."` -> `"c def"` ; `"xxU."` -> `"abc def"`
- Reproduced: 3/3
- Notes: normedit gave outputs only for the first two keys. All five differed.
- Fixed (2026-12-07): `y`/`Y` set dot (V_DOT) without changing the undo direction, and `U` no longer makes `.` repeat an undo, so `xxU.` repeats `x`. The outputs in this entry are right and its "Found by" title is inverted. Test: TestDotYankAndLineUndo.
- Found by: normedit ". after yank / after U -- govi treats them as repeatable"

<a id="D014"></a>

### D014 -- . after !! or !motion [FIXED]
- Kind: behavioral
- Operation(s): `.` after `!`
- Fixture: `["a b","c d"]`
- Keys: `"!!tr a-z A-Z\rj."` ; `"!jsort -r\rjj."`
- nvi: line 1 is also uppercased (`"C D"`).
- govi: line 1 is unchanged (`"c d"`).
- Reproduced: 3/3
- Fixed (2026-12-07): the vi `!` operator sets dot when its filter runs, and `.` re-runs the last bang command over the new lines without prompting or echoing it (nvi v_filter VC_ISDOT). Test: TestDotRepeatsFilter. `!!<Esc>` sets dot in nvi (from the source; not seen to differ in a simple case).
- Fixed (2026-12-29, user: follow nvi), the rest of it: `!n` and `!N` run the last bang command over the lines to the next match without a prompt ("Historical vi ran the last bang command if N or n was used", vi/v_ex.c v_filter); with none yet, "No previous command to replace "!"". A command run this way or by `.` that exits nonzero no longer throws away the rest of a map. When the search wraps, govi says "Search wrapped; 6 lines added; ..." where nvi has lost the words and says "; 6 lines added; ..." (nvi bug). Tests: engine/dotrepeat_test.go TestFilterSearchRepeat; conformance `filter-n`, `filter-N`, `filter-n-dot`, `filter-n-status-map`, `filter-dot-status-map`.
- Found by: normedit ". after !! (and !motion)"

<a id="D015"></a>

### D015 -- Numbered registers: what gets stored in "1 [FIXED]
- Kind: behavioral
- Operation(s): `"1` filling on deletes; `cc`; `S`
- Fixture: `["abc. def","x"]` ; `["abc def","x","dd"]` ; `["a(b)c"]` ; `["abc abc"]` ; `["abc def","x"]`
- Keys: `"d)\"1p"` ; `"d/de\r\"1p"` ; `"ld%\"1p"` ; `"/c\rdn\"1p"` ; ``"wmb0d`b\"1p"`` ; `"\"add\"1p"` ; `"ccX\x1b\"1p"` ; `"SX\x1b\"1p"`
- nvi: small deletes within a line using `(` `)` `%` `` ` `` `/` `?` `n` `N` `{` `}`, and deletes into a named register, also go to `"1`. `cc` and `S` do not fill `"1` ("Buffer 1 is empty").
- govi: those deletes leave `"1` empty ("Buffer 1 is empty"). `cc` and `S` do fill `"1`.
- Reproduced: 3/3
- Notes: `dd`, `dw`, and `x` match, as do ring shifting and `"1p..` stepping.
- Fixed (2026-12-07): "1 is filled as nvi's cut() fills it: only by vi `d`, when the cut is linewise, crosses a line, or uses % `` ` `` / ? ( ) n N { } (VM_CUTREQ), also with a named buffer. c / cc / S / C / s / x / X and ex :d leave it alone; `"1yy` writes "1. Test: engine/registers_test.go TestNumberedBufferFill. (`d)` from column 0 still differs in its span; see [D058](#D058).)
- Found by: normedit "numbered registers -- what gets stored"

<a id="D016"></a>

### D016 -- "A append of two characterwise yanks or deletes [FIXED]
- Kind: behavioral
- Operation(s): `"a` then `"A` with characterwise motions
- Fixture: `["abc def","x"]` ; normedit's indented fixture
- Keys: `"\"aywj\"Ayw\"ap"` ; `"\"adw\"Adw$\"ap"`
- nvi: the appended text becomes a new line, so the put gives two lines.
- govi: the text is concatenated into one characterwise run (`"xabc x"`).
- Reproduced: 3/3
- Fixed (2026-12-07): an A-Z append always adds the new text as new lines (common/cut.c cut_line), linewise if either part is. Test: engine/registers_test.go TestAppendCharwise.
- Found by: normedit "\"a then \"A append of two characterwise yanks/deletes"

<a id="D017"></a>

### D017 -- p / P with a count and a characterwise buffer [KEEP (counted p)] [FIXED (counted P)]
- Kind: behavioral
- Operation(s): `[count]p` `[count]P`
- Fixture: `["abc def"]`; normmisc: `["alpha beta ...", ...]`
- Keys: `"yw3P"` ; `"yw3p"` ; `"y/e\r2p"`
- nvi: `"yw3P"` -> `"abc abc abc abc def"`. `"yw3p"` -> `"aaabc abc bc bc def"`. `"y/e\r2p"` -> `"aaabc dbc dbc def"`. normmisc fixture `"yw3p"` -> `"aaalpha alpha lpha lpha beta..."`.
- govi: `"yw3P"` -> `"abcabcabc   abc def"` (the copies are concatenated without their trailing blank, and the blanks are gathered afterwards). `"yw3p"` -> `"aabc abc abc bc def"`. `"y/e\r2p"` -> `"aabc dabc dbc def"`. normmisc fixture -> `"aalpha alpha alpha lpha beta..."`.
- Reproduced: 3/3
- Notes: Possible nvi bug (the `p` cases). govi's `p` output is the textbook vi result. The `P` result is wrong in govi either way. Single-character buffers (`x3p`, `xl3P`) match.
- nvi-bug review (nb1): **likely nvi bug (the `p` cases only; nvi's `P` is right)**, confidence high. The `p` half is an nvi bug (also in 1.81.6). put() uses the stale sp->cno for the return column (put.c:152), so the copies interleave (`yw3p` -> "aaabc abc bc bc def"), and `3P` gives clean copies. Keep govi's `p`; govi's `3P` is wrong and should match nvi. Recommendation: govi keeps its current `p` result (`"aabc abc abc bc def"`) and fixes its `P` to match nvi.
- **Accepted (do not fix)**, carried over from the Known/accepted list of the old GOTERM_DIVERGENCES.md (now `historical/`): govi's clean counted characterwise `p` was already accepted there as correct (nvi garbles it); the nvi-bug review above agrees. govi's `3P` was not covered by that decision.
- **Decided -- keep govi's behavior:** govi's clean counted characterwise `p`. govi's `3P` was not covered. Decided by: earlier session. Source: historical/GOTERM_DIVERGENCES.md Known/accepted ("nvi appears buggy here; govi is correct -- do NOT match nvi").
- Fixed (2026-12-07), counted P only: every copy of a characterwise P goes in at the original cursor (vi/v_put.c v_Put, common/put.c), so `yw3P` gives "abc abc abc abc def". Counted p is unchanged, as decided. Test: engine/joincaseput_test.go TestCountedPutCharwise (checks P and p).
- Fixed (2026-12-29, user: clean copies): counted p of text that crosses a line. From `["abc","def"]`, `ly/e<CR>1G02p` gives "abc / dbc / dbc / def"; the second copy had gone in one character too far ("abc / dbbc / dc / def"). nvi garbles it too, in its own way ("abbc / dc / dbc / def"), as it does within a line. Do not ask about it again. Test: TestCountedPutCharwise.
- Found by: normedit "p / P with a count, characterwise buffer"; normmisc cosmetic list ("yw3p")

<a id="D018"></a>

### D018 -- p / P with a count and a linewise buffer: cursor [FIXED]
- Kind: behavioral
- Operation(s): `[count]P`
- Fixture: `["a","b"]`
- Keys: `"yy3P"` ; `"yy2P"` ; `"jyy2P"`
- nvi: the cursor is on the first inserted line: (0,0) ; (0,0) ; (1,0)
- govi: the cursor is on the last inserted line: (2,0) ; (1,0) ; (2,0)
- Reproduced: 3/3
- Notes: `"yy3p"` matches. See [D083](#D083) for the same pattern in ex `:pu`.
- Note (2026-12-07): the text differs too, not only the cursor: a counted linewise P of a multi-line buffer groups the lines instead of repeating the buffer (`["ab cd","ef gh"]` `lyjj0l3P`: nvi three "ab cd / ef gh" pairs, govi four "ab cd" lines then four "ef gh").
- Fixed (2026-12-07): each copy of a counted linewise P goes above the first line of the previous copy (vi/v_put.c), so the buffer repeats whole and the cursor ends on the first line put; counted p is unchanged. A put into an empty file now makes the buffer the file, with the cursor at (1,0) (common/put.c). Test: engine/registers_test.go TestCountedPutLinewise.
- Found by: normedit "p / P with a count, linewise -- cursor"

<a id="D019"></a>

### D019 -- A count before the register prefix [FIXED]
- Kind: behavioral
- Operation(s): `[count]"x` + command
- Fixture: normmisc text fixture (not stated exactly)
- Keys: `"3\"a3yyp"` ; `"\"a3\"byyp"`
- nvi: `p` pastes (the default buffer holds the yank).
- govi: "The default buffer is empty".
- Reproduced: 3/3
- Fixed (2026-12-07): the vi prefix is [buffer][count][buffer] and then the command key (vi/vi.c v_cmd). After `3"a` a digit is the command ("3 isn't a vi command"; `0` gives "Usage: 0") and a second buffer is "Only one buffer may be specified"; the partial command is discarded, so `3"a3yyp` and `"a3"byyp` put the following yank, as in nvi. Test: engine/registers_test.go TestCountBeforeBuffer.
- Found by: normmisc cosmetic list ("3\"a3yyp / \"a3\"byyp (count before the register prefix)")

<a id="D020"></a>

### D020 -- A failed counted put leaves its count pending [FIXED]
- Kind: behavioral
- Operation(s): `[count]p` with an empty buffer
- Fixture: exedit fixture (fresh session, nothing yanked)
- Keys: `"3p\r"`
- nvi: the cursor moves down 1 line (line 2).
- govi: the cursor moves down 3 lines (the count of the failed `p` applies to `<CR>`).
- Reproduced: 3/3
- Notes: compare `"3r\x1bx"` in [D021](#D021).
- Fixed (2026-12-07): a put from an empty buffer uses up its count, so `3p<CR>` moves one line. Test: engine/registers_test.go TestFailedPutDropsCount.
- Found by: exedit "vi p after failing put (incidental)"

<a id="D021"></a>

### D021 -- r with a count larger than the rest of the line [FIXED]
- Kind: behavioral
- Operation(s): `[count]r`
- Fixture: `ab` ; `text6` ; `F`
- Keys: `"99rx"` ; `"w5rX"` ; `"$2rx"` ; `"l22rx"` ; `"100rx"` ; `"20rx"` ; `"17rx"` ; `"3r\x1bx"`
- nvi: the count is checked before the replacement character is read. The command fails, and the next key runs as a command: `"99rx"` on `ab` -> `"bc def"`; `"$2rx"` -> `"abc de"`; `"20rx"` on F -> `"lpha beta gamma"`. `"3r<Esc>x"` keeps no count, so `x` deletes 1 char (`"lpha beta gamma"`).
- govi: consumes the key as r's argument and changes nothing. `"3r<Esc>x"` -> `"ha beta gamma"` (the count 3 leaks into `x`).
- Reproduced: 3/3
- Notes: an exact-fit count (`"7rx"`) matches. With real typing, a typeahead flush may hide the extra key, but the failed command matches either way. The count leak after `<Esc>` does not depend on that.
- Fixed (2026-12-07): r fails before reading the character when the line is empty or the count runs past its end (vi/v_replace.c), so the next key runs as a command; `<Esc>` in place of the character of r / f / t / m ... cancels the count, buffer and operator too, so `3r<Esc>x` deletes one character. Not copied: see [D281](#D281). Test: engine/rcount_test.go TestReplaceCountPastEnd.
- Found by: normedit "r with count larger than the rest of the line"; normmisc "r with a count larger than the rest of the line"; insmap "r with a count larger than the line"

<a id="D022"></a>

### D022 -- r with ^V or a control character [FIXED]
- Kind: behavioral
- Operation(s): `r^V<c>`, `r<ctrl>`
- Fixture: `["  abc def"]` ; `F`
- Keys: `"r\x16\x01"` ; `"r\x16\r"` ; `"r\x16\x1b"` ; `"3r\x16\x01"` ; `"r\x01"` ; `"r\x7f"` ; `"r\x08"` ; `"3r\x08"` ; `"r\x15"` ; `"r\x17"` ; `"r\x04"` ; `"r\x14"` ; `"r\x18"` ; `"r\x03"`
- nvi: replaces the character with the literal control character (^A, ^M, ^[ via ^V), and does the same for a bare control character (^A, DEL, ^H, ^U, ^W, ^D, ^T, ^X). `r^C` interrupts ("Interrupted"). A dot repeat of `r^V^A` repeats ^A.
- govi: `r^V` reads `v` (`"vbc def"`); with `r^V^A`, the `^A` then runs as a command ("Search wrapped"); with `r^V<CR>`, the CR moves down. A bare control character becomes the lower-case letter (`r^U` -> `u`, ^W -> `w`, ^D -> `d`, ^T -> `t`, ^X -> `x`); ^A, ^H, and DEL leave the line unchanged; `r^C` -> `c`. A dot repeat gives `v`.
- Reproduced: 3/3
- Fixed (2026-12-07): r takes control characters as typed; ^V quotes the next key (`r^V<Esc>`, `r^V<CR>` enter the character); ^J and an unquoted `<CR>` split the line; `r^C` is interrupted (vi/v_replace.c). Left: `r DEL` in the terminal (tcell, see [D049](#D049)). Not copied: after `r^V<CR>`, nvi's `.` splits the line instead of entering ^M again (nvi-bug table). Test: engine/inskeys_test.go TestReplaceCharControl. (`r DEL` done since: matches nvi, 2026-12-29.)
- Fixed (2026-12-08): the DEL leftover, with the tcell change of [D037](#D037): `r DEL` now replaces with ^? in the terminal too. Test: cmd/govi/pty_test.go TestPtyDelIsNotCtrlH.
- Found by: normedit "r\<CR> with autoindent; r with ^V"; insmap "r with control characters / ^V"

<a id="D023"></a>

### D023 -- r\<CR> with autoindent [FIXED]
- Kind: behavioral
- Operation(s): `r<CR>` with `ai` set
- Fixture: `["  abc def"]` ; `F`
- Keys: `":set ai\rfdr\r"` ; `":set ai\rjwr\r"` ; `":set ai\rjwwr\r"`
- nvi: the new line keeps the indent: `"  ef"`, cursor (1,1); `"\tndented line"`, cursor (2,7).
- govi: no indent: `"ef"`, cursor (1,0); `"ndented line"`, cursor (2,0).
- Reproduced: 3/3
- Fixed (2026-12-07): r\<CR> with ai drops the leading blanks of the rest of the line, indents it like the first part, and puts the cursor on the last indent character (nvi v_replace). Test: engine/autoindent_test.go TestAutoindentReplaceCR.
- Found by: normedit "r\<CR> with autoindent; r with ^V"; insmap "r\<CR> with autoindent"

<a id="D024"></a>

### D024 -- ~ with a count running past the end of the line [FIXED]
- Kind: behavioral
- Operation(s): `[count]~`
- Fixture: `["abc","def","ghi"]` ; `text6`
- Keys: `"l99~"` ; `"99~"` ; `"l3~"` ; `"30~"` ; `"23~"` ; `"l24~"` ; `"100~"`
- nvi: continues onto the following lines and case-toggles them too. `"30~"` toggles all of line 1 and makes line 2 `"THREE FOur five six"`, cursor (1,8). `"100~"` toggles the whole buffer, cursor (5,2). On `["abc","def","ghi"]` the cursor ends at (2,2) or (1,1).
- govi: stops at the end of the line, cursor (0,2) / (0,21).
- Reproduced: 3/3
- Notes: `"$~"`, `"3~"`, and `~` within a line match. A non-ASCII case was excluded (see Excluded).
- Fixed (2026-12-07): toggleCase follows vi/v_ulcase.c: the count goes on at the start of the following lines, and the end of the file takes what is left; the cursor, `.` and `u` match. Possible nvi bug, copied: nvi's comment says an empty line uses up one of the count, but its code stops there and uses up the rest, so `["abc","","def"]` `l9~` stops on the empty line. Following the comment instead is a one-line change. Test: engine/joincaseput_test.go TestTildeCountCrossesLines.
- Found by: normedit "~ with a count running past end of line"; normmisc "~ with a count longer than the rest of the line"

<a id="D025"></a>

### D025 -- J: cursor position afterwards [FIXED]
- Kind: behavioral
- Operation(s): `J` `[count]J`
- Fixture: `["a",""]` ; `["a.","b"]` ; `["","cd"]` ; `["a","  "]` ; a 13-line fixture
- Keys: `"J"` ; `"99J"`
- nvi: (0,0) ; (0,2) ; (0,1) ; `"99J"` (0,34)
- govi: (0,1) ; (0,3) ; (0,0) ; `"99J"` (0,38)
- Reproduced: 3/3
- Notes: the joined text matches in every case, including `.` doubling, `)`, counts, and trailing blanks. Only the cursor column differs: when the join inserts no space, after a `.`, or when joining with an empty line.
- nvi-bug review (nb1): **possibly nvi bug (only this sub-case)**, confidence low-medium. Only the `["","cd"]` sub-case looks like an nvi slip: an empty first line leaves ex_join's `first` flag set, so the cursor lands on the last char instead of col 0, which the doc and the source comment call for. Other sub-cases follow vi.ref's J column rule; match nvi. Recommendation: govi keeps (0,0) for `["","cd"]`. The other D025 sub-cases should match nvi.
- Correction from the re-check of earlier documents (section 12): Notes say the joined text matches "including `)`". It does not when the `)` is indented ([D227](#D227)).
- Fixed (2026-12-07): J puts the cursor on the first blank of the separator (the first of two after `.` `?` `!`), as `:j` already did (ex_join: cno = len - (1 + extra)). The no-blank and empty-line cases already matched since the D227 fix. Kept: `["","cd"] J` (and `["","","cd"] 3J`) stays at column 0, where nvi goes to the last character (possible nvi bug). Tests: engine/joincursor_test.go TestJoinCursorColumn; the reference in join_equiv_test.go is updated.
- Found by: normedit "J -- cursor position afterwards"

<a id="D026"></a>

### D026 -- # (increment/decrement number): selection, format, cursor, overflow [FIXED]
- Kind: behavioral
- Operation(s): `#+` `#-` `##`
- Fixture: single lines as listed
- Keys -> nvi | govi:
  - `"ab 41 cd"` `"#+"` -> unchanged, "Cursor not in a number" | `"ab 42 cd"`
  - `"0099"` `"2l#+"` -> `"00100"` | `"100"`; `"0099"` `"#-"` at `"0100"` -> `"0077"` | `"99"`
  - `"0009"` `"$#+"` -> `"00010"` | `"10"`
  - `"0x0f"` `"#+"` -> `"0x10"` | `"1x0f"`; `"0xff"` `"#+"` -> `"0x100"` | `"1xff"`; `"0x0f"` `"l#+"` -> error | `"0x1f"`; `"0x1f"` `"l#+"` -> error | `"0x2f"`
  - `"007"` `"#+"` -> `"010"` | `"8"`; `"007"` `"$#+"` -> `"008"` | `"8"`
  - `"99"` `"$#+"` -> `"910"` | `"100"`; `"10"` `"$#-"` -> `"1-1"` | `"9"`
  - `"z -7 w"` `"3l#+"` (cursor on 7) -> `"-8"` | `"-6"`; `"2l8#+"` -> `"+1"` | `"1"`
  - `"a-1"` `"$#+"` -> `"a-2"` | `"a0"`; `"-5"` `"10#+"` -> `"+5"` | `"5"`
  - `"9223372036854775807"` `"#+"` -> unchanged, "Resulting number too large" | wraps to `"-9223372036854775808"`; `"-9223372036854775808"` `"#-"` -> "Resulting number too small" | wraps to `"9223372036854775807"`
- Reproduced: 3/3
- Notes: nvi starts scanning at the cursor and skips only blanks. It parses from the cursor character to the end of the digit run, so a cursor in the middle of a number uses only the tail, and a `-` counts only if the cursor is on it. A leading 0 means octal and 0x means hex; nvi keeps digit case, width, and leading zeros, writes `+` when going from negative to positive, and leaves the cursor at the start of the number. govi searches forward for the next number, uses the whole number, and leaves the cursor on the last digit. These match: the cursor on the first digit, `-7` with the cursor on `-`, `0`, `a1`, `1.5`, counts, `##`, `u`, and `.`. Several of nvi's own results above (`"910"`, `"1-1"`) look like Possible nvi bug.
- nvi-bug review (nb1): **historic/documented, not a bug**. vi.ref (vi.cmd.texi:986-990): "The current number begins at the first non-blank character at or after the current cursor position", so the tail parses (`"99" $#+` -> "910", `"10" $#-` -> "1-1") and the kept format and signs are documented. govi's overflow wrap (no "Resulting number too large") is a govi bug.
- Fixed (2026-12-07): `#` parses as nvi's v_increment does. It starts at the first blank-skipped character at the cursor and runs to the end of the digits. Hex and octal keep the width, the zeros and the case of the x; `+`/`-` is kept only when the cursor is on it. Results that do not fit give "Resulting number too large/small", and the cursor stays put. Tests: engine/increment_test.go TestIncrementNvi, engine/deferred_test.go TestIncrement.
- Found by: normedit "# (increment) -- number selection and format"

<a id="D027"></a>

### D027 -- & (normal mode): count, dot, g flag, and & after a search [FIXED]
- Kind: behavioral
- Operation(s): `&` `[count]&` `&.`
- Fixture: `["foo foo","foo foo","foo"]`
- Keys: `":s/foo/X/\rj3&"` ; `":s/foo/X/\rj&."` ; `":s/foo/X/g\rj&"` ; `"/u\r:s//Q/\rj&"`
- nvi: `3&` -> "Usage: &", no change. `&.` -> "No command to repeat" (`&` cannot be repeated with `.`). `&` after `:s///g` repeats without `g` (`"X foo"`). `"/u\r:s//Q/\rj&"` -> "No previous regular expression", no change.
- govi: `3&` applies. `&.` repeats the substitution. `&` after `:s///g` keeps the `g` (`"X X"`). The last case substitutes using the last search pattern (`"jQmps"`).
- Reproduced: 3/3
- Notes: see [D092](#D092) for the ex `:&` forms.
- nvi-bug review (nb1): **likely nvi bug (the `"/u\r:s//Q/\rj&"` sub-case)**, confidence medium-high. The `:s//Q/` then `&` sub-case is an nvi bug: `:s` with an empty pattern never records it as the substitute RE, so `&` fails, or pairs an older :s pattern with the new replacement (`:s/foo/X/`, `/bar`, `:s//Y/`, `j&` -> "Y bar"). vi.ref says `&` reuses the previous substitute's pattern and replacement. Keep govi. Recommendation: govi keeps its current behavior for this sub-case. The other sub-cases should match nvi.
- Fixed (2026-12-07): vi `&` is `:&` on the cursor line with no flags (nvi v_again), so it does not inherit g, and it does not set dot (`&.` repeats the command before it). `3&` had already been fixed with D028. Kept (nvi bug, per the fix order): `&` after `:s//repl/` repeats that substitution. Test: engine/substflags_test.go TestViAmpRepeat.
- Found by: normedit "& -- count and dot" (and its cosmetic list); normmisc count list (`3&`)

## 2. Normal-mode screen and miscellaneous commands

<a id="D028"></a>

### D028 -- A count on commands that take none: nvi gives "Usage: X", govi runs the command [FIXED]
- Kind: behavioral
- Operation(s): `^G ^L ^R ^T ^W ^] ^^ ^\ ^Z Q ZZ : u U & n N m '` and `` ` ``
- Fixture: `text6` (also `numbered 100`); modesearch: `a.txt b.txt`
- Keys: `"3\x07"` (or `"2\x07"`) `"3\x0c"` `"3\x12"` `"3\x14"` `"3\x17"` `"3\x1d"` `"3\x1e"` `"3\x1c"` `"3Q"` `"30G3ZZ"` `"3:"` `"3u"` `"3U"` `"3&"` `"3n"` `"3N"` `"3m"` `"3'"` ``"3`"`` `"3\x1a"` ; modesearch: `"3Q"` `"2\x1e"` `"3ZZ"` `"3\x1d"`
- nvi: status `Usage: ^G` / `^L` / `^R` / `^T` / `^W` / `^]` / `^^` / `^\` / `Q` / `ZZ` / `:command [| command] ...` / `u` / `U` / `&` / `n` (also for N) / `m[a-z]` / `'['a-z]` / ``` `[`a-z] ``` / `^Z`. The command does **not** run, and the keys after it run as normal commands (so `"3mj"` moves down, and `"3:"` + `"s/a/X/\r"` runs `s` and then inserts text).
- govi: runs the command, ignoring or applying the count: `^G` prints status, `^]` looks up a tag, `Q`/`^\` enter ex mode, `3:` opens ex with a range, `3n` repeats the search, `3u`/`3U` run, `2^^` -> "No alternate file", and **`30G3ZZ` saves and exits**.
- Reproduced: 3/3
- Notes: nvi `vi/v_cmd.c` (commands without V_CNT) plus the count check in `vi.c`. The n/N details are in [D187](#D187), the `'`/`` ` `` count in [D068](#D068).
- Fixed (2026-12-07): table-driven V_CNT rule (engine/vi.go `noCountUsage`, `noCountCtrlUsage`): a count on these commands gives nvi's "Usage: ...", the command does not run, and the following keys run as new commands; on a motion (`d3n`) the operator's usage is reported. `/` and `?` are in the same table. `30G3ZZ` now matches on file, buffer and cursor. Still different: nvi keeps "Usage: ZZ" on screen while the next `Z` waits; govi clears messages on every key (also `3ud`). Tests: engine/vicount_test.go.
- Found by: normmisc "count prefix -- commands that nvi rejects with \"Usage: X\" are executed by govi"; modesearch "Q / ^^ / ^] / ZZ with a count"

<a id="D029"></a>

### D029 -- d^F, d^], dz: non-motion commands after an operator [FIXED]
- Kind: behavioral
- Operation(s): operator followed by `^F`, `^]`, or `z`
- Fixture: `numbered 100`
- Keys: `"d\x06"` ; `"30Gdz."` ; `"30Gdz\r"` ; `":set tags=...\rd\x1d"`
- nvi: "^F may not be used as a motion command" (likewise `z`, `^]`); nothing happens.
- govi: `^F` scrolls the screen, `dz.` recenters, and `d^]` pushes a tag.
- Reproduced: 3/3
- Fixed (2026-12-07): after an operator, a key that is not a motion fails with nvi's "%s may not be used as a motion command" (or "%s isn't a vi command"; `.` gives the usage); z reads its type character first, Z [ ] their second character; m r @ # fail before their character; another operator key no longer restarts the operator, and `dZZ` no longer writes and exits. Test: engine/viops_test.go TestOpNonMotion.
- Found by: normmisc "d^F, d^], dz -- non-motion commands used after an operator"

<a id="D030"></a>

### D030 -- Huge counts: overflow [FIXED]
- Kind: behavioral
- Operation(s): any count prefix
- Fixture: `numbered 100`; `["alpha beta gamma delta", ...]`
- Keys: `"999999999999999999999j"` ; `"99999999999999999999x"` ; `"4294967295j"` ; `"4294967296j"` ; `"d99999999999j"` ; a 30-digit count + `"w"`
- nvi: an overflowing count is dropped and the command runs once (`...9j` moves down 1 line, `...x` deletes 1 char, `w` moves to col 6). A count that fits but exceeds the file (`4294967295j`) fails with no movement. `"d99999999999j"` does nothing.
- govi: saturates: `j` goes to the last line, `x` deletes the rest of the line, `d..j` deletes to the end of the file, and the 30-digit `w` stays at (0,0).
- Reproduced: 3/3
- Notes: `"99999999999G"` / `"4294967297G"` give the same cursor in both; govi also prints "Movement past the end-of-file" ([D200](#D200)).
- nvi-bug review (nb1): **possibly nvi bug (the overflow check; the "drop the count" result is nvi's normal error flow)**, confidence medium (source), low practical impact. nvi's overflow test assumes wraparound gives a smaller number (vi.c:1158, flagged XXX), so some oversized counts wrap silently (`27670116110564327420x` deletes to EOL), while ULONG_MAX+1 errors and then runs the command uncounted. Decide on one policy; do not copy the wrap. Recommendation: needs a decision. Either keep govi's saturation or copy "error, then run the command uncounted". Do not try to copy the missed-wrap cases. (Seen in passing: govi deletes only 1 char for `"18446744073709551615x"` = ULONG_MAX, where nvi deletes to the end of the line. That may be a govi limit worth a look.)
- Facts for the decision (vimisc fix agent, 2026-12-07): nvi (vi/vi.c v_count) detects overflow only when the new value is smaller than the old, then reports "Number larger than 18446744073709551615" and the command runs uncounted in practice (`...9x` deletes 1); it misses wraps to a larger value (`27670116110564327420x` deletes to the end of the line). govi wraps silently in a 64-bit int: `99999999999999999999x` deletes to the end of the line, `99999999999999999999~` toggles every line, `d99999999999999999999w` deletes the whole file, `2d<huge>j` deletes 2 lines. Suggested single policy: check for overflow while reading the count (and in the operator-count product) and refuse the command with nvi's message. The separate crash on a huge counted insert (`9223372036854775807ix<Esc>` panicked, "makeslice: len out of range") is fixed: an insert whose repeats would exceed 100,000,000 keys goes in once with "Count too large; the text was inserted once" (engine/viinsert.go maxInsertRepeat; test engine/inscount_test.go TestHugeInsertCount). nvi spends hours in its loop there.
- Noted (2026-12-08, Level 5 feedback agent): `9223372036854775808#+` gives "Resulting number too large" in nvi; govi increments. `99999999999999999999#+`: nvi multiplies by 6 silently.
- **Decided (user, 2026-12-09):** overflow is an error.
- Fixed (2026-12-09, user: overflow is an error): a vi count too large for an int, or an operator count times a motion count too large, refuses the command with "Number larger than 9223372036854775807" (nvi's message with govi's limit); the key that ended the digits goes with it. An ex address, offset, offset sum or command count too large for an int64 is "Address value overflow", as in nvi, also in `:resize` and vi search offsets. Counts that fit but run past the end still clamp ([D080](#D080)) and no longer wrap. Left: nvi accepts counts up to 2^64-1 and runs the key after an overflow as a new command; nvi caps addresses at its 32-bit record limit; `:s` keeps [D403](#D403). Tests: engine/countoverflow_test.go TestViCountOverflow, TestExNumberOverflow.
- Found by: normmisc "huge counts -- overflow"

<a id="D031"></a>

### D031 -- Marks are not moved back by undo after an earlier line is deleted [FIXED]
- Kind: behavioral
- Operation(s): `m`, `'`, `u`
- Fixture: `["alpha beta","gamma delta","three","four","five","six"]`
- Keys: `"jjmakddu'a"` ; `"jjma1Gddu'a"`
- nvi: `'a` returns to line 3, cursor (2,0).
- govi: `'a` lands on line 2, cursor (1,0). The mark was shifted by the delete and not shifted back by the undo.
- Reproduced: 3/3
- Notes: deleting the marked line itself and then undoing matches. (Wrong: see the Fixed bullet.)
- Fixed (2026-12-07): undo and redo move marks with the lines they put back or delete, and a delete logs the marks on its line so that undo puts them back (nvi LOG_MARK, mark_set with userset 0; a mark the user has set again since is kept). This covers u, . as undo, :undo and U. The note below was wrong: deleting the marked line and undoing also diverged (`jjmaddu1G'a`). Left: `jjmaddUu'a` is [D010](#D010). Tests: engine/undodot_test.go TestUndoMovesAndRestoresMarks, TestUndoMarkSurvivesSnapshot, TestUndoMovesMarksSharedScreens.
- Found by: normmisc "marks -- not restored by undo when an earlier line was deleted"

<a id="D032"></a>

### D032 -- ^D / ^U in a split screen: rounding of the half window [FIXED]
- Kind: behavioral
- Operation(s): `^D` `^U` inside a `:E` split
- Fixture: `a.txt` and `b.txt`, `numbered 60` each
- Keys: `":E @D@/b.txt\r\x04"` ; `":E @D@/b.txt\rG\x15\x17G\x15"` (`@D@` = the per-editor dir)
- nvi: in the 11-row window, `^D` scrolls 5 lines (top becomes `"line 6"`); `^U` from the end gives top `"line 45"`.
- govi: scrolls 6 lines (`"line 7"`); `^U` gives top `"line 44"`.
- Reproduced: 3/3
- Notes: unsplit screens match.
- Fixed (2026-12-07): a split, joined or swapped-in screen's ^D / ^U size is t_maxrows / 2 (nvi vs_split, vs_join, vs_swap), and a vertical split copies the parent's. Test: engine/smap_test.go TestSplitHalfPage. Not verified, noticed by the fix agent: on a terminal resize nvi sets the ^D size to rows/2 (govi (rows+1)/2), and nvi's :resize keeps the ^D size (govi resets it).
- Found by: normmisc "^D / ^U in a split screen (:E) -- half-window rounding"

<a id="D033"></a>

### D033 -- ^E over a long wrapped line [FIXED]
- Kind: behavioral
- Operation(s): `[count]^E`
- Fixture: `"line 1".."line 3"`, a 400-char line `"www..."`, a 300-char line `"vvv..."`, then lines 1..40
- Keys: `"4\x05"`
- nvi: scrolls by screen rows. The top of the screen shows the last 4 rows of the 400-char line (which takes 5 rows).
- govi: scrolls 4 logical lines; the top is the `"vvv"` line.
- Reproduced: 3/3
- Notes: `"3\x05"` matches.
- Added from the re-check of earlier documents (section 12): a single `^E` when the cursor line is the wrapped top line (12x40, a 150-char line first, `"\x05"`): nvi shows the remaining rows of line 1; govi jumps to line 2 (parity, 3/3). `^E`, `3^E`, `^Y`, `j^E^E`, and `3G^E^E^Y` on a 3-row wrapped line match (pnew), as does `8G^Y` (parity).
- Fixed (2026-12-07): ^E and ^Y scroll by screen rows (vs_sm_up / vs_sm_down CNTRL_E / CNTRL_Y). Test: engine/smap_test.go TestScreenMapCtrlE.
- Found by: normmisc "^E over a long wrapped line"

<a id="D034"></a>

### D034 -- ^E / ^Y / z: cursor column after the cursor line is pushed or recentered [FIXED]
- Kind: behavioral
- Operation(s): `^E` `^Y` `z<CR>` `z.` `z-`
- Fixture: 100 x `"abcdefghij"` ; 100 x `"\tabc\tdef"` ; 100 x `"x\tabc\tdef"` ; `numbered 100`
- Keys: `"$5\x05"` ; `"ll$30\x05"` ; `"5\x05"` (tab lines) ; `"$5\x05"` (tab lines) ; `"50G$z."` ; `"30Gllz\r"` ; `"30Gllz."` ; `"30Gllz-"`
- nvi: `"$5^E"` -> (0,0); `"ll$30^E"` -> (0,2); tab file `"5^E"` -> (0,8) (first nonblank). `z<CR>`, `z.`, and `z-` move the cursor to col 0 or the first nonblank: (0,0), (11,0), (22,0).
- govi: keeps the end-of-line column: (0,9); (0,9); (0,7). `z` keeps the column: (0,2), (11,2), (22,2).
- Reproduced: 3/3
- Notes: the column after `^D` `^U` `^F` `^B` matches.
- Fixed (2026-12-07): a ^E / ^Y that pushes the cursor line moves it to the desired column and ignores the `$` end-of-line flag; `$` no longer changes the desired column (VM_RCM_SETLAST leaves sp->rcm alone); every z form ends on the first nonblank (v_z is VM_RCM_SETFNB). Left: in a file whose first line is tab-indented, `5^E` and `$5^E` still differ ((0,8) / (0,7)), only because of the tab case of [D171](#D171). Test: engine/nonblank_test.go TestScrollPushedCursorColumn. (Left part done since: matches nvi, 2026-12-29.)
- Fixed (2026-12-07): the tab-file `5^E` / `$5^E` cases left above match since the D171 tab-line fix.
- Found by: normmisc "^E / ^Y / z -- cursor column after the cursor line is pushed or recentered"

<a id="D035"></a>

### D035 -- z^ and z+ with counts and the window option [FIXED]
- Kind: behavioral
- Operation(s): `z^` `z+`
- Fixture: `numbered 100`; a 5-line file
- Keys: `"3z^"` `"30z^"` `"50z^"` `"99z^"` `"100z^"` ; `":set window=5\r30Gz^"` ; `":set window=5\r30Gz+"` ; `":set window=5\rz+"` ; `"z+"` `"2z^"` `"9z^"` on the 5-line file ; `"99Gz+"` ; `"98Gz+"`
- nvi: `"3z^"` top line 1, cursor (0,0). `"30z^"` top 1, cursor (7,0). `"50z^"` top 6, cursor (22,0). `"99z^"` top 55. `"100z^"` top 56. `window=5` `"30Gz+"` top 28, cursor (7,0). `"z+"` on the 5-line file: cursor (0,0) + bell. `"99Gz+"` (21,0); `"98Gz+"` (20,0).
- govi: `"3z^"` cursor (2,0). `"30z^"` top 8, cursor (22,0). `"50z^"` top 28. `"99z^"` top 77. `"100z^"` top 78. `window=5` `"30Gz+"` top 13, cursor (0,0). `"z+"` on 5 lines: cursor (4,0). `"99Gz+"`/`"98Gz+"` cursor (22,0).
- Reproduced: 3/3
- Notes: `z<CR>`, `z.`, and `z-` match apart from [D034](#D034).
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** `[count]z^` does not copy nvi's off-by-one. No reason was recorded, and nvi does it on purpose (v_z.c, "we match the off-by-one characteristics of historic vi"), so ask first. Decided by: earlier session. Source: historical/GOTERM_DIVERGENCES.md #40. (Superseded 2026-12-08: the user decided to follow nvi.)
- Fixed (2026-12-07), except the [count]z^ off-by-one, which is still KEEP - ASK FIRST: bare z+ / z^ use vs_sm_scroll Z_PLUS / Z_CARAT, including the window option and end-of-file cases. Test: engine/smap_test.go TestZPlusCaretWindow.
- Fixed (2026-12-08): `[count]z^` follows nvi (user decision 2026-12-08): the line goes at the bottom, the line then on the top row (T) goes at the bottom, and the cursor goes to the first nonblank of T, as in nvi's v_z.c (its documentation says count1; nvi and vim use T). This covers the count clamped to the last line, a second count (`30z5^` -> top 22, (4,0)), the window option, the start of the file, wrapped lines (T may show only from a later row) and a T taller than the screen. All D035 keys and 70 probes match nvi; the one difference left is with `leftright` ([D143](#D143)). Test: engine/smap_test.go TestZCaretCount.
- Found by: normmisc "z^ and z+ -- page semantics with counts / window option"

<a id="D036"></a>

### D036 -- z followed by an unknown character [FIXED]
- Kind: cosmetic
- Operation(s): `z<x>`
- Fixture: any
- Keys: `"zz"` `"z="` `"z!"` `"zx"` `"z\f"`
- nvi: status "Usage: [line]z[window_size][-|.|+|^|\<CR>]", no bell.
- govi: a bell only, no message.
- Reproduced: 3/3
- Fixed (2026-12-08): z with an unknown type and Z followed by anything but Z show nvi's usage (`Usage: [line]z[window_size][-|.|+|^|<CR>]`, `Usage: ZZ`) with no bell. Tests: engine/l5msgs_test.go TestZUnknownTypeIsUsage, TestZOtherThanZZIsUsage.
- Found by: normmisc "z followed by an unknown character"

<a id="D037"></a>

### D037 -- DEL (^?) in normal mode [FIXED]
- Kind: behavioral
- Operation(s): `^?`
- Fixture: `text6`
- Keys: `"jl\x7f"` ; `"3\x7f"`
- nvi: unbound: "^? isn't a vi command", cursor stays at (1,1).
- govi: acts like `h`, cursor (1,0).
- Reproduced: 3/3
- Notes (2026-12-07, leftovers fix agent; not fixed, user decides): the engine already does what nvi does for the rune 0x7f ("^? isn't a vi command"; erase in insert mode), which GoVi.app and the iPad send (TestDelKeyCommandMode, TestDelKeyRepros). The terminal cannot: the goexvi-ctrl/tcell fork delivers DEL and ^H as KeyBackspace (input.go:450-451 `case '\b', '\x7F'`, and key.go:295-298 aliases KeyBackspace2 to KeyBackspace, from upstream c033755). Splitting them needs a tcell release and a go.mod bump; govi's frontend/tcell/keys.go already maps KeyBackspace2 to 0x7f. The same change fixes the DEL forms left in [D049](#D049), [D050](#D050) and [D022](#D022). Trade-off: in nvi only ^H moves left in normal mode; the Backspace key (^? on most terminals) is "not a vi command", so matching nvi removes "Backspace moves left" in normal mode on the terminal. Insert mode and the colon line are unaffected.
- Fixed (2026-12-08): the tcell fork (v2.13.16, goexvi-ctrl/tcell 5be9f32) reports DEL (0x7f) as KeyBackspace2 instead of folding it into KeyBackspace (^H), in the plain byte path, the kitty CSI-u report and win32-input-mode; govi's go.mod uses it (3d6ec5e). In the terminal DEL is now the rune 0x7f, as in GoVi.app and the iPad. `DEL` and `3 DEL` in command mode say "^? isn't a vi command" and the cursor stays; ^H still moves left. The trade-off the user accepted: the Backspace key (DEL on most terminals) no longer moves left in command mode, as in nvi. Probes: 12 DEL / ^H cases (this entry, D049, D050, D022, insert and colon/search erase) match nvi. Tests: tcell input_test.go TestBackspaceAndDelAreDistinct; cmd/govi/pty_test.go TestPtyDelIsNotCtrlH.
- Found by: normmisc "DEL (^?) in normal mode"

<a id="D038"></a>

### D038 -- ^C in normal mode does not flush typeahead in govi [FIXED]
- Kind: behavioral
- Operation(s): `^C`
- Fixture: `text6`
- Keys: `"jl\x03x"` in one write ; `"3Gl\x03"` then `"x"`
- nvi: the tty flush on SIGINT drops the unread `"jl"`/`"3Gl"`; the cursor is at (0,0) and `x` deletes line 1's first char; 1 bell.
- govi: runs `"jl"`, then `x` on line 2.
- Reproduced: 3/3
- Notes: depends on keys arriving in one burst. Sent in its own write, `^C` matches ("Interrupted").
- Fixed (2026-12-07): a typed ^C drops the keys queued ahead of it, as the tty flush on SIGINT does. Tests: frontend/tcell TestForwardInterruptsFlushesTypeahead, TestForwardInterruptsBatches.
- Found by: normmisc "^C in normal mode flushes typeahead in nvi"

<a id="D039"></a>

### D039 -- @buffer: a linewise buffer's trailing newline, and a self-referencing register [FIXED]
- Kind: behavioral
- Operation(s): `@a`
- Fixture: `["ll","  abcdef","abcdef","abcdef"]` ; `["l","abcdef",...]` ; an insert buffer `["ihello","world<Esc>"]` ; `a.txt` with line `"@a"`
- Keys: `"\"ayyj@a"` ; `"ll\"ayyj@a"` ; `"\"a2yy@a"` ; `"\"ayy@a"` ; ``"i@a<Esc>\"ayy@a"``
- nvi: the trailing newline acts as `^J`/`j` (keeps the column): cursor (2,2). The insert-buffer case ends at (2,4). A self-referencing `"ayy@a"` shows "DIR/a.txt: unmodified: line 1". The `i@a...` case ends with `"alpha beta"`.
- govi: the newline acts as `<CR>`/`+` (first column): (2,0), (2,0). The self-reference prints nothing, and the `i@a...` case ends with `"@aalpha beta"`.
- Reproduced: 3/3
- Fixed (2026-12-07), the newline: @ replays a buffer's newlines as ^J (in command mode: j, keeping the column), as v_at pushes '\n'; insert mode and the colon line still end the line there. Test: engine/atnewline_test.go TestExecBufferNewlineIsCtrlJ. The self-referencing register is open as [D279](#D279): govi crashes on it.
- Fixed (2026-12-07), the self-referencing register: see [D279](#D279) (a nesting limit; govi no longer crashes and does not copy nvi's endless loop).
- Found by: normmisc "@buffer -- trailing newline of a line-wise buffer acts as + not ^J" and its cosmetic list (self-referencing register)

<a id="D040"></a>

### D040 -- ^^ in a split screen [CLOSED (matches)]
- Kind: behavioral
- Operation(s): `^^`
- Fixture: `a.txt`, `b.txt`
- Keys: `":E @D@/b.txt\r\x1e"`
- nvi: re-edits ("DIR/b.txt: unmodified: line 1").
- govi: "No alternate file".
- Reproduced: 3/3
- nvi-bug review (nb1): **likely nvi bug**, confidence medium. nvi bug (also in 1.81.6). `:E` sets the original screen's alternate name to the new file before the new screen copies it (ex_edit.c:81, screen.c:70), so in the new screen ^^ re-edits the current file. Do not copy. Decide between "No alternate file" and alternate = the original file. Recommendation: needs a decision. govi's "No alternate file" is defensible. Making the alternate the file the split came from (a.txt) is arguably what the doc means. Copying nvi (re-edit self) has no merit.
- **Decided (user, 2026-12-09):** left for future discussion (`^^` in a new `:E` screen).
- Closed (main session, 2026-12-09, goterm 12x50): matches nvi since the [D477](#D477) fix (a new screen copies the alternate name, set by `:E` first): `:E b.txt` then `^^` re-edits b.txt, and `:e b.txt`, `:E`, `^^` edits a.txt, in both editors, same screens and cursor. Only the status text differs, which is [D193](#D193) (KEEP).
- Found by: normmisc "^^ in a split screen"

<a id="D041"></a>

### D041 -- ^^ does not restore the cursor line of the alternate file [FIXED]
- Kind: behavioral
- Operation(s): `^^`
- Fixture: modesearch `a.txt`, `b.txt`
- Keys: `"jj:e b.txt\r\x1e"`
- nvi: back in a.txt, the cursor is on line 3, (2,0).
- govi: lands on line 1.
- Reproduced: 3/3
- Fixed (2026-12-07): each file remembers the cursor it was left at, as nvi's FREF lno/cno do (common/exf.c file_end; saved when the last screen leaves the file). ^^, :e #, :n / :prev / :rew, :e! and :E return to it, with the line centered (file_cinit). A line that is gone gives line 1, column 0; a column past the end of the line gives nonblank(). The sticky column is the new cursor column. Left: the file-entry message ([D193](#D193)). Test: engine/filepos_test.go TestAlternateFileCursor.
- Found by: modesearch "^^ cursor position"

## 3. Insert and replace modes

<a id="D042"></a>

### D042 -- \<BS>/^H erases text from before the insert started, and joins lines at col 0 [FIXED]
- Kind: behavioral
- Operation(s): `<BS>` `^H` in insert mode
- Fixture: `F`
- Keys: `"A\x08\x08x\x1b"` ; `"wiX\x08\x08\x08y\x1b"` ; `"jix\x08\x08\x08y\x1b"` ; `"ox\x08\x08\x08y\x1b"` ; `"o\x08x\x1b"`
- nvi: BS never erases text that existed before the insert: `"alpha beta gammax"`, cursor (0,16); `"alpha ybeta gamma"`; `"y\tindented line"`; new line `"y"`.
- govi: erases the existing text: `"alpha beta gamx"`, cursor (0,14); `"alphybeta gamma"`. At col 0 it deletes the newline: `"alpha beta gammy\tindented line"` / `"alpha beta gammy"`.
- Reproduced: 3/3
- Notes: also seen with `^H` after `"Ax"` x3, with dot repeat (`"A\x08\x08q<Esc>j."`), and on wide lines (100 x's, `"A abc ^H^H^H^H"` at col 79).
- Fixed (2026-12-07): erase keys stop at the insert start on the first line (nvi tp->offset; 0 on o/O/cc/S lines, whose autoindent can be erased) and ring the bell there (a message with `verbose`, silent during `.`); `<BS>` at column 0 of a line typed in this insert rejoins it, restoring the line as it was when `<CR>` was typed (txt_backup). Not copied (nvi bug): with `wraplen=10` on `["x tail"]`, `i aaa bbb ccc^U^U^Uz` loses "x tail" in nvi; govi gives `"zx tail"`. Left: with `verbose`, at the start of the first line nvi shows two messages for ^W and ^U, govi one. Tests: engine/inserase_test.go TestInsertEraseStopsAtInsertStart, TestInsertEraseVerbose, TestInsertEraseAfterArrow, TestInsertEraseUndo.
- Found by: insmap "\<BS>/^H -- erases text before the insert start (and joins lines at col 0)"

<a id="D043"></a>

### D043 -- Erase keys inside a counted insert: the repeat replays the text before it was erased [FIXED] [KEEP (counted R)]
- Kind: behavioral
- Operation(s): `[count]i` / `A` / `R` combined with `<BS>`, `^W`, `^U`
- Fixture: `F`
- Keys: `"3ix\x08y\x1b"` ; `"3iabc\x08\x1b"` ; `"3i\x08y\x1b"` ; `"3Rxy\x08\x1b"` ; `"3Afoo bar\x17x\x1b"` ; `"3Afoo\x15x\x1b"`
- nvi: repeats the text as it stands after editing: `"yyyalpha beta gamma"` ; `"abababalpha..."` ; `"yalpha beta gamma"` ; `"xxxypha beta gamma"` ; `"alpha beta gammafoo xfoo xfoo x"` ; `"alpha beta gammax"`
- govi: `"yxyxyalpha beta gamma"` ; `"ababcabcalpha"` ; `"yyyalpha beta gamma"` ; `"xxyxylpha beta gamma"` ; `"alpha beta gammafoo xfoo barxfoo barx"` ; `"alpha beta gammaxfooxfoox"`
- Reproduced: 3/3
- Note (2026-12-07, D042 fix): `3A<BS><BS>x` now gives `gammaxxx` (was `gamxxx`, which destroyed existing text); nvi `gammax`. The replay-of-keys difference stands.
- Fixed (2026-12-07) for i/a/I/A/o/O/s/c: the erase keys act again in each repetition, so `3ix<BS>y` gives `yyy` and `3i<BS>y` gives `y`. Repeats are silent (no erase bell) and run with abbreviations off; an abbreviation expanded while typing is repeated expanded. Test: engine/inscount_test.go TestCountedInsertErase.
- **Decided -- keep govi's behavior (counted R):** nvi bug, not copied. With a count, nvi keeps characters typed and then erased in the first pass, so `3Rxy<BS><Esc>` gives `xxxypha` where `3Rx<Esc>` gives `xxxlpha`; without a count nvi treats `Rxy<BS><Esc>` and `Rx<Esc>` alike. Its R-to-append switch at the counted `<Esc>` skips txt_Rresolve. govi gives `xxxlpha` for both, as `3Rx<Esc>` does. Decided by: user (2026-12-07: "`3Rxy<BS><ESC>` should be the same as `3Rx<ESC>`"), confirmed in goterm (also `2Rxy<BS>`, `3Rxyz<BS><BS>`).
- Found by: insmap "\<BS> with a count -- 3ix\<BS>y" and "^W / ^U / `<BS>` with a count"

<a id="D044"></a>

### D044 -- Counted insert of multi-line or empty text (2oab\<CR>cd, 3o\<Esc>) [FIXED]
- Kind: behavioral
- Operation(s): `[count]o` `O` `i` `A` with text containing `<CR>`, or with no text
- Fixture: `F` ; `text6`
- Keys: `"2oab\rcd\x1b"` ; `"2ia\rb\x1b"` ; `"2Aa\rb\x1b"` ; `"3o\x1b"` ; `"3O\x1b"`
- nvi: repeats the whole typed text, newlines included: `ab/cd/ab/cd` (4 new lines, cursor (4,1)); `"a","ba","balpha beta gamma"`; `"alpha beta gammaa","ba","b"`. `"3o<Esc>"` opens 3 empty lines (cursor (3,0)); `"3O<Esc>"` cursor (2,0).
- govi: inserts the text once (`ab/cd`; `"a/balpha"`; `"gammaa/b"`). `"3o<Esc>"`/`"3O<Esc>"` open 1 line (cursor (1,0)/(0,0)).
- Reproduced: 3/3
- Notes: the same gap appears with wrapmargin/wraplen (`"3ia b c d e f"` with wraplen=20, wm=60: nvi wraps each repetition, govi puts them on one long line).
- Fixed (2026-12-07): a counted insert runs the typed keys again count-1 times as one insert (nvi v_txt.c K_ESCAPE rcount / TXT_REPLAY), so \<CR>s, ^T/^D and wrapmargin/wraplen breaks repeat too, and o/O open a new line for each repetition even with no text (TXT_ADDNEWLINE). An arrow key applies the count at once (nvi's arrows are \<Esc>\<motion>a), so `3ifoo<Left>bar<Esc>` gives `foofoofobaro`. An insert of only plain characters is still repeated as one splice, so very large counts stay fast. Tests: engine/inscount_test.go TestCountedInsertMultiLine, TestCountedInsertArrow.
- Found by: insmap "count repeat of multi-line / empty insert text"; normmisc "3o\<Esc> / 3O\<Esc> with no text typed"

<a id="D045"></a>

### D045 -- autoindent: indent left on an autoindented line that stays empty [FIXED]
- Kind: behavioral
- Operation(s): `<CR>`, `o`, `O`, `S`, `cc`, `R<CR>` with `ai`
- Fixture: `F`
- Keys: `":set ai\rjA\r\x1b"` ; `":set ai\rjo\x1b"` ; `":set ai\rjO\x1b"` ; `":set ai\rjA\r\rx\x1b"` ; `":set ai\rjA\r\r\r\x1b"` ; `":set ai\rjS\x1b"` ; `":set ai\rjcc\x1b"` ; `":set ai\rjA\r\x04\x1b"` ; `":set ai\rjR\r\x1b"`
- nvi: the autoindent is removed when the line is left empty (`""`, cursor col 0); `"A CR CR x"` leaves an empty middle line and `"\tx"`. `"jR\r\x1b"` -> `""` then `"indented line"`.
- govi: the line keeps `"\t"`, cursor (0,7) instead of (0,0). `S`/`cc` leave `"\t"`. `"jR\r\x1b"` -> new line `"\t\tindented line"`, cursor (2,7) instead of (2,0).
- Reproduced: 3/3
- Notes: nvi `txt_ai_resolve`.
- Fixed (2026-12-07): `<Esc>` (and leaving the line with an arrow key) runs nvi's txt_ai_resolve on every line of the insertion: a line holding only its autoindent is emptied, and other autoindented lines get the fewest leading tabs and spaces. The `<CR>` indent is taken from the text before the cursor. Tests: engine/autoindent_test.go TestAutoindentEmptyLineResolved; TestViInsertCtrlD updated to nvi's tab-resolved results.
- Found by: insmap "autoindent -- whitespace left on an autoindented line that is left empty"

<a id="D046"></a>

### D046 -- `<CR>` inside a run of blanks with autoindent [FIXED]
- Kind: behavioral
- Operation(s): `<CR>` with `ai`
- Fixture: `["\tfoo  bar"]`
- Keys: `":set ai\rfbhi\rx\x1b"`
- nvi: second line `"\txbar"` (the blanks after the split are dropped)
- govi: `"\tx bar"`
- Reproduced: 3/3
- Fixed (2026-12-07): `<CR>` drops the blanks after the split with ai, and always in R mode (nvi v_txt.c K_CR). Test: engine/autoindent_test.go TestAutoindentCRBlanks. Not copied (nvi bug): nvi's R\<CR> on an indented line loses as many following characters as the new line has autoindent (txt_Rresolve counts the ai characters as input; `jwR<CR>` gives `"\tndented line"`).
- Found by: insmap "\<CR> in the middle of whitespace with autoindent"

<a id="D047"></a>

### D047 -- ^W / ^U at the start of an inserted line do not erase back across the line break [FIXED]
- Kind: behavioral
- Operation(s): `^W` `^U` in insert mode
- Fixture: `F`
- Keys: `"Afoo\rbar\x17\x17\x17\x1b"` ; `"Afoo\r\x17x\x1b"` ; `"Afoo\r\x15x\x1b"` ; `"Afoo\r\x15\x15x\x1b"` ; `":set ai\rjA\rfoo\x17\x17\x17x\x1b"`
- nvi: at col 0 of an inserted line, `^W`/`^U` join back to the previous line and keep erasing inserted text, but never past the insert start: `"Afoo CR ^W x"` -> `"alpha beta gammax"`, cursor (0,16). With `ai`, the autoindent counts as inserted text; `"jA CR foo ^U x"` keeps the indent (`"\tx"`, cursor (2,8)).
- govi: stops at col 0 of the new line: `"alpha beta gammafoo"` / `"x"`, cursor (1,0). The ai case gives `"x"`, cursor (2,0).
- Reproduced: 3/3
- Fixed (2026-12-07): ^W/^U at column 0 of a typed line back up onto the previous line and keep erasing, never past the insert start; with autoindent the first ^U/^W stops at the indent and the next takes it. Arrow keys ([D223](#D223)) re-anchor the insert, so there is no backing up across them. Test: engine/inserase_test.go TestInsertEraseAcrossTypedLines.
- Found by: insmap "^W / ^U at the start of an inserted line (erasing across lines)"

<a id="D048"></a>

### D048 -- R mode: ^W, ^U, and `<BS>` over a typed `<CR>` do not restore [FIXED]
- Kind: behavioral
- Operation(s): `R` with `^W`, `^U`, `<BS>`
- Fixture: `F`
- Keys: `"Rab cd\x17\x1b"` ; `"Rab cd\x15\x1b"` ; `"Rfoo\x15\x1b"` ; `"wRfoo\x15x\x1b"` ; `"Rxy\r\x08\x08z\x1b"` ; `"Rxy\r\x08z\x1b"`
- nvi: erasing restores the original characters: `"ab ha beta gamma"` ; `"alpha beta gamma"` ; unchanged ; `"alpha xeta gamma"`. BS over a typed `<CR>` rejoins: `"xzpha beta gamma"` ; `"xyzha beta gamma"`.
- govi: deletes instead of restoring: `"ab  beta gamma"` ; `" beta gamma"` ; `"ha beta gamma"` ; `"alpha x gamma"`. BS does not rejoin (line 1 `"xy"`, line 2 `"zha beta gamma"`).
- Reproduced: 3/3
- Notes: plain `R` + BS (restoring) matches.
- Fixed (2026-12-07): in R mode `<BS>`, ^W and ^U restore the overtyped characters (text typed past the original end is deleted), and \<BS>/^W/^U over a typed `<CR>` rejoin the line. Left (display only): nvi shows erased characters until `<Esc>`; govi removes them at once. Test: engine/inserase_test.go TestReplaceEraseRestores.
- Found by: insmap "R (replace) -- ^W, ^U, `<BS>` over \<CR>"

<a id="D049"></a>

### D049 -- Backslash does not quote the erase/kill characters [FIXED]
- Kind: behavioral
- Operation(s): `\` followed by `<BS>`, `^U`, or DEL, in insert mode and on the ex line
- Fixture: `F`
- Keys: `"Aab\\\x08x\x1b"` ; `"Aab\\\x15x\x1b"` ; `"Aab\\\x7fx\x1b"` ; `"Aab\\\\\x08x\x1b"` ; `"3Aab\\\x08\x1b"` ; `"Rab\\\x08x\x1b"` ; `":s/a/\\\x08/\r"` ; `":ab\\\x08c\r"`
- nvi: `\` + erase char inserts the control char in place of the backslash: `"ab^Hx"` (on disk `"alpha beta gammaab\bx"`), `"ab^Ux"`, `^?`. It works on the ex line too: `:s/a/\ BS/` replaces with ^H, and `":ab\ BS c"` gives the abbrev usage message.
- govi: no quoting: the backslash is simply erased (`"abx"`), `\ ^U` kills the whole inserted line (`"alpha beta gammax"`), and on the ex line `\ BS` deletes the `a` without inserting ^H.
- Reproduced: 3/3
- Notes: `\` + `^W` matches.
- Fixed (2026-12-07): in insert mode and on the vi prompt, `\` followed by an erase key (^H, `<BS>`, DEL) or ^U is replaced by that character (vi/v_txt.c K_BACKSLASH); ^W is not quoted. Left: the DEL form still enters ^H in the terminal, because the tcell fork delivers DEL (0x7f) and ^H as the same Backspace key (tcell input.go); GoVi.app and the iPad send 0x7f and are right. Test: engine/inskeys_test.go TestInsertBackslashQuotesErase.
- Fixed (2026-12-08): the DEL leftover, with the tcell change of [D037](#D037): `\ DEL` now enters ^? in the terminal too. Test: cmd/govi/pty_test.go TestPtyDelIsNotCtrlH.
- Found by: insmap "\\ quoting of erase/kill characters"

<a id="D050"></a>

### D050 -- ^V quoting: ^V DEL, ^V ^Q, and the pending ^V display [FIXED]
- Kind: behavioral
- Operation(s): `^V` in insert mode
- Fixture: `F`
- Keys: `"A\x16\x7fx\x1b"` ; `"A\x16\x11x\x1b"` ; `"A\x16"`
- nvi: `^V DEL` inserts ^? (0x7f). With `^V ^Q`, the tty swallows ^Q (text `"x"`). A pending `^V` shows `^` at the cursor.
- govi: `^V DEL` inserts 0x08 (^H). `^V ^Q` inserts 0x11. A pending `^V` shows nothing (cosmetic).
- Reproduced: 3/3
- Fixed (2026-12-07): ^V DEL enters ^? (GUI hosts send rune 0x7f), and a pending ^V shows `^` under the cursor (in R mode over the character). Left: in the terminal ^V DEL still enters ^H (tcell, see [D049](#D049)). `^V ^Q` entering ^Q follows the [D222](#D222) decision (govi enters ^S and ^Q; nvi's tty eats them). Test: engine/inskeys_test.go TestInsertLiteralNext. (`^V DEL` done since: matches nvi, 2026-12-29.)
- Fixed (2026-12-08): the DEL leftover, with the tcell change of [D037](#D037): `^V DEL` now enters ^? in the terminal too. Test: cmd/govi/pty_test.go TestPtyDelIsNotCtrlH.
- Re-checked (research agent r1term, 2026-12-08; catmerge, HEAD 27ed928): "the tty swallows ^Q" holds only with ixon (the default). With `stty -ixon`, `^V^Q` enters ^Q in nvi and a bare ^Q is nvi's literal-next character; see [D366](#D366). The outcome of this entry's `^V^Q` line depends on the answer there.
- Re-checked (2026-12-08): with [D366](#D366), ^V^Q enters ^Q and a bare ^Q quotes like ^V, as nvi under -ixon. Test: TestCtrlQLiteralNext.
- Found by: insmap "^V quoting -- ^V\<DEL>, ^V^Q, ^V alone"; options cosmetic list ("^V in insert mode")

<a id="D051"></a>

### D051 -- ^X hex entry [KEEP (multi-digit ^X)] [FIXED]
- Kind: behavioral
- Operation(s): `^X` in insert/replace mode
- Fixture: `F`
- Keys: `"A\x18414\x1b"` ; `"A\x18414243\x1b"` ; `"A\x1841424\x1b"` ; `"A\x184142\x1b"` ; `"A\x18g\x1b"` ; `"A\x18\x1bx\x1b"` ; `"A\x18ff\x1b"` ; `"R\x1841\x1b"`
- nvi: takes at most 2 hex digits, and the third is literal: `"414"` -> `"A4"`; `"414243"` -> `"A4243"`. `^X g` inserts a literal ^X, then `g`. `^X<Esc>` leaves insert mode with no change. `^X ff` inserts byte 0xff. `"R ^X 41"` -> `"Alpha beta gam"` (Possible nvi bug).
- govi: takes any number of digits as one wide character: `"414"` -> U+0414; `"414243"` -> U+FFFD; `"41424"` -> U+41424. `^X g` drops the ^X. `^X<Esc>` leaves insert, and the following `x` deletes a char (`"alpha beta gamm"`). `^X ff` inserts U+00FF (UTF-8). `"R ^X 41"` -> `"Alpha beta gamma"`.
- Reproduced: 3/3
- Notes: a pending `^X`, `^X4`, or `^X41` is displayed by nvi but not by govi (cosmetic). 2-digit forms match.
- nvi-bug review (nb1): **likely nvi bug (the `"R ^X 41"` sub-case)**, confidence high. The `R ^X 41` sub-case is an nvi bug (also in 1.81.6). txt_hex() shrinks the line by the number of hex digits even in overwrite mode, so the line's last 2 chars are lost ("Alpha beta gam"). govi's "Alpha beta gamma" is correct. Recommendation: govi keeps `"Alpha beta gamma"` for the R sub-case. The other sub-cases need a decision on byte vs wide-char semantics; nvi's 2-digit limit follows its doc.
- **Accepted (do not fix)**, carried over from the Known/accepted list of the old GOTERM_DIVERGENCES.md (now `historical/`): govi accepting more than 2 hex digits after `^X` is an intentional govi extension. The `^X g`, `^X<Esc>`, and pending-display sub-cases were not part of that decision.
- **Decided -- keep govi's behavior:** govi accepts up to 6 hex digits after ^X; an out-of-range or surrogate value inserts U+FFFD on purpose. The `^X g`, `^X<Esc>`, pending-display and `R` sub-cases were not part of the decision. Decided by: earlier session. Source: historical/GOTERM_DIVERGENCES.md Known/accepted; qa/REPORT.md ("intentional, in scope-exceptions"); engine/viinsert.go:665; commit 12d6310.
- Fixed (2026-12-07): `^X` followed by a non-hex key or `<Esc>` leaves a literal ^X; the pending ^X and its digits are shown; an erase key erases the ^X, or the character its digits make. The multi-digit [KEEP] and the `R ^X 41` result are unchanged. Open, for a decision: `^X ff` enters byte 0xff in nvi and U+00FF (written as UTF-8) in govi; this is the byte-or-character question of [D243](#D243). Test: engine/inskeys_test.go TestInsertHexPending.
- Fixed (2026-12-08): the byte-or-character sub-case is now a choice (user decision 2026-12-08). The govi option `unicode` (default on, no abbreviation) keeps the multi-digit [KEEP] behavior (`^X ff` -> U+00FF, `^X 414` -> U+0414); `nounicode` gives nvi's `^X`: at most 2 hex digits, the third an ordinary key (`"A ^X 414"` -> `"A4"`), and the value is a byte; 80-ff is entered as the raw byte of [D243](#D243), so `^X ff` writes the single byte 0xff and displays as `\xff`. It applies in insert and R mode and on the colon, search and ex command lines; the `^X g`, `^X<Esc>`, pending-display and erase fixes hold in both settings, and `R ^X 41` keeps govi's result (nvi's overwrite bug). `:mkexrc` writes `set nounicode` only when it is off. Checked against nvi with nounicode: 15 of 17 probes match byte for byte on disk; the 2 that differ are the R-mode nvi bug. (First committed as `hexbyte`, default off; renamed the same day at the user's request.) Tests: engine/inskeys_test.go TestInsertHexByte, TestUnicodeOption.
- Found by: insmap "^X hex entry"

<a id="D052"></a>

### D052 -- ^T with expandtab and autoindent drops the inherited indent [NOT REPRODUCED] [CLOSED (not reproduced)]
- Kind: behavioral
- Operation(s): `^T` `^D` with `et` `ai`
- Fixture: `["\t\tfoo","    bar","\t  baz","x"]`
- Keys: `":set sw=4 et ai\rA\r\x14x\x1b"` ; `":set sw=4 et ai\rA\r\x14\x04x\x1b"`
- nvi: `"\t\t    x"` (20 cols) ; `^T ^D` returns to `"\t\tx"`
- govi: `"    x"` (4 cols) ; `"    ^Dx"` (^D inserted literally)
- Reproduced: 3/3
- Notes: `^T`/`^D` without `et` match.
- Not reproduced (2026-12-07): neither nvi nor govi has an et/expandtab option; both report "set: no et option" and still set ai, and the keys now give identical results. The original govi result came from `:set` stopping at the error (fixed with D145, see [D137](#D137)). The ^T-then-\<Esc> case that left `"\t\t    "` was [D045](#D045) and is fixed with it. A related open case is [D263](#D263).
- Closed (main session, 2026-12-09, goterm): still not reproduced at HEAD: `:set sw=4 ai`, `A<CR>^Tx<Esc>` and `A<CR>^T^Dx<Esc>` on the fixture give the same lines and cursor in both editors.
- Found by: insmap "^T with expandtab + autoindent"

<a id="D053"></a>

### D053 -- 0^D and ^^D in a counted insert [FIXED]
- Kind: behavioral
- Operation(s): `0^D` `^^D` with a count
- Fixture: `["\t\tfoo","    bar","\t  baz","x"]`
- Keys: `":set ai\r3o0\x04x\x1b"` ; `":set ai\r3o0\x04\x1b"` ; `":set ai\r3o^\x04x\x1b"`
- nvi: the repeated lines carry the literal typed characters: `"0^Dx"` (on disk `"0\x04x"`); for `^ ^D x`, all lines are `"x"`.
- govi: `"0x"` lines; for `^ ^D x`, `"\t\t^x"` (indent kept, `^` literal).
- Reproduced: 3/3
- Notes: without a count, these match.
- Correction from the re-check of earlier documents (section 12): Notes say "without a count, these match". Uncounted `^ ^D` followed by `b<CR>`: same text, cursor nvi (2,0), govi (2,3); govi keeps the indent for the next line (gd2, 3/3).
- Fixed (re-checked 2026-12-07): every repro, and the uncounted `^ ^D b<CR>` cursor, match nvi at b327c51 (fixed by the counted-insert work). No new code.
- Found by: insmap "0^D and ^^D with a count"

<a id="D054"></a>

### D054 -- showmatch with a counted insert: final cursor [FIXED]
- Kind: behavioral
- Operation(s): `[count]A` with `sm`
- Fixture: `F`
- Keys: `":set sm\r3A(a)\x1b"` ; `":set sm\r2A(a)\x1b"`
- nvi: cursor (0,24) / (0,21) (on the last character)
- govi: the text matches; cursor (0,22) / (0,19)
- Reproduced: 3/3
- Fixed (2026-12-07): the repeats of a counted insert, and `.`, do not flash the showmatch, so the cursor ends on the last inserted character. Test: engine/inskeys_test.go TestShowmatchCountedInsert.
- Found by: insmap "showmatch with a count"

<a id="D055"></a>

### D055 -- wrapmargin / wraplen: autoindent, ^W at a wrapped line, blanks at the break [FIXED]
- Kind: behavioral
- Operation(s): `wm` / `wl` text wrapping with `ai` and erase keys
- Fixture: `["\tfoo"]` ; `["  foo"]` ; empty
- Keys: `":set wm=40 ai\rA the quick brown fox jumps over the lazy dog again and again\x1b"` (also with `wraplen=40 ai`) ; `":set wl=10 ai\ri  abc def ghi jkl mno pqr stu vwx\x1b"` ; `":set wm=40\rithe quick ... again\x17\x17\x17\x17\x17x\x1b"` ; `":set wm=40\riaaaa bbbb cccc dddd eeee ffff gggg hhhh    iiii jjjj\x1b"`
- nvi: wrapped lines inherit the autoindent (`"\tover the lazy dog again and"`, `"\tagain"`; `"  ghi jkl"`, cursor (3,8)). `^W` at the start of a wrapped line joins back (`"...over the x"`). Wrapping at a run of blanks removes the blanks at the break (`"hhhh"` / `" iiii jjjj"`).
- govi: no indent on wrapped lines (`"ghi jkl"`, cursor (3,6)). `^W` stops at the start of the wrapped line. Line 1 keeps a trailing blank (`"hhhh "`), and line 2 starts with 2 blanks.
- Reproduced: 3/3
- Notes: `wm` + `ai` matched for options' fixture but not for insmap's (`\tfoo`, `A`). Basic wm/wraplen, tabs, `<CR>`, `.`, and `u` match.
- Fixed (2026-12-07): a wrapmargin / wraplen break gives the new line the autoindent, deletes the blanks before the moved word, looks for a break blank only back to the autoindent or the insert start, and a blank that caused the break discards a following space (vi/v_txt.c txt_margin, k_cr, wm_skip). Test: engine/inskeys_test.go TestWrapMarginIndentAndBlanks.
- Found by: insmap "wrapmargin / wraplen"; options "wraplen + autoindent -- wrapped lines lose the indent"

<a id="D056"></a>

### D056 -- Erased characters stay drawn until overwritten (nvi) vs redrawn at once (govi) [KEEP]
- Kind: cosmetic
- Operation(s): `<BS>` `^W` `^U` in insert mode (display only)
- Fixture: `F`
- Keys: `"Axyz\x08\x08"` ; `"Afoo bar\x15"` ; `"Afoo bar\x17"`
- nvi: the erased characters remain on screen (only the cursor moves back) until they are overwritten or `<Esc>` is typed.
- govi: redraws the line without them.
- Reproduced: 3/3
- Notes: the ex-line counterpart is [D105](#D105).
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** General principle: nvi's display artifacts (erased text left on screen until overwritten) are deliberately not reproduced. No per-entry decision. Decided by: earlier session. Source: NOTES.md ("actual defects (manual-refresh artifacts ...) are deliberately not reproduced").
- **Decided (user, 2026-12-09):** keep govi: leaving erased characters drawn is an nvi bug (they cannot be got back).
- Found by: insmap "erased text stays visible (display)"; options "ttywerase+altwerase both set" (Notes)

## 4. Motions

<a id="D057"></a>

### D057 -- b / B as an operator target reaching a previous line [KEEP]
- Kind: behavioral
- Operation(s): `db` `dB` `cb` `yb` `d2b` `d99b` `d99B`
- Fixture: `["abc def","ghi jkl"]` ; `["abc def","ghi","jkl"]` ; `["abc def","  ghi","jkl"]`
- Keys: `"jdb"` ; `"jcbZ\x1b"` ; `"jybP"` ; `"Gdb"` `"Gd2b"` `"Gd99b"` `"Gd99B"` ; `"jdb"` on the indented fixture
- nvi: `"jdb"` leaves the single line `"abc"` (line 2 gone, cursor (0,3)). `"jcbZ"` -> `"abcZ"`. `"jybP"` pastes `"ghi jkldef"`. `"Gdb"` leaves `"abc def",""` (`"jkl"` gone too). Indented fixture: `"abc   ghi"`/`"jkl"`, cursor (0,4).
- govi: `"abc"` with `"ghi jkl"` kept as line 2. `"abc Z"` with line 2 kept. `"abc defdef"`. `"abc def","","jkl"`. Indented: `"abc"`/`"  ghi"`/`"jkl"`, cursor (0,3).
- Reproduced: 3/3
- Notes: nvi applies the historic "exclusive motion at column 0" adjustment and linewise promotion to `b`. Bare `b` `B` match.
- nvi-bug review (nb2): **likely nvi bug**, confidence high. nvi bug: bword() (vi/v_word.c:524) decrements m_start.cno from 0, wrapping a size_t. At the last line this deletes the whole last line; elsewhere the cut buffer gets the entire next line (jdbP duplicates it). The same region via `` d`a `` or d?re gives govi's result. Recommendation: govi keeps its current behavior (it equals nvi's own `` d` `` / `d?` result for the same region); do not copy the underflow.
- Tagged [KEEP] 2026-12-09: in the nvi-bug group as "keep govi" (the review found an nvi bug); heading was untagged.
- Found by: motion "db / dB / cb / yb / d2b -- backward word motion to a previous line"

<a id="D058"></a>

### D058 -- ( and ) as operator targets [KEEP (column-0 underflow)] [FIXED]
- Kind: behavioral
- Operation(s): `d(` `c(` `y(` `d)` `d3)` `d4)` `d99)`
- Fixture: `["One. Two.","Four. Five."]` ; `["One. Two.  Three.","Four. Five."]` ; `["One. Two.  Three.","","Four. Five."]` ; `["One. Two.  Three.","   ","Four. Five."]`
- Keys / nvi / govi:
  - `"d("` (start of file): nvi deletes the first char (`"ne. Two."`); govi does nothing. `"c(Z\x1b"`: nvi `"Zne. Two."`; govi unchanged. **Possible nvi bug.**
  - `"d3)"` (also `"d4)"`, `"d99)"`): nvi leaves `"Four. Five."`; govi leaves `""` (the Four line is gone).
  - `"jd("`: nvi leaves `"One. Two."` only; govi leaves `"One. Two."` + `"Four. Five."`. `"jy(P"` also differs.
  - With the empty middle line: `"$d)"`: nvi `"One. Two.  Three"` + `"Four. Five."`; govi leaves the empty line between. `"2Gd("` likewise. `"3Gd("`: cursor nvi (1,0), govi (0,0), and govi leaves only the first line. `"3Gy(P"` differs.
  - With the whitespace-only middle line, `"d3)"`: nvi leaves `""`/`"Four. Five."`; govi leaves `"Four. Five."` only.
  - Added 2026-12-07 (register fix agent): `d)` from column 0 on `["abc. def","x"]`: nvi deletes line 1 only (linewise; the buffer is left as `"x"`); govi deletes the text of both lines (one empty line left). Not checked against the nvi-bug review above.
- Reproduced: 3/3
- Notes: bare `(` and `)` matched in every position tried. All 134 divergences in motion's sentence sweep were operator forms. normedit saw the same family (`["One. Two.","Three."] "wd)"`, `"jd("`) but did not characterize it.
- nvi-bug review (nb2): **likely nvi bug (three separate defects); other sub-cases are nvi-correct**, confidence high for (a) and (b), medium for (c). nvi bugs: (a) at SOF v_sentenceb returns success with an empty-range motion, so d( deletes the char under the cursor; (b) --m_start.cno from 0 wraps (v_sentence.c:352), losing the whole last line at EOF and putting the whole next line in the cut buffer mid-file; (c) d\<count>) reaching EOF backs up a line because CS_EOF is treated like "ended at column 0" (contrary to vi.ref), so the last sentence is not deleted. Recommendation: needs a decision -- govi should keep doing nothing for d( at SOF and should not copy the EOF data loss; for the mid-file jd( / $d) joins, nvi's buffer result is doc-consistent and govi could match it (but with a correct cut buffer).
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** Backward `d(`/`y(` from column 0 (`jd(`, `jy(P`, `2Gd(`, `3Gd(`, `3Gy(P`): do not copy nvi's underflow. Today's nvi-bug review suggests matching nvi's mid-file buffer result (with a correct cut buffer) -- the two disagree, so ask first. Decided by: earlier session. Source: historical/GOTERM_DIVERGENCES.md #36 ("nvi's own arcane m_start.cno" quirk, not matched).
- Fixed (2026-12-07): ) as an operator target follows nvi's v_sentencef range rule: from column 0, a ) that ends on a line boundary or in column 0 is linewise, and an end in column 0 moves to the line before; from another column the range is exclusive and keeps the line break. So `$d)` joins across the empty line, `d3)` over the blank line deletes line 1 only, and `d)` on `["abc. def","x"]` deletes line 1 (the end of file falls in column 0 there, and vi.ref says to stop at the line before). Not copied (nvi bugs): an end of file in mid-line moving back a line (`d3)` to EOF; `d)` on `["abc. def","xy"]` keeps "xy" in nvi, govi deletes both lines), the last line lost by `ld)` at EOF, and the whole end line in the cut buffer. Backward d( / y( unchanged ([KEEP - ASK FIRST]). Test: engine/viops_test.go TestOpSentenceForward.
- Re-checked (research agent r3motion, 2026-12-08): all three nvi defects reproduce; `(` from column > 0 matches in every case tried (0 of 1000+). It also applies to `y(` / `c(` and in an EMPTY file (nvi: `c(X` inserts, `!(` filters; govi bells; 10 cases, not re-run at HEAD). Part (b) is worse than data loss: nvi CRASHES with SIGBUS on `d(` `y(` `c(` from column 0 of an indented line ([D378](#D378); re-run at HEAD, 3/3). Fable's view: the "ask first" can be dropped for the backward column-0 forms and the entry made a plain KEEP.
- **Decided (user, 2026-12-08):** plain KEEP for the backward column-0 forms (`d(` `y(` `c(` from column 0): nvi crashes there ([D378](#D378)); the "ask first" is dropped.
- **Changed (user, 2026-12-24):** when a backward `(` from column 0 ends on an empty line or at the start of the file, `d` `c` `y` now leave out the cursor's own line, as in nvi, which has no underflow there (`3Gd(` above matches). Test: engine/s9_test.go TestOpSentenceBackLines. The KEEP is for a motion that ends inside a line.
- Found by: motion "( and ) as operator targets / beginning-of-file quirk"; normedit Coverage (sentence-motion operator cases)

<a id="D059"></a>

### D059 -- { } treat whitespace-only lines as paragraph boundaries in nvi [FIXED]
- Kind: behavioral
- Operation(s): `{` `}` `d}`
- Fixture: `["a b","c d","   ","e f","g h"]`
- Keys: `"}"` ; `"G{"` ; `"d}"`
- nvi: `}` -> (2,0) (the `"   "` line). `G{` -> (2,0). `d}` deletes `"a b","c d"` and keeps the rest.
- govi: `}` -> (4,2) (end of file). `G{` -> (0,0). `d}` deletes everything, leaving one empty line.
- Reproduced: 3/3
- Notes: nvi `v_isempty()` treats whitespace-only lines as blank.
- Fixed (2026-12-07): `{`/`}` count text/blank transitions as nvi's v_paragraphf/v_paragraphb do, with blank meaning empty or only spaces and tabs (v_isempty); an operator's forward range ends on the line before the boundary. Test: engine/vimotion2_test.go TestParagraphNvi. Left: nvi also stops at a line starting with ^L ([D262](#D262)).
- Found by: motion "{ } as motion and target -- whitespace-only lines are paragraph boundaries in nvi"

<a id="D060"></a>

### D060 -- { } [[ ]]: nroff macros and the paragraphs/sections options are ignored by govi [FIXED]
- Kind: behavioral
- Operation(s): `{` `}` `[[` `]]` (and `(` `)` per options), with their operators; options `paragraphs` `sections`
- Fixture: `["a b",".PP","c d","","e f",".SH x","g h"]` ; options: `["a",".PP","b",".IP","c"]` ; a 20-line fixture of macro lines
- Keys: `"}"` ; `"}}"` ; `"G{"` ; `"]]"` ; `"G[["` ; `":set sections=SH paragraphs=PP\r]]"` ; `"5]]"` ; `"d]]"` ; `"Gd[["` ; options: `"}x"`, `"]]x"`, `"G{x"`, `"G[[x"`, `d}`, `d]]`, `:set para=QQ`
- nvi: stops on the macro lines. `"}"` (1,0). `"}}"` (3,0). `"G{"` (5,0). `"]]"` (5,0). `"G[["` (5,0). The macro fixture `"]]"` -> (1,0), `"5]]"` -> (6,0). `"d]]"` leaves `".SH x","g h"`. `"Gd[["` removes only `".SH x"`, cursor (5,0). User values (`para=QQ`, `sections=QQ`) take effect.
- govi: only blank lines and `{` in col 0 count: (3,0) ; (6,2) ; (3,0) ; (6,2) ; (0,0) ; (20,2) ; (20,2). `"d]]"` deletes through the end of the file; `"Gd[["` removes lines 1-5. The options have no effect.
- Reproduced: 3/3
- Notes: `[[ ]]` with `{` in col 0 and blank-line paragraphs match. The default option values display identically. The query display difference is in [D136](#D136). A form-feed section boundary was hit once (motion: `"1G3]]"` nvi (15,1) vs govi (16,9)) but not isolated.
- **Decided -- deferred -- do not fix without discussion:** Custom `paragraphs=`/`sections=` values (and the nroff-macro handling they drive) were deliberately deferred: "do NOT fix without discussion". Decided by: earlier session. Source: qa/CORNERS.md Part C #2.
- Re-checked (research agent r3motion, 2026-12-08; not re-run at HEAD): every section macro confirmed in both directions, and for `sections` = QQ, SH, empty and `H `. nvi's default `sections` is "NHSHH HUnhsh" (common/options.c:376), so `.bp` is not a section macro (it is a paragraph macro); `.sh` and `.nh` are; `.H 1`, `.H`, `.SHx` (any text after the two letters) and `.HU` count; `. SH` and `.S` do not. A one-character name like `H ` matches `.H` alone and `.H<space>text`. The note "a form-feed section boundary was hit once" can be removed: `[[ ]] { }` agree for ^L lines ([D262](#D262)); the earlier `1G3]]` difference was the end-of-file rule ([D377](#D377)).
- **Decided (user, 2026-12-09):** left for future discussion.
- **Decided (user, 2026-12-10, parked doc):** follow nvi: `{ } [[ ]]` stop at nroff paragraph and section macros, and the `paragraphs` / `sections` options change the lists.
- Fixed (2026-12-10, user: follow nvi): `{ }` stop at the macros of the paragraphs and sections options and `[[ ]]` at those of sections; the options change the lists (vi/v_paragraph.c, vi/v_section.c). A one-letter name with a space matches `.H` and `.H text`, a line named by two pairs counts twice, a macro line keeps the scan in text (`2}` can pass `}}`), and `{` past column 0 checks the cursor line (after an operator, past column 1). 1334 generated goterm cases: every remaining difference is the kept [D061](#D061) or [D518](#D518). Tests: engine/paramacro_test.go TestParagraphMacros, TestSectionMacros, TestParagraphSectionOptions, TestMacroHits.
- Found by: motion "{ } [[ ]] -- nroff macros (paragraphs/sections options) ignored by govi"; options "paragraphs/sections -- nroff macros ... are not boundaries"

<a id="D061"></a>

### D061 -- } and { at the end of the file, with counts and operators [FIXED]
- Kind: behavioral
- Operation(s): `}` `[count]}` `d}`
- Fixture: `text6` (no blank line) ; `["a b","c d","","e f","g h"]`
- Keys: `"}"` ; `"3}"` ; `"jl}"` ; `"Gd}"` ; `"2}"` ; `"4Gd}"` ; `"G$d}"`
- nvi: on text6, `}` goes to the last line, col 0, (5,0); `"Gd}"` deletes the last line linewise (5 lines remain, cursor (4,0)). On the second fixture: `"2}"` (4,0); `"Gd}"` deletes the last line (`"e f"` remains, cursor (3,0)); `"4Gd}"` leaves `"a b","c d",""`, cursor (2,0); `"G$d}"` changes nothing, cursor (4,2).
- govi: the last line's last column, (5,2) / (4,2). `"Gd}"` deletes only the characters, leaving an empty line. `"4Gd}"` leaves an extra empty line, cursor (3,0). `"G$d}"` deletes `"h"`, cursor (4,1).
- Reproduced: 3/3
- nvi-bug review (nb2): **likely nvi bug (the bare-`}` column and the characterwise-d} residue)**, confidence high. nvi bug for the bare-} column: v_paragraphf uses `len` (zeroed by the failed db_get past EOF) instead of `lastlen`, so } lands on column 0 of the last line although its own comment says historic } went to the end of the last line; the same bug leaves the last line's tail after a characterwise d} (wd} on text6 -> "alpha en"). The Gd}/G$d} parts are deliberate. Recommendation: govi keeps its current behavior for bare `}` at EOF (end of last line, as nvi's own comment intends); for `Gd}`/`4Gd}`/`G$d}` govi should match nvi.
- Fixed (2026-12-07): at the end of the file an operator from at or before the first non-blank cuts whole lines (`Gd}`, `4Gd}`; d lands on the first non-blank), and `}`/`d}` from the last character of the last line fail (`G$d}` changes nothing, bell). Kept govi (nvi bug, as the fix order says; v_paragraphf uses the zeroed `len` of the line past the end, and its comment says `}` historically went to the end of the last line): bare `}` reaching the end of the file goes to the end of the last line, and a characterwise `d}`/`c}` to the end cuts through it (`wd}` on text6 gives `"alpha "`; nvi `"alpha en"`). Test: engine/vimotion2_test.go TestParagraphNvi.
- Re-checked (research agent r3motion, 2026-12-08): `d}` / `y}` in an empty file are [D375](#D375); `d]]` / `y]]` to the end of the file are [D377](#D377).
- Found by: normmisc "} at end of file"; motion "{ } -- count / end-of-file positioning"

<a id="D062"></a>

### D062 -- d% / y% / c% over several lines: linewise promotion [FIXED]
- Kind: behavioral
- Operation(s): `d%` `y%` `c%`
- Fixture: `["if x","{","  y","}","z"]`
- Keys: `"2Gd%"` ; `"2Gy%P"`
- nvi: the whole lines `"{","  y","}"` are removed -> `"if x","z"` (linewise, because the start is at or before the first nonblank and the end is at end of line). `"2Gy%P"` pastes three lines.
- govi: characterwise: `"if x","","z"`. `"2Gy%P"` pastes `{...}` characterwise into one line.
- Reproduced: 3/3
- Notes: this family (20 cases) was the only one of 702 `%` cases that differed.
- Fixed (2026-12-07): `%` is linewise across lines when the earlier end is at or before its line's first nonblank and only blanks follow the later end (vi/v_match.c). `2Gd%` gives "if x","z", and `2Gy%P` pastes three lines. Test: engine/opcol0_test.go TestMatchWholeLines.
- Found by: motion "d% / y% / c% over several lines (linewise promotion)"

<a id="D063"></a>

### D063 -- After a failed t/T, ; and , repeat with the wrong direction or type [KEEP]
- Kind: behavioral
- Operation(s): `t` `T` followed by `;` `,`
- Fixture: `f1`
- Keys: `"2tb;"` ; `"$ta,"` ; `"3t.;"`
- nvi: (0,6) [`;` acts as a plain `f`] ; (0,16) ; (0,17)
- govi: (0,5) ; (0,17) ; (0,16)
- Reproduced: 3/3
- Notes: nvi's `v_chf` sets `csearchdir=fSEARCH` before searching, so a failed `t`/`T` leaves `f`/`F` as the repeat type.
- nvi-bug review (nb2): **likely nvi bug**, confidence medium-high. nvi bug: v_cht/v_chT delegate to v_chf/v_chF, which set csearchdir to f/F before searching; on failure t/T return before restoring t/T, so ; and , then repeat an f/F search. vi.ref defines ; as repeating the last f/F/t/T. Recommendation: govi keeps its current behavior.
- Tagged [KEEP] 2026-12-09: in the nvi-bug group as "keep govi" (the review found an nvi bug); heading was untagged.
- Found by: motion "t/T failure then ; and , -- direction state"

<a id="D064"></a>

### D064 -- T when the target character is right next to the cursor [KEEP]
- Kind: behavioral
- Operation(s): `T` as a target (`dT` `cT` `yT`) and `;` after `T`
- Fixture: `["hello world"]` ; `["hello"]`
- Keys: `"$dTl"` ; `"$cTlX\x1b"` ; `"$yTlP"` ; `"$Tld;"` ; `"$dTl"` on `"hello"`
- nvi: `"hello wor"` ; `"hello worX"` ; `"hello worlldd"` ; `"hello wor"` ; `"hel"`
- govi: no change (`T` fails) ; `"hello worlXd"` ; unchanged ; unchanged ; `"hello"`
- Reproduced: 3/3
- Notes: resolved conflict (recheck 3/3, burst and steps): only operator + `T` with the target immediately left of the cursor diverges (`dTl`, `cTl`, `yTl`, and `;` after them). Bare `Tl`, `dTo` (not adjacent), `d2Tl`, and `dtl` match. motion's sweep (1579 cases) never placed the cursor right after the target.
- nvi-bug review (nb2): **likely nvi bug**, confidence high. nvi bug: for an adjacent target v_chT ends with m_stop == cursor and m_start == cursor-1, so dT/cT/yT act on [target, cursor] and delete the T target itself; bare $Tl shows the motion is empty. Not a "skip". Recommendation: govi keeps its current behavior (no change, or an error).
- Tagged [KEEP] 2026-12-09: in the nvi-bug group as "keep govi" (the review found an nvi bug); heading was untagged.
- Found by: normedit "dT / cT / yT / ;-after-T -- T when cursor is already adjacent to the target char"

<a id="D065"></a>

### D065 -- Line motions with a count past the buffer: nvi fails, govi clamps (bare and with operators) [FIXED except H/L] [DECIDED 2026-12-09: follow nvi (H/L)] [FIXED (H/L)]
- Kind: behavioral
- Operation(s): `j` `k` `+` `-` `_` `$` `H` `L` `^N` `^P` `^J` `^M` with counts; `d` `y` `c` `>` `<` with these targets
- Fixture: `["ab","cd","ef"]` ; `f1` ; `["a b","c d","e f"]` ; `numbered 100` ; a 6-line file ; a 10-row screen
- Keys (bare): `"99j"` `"3j"` `"j3k"` `"$-"` `"l3+"` `"l99_"` `"l3\r"` `"l99$"` `"l4H"` `"l4L"` (10-row screen: `"11H"` `"10L"`) ; `"100j"` `"j150j"` `"10G50k"` `"50H"` `"24H"` ; `"9H"` on 6 lines
- Keys (operators): `"dk"` (line 0) `"Gdj"` `"jd5j"` `"jd5k"` `"jy5jP"` `"ykP"` `"GcjX\x1b"` `"j>5j"` `"j>j"` (last line) ; `"5Gd100k"` `"d150j"` `"d100j"` `"dH24"` ; `"d3j"` `"d2k"` `"jd3j"`
- nvi: the motion fails (bell); cursor and text are unchanged, and any pending operator is cancelled. `3j` on exactly 3 lines also fails. After a failed `y`, `P` says "The default buffer is empty".
- govi: clamps: `j` goes to the last line and `k` to line 1; `"9H"` on 6 lines goes to line 6. Operators act on the clamped range: `dk` on line 0 deletes line 0; `Gdj` deletes the last line; `d5j` deletes to the end; **`d150j`/`d100j` delete everything to the end of the file (all 100 lines)**; `5Gd100k` deletes lines 1-5; `y5j` yanks; `cj` on the last line changes it; `>5j` shifts. `"jd3j"` cursor nvi (1,0) vs govi (0,0).
- Reproduced: 3/3
- Notes: `"99j"` to exactly the last line and `"23H"` match. `L`/`M` with big counts match (normmisc). `dd`/`yy`/`>>`/`cc` counts past the end are not errors in nvi and match. The govi-only message is [D200](#D200).
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** Counts on `H`/`L` past the screen clamp in govi where nvi errors; the departure is recorded in a code comment without a reason. Only H/L; `j`/`k`/`+`/`-`/`d150j` etc. were not decided (and are in Most serious). Decided by: earlier session. Source: engine/vimotion.go:187.
- Fixed (2026-12-07): `j k + - ^J ^M ^N ^P $ _` (bare and as operator targets) fail past either end like nvi's v_down/v_up: no change, operator cancelled, bell (verbose: nvi's v_eof/v_sof text). `d150j`/`d100j`/`5Gd100k` leave all lines. `^J ^N ^P` now go through j/k, which also fixed `d^N`, `Gd^P`, `y^J`. **H and L are unchanged (still clamp)** per the decision below. Leftovers: `d99j` lacks nvi's "100 lines deleted" ([D191](#D191)). Tests: engine/vicount_test.go.
- **Decided (user, 2026-12-09):** follow nvi for `H` / `L` too.
- Fixed (2026-12-09, user: follow nvi for H / L too): `H` and `L` with a count past the screen, or past the end of the file on it, fail with the bell and no movement, bare or with an operator (already so before this change; the stale code comment is corrected). Left: [D475](#D475). Tests: engine/hlcount_test.go TestHLCountFailsLikeNvi, engine/bells_test.go TestHLCountPastScreen.
- Found by: normmisc "j / k / H count past the end -- govi clamps, nvi fails"; motion "count too large on j k + - ^N ^P _ $ H L, and counted ^J/^M"; normedit "d/y/c/>/< with j k and counts past the buffer -- nvi fails, govi clamps"

<a id="D066"></a>

### D066 -- First-nonblank motions on a whitespace-only line [FIXED]
- Kind: behavioral
- Operation(s): `_` `+` `-` `^M` `G` `d_` `D`
- Fixture: `["ab","   ","ef"]`
- Keys: `"+"` ; `"j_"` ; `"G-"` ; `"2G"` ; `"2Gd_"` ; `"2GD"`
- nvi: cursor (1,2) (on the last blank); after `d_`/`D`, (1,1)
- govi: (1,0); (1,0)
- Reproduced: 3/3
- Notes: `^` itself matches.
- Note (2026-12-07): the same rule shows in two more places: the cursor at startup on an all-blank first line (`["   ",...]`: nvi (0,2), govi (0,0)), and after `dd`/`dG` or a whole-line `d}` that lands on a line of only blanks (`["a","  ","b"]` `Gdd`: nvi (1,1), govi (1,0)).
- Fixed (2026-12-07) for the motions: + - _ G `<Enter>` ' and a search line offset, a bare :N, z, and the startup cursor use nvi's nonblank() (nviNonblank), so on an all-blank line they stop on the last blank; 2GD now matches. Left (operator code): `2Gd_` (d_ keeps the cursor column in nvi; `jlld_` also gives nvi (1,1), govi (1,0)) and dd / dG / d} landing on an all-blank line (`Gdd`: nvi (1,1), govi (1,0)). Ex commands that still use govi's firstNonBlank (:>, :r, !, :s, :g, :tag) are untested on all-blank lines. Test: engine/nonblank_test.go TestNonblankAllBlankLine. (`2Gd_`, `jlld_` and `Gdd` done since: match nvi, 2026-12-29.)
- Fixed (2026-12-07), the rest: d_ keeps the sticky column, and dd / dG / d} landing on a line of only blanks put the cursor on its last blank (operator-cursor fix). Test: engine/opcursor_test.go TestLinewiseYankDeleteCursor.
- Found by: motion "first non-blank motions on a whitespace-only line"

<a id="D067"></a>

### D067 -- | with a count that lands inside a tab [FIXED]
- Kind: behavioral
- Operation(s): `[count]|`
- Fixture: `f1` (line 1 starts with a tab)
- Keys: `"j3|"` ; `"j5|"` ; `"j2|"` ; `"3j2|jk"`
- nvi: (1,7) (on the tab) in each case
- govi: (1,9) ; (1,11) ; (1,8)
- Reproduced: 3/3
- Notes: govi appears to use the character index instead of the screen column, both for `|` and for the sticky column afterwards.
- Fixed (2026-12-07): the count of `|` is a screen column, as in nvi's v_ncol and vs_colpos, so a column inside a tab lands on the tab and the sticky column is the tab's. As a motion it fails when the cursor would not move. Test: engine/vimisc_test.go TestBarScreenColumn.
- Found by: motion "| with a count that lands inside a tab"

<a id="D068"></a>

### D068 -- ' and `` ` `` with a count; the initial '' mark; ``` d`` ``` ranges [FIXED]
- Kind: behavioral
- Operation(s): `'` `` ` `` `''` ``` `` ```
- Fixture: `f1`
- Keys: `"ma3'a"` ; ``"maj3`a"`` ; `"ma99'a"` ; `"d''"` ; `"Gd''"` ; `"y''P"` ; ``` "5G3Gd``" ``` ; ``` "5G3G$d``" ``` ; ``` "5G3Gy``P" ``` ; `"4j6lmaG6ly'a"`
- nvi: `'` rejects a count, and the following `a` enters append mode: cursor (0,1); ``"maj3`a"`` -> (1,8). There is an initial previous-context mark on line 1, so `"d''"` deletes line 1 and `"Gd''"` deletes all 9 lines. ``` "5G3G$d``" ``` cursor (2,24). `"4j6lmaG6ly'a"` cursor (3,0).
- govi: accepts the count: (0,0) ; (0,0). `"d''"`/`"Gd''"` do nothing. ``` "5G3Gd``" ``` leaves an extra blank line. ``` "5G3G$d``" ``` cursor (2,0). `"4j6lmaG6ly'a"` cursor (3,2).
- Reproduced: 3/3
- Note (2026-12-07, D069 fix): the ``` d`` ``` extra line is fixed. ``` 5G3G$d`` ``` now differs only in the cursor: nvi (2,24) keeps the `$` column, govi (2,0).
- Note (2026-12-07): the `y'a` cursor matched already; its sticky-column case `j6lma4jy'a` was wrong and is fixed with [D005](#D005).
- Fixed (2026-12-07): a loaded non-empty file gets the previous-context mark at the cursor (nvi file_cinit), also after a -c / + command, :e, :n, :e # and in a new split screen, so `d''` right after startup deletes line 1. The counted ' / `` ` `` cases, ``` d`` ``` and the y'a cursor already matched. Test: engine/viops_test.go TestInitialPrevContextMark.
- Found by: motion "' and `` ` `` with count, and initial '' mark"

<a id="D069"></a>

### D069 -- `` d` `` to a col-0 mark: nvi makes it linewise, govi leaves an empty line [FIXED]
- Kind: behavioral
- Operation(s): `` d` ``
- Fixture: `["a b", "  c d", "e f"]` ; normedit's indented fixture
- Keys: ``"majjd`a"`` ; ``"jjwmakkd`a"``
- nvi: `"e f"` (lines 0-1 deleted entirely)
- govi: `["", "e f"]`
- Reproduced: 3/3
- Notes: in nvi, an exclusive motion that ends at col 0 is backed up to the end of the previous line, and if the start is at or before the first nonblank, it becomes linewise. Marks at col > 0 match.
- Fixed (2026-12-07): the `` ` `` motion is a promote motion (vi/v_mark.c bmark): a `` ` `` to a column-0 mark is backed up to the end of the previous line and is linewise when the start is at or before the first nonblank (nvi nonblank()). `` majjd`a `` gives "e f". This also fixes D068's ``` d`` ``` case. Test: engine/opcol0_test.go TestOpMarkColumn0.
- Found by: normedit "`` d` `` mark (exclusive, ends at col 0) -- nvi makes it linewise, govi leaves an empty line"

<a id="D070"></a>

### D070 -- Screen position after an operator with H / L [FIXED]
- Kind: behavioral
- Operation(s): `dH` `dL` (screen display afterwards)
- Fixture: 30 lines `"line N text"`, 10x40 screen
- Keys: `"GdH"` ; `"GdHx"` ; the `"dL"` family
- nvi: both editors delete lines 22-30; nvi then shows lines 13-21, cursor (8,0).
- govi: shows line 21 at the top, cursor (0,0).
- Reproduced: 3/3 (from motion's 1710-case sweep, re-run once)
- Notes: bare `H`, `M`, `L`, `G`, and counts within the screen match.
- Fixed (2026-12-08): the screen and cursor after GdH, Gd3H, GdM, 15GdL, dL match nvi (2 runs); only the report message differs ([D191](#D191)). Test: engine/bells_test.go TestHLCountPastScreen.
- Found by: motion "H M L / G scrolling after operator"

## 5. Ex addresses and line-editing commands

<a id="D071"></a>

### D071 -- A single line of ex output goes through the "+=+=" overlay and "Press any key" [FIXED]
- Kind: behavioral
- Operation(s): `:p` `:nu` `:l` `:#` (one line), `:!cmd` output, and `:p` after `:s` + `^C`
- Fixture: `f5` (also `["hello"]`, any file)
- Keys: `":3p\r"` (also `":p"`, `":1p"`, `":nu"`, `":/c3/p"`, `":'ap"`, `":+p"`) ; `":!echo hi\r"`
- nvi: the single printed line (`"c3"`) appears on the status row with no prompt, cursor on line 3 col 0. `:!echo hi` prints `"hi"` in the body with the "Press any key to continue [: to enter more ex commands]:" line below it, cursor (2,57).
- govi: shows the `+=+=+=+` divider, the line, and "Press any key to continue [: to enter more ex commands]:" even for one line of `:p`; the cursor waits on the prompt row at (23,79). After `:s/foo/X/^C`, `:p` also uses the overlay (modesearch).
- Reproduced: 3/3
- Notes: govi `engine/exmode.go presentExLines` always appends to pendingOutput in vi mode. Output of 2+ lines uses the overlay in both and matches. `:=` is fine. The prompt cursor column is in [D197](#D197).
- Correction from the re-check of earlier documents (section 12): Notes say output of 2+ lines "uses the overlay in both and matches". That holds only up to 22 lines on a 24-row screen ([D215](#D215)).
- Fixed (2026-12-07): ex output and messages share one path, a port of nvi vi/vs_msg.c (engine/msgarea.go). One line goes on the status row. More lines scroll up over the text with the +=+=+ divider, waiting 'Press any key to continue [q to quit]' per screenful. At the end, the prompt is '[: to enter more ex commands]', or 'Press any key to continue:' after a file or screen switch. ':' continues below the output. Long messages are split and joined with '; ' as in vs_msg, and the file-switch status is cut from the front (MSTAT_TRUNCATE). :wn shows both messages. Left: trailing periods (D192); :wn shows the new file behind the messages. Tests: engine/outputoverlay_test.go (TestExOutput*, TestLongMessageIsSplit, TestWriteNextShowsBothMessages, TestSeveralMessages, TestStatusLineIsCut, TestPendingOutputColonOnLastPage).
- Period (2026-12-08): the "Left: trailing periods (D192)" note above is done ([D192](#D192)).
- Found by: exedit "p / nu / l / # -- one-line ex print goes through the \"+=+=\" overlay"; normmisc "single-line ex output (:p) and shell output use the overlay in govi"; modesearch "^C at a / or : prompt"

<a id="D072"></a>

### D072 -- Ex print of control characters and tabs [FIXED]
- Kind: behavioral
- Operation(s): `:p` (with `ts`, `list`)
- Fixture: `["x\x01y\x1bz\x7f"]` ; `["a\tb\t\tc"]`
- Keys: `":p\r"` ; `":set ts=3\r:p\r"` ; `":set list\r:p\r"`
- nvi: one line on the status row, control characters shown as `^A ^[ ^?`, tabs expanded using tabstop (`"a  b     c"` with ts=3). With `list`, no `$`.
- govi: prints the raw control characters (they render as spaces) through the multi-line overlay; tabs are not expanded to ts; with `list` it prints `$`.
- Reproduced: 3/3
- nvi-bug review (nb2): **likely nvi bug**, confidence medium-high. with list set nvi's :p shows ^I but omits the `$` (O_LIST is applied in ex_prchars but the `$` test in ex_ldisplay uses only the command flags); vi.ref says list marks line ends with `$`. Recommendation: govi keeps printing the `$` with list set (doc + POSIX); it should still adopt nvi's ^I / control-character escaping.
- Fixed (2026-12-08): ex print follows nvi's ex_prchars: tabs expand to the tabstop, stopping at the last column; control characters print as ^X / \xNN / ^?; lines wider than the screen break at the screen width; `-e -s` output matches at 80 columns. govi keeps `$` with `list` (nvi bug, kept). Test: engine/exprint_test.go TestExPrintTabsAndControls, TestExPrintWrapsAtScreenWidth.
- Found by: options "ex print of control characters / tabs (option-dependent display)"

<a id="D073"></a>

### D073 -- :z is not implemented in govi [FIXED]
- Kind: behavioral
- Operation(s): `:z` (all forms)
- Fixture: `f5` / `f8`
- Keys: `":z\r"` `":2z\r"` `":3z-\r"` `":3z.\r"` `":3z+\r"` `":3z^\r"` `":3z=\r"` `":3z3 #\r"` `":$z\r"`
- nvi: prints a window of lines in the overlay. The `=` form prints separator rows of `-`. Counts and the `#`/`l` flags are honored. After the overlay is dismissed, the cursor is on the last printed line (`":2z"` on f8 -> line 8). `:0z` -> "The z command doesn't permit an address of 0".
- govi: "The z command is unknown"; the cursor is unchanged. Also unknown inside `:g`.
- Reproduced: all runs (vi + batch)
- **Decided -- deferred -- do not fix without discussion:** `:z` was deliberately deferred: "do NOT fix without discussion". Decided by: earlier session. Source: qa/CORNERS.md Part C #7.
- **Decided (user, 2026-12-09):** implement nvi's `:z` (low importance).
- Fixed (2026-12-09, user: implement nvi's `:z`): `:[line] z [-|.|+|^|=] [count] [flags]` as nvi's ex_z.c: the window is `window - 1` lines unless a count is given; with no type and no address the window starts after the current line; `.` and `=` show (count-1)/2 lines either side and `z.` sets `''`; `=` prints hyphen lines around the line and leaves the cursor on it; otherwise the cursor goes to the last line printed, at column 0. Unsigned 32-bit arithmetic as in nvi (`z.0` prints the whole file, a count past 2^32 wraps); more than one type character means no type; in ex mode `# l p` print the current line again, except after `=` (nvi's E_CLRFLAG test). From vi the lines go to the overlay. `z` sits in nvi's table order; the argument is checked before the address (`:0z x` is the usage error). Not copied: nvi's current line 0 after `:1z0` (in vi "unable to retrieve line 0"), as for [D080](#D080). Left: `:0z!` gives the address error first ([D486](#D486)); [D488](#D488), [D489](#D489). Tests: engine/exz_test.go TestExZForms, TestExZVi, TestExZDashesNarrow; conformance z-types, z-flags, z-counts, z-number. (`:0z!` done since: matches nvi, 2026-12-29.)
- Found by: exedit "z -- command not implemented at all"; options Coverage (window)

<a id="D074"></a>

### D074 -- :ka (mark name attached to the command) is not accepted [FIXED]
- Kind: behavioral
- Operation(s): `:k`
- Fixture: `text6` ; `f5`
- Keys: `":3ka\r'a"` ; `"4G:ka\r1G'a"` ; `":4ka|2\r'a"` ; `":2ka\r:'ap\r"` ; `":2k\r"` ; `":2k ab\r"`
- nvi: `:ka` is `k a`; `'a` returns to the marked line (cursor (2,0)/(3,0)), and `:'ap` prints line 2. `:2k` -> "Usage: [line] k key". `:2k ab` -> "Mark names must be a single character".
- govi: `:2ka` -> "The ka command is unknown" (batch) or a bell (vi); the mark is not set and `'a` fails. `:2k` and `:2k ab` -> "Usage: mark \<character>" (cosmetic).
- Reproduced: 3/3 (vi + batch)
- Notes: `:3k a`, `:mark a`, and `:ma a` match.
- Fixed (2026-12-07): `:ka` is `:k a` (nvi's ex_cmd special case); `:2k` is "Usage: [line] k key" and `:2k ab` "Mark names must be a single character". Tests: engine/undoaddr_test.go TestExMarkNameAttached; conformance mark-k-attached.
- Found by: normmisc ":k -- mark name attached to the command"; exedit "k / mark -- \"ka\" (no space) not accepted"

<a id="D075"></a>

### D075 -- An unset mark used as an ex address silently resolves to a real line [FIXED]
- Kind: behavioral
- Operation(s): `'x` addresses
- Fixture: `fq`
- Keys: `":'ad\r"` (mark never set) ; `":'ap\r"`
- nvi: error "Mark a: not set"; nothing changes.
- govi: no error: **`:'ad` deletes line 1** (`"aa foo"` gone, no message); `:'ap` prints line 1.
- Reproduced: all runs (vi + batch)
- Fixed (2026-12-07): the ex address parser reports "Mark a: not set" / "Mark a: the line was deleted" (nvi mark_get) and the command does not run (engine/ex.go, new `Deleted()` in engine/mark/mark.go). Probes match apart from the trailing period ([D192](#D192)). Not changed: `:t'a`/`:m'a` message ([D249](#D249)), bare `:'` ([D250](#D250)). Test: TestExMarkAddressUnset.
- Period (2026-12-08): "Mark a: not set." now ends in a period in vi, as in nvi ([D192](#D192)).
- Found by: exedit "k / mark -- ... unset mark used as an address silently resolves to a real line"

<a id="D076"></a>

### D076 -- :N to the current line keeps the column in nvi [FIXED]
- Kind: behavioral
- Operation(s): `:N`, `:.`, `:+0` from vi
- Fixture: `["alpha beta","  gamma delta","three",...]`
- Keys: `"jllll:2\r"` ; `"j$:2\r"` ; `"j$:.\r"` ; `"j$:+0\r"` ; `"ll:1\r"`
- nvi: the cursor does not move when the address is the current line: (1,4), (1,12), (1,12), (1,12), (0,2).
- govi: moves to the first nonblank: (1,2), (1,2), (1,2), (1,2), (0,0).
- Reproduced: 3/3
- Notes: going to a different line matches.
- Fixed (2026-12-07): a bare address moves the cursor only when the line changes, and then to the first nonblank (nvi ex.c, "IF THE LINE CHANGES"); `:2;` on line 2 gives column 0, as in nvi. Test: engine/nonblank_test.go TestColonAddressCurrentLine.
- Found by: normmisc ": (ex) -- `:N` to the current line keeps the column in nvi"

<a id="D077"></a>

### D077 -- A /RE/ address starts searching at the cursor column, so a later match on the current line counts [KEEP]
- Kind: behavioral
- Operation(s): `/RE/` addresses
- Fixture: `fq` ; options: its own fixture with `FOO` on line 1
- Keys: `"3G:/foo/d\r"` ; batch `"3p\n/foo/p"` ; `"3G:3;/foo/d\r"` ; `"1G:/bar/;+1d\r"` ; `":/foo/,/bar/d\r"` ; options: `":/FOO/"`, `":set ic\r:/FOO/p\r"`
- nvi: line 3 `"cc foo bar"`, cursor col 0 -> `/foo/` finds line 3 itself and deletes it. `3;/foo/d` deletes 3..3. `/bar/;+1d` deletes 1..2. `/foo/,/bar/d` deletes 3..3. options: the cursor stays at (0,0); `:/FOO/p` prints line 1.
- govi: searches from the next line: deletes `"ee foo"` (line 5); 3..5; 2..3; "The second address is smaller than the first". options: (2,0); prints line 3.
- Reproduced: 3/3
- Notes: `?RE?` backward searches matched in every case tried.
- nvi-bug review (nb2): **likely nvi bug**, confidence medium-high. likely nvi bug: the address search starts at the cursor column (ex.c:1916), so whether the current line matches depends on the match column ("b foo" on the current line is found, "foo b" is skipped); exref and POSIX describe the next line containing the RE. Recommendation: govi keeps its current behavior (search from the next line, as POSIX and exref say); long-standing in nvi (since at least 1993).
- **Decided (user, 2026-12-10, parked doc):** keep govi (nvi bug): a `/RE/` address starts at the next line, as POSIX and nvi's own ex reference say.
- Found by: exedit "ex address search -- /RE/ begins at the cursor column"; options Coverage (iclower/ignorecase note)

<a id="D078"></a>

### D078 -- A missing address before or after , and ; [FIXED]
- Kind: behavioral
- Operation(s): address separators `,` `;`
- Fixture: `f5` / `fq`
- Keys: vi `":2\r:,d\r"` `":2\r:;d\r"` `":2\r:,$d\r"` `":2\r:;$d\r"` `":2\r:,+1d\r"` `":2\r:2,;d\r"` `":2\r:1,,d\r"` ; batch `"2p\n,p"` `",3p"` `",$p"` `"%;p"` `"2,4;p"`
- nvi: a missing address defaults to the current line: `,d` deletes the current line, `,$d` deletes `.` through `$`, `,+1d` deletes `.` and the next line, `2,;p` prints 2, `%;p` prints the last line, `2,4;p` prints only line 4.
- govi: `,d`, `;d`, and `,+1d` do nothing (no error, no change). `,$d` deletes the whole buffer (from line 1) in vi. `:2,;d` deletes a different range. `,3p` (cursor on line 1) prints nothing in batch. `2,4;p` prints 2..4.
- Reproduced: 2/2 (vi); batch deterministic
- Fixed (2026-12-07): the range parser is a port of nvi's ex_range (exParser.parseRange in engine/ex.go): `%`, addresses and `,`/`;` can come in any order; an address missing on either side of a separator is the current line; extra addresses drop off the front; `;` makes the address before it current, for the addresses after it and for the cursor, which moves to that line and column even when the command then fails (nvi sets sp->lno/sp->cno; search addresses now return the match column). Every repro matches nvi in vi, ex and batch. Left: bare `:2;` in vi goes to the first nonblank where nvi stays at column 0 ([D076](#D076)); the combinations in [D079](#D079) are still accepted. Tests: engine/exrange_test.go; conformance TestExBatchBinaryConformance range-* cases. (`:2;` done since: matches nvi, 2026-12-29.)
- Found by: exedit "addresses -- missing first/second address around , and ;"

<a id="D079"></a>

### D079 -- Adjacent or combined addresses are not rejected [FIXED]
- Kind: behavioral
- Operation(s): address parsing
- Fixture: `f5` / `fq`
- Keys: `":.1d"` (cursor on line 2) `":$$d"` `":1$p"` `":$1p"` `":%-1p"` `":%+1p"` `":%1p"` `":1/foo/p"` `":..p"` ; batch `"3 + 1p"`
- nvi: `.1` == `.+1` (deletes line 3). `$$`, `1$`, `%1`, `%-1`, `%+1`, `1/foo/`, and `..` -> "Illegal address combination". `$1` -> "Illegal address: only N lines in the file". `3 + 1p` -> line 5.
- govi: `.1d` deletes the current line (ignores the 1). The others are accepted silently (`$$d` deletes the last line, `%-1p` prints the whole file). `3 + 1p` -> line 4.
- Reproduced: all runs (vi + batch)
- Fixed (2026-12-07): ex addresses are parsed as nvi's ex_line: any number of +, -, ^ and number offsets, all additive (`.1` is `.+1`; `3 + 1` is 5), and an address or % right after another is "Illegal address combination". Left: the `\/` and `\?` addresses are not supported. Tests: engine/undoaddr_test.go TestExAddressCombinations; conformance addr-offsets.
- Found by: exedit "addresses -- adjacent/combined addresses not rejected"

<a id="D080"></a>

### D080 -- Addresses and counts beyond the end of the file, or 0: t/m/co accept them, counts handled differently [FIXED]
- Kind: behavioral
- Operation(s): `:t` `:m` `:co` destinations; counts on `ya` `d` `>` `p` `s`; address 0
- Fixture: `fq` (6 lines) ; `f5`
- Keys: `":1t9"` `":1t7"` `":1m7"` `":1,2m$+1"` `":1,2co9"` ; `":ya 9\r:pu\r"` `":2ya 9\r:$pu\r"` ; `":2d 9"` `":2>9"` `":2p 10"` ; `":5s/o/0/ 2"` `":2,3s/foo/X/ 5"` ; `":0g/o/p"` `":0mark a"` `":0@a"` `":0r /dev/null"` `":0s/o/0/"` ; `":--p"`
- nvi: `:1t7` etc. -> "Illegal address: only 6 lines in the file", buffer unchanged. A count beyond the end clamps for `ya` (`:ya 9` yanks 1..6, and `:pu` reports "6 lines added") and for `s`. For `d`/`>` it errors "Error: unable to retrieve line 7". Address 0 where it is not allowed -> "The X command doesn't permit an address of 0". `--p` -> "Reference to a line number less than 0".
- govi: `:1t7`/`:1t9`/`:1m7`/`:1,2co9` silently copy or move to the end of the file (buffer changed, no message). `:6p`, `:2d 9`, `:2>9`, `:2p 10` -> "Invalid address". `:ya 9` fails, so `:pu` says "The buffer is empty". `:5s/o/0/ 2` and `:2,3s/foo/X/ 5` error with no substitution. `:0g`, `:0mark`, `:0@a`, and `:0r` are accepted. `:0s` and `--p` -> "Invalid address".
- Reproduced: 3/3 (vi), batch
- Notes: the error texts alone are cosmetic; the behavioral part is the t/m/co acceptance and the count handling.
- nvi-bug review (nb2): **likely nvi bug (only the one-address-plus-count sub-case)**, confidence high. nvi bug for `:2d 9` / `:2>9` / `:2ya 9`: ex.c's past-EOF clamp (whose comment says counts past EOF must succeed) only runs when addrcnt == 2, and a 2004 change stopped setting addrcnt = 2 for one-address commands, so these fail with an internal "unable to retrieve line 7" while `d 9` and `4,5d 9` clamp. Recommendation: needs a decision -- nvi's stated intent (clamp) is what govi should do for all address forms; neither the nvi internal error nor govi's "Invalid address" is right. At minimum govi should not copy "unable to retrieve line N".
- Note (2026-12-07, D100 fix): on an empty file, `:%s/x/y/`, `:0s/x/y/`, `:0&` and `:0~` say "Invalid address"; nvi says "No match found" or "No previous regular expression".
- Fixed (2026-12-07): addresses past the end are "Illegal address: only N lines in the file", and 0 where it is not allowed is "The X command doesn't permit an address of 0" (nvi addr_verify); t / co / m destinations must exist or be 0; counts past the end clamp; :s counts clamp; `--p` is "Reference to a line number less than 0". Not copied (nvi-bug review; the user may decide otherwise): with one address and a count past the end (`:2d 9`, `:2>9`, `:2ya 9`, `:2p 10`) nvi fails with "unable to retrieve line 7"; govi clamps, as nvi does for `:d 9` and `:4,5d 9`. Left: `:0,2d 3` errors on the 0 (nvi uses the count and ignores the 0). Tests: engine/undoaddr_test.go TestExAddressPastEnd; conformance count-past-end, subst-zero. (Left part done since: matches nvi, 2026-12-29.)
- Found by: exedit "addresses beyond EOF / 0 -- error text and accepted destinations"

<a id="D081"></a>

### D081 -- Ex ^D (scroll) does nothing in govi, and leaves ex mode [FIXED]
- Kind: behavioral
- Operation(s): ex `^D`
- Fixture: `f8` ; `numbered 5` ; `a.txt`
- Keys: from vi: `":\x04\r"`, also after `":2\r"` ; in ex mode: `"Q"` then `"\x04"`
- nvi: prints a screenful of lines starting after the current line (in the overlay from vi; in ex mode it stays in ex), and the cursor moves to the last line printed.
- govi: from vi, nothing happens. In ex mode, `^D` leaves ex mode and returns to vi.
- Reproduced: 2/2 (vi `:^D`); 3/3 (Q mode)
- **Decided -- deferred -- do not fix without discussion:** Ex-mode `^D` scroll was deliberately deferred: "do NOT fix without discussion". Decided by: earlier session. Source: qa/CORNERS.md Part C #6.
- Found (2026-12-08, D325 fix agent): on a tty, Q mode reads in canonical mode; a ^D at the start of the line is a 0-length read that cl_read turns into VEOF, and ex_txt applies the script rule (a leading ^D is the scroll command, a mid-line ^D is dropped). With !G_SCRIPTED, ex_cmd's E_NRSEP case calls scr_ex_adjust(EX_TERM_SCROLL), which moves up over the newline and erases the ":" prompt, so the scroll output starts on the prompt's row and nvi stays in ex mode. govi's Q mode still leaves for vi on ^D.
- Re-checked (2026-12-09, goterm, 12x40, 30 lines, HEAD d51e539): matches nvi. From vi, `:2` then `:^D` shows lines 3-7 in the overlay in both; in Q mode, `2` then `^D` prints lines 2-7 and stays at the `:` prompt in both. Fixed earlier by 43d3984 (engine ExScroll, the line host's ^D); the entry had not been updated.
- Found by: exedit "^D (ex scroll) -- no-op in govi"; normmisc "Q / ^\\ (ex mode) -- screen layout of ex mode" (Notes); modesearch "ex mode `:e file` / `vi file` / ^D"

<a id="D082"></a>

### D082 -- :ya / :d with an uppercase buffer replace instead of appending; a count after the buffer name is ignored [FIXED]
- Kind: behavioral
- Operation(s): `:d` `:ya` `:g` with buffers
- Fixture: `fq` / `f5`
- Keys: `":2d a\r:3d A\r:$pu a\r"` ; `":2ya a\r:3ya A\r:$pu a\r"` ; `":g/e/d A\r:$pu A\r"` ; `":2d a 2\r:$pu a\r"` ; `":2ya a 2\r:$pu a\r"` ; `":2d 2 a"`
- nvi: `A` appends (buffer a has two lines, and `:$pu a` puts both). `d a 2` deletes or yanks 2 lines. `:g/e/ya A` accumulates every line. `:2d 2 a` -> usage error.
- govi: `A` overwrites (only the last line is left). The count after the buffer name is ignored (1 line). `:2d 2 a` is accepted.
- Reproduced: 3/3 (vi), batch
- Added from the re-check of earlier documents (section 12): `":ya A\r:2ya A\rG\"ap"` -> govi "Buffer a is empty" (the ex append form also loses the buffer for vi); nvi puts both lines. Also `":ya a\r:2ya A\rG:pu a\r"`, `":d A\r:d A\r:pu a\r"`, `":1y A\r:2y A\r:$pu a\r"` (corr, NVI_CORRECTNESS_REVIEW #12, 3/3).
- Fixed (2026-12-07): :d, :ya and :pu parse their buffer argument as nvi's ex/ex.c "b" syntax does (any non-digit; + - ^ # are flags for :d); :d and :ya then take a count and :d its flags. Leftover text gives nvi's usage error and a zero count "Count may not be zero". `A` appends, so `:g/pat/ya A` collects every line and vi `"ap` sees it. The cursor after :pu is still [D083](#D083). Test: engine/registers_test.go TestExBufferAndCount.
- Found by: exedit "ya / d with uppercase buffer (append) -- replaces instead of appending; count after buffer ignored"

<a id="D083"></a>

### D083 -- :pu leaves the cursor on the last put line (nvi: the first) [FIXED (:pu!)]
- Kind: behavioral
- Operation(s): `:pu`
- Fixture: `f8`
- Keys: `":2,3ya\r:$pu\r"` ; `":2,3ya\r:0pu\r"` ; `":2,3ya\r:2pu\r"` ; `":2,3d\r:pu\r"` ; `":2,4d a\r:$pu a\r"` ; `":2,3ya x\r:pu x\r"` ; `":pu!\r"`
- nvi: the cursor is on the first inserted line (`:0pu` -> line 1; `:$pu` -> line 9). `:pu!` -> usage error.
- govi: the last inserted line (line 2 / line 10). `:pu!` is accepted.
- Reproduced: 3/3
- Notes: the buffer contents match. Error text: "The default buffer is empty" / "Buffer a is empty" vs govi "The buffer is empty" ([D202](#D202)). Compare [D018](#D018).
- nvi-bug review (nb2): **possibly nvi bug**, confidence medium. POSIX says :put leaves the current line on the last line put; nvi reuses vi p's first-line rule (common/put.c). govi matches POSIX here. Recommendation: needs a decision (POSIX vs oracle); low impact.
- Correction from the re-check of earlier documents (section 12): Notes say "the buffer contents match". True only for linewise buffers ([D214](#D214)).
- Fixed (2026-12-07), the `:pu!` part: :put has syntax "b" with no force flag (ex_cmd.c), so `!` is the buffer name ("Buffer ! is empty"); :pu's empty-buffer messages are nvi's. Test: TestExPutBangIsBuffer. The catalog's 'usage error' for `:pu!` was wrong. The cursor after a linewise `:pu` is unchanged, for the user's decision.
- Found by: exedit "pu -- cursor lands on last put line, nvi on first"

<a id="D084"></a>

### D084 -- :@ / :* cannot execute a buffer filled by ex :ya / :d [KEEP (:*a)] [FIXED]
- Kind: behavioral
- Operation(s): `:@` `:*`
- Fixture: `["s/o/0/","2d","foo","bar","foo bar","baz"]`
- Keys: `":1ya a\r:3\r:@a\r"` (also `":*a"`, `":3d a\r:@a\r"`, `":g/foo/@a"`) ; `":@A"` ; `":@\""` ; `":@a x"`
- nvi: runs `s/o/0/` on the current line (`"f0o"`). `:@A` works (uppercase maps to a). `:@a x` -> "Usage: @ [buffer]".
- govi: "Buffer a is empty", although `:pu a` of the same buffer works and a buffer filled with vi `"ayy` runs. `:@A` -> "Buffer A is empty".
- Reproduced: 3/3 (vi), batch
- Notes: `:*a` on a vi-yanked line: nvi errors ("unable to retrieve line 0") but govi runs it (Possible nvi bug). The missing error messages are in [D202](#D202).
- nvi-bug review (nb2): **likely nvi bug (only the `:*` sub-case)**, confidence high. nvi bug for `:*a`: the `*` command-table entry lacks E_ADDR2 (ex_cmd.c:73 vs `@` at :93), so ex_at runs the buffer on line 0 ("unable to retrieve line 0"). vi.ref documents * and @ as the same command. Recommendation: govi keeps its current behavior for `:*` (run it like `:@`).
- **Decided -- keep govi's behavior:** Bare `:*a` runs the buffer like `:@a`. The rest of the entry (ex-yanked buffers not executable) is a govi bug. Decided by: earlier session. Source: docs/parity.md ("Deliberate difference"); historical/GOTERM_DIVERGENCES.md #37; agrees with the nvi-bug review.
- Fixed (2026-12-07): :@ / :* parse nvi's "b" argument (any non-digit buffer, nothing after it: "Usage: @ [buffer]"), have no force flag, treat `"` as an ordinary (empty) buffer, record the buffer before looking at it, and with addresses run once per line. The ex-yanked buffer and `:@A` cases were already fixed by the D082 fix. `:*a` unchanged ([KEEP]). Test: TestExAtBufferArgument.
- Found by: exedit "@ / * buffer execution from an ex-yanked buffer fails"

<a id="D085"></a>

### D085 -- :j count semantics, single-line range, error at $ [FIXED]
- Kind: behavioral
- Operation(s): `:j` `:j!`
- Fixture: `fq`
- Keys: `":j 3\r"` ; `":2j 2\r"` ; `":j!2\r"` ; `":2,2j\r"` ; `":$j\r"` ; `":j 9\r"`
- nvi: `:j 3` joins line 1 with the next 3 (4 lines total). `:2j 2` joins 3 lines. `:j!2` joins 3 lines without spaces. `:2,2j` does nothing. `:$j` -> "No following lines to join". `:j 9` clamps.
- govi: `:j 3` joins 3 lines total; `:2j 2` and `:j!2` join 2 lines; `:2,2j` joins lines 2 and 3; `:$j` and `:j 9` -> "Invalid address".
- Reproduced: 5/5 (vi)
- Notes: when the count differs, so does the cursor afterwards (nvi col 24 vs govi col 13).
- nvi-bug review (nb2): **deliberate, not a bug**. ex/ex_join.c:57-62 ("The count for the join command was off-by-one, historically") and POSIX ex Join (one address plus count joins count+1 lines; a count past the end is corrected) agree with nvi. `:2,2j` doing nothing is deliberate.
- Fixed (2026-12-07): :j with one or no address joins count+1 lines (nvi ex_join.c), `:2,2j` leaves the line, `:$j` is "No following lines to join", and a count past the end clamps. Tests: engine/undoaddr_test.go TestExJoinCount; conformance join-counts, join-count-range, join-count-past-end.
- Found by: exedit "j (join) -- count semantics, equal range, error text"

<a id="D086"></a>

### D086 -- :> / :< cursor after shifting a range where some lines had no indent; flags and counts [FIXED]
- Kind: behavioral
- Operation(s): `:>` `:<`
- Fixture: `fq`
- Keys: `":2>\r:2>\r:3>\r:%<\r"` then `":.="` ; batch `"2,3>\n%<"` ; `":2><"` ; `":>0"` ; `"> 0"`
- nvi: the cursor ends on line 3 (the last line actually shifted); batch also 3. `2><` -> usage error. `>0` -> "Count may not be zero".
- govi: line 6 (the last line of the range); batch 5. `2><` is accepted. `>0` -> "Invalid address". The `#`/`l`/`p` flags on `>` print nothing in batch ([D088](#D088)).
- Reproduced: 3/3
- nvi-bug review (nb2): **deliberate nvi change**. ex/ex_shift.c:151-166 keeps the cursor if it is on a shifted line ("permits shifting of marked areas"), else the last line of the range. POSIX and historic ex use the last line of the range, so govi's vi result (line 6) is the POSIX one; govi's batch result (line 5) matches neither.
- Added from the re-check of earlier documents (section 12): with every line indented, `:1,3>`, `:1,3<`, `:%>`, `:1> 3`, `:1,2>>>` with the cursor inside the range: nvi leaves the cursor on its line, govi moves it to the last line (gd1, GOTERM #5/#22/#25).
- Fixed (2026-12-07) for the cursor, in vi and in batch (`2,3>` then `%<` then `.=`: 3 in both now). Left: `:2><` is accepted (nvi: usage error) and `:>0` says "Invalid address" (nvi: "Count may not be zero"). Test: engine/opcursor_test.go TestShiftCursor. (Left part done since: matches nvi, 2026-12-29.)
- Fixed (2026-12-07), the parse cases: `:2><` is the usage error and `:>0` is "Count may not be zero". Test: engine/undoaddr_test.go TestExShiftArgs.
- Found by: exedit "> < -- cursor after a range shift where some lines had no indent"

<a id="D087"></a>

### D087 -- NOT REPRODUCED: :> in batch mode writes 8 spaces in nvi, a tab in govi [CLOSED (not reproduced)]
- Kind: batch-only
- Operation(s): `:>`
- Fixture: `fq`
- Keys: batch `"2>\nwq"` (and similar)
- nvi: the shift is 8 spaces.
- govi: the shift is a tab.
- Reproduced: batch deterministic
- Notes: interactive vi writes identical bytes in both (checked with `:w` for `:2>`, `:2,3>>`, and sw=4).
- Recheck: not reproduced. nb2 and a direct batch check (`printf '2>\nwq\n'` and `'2,3>\nset sw=4\n1>\nwq\n'` on `one/two/three`, `od -c` of the written file) show both editors write identical bytes (a tab for an 8-column shift). nvi expands the tab only when printing (`1,$p`), which is [D072](#D072). Probably not a divergence; the ID is kept so references stay stable.
- Closed (main session, 2026-12-09): still not reproduced at HEAD: batch `2>`, `2,3>`, `set sw=4`, `1>`, `wq` on one/two/three writes identical bytes in both editors (`od -c`).
- Found by: exedit "> < -- ... batch tab/space difference"

<a id="D088"></a>

### D088 -- Print flags (# l p) after ex commands are ignored in several commands [FIXED]
- Kind: behavioral
- Operation(s): flags on `s` `&` `m` `t` `j` `>` `d` `p`
- Fixture: `fq` / `f5`
- Keys: vi `":2s/b/X/ p"` `":2s/b/X/ l"` `":2m0 #"` `":2s/e/X/ #"` ; batch `"2,3t$ #"` `"2,3t$ l"` `"2d #"` `"j p"` `"1,3j p"` `"%s/foo/X/ p"` `"%s/foo/X/ #"` `"&#"` `"&p"` `"&l"` `"$s/o/0/gp"` `"2p #"` `"2p l"` `"2p 2 #"` `"2p 0"`
- nvi: prints the affected line(s) afterwards (`"Xb bar"`, `"Xb bar$"`, with a number prefix for `#`). `:2m0 #` and the combination `p # l` -> Usage. Negative counts -> Usage. `2p 0` -> "Count may not be zero".
- govi: no output in these forms; flags work only with plain `p`/`nu`/`l` (and `d` flags in vi mode match).
- Reproduced: all runs (vi + batch)
- Notes: `2p #` / `2p l` print the line twice in nvi (Possible nvi bug); govi prints it once.
- nvi-bug review (nb2): **likely nvi bug (only the "prints twice" sub-case)**, confidence high. nvi bug for `2p #` printing twice: ex.c:1455 tests the command-table flag E_CLRFLAG against ecp->iflags (where 0x80 means E_C_EQUAL), so the "already printed" clear never fires. Recommendation: govi keeps printing once.
- Fixed (2026-12-07): # l p and + - ^ after d, j, co, t, <, >, = and the print commands are parsed as nvi's "1" flags (one unbroken run, else usage). The + - offset moves the current line ("Flag offset to before line 1" / "past end-of-file"), and in ex mode the line is printed with the flags. :s, :& and :~ print each changed line once per flag (l, #, p) and take + - as offsets. The print commands combine the flags with their own and print once (nvi's double print is an nvi bug, kept). Left: tab expansion in the printed line (D072); one printed line in vi goes to the overlay (D071). Tests: TestExPrintFlags; conformance print-flags.
- Found by: exedit "print flags on ex commands (# l p) -- ignored in govi for s / & / m / t / j / > in several cases"

<a id="D089"></a>

### D089 -- :s: the r flag, the sg/sr/sc forms, "s g", and ! as a delimiter [FIXED]
- Kind: behavioral
- Operation(s): `:s`
- Fixture: `fs`
- Keys: `":%s/foo/X/r\r"` ; `":%sr\r"` ; `":s/foo/X/\r:2sg\r"` ; `":s/foo/X/\r:2sr\r"` ; `":s/foo/X/\r:2s g\r"` ; `":%s!foo!X!\r"`
- nvi: `s/foo/X/r` -> "Regular expression specified; r flag meaningless", buffer unchanged. `:2sg`, `:2sr`, and `:2sc` parse as `s` with flags (repeat the last `s` on line 2). `:2s g` == `:2s` with the g flag -> `"X baz"`. `!` is a valid delimiter, so all 3 lines are substituted.
- govi: the `r` flag is accepted and the substitution performed. `:2sg`/`:2sr`/`:sc` -> "The sg command is unknown" (batch), or nothing (vi). `:2s g` deletes `"foo"` from line 2 (`" baz"`; `g` is taken as the delimiter). `:%s!foo!X!` does nothing (a "No match" message).
- Reproduced: all runs (vi + batch)
- Fixed (2026-12-07): `!` is the delimiter in `:s!a!b!` (s, & and ~ take no force flag; nvi ex_cmd.c syntax "s"). `:s` followed only by c, g and r letters, and `:s g` / `:s r`, repeat the last substitute with those flags (nvi ex.c, ex_subagain); a `\` there needs r. The r flag uses the last search pattern, and with a pattern given it is "Regular expression specified; r flag meaningless". c and g toggle (`:s/o/0/gg` is not global). Correction to this entry: nvi's `:sc` / `:scr` are `:script`, not `s` with flags; govi has no `:script`, so they stay unknown. Left: `:su` is substitute in govi and suspend in nvi. Tests: engine/substflags_test.go TestSubstFlagForms, TestSubstScriptPrefixUnknown; conformance subst-* cases. (Left part done since: matches nvi, 2026-12-29.)
- Found by: exedit "s -- r flag, sg/sr/sc forms, \"s g\", delimiter '!'"

<a id="D090"></a>

### D090 -- :s case modifiers: \u followed by \L, and \L followed by \u [KEEP (letters outside ASCII)] [FIXED]
- Kind: behavioral
- Operation(s): `:s` replacement escapes
- Fixture: `fs`
- Keys: `":%s/foo/\\u\\Lbar/\r"` ; `":%s/Hello World/\\L\\uXX\\E!/\r"`
- nvi: `"bar bar foo"` (the `\L` cancels the pending `\u`) ; `"XX!"`
- govi: `"Bar bar foo"` ; `"Xx!"`
- Reproduced: 3/3
- Notes: every other combination of `\u \l \U \L \e \E`, `\&`, `\0..\9`, `&`, `~`, `\<`, `\>`, empty pattern, and `^V^M` tried matched.
- nvi-bug review (nb2): **possibly nvi bug**, confidence medium (the \L\u case); low (\u\L). nvi keeps one case-conversion state (ex_subst.c), so \u and \L override each other; this contradicts vi.ref's wording for \L ("until \e or \E") but is probably inherited from historic vi. Recommendation: needs a decision; low priority (rare input). Weak: vim gives govi's results.
- Facts for the decision (vimisc fix agent, 2026-12-07): nvi (ex/ex_subst.c re_sub) keeps one case state: each of `\u \l \U \L` overwrites it, and a one-shot also drops a running `\L` / `\U`; conversion is ASCII only. govi keeps a one-shot and a mode separately, as vim does. Batch: `:%s/foo/\u\Lbar/` nvi `bar`, govi `Bar`; `:%s/Hello/\u\L&/` (the capitalize idiom) nvi `hello`, govi `Hello`; `:%s/foo/\Ubar\ubaz/` nvi `BARBaz`, govi `BARBAZ`; `:%s/foo/\U\lBAR/` both `bAR`. vim and vi.ref's wording for `\L` ("until \E") favor govi.
- **Decided (user, 2026-12-09):** left for future discussion; proposal: a mode after a one-shot keeps both (govi), a one-shot after a mode ends the mode (nvi).
- **Decided (user, 2026-12-09, round 2):** adopt the split rule: a mode after a one-shot keeps both (govi: `\u\Lbar` is `Bar`), a one-shot after a mode ends the mode (nvi: `\Ubar\ubaz` is `BARBaz`, `\L\uXX\E!` is `XX!`).
- Fixed (2026-12-09, user: the split rule): a one-shot `\u`/`\l` after a mode ends the mode and `\e`/`\E` end a pending one-shot, as nvi's single re_sub state (`\Ubar\ubaz` is `BARBaz`, `\L\uXX\E!` is `XX!`, `\u\Ebar` is `bar`); a mode after a pending one-shot keeps both (govi: `\u\Lbar` is `Bar`, `\u\L&` on `hELLO` is `Hello`, `\l\UBAR` is `bAR`), recorded in docs/parity.md. Of 258 escape combinations, the only lines that differ from nvi are that kept case. Left: case conversion is Unicode in govi, ASCII in nvi. Tests: engine TestSubstCaseEscapes; conformance repl-*.
- KEEP (user, 2026-12-29): the case escapes change every letter that has two cases, as `~` and `ignorecase` do in govi: `:s/.*/\U&/` on `été` gives `ÉTÉ`; nvi, which takes the text as bytes, gives `éTé`. Do not ask about it again.
- Found by: exedit "s case modifiers -- \\u followed by \\L ; \\L followed by \\u"

<a id="D091"></a>

### D091 -- :s and :& with a count [FIXED]
- Kind: behavioral
- Operation(s): `:s ... N` `:& N`
- Fixture: `fs`
- Keys: `":2,3s/foo/X/ 5\r"` ; `":5s/o/0/ 2\r"` ; `":5s/o/0/g 9\r"` ; `":s/foo/X/\r:2& 2\r"` ; `":s/foo/X/\r:2,3& 1\r"`
- nvi: the count starts at the last address line and is clamped at the end of the file: `:5s/o/0/ 2` changes line 5; `:2& 2` acts on lines 3..4; `:2,3& 1` changes only line 3.
- govi: a count past the end -> error, no substitution. The count on `&` is ignored: `:2& 2` leaves line 3 untouched; `:2,3& 1` substitutes both lines 2 and 3.
- Reproduced: 4/4 (vi), batch
- Note (2026-12-07, D092 fix): `:&` now applies its count as nvi does (`:2& 2`, `:2,3& 1` match). A count past the end of the file is still "Invalid address" where nvi clamps it.
- Fixed (2026-12-07): already matching at 5107fe5 (fixed by 7ec0428, the ex-address work): every repro key, including `:4& 9` and `:4~ 9`, matches in vi and batch. Test: TestExAddressPastEnd.
- Found by: exedit "s count"

<a id="D092"></a>

### D092 -- Ex :& / :~: g-flag inheritance, &g over a range, &&, and & after a search [FIXED]
- Kind: behavioral
- Operation(s): `:&` `:~` `:&&` `:&g`; `edcompatible`
- Fixture: `fs`
- Keys: batch `":s/o/0/g\r:2&\r"` ; `":s/foo/X/\r:%&g\r"` ; `":s/foo/X/\r:2,3&g\r"` ; `":s/foo/X/\r:&&\r"` ; `":s/foo/X/\r:/baz/\r:&\r"` ; `":set edcompatible\r:s/o/0/g\r:2&g\r"` ; `":set edcompatible\r:s/o/0/\r:2&g\r"`
- nvi: a plain `&` does not inherit the previous `g` (`"f0o baz"`). `:%&g` / `:2,3&g` apply `g` on every line of the range. `&&` -> "Usage: [line [,line]] & [cgr] [count] [#lp]". `:&` after a `/baz/` search still uses the last substitute RE (foo) -> `"X baz"`. With `edcompatible`, `&g` toggles g: off after `s///g` (`"f0o baz"`), on after `s///` (`"f00"`).
- govi: `&` inherits `g` (batch). `:%&g` / `:2,3&g` apply `g` only on the first line of the range. `:&&` is accepted. `:&` after `/baz/` uses the search RE (`"foo X"`). With `edcompatible`, the g flag is not toggled (`"f00 baz"` / g off).
- Reproduced: 3/3 (vi), batch
- Notes: the normal-mode `&` is in [D027](#D027). Resolved conflict (recheck 3/3 in vi, burst and steps): govi treats `&g` like a plain `&` -- it inherits the previous `g`, ignores the explicit `g`, and `edcompatible` does not toggle it. options' edcompatible cases covered only `:set` and `:s` forms, which match (including `:s/f/F/g` after `s///g` under edcompatible).
- Fixed (2026-12-07): `:&` and `:~` parse nvi's flags (c/g toggles, r, count, # l p, in any order). The c and g suffixes are cleared for each command unless `edcompatible` is set, so `&` does not inherit g and `&g` toggles it under edcompatible. `&g` applies to the whole range. `&&`, `&!` and `&x` are usage errors. `:&` uses the last substitute pattern, now kept apart from the search pattern (nvi subre), and `:~` and r use the last search pattern. Also fixed: inside `:g`, a line with no match is not an error, so `:g/o/s/foo/X/` no longer stops at the first such line. Tests: engine/substflags_test.go TestSubstFlagForms; conformance subst-amp-*, subst-tilde-after-search, subst-ed-*, subst-in-global, subst-amp-in-global.
- Found by: exedit "& / ~ -- g flag inheritance, && and &g with a range, & after a search"

<a id="D093"></a>

### D093 -- A nested :g / :v crashes govi [FIXED]
- Kind: behavioral
- Operation(s): `:g` `:v` inside `:g`
- Fixture: `f8`
- Keys: `":g/e/g/o/d\r"` ; `":g/e/v/o/d\r"`
- nvi: "The global command can't be used as part of a global or v command." on the status row; the session continues.
- govi: **PANIC.** A Go stack trace is printed over the terminal and the editor dies. In batch: `panic: runtime error: index out of range [1] with length 0 ... engine/exsearch.go:586 (global)`.
- Reproduced: 3/3 (vi), 3/3 (batch)
- Fixed (2026-12-07): a `:g`/`:v` inside a global body is refused with nvi's "The global/v command can't be used as part of a global or v command" (engine `inGlobal` flag); the global loop now makes each matched line current before its body (nvi ex.c:2151). Batch output matches; vi mode differs only by the trailing period. Test: TestExGlobalNestedIsError. The same rework exposed and fixed [D248](#D248).
- Period (2026-12-08): the nested-global message now has nvi's vi-mode period ([D192](#D192)).
- Found by: exedit "g / v -- nested global crashes govi"

<a id="D094"></a>

### D094 -- :g iterations: lines removed by earlier iterations, and . / = inside :g [FIXED]
- Kind: behavioral
- Operation(s): `:g` with `j`, `=`, `t`
- Fixture: `f8` ; `fq`
- Keys: `":g/e/.,+1j\r"` ; `":g/e/.=\r"` ; batch `"g/e/="` ; batch `"g/e/t."` ; `":g/foo/+1j\r"` ; `":g/e/-1,.j\r"` ; `":g/e/+1j\r"`
- nvi: `.,+1j` joins pairs (`"alpha one beta two"`, ... "8 lines joined"), skipping lines consumed by a join. `.=` prints 1..8 in the overlay. `=` prints `8` for each match. `g/e/t.` duplicates some lines, then stops with "Illegal address: only 12 lines in the file". `g/foo/+1j` -> overlay "No following lines to join." + "6 lines joined".
- govi: `.,+1j` does nothing, with no error. `.=` prints nothing visible in vi (in batch it prints the matched line text, not the number). `=` prints 1,3,5 (the current line numbers). `g/e/t.` runs to completion with a different buffer (copies appended after the end of the file). `g/foo/+1j` -> "Invalid address" (the buffers are equal). The final cursor after `-1,.j`/`+1j` differs (nvi line 1, govi 8).
- Reproduced: 2/2 (vi: join, `.=`); batch deterministic (`t.`, `=`)
- nvi-bug review (nb2): **likely nvi bug (the `g/e/t.` sub-case)**, confidence high. nvi bug for g/e/t.: ex_g_insdel (ex_global.c:303-308) processes the newly split range twice, shifting the remaining :g range by 2 per inserted line, so the :g walks past EOF ("Illegal address: only 12 lines"). g/e/t0 and g/e/t$ work. Correct behavior duplicates every matching line. Recommendation: govi should implement the correct result (each line duplicated), not nvi's abort; govi's current result (copies appended at EOF) is also wrong.
- Fixed (2026-12-07): the buffers and final cursors already matched after the D248/D093 rework. In vi mode the lines a :g body prints one per match (`:g/e/.=`, `:g/e/=`) now collect in the overlay, as nvi's vs_msg does (printLine in engine/exmode.go); a single line stays on the status row. `g/e/t.` duplicates every matching line (nvi's "Illegal address" abort is an nvi bug and is not copied). Left: "8 lines joined" ([D191](#D191)), the join error texts ([D085](#D085), [D080](#D080)), the prompt cursor column ([D197](#D197)). Tests: TestExGlobalOutputOverlay, TestExGlobalIterations; conformance global-join-pairs, global-line-numbers, global-copy-ends.
- Found by: exedit "g -- commands executed on lines removed/merged by earlier iterations, and `.`/`=` semantics inside :g"

<a id="D095"></a>

### D095 -- :g with a / i / c [FIXED]
- Kind: behavioral
- Operation(s): `:g/pat/a`, `i`, `c`
- Fixture: `f8` ; `F`
- Keys: `":g/one/a\r"` then `"X\r.\r"` ; `":g/e/a\\\x16\rX\x16\rY\r"` ; `":g/a/a\rX\r.\r"` ; `":g/s/c\rX\r.\r"` ; `":g/a/a|X\r"` ; `"Q:g/s/i\rX\rY\r.\r%p\r"`
- nvi: `:g/pat/a` with no inline text does not start input in the vi screen; the following `X` and `.` run as vi commands, and the buffer is unchanged. `:g/s/c` deletes the matching lines (`"two spaces"`, `"last"` gone, cursor (1,7)). `:g/a/a|X` appends an `X` after every matching line, then errors "Illegal address: only 6 lines in the file." / "Error: unable to retrieve line 7".
- govi: collects text from the keyboard: inserts `"X"` after line 1 (f8), or appends `"X"` once at the end (F). `:g/s/c` changes only the last match to `X`. `:g/a/a|X` -> "The X command is unknown".
- Reproduced: 2/2 (exedit, vi); 3/3 (insmap)
- Notes: exedit had low confidence in what nvi "should" do here; the divergence itself is real.
- nvi-bug review (nb2): **likely nvi bug (the `:g/a/a|X` error only)**, confidence high. the nvi error after :g/a/a|X is the ex_g_insdel range bug of D094 (inserted lines shift the remaining :g range twice), not intended behavior. Recommendation: govi should append X after every matching line and NOT error.
- Fixed (2026-12-07): inside :g, a, i and c read no input; their text is the rest of the body after | (newline-separated lines; a lone . ends it), as in nvi ex_aci. So :g/pat/a with no text adds nothing and the following keys are vi commands, :g/s/c deletes the matches, and :g/a/a|X appends X after every match (nvi's "Illegal address" there is the D094 range bug, not copied; it also mistracks :g/s/c|Z). Text after a/i/c is a usage error. Left: :c does not cut into the unnamed buffer ([D274](#D274)). Tests: TestExGlobalAppendInsertChange; conformance global-aci-text. (Left part done since: matches nvi, 2026-12-29.)
- Found by: exedit "g with a/i/c text input"; insmap ":g with a / i / c"

<a id="D096"></a>

### D096 -- :g running an :s whose replacement is ^V^M [FIXED]
- Kind: behavioral
- Operation(s): `:g` + `:s` with a newline in the replacement
- Fixture: `f8`
- Keys: `":g/e/s/e/\x16\r\r"`
- nvi: each `e` becomes a line break (lines split: `"alpha on"`, `""`, ...).
- govi: the `e` is deleted and there is no line break.
- Reproduced: 2/2
- Notes: the same replacement without `:g` (`":%s/ /^V^M/g"`, `":s/e/^V^MX/"`) matches.
- Fixed (2026-12-07): the cause was the parser, not the substitute code: the :g argument went through strings.TrimSpace (parseArgPipe in engine/ex.go), so the unclosed replacement lost its ^V^M; nvi's ex_g_setup copies the rest of the line as it is. Batch scripts also keep a CR before the newline now (runBatch in cmd/govi/main.go no longer uses a line scanner that drops it). A split inserts the leading pieces before the line and leaves the last piece in it (ex_subst.c db_insert then db_set; storeSplitLine), so marks follow the last piece and :g ends on the last inserted line (line 15 for the repro). Also fixes [D232](#D232). Left: in batch, a script line ending in CR (`1p<CR>`) runs in govi and is rejected by nvi ("Usage" / "Unknown command name"); batch `%p` prints a tab raw where nvi expands it ([D072](#D072) family). Tests: TestExGlobalSubstSplit, TestExSubstSplitMovesMarks, TestRun_exBatchKeepsCR; conformance global-subst-cr-split, global-subst-cr-closed, subst-cr-unclosed, subst-cr-split-mark. (Left part done since: matches nvi, 2026-12-29.)
- Found by: exedit "g -- ^V^M in the replacement of an s run by :g"

<a id="D097"></a>

### D097 -- :g with an empty pattern after a :g that ran an :s [FIXED]
- Kind: behavioral
- Operation(s): `:g//`
- Fixture: `f8`
- Keys: `":g/a/s/e/Y/\r:g//s/a/Z/\r"`
- nvi: the second `:g` reuses `a` (the previous `:g` pattern) and changes the `a` in lines 7 and 8 (`"YtZ seven"`).
- govi: lines 7 and 8 are untouched (it reuses another RE).
- Reproduced: 2/2
- Fixed (2026-12-07): already matching at 251bfbb (probably ef7f2cd): `:g//` uses the last RE, the `:s` pattern. Correction to the nvi line above: nvi reuses `e` (the `:s` pattern, sp->re in ex_global.c), not `a`; lines 3, 7 and 8 change, the lines that still contain `e`. Test (regression): engine/searchaddr_test.go TestGlobalEmptyPatternAfterSubst.
- Found by: exedit "g -- empty pattern after an s inside the previous :g"

<a id="D098"></a>

### D098 -- g/foo/& with no previous substitute; g!foo!d [FIXED]
- Kind: batch-only
- Operation(s): `:g` with `&`; the `g!` form
- Fixture: `fq`
- Keys: batch `"g/foo/&"` ; batch `"g!foo!d"`
- nvi: `g/foo/&` -> "No previous regular expression" (aborts). `g!foo!d` -> Usage error.
- govi: runs `&` and deletes `"foo"` on each line. `g!foo!d` works as `g!`.
- Reproduced: batch deterministic
- Fixed (2026-12-07): :g rejects an empty argument and an alphanumeric, \, | or newline delimiter with its usage (ex_global.c ex_g_setup), so g!foo!d is a usage error; :v takes no ! flag, so v!foo!d uses ! as the delimiter; :&, a bare :s and :g//, with nothing to reuse, say "No previous regular expression". Left: "Ex command failed: pending commands discarded" (D251). Tests: TestExGlobalDelimiterAndNoPrevious; conformance vglobal-bang-delim.
- Found by: exedit "g/e/&  and g!/foo/ forms"

<a id="D099"></a>

### D099 -- Ex :u: cursor after a redo, and :u inside :g [FIXED]
- Kind: behavioral
- Operation(s): `:u`
- Fixture: `f8`
- Keys: `":2,3d\r:u\r:u\r"` ; batch `"g/foo/u"`
- nvi: the cursor is on line 2. Batch `g/foo/u` -> "No changes to undo", and aborts.
- govi: line 1. `g/foo/u` is a silent no-op.
- Reproduced: 3/3
- Notes: in batch mode nvi's second `u` is also a redo. `:u` report messages are in [D191](#D191).
- Fixed (2026-12-07): the redo cursor of a change is the cursor at the start of the next command, as nvi's log_cursor writes it, so `:2,3d` `:u` `:u` ends on line 2. :u with nothing to undo or redo fails with "No changes to undo" / "No changes to re-do" and stops a :g (in vi without verbose only a bell, as nvi's M_BERR). Not done: nvi's :u sets the '' mark. Tests: engine/undoaddr_test.go TestExUndoRedoCursor; conformance undo-redo-cursor.
- Found by: exedit "undo -- redo cursor and ex :u quirks"

<a id="D100"></a>

### D100 -- Empty-buffer model: 0 lines (nvi) vs one empty line (govi) [FIXED]
- Kind: behavioral
- Operation(s): `:.=` `:$=` `:%!` `:p` `:d` `:a` on an empty buffer
- Fixture: `f8` ; an empty file (batch)
- Keys: `":g/e/d\r:.=\r"` ; `":%d\r:.=\r"` ; `":%!true\r:w\r"` ; batch `":1,$p"`, `":p"`, `":d"`, `":a"` on an empty file
- nvi: `:.=` -> `0`, and `:$=` -> 0. `:%!true` then `:w` writes a 0-byte file. In batch, `:p`, `:d`, and `:a` on an empty file -> "Illegal address: the file is empty".
- govi: `:.=` -> `1`. `:%!true` then `:w` writes `"\n"`. In batch, `:1,$p` prints an empty line, `:a` works, and `:1p`/`:d` are accepted.
- Reproduced: 2/2 (vi), batch
- Notes: `:%d` then `:w` writes 0 bytes in govi too, so only the `!` filter path writes `"\n"`.
- Fixed (2026-12-07): the ex layer treats an empty file as 0 lines while vi still shows one empty line: `.`, `$` and `%` are 0 (nvi ex_line, ex_range), `:=` prints 0, and a central check (checkEmptyFileAddrs in engine/ex.go; nvi addr_verify with the E_ADDR* flags of ex_cmd.c) gives "Illegal address: the file is empty" / "The X command doesn't permit an address of 0" where nvi does. `:%!` with no output and `:c` with no text no longer leave a phantom line, so `:w` writes 0 bytes (filterLines in engine/shell.go and exInputFinish in engine/exmode.go re-inserted an empty line). `:a`, `:c`, `:pu` and `:r` default to line 0 of an empty file. In batch, 68 of 70 commands on an empty file now match nvi byte for byte. Left: `:%s/x/y/` on an empty file says "Invalid address" (nvi "No match found"; see [D080](#D080)). Tests: engine/emptyfile_ex_test.go. (Left part done since: matches nvi, 2026-12-29.)
- Found by: exedit "empty buffer model -- 0 lines (nvi) vs one empty line (govi)"

<a id="D101"></a>

### D101 -- :a / :i / :c from vi: no ex input screen; erase keys and `<Esc>` act as in vi [KEEP (screen, typeahead, editing keys)] [FIXED]
- Kind: behavioral
- Operation(s): `:append` `:insert` `:change` from vi
- Fixture: `f8` ; `F`
- Keys (steps): `":2a\r"` then `"new1\rnew2\r.\r"` (also `:a :i :c :0a :$a :2,4c :%c`, with and without `!`) ; `":a\rfoo\r\x1b"` ; `":a\rfoo\x08\x08\x08\x08x\r.\r"` ; `":a\rfoo\x04\r.\r"` ; `":a\r\x14foo\r.\r"` ; `":a\r\x1841\r.\r"` ; `":a|foo\rbar\r.\r"` ; `":2a|x"`
- nvi: switches to an ex-style input screen ("Entering ex input mode."), echoes the typed lines, and ends with "Press any key to continue [: to enter more ex commands]:". Typeahead in the same burst as `":a\r"` is flushed. Lines are collected raw: BS stays as a literal ^H (`"foo\b\b\b\bx"`), ^D and ^T are swallowed (`"foo"`), ^X41 stays literal. An `<Esc>` line does not end input. `:a|foo` does not take `foo` as text (the buffer is unchanged and the next line is collected); exedit saw `:2a|x` append `"x"`.
- govi: edits in place in the vi screen, with no echo, mode message, or prompt. BS erases (line `"x"`). ^D/^T are inserted literally. ^X41 = `"A"`. `<Esc>` ends the append and keeps the text. `:a|foo` inserts `"bar"` only; `:2a|x` appends nothing.
- Reproduced: 3/3
- Notes: the resulting file and cursor line are identical for `:2a :a :0a :$a :2i :0i :1i :2c :2,4c :%c`, the empty forms, and undo. The `"."` terminator, `".."`, `" ."`, `".  "`, ranges, `!`, counts, and the empty buffer also match.
- Fixed (2026-12-07): from vi, a/i/c show the ex input screen as a bottom block (command line, "Entering ex input mode.", lines, the line being typed, then the continue prompt); `<Esc>` and ^X are text; an interrupt drops the line being typed and returns with "Interrupted"; text after `|` is input (`:2a|x` used to run :x). Left: nvi scrolls the whole screen; nvi flushes typeahead sent with the command; BS/^T follow the tty's stty in nvi. Tests: TestExInputScreenFromVi, frontend/grid TestComposeOverlayExInput. Correction: the entry's `:a|foo` note is wrong; nvi appends foo, then reads more lines.
- KEEP (user, 2026-12-29), for what was left: (1) nvi scrolls the file up a row for each line typed and shows the change at the end; govi leaves the file in place and shows the new lines when the input ends. (2) nvi throws away text that arrives together with the command, as in a paste, and waits; govi takes it. (3) nvi leaves the line to the terminal, so a Backspace that is not its erase character puts `^H` in the file, and `^T` prints a load line on macOS; in govi Backspace always erases and `^T` is text. Do not ask about it again.
- Found by: exedit "a / i / c in vi mode -- display mode"; insmap ":append/:insert/:change from vi ... -- ex input screen"

<a id="D102"></a>

### D102 -- :a / :i / :c ignore autoindent in govi (vi and Q mode) [FIXED]
- Kind: behavioral
- Operation(s): ex text input with `ai`
- Fixture: `f8` ; `F`
- Keys: `":set ai\r:2a\r  new\rx\r.\r"` ; `":set ai\r:2a\rfoo\rbar\r.\r\x1b"` ; `"Q:set ai\r2a\r\tfoo\rbar\r.\r%p\r"` ; `"Q:set ai\r2a\r\tfoo\r\x04bar\r.\r"` ; `":set ai\r:2,3c\r\tfoo\rbar\r.\r"`
- nvi: autoindent applies to ex text lines: `"  new"`, `"  x"`; after `"\tindented line"`, `"\tfoo"`, `"\tbar"`; typed `"\tfoo"` under ai gives `"\t\tfoo"`, `"\t\tbar"`; `^D` outdents (`"\tbar"`).
- govi: no autoindent (`"x"`, `"foo"`, `"bar"` flush left). In Q mode, `^D` after `"\tfoo"` ends or kills the input, so no lines are appended (buffer unchanged).
- Reproduced: 3/3
- Fixed (2026-12-07): ex text input applies autoindent (not with `!`, not in a script): the addressed line's indent first, then the previous line's; "." after the indent ends input; ^D at the indent outdents, in the terminal's cooked Q mode too (it arrives as EOF). Not copied: `:2,$c` with ai fails in nvi ("unable to retrieve line"). From vi, 0^D/^^D never fire in nvi's canonical-mode input and do not in govi (in ex mode they do: [D618](#D618)). Test: TestExInputAutoindent.
- Found by: exedit "a / i / c in vi mode" (Notes); insmap ":append/:insert/:change with autoindent"

<a id="D103"></a>

### D103 -- !! after a filter hangs govi in batch mode [FIXED]
- Kind: batch-only
- Operation(s): ex `!` / `!!`
- Fixture: exedit `f5`/`f8`
- Keys: batch `"2,3!tr a-z A-Z\n!!"`
- nvi: completes.
- govi: **hangs** (killed after a 10 s timeout).
- Reproduced: 2/2
- Notes: interactive `:!!` after a filter: nvi's status row is blank while govi shows `":"` (not investigated). The `0!echo` message text is in [D205](#D205).
- Fixed (2026-12-07): in `-e -s` batch mode a `!cmd` with no range runs with the editor's own stdin/stderr (nvi ex_exec_proc) instead of an unused pty, so it no longer waits for input (cmd/govi/main.go). Output matches nvi. Test: TestRun_exBatchBangNoRange.
- Found by: exedit "! filter -- batch-only/cosmetic"

<a id="D104"></a>

### D104 -- : command-line editing: ^X, ^Q, ^S, arrow keys, and long lines [FIXED (^X, long lines, `<Esc>`)]
- Kind: behavioral
- Operation(s): `:` line editing
- Fixture: 5-line text; long-line cases at 12x40
- Keys: `":ab\x18c"` ; `":ab\x11c"` ; `":ab\x1b[Dc"` ; `":ab\x1b[Hc"` ; `":ab\x1b[3~"` ; `":set ai\r:\x1b[A"` ; `":"` + 100 x `"a"` (12x40)
- nvi: ^X is inserted literally (`":ab^Xc"`). ^Q and ^S are consumed by the tty; an unanswered ^S wedged nvi once. ESC ends the command line and runs it (`":ab"` -> "No abbreviations to display"), and the rest run as vi commands. A 101-char command line wraps upward over several rows (cursor (11,21)).
- govi: ^X consumes itself and the next character (`":ab"`, cursor col 3). ^Q/^S are inserted literally (`":ab^Qc"`). `ESC[D`, `ESC[H`, `ESC[3~`, and `ESC[A` act as cursor/history keys inside the line. A long line scrolls horizontally in one row (39 chars, cursor (11,39)).
- Reproduced: 3/3 (the ^S wedge was seen once, and ^S was then excluded)
- Notes: neither editor has `^P`/`^N` history. ESC executing the line is the same behavior as [D185](#D185).
- Fixed (2026-12-07), the `<Esc>` item only: `<Esc>` runs the line, as in [D185](#D185). The arrow keys, ^X, ^Q, ^S and long lines still differ.
- Fixed (2026-12-07): ^X on the colon line is hex entry, as in insert mode, and a colon line wider than the screen wraps upward (tcell). ^Q/^S are kept (D222). Arrows/Home/Del are unchanged: nvi runs the line at the `<Esc>` and the rest of the sequence as vi commands. Tests: TestColonCtrlXHex. Left: the GUI (grid) frontend does not wrap the colon line yet. (Done since: frontend/grid wraps it.)
- Re-checked (research agent r1term, 2026-12-08): "^Q and ^S are consumed by the tty" holds only with ixon; under `-ixon`, `:^Q<Esc>` leaves the line open in nvi (^Q is literal-next) and runs it in govi ([D366](#D366)).
- Fixed (2026-12-08, via [D366](#D366)): ^Q on the colon line is literal-next (":^Q\<Esc>" leaves the line open with ^[); ^S is still inserted. Test: TestCtrlQLiteralNext.
- Found by: normmisc ": command line -- ^X, ^Q, ^S, arrows, long lines, ^W display"

<a id="D105"></a>

### D105 -- : command line: ^W leaves the erased text drawn in nvi [KEEP]
- Kind: cosmetic
- Operation(s): `^W` on the `:` line
- Fixture: any
- Keys: `":set ic ai\x17"` ; `":1,2\x17"` ; `":foo bar\x17\x17"`
- nvi: the word is deleted from the line but stays drawn (the cursor moves back): `":set ic ai"`, cursor col 8.
- govi: erased: `":set ic"`.
- Reproduced: 3/3
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** Same principle as D056 for the colon line. Decided by: earlier session. Source: NOTES.md.
- **Decided (user, 2026-12-09):** keep govi: leaving erased characters drawn is an nvi bug (they cannot be got back).
- Found by: normmisc ": command line -- ^W leaves stale text in nvi"

<a id="D106"></a>

### D106 -- : command line: ^V followed by ^J inside a :s replacement [FIXED]
- Kind: behavioral
- Operation(s): `^V^J` on the `:` line
- Fixture: `["alpha beta","gamma delta","three","four","five"]`
- Keys: `":s/a/\x16\n/\r"`
- nvi: line 1 becomes `"lpha beta"` (the quoted LF does not split the line), cursor (0,3).
- govi: the replacement is a real newline: line 1 splits into `""` and `"lpha beta"`, cursor (0,0).
- Reproduced: 3/3
- Notes: `^V<CR>`, `^V<Esc>`, `^V<Tab>`, `^V^V`, and `^Vx` match.
- Fixed (2026-12-07): already matching at 5107fe5: ^J ends the colon line in both editors, and the rest is typed as vi commands, so the line is not split and the cursor ends at (0,3). Test (regression): TestColonCtrlVCtrlJ.
- Found by: normmisc ": command line -- ^V followed by newline (^J) inside :s replacement"

## 6. Ex file and session commands

<a id="D107"></a>

### D107 -- :q / :x / :wq / ZZ quit with files still left in the argument list [FIXED]
- Kind: behavioral
- Operation(s): `:q` `:x` `:xit` `:wq` `ZZ`
- Fixture: args `M B C` ; modesearch args `a.txt b.txt` ; normmisc `a.txt b.txt`
- Keys: `":q\r"` ; `":x\r"` ; `"x:wq\r"` ; `"ZZ"` ; `"xZZ"` ; `"x:x\r"` ; `":E @D@/b.txt\rxZZZZ"`
- nvi: refuses and stays on the first file: "2 more files to edit." For `x:wq` / `x:x` / `xZZ`, the file is written first ("main.txt: 3 lines, 13 characters; 2 more files to edit."). A second `:q` then quits.
- govi: **exits at once** (EXIT=0). With `x`, the file is written, then govi exits.
- Reproduced: 3/3
- Notes: nvi `ex/ex_quit.c` (ex_quit -> file_end, "N more files to edit"), `ex/ex_write.c` ex_xit. `"xZZ:n\rxZZ"` matches.
- Fixed (2026-12-07): nvi's ex_ncheck: `:q`, `:x`, `:wq`, `ZZ` refuse with "N more files to edit" (writing first when modified, e.g. "main.txt: 3 lines, 14 characters; 2 more files to edit"); a quit issued as the very next command goes through (per-screen command counter). 16 probe cases match. Test: engine/writequit_test.go.
- Found by: exfile "q / x / wq / ZZ -- quit ignores remaining files in the argument list"; normmisc "ZZ with files remaining in the argument list"; modesearch ":q / :x / :wq / ZZ with more files in the arg list -- govi quits at once"

<a id="D108"></a>

### D108 -- :wn on the last file does not write [FIXED]
- Kind: behavioral
- Operation(s): `:wn`
- Fixture: args `M B C` ; a single file ; `a.txt`
- Keys: `":n\r:n\rx:wn\r"` (on c.txt, the last file) ; single-file `"x:wn\r"` ; `":Edit b.txt"` then `"x:wn\r"`
- nvi: writes the file (c.txt becomes `"ee1\nsee2\n"`), then reports "c.txt: 2 lines, 9 characters; No more files to edit."
- govi: only "No more files to edit"; **the file on disk is unchanged**.
- Reproduced: 3/3
- Notes: nvi's `ex_wn` (ex/ex_write.c) writes first, then checks for a next file. modesearch logged this as a message-only difference ("a.txt: 5 lines, 54 characters; No more files to edit." vs "No more files to edit"), which is consistent with nvi writing.
- Fixed (2026-12-07): `:wn` writes first, then looks for a next file (nvi ex_wn): "c.txt: 2 lines, 9 characters; No more files to edit". Test: engine/writequit_test.go.
- Found by: exfile "wn -- at the last file govi does not write"; modesearch "minor cosmetic (message text)"

<a id="D109"></a>

### D109 -- :w / :wq / :wn with a partial range to the file's own name overwrite it [FIXED]
- Kind: behavioral
- Operation(s): `:[range]w` `:[range]wq` `:[range]wn`
- Fixture: `M` ; modesearch 4 lines `a b c d` ; options `nl(3)`-style `txt`
- Keys: `":1,2w\r"` ; `":1,2wq\r"` ; `":1,2wn\r"` (args M B C) ; `":2,3w\r"` ; `":2,3wq\r"` ; batch `-e -s` equivalent
- nvi: refuses with "Partial file, not written; use ! to override."; the file is unchanged and the editor stays. (options: with `writeany` set, nvi does write.)
- govi: **writes only the range**, so the file shrinks to 2 lines; `:wq` then exits. `:1,2w!` writes in both.
- Reproduced: 3/3 (exfile, modesearch interactive plus a shell check); options 1/1
- Notes: nvi `ex/ex_write.c exwr`: `if (!force && !F_ISSET(cmdp, E_ADDR_DEF) ...) EXM_PARTIAL`. This is also visible in batch mode.
- Fixed (2026-12-07): an unforced partial range to the buffer's own existing file is refused with "Partial file, not written; use ! to override" (nvi exf.c:814); `!`, `writeany` and `>>` still write. Test: engine/writequit_test.go.
- Found by: exfile "w/wq/wn -- partial-range write to the file's own name overwrites it"; modesearch ":w / :wq with an address range to the current file"; options "writeany / partial-file write"

<a id="D110"></a>

### D110 -- A mode-0444 file is overwritten; readonly is not set at open [FIXED] [KEEP (forced write)]
- Kind: behavioral
- Operation(s): `:w` `:w!` `:wq` `:x` `ZZ`; the `readonly` option at open
- Fixture: `a.txt` = `"alpha\nbeta\ngamma\n"` or `main.txt`, `chmod 444` before starting
- Keys: `":set ro?\r"` ; `"x:w\r"` ; `"xZZ"` ; `"x:x\r"` ; `"x:wq\r"` ; `"x:w!\r"` ; `":w! b.txt\r"` (over a 0444 b.txt)
- nvi: `readonly` is set at open (`:set ro?` -> `readonly`; ^G shows ", readonly"). `:w`/`:x`/`:wq`/`ZZ` -> "Read-only file, not written; use ! to override.", and the file is unchanged. `:w!` -> "Error: DIR/a.txt: Permission denied." `:w! b.txt` -> "Error: b.txt: Permission denied".
- govi: `noreadonly`. **Every one of these writes replace the 0444 file** (`"lpha\n..."`), and `ZZ` exits.
- Reproduced: 3/3
- Notes: nvi sets O_READONLY in file_init when the open for writing fails (common/exf.c). govi writes via a temp file + rename, which bypasses the file mode.
- **Decided -- keep govi's behavior (user, 2026-12-07):** only the forced `:w!` (likewise `:wq!`, `:x!`, `:w! other`) writes a read-only file; `:w`, `:wq`, `:x` and `ZZ` refuse. Where nvi says "Permission denied" for `:w!` on a file without write permission, govi replaces it, keeping its mode. Keep the atomic save (temp file, then rename); `readonly` is set at open. Decided by: user (the atomic-save constraint: earlier session).
- Fixed (2026-12-07): a file with no write bits, or that access(2) says cannot be written, opens with `readonly` set (also for `:e`, `:n`, splits); opening a writable file clears only a readonly that this check set. A forced write replaces the file through the temp-file rename and keeps its mode (see the decision below; nvi gives "Permission denied" instead). **The atomic temp+rename save is kept**, as decided. The unforced cases match nvi; the forced ones differ as decided; ^G still lacks nvi's "UNLOCKED". Not tested on iOS (the access(2) check now runs there too). Test: engine/writequit_test.go.
- **Decided (user, 2026-12-10):** [D522](#D522) moves writes into the file itself; the outcome decided here (a forced write of a file without write permission succeeds and keeps the mode) stays.
- Fixed (2026-12-26): a forced write through a symbolic link to such a file replaced the link with a regular file and left the file it led to alone. It now replaces that file and the link stays. Test: engine/writeinplace_d522_test.go TestForcedWriteThroughLinkD110.
- Found by: normmisc "ZZ / :w -- read-only (mode 0444) file is overwritten by govi"; exfile "w -- file without write permission is overwritten; readonly not set at startup"

<a id="D111"></a>

### D111 -- :w with an invalid address creates the file [FIXED]
- Kind: behavioral
- Operation(s): `:w` with address 0 or beyond the end of the file
- Fixture: `M`
- Keys: `":0w z.txt\r"` ; `":1,9w z.txt\r"`
- nvi: "The write command doesn't permit an address of 0" / "Illegal address: only 3 lines in the file"; z.txt is not created.
- govi: creates z.txt (`"\n"` for `0w`; the whole file for `1,9w`).
- Reproduced: 3/3
- Fixed (2026-12-07): the write commands check their addresses first (nvi ex.c:1243): "The write command doesn't permit an address of 0" / "Illegal address: only N lines in the file" / "Illegal address: the file is empty". Test: engine/writequit_test.go.
- Found by: exfile "w -- invalid addresses accepted"

<a id="D112"></a>

### D112 -- :wq !cmd runs the command and exits [FIXED]
- Kind: behavioral
- Operation(s): `:wq !cmd`
- Fixture: `M`
- Keys: `":wq !cat > out.txt\r"`
- nvi: "!cat > out.txt: expanded into too many file names"; nothing is written and the editor stays.
- govi: runs the command (out.txt is created) and exits.
- Reproduced: 3/3
- Notes: `:w !cmd` behaves the same in both.
- Fixed (2026-12-07): only `:write` treats `!` as a pipe (nvi ex_write.c:148); for `:wq`/`:wn`/`:x` the argument is file names, so `!cat > out.txt` is refused and nothing runs. Remaining probe differences (`:wq !cat` one-word, `:w !cmd` prompt) are message/prompt only. Test: engine/writequit_test.go.
- Fixed (2026-12-08): `:w !cmd` always waits at the continue prompt, even with no output; `:w !` gives write's usage; `:wq !cat` already matched. Tests: engine/l5msgs_test.go TestWriteFilterWaits.
- Found by: exfile "wq -- `:wq !cmd` runs the command"

<a id="D113"></a>

### D113 -- :wn>> file still switches files [FIXED]
- Kind: behavioral
- Operation(s): `:wn >>`
- Fixture: args `M B C`
- Keys: `"x:wn>> b.txt\r"`
- nvi: appends to b.txt, then refuses to switch ("File modified since last complete write..."); it stays on main.txt, still modified.
- govi: appends, then switches to b.txt (showing the appended contents).
- Reproduced: 3/3
- Fixed (2026-12-07; the earlier :wn rework had not fixed it): exWriteNext runs nvi's file_m1 modification check after an incomplete write (an append, or a range that is not the whole buffer; nvi common/exf.c file_write clears the modified flag only for FS_ALL without FS_APPEND), so `:wn>> b.txt` and `:1,2wn d.txt` stay on the modified buffer with "File modified since last complete write; write or use ! to override". `:wn!` still switches, autowrite now writes the buffer first and switches (before, govi switched without autowriting), and a whole-buffer `:wn file` still switches. `:wq >> file`, `:x >> file` and `:w >> file` then `:n` already matched. The write message and the refusal are shown on two lines, as in nvi, since [D554](#D554). Test: TestWriteNextIncompleteWriteStays (engine/writequit_test.go). See also [D258](#D258).
- Found by: exfile "wn >> -- append form still switches files"

<a id="D114"></a>

### D114 -- :n file ... does not replace the argument list; +cmd is ignored [FIXED]
- Kind: behavioral
- Operation(s): `:n` / `:next` with file arguments
- Fixture: `M`, `B`, `C` on disk; start `vi main.txt`, or args `M B C`
- Keys: `":n b.txt c.txt\r:args\r"` ; `":n *.txt"` ; `":n %"` ; `":n +2 b.txt"` ; `":n +2"` ; `":n nonexist.txt"` ; `":n b.txt"` at the last arg ; `":x:n! b.txt c.txt"`
- nvi: the arg list becomes `[b.txt c.txt]` and b.txt is edited ("b.txt: 2 files to edit: unmodified: line 1"); `:args` shows `"[b.txt] c.txt"`. Globs and `%` expand (`:n %` -> `[main.txt]`). `+cmd` runs.
- govi: treats the command as a plain `:next`. With a one-file list: "No more files to edit", staying on main.txt. From `M B C`: moves to b.txt, and `:args` still shows `"main.txt [b.txt] c.txt"`. `+cmd` is ignored.
- Reproduced: 3/3
- Notes: nvi `ex/ex_args.c ex_next` replaces argv via ex_buildargv when argc > 0.
- Fixed (2026-12-07): `:n [+cmd] file ...` expands its names (%, #, globs), runs the modified check, then replaces the argument list and edits the first name; `+cmd` runs from the last line, placed as for `:e`. `:N file ...` opens the first name in a new screen with the names as its list. Not copied (nvi bug; the user may decide otherwise): nvi's ex_buildargv puts the first name in every slot, so `:N a.txt c.txt` gives the list "[a.txt] a.txt"; govi gives "[a.txt] c.txt". Per-file cursor memory (D041) still works. Tests: engine/arglist_test.go TestNextFileArgsReplaceList, TestNextFileArgsModified, TestNextPlusCmd, TestNextFileArgsCursorMemory, TestNewScreenNextFileArgs.
- Found by: exfile "n / next -- file arguments ignored (arglist not replaced), +cmd ignored"

<a id="D115"></a>

### D115 -- A directory as :e argument or command-line file is loaded as raw bytes [FIXED]
- Kind: behavioral
- Operation(s): `:e dir`; `vi dir`
- Fixture: `M` plus a directory `sub/` ; modesearch directory `d/`
- Keys: `":e sub\r"` ; args `d` or `d a.txt`, then `":w\r"` ; `":r sub\r"`
- nvi: "Warning: sub is not a regular file." with "sub: unmodified, UNLOCKED: line 1" (an overlay with 2 files) and an empty buffer. `:w` -> "Error: d: Is a directory." `:r sub` -> "Only regular files and named pipes may be read".
- govi: replaces the buffer with the directory's raw bytes ("sub: 1 lines, 128 characters"), and the screen shows garbage or blanks. `:w` -> "rename .../.govi-NNN .../d: file exists". `:r sub` -> "read /.../sub: is a directory" (cosmetic).
- Reproduced: 3/3
- Fixed (2026-12-07): a directory (file argument, `:e`, `:E`) is edited as an empty buffer with "Warning: d is not a regular file"; a write to it fails with "Error: d: Is a directory"; `:r` of a file that is not a regular file or FIFO fails with "Only regular files and named pipes may be read". nvi's "UNLOCKED" status text is not copied ([D193](#D193)). Test: engine/arglist_test.go TestDirectoryAsFile.
- Found by: exfile "edit -- `:e directory` loads the raw directory bytes"; modesearch "directory given as the file argument"

<a id="D116"></a>

### D116 -- :e +cmd runs on line 1 (nvi: on the last line); :e +N and :vs +N [FIXED]
- Kind: behavioral
- Operation(s): `:e +cmd`, `:Edit +N`, `:vs +N`
- Fixture: `B` (start `M`)
- Keys: `":e +s/bee/XX/ b.txt\r"` ; `":e +s/bee/XX/\r"` (on M) ; `":e +2\r"` ; `":Edit +2 b.txt\r"` ; `":vs +2 b.txt\r"`
- nvi: the command runs with the cursor on the last line: line 2 becomes `"XX2"` ("b.txt: modified: line 2"); on M, "No match found" at line 3. `:e +2` leaves the cursor on row 1. `:Edit +2 b.txt` cursor (13,0). `:vs +2 b.txt` is accepted.
- govi: runs on line 1 (`"XX1"`). `:e +2` scrolls so line 2 is at the top, cursor (0,0). `:Edit +2` cursor (12,0). `:vs +2` -> "Usage: :vs[plit] [file]".
- Reproduced: 3/3
- Notes: compare startup `-c`/`+cmd` in [D172](#D172).
- Added from the re-check of earlier documents (section 12): startup `+` and `+$` on a 30-line file at 12x40: nvi centers the last line (top `"line 25"`, cursor (5,0); 100 lines: top 95); govi puts it on the bottom row (top `"line 20"`, cursor (10,0); top 90). `:e! +20`: nvi centers line 20 at row 5; govi puts it on row 0. `+20` and `-c 40` match (corr, NVI_CORRECTNESS_REVIEW #21, 2/2).
- Fixed (2026-12-07): `:e +cmd`, `:E +cmd` and `:vs +cmd` start at column 0 of the last line (nvi E_MOVETOEND), and a failing +cmd is the command's error (in batch it stops the script). `:vs` accepts +cmd. Placement follows nvi: top for a newly edited file, centered on a re-edit (`:e +2`, `:e! +20`), the normal scroll for a new screen (`:Edit +2` gives (13,0)). Startup `+`/`+$` is centered (see [D172](#D172)). Tests: engine TestEditPlusCmdRunsOnLastLine, TestEditPlusNPlacement, TestVsplitPlusCmd, TestStartupCmdCentersFirstScreen. All five repro keys and the re-check cases match nvi in goterm.
- Re-checked (research agent r4excfg, 2026-12-08): `-t tag` has the same placement difference ([D393](#D393)).
- Found by: exfile "edit -- +cmd runs on the last line in nvi"

<a id="D117"></a>

### D117 -- :f does not expand # or %, and does not check its arguments [FIXED]
- Kind: behavioral
- Operation(s): `:f[ile]`
- Fixture: start `M`, then `":e b.txt"`
- Keys: `":f #\r"` ; `":1f\r"` ; `":f a b\r"` ; `":f! zz\r"`
- nvi: renames to the alternate file name ("main.txt: name changed, unmodified: line 1 of 2 [50%]."). `:1f`, `:f a b`, and `:f! zz` -> "Usage: f[ile] [name]."
- govi: renames the buffer to the literal `"#"`. It accepts all the others (`:f a b` renames to `"a b"`).
- Reproduced: 3/3
- Fixed (2026-12-07): `:f` expands % / # / globs; an address, ! or two names give "Usage: f[ile] [name]"; every rename sets name-changed; naming a temporary buffer makes it an ordinary file. Tests: engine/arglist_test.go TestFileCommandArguments, TestFileCommandNamesTemporary.
- Found by: exfile "file -- % and # not expanded; argument-count checks missing"

<a id="D118"></a>

### D118 -- :cd does not expand %, and accepts a range or extra arguments [FIXED]
- Kind: behavioral
- Operation(s): `:cd` `:chdir`
- Fixture: `M` plus `sub/`
- Keys: `":cd %\r"` ; `":cd sub deep\r"` ; `":1cd sub\r"`
- nvi: "Error: main.txt: Not a directory" ; "Usage: cd[!] [directory]" (both)
- govi: tries a literal `"%"` ; changes directory, or silently ignores the range
- Reproduced: 3/3
- Fixed (2026-12-07): :cd expands % / # / globs and takes at most one name ("Usage: cd[!] [directory]"); a range is a usage error; a failure is "Error: dir: \<strerror>" (ex_cd.c M_SYSERR). In batch, system errors print as "Error: script, N: ...". Tests: TestExCdArgument, TestRun_exBatchSysErrPrefix.
- Found by: exfile "cd/chdir -- % not expanded; range / extra args accepted"

<a id="D119"></a>

### D119 -- :display b: format, and the default and numbered buffers are missing [FIXED]
- Kind: behavioral
- Operation(s): `:display b[uffers]`
- Fixture: `M`
- Keys: `"yyjdd\"ayy:display b\r"` ; after only `"yy"`, `"dd"`, `"3yy"`, or `":1,2d x"`
- nvi: lists the named buffers, numbered buffer 1, and the "default buffer" in the overlay. Each has a header (`"********** a (line mode)"`) followed by the text, with control characters escaped (`"a^Ib"`), multi-line contents, and "(character mode)" for characterwise yanks.
- govi: one line per buffer (`"a  three"`). The unnamed yank, `dd`, and numbered delete buffers are not listed, so after just `yy` it says "No cut buffers to display". Tabs print as spaces, and long lines are cut instead of wrapped.
- Reproduced: 3/3
- Notes: nvi `ex/ex_display.c`.
- **Decided -- deferred -- do not fix without discussion:** `:display` formats were deliberately deferred: "do NOT fix without discussion". Decided by: earlier session. Source: qa/CORNERS.md Part C #8.
- **Decided (user, 2026-12-10, parked doc):** follow nvi: `:display b` lists the named, numbered and default buffers in nvi's format.
- Fixed (2026-12-10, user: follow nvi): `:display b` lists the named buffers, then the numbered ones, each newest created first as in nvi's buffer list, then the default buffer (the latest cut); each under "********** x (line mode|character mode)", with control characters as ^X. After a plain `yy` the default buffer is listed. The register set keeps nvi's list order (session snapshots save it; an older snapshot restores in name order). Tests: engine/displaycmd_test.go TestDisplayBuffersNvi, TestDisplayBuffersVi; engine/register/order_test.go TestOrder.
- Found by: exfile "display b -- format, and default/numbered buffers missing"

<a id="D120"></a>

### D120 -- :display c / s: status row vs overlay [FIXED]
- Kind: cosmetic
- Operation(s): `:display c`, `:display s`
- Fixture: `M`
- Keys: `":display c\r"` ; `":display s\r"` (with a background screen)
- nvi: "No cscope connections" on the status row (no prompt); the screen name on the status row.
- govi: an overlay ("No cscope connections." + "Press any key"); the overlay with a prompt.
- Reproduced: 3/3
- **Decided -- deferred -- do not fix without discussion:** `:display` formats (see D119). Decided by: earlier session. Source: qa/CORNERS.md Part C #8.
- **Decided (user, 2026-12-10, parked doc):** follow nvi: `:display c` and `:display s` show one line on the status row when it fits.
- Fixed (2026-12-10, user: follow nvi): already matched at HEAD 82ce08b, by the vs_msg port (2026-12-07): `:display c`, `:display s` (one and two background screens), "No cscope connections." and one connection all show one status-row line. Re-probed by the fixdisplay agent; no change needed.
- Found by: exfile "display c / s -- cosmetic"

<a id="D121"></a>

### D121 -- Two screens on the same file hold independent copies (not a shared buffer) [FIXED]
- Kind: behavioral
- Operation(s): `:Edit` / `:vs` with no file (same file in a new screen)
- Fixture: `M`
- Keys: `":Edit\rdd\x17x"` ; `":vs\rx"` ; `":vs\rdd\x17"` ; `":Edit\rdd:q\r"` ; `":Edit\rdd:w\r\x17:w\r"` ; `"x:Edit\r"`
- nvi: both screens show the same buffer: an edit in one appears in the other; `:q` of one screen keeps the modified buffer (it prompts); `:w` in either screen writes the edited text.
- govi: each screen has its own copy: the other screen keeps the pre-edit text; `x:Edit` shows `"one"` in the new split while the buffer is modified; **`:w` in the stale screen writes the old text back** (main.txt stays `"one\ntwo\nthree\n"` instead of `"two\nthree\n"`).
- Reproduced: 3/3
- Fixed (2026-12-07): screens now share a per-file record (new engine/exf.go, modelled on nvi's EXF): text, undo log, marks, name, modified state and file handle are shared; cursor, top line, options and argument list stay per screen. `:Edit`/`:vs` with no name share the current file; `:E file`, `:vs file`, `:e`, `:n`, tags and `^^` share a file already open elsewhere (same device/inode). Edits through one screen move the other's top line and cursor (also on undo/redo, via a new `undo.Log.OnLine` hook). The stale-screen `:w` data loss is gone. Remaining probe differences are display timing; the [D122](#D122) interaction was fixed the same day. Tests: engine/exf_test.go, TestOnLineHook.
- Found by: exfile "Edit/split on the same file -- not a shared buffer"

<a id="D122"></a>

### D122 -- :q after :bg exits the editor; ^^ after :bg [FIXED]
- Kind: behavioral
- Operation(s): `:bg`, then `:q` or `^^`
- Fixture: `M`, `B`
- Keys: `":Edit b.txt\r:bg\r:q\r"` ; `"x:bg\r:q!\r"` ; `":bg"` then `"\x1e"`
- nvi: the backgrounded b.txt screen comes back (b.txt shown). `^^` edits b.txt.
- govi: exits. `^^` -> "No alternate file".
- Reproduced: 3/3
- Fixed (2026-12-07): quitting the last displayed screen (`:q`, `:q!`, `:wq`, `:x`, `ZZ`) brings back the first background screen (the one hidden longest ago) instead of exiting, as nvi's `vi()` does with `vs_discard` and `vs_swap` (finishQuit in engine/split.go; the `:fg` swap is now the shared replaceScreen). The editor exits only when no screen is hidden, so a modified file held only by a background screen is no longer lost. `exfSurvivesQuit` is gone; `:q` uses plain `exfShared`. `:E file` and `:vs file` set the alternate name of the screen they ran in (nvi ex_edit set_alt_name), so `^^` after `:bg` edits b.txt; the new screen still has none ([D040](#D040), unchanged). The key string `"x:bg\r:q!\r"` exits in both editors (`:bg` fails with one screen); the intended `":Edit b.txt\rx:bg\rx:q!\r"` now matches. Left: message wording ([D194](#D194)), `:di s` display ([D120](#D120)). Tests: engine/bgquit_test.go (5 tests), TestSharedQuitWithOnlyBackgroundShare (rewritten). (`:di s` done since: matches nvi, 2026-12-29.)
- Found by: exfile "bg -- :q after :bg exits the editor"

<a id="D123"></a>

### D123 -- A new screen from :Next / :Edit does not inherit the argument list [FIXED]
- Kind: behavioral
- Operation(s): `:Next` `:Edit` + `:args` `:rew` `:q`
- Fixture: args `M B C`
- Keys: `":Next\r:args\r"` ; `":Edit b.txt\r:rew\r"` ; `":Next\r\x17:q"`
- nvi: the new screen has the arg list (`:args` shows `"[b.txt]"`, and `:q` reports "2 more files to edit."); `:rew` rewinds.
- govi: `:args` -> "No files"; `:rew` -> "No files to edit"; `:Next ^W :q` leaves a different screen.
- Reproduced: 3/3
- Fixed (2026-12-07): every new screen (`:E`, `:N`, `:P`, `:vs`) has the argument list [its file] (nvi ex_N_edit). `:args` with no list says "No file list to display", `:rew` says "No previous files to rewind", and `:args` shows names as given (with directories). Tests: engine/arglist_test.go TestNewScreenInheritsArgList, TestArgsAndRewindWithoutList, TestArgsShowsNamesAsGiven.
- Found by: exfile "Next/Edit split -- file list not inherited by the new screen"

<a id="D124"></a>

### D124 -- :tag! / :tagpop! / ^] do not override a modified buffer [FIXED]
- Kind: behavioral
- Operation(s): `:ta!` `:tagp!` `^]` with a modified buffer
- Fixture: sorted tags file (exfile: `bar b.txt 2`; `baz c.txt /^see2$/`; `foo main.txt /^two$/`; `:set tags=tags`) ; modesearch: tags `foo c.c /^void foo/`, `main c.c`, `beeq b.txt 2`
- Keys: `"x:ta! bar\r"` ; `":ta bar\r"` then `"x:tagp!\r"` ; `"x:tag! main\r"` ; c.c modified: `"x/foo\r\x1d"` (tag target in the same file)
- nvi: forces, discarding the change: jumps to b.txt line 2, back to main.txt, or to c.c. Within the same file, `^]` jumps to line 5.
- govi: "No write since last change"; stays put.
- Reproduced: 3/3
- Fixed (2026-12-07): `:tag!`, `:tagpop!` and `:tagtop!` force, and a jump or pop within the current file needs no permission (nvi ex_tag_nswitch, tag_pop). Test: engine/tagstack_test.go TestTagForceOverridesModified.
- Found by: exfile "tag/tagpop/tagtop -- `!` does not force over a modified buffer"; modesearch ":tag! / ^] / :tagnext with a modified buffer or empty stack"

<a id="D125"></a>

### D125 -- Tags: :tagp arguments, the tag stack, path resolution, unsorted files, line past EOF [KEEP (one-character tags file name)] [FIXED]
- Kind: behavioral
- Operation(s): `:tagp` `:Ta` `:display t` `:ta` `:tagnext` `^]`; the `tags` option
- Fixture: as in [D124](#D124) ; normmisc: an unsorted tags file (`"foo"`, `"bar"`), cursor on `bar`
- Keys / nvi / govi:
  - `":tagp b.txt"`: nvi pops to the entry for b.txt; govi pops one level (to c.txt).
  - `":tagp zzz"`: nvi "No file zzz on the tags stack to return to; use :display t[ags]"; govi pops.
  - `":Ta bar"` then `":tagp"`: nvi returns; govi "The tags stack is empty".
  - `":display t"`: nvi lists newest first with `*` after every file name (`"1 c.txt* baz / 2 b.txt* bar / 3 main.txt*"`); govi omits the origin entry and the `*`.
  - `tags=sub/tags` with entry `"foo ../main.txt 2"`: nvi resolves relative to the tags file's directory; govi resolves relative to cwd (and opens a nonexistent `../main.txt`).
  - Unsorted tags file, `"j\x1d"` or `:ta`: nvi "bar: tag not found" (binary search); govi finds it.
  - Tag line number past the end of the file: nvi "pp: the tag's line number is past the end of the file" (cursor stays); govi silently goes to the last line.
  - `":ta foo bar"`: nvi usage error; govi "foo bar: tag not found". `":ta"` with no previous tag: nvi "No previous tag entered"; govi "tag: missing tag name".
  - `":tag main"`, `":tag foo"`, `":tagpop"`, `":tagnext"`: nvi "Already at the last tag of this group."; govi "The tags stack is empty".
- Reproduced: 3/3 (the tagnext case: 1 + 2 runs)
- Notes: with a sorted tags file, push, `^T` pop, an empty stack, nested pops, and line-number/pattern lookups match.
- Added from the re-check of earlier documents (section 12): `:display t` after `":cs add /tmp/gd1cs\r:cs find g bar\r"`: nvi `"1  /tmp/gd1cs/b.c*   g bar"` (with the query), govi shows only `bar` (gd1, GOTERM #48, 3/3; parity saw the same with `c helper`).
- **Decided -- deferred -- do not fix without discussion:** Only the `:display t` format sub-case is deferred (see D119); the tag-stack behavior sub-cases were not. Decided by: earlier session. Source: qa/CORNERS.md Part C #8.
- Fixed (2026-12-07), except `:display t` ([DISCUSS FIRST], unchanged): `:tagp file|number` (nvi ex_tag_pop); each stack entry keeps its tag group, so `:tagnext` works after a pop; new screens copy the tag stack, group and last tag (ex_tag_copy), so `:Ta bar` then `:tagp` returns; relative paths resolve against the tags file's directory (ctag_file); the tags file is searched with nvi's binary / linear search, so unsorted files miss entries as in nvi; a line past EOF reports "X: the tag's line number is past the end of the file"; `:ta a b` is a usage error; a bare `:ta` repeats the last tag ("No previous tag entered"). Also the cursor lands on the first nonblank. Not copied (nvi bug; the user may decide otherwise): with two jumps on the stack, nvi's `:tagp 4` reads past the end of its list and does nothing; govi says "Less than 4 entries on the tags stack". `:tagp 1` pops one entry, as in nvi (its manual implies it should do nothing). Left: `^]` uses the whole word (nvi: from the cursor to the end of the word); corrupt tags lines are skipped silently (nvi reports them); nvi ignores a one-character tags file name. Tests: engine/tagstack_test.go TestTagPopArguments, TestTagStackKeepsGroups, TestTagAddresses, TestTagFileLookup, TestCtagSearchFile.
- Re-checked (research agent r4excfg, 2026-12-08; catmerge, HEAD 27ed928): `tags=` with 2-3 files, missing files, entries relative to the tags file, pop / next / prev with counts, `:tagtop`, `^T`, taglength 0-4 and 10 with `:tag`, `^]` and `-t`, and the common address forms match (about 110 cases; `:display t` still differs). New residue: `:Ta bar` then `:tagp` returns, but to a different line when the tag target is in another file ([D395](#D395)); a tag jump does not set the search pattern ([D397](#D397)); exotic address forms ([D396](#D396)); `:tag` into another file is placed differently ([D393](#D393)).
- **Decided (user, 2026-12-10, parked doc):** follow nvi for `:display t`: newest first, with nvi's `*` and the starting entry.
- Fixed (2026-12-10, user: follow nvi): `:display t` lists the tag stack newest first, every match of each group (number on the first line only), `*` on the current match, and the starting entry last. Columns as in nvi: name in 30 columns or "..." plus its last 26 characters, the tag from 55 columns on, cut to cols-35. "Display too small." at 34 columns or fewer, also printed in a script (an error message from a command that succeeds is printed in batch mode, as nvi's msgq drops only M_INFO; hunt2's 1103-case batch sweep is unchanged by this). A match current when a jump left it is named by the file left ([D520](#D520)). A cscope group shows its query ("g bar"). Tests: engine/displaycmd_test.go TestDisplayTagsNvi, TestDisplayTagsGroups, TestFormatTagLine, TestDisplayTagsCscopeQuery, TestDisplayTagsTooSmallBatch.
- KEEP (user, 2026-12-29): govi reads a tags file whose name is one character long (`:set tags=t`). nvi drops it without a word (ex_tagf_alloc keeps a name only if its length is `> 1`, meaning to skip empty ones; nvi bug). Do not ask about it again.
- Found by: exfile "tag/tagpop/tagtop -- ... argument handling"; normmisc "^] -- tags file lookup"; modesearch ":tag! / ^] / :tagnext with a modified buffer or empty stack"

<a id="D126"></a>

### D126 -- :so of a file that sources itself hangs govi [FIXED]
- Kind: behavioral
- Operation(s): `:so[urce]`
- Fixture: `M` and `s.ex` = `"1d\nso s.ex\n"`
- Keys: `":so s.ex\r"`
- nvi: ends with "s.ex, 1: Illegal address: the file is empty."
- govi: **never returns**: the screen freezes at `":"` and further keys are ignored.
- Reproduced: 3/3
- Fixed (2026-12-07): the hang is gone: `:so` now stops at the first error ([D127](#D127)) and has a nesting limit of 1000 (nvi has none; a file that only sources itself loops forever in nvi, and used to overflow govi's stack). The final message still differs ("s.ex, 2: s.ex: too many nested source commands" vs nvi's "s.ex, 1: Illegal address: the file is empty") because govi's `1d` on an empty buffer did not fail ([D100](#D100)). Since the D100 fix (same day), `1d` on the emptied file fails, so the final message is nvi's "s.ex, 1: Illegal address: the file is empty". Tests: TestExSourceRecursion, TestExSourceEmptiesFile.
- Found by: exfile "source -- error does not abort the file; output lost; recursion hangs"

<a id="D127"></a>

### D127 -- :so does not stop at an error, loses its output, and handles arguments differently [FIXED]
- Kind: behavioral
- Operation(s): `:so[urce]`
- Fixture: `M` and `s.ex` = `"set nu\nbogus\n3d\n"` ; `"p\n2p\n"` ; `"=\n$=\n"` ; `"%p\n1d\n"`
- Keys: `":so s.ex\r"` ; `":1so s.ex\r"` ; `":so ~/s.ex\r"` ; `":so %\r"`
- nvi: stops at the first error ("s.ex, 2: The bogus command is unknown."), so line 3 is **not** deleted. `p\n2p` shows `"one two"` in the overlay with a prompt. `:1so` -> usage error. `~` is expanded. `:so %` sources main.txt ("main.txt, 1: The one command is unknown").
- govi: keeps executing and **deletes line 3**. It prints the error as `":govi: s.ex:2: The bogus command is unknown"` on row 22, in the text area. The print output is lost (nothing shown). `:1so` runs. `:so ~/s.ex` -> "open .../~/s.ex". `:so %` tries a literal `"%"`.
- Reproduced: 3/3
- Notes: an a/i input mode inside a sourced file is odd in both and differs: nvi says "Entering ex input mode.", govi "The new command is unknown".
- Fixed (2026-12-07): `:so` rewritten (engine/startup.go): the first error stops the file and anything that sourced it, reported as "file, line: ..."; print output is shown; `:1so` and a bare `:so` are usage errors; `%` and `~` are expanded; a missing file says "No such file or directory"; a bare address line does not print. Remaining differences are in the ex-overlay display and also happen from a plain `:` line. Tests: TestExSourceStopsAtError, TestExSourceArgs, TestExSourceOutput, TestRun_exBatchSourceError.
- Found by: exfile "source -- error does not abort the file; output lost; recursion hangs"

<a id="D128"></a>

### D128 -- :mkexrc is not implemented in govi [FIXED]
- Kind: behavioral
- Operation(s): `:mkexrc`
- Fixture: `M`
- Keys: `":mkexrc x.rc\r"` ; `":mkexrc! b.txt\r"` ; `":mkexrc\r"` ; `":mkexrc a b\r"`
- nvi: writes x.rc with `set` lines plus map/abbreviate lines ("New exrc file: x.rc"). An existing file without `!` -> "b.txt exists, not written; use ! to override". No argument or two arguments -> "Usage: mkexrc[!] file".
- govi: "The mkexrc command is unknown".
- Reproduced: 3/3
- Fixed (2026-12-07): `:mkexrc[!] file` writes abbreviations, maps, input maps and every saveable option in nvi's order and format (ex_mkexrc, seq_save, opts_save); govi's GUI options and nvi's NOSAVE options are left out so nvi can read the file. Code: engine/mkexrc.go. Test: engine/arglist_test.go TestMkexrc.
- Fixed (2026-12-07), reading back: `:set` now takes the backslash-blank ([D137](#D137)), and `set nosecure` is left out of the file. Not copied (nvi bug): nvi writes `set nosecure`, which its own :set refuses ("the secure option may not be turned off"), so sourcing nvi's :mkexrc file stops at that line and discards the rest; govi's file reads back whole. Test: engine/arglist_test.go TestMkexrc sources the whole file.
- KEEP (user, 2026-12-29): govi takes `set nosecure` while `secure` is off, as there is nothing to turn off, and reads nvi's :mkexrc file to its end (with [D561](#D561) for `set nomodeline`); nvi stops in it. With `secure` on it is refused as before ([D145](#D145)). Do not ask about it again. Test: TestSetNoSecureWhenOff.
- Found by: exfile "mkexrc -- command missing"

<a id="D129"></a>

### D129 -- :r: the no-argument form, :r! without a space, cursor after multi-line :r !cmd, unnamed buffer [FIXED]
- Kind: behavioral
- Operation(s): `:r[ead]`
- Fixture: `M`, `B`
- Keys: `":r\r"` ; `":r!echo hi\r"` ; `":2r !printf 'x\\ny\\n'\r"` ; in an unnamed empty buffer (no file argument): `":r b.txt\rx"`
- nvi: `:r` reads the current file after the cursor line (3 lines inserted; the cursor moves to line 2). `:r!echo hi` inserts `"hi"`. The multi-line read leaves the cursor at (3,0), on the last line read. In the unnamed buffer the cursor is on line 1.
- govi: `:r` -> "Filename required". `:r!echo hi` -> "echo hi: expanded into too many file names". The cursor is at (2,0), on the first line read. In the unnamed buffer the cursor is on line 2 (so `x` deletes in `"bee2"`).
- Reproduced: 3/3
- Notes: single-line results and `:r file` agree. The `:r file` message difference is in [D211](#D211).
- nvi-bug review (nb2): **possibly nvi bug**, confidence low-medium. POSIX puts the cursor on the first line read in visual mode, as nvi does for :r file; nvi's filter read deliberately uses the last line (ex_filter.c:167), so govi's first-line result is the POSIX one. Recommendation: needs a decision; nvi's choice is explicit in the source.
- Note (2026-12-07): the unnamed-empty-buffer `:r` cursor now matches nvi (D100 fix).
- Fixed (2026-12-07): `:r!cmd` is the filter form (the parser no longer takes `!` as force for read; nvi syntax "s"); a bare `:r` reads the current file, and an unnamed buffer reads nothing with no error; the cursor goes to the last line read in ex mode, and in vi to the first line read (keeping the column for a file read, the first nonblank for a filter read), or to the address when nothing is read; the `:r !` usage text is nvi's; in ex mode the filter form autoprints. Tests: engine/exrange_test.go TestExReadForms, TestExReadCursor; conformance read-current-file, read-file-cursor.
- Decided (2026-12-07): follow nvi. After `:r !cmd` in vi the cursor goes to the first nonblank of the last line read (ex_filter.c FILTER_READ), not the first line read as POSIX and `:r file` have it. Test: TestExReadCursor.
- Left: in batch `-s`, nvi prints the filter's `!` line after `:r !cmd` and govi does not; in vi, after `:r !!` or `:r !echo %` govi leaves the expanded `!cmd` on the status line where nvi's is blank. (The batch part done since: matches nvi, 2026-12-29.)
- Found by: exfile "read -- no-arg form, `!` without space, cursor after multi-line :r !cmd, empty buffer"

<a id="D130"></a>

### D130 -- :su is parsed as substitute instead of suspend [FIXED] [KEEP (:sub, :vg)]
- Kind: behavioral
- Operation(s): `:su[spend]`
- Fixture: `M`
- Keys: `":su\r"`
- nvi: suspends (no message).
- govi: "No previous substitution".
- Reproduced: 3/3
- Notes: `:stop` and `:suspend` match.
- Fixed (2026-12-07): :su is suspend and :st is stop (nvi looks names up in table order, and its substitute entry is "s"). Left: nvi does not know :sub / :substitute (decision needed), and in batch govi's :su fails with "Suspend not supported" where nvi does nothing. Test: TestExSuspendAbbreviation. Not changed, for the user: nvi does not know `:sub`, `:subs`, `:substitute` ("The sub command is unknown"); govi takes them as substitute. (Done since, 2026-12-29: `:su` in batch fails in both.)
- Re-checked (research agent r1term, 2026-12-08; catmerge, HEAD 27ed928, 6 commands): the "Left" note is only half right. In batch, govi's `:stop`, `:suspend`, `:su`, `:st`, `:stop!` and `:suspend!` give "script, N: Suspend not supported" and exit 1, aborting the script. nvi "does nothing" only when there is no job control (outside a tty it prints the output of the rest of the script and exits 0: `stop`, `1p`, `q` prints "line one"). Run from an interactive job-control shell, nvi's batch `stop` really stops the job (cl_suspend, SC_EX branch: kill(0, SIGTSTP)) and `fg` goes on with the script. Fable's view: follow nvi at least by not failing (no message, go on); a real stop in batch is optional and cheap. See the question in section 7.
- **Decided (user, 2026-12-08):** the batch `:stop` / `:suspend` part follows nvi: the script goes on ([D369](#D369)). `:sub` / `:vg` are still undecided.
- Fixed (2026-12-08, user: the batch part follows nvi): batch :stop, :suspend, :su, :st and their ! forms stop the job with SIGTSTP, as nvi's cl_suspend does; the script goes on after fg, or at once where nothing can stop it. Autowrite and the readonly refusal apply. :sub / :vg are still undecided. Tests: TestRun_exBatchStopGoesOn, TestBatchStopStopsTheJob.
- **Decided (user, 2026-12-09):** keep govi's `:sub`...`:substitute` and `:vg`...`:vglobal` ("there is no harm").
- Found by: exfile "su -- abbreviation of suspend parsed as substitute"

<a id="D131"></a>

### D131 -- Ex file commands accept ranges and arguments nvi rejects [FIXED]
- Kind: behavioral
- Operation(s): `:f` `:cd` `:so` `:set` `:version` `:prev` with a range or an extra argument
- Fixture: `M`
- Keys: `":1,2f\r"` ; `":1cd sub\r"` ; `":1so s.ex\r"` ; `":1set ai\r"` ; `":1version\r"` ; `":version x\r"` ; `":prev +2\r"`
- nvi: "Usage: ..." for each (e.g. "Usage: [Pp]rev[ious][!].", "Usage: version").
- govi: accepts the command and ignores the range or argument.
- Reproduced: 3/3
- Fixed (2026-12-07): an address on a command that takes none (nvi: no E_ADDR flag) and an argument to one whose syntax is "" or "!" are "Usage: \<nvi usage>" (checkSyntax in engine/ex.go); :* keeps D084. usageError uses nvi's usage text. Test: TestExNoAddressOrArgUsage.
- Found by: exfile "misc"; exfile "help / version / ..."; exfile "set -- syntax differences"

<a id="D132"></a>

### D132 -- :preserve / :recover: recovered content [KEEP (format)]
- Kind: behavioral
- Operation(s): `:pre[serve]` `:rec[over]`
- Fixture: `M` ; `a.txt` (each editor uses a private recovery dir)
- Keys: `"x:preserve\r:recover! main.txt\r"` ; batch `"1d\npreserve"` then recover
- nvi: ends with an empty buffer ("main.txt: modified: line 1"), or a "Press any key to continue:" prompt. In batch mode its recovery db file was 0 bytes and the recovered buffer was empty.
- govi: 'Recovered "main.txt" (3 lines); write to save', with the modified text.
- Reproduced: 1/1 (unverified). Both agents saw this, but modesearch judged the nvi side unreliable in this environment; treat recovered content as untested.
- Notes: the message differences (`:pre` unmodified, `:recover` with no argument) are in [D135](#D135).
- nvi-bug review (nb2): **likely nvi bug (in the oracle build; regression vs 1.81.6)**, confidence medium. now verified: the oracle's :preserve leaves a 0-byte backing db, so :recover yields an empty buffer; nvi 1.81.6 recovers the text like govi. Treat as an oracle (bundled db1) bug, not a target. Recommendation: govi keeps its current behavior (recover the text).
- **Decided -- keep govi's behavior:** The recovery file format is govi's own (see D244). The oracle's empty recovered buffer is an oracle bug (nvi-bug review), so govi recovering the text is right. Decided by: earlier session. Source: README.md; docs/parity.md; historical/GOTERM_DIVERGENCES.md #52.
- Re-checked (research agent r2timing, 2026-12-08; not re-run at HEAD): the oracle's empty recovery is now pinned to two regressions in the bundled db.1.85 shim (commit 83b7e5e7): `common/vi_db1.c` db_init sets `oinfo.bfname` only when recovering, so a normal edit gets an anonymous in-memory tree (db.1.85 bt_open.c:206-212), and `common/recover.c:260` rcv_sync calls `db->sync(db, 0)` where 1.79 passed R_RECNOSYNC (rec_close.c:125-129 returns at once for R_INMEM). No flow gets text out of a first-generation recovery. "Reproduced" can become 3/3. A second-generation recovery (recover, edit, SIGTERM without `:pre`, recover again) gives the oracle real content, and content, cursor (line 1, column 0), modified flag and undo match govi 3/3; nvi 1.81.6 matches govi in 6 first-generation flows. The KEEP is right: an empty recovered buffer is lost data.
- Found by: exfile "help / version / pre / recover / ..."; modesearch ":preserve / :recover"

<a id="D133"></a>

### D133 -- ZQ [FIXED]
- Kind: cosmetic
- Operation(s): `ZQ` (and `Zq`, `Zx`, `Z<Esc>`)
- Fixture: `M` ; `a.txt` ; normmisc fixture
- Keys: `"xZQ"` ; `"ZQ"` ; `"Zx"`
- nvi: "Usage: ZZ" on the status row; the editor stays and nothing changes (also `Zq`, `Zx`).
- govi: also stays and changes nothing (buffer and file untouched), but shows no message and rings the bell.
- Reproduced: 3/3 (recheck: burst and separate keys, modified and unmodified buffer)
- Notes: resolved conflict. exfile's report that govi "quits without saving" could not be reproduced in any variant; its harness probably sent the quit. `Z<Esc>` and `ZZ` after `x` match.
- Fixed (2026-12-08): with [D036](#D036): `ZQ`, `Zq`, `Zx` say `Usage: ZZ`, no bell. Tests: engine/l5msgs_test.go TestZOtherThanZZIsUsage.
- Found by: exfile "misc"; modesearch "Q / ^^ / ^] / ZZ with a count" (Also ZQ, Zx); normmisc Cosmetic ("Z" + unknown key) and Coverage (ZZ: "ZQ etc. cosmetic")

<a id="D134"></a>

### D134 -- :exusage / :viusage text [FIXED]
- Kind: cosmetic
- Operation(s): `:exu[sage]` `:viu[sage]`
- Fixture: `M`
- Keys: `":exusage\r"` ; `":exusage set\r"` ; `":viusage\r"` ; `":viusage a\r"` ; `":exusage script\r"` ; `":exusage set unset\r"` ; `":viusage [\r"`
- nvi: right-aligned names with nvi's descriptions (`"   append: append input to a line"`), and `"Command: ..."` / `"  Usage: [line [,line]] w[rite][!] [ !cmd | [>>] [file]]"`. viusage: `"  Key: a append after cursor"` / `"Usage: [count]a"`. It has entries for script, Next, and z. `":viusage ["` -> "The [ key has no current meaning".
- govi: its own wording and left alignment (`"abbreviate:     define an input abbreviation"`, `"Usage: :[range] w[rite][!] [file]"`) and a different command set. `":exusage script"`, `Next`, and `z` -> "The script command is unknown". `":viusage ["` shows the `[[` usage. Bad-argument usage line: "Usage: viusage [key]" vs nvi "Usage: [viu]sage [key]".
- Reproduced: 3/3
- Added from the re-check of earlier documents (section 12): `:viusage` does not list `^\`, although `^\` works (gd2, GOTERM Undocumented).
- Fixed (2026-12-08): :exusage and :viusage are ports of nvi's ex_usage / ex_viusage with tables taken from nvi's ex/ex_cmd.c and vi/v_cmd.c (engine/exusage_tables.go); batch output is identical. govi's own `gui` command stays in the list. Tests: engine/l5msgs_test.go TestExusageViusageNvi.
- Found by: exfile "exusage / viusage -- all text differs"

<a id="D135"></a>

### D135 -- :help, :version, :preserve, :recover, :resize, :open, :perl, :tcl, :cscope, :script: message text [OUT OF SCOPE (:open :perl :perldo :tcl :script)] [FIXED]
- Kind: cosmetic
- Operation(s): the listed ex commands
- Fixture: `M`
- Keys / nvi / govi:
  - `":help x"`: "Usage: he[lp]" / prints the help text.
  - `":version"`: "Version  (2026-06-23) The CSRG, University of California, Berkeley" / "Version govi-0.7.0 (unknown)".
  - `":pre"` (unmodified): "File preserved." / "No changes to preserve". `":pre x"`: usage / accepted.
  - `":recover"` (no argument): "Usage: recover[!] file." / tries the current file ("no recovery file for main.txt"). `":recover main.txt"` with none: "No files named main.txt, readable by you, to recover" / "no recovery file for main.txt".
  - `":resize +99"`, `"-99"`, `+3` in a vertical split: clamps silently / "The screen cannot grow", "The screen can only shrink to 1 rows". `":resize 0"`: "Count may not be zero" / silent. Usage "resize [+-]rows" / ":res[ize] [+-]rows".
  - `":pe"`, `":perl"`, `":perldo"` (and tc/tcl): "Vi was not loaded with a Perl interpreter" / "The pe command is unknown".
  - `":open"`, `":o"`, `":open /re/"`: "The open command is not yet implemented" / "The open command is unknown".
  - `":cs add ."`: "Error: ./cscope.out: No such file or directory" / "stat /.../cscope.out: no such file or directory".
  - `":sc"` / `":script"`: nvi "Error: pty: No such file or directory" (it cannot allocate a pty here) / "The sc command is unknown" (not implemented).
- Reproduced: 3/3
- Added from the re-check of earlier documents (section 12): a cscope query with no result (`:cs find g zzzz`, `:cs find d foo`, `:cs find i stdio`; also a `cscope -b -q` database): nvi `<dir>: "Unable to search database"`, govi "No matches for query" (gd1, GOTERM #48, 3/3; parity, 3/3).
- **Decided -- out of scope -- do not implement without asking:** The commands themselves are out of scope; matching nvi's messages for them is fine. `:help`, `:version`, `:preserve`, `:recover`, `:resize`, `:cscope` messages were not part of the decision. Decided by: unclear ("per project scope"; `:script` added by an agent). Source: commit b571974; README.md.
- Fixed (2026-12-08): `Usage: recover[!] file`, `Count may not be zero`, :resize errors only ring the bell unless `verbose` is set, the `:cs add` errors, and nvi's "The CSRG, University of California, Berkeley" in :version; :help, `:pre x` and the :cs messages already matched. Left: [D313](#D313) (`:pre` on an unchanged buffer) and [D314](#D314) (`:cs find` with no match, an nvi bug). Tests: engine/l5msgs_test.go TestRecoverResizeVersionMessages.
- **Decided (user, 2026-12-13):** `:version` must not name the CSRG or the University of California, Berkeley: govi does not come from there. Changed (2026-12-13): `:version` is "Version govi-X.Y.Z (date) [hash] [build state]" with no attribution (engine/version.go); the test now checks that neither name appears. This reverses the :version part of the 2026-12-08 fix.
- Found by: exfile "help / version / pre / recover / resize / open / perl / tcl / script -- messages"; modesearch ":preserve / :recover"

## 7. Options

<a id="D136"></a>

### D136 -- :set queries: several queries at once, noXXX?, a bare non-boolean name, "ic ?" [FIXED]
- Kind: behavioral
- Operation(s): `:set opt?` forms
- Fixture: any
- Keys: `":set ai? sw? ts?\r"` ; `":set ts? sw?\r"` ; `":set ic? ts? sw? ai?\r"` ; `":set nowrapscan?\r"` ; `":set nowrapsc?\r"` ; `":set sw\r"` ; `":set tags\r"` ; `":set wraplen\r"` ; `":set shell\r"` ; `":set ts?sw?\r"` ; `":set ic ?\r"` ; `":set ic\r:set ic ?\r"` ; `":set paragraphs? sections?\r"`
- nvi: shows every queried value on one status line, in option order, in 16-col columns (`"noautoindent    shiftwidth=8    tabstop=8"`). `noXXX?` queries XXX. A bare non-boolean name displays its value (`"shiftwidth=8"`, `tags="tags"`, `"wraplen=0"`). `"ts?sw?"` shows `tabstop=8`. `"ic ?"` shows `noignorecase`/`ignorecase`. `paragraphs? sections?` opens a two-line overlay with "Press any key".
- govi: shows only the last query (`"tabstop=8"`). `:set nowrapscan?` -> "set: no nowrapscan option: 'set all' gives all option values". A bare name -> "set: shiftwidth is not a boolean option". `"ts?sw?"` -> error. `"ic ?"` -> "set: : ambiguous". `paragraphs? sections?` prints both on one line.
- Reproduced: 3/3
- Fixed (2026-12-07): `:set` is a port of nvi's opts_set / opts_dump (common/options.c): queries are collected and shown together, in option order and nvi's column layout; a bare non-boolean name and `noXXX?` are queries; `?` may be a separate word; the list is command output, so it also appears in ex mode and in -s batch. Tests: engine/setopts_test.go TestSetQueries, TestSetQueryExOutput.
- Found by: exfile "set -- syntax differences"; options "multiple queries / query forms" and Cosmetic (`:set sw` bare); normmisc ":set with \" ?\""; insmap ":set wraplen (query without = or ?)"; motion "{ } [[ ]]" (paragraphs?/sections? display)

<a id="D137"></a>

### D137 -- :set parsing: continuing after an error, backslash escapes, ! suffixes, a range [OUT OF SCOPE (w300/w1200/w9600)] [FIXED]
- Kind: behavioral
- Operation(s): `:set` argument parsing
- Fixture: any
- Keys: `":set ai bogus sw=2\r:set sw?\r"` ; `":set tags=a\\ b\r:set tags?\r"` (also `EXINIT="set tags=a\\ b"`, `tags=/tmp/a\ b`) ; `":set ai!\r"` ; `":set! ai\r"` ; `":set wrapscan!\r"` ; `":set ws!\r"` ; `":1set ai\r"` ; `":set ts= 4\r"` ; `":set w300?\r"` ; `":set w1200=5\r"`
- nvi: applies `ai` and `sw=2` despite the error on `bogus`. `tags="a b"`. `ai!`, `set!`, and `ws!` -> errors ("set: no ai! option...", "no ! option"). `:1set` -> "Usage: se[t] ...". `ts= 4` -> two errors + a paging prompt. Accepts `w300?` and `w1200=5` silently.
- govi: stops at the error (sw stays 8). `tags="a\\"` (stores `a\`, then reports "b: ambiguous"). Accepts `ai!`, `set!`, and `ws!` silently (toggles or ignores the `!`). Accepts `:1set`. `ts= 4` -> one error. `w300?` -> "no w300 option".
- Reproduced: 3/3
- **Decided -- out of scope -- do not implement without asking:** Baud-rate window sizing is out of scope; accepting the names silently, as nvi does, does not conflict. Decided by: unclear. Source: historical/parity-new.md; docs/parity.md.
- Note (2026-12-07): the first key (continuing after an error) is fixed by the D145 change; TestSetContinuesAfterError covers it, but the key itself was not re-run against nvi.
- Fixed (2026-12-07), except the [OUT OF SCOPE] w300 / w1200 / w9600: words are split as nvi's argv_exp3 after ex.c's backslash rewrite (`tags=a\ b` is "a b"); there is no `name!` toggle and no `:set!` ("no ai! option", "no ! option"); `:1set`, `:set =`, `:set ts =4` give the usage line; every bad word is reported and the others still apply; a `<CR>` is part of a word. Not copied (nvi bug): nvi reads `\\` as a literal ^V, so it cannot read back a backslash from its own :mkexrc; govi reads one backslash. A CRLF .exrc or :so file now fails as in nvi (the reader keeps the CR since the D160 fix). Tests: engine/setopts_test.go TestSetBackslashQuotes, TestSetBangAndAddress, TestSetSeveralErrors, TestSetReadsMkexrcLines, TestSetCarriageReturnIsNotBlank.
- Found by: exfile "set -- syntax differences"; options "set parsing -- escapes and odd tokens"

<a id="D138"></a>

### D138 -- Option names: govi does prefix matching with "ambiguous" errors and resolves some names to the wrong option [FIXED]
- Kind: behavioral
- Operation(s): `:set` name lookup
- Fixture: any
- Keys -> nvi | govi: `":set ex?"` -> `noexrc` | "set: ex: ambiguous" ; `":set li?"` -> `lines=24` | ambiguous ; `":set tag?"` -> `tags="tags"` | ambiguous ; `":set wi?"` -> `window=23` | ambiguous ; `":set tty?"` / `":set ttytype?"` -> `term="goterm"` | `nottywerase` (wrong option) / no such option ; `":set to?"` -> timeout | `notildeop` (wrong option) ; `":set fe?"` / `":set ie?"` -> empty | `fileencoding="UTF-8"` ; `":set auto?"` -> no such option | ambiguous
- Reproduced: 3/3
- Notes: these abbreviations match: ai ap aw bf co ed eb ic opt para ro scr sect sh sm smd slow ts tl w wm wl ws wa re nu.
- Fixed (2026-12-07): names are looked up as nvi's opts_search does: its abbreviation list, then full names, then a unique prefix; an ambiguous prefix is just "no such option"; `to` is timeout. Left: `fe?` / `ie?` print nothing in the oracle only because it is built without USE_WIDECHAR; govi keeps showing them, as a wide-character nvi does. Test: engine/setopts_test.go TestSetOptionNames.
- Found by: options "abbreviation / name matching -- govi does prefix matching with \"ambiguous\" errors; nvi does not"

<a id="D139"></a>

### D139 -- Option values nvi rejects are stored silently by govi [OUT OF SCOPE (lisp, sourceany, modeline, msgcat)] [FIXED]
- Kind: behavioral
- Operation(s): `:set opt=value` validation
- Fixture: any
- Keys: `":set ts=-1"` (also `report=-3`, `wm=-1`, `wl=-1`, `keytime=-1`, `taglength=-1`, `hardtabs=-1`, `sidescroll=-5`, `window=-1`, `sw=-1`) ; `":set ts=+4"` ; `":set sidescroll=0"` ; `":set lisp"` ; `":set paragraphs=abc"` ; `":set sections=a"` ; `":set columns=0"` / `"=3"` ; `":set lines=0"` ; `":set term=foo"`
- nvi: "set: ts option: -1 is an illegal number." ; "the sidescroll option may never be set to 0." ; "The lisp option is not implemented." ; "The paragraph option must be in two character groups." ; "Screen columns too small, less than 20." ; "Screen lines too small, less than 1." ; `term=foo` ends the session with "ex/vi: Error: foo: No such file or directory".
- govi: no message; the value is stored. `term=foo` is ignored.
- Reproduced: 3/3
- Added from the re-check of earlier documents (section 12): `":set sourceany\r"`: nvi "set: the sourceany option may never be turned on." and it stays off; govi stores it (`:set sourceany?` -> `sourceany`). `":set msgcat=/nonexist\r"`: nvi "Error: /nonexist: record not found."; govi silent (pnew, 3/3).
- **Decided -- out of scope -- do not implement without asking:** The features behind `lisp`, `modeline`, `sourceany` ("security hazard; will never be implemented") and message catalogs are out of scope. Copying nvi's refusal/error messages for them does not conflict and was never decided either way -- ask. Decided by: unclear. Source: commit b571974; historical/parity-new.md; docs/parity.md.
- Fixed (2026-12-07), with nvi's messages and the old value kept: numbers must start with a digit (`-1`, `+4`, `0x10` refused) and overflow is refused; `sidescroll=0`; columns 20-500 and lines 1-500; paragraphs / sections of odd length. Left, needs a decision: `term=foo` (nvi ends the session; govi stores the value). lisp, sourceany, modeline, msgcat stay [OUT OF SCOPE] (nvi: "The lisp option is not implemented" but sets it; sourceany / modeline "may never be turned on"). Test: engine/setopts_test.go TestSetRejectedValues.
- Re-checked (research agent r4excfg, 2026-12-08; catmerge, HEAD 27ed928): nvi sets the lisp option and prints the message; no lisp behavior differs. The message question is [D398](#D398).
- Found by: options "option value validation -- govi accepts values nvi rejects (silently)"; exfile "set -- syntax differences" (`sw=-1`, `lisp`)

<a id="D140"></a>

### D140 -- The print / noprint string options [KEEP (control characters in print)] [FIXED]
- Kind: behavioral
- Operation(s): `:set print=` `:set noprint=`
- Fixture: any
- Keys: `":set noprint=b"` ; `":set print=x"` ; `":set print=\x01"`
- nvi: `print` and `noprint` are string options; `noprint=b` makes `b` display as `\x62` in the text.
- govi: `print=` is stored with no display effect. `noprint` -> "no noprint option".
- Reproduced: 3/3
- Fixed (2026-12-07) for noprint: it is an option, and its characters show as \xNN (\ooo with octal) on the screen and in :p / :l / :#. Left: noprint is not applied to messages or the colon line. Test: engine/setopts_test.go TestSetNoprintDisplay.
- Fixed (2026-12-29, user: follow nvi for ordinary characters): a character in `print` is shown as it is, also when `noprint` has it, whichever was set last (common/key.c v_key_name looks in `print` first). KEEP: a control character in `print` still shows as `^X`; nvi writes it to the terminal raw and counts one column for the two it takes, so the cursor goes wrong. Do not ask about it again. In `:p` nvi drops the backslash of some of the `\xNN` (`a\x62cx63`; nvi bug). Test: engine/setopts_test.go TestSetPrintDisplay.
- Found by: options "set parsing -- escapes and odd tokens"

<a id="D141"></a>

### D141 -- :set (no arguments) and :set all: listing contents [KEEP (filec default)] [FIXED]
- Kind: cosmetic
- Operation(s): `:set`, `:set all`; `-l` + `:set`
- Fixture: any ; modesearch `-l a.txt`, `-e a.txt`
- Keys: `":set\r"` at startup ; `":set ai ts=4 ...\r:set\r"` ; `":set all\r"` (24x80, 10 rows, 132 cols, 40 cols) ; args `-l a.txt` then `":set\r"`
- nvi: `:set` shows only the options changed from their defaults (`term="goterm"`; with `-l`: `"lisp nolock showmatch term=\"goterm\""`), on the status row if they fit. `:set all` shows 78 options in 5 column-major columns, then long strings one per line, ending with "Press any key to continue [: to enter more ex commands]:".
- govi: `:set` also lists `cdpath=":"`, `directory=...`, `scroll=11`, and `shell="/bin/zsh"` as changed, which triggers a paging overlay; columns are narrower (12 cols). `:set all` adds background, foreground, refresh, mode, tooltip, tooltipdelay, tooltipfile, fileencoding, and inputencoding, and lacks `noprint`. `filec="\t"` vs `""`; `directory` has no trailing slash; shellmeta is shown escaped. Pages end with "[q to quit]". The combined, modeline, sourceany, and w300/w1200/w9600 queries differ.
- Reproduced: 3/3
- Notes: options classed this as behavioral (display contents); exfile and modesearch classed it as cosmetic.
- **Accepted (do not fix)**, carried over from the Known/accepted list of the old GOTERM_DIVERGENCES.md (now `historical/`): the `filec` default of `<Tab>` in govi (completion on out of the box) is intentional. Completion itself matches when both editors set the same character. The other listing differences were not part of that decision.
- **Decided -- keep govi's behavior:** `filec` defaults to `<Tab>` in govi. The other listing differences were not part of the decision; the `w300`/`w1200`/`w9600`, `modeline` and `sourceany` lines are out of scope as options (see the bullets in D137/D139). Decided by: earlier session. Source: historical/GOTERM_DIVERGENCES.md Known/accepted; qa/CEDIT.md P12b; qa/REPORT.md set-all.
- Note (2026-12-07): `:set` with no arguments now matches nvi (values from the environment and the screen size count as defaults; term is always listed; nvi's opts_dump layout). `:set all` still differs in the decided items: govi-only options, fileencoding / inputencoding, modeline, filec ([KEEP]), paging. Test: engine/setopts_test.go TestSetChangedUsesEnvDefaults.
- Fixed (2026-12-08): `:set` lists only options changed from their defaults; `:set all` uses nvi's column layout for nvi's options, with govi-only options (and fileencoding, inputencoding, tooltip*) after them as a block of their own. Left: govi has no `modeline` option, so later columns shift by one entry. filec default KEEP. Tests: engine/exprint_test.go TestSetAllGoviOptionsLast; engine/optdisplay_test.go.
- Found by: exfile "set -- syntax differences" and "set all -- layout and content"; options ":set listing (`:set`, `:set all`) -- contents differ"; modesearch "-l and :set (no args) listing of changed options"

<a id="D142"></a>

### D142 -- :set lines= / columns= do not resize the screen [FIXED (one screen)]
- Kind: behavioral
- Operation(s): `lines` `columns`
- Fixture: `nl(100)` or one 120-char line
- Keys: `":set lines=10\r"` ; `":set columns=40\r"` ; `":set li=10 co=40\r"` ; `":set lines=40\r"`
- nvi: redraws the screen at the new size (10 body rows / wrapping at 40 cols); `:set lines?` -> `lines=10`.
- govi: the screen is unchanged; only the value is stored.
- Reproduced: 3/3
- Fixed (2026-12-07): `:set lines=N` / `columns=N` lay the screen out at that size, as nvi's screen restart does. The rest of the terminal is blank, ^D/^U scroll (lines-1)/2, `:set` lists the values as changed, and a terminal resize sets them back. Tests: engine/vimisc_test.go TestSetLinesColumnsResizes, frontend/tcell/screen_test.go TestSetLinesColumnsResizes. Still different: with split screens nvi backgrounds the other screens; `scroll` is re-derived; startup-file values are overridden by the terminal size.
- Also (hunt1, 2026-12-10): `:set columns=` larger than the terminal is [D506](#D506).
- Found by: options "lines / columns -- `:set lines=N` / `:set columns=N` do not resize the screen"; exfile "set -- syntax differences"

<a id="D143"></a>

### D143 -- leftright and sidescroll are not implemented [FIXED]
- Kind: behavioral
- Operation(s): `leftright` `sidescroll`
- Fixture: line 1 = 120 chars (`"0123456789"` x 12), `"short"`, a 200-char line
- Keys: `":set leftright\r$"` (also `80l`, `100|j`, `^F`, `^D`, `A12345<Esc>`, with `nu`, with `list`, `sidescroll=N`)
- nvi: the line stays on one screen row and scrolls horizontally (cursor (0,71) after `$`). sidescroll is honored (4 -> scroll by 4 cols; 100 -> the screen starts at the cursor column).
- govi: same as `noleftright` (wrapped, cursor (1,39) after `$`); sidescroll has no visible effect.
- Reproduced: 3/3
- **Decided -- deferred -- do not fix without discussion:** `leftright` was deliberately deferred: "do NOT fix without discussion". Decided by: earlier session. Source: qa/CORNERS.md Part C #3.
- **Decided (user, 2026-12-09):** implement leftright and sidescroll as nvi (low importance).
- Fixed (2026-12-09, user: implement leftright and sidescroll as nvi (low importance)): with `leftright` set every line takes one screen row and the screen shifts sideways as vs_paint 7e does: the shift steps by `sidescroll` (a large value puts the cursor column at the left), resets when the screen is filled from a line (z, G, ^F, ^B, jumps) and is kept by ^E, ^Y, ^D, ^U, j and k. Shifted rows have no line number or `~`, list's `$` shows only when the line ends on the row, and tabs are measured from the row. The ruler and remembered column use nvi's vs_column, including its 8-column shortfall with `number` (`1,112`). The colon line scrolls the same way on its row. In engine/, for both the terminal and GoVi.app. Over 64 goterm cases match at 24x80, 10x20 and 8x30. Left: a burst of keys shifts per key (nvi skips refresh while keys wait); wide characters not compared (the local nvi shows bytes); tabs when cols is not a multiple of tabstop use govi's column rule; wrapmargin does not use vs_column; incremental search does not shift the match into view; [D492](#D492), [D493](#D493). Tests: engine/leftright_test.go (TestLeftRightShift, TestLeftRightOff, TestLeftRightRuler, TestLeftRightRowStart, TestLeftRightScrollKeepsShift, TestLeftRightColonLine, TestLeftRightLayout, TestLeftRightNoTabCut, TestLeftRightShiftMath); frontend/tcell/leftright_test.go (TestLeftRightPaint, TestLeftRightColonPaint, TestLeftRightSplitPaint); frontend/grid/leftright_test.go TestLeftRightLocate.
- Also (hunt1, 2026-12-10): the "Left" notes confirmed 3/3; a sidescroll step that overshoots the cursor is [D505](#D505).
- Found by: options "leftright -- not implemented (long lines still wrap)"

<a id="D144"></a>

### D144 -- searchincr has no effect in govi [FIXED (incremental search)] [KEEP (`<CR>` after a partial match)]
- Kind: behavioral
- Operation(s): `searchincr`, `/` `?`
- Fixture: options `["alpha beta gamma","beta delta","gamma alpha"]` ; modesearch `d.txt`
- Keys: `":set searchincr\r/del"` (no CR) ; `/gam` + `<Esc>` ; `?bet` ; `d/del` ; backspace in the pattern ; modesearch: `/foo`, `/foo\x1b`, `?foo`, `/fo`, `"/zzz\r"`
- nvi: the cursor moves to the match while the pattern is typed (cursor (1,5) after `"/del"`). `<Esc>` leaves the cursor at the match ((0,11) after `/gam<Esc>`). `"/zzz\r"` leaves the cursor at the partial match (3,12) with no message.
- govi: the cursor stays on the prompt (23,4). `<Esc>` returns to (0,0). `"/zzz\r"` -> "Pattern not found".
- Reproduced: 3/3
- nvi-bug review (nb3): **possibly nvi bug**, confidence low. nvi's doc says a not-found incremental search beeps and stays on the prompt, but on `<CR>` nvi accepts the partial match (v_txt.c:680-688). Decide which to follow if searchincr is implemented. Recommendation: needs a decision. It matters only if govi implements searchincr.
- Fixed (2026-12-07): searchincr is a port of nvi's txt_isrch (engine/searchincr.go); the frontends show the cursor on the match (View.SearchIncrCursor). Open, for a decision: `<CR>` (or `<Esc>`, or a trailing unquoted `\`) after a partial match. nvi takes the partial match with no message (v_txt.c:680-689, 878-881); govi runs the full search ("Pattern not found", cursor back), which is closer to nvi's documentation. Either way the last RE is the whole line. Tests: engine/searchincr_test.go TestSearchIncr, TestSearchIncrMotion.
- **Decided (user, 2026-12-08):** keep govi: `<CR>` after a partial incremental match runs the whole search ("Pattern not found", cursor back), as vim's incsearch does. nvi's docs say only that a not-found pattern beeps and leaves the cursor on the command line; its code takes the partial match.
- Found by: options "searchincr -- no incremental search"; modesearch "searchincr option is inert in govi"

<a id="D145"></a>

### D145 -- secure can be turned off [FIXED]
- Kind: behavioral
- Operation(s): `secure`
- Fixture: any
- Keys: `":set secure\r:set nosecure\r:set secure?\r"` ; `EXINIT="set nosecure"`
- nvi: "set: the secure option may not be turned off"; it stays `secure`.
- govi: accepted (`nosecure`).
- Reproduced: 3/3
- Fixed (2026-12-07): `secure` is now OPT_NOUNSET and global, as in nvi (common/options.c): `nosecure` (also `nosecure?`, `nosecure=x`, and govi's `secure!` when on) fails with "set: the secure option may not be turned off" whether or not secure is on; the rest of the `:set` line still applies (and `:set` fails, dropping the rest of a `|` chain). `:set secure` now applies to every split and background screen: before, `:E f`, `:set secure`, `^Ww`, `:!cmd` (or `:bg`, `:set secure`, `:fg`, `:!cmd`) ran the shell. 43 commands checked with secure set: apart from that, govi never ran a shell where nvi refuses. Tests: engine/secure_test.go TestSetSecureMayNotBeTurnedOff, TestSetNoSecureWhenOff, TestSetContinuesAfterError, TestSecureIsGlobal. Left: EXINIT errors are silent ([D183](#D183)); `secure=0` wording ([D210](#D210)); `secure!` when off ([D137](#D137)). (Left part done since: matches nvi, 2026-12-29.)
- Changed (2026-12-29, user): `nosecure` is an error only while `secure` is on ([D128](#D128)). It still cannot be turned off.
- Found by: options "secure -- can be turned off"

<a id="D146"></a>

### D146 -- number is ignored by ex print commands [FIXED]
- Kind: behavioral
- Operation(s): `number` with `:p` `:l` `:g`
- Fixture: `nl(5)`
- Keys: `":set nu\r:2,3p\r"` ; `":set nu\r:2,3l\r"` ; `":set nu\r:g/line/\r"` ; `":2,3p #\r"`
- nvi: `"     2  line 2 text"` (a 6-wide number + 2 spaces); with `nu list`, `"     2  ^Ix  $"`-style.
- govi: `"line 2 text"` with no numbers.
- Reproduced: 3/3
- Notes: screen numbering in vi and `:2,3#` work in both.
- Fixed (2026-12-08): the number option numbers every print command, the default print for a bare address, autoprint and the ex step (nvi E_C_HASH); `:2,3p`, `:2,3l`, `:g/line/`, `:2,3p #` and Q `set nu` `%p` match. Test: engine/exprint_test.go TestExPrintNumberOption.
- Found by: options "number -- govi ignores `number` for ex print commands"

<a id="D147"></a>

### D147 -- ttywerase and altwerase both set [FIXED]
- Kind: behavioral
- Operation(s): `^W` with `ttywerase` + `altwerase`
- Fixture: options' own fixture ; `F`
- Keys: `":set ttywerase altwerase\rA foo.bar,baz\x17x\x1b"` ; `":set ttywerase altwerase\rAfoo.bar\x17\x1b"`
- nvi: `"alpha beta gamma foo.bar,x"` ; `"alpha beta gammafoo."` (altwerase's result: the two options are mutually exclusive in nvi, so the last one set wins -- options_f.c)
- govi: `"alpha beta gamma x"` ; `"alpha beta gamma"` (the whole `foo.bar` erased)
- Reproduced: 3/3
- Notes: ttywerase alone, altwerase alone, and the defaults match.
- Fixed (2026-12-07): setting altwerase clears ttywerase and the other way round (common/options_f.c). Test: engine/setopts_test.go TestSetWeraseLastWins.
- Found by: options "ttywerase+altwerase both set"; insmap "^W with both ttywerase and altwerase"

<a id="D148"></a>

### D148 -- beautify does not strip control characters in vi input [FIXED]
- Kind: behavioral
- Operation(s): `beautify`
- Fixture: `["x"]`
- Keys: `":set bf\rAa\x01b\x02c\x1b"`
- nvi: `"xabc"` (control characters other than tab, newline, and form feed are dropped)
- govi: `"xa^Ab^Bc"`
- Reproduced: 3/3
- Notes: `^V`-quoted characters, ^L, ^_, and ESC match. `bf` in `:a` input was not comparable.
- Fixed (2026-12-07): with beautify, unquoted control characters other than tab and form feed are dropped from vi input with a bell (a message with verbose); ^V-quoted ones still go in. Not copied (looks like an nvi bug): nvi's `.` of an insert holding a control character with beautify set inserts nothing and leaves the cursor past the end of the line; govi just drops the character. Test: engine/setopts_test.go TestBeautifyDropsControls.
- Found by: options "beautify -- control chars not stripped in vi input"

<a id="D149"></a>

### D149 -- warn: no "File modified since last write." before :!; :!true shows no output page [FIXED]
- Kind: behavioral
- Operation(s): `warn`; `:!cmd`
- Fixture: options `txt` ; exedit `f8`
- Keys: `"x:!true\r"` ; `"x:!echo hi\r"` ; `":!true\r"`
- nvi: prints "File modified since last write." as the first line of the output page when `warn` is on and the buffer is modified (silent with `nowarn`). It always shows the output page + "Press any key to continue [: to enter more ex commands]:", even for `:!true` with no output.
- govi: never prints the warning. `:!true` returns silently, with "(command completed)" on the status row.
- Reproduced: 3/3
- Correction from the re-check of earlier documents (section 12): the direction looks stale. With `warn` on, `"x:!echo hi\r\r"` leaves govi with "File modified since last write." on the status row and nvi with an empty status row (parity, 3/3). GOTERM #57 (FIXED 2026-07-11) added the warning. Recheck which side prints what, and where.
- Fixed (2026-12-08): with warn set and the buffer modified, "File modified since last write." comes before the `:!` output, and `:!cmd` always shows the output page and waits, even for `:!true`. Left: nvi leaves the editor display and runs the command on the terminal's normal screen, with the terminal as its stdin; govi captures the output and draws it over the vi screen, so commands that read input could not be used: fixed with [D307](#D307) (GoVi.app keeps the capture through the forced `bangcapture`). D302's exit-status message is KEEP. Test: engine/exprint_test.go TestBangWarnAndWait.
- Found by: options "warn -- no \"File modified since last write.\" before :!"; exedit "! filter -- batch-only/cosmetic"

<a id="D150"></a>

### D150 -- showmode: the modified "*" appears too early; cw has no $ marker [FIXED]
- Kind: behavioral
- Operation(s): `showmode`; `cw` display
- Fixture: `["abc"]`
- Keys: `":set smd\r3ia"` ; `":set smd\ri\x04"` ; `":set smd\rcw"` ; `":set ruler smd\rAxy"`
- nvi: "Insert" / "Append" / "Change" with no `*` while the insert is still in progress. `cw` on `"abc"` shows `"ab$"` (a change marker on the last character).
- govi: "*Insert" / "*Append" / "*Change" as soon as the insert starts or the word is deleted. `cw` blanks the word immediately.
- Reproduced: 3/3
- Notes: `x` then showmode matches.
- Fixed (2026-12-08): showmode's `*` reflects the file's state when the input began; cw, `c$`, C, cl, s, 3s, c2w, cfc show the `$` end mark (nvi txt_emark); Rx, cc, S, o and the ^V placeholder match. Left: characters erased by BS ([D056](#D056), kept); a typed tab over a change that holds tabs (an nvi bug: txt_insch does not advance). Tests: engine/changeghost_test.go TestChangeEndMark, TestShowModeModifiedDuringInput.
- Found by: options "showmode -- modified flag \"*\" appears too early; `cw` pre-marking"

<a id="D151"></a>

### D151 -- Map and escape timeouts: keytime, timeout, and escapetime are not honored [FIXED]
- Kind: behavioral
- Operation(s): `keytime` `timeout` `escapetime`; map prefix resolution
- Fixture: options' fixture ; `F`
- Keys (staged): `":set keytime=1\r:map ab x\r"`, then `a`, +400 ms, `b` ; `":set keytime=20\r:map ab x\r"`, then `a`, +1.2 s ; `":set notimeout\r:map ab x\r"`, then `a`, +1.5 s, `b` ; `":set escapetime=20\rjA"`, then ESC, +1.5 s, `"[A"` ; insmap: `":map ab dd\r:map abc yyP\r"`, then `"ab"`
- nvi: keytime=1 (100 ms) -> `a` times out before `b`. keytime=20 -> still waiting at 1.2 s. notimeout -> waits forever (`ab` runs). escapetime=20 -> ESC and `[A` 1.5 s apart are still one arrow key. The `ab`/`abc` prefix resolves in under 100 ms.
- govi: a fixed timeout of about 0.6-1 s whatever keytime, timeout, or escapetime say; ESC then `[A` are two keys. The `ab` prefix takes about 250-300 ms, then gives the same result.
- Reproduced: 1/1 (unverified) for options' staged timing cases; 3/3 for insmap's latency case
- Notes: the default keytime/escapetime behavior matches.
- Fixed (2026-12-07): the map timeout is keytime tenths of a second (escapetime when the pending keys begin with `<Esc>`), with no timeout for notimeout or 0, in the terminal and the macOS / iOS hosts (Engine.MapTimeout, GoviMapTimeoutMS). A map whose left side is a prefix of another's runs at once, as nvi's seq_find takes the shorter one. Left: escapetime for terminal escape sequences (the tcell fork's fixed 60 ms delay). Tests: engine/abbrevnvi_test.go TestMapTimeoutOptions; engine/maps_test.go TestMapPrefixAmbiguity, TestMapTimeout.
- Re-checked (research agent r2timing, 2026-12-08; catmerge, HEAD 27ed928): the map-timeout fix holds (keytime 0, 2, 6, 15, notimeout, input maps, user maps starting with `<Esc>`: all within about 10 ms). The "Left" item (escapetime for terminal escape sequences and a lone `<Esc>`) is now measured and has its own entry: [D373](#D373).
- Found by: options "timeout / keytime / escapetime -- not honored"; insmap "map prefix timeout"

<a id="D152"></a>

### D152 -- ^B ignores the window option [FIXED]
- Kind: behavioral
- Operation(s): `window` with `^B`
- Fixture: `nl(100)`
- Keys: `":set window=6\rG\x02"`
- nvi: shows lines 91-96 (window rows).
- govi: scrolls back a full screen (from line 74).
- Reproduced: 3/3
- Notes: `^F` matches. The `:z` difference is [D073](#D073).
- Fixed (2026-12-07): the small-screen rules of vs_paint 6a and vs_sm_up / vs_sm_down apply. The map grows on ^D / ^U, ^F / ^B compress it, and far jumps compress it and refill it with P_FILL. -w sets the default ^D size, (window + 1) / 2, once at startup. Test: engine/smap_test.go TestWindowOptionScreens.
- Found by: options "window -- ^B ignores window"

<a id="D153"></a>

### D153 -- tabstop larger than the screen width [FIXED]
- Kind: behavioral
- Operation(s): `tabstop`
- Fixture: `["a\tb\t\tc"]`
- Keys: `":set ts=100\r$"`
- nvi: the cursor stays at col 0 on the later rows (the tab is wider than the screen).
- govi: renders 20/60 columns of indent, cursor (3,60).
- Reproduced: 1/1 (unverified)
- Fixed (2026-12-08): a tabstop wider than the screen folds as in nvi (ts=100: rows and cursor match). Not copied: the phantom blank rows nvi leaves after such a line (vs_columns counts the whole tab), an nvi bug. Test: frontend/grid/tabfold_test.go TestTabstopWiderThanScreen.
- Found by: options "EXINIT ts large / misc display"

<a id="D154"></a>

### D154 -- shell: $0 of the shell that runs :! commands [FIXED]
- Kind: behavioral
- Operation(s): `shell` with `:!` `:%!`
- Fixture: options' fixture
- Keys: `":%!echo $0\r"` (with `shell=/bin/sh`, `/bin/csh`)
- nvi: `"sh"` (runs `sh -c`, so `$0` is the basename).
- govi: `"/bin/sh"`.
- Reproduced: not stated (from options' Coverage notes)
- Notes: the error text for a nonexistent shell also differs.
- Fixed (2026-12-07): the shell runs with its base name as $0, as nvi's execl(shell, basename, "-c", ...) does (engine.ShellCommand, used by filters, :!, shell expansion, batch :! and :shell). Left: the "nonexistent shell" error text (not checked). Tests: TestShellCommandArgv0; conformance shell-argv0. (Left part done since: matches nvi, 2026-12-29.)
- Found by: options Coverage ("shell/shellmeta")

<a id="D155"></a>

### D155 -- cedit: history recall and the ESC form [KEEP] [FIXED]
- Kind: behavioral
- Operation(s): `cedit`
- Fixture: options' fixture
- Keys: `":set cedit=\x09"` then `":\tkk\r"` ; `cedit=ESC` then `":1\x1b"` ; `cedit=q` with `":s/foo/X/q"`
- nvi: `":\tkk\r"` runs the recalled command. With `cedit=ESC`, `":1<Esc>"` leaves the cursor at (0,0). `cedit=q` opens the edit window.
- govi: "The kk command is unknown". (1,0). The edit window does not open.
- Reproduced: 1/1 (unverified)
- Checked 2026-12-07: history recall, the `<Esc>` form and cedit=q match. Left: the cedit window's status line ('\<tmp>/vi.XXXX: modified' vs '[No file]: unmodified'); needs a decision.
- **Decided (user, 2026-12-08):** keep govi's own label, and say what the window is. nvi keeps the history in a temporary file and its status line reads e.g. `.../T//vi.mI5DX8: modified: line 1`. Fixed (2026-12-08): govi's split status and ^G / `:f` now read `[Command edit window]: unmodified: line 1` (was `[No file]: ...`); `:q` closes the window quietly in both. Test: engine/cedit_test.go TestCeditWindowStatusName.
- Found by: options Coverage ("cedit")

<a id="D156"></a>

### D156 -- filec: file-name completion on the ex line [FIXED]
- Kind: behavioral
- Operation(s): `filec`
- Fixture: `f.txt`
- Keys: `":e f.t\t"`
- nvi: shows `":e f.t"` (no completion in this setup).
- govi: shows `":e f.t?t"`.
- Reproduced: 1/1 (unverified)
- Notes: the default `filec` value also displays differently ([D141](#D141)).
- Fixed (2026-12-07): several filec matches are listed in columns, as in nvi txt_fc_col, the word is extended to the common prefix without a bell, and the list goes away at the next key. A single completion already matched; the rest is the D141 default. Tests: TestColonFileCompleteAmbiguous.
- Found by: options Coverage ("filec")

<a id="D157"></a>

### D157 -- tildeop with a buffer prefix [FIXED (buffer)]
- Kind: behavioral
- Operation(s): `tildeop`, `"a~w`
- Fixture: options' fixture
- Keys: `":set tildeop\r\"a~w"` ; `"w~b"`
- nvi: `"a~w`: "Usage" (the `~` operator takes no buffer), then `w` runs: no change, cursor (0,6). `w~b`: uppercases "ALPHA", cursor (0,6). `w~j`: the first line changes only from the cursor column ("alpha BETA GAMMA" / "LINE TWO").
- govi: `"a~w`: uppercases "ALPHA", cursor (0,0). `w~b`: cursor (0,0). `w~j`: both whole lines change.
- Reproduced: 3/3 (nb3 recheck; options' original single run recorded the cursors the other way round)
- Notes: options' cases tildeop-13 and -18. After `3~` or `~` alone, the prior command line stays shown in nvi only.
- nvi-bug review (nb3): **likely nvi bug (linewise motion); possibly nvi bug (cursor)**, confidence high (linewise); medium (cursor). Additional: with tildeop, nvi's `~j`/`~k` start the change at the cursor column on the first line (v_ulcase.c:118 ignores VM_LMODE), an nvi bug. govi changes the whole lines. `"a~w` is correctly refused by nvi (tmotion has no V_OBUF). Recommendation: govi keeps whole-line case change for `~j`/`~k` (govi already uppercases both whole lines). Cursor after `~b`: needs a decision (govi's (0,0) follows the stated yank rule).
- Fixed (2026-12-07): `"a~` (with or without tildeop) reports nvi's usage and does not run, because `~` has no V_OBUF. Test: engine/vimisc_test.go TestTildeBufferUsage. The cursor after `~<motion>`: nvi stays at the start position (`w~b` (0,6), `w~h` (0,6)) despite its "yank rules" comment; govi uses the yank rule (0,0). Kept (nvi bug): `~j`/`~k` mid-line.
- Also (parity review, 2026-12-10): the cursor difference shows for `~~` too: `l~~` on "a1 b2": nvi cursor (0,1), govi (0,0).
- Fixed (2026-12-29, user: `~` follows `y` everywhere): nvi means `~` to follow the cursor rules of `y` (v_mulcase's comment) and does for whole lines, so `~~`, `~j`, `~k`, `~'a` now keep the column; govi went to column 0. After a backward motion within a line (`~b`, `~0`, `~h`, `~Fi`) nvi's `~` stays put and after a backward search (`~?o`) keeps its column, though its `y` goes to the start of the text; govi keeps going there, as a deliberate difference (nvi bug). 30 motions compared, `~` and `y`, in both editors. Do not ask about it again. Test: engine/deferred_test.go TestTildeopCursor.
- Found by: options Coverage ("tildeop")

## 8. Maps and abbreviations

<a id="D158"></a>

### D158 -- :map and :map! with no arguments list nothing in govi [FIXED]
- Kind: behavioral
- Operation(s): `:map` `:map!` (listing)
- Fixture: `F`
- Keys: `":map\r"` ; `":map!\r"` ; `":map x dd\r:map\r"` ; `":map #1 dd\r:map\r"`
- nvi: lists all maps, sorted by lhs and including the terminal's default key maps (`"x     dd"`, `"^[OP  foo   function key 1"`, `"^[[A  k     cursor up"`), with control characters shown as `^A`/`^M`, in the multi-line overlay with "Press any key to continue [: to enter more ex commands]:".
- govi: prints nothing, even right after defining maps (silent in batch too).
- Reproduced: 3/3
- Notes: the function-key (`#0`-`#9`) listing is also absent.
- **Decided (user, 2026-12-10, parked doc):** follow nvi for user maps (see [D295](#D295)). govi has no cursor-key maps as map entries: check whether listing them is meaningful and report before inventing any.
- Fixed (2026-12-10, user: follow nvi): `:map` and `:map!` with no argument list the maps as nvi's seq_dump does (sorted, `^X` names, the right side at the next multiple of 6 columns, the overlay when there is more than one line), or say "No command map entries" / "No input map entries" (M_INFO: silent in a script). govi's cursor keys are a fixed decode table, not maps (not removable with `:unmap`, absent in GoVi.app), so nvi's terminal cursor-key lines are not listed ([D517](#D517)); a `#N` map was not listed (it is since [D551](#D551)). Test: engine/maplist_d158_test.go TestMapListing.
- Found by: insmap ":map -- listing"

<a id="D159"></a>

### D159 -- Maps are not expanded recursively (remap); noremap [KEEP (noremap burst)] [FIXED]
- Kind: behavioral
- Operation(s): `remap`, `:map`, `:map!`
- Fixture: `F` ; options `txt` (3 lines)
- Keys: `":map X Y\r:map Y dd\rX"` ; `":set remap\r:map X Y\r:map Y dd\rX"` ; `":map X xX\rX"` ; `":map X Y\r:map Y X\rX"` ; `":map! X Y\r:map! Y z\rAX\x1b"` ; `":map x xx\rx"` ; `":map x 2x\rx"` ; options: `":map a b\r:map b c\r:map c x\ra"` ; `":set noremap\r:map b x\rb"`
- nvi: remap is on by default, so maps expand recursively: `X` -> `Y` -> `dd` deletes line 1 (cursor (0,8)). `map X xX` and `map x xx` repeat until the line is empty. The X<->Y loop ends with `":map Y X"` left on the status row. `map! X Y` + `map! Y z` types `"z"`. `map x 2x` fails. `a`->`b`->`c`->`x` runs `x`. options: with `noremap`, keys typed ahead in the same burst are not mapped (`b` does nothing); see Notes.
- govi: expands once: `X` types `"Y"` (no `dd`); `X` -> a single `x`; `"map! X Y"` types `"Y"`; `x` -> `xx` deletes 2 chars (`"pha beta gamma"`); `a` does nothing. options: with `noremap`, the single-level map still fires (`x` deleted).
- Reproduced: 3/3
- Notes: resolved conflict (recheck 3/3). The remap chain diverges in every variant. With `:set noremap`, nvi and govi agree when the key to be mapped arrives after the `:map` command (separate sends; both map one level, neither chains). In one burst (`":set noremap\r:map b x\rb"`) nvi does not map the typed-ahead `b` at all, so a burst shows a divergence that a person typing does not see. insmap's noremap cases matched and options' diverged because of this timing difference.
- nvi-bug review (nb3): **likely nvi bug**, confidence high. The noremap CONFLICT is an nvi bug. key.c:731-735 returns a stale `evp` after pushing the rhs, so whether the map fires depends on the input queue position (burst vs typed slowly). govi's single-level expansion matches the remap doc. Recursive expansion with remap on is still a real govi gap. Recommendation: govi keeps its current noremap behavior (a single-level map fires). That is what the doc says.
- **Decided -- deferred -- do not fix without discussion:** Recursive map expansion (`remap`) was deliberately deferred: "do NOT fix without discussion". The noremap burst sub-case is an nvi bug (see the review bullet). Decided by: earlier session. Source: qa/CORNERS.md Part C #5; engine/maps.go.
- Re-checked (research agent r2timing, 2026-12-08): timing only: a two-key pending prefix (`:map xyz dd`, `xy`) times out after keytime in both editors; the buffers are identical and only the redraw differs ([D208](#D208)). remap was not touched.
- **Decided (user, 2026-12-10, parked doc):** follow nvi for `remap`, including its loop limit and message; keep govi for the `noremap` burst case.
- Fixed (2026-12-10, user: follow nvi): with `remap` (the default) a map's right side is mapped again as it is read (common/key.c), in the mode it is read in, except where it begins with its own left side (CH_NOMAP: `map n nz.`, `map! { {^M`). nvi has NO loop limit (key.c: "the only recourse the user has in an infinite macro loop is to interrupt"; the decision text assumed one), so govi has none either: a map that never ends runs until ^C, which shows "Interrupted", or "Interrupted: mapped keys discarded" when mapped keys were still queued; `map x 2x` ends as an interrupt with no "Number larger" message (nvi then stays unresponsive: not copied). The expansion is spliced into one queue, so an X/Y loop uses no stack. The `noremap` burst case is kept. Left: a left side cannot span past the end of one map's expansion into the following keys; [D517](#D517). Tests: engine/remap_d159_test.go TestRemap, TestRemapKeepsMapRules, TestRemapInterrupt, TestRemapLoopStops.
- Found by: insmap "map recursion (remap)"; options "remap -- chained maps not followed; noremap semantics differ"

<a id="D160"></a>

### D160 -- A map rhs containing ^V\<CR> (or a plain `<CR>`) is not executed [FIXED]
- Kind: behavioral
- Operation(s): `:map` with a CR in the rhs
- Fixture: `F`
- Keys: `":map x :s/a/b/\x16\r\rx"` ; `":map x /gamma\x16\r\rx"` ; `":map x :map y dd\x16\r\rx:map\r"`
- nvi: the quoted `<CR>` is stored in the rhs and runs: `x` runs the `s` command (`"blpha beta gamma"`), or the search lands on `gamma` (cursor (0,11)). Without the `^V` (`":map x :s/a/b/<CR>"`), nvi still runs the `s` command.
- govi: `":s/a/b/"` is left typed on the ex line, not run (cursor (23,7)); `"/gamma"` likewise (cursor (23,6)). Without `^V`, govi does nothing.
- Reproduced: 3/3
- Fixed (2026-12-07): the :map / :unmap argument is parsed as nvi's "W" syntax (ex/ex.c): blanks and ^V quotes go to the command, only an unquoted | ends it, ^V| keeps the |, and the ^V quotes are then removed, so a ^V^M in the rhs is a `<CR>` that runs the :s or search. .exrc, EXINIT and :source lines keep a blank or `<CR>` that a trailing ^V quotes, and a plain `<CR>` at the end of such a line is no longer stripped (as in nvi; a CR-LF file now fails as nvi's does). Interactive, .exrc and EXINIT forms match nvi. Test: engine/mapsnvi_test.go TestMapRhsCarriageReturn.
- Found by: insmap "map rhs containing ^V\<CR>"

<a id="D161"></a>

### D161 -- map! with a ^V-quoted control-character lhs; ^V before a mapped key [FIXED]
- Kind: behavioral
- Operation(s): `:map` `:map!` with control-character lhs; `^V` in insert mode
- Fixture: `F`
- Keys: `":map! \x16\x01 y\rA\x01\x1b"` ; `":map \x16\x01 dd\r\x01"` ; `":map! \x16\b BS\rA\b\x1b"` ; `":map! x yz\rA\x16x\x1b"` ; `":map \x16\n dd\r"`
- nvi: typing ^A (or BS) that matches a quoted control-character lhs fires the map (`"y"`; BS -> `"BS"`). A `^V` before a mapped key suppresses the map (`x` is inserted literally). After `":map ^V^J dd"`, line 1 is deleted (cursor (1,2)).
- govi: ^A is inserted literally; BS erases a character; in command mode, ^A searches ("Search wrapped"). `^V x` still expands the map (`"yz"`). The `^V^J` map leaves the buffer unchanged.
- Reproduced: 3/3
- Notes: insmap was unsure why the `^V^J` case deletes in nvi (observation only).
- Fixed (2026-12-07): every key that is a character (control keys, `<Enter>`, `<Esc>`, `<BS>`, `<Tab>`) is matched against map left sides, and an unmatched key is dispatched exactly as typed; ^V in text input stops the next key's map. A ^V-quoted ^J still ends the colon line (nvi v_txt.c quotes every key but K_NL), which explains `:map ^V^J dd` deleting line 1 in nvi: `:map ` runs and ` dd` are vi keys. Test: engine/mapsnvi_test.go TestMapControlCharacterLhs.
- Found by: insmap "map! lhs/rhs with ^V-quoted controls, and ^V in insert before a mapped key"; insmap ":map / :unmap / :unabbreviate -- error messages missing" (Notes)

<a id="D162"></a>

### D162 -- Input maps do not apply on the ex command line in govi [FIXED]
- Kind: behavioral
- Operation(s): `:map!` on the `:` line
- Fixture: `F`
- Keys: `":map! x y\r:s/a/x\r"` ; `":map! a X\r:s/p/a\r"`
- nvi: `map!` applies to text typed on the `:` line (`s/a/y` -> `"ylpha beta gamma"`; `"alXha"`).
- govi: no mapping (`"xlpha"`, `"alaha"`).
- Reproduced: 3/3
- Fixed (2026-12-07): map! applies on the : / ? ! prompt; a line starting `unmap!` turns input maps off for the rest of it (txt_unmap), so a map can still be removed. Test: engine/abbrevnvi_test.go TestInputMapPrompt.
- Found by: insmap "input maps do not apply on the ex command line in govi"

<a id="D163"></a>

### D163 -- A function-key map (#N) and an unrecognized terminal escape sequence [FIXED (#N maps)]
- Kind: behavioral
- Operation(s): `:map #1`
- Fixture: `F` (TERM=goterm, which defines no kf1)
- Keys: `":map #1 dd\r\x1bOP"` ; `":map #1 dd\r\x1b[11~"` ; `":map! #1 foo\rA\x1bOP\x1b"`
- nvi: the sequence is not recognized as #1: `ESC O P` = `O` + `P` (opens a line above containing `"P"`); `ESC [ 1 1 ~` runs as vi keys.
- govi: silently swallows the whole sequence as an unmapped function key (no change).
- Reproduced: 3/3
- Notes: depends on the terminal; insmap rated this low value.
- Fixed (2026-12-07) for `#N`: `:map #N` / `:map! #N` bind function key N (SEQ_FUNCMAP) and no longer match the typed characters "#N". Left (terminal dependent): govi's tcell decodes known escape sequences itself, so an unmapped function key is ignored where nvi without kfN in terminfo sees the raw bytes; `#1` typed in command mode gives nvi a usage message, govi nothing. Test: engine/abbrevnvi_test.go TestFuncKeyMap. (`#1` in command mode done since: matches nvi, 2026-12-29.)
- Found by: insmap "function-key map (#N) with a terminal escape sequence"

<a id="D164"></a>

### D164 -- The character argument of r, m, and operators goes through :map in govi [FIXED]
- Kind: behavioral
- Operation(s): `r<c>` `m<c>` `d<map>` `c<map>` with `:map`
- Fixture: `F`
- Keys: `":map x dd\rrx"` ; `":map x dd\rmxjdd'x"` ; `":map x dd\rdx"` ; `":map x w\rcx"`
- nvi: the character after `r` (and `m`, `'`) is not mapped: `"rx"` -> `"xlpha beta gamma"`. `"dx"` does nothing visible. `"cx"` changes `"alpha"` to `"alph$"`.
- govi: the character is mapped: `"rx"` -> `"dlpha beta gamma"`; `"m x"` is mapped; `"dx"` runs `dd` (deletes the line); `"cx"` -> `" beta gamma"`.
- Reproduced: 3/3
- Fixed (2026-12-07): keys nvi reads without EC_MAPCOMMAND are not mapped: the buffer name after " and @, the character of r f F t T m ' `` ` `` #, the second key of [[ ]] ZZ, z's keys, the :s///c answer and ex a / i / c text. Correction to the entry: an operator's motion key IS mapped in nvi (v_motion -> v_key with EC_MAPCOMMAND); `dx` with x -> dd deletes the line in nvi too, which only does not repaint while the map's second d waits; `cx` is cw, whose $ marker is D150. Test: engine/mapsnvi_test.go TestMapCharArgumentsUnmapped.
- Found by: insmap "r and maps"

<a id="D165"></a>

### D165 -- :map / :unmap / :unab error messages are missing [FIXED]
- Kind: cosmetic
- Operation(s): `:map` `:unmap` `:unab` errors
- Fixture: `F`
- Keys: `":map x\r"` ; `":map #1\r"` ; `":map \x16: dd\r"` ; `":map \x16\x1b dd\r"` ; `":unmap x\r"` (not mapped) ; `":unmap\r"` ; `":unab teh\r"` ; `":unab\r"`
- nvi: "Usage: map[!] [keys replace]." ; "The : character may not be remapped." ; "The ^[ character may not be remapped." ; "\"x\" isn't currently mapped." ; "Usage: unm[ap][!] word." ; "\"teh\" is not an abbreviation." ; "Usage: una[bbrev] word."
- govi: no message, except `:unmap` -> "unmap: missing argument" and `:unab` -> "unabbreviate: missing argument".
- Reproduced: 3/3
- Notes: options also saw nvi's verbose `:unmap` message (`"x" isn't currently mapped.`) with govi silent.
- **Decided (user, 2026-12-10, parked doc):** follow nvi: nvi's map / unmap / unab usage and error messages.
- Fixed (2026-12-10, user: follow nvi): "Usage: map[!] [keys replace]" (also for `:map #1` and a single `:`), "The %s character may not be remapped" for a single `<escape>` or `<newline>` in command mode (`:map!` and longer left sides are allowed), "Usage: unm[ap][!] word" for zero or two words; `"x" isn't currently mapped` and the `:unab` messages unchanged. Test: engine/maplist_d158_test.go TestMapErrors.
- Found by: insmap ":map / :unmap / :unabbreviate -- error messages missing"; options Coverage (verbose)

<a id="D166"></a>

### D166 -- An abbreviation at the insert start, glued after a word character, is not expanded [FIXED]
- Kind: behavioral
- Operation(s): `:ab` expansion
- Fixture: `F` (line 1 ends in `a`)
- Keys: `":ab teh the\rAteh \x1b"` ; `":ab teh the\rAteh\x1b"` ; `":ab x y\rAx \x1b"` ; `":ab aa foo\r:set ai\rjAaa\rbb\x1b"`
- nvi: recognizes the abbreviation at the start of the inserted text even when it follows a word character: `"alpha beta gammathe "` ; `"...linefoo"`.
- govi: not expanded (`"gammateh "`, `"...lineaa"`).
- Reproduced: 3/3
- Notes: on fixture G (whose line ends in a blank), every trigger form matches.
- Fixed (2026-12-07): the abbreviation word is found as nvi's txt_abbrev finds it, bounded by the start of the inserted text. Test: engine/abbrevnvi_test.go TestAbbrevInsertStart.
- Found by: insmap ":abbreviate -- expansion at the insert start after a word character"

<a id="D167"></a>

### D167 -- Abbreviations with a count, dot repeat, chaining, self-reference, and a non-word first character [FIXED]
- Kind: behavioral
- Operation(s): `:ab` with `[count]A`, `.`, `u`
- Fixture: `G`
- Keys: `":ab teh the\r3Ateh \x1b"` ; `":ab teh the\r3Ateh\x1b"` ; `":ab teh the\rAteh \x1bj."` ; `":ab aa bb\r:ab bb cc\rAaa \x1b"` ; `":ab aa aa aa\rAaa \x1b"` ; `":ab -a foo\rA-a \x1b"` ; `":ab teh the\rAteh \x1bu"`
- nvi: the count repeat uses the expanded text (`"start the the the "`). With Esc as the trigger it gives `"start tehtehteh"` (no expansion). A dot repeat re-inserts the expanded text. Abbreviations chain (`aa`->`bb`->`cc` gives `"cc"`). `"ab aa aa aa"` collapses (`"start a"`). A lhs starting with a non-word character (`-a`) expands. After `u`, the cursor is at (0,5).
- govi: `"start the teh teh "` ; `"start thetehteh"` (expands the first copy) ; dot re-inserts the raw `"teh"` ; no chaining (`"bb"`) ; `"aa aa"` ; `-a` not expanded ; cursor (0,0) after `u`.
- Reproduced: 3/3
- nvi-bug review (nb3): **likely nvi bug**, confidence medium. nvi bug for count + Esc: v_txt.c:844-869 starts the count replay before the Esc abbreviation check (LINE_RESOLVE at :883), so `3Ateh<Esc>` never expands while `Ateh<Esc>` does. The consistent result would be "thethethe". Recommendation: needs a decision. Do not copy "tehtehteh". The result consistent with nvi's space-trigger and dot rules would be "thethethe". govi's "thetehteh" is not that either.
- Fixed (2026-12-07): the expansion is fed back as input, as nvi does (CH_ABBREVIATED), so abbreviations chain, `ab aa aa aa` stops at nvi's 256-key limit with its message, and `-a` expands by nvi's word rule. The recorded keys hold the expansion in place of the word, so a count, `.` and `.` with a count insert the expansion, even after the abbreviation is redefined. Open, needs a decision: `3Ateh<Esc>` gives "tehtehteh" as in nvi (the nvi-bug sub-case; copied by the 79b313f insert-count fix); "thethethe" is a one-line change. Not copied (nvi bugs): ^C right after an abbreviation keeps nvi in insert mode and inserts a stale character; `.` after a word edited while typing (`Atx<BS>eh `) or ended with ^V^J inserts "txthe" / "tthe" in nvi. Test: engine/abbrevnvi_test.go TestAbbrevExpansionIsInput.
- Found by: insmap ":abbreviate -- count and dot repeat, recursion, self abbrev, non-word first char"

<a id="D168"></a>

### D168 -- Abbreviations do not expand on the ex command line or in :a text [FIXED]
- Kind: behavioral
- Operation(s): `:ab` on the `:` line and in ex text input
- Fixture: `G`
- Keys: `":ab teh the\r:s/a/teh \r"` ; `":ab teh the\r:s/a/teh\r"` ; `":ab p x\r:p\r"` ; `":ab teh the\r:a\r"` + `"teh \r"` + `".\r"` (steps)
- nvi: abbreviations expand while typing on the `:` line (`"stthe rt"`, `"stthert"`). Abbreviating a command name (`ab p x`, then `:p`) makes the command fail. In `:a` text, `"teh "` expands.
- govi: no expansion (`"stteh rt"`); `:p` still prints; `:a` text keeps `"teh"`.
- Reproduced: 3/3
- Fixed (2026-12-07): abbreviations expand on the : / ? ! prompt (v_tcmd), and are off for the rest of a line whose first word is an :ab or :unab command name. The :ab argument is read as nvi's "W" syntax (^V quoting, trailing blanks kept). Correction to the entry: nvi does not expand in :a text (ex_txt); `:ab p x` then `:p` runs `:x` in nvi, and in govi now too. Test: engine/abbrevnvi_test.go TestAbbrevPrompt.
- Found by: insmap ":abbreviate in ex command line / ex text"

<a id="D169"></a>

### D169 -- :ab / :unab listing and error messages are missing [FIXED]
- Kind: cosmetic
- Operation(s): `:ab` (listing and errors), `:unab`
- Fixture: `G`
- Keys: `":ab\r"` ; `":ab teh the\r:ab\r"` ; `":ab a- foo\r"` ; `":ab -- foo\r"` ; `":ab a-b foo\r"` ; `":ab a--b foo\r"` ; `":ab a.b foo\r"` ; `":ab ab. foo\r"` ; `":ab .ab foo\r"` ; `":ab $ foo\r"` ; `":ab a$ foo\r"` ; `":ab a\x16\x01 foo\r"` ; `":ab x\r"` ; `":ab! teh the\r"` ; `":ab a b c d\r:ab\r"`
- nvi: "No abbreviations to display." ; a one-line listing (`"teh   the"`) or the overlay with sorted entries ; "Abbreviations must end with a \"word\" character." ; "Abbreviations may not mix word/non-word characters, except at the end." ; "Usage: ab[brev] [word replace]." ; `:ab!` gives the "must end with a word character" error. `:ab a b c d` defines `a` = `"b c d"` and lists it.
- govi: prints nothing for all of these.
- Reproduced: 3/3
- **Decided (user, 2026-12-10, parked doc):** follow nvi: `:ab` listing, nvi's abbreviation errors, and `:ab a b c d` defines `a` as `b c d`.
- Fixed (2026-12-10, user: follow nvi): `:ab` with no argument lists the abbreviations (one line on the status row, more in the overlay) or says "No abbreviations to display"; nvi's three errors (must end with a "word" character; may not contain tabs or spaces; may not mix word/non-word characters except at the end), `:ab!` takes `!` as the word; `:ab a b c d` defines `a` as `b c d`. Word characters are govi's (Unicode letters and digits; nvi: bytes up to 255; not compared for non-ASCII). Test: engine/maplist_d158_test.go TestAbbrevListAndErrors.
- Found by: insmap ":abbreviate and :unabbreviate -- listing and error messages 105-108"

<a id="D170"></a>

### D170 -- A map! rhs containing an abbreviation drops its trailing blank [FIXED]
- Kind: behavioral
- Operation(s): `:map!` + `:ab`
- Fixture: `G`
- Keys: `":ab aa foo\r:map! x aa \rAx\x1b"`
- nvi: `"start foo "` (the trailing blank of the rhs is kept)
- govi: `"start foo"`
- Reproduced: 3/3
- Fixed (2026-12-07): already matched at the base commit; covered now by engine/abbrevnvi_test.go TestMapRhsWithAbbrev.
- Found by: insmap ":abbreviate -- map! rhs containing an abbreviation"

## 9. Modes and startup

<a id="D171"></a>

### D171 -- Initial cursor is not on the first nonblank of line 1 [FIXED]
- Kind: behavioral
- Operation(s): startup (opening a file)
- Fixture: `["  abc def"]` ; `["\tabc def"]`
- Keys: `""` (just open the file)
- nvi: cursor (0,2) / (0,8) (first nonblank)
- govi: cursor (0,0) / (0,7)
- Reproduced: 3/3
- Notes: this throws off every later column-sensitive result for files with an indented first line.
- **Decided (user, 2026-12-07): match nvi for the tab line too.** The earlier decision was to keep govi's behavior: "Do not chase" the startup cursor on a leading tab. The reason given (a drawing difference that resolves after any motion) was wrong: it is a real cursor position (`x` right after startup deletes `a` in nvi, the tab in govi; re-run 2026-12-07). Ask first. Decided by: earlier session. Source: historical/NVI_CORRECTNESS_FIXPLAN.md "Not to do".
- Fixed (2026-12-07) for space indents: a loaded file (startup, :e, :n) opens on line 1 at nonblank(), which is also the desired column (common/exf.c file_cinit); `:e` of an indented file was wrong too and now matches. The tab-indented case is still [KEEP - ASK FIRST] and opens in column 0. The fix agent found that the old reason (historical/NVI_CORRECTNESS_FIXPLAN.md: the cursor is drawn one cell apart, cosmetic, gone after any motion) is wrong: govi's cursor is on the tab (index 0), nvi's on the first nonblank, and it does not go away: on `"\tabc def"`, x deletes the tab in govi and `a` in nvi; l gives (0,8) / (0,9); j (1,7) / (1,8); i, dw and `:set ts=4` differ too; only h and ^ agree. Removing the tab check in screen.homeCursor (engine/engine.go) closes it; that build matched nvi on all 14 tab probes. Test: engine/nonblank_test.go TestStartupCursorFirstNonblank.
- Fixed (2026-12-07), the tab line (user decision): homeCursor no longer skips a line whose indent holds a tab, so `"\tabc def"` opens at (0,8) on the `a`, as in nvi; the 14 tab probes and D034's tab-file `5^E` / `$5^E` cases match. Test: engine/nonblank_test.go TestStartupCursorFirstNonblank.
- Found by: motion "(startup) -- initial cursor not on first non-blank of line 1"

<a id="D172"></a>

### D172 -- -c / +cmd runs on line 1 and prints nothing (nvi: on the last line, with output) [FIXED]
- Kind: behavioral
- Operation(s): `-c cmd`, `+cmd`
- Fixture: `a.txt`
- Keys: args `-c 's/one/ONE/' a.txt` ; `'+s/a/A/' a.txt` ; `-c '2s/two/TWO/' a.txt` ; `-c '/zzz/' a.txt`
- nvi: the command runs with the current line set to the last line, with autoprint. `s/one/ONE/` -> "-c option, 1: No match found" + "Press Enter to continue:"; the cursor ends on line 5 and the buffer is unchanged. `2s/two/TWO/` succeeds and prints `"beta TWO"` with "Press Enter to continue:". `/zzz/` -> an error + Press Enter.
- govi: runs on line 1: line 1 becomes `"alpha ONE"`, with no output and no prompt. `/zzz/` -> just "Pattern not found" on the status row.
- Reproduced: 3/3
- Notes: compare [D116](#D116) (`:e +cmd`).
- Fixed (2026-12-07): `-c`/`+cmd` runs on the last line, column 0, as an ex command (RunStartupCmd). A change autoprints; a bare address does not print. Errors are prefixed "-c option, 1:". Any output is shown before the vi screen with "Press Enter to continue: " (tcell startupPause). In batch the output goes to stdout, and a failure stops the session with exit status 1 (nvi stops but exits 0, which looks like an nvi bug; govi keeps exit 1, user 2026-12-07). nvi's `-e -s -c p` prints "Press Enter to continue: " and swallows the first script line; govi does not copy that. The first vi screen centers the cursor line (v_init), so startup `+` and `+$` match. A successful `:s` now autoprints in ex mode (part of [D177](#D177)). Tests: engine TestRunStartupCmdOnLastLine and TestStartupCmdCentersFirstScreen; cmd/govi TestRun_commandFlagRunsOnLastLine. Left: the Press Enter screen is drawn from the top ([D176](#D176)); a `-c` on a file that does not exist is not deferred ([D260](#D260)). (The deferred `-c` done since, D260.)
- Also (hunt2, 2026-12-10): a missing `-t` under `ex -s` (and a CR-inside or empty-tags miss) prints "Press Enter to continue:" in nvi and swallows the next script line; govi runs it. Same decision as [D320](#D320).
- Found by: modesearch "startup -c / +cmd -- command runs on line 1 and is silent"

<a id="D173"></a>

### D173 -- -c N / +N past the end of the file [FIXED]
- Kind: behavioral
- Operation(s): `-c N`, `+N`
- Fixture: `a.txt`
- Keys: args `-c 99 a.txt` ; `+99 a.txt`
- nvi: "-c option, 1: Illegal address: only 5 lines in the file" + Press Enter; the cursor is not moved.
- govi: silently goes to the last line (4,0).
- Reproduced: 3/3
- Note (2026-12-07): in batch, a bare out-of-range address (`99`) prints an empty line and the script continues; nvi says "Illegal address" and stops. A range check on bare addresses would fix both cases.
- Fixed (2026-12-07): a bare address past the end of the file is "Illegal address: only N lines in the file" and the cursor does not move, for -c / +N, batch scripts and vi `:N` (the ex address check from the D080 fix). Tests: engine/tagstack_test.go TestBareAddressPastEOF; cmd/govi TestRun_commandPastEOF.
- Found by: modesearch "startup -c N / +N past end of file"

<a id="D174"></a>

### D174 -- Ex mode (-e, and batch -e -s) starts on line 1 (nvi: on the last line) [FIXED]
- Kind: behavioral
- Operation(s): `-e` startup; batch `-e -s`
- Fixture: `a.txt` ; batch `f5`
- Keys: args `-e a.txt`, then `f\r`, `=\r`, `.=\r`, `\r\r`, `vi\r` ; batch `".="`, `"p"`, `"="`
- nvi: the current line is the last line: `f` -> "a.txt: unmodified: line 5 of 5 [100%]"; `=` -> 5; a bare CR -> "Illegal address: only 5 lines in the file"; `:vi` lands on line 5. Batch `.=` -> 5, and `p`/`=` act on line 5.
- govi: the current line is 1: `f` -> "line 1 of 5 [20%]"; a bare CR prints `"beta two"`; batch `.=` -> 1.
- Reproduced: 3/3
- Notes: the screen placement of `-e` output is [D176](#D176).
- Fixed (2026-12-07): ex mode starts on the last line at its first nonblank (EnterEx; nvi common/exf.c file_cinit), and a bare CR past the end says "Illegal address: only N lines in the file" ("the file is empty" for an empty file; in batch it stops the script). Tests: engine TestEnterExStartsOnLastLine; cmd/govi TestRun_exBatchStartsOnLastLine and TestRun_commandFlagRunsOnLastLine; conformance TestExBatchBinaryConformance start-line, start-print, start-subst, start-delete, start-append, start-step. Left: the screen placement ([D176](#D176)) and the startup message text ([D193](#D193)).
- Found by: modesearch "startup -e -- ex mode starts at line 1 (nvi: last line) and screen layout"; exedit "batch channel -- initial current line and bare-address scripts"

<a id="D175"></a>

### D175 -- A batch script line that is only an address stops nvi's script [KEEP]
- Kind: batch-only
- Operation(s): batch `-e -s` script processing
- Fixture: `f5`
- Keys: batch script containing a line `"3"`, followed by more commands
- nvi: prints the line, then processes nothing after it.
- govi: continues with the rest of the script.
- Reproduced: 3/3
- nvi-bug review (nb3): **likely nvi bug (it is a crash)**, confidence high. nvi bug: after a `p`, a bare-address script line makes nvi abort (exit 134). ex.c:555 ORs the E_C_PRINT flag into ecp->flags, where it aliases E_NAMEDISCARD, so ex_load frees the literal "script". govi continuing is correct. Recommendation: govi keeps its current behavior. A crash is not compatibility. Ideally govi applies the last p/l/# format to a bare address, which is what nvi intended.
- Tagged [KEEP] 2026-12-09: in the nvi-bug group as "keep govi" (the review found an nvi bug); heading was untagged.
- Found by: exedit "batch channel -- initial current line and bare-address scripts"

<a id="D176"></a>

### D176 -- Ex mode (Q, ^\, gQ, -e): output grows down from the top instead of being anchored at the bottom [FIXED]
- Kind: behavioral
- Operation(s): `Q` `^\` `gQ`, `-e`
- Fixture: `numbered 5` ; `a.txt`
- Keys: `"Q"`, then (separate send) `"1,2p\r"` ; `"Q"` + `"%p\r"` ; `"\x1c"` ; args `-e a.txt`
- nvi: the vi screen is blanked, and the ex prompt and output scroll up from the bottom row: rows 20..22 = `":1,2p"`, `"line 1"`, `"line 2"`, and the final `":"` on row 23, cursor (23,1). `%p` of 5 lines uses rows 17-23. With `-e`, the initial message "a.txt: unmodified: line 5" and the prompt are at the bottom.
- govi: the screen is blanked, but the prompt starts at row 1 and the output grows downward: `":1,2p"` row 1, ..., `":"` row 4, cursor (4,1). With `-e`, the initial message "a.txt: 5 lines, 55 characters" is on the top row.
- Reproduced: 3/3 (about 30 Q / ^\ / gQ cases)
- Notes: the content and semantics of ex commands run in ex mode match; only their placement differs. The `Q` + `:vi`, `:e`, `:set all`, and `:help` screens differ entirely for the same reason.
- Fixed (2026-12-08): Q, ^\ and -e start at the bottom row and output scrolls up, as in nvi (Q `1,2p`, `%p`, `^\`, Q `e`, `help`, `vi`). `-e`'s first message differs only in wording ([D193](#D193), KEEP). Test: cmd/govi/pty_test.go TestPtyExModeStartsAtBottom.
- Re-checked (research agent r1term, 2026-12-08; catmerge, HEAD 27ed928): still matches with a blank primary screen, but nvi's extra newline shows when the normal screen has content: `Q` after `seq 1 30` leaves govi's prompt one row lower than nvi's ([D367](#D367)). `!echo hi` in Q mode matches.
- Found by: normmisc "Q / ^\\ (ex mode) -- screen layout of ex mode"; modesearch "Q / ^\\ ex-mode screen placement" and "startup -e"; exfile "help / version ..." (Q:vi note); options Cosmetic (Q layout)

<a id="D177"></a>

### D177 -- Ex mode: :e file and :vi file switch to vi; Esc and s [FIXED]
- Kind: behavioral
- Operation(s): ex-mode `e`, `vi`, `<Esc>`, `s`
- Fixture: `a.txt`, `b.txt` ; `numbered 5`
- Keys: `"Q"`, then `"e b.txt\r"` ; `"Q"`, `"vi b.txt\r"` ; in ex mode, `"\x1bp"` ; in ex mode, `"s..."`
- nvi: `e b.txt` stays in ex mode ("b.txt: unmodified: line 2" printed). `vi b.txt` -> "Usage: [line] vi[sual] [-|.|+|^] [window_size] [flags]", staying in ex. `Esc p` -> "Unknown command name". `s` prints the last changed line.
- govi: `e b.txt` switches to full-screen vi showing b.txt. `vi b.txt` opens b.txt in vi. `Esc p` is silent. `s` prints nothing.
- Reproduced: 3/3
- Notes: ex-mode `^D` is in [D081](#D081).
- Note (2026-12-07, from the D174 and D113 fixes): in a batch `-e -s` script, after `e b.txt` (also `n`, `wn`) govi leaves ex mode, so later `.=` and `p` print nothing; nvi stays in ex mode and starts the new file on its last line. Whoever fixes this entry should give the file switch the D174 last-line rule. The `s` autoprint part is fixed by the D172 change.
- Fixed (2026-12-07), `e file` (and any file switch) in ex mode: govi stays in ex mode, with the cursor on the last line as in nvi; this also fixes lost batch output after `:e`. Left: `vi file` from ex mode, `<Esc>`, `s`. Test: engine/arglist_test.go TestExModeFileSwitchStaysInEx.
- Fixed (2026-12-07): in ex mode, `vi file` gives nvi's C_VISUAL_EX usage message and stays in ex mode; `[line]vi` enters vi on that line. `<Esc>` and `s` already matched. Left: placement (D176); a bare `s` message text belongs to :s. Tests: TestExModeVisualForms, TestExModeFileSwitchStaysInEx.
- Found by: modesearch "ex mode `:e file` / `vi file` / ^D"; normmisc "Q / ^\\ (ex mode) -- screen layout of ex mode" (Notes)

<a id="D178"></a>

### D178 -- Keys typed after Q in the same burst [KEEP]
- Kind: behavioral
- Operation(s): `Q` `^\` `gQ`, `:a` / `:i` / `:c` from vi
- Fixture: `numbered 5`
- Keys: `"Q:1,2p\rvi\r"` (one write)
- nvi: stays in ex mode with a blank screen and a `":"` prompt (typeahead after `Q` is discarded).
- govi: processes `"vi\r"` and returns to the vi screen showing the file.
- Reproduced: 3/3
- Notes: visible only when keys arrive in one write. insmap saw the same flush in nvi for `:a`/`:i`/`:c` entered from vi.
- nvi-bug review (nb3): **possibly nvi bug**, confidence low. Discarding typeahead on entering ex mode is not documented and is inconsistent with typing slowly. It is probably a tty-mode-switch artifact, so govi need not copy it. Recommendation: govi keeps its current behavior (process the typeahead).
- **Decided (user, 2026-12-09, round 2):** keep govi: it never loses keys (nvi keeps typeahead after Q in D482).
- Found by: normmisc "Q, ^\\, gQ with typeahead -- keys typed after Q in the same burst"; insmap (harness note)

<a id="D179"></a>

### D179 -- -t combined with file arguments; a second -t; :tagpop after -t [FIXED]
- Kind: behavioral
- Operation(s): `-t tag`
- Fixture: sorted tags file (`beeq b.txt 2`; `gam a.txt /^gamma/` ...)
- Keys: args `-t gam b.txt`, then `":n\r"` ; `-t gam`, then `":tagpop\r"` ; `-t gam -t beeq`
- nvi: `-t gam b.txt`, then `:n`, goes to b.txt. `-t gam -t beeq` -> "vi: only one tag file may be specified.", EXIT=1. `:tagpop` after `-t` is a quiet no-op.
- govi: `:n` -> "No more files to edit" (the file arguments are dropped when `-t` is used). A second `-t` is accepted (opens beeq). `:tagpop` switches to an empty temp buffer (`vi.NNN: 0 lines`).
- Reproduced: 3/3
- Notes: `-t` with an unknown tag, or a tag line past the end of the file: nvi shows the error + "Press any key to continue:" over an empty temp file; govi shows one message (cosmetic).
- Fixed (2026-12-07): -t is looked up before the files (ex_tag_first); the tag's file comes first in the argument list, then the file arguments; a second -t exits 1 with "only one tag file may be specified."; `:tagpop` right after -t is a quiet no-op. Tests: cmd/govi TestRun_tagFlagWithFiles, TestRun_flagConflicts.
- Found by: modesearch "-t tag combined with file args, and tagpop after -t"

<a id="D180"></a>

### D180 -- -w with a non-numeric size [FIXED]
- Kind: behavioral
- Operation(s): `-w size`
- Fixture: `a.txt`
- Keys: args `-w abc a.txt`
- nvi: starts normally, showing "set: window option: abc is an illegal number" + Press Enter.
- govi: prints "govi: not a valid number: abc" and the whole usage text; EXIT=2; never starts.
- Reproduced: 3/3
- Fixed (2026-12-07): a bad -w size is reported before the first screen ("set: window option: X is an illegal number") and the editor starts. Left: `-w 0` gives nvi a blank screen; govi uses 1. Test: cmd/govi TestRun_windowFlagNotNumber.
- Found by: modesearch "-w with a non-numeric size"

<a id="D181"></a>

### D181 -- -v -e: which flag wins [FIXED]
- Kind: behavioral
- Operation(s): `-v` `-e`
- Fixture: `a.txt`
- Keys: args `-v -e a.txt`
- nvi: the last flag wins -> ex mode. (`-e -v` -> vi; matches.)
- govi: `-v` always wins -> vi mode (as documented in govi's usage).
- Reproduced: 3/3
- Fixed (2026-12-07): the last of -e / -v wins. Tests: cmd/govi TestRun_lastModeFlagWins, TestScanFlags.
- Found by: modesearch "-v -e order"

<a id="D182"></a>

### D182 -- Command-line usage errors: exit code and text [FIXED]
- Kind: behavioral
- Operation(s): option parsing
- Fixture: `a.txt`
- Keys: args `-Z a.txt` ; `-w` ; `-c` ; `-t` ; `-c 2 -c 3 a.txt` ; `-t gam -r` ; `-h` ; `-r a.txt`
- nvi: EXIT=1, with the 2-line "usage: ex [-eFRrSsv] ...\nusage: vi [-eFlRrSv] ...". `-h` -> "illegal option -- h", EXIT=1. `-r a.txt` -> "No files named a.txt, readable by you, to recover".
- govi: EXIT=2, with "govi: unknown option: -Z" and about 22 lines of "Usage: govi [-eFGghlnRrSsv]..." help. `-h` prints help, EXIT=0. `-r a.txt` -> "govi: no recovery file for a.txt".
- Reproduced: 3/3
- Notes: the exit code is the behavioral part. `-T`/`-D` are rejected by both. `-r` with no recovery files gives the same text apart from the program prefix.
- Fixed (2026-12-07): command-line errors exit 1 with getopt's wording and nvi's two-line usage (govi's extra flags added); `-r file` with nothing to recover says "No files named X, readable by you, to recover". `-h` stays govi's help, exit 0 (a documented extension); the D172 exit-1 decision is unchanged. Tests: cmd/govi TestRun_unknownFlag, TestRun_wFlagRemoved, TestRun_flagConflicts, TestRun_recoverMissingFile.
- Found by: modesearch "usage errors: exit code and text"

<a id="D183"></a>

### D183 -- Errors in startup scripts (EXINIT, ~/.exrc) are silently ignored [FIXED]
- Kind: behavioral
- Operation(s): EXINIT, `$HOME/.exrc`
- Fixture: options' fixture; HOME = the test dir
- Keys / env: `EXINIT="set bogus"` ; `EXINIT="set ts=0"` ; `EXINIT="1"` ; `EXINIT="g/a/d"` ; `EXINIT="set nosecure"` ; `$HOME/.exrc` containing `"bogus"` / `"s/a/Z/"` / `"set ai\r\n"`
- nvi: shows the error ("EXINIT, 1: set: no bogus option: ..." + "Press Enter to continue:"). In a .exrc, the first failing line aborts the rest of that file (a later `set ai` is **not** applied). A CRLF line is an error.
- govi: no message; continues, applying the remaining rc lines (`set ai` takes effect).
- Reproduced: 3/3
- Notes: EXINIT/NEXINIT precedence, `|`- and newline-separated EXINIT, ~/.exrc vs ~/.nexrc, "EXINIT set => HOME rc skipped", and `set exrc` all match.
- Fixed (2026-12-07): the first failing command ends its startup source; the error ("EXINIT, 1: ..." / "\<path>, N: ...", plus "Ex command failed: pending commands discarded" when commands remain) is shown before the first screen with "Press Enter to continue". Before a file is read in, commands that need a file, and addresses, fail as in nvi. Left: the GUI does not show these startup messages. Tests: engine/arglist_test.go TestStartupScriptStopsAtError, TestStartupScriptNoFileYet.
- Note (2026-12-07): a CR-LF .exrc or :source file now fails at its first line as in nvi: the startup reader no longer strips the CR, and `:set` treats it as part of a word ([D137](#D137)). Left: after a failing `:so` line nvi adds a second message, "\<file>, 1: Ex command failed: pending commands discarded"; govi shows only the error. (Left part done since: matches nvi, 2026-12-29.)
- Re-checked (research agent r4excfg, 2026-12-08; catmerge, HEAD 27ed928): the stop-at-first-error rule and the option states afterwards match (15 startup cases; EXINIT/NEXINIT precedence, HOME/.nexrc vs .exrc, local .nexrc vs .exrc and the permission checks all match). The "Fixed" text overstates: `e`, `n`, `tag`, `so` of a file with `e`, and `r file` in startup scripts still differ ([D388](#D388)), `!` ([D389](#D389)), the wording of the errors ([D390](#D390)), an unreadable .exrc ([D391](#D391)), cwd == HOME ([D387](#D387)), and an empty NEXINIT / EXINIT ([D399](#D399)). Batch mode does not read startup files in either editor (match).
- Found by: options "startup scripts -- errors silently ignored"

<a id="D184"></a>

### D184 -- -S (secure) messages [FIXED]
- Kind: cosmetic
- Operation(s): `-S`
- Fixture: `a.txt`
- Keys: args `-S a.txt`, then `":r !ls\r"`
- nvi: "That form of read is not supported when the secure edit option is set."
- govi: "The ! command is not supported when the secure edit option is set"
- Reproduced: 3/3
- Notes: `:!ls`, `:sh`, and `:w x` match apart from the trailing `.`.
- Note (2026-12-07, D145 fix): `:stop`, `:suspend` and `^Z` also differ: nvi "The stop command is not supported when the secure edit option is set." (likewise suspend, ^Z); govi "Suspend is not permitted in secure mode". `:script`, `:perl` and `:tcl` give "The X command is unknown" in govi, which does not implement them.
- Fixed (2026-12-08): the secure-option refusals use nvi's texts: "That form of read/write is not supported when the secure edit option is set", "The stop/suspend/^Z command is not supported when the secure edit option is set". Tests: engine/l5msgs_test.go TestSecureMessages.
- Found by: modesearch "-S secure messages"

## 10. Search

<a id="D185"></a>

### D185 -- ESC at a / ? : prompt runs the line in nvi and cancels it in govi [FIXED]
- Kind: behavioral
- Operation(s): `<Esc>` on the `/`, `?`, and `:` lines
- Fixture: modesearch `s.txt` / `d.txt` / `a.txt`
- Keys: `"/foo\x1b"` ; `"G?foo\x1b"` ; `"d/foo\x1b"` ; `":s/foo/X/\x1b"` ; `":2\x1b"`
- nvi: ESC ends the line and runs it: the search moves the cursor; `d/foo<ESC>` deletes; `:s/foo/X/<ESC>` runs ("No match found.").
- govi: ESC cancels the prompt; nothing happens.
- Reproduced: 3/3
- Notes: the same nvi behavior appears in [D104](#D104) (`":ab\x1b[Dc"`).
- Fixed (2026-12-07): `<Esc>` on the `:` `/` `?` `!` lines runs the line, as nvi's v_tcmd TXT_ESCAPE does. On an empty line, `/` and `?` repeat the last search and `:` and `!` do nothing. With filec set to `<Esc>`, the key completes and does not run the line. Left: the `:s/foo/X/<Esc>` message is [D198](#D198)'s text, and the cedit window status line is [D155](#D155). Tests: engine/searchaddr_test.go TestPromptEscapeRunsLine, TestPromptEscapeFilec.
- Found by: modesearch "ESC at a / ? : prompt executes in nvi, cancels in govi"

<a id="D186"></a>

### D186 -- Search offsets (/pat/off) [FIXED]
- Kind: behavioral
- Operation(s): `/pat/` and `?pat?` with an offset, and `;` chaining
- Fixture: `s.txt` (`"the quick brown fox"`, `"jumps over the lazy dog"`, ... 11 lines) ; `d.txt` (with `path` on line 1)
- Keys / nvi / govi:
  - `"/lazy/0\r"`: nvi (1,0) (a line offset of 0 means col 0); govi stays on the match (1,15).
  - `"/quick/++\r"`: nvi +2 lines (2,0); govi +1 (1,0).
  - `"/quick/+99\r"`: nvi "Illegal address: only 11 lines in the file", not moved; govi moves to the last line.
  - `"/lazy/-99\r"`: nvi "Reference to a line number less than 0", not moved; govi moves (clamped), silently.
  - `"/quick/ +1\r"`, `"/lazy/- 1\r"`: nvi accepts a blank before or inside the offset (-> line 2); govi ignores the offset (cursor on the match).
  - `"/quick/e"`, `"/quick/e+1"`, `"/quick/s+1"`, `"/quick/b+1"`, `"/quick/x"`: nvi "Characters after search string, line offset and/or z command" (not moved); govi supports an `e`-style offset (cursor (0,4)), no error.
  - `"/quick/;/zzz"`: nvi moves to the first match (0,4), then reports the failure; govi does not move (0,0).
  - `"G?path?-1\r"`: nvi "The search command doesn't permit an address of 0" (stays on the last line); govi moves to line 1 (0,0). The wrapping `/path/-1` case: nvi "Search wrapped; The search command doesn't permit an address of 0"; govi "Search wrapped".
  - `"d/quick/-1"`: nvi shows the error above; govi is silent.
- Reproduced: 3/3
- Notes: `+N`, `-N`, `+`, `-`, a valid `;` chain, and `n` after an offset match.
- nvi-bug review (nb3): **likely nvi bug**, confidence high. The `;` sub-case is an nvi bug. v_search.c:166-170 says a failing `;` chain must leave the cursor unmoved, but ex_range has already moved sp->lno/cno and err2 restores only vp->m_final. govi's unmoved cursor is the intended behavior. Recommendation: govi keeps its current behavior (the cursor does not move).
- **Earlier decision (supports fixing):** GOTERM_DIVERGENCES.md #30 decided not to add `/pat/e` and `/pat/b` because nvi has no such offsets. govi now accepts them, so that decision supports removing them, not keeping them.
- Fixed (2026-12-07): a vi search line is parsed as nvi's ex address list (v_exaddr, ex_range with E_VISEARCH, ex_line). Offsets add up (`++`, `2 2`, `^`, blanks); a delta of 0 goes to the first nonblank; `;` chains any address; the range errors and "Characters after search string, line offset and/or z command" are given (so `/pat/e` and the other e/s/b forms are errors now); a trailing z command works; a motion with a delta is linewise. The failing-`;` sub-case keeps govi's behavior (nvi bug). Tests: engine/searchaddr_test.go TestSearchLineAddresses, TestSearchLineAddressZero, TestSearchLineOffsetMotion.
- Found by: modesearch "Search offsets (/pat/off)"

<a id="D187"></a>

### D187 -- Counts with / ? n N [FIXED]
- Kind: behavioral
- Operation(s): `[count]/` `[count]?` `[count]n` `[count]N`, and with `d`
- Fixture: modesearch `s.txt` ; `f1`
- Keys: `"3/the\r"` ; `"99/the\r"` ; `"G2?the\r"` ; `"/the\r2n"` ; `"/foo\r3N"` ; `"d2/foo"` ; `"2d/foo"` ; motion: `"/a\r3n"` ; `"/e\r3N"` ; `"/a\rd2n"` ; `"3/beta\r"` ; `"3/a\r"`
- nvi: `2n` / `3N` -> "Usage: n", no movement (`"/a\r3n"` stays at (0,4); `"/e\r3N"` stays at (0,7)). `"/a\rd2n"` -> "Usage: [buffer][count]d[count]motion". `3/the` lands at (1,0), as if the count were a line address (the same cursor for `99/the`). `G2?the` -> (10,2). `"3/beta\r"` -> (1,8); `"3/a\r"` -> (1,0). After `2/foo`, nvi draws the screen with two blank rows.
- govi: the count means the Nth match: `3/the` -> (1,11); `G2?the` -> (1,11); `3n` -> (0,9); `3N` wraps to (7,10) with "Search wrapped"; `"3/beta\r"` -> (0,6); `"3/a\r"` -> (0,4).
- Reproduced: 3/3
- Notes: modesearch could not decode nvi's exact rule for counted `/` (labelled a possible nvi bug at first). The general count rule is in [D028](#D028).
- nvi-bug review (nb3): **not an nvi bug**. `/`, `?`, `n`, and `N` take no count in nvi (no V_CNT in vi/v_cmd.c; vi.ref shows no count), so nvi reports "Usage" and, in a burst, the rest of the keys run as ordinary commands: `3/the\r` is Usage, then `t h`, `e`, `<CR>`, which lands at (1,0). That is the whole "rule"; govi's Nth-match reading is the divergence.
- Fixed (2026-12-07): by the [D028](#D028) rule, `[count]/`, `[count]?`, `[count]n`, `[count]N` and `d2n` now give nvi's Usage message. Not changed: `3dn` (count on the operator) still means the Nth match in govi.
- Fixed (2026-12-07), the `3dn` leftover: a count on the operator before n / N is accepted and ignored, as v_searchn / v_searchN never read vp->count. Test: engine/searchopcount_test.go TestOperatorCountSearchRepeat.
- Found by: modesearch "Count with / ? n N"; motion "n / N with a count; / with a count"; normmisc "count prefix ..." (3n/3N)

<a id="D188"></a>

### D188 -- With nomagic, \[ \] are not bracket expressions in govi [FIXED]
- Kind: behavioral
- Operation(s): `/` with `nomagic`
- Fixture: `s.txt` (`"... [d] ..."` on line 7)
- Keys: exinit `set nomagic`; `"/\\[d\\]\r"` ; `"/\\[a-c\\]bc\r"` (that is, the typed pattern `\[d\]`)
- nvi: finds a match (the bracket expression `[d]` matches the first line containing `d`, cursor (1,20)).
- govi: "Pattern not found".
- Reproduced: 3/3
- Notes: with nomagic, `.`, `*`, `\.`, `\*`, `~`, `^`, `$`, and a plain `[d]` all match.
- Fixed (2026-12-07): nomagic is nvi's re_conv, a textual rewrite before parsing that ignores brackets (`\[d\]` is `[d\]`, `\[.]` is `[\.]`) (engine/regex/regex.go reConv). Test: engine/regex/regex_test.go TestNomagicBracket.
- Found by: modesearch "nomagic: \\[ \\] are the bracket-expression operators"

<a id="D189"></a>

### D189 -- ^A (and ^]) with the cursor on a non-word character, a blank, or an empty line [FIXED]
- Kind: behavioral
- Operation(s): `^A`, `^]`
- Fixture: `d.txt`: line 3 `"foo foobar foo"`, line 4 `"  foo-bar baz_qux"`, line 5 `"--- ### foo"`, line 8 empty
- Keys: `"5G\x01"` (on `-`) ; `"5G4l\x01"` (on a space or `#`) ; `"4Gw\x01"` (on `-`) ; `"4G0\x01"` (on a leading blank) ; `"8G\x01"` (empty line) ; `"\x1d"` on a blank line
- nvi: searches for `-` without word anchors -> (4,1). `"5G4l^A"` -> (4,5). `"4Gw^A"` -> "Search wrapped". From a leading blank it moves to line 5 col 8 (the next `foo` after the first word on the line). An empty line: bell, no message. `^]` on a whitespace-only line (`"  "`, cursor col 0): cursor to (0,1), bell, no message; on an empty line: cursor stays, bell, no message.
- govi: "Pattern not found", cursor (4,0) ; not found ; "Pattern not found" ; finds the `foo` on the same line (3,2) ; "Cursor not in a word" ; "Cursor not in a word".
- Reproduced: 3/3
- Notes: resolved conflict (recheck 3/3): modesearch's "blank line" was whitespace-only (`"  "`), normmisc's was empty; both described nvi correctly for their line. govi stays put with "Cursor not in a word" (no bell) in both cases. Plain-word `^A` (count, mid-word, wrap, nowrap, ic, after d) matches.
- Added from the re-check of earlier documents (section 12): **Regression** (NVI_CORRECTNESS_FIXPLAN E DONE, commit d66c1bd): a keyword that is a non-word character followed by word characters (`^foo`, `.foo`, `-foo`, `*foo`, `$foo`, `\foo`, `#include`, `@foo`). Fixture `["^foo bar", "x ^foo y", "foo"]`, `"\x01"`: nvi finds the next `^foo` at (1,2); govi "Pattern not found". With `:set extended`, govi reports RE errors ("repetition-operator operand invalid", "parentheses not balanced", "empty (sub)expression") for `+foo`, `(foo`, `?foo`, `|foo`, where nvi finds the match. govi builds `\^\([^[:alnum:]_]\|$\)`, which neither BRE engine supports (corr, 3/3).
- Correction from the re-check of earlier documents (section 12): Notes say plain-word `^A` "after d" matches. `d^A`, `y^A`, and `c^A` diverge ([D228](#D228)).
- Fixed (2026-12-07): for ^A: the keyword is nvi's v_curword (skip blanks and move to the keyword; any first character plus word characters), the pattern is v_searchw's ERE, it is reused as an ERE by `n` and empty patterns, and an empty or blank line is M_BERR (bell; the message only with verbose). `d^A` ([D228](#D228)) uses the same keyword and ERE. Test: engine/searchaddr_test.go TestCtrlAKeyword. Under nomagic nvi's ^A never matches; govi's does (nvi-bug table).
- Fixed (2026-12-07) for ^]: tagJumpWord takes the same v_curword keyword as ^A (screen.curWord): `-foo` looks up "-foo", the b of "foobar" looks up "bar", and the cursor moves to the keyword. An empty or blank line only rings the bell (the message only with verbose). Test: engine/tagstack_test.go TestCtrlBracketKeyword.
- Re-confirmed 2026-12-08 by the Gemini verification (vtext, goterm): nvi "Pattern not found", govi "Search wrapped". The same agent found ^A on a punctuation keyword under nomagic jumps to the wrong place in both editors (Gemini G-14, nvi same).
- Found by: modesearch "^A word search on non-word / blank cursor"; normmisc Cosmetic ("^] on blank line")

<a id="D190"></a>

### D190 -- After an invalid regex, n repeats the earlier valid pattern [KEEP]
- Kind: behavioral
- Operation(s): `/`, then `n`
- Fixture: `s.txt`
- Keys: `"/fox\r/\\(\rn"` (that is, `/fox`, then `/\(`, then `n`)
- nvi: the bad pattern becomes the last pattern, so `n` repeats it -> "RE error: parentheses not balanced".
- govi: `n` repeats the earlier `fox` search ("Search wrapped").
- Reproduced: 3/3
- Notes: the RE error wording also differs ([D198](#D198)).
- nvi-bug review (nb3): **possibly nvi bug**, confidence low. Possibly an nvi artifact: re_compile saves the new pattern before regcomp validates it, so an invalid RE displaces the last good one. Nothing documents this. Recommendation: needs a decision (low impact). govi's behavior is the more useful one.
- nvi source: re_compile (ex/ex_subst.c:918-988) stores the new pattern in sp->re before regcomp, so a failed compile leaves the bad pattern as the last RE; search_init then recompiles it for `n` and fails again. `?\(` then `n` keeps the old direction (SEARCH_SET applies only after a good compile). Also: for `/\(` govi says "empty (sub)expression" where nvi says "parentheses not balanced"; the cause is the order of checks in engine/regex/parse.go parseEscape (a one-line fix, [D198](#D198) text).
- **Decided (user, 2026-12-09):** keep govi: the invalid pattern is reported, then `n` repeats the last valid one.
- Found by: modesearch "search after an invalid regex"

## 11. Cross-cutting message and report differences

<a id="D191"></a>

### D191 -- report: govi never prints "N lines deleted/added/changed/yanked/joined/shifted/moved" [FIXED]
- Kind: cosmetic
- Operation(s): the `report` option, applied to d, y, p/P, J, >, <, !, ~, u, `.`, and to `:d :s :co :t :m :j :> :< :g :v :! :u`
- Fixture: `nl(20)` ; `f8` ; `d.txt` (9 lines) ; others
- Keys: `"10dd"` ; `"6dd"` ; `"6yy"` ; `"6>>"` ; `"6J"` ; `"99J"` ; `"dG"` then `u` ; `"6!!sort\r"` ; `"!G..."` ; `"2d3j"` ; `"2y3y"` ; `"yG"` ; `"d}"` ; `"d/^$\r"` ; `":%s/line/x/\r"` ; `":set report=1\r2yy"` ; `":set report=2\r3dd"` ; `":set report=1\r:2,3d\r"` (and `:2,3co0`, `:2,3m$`, `:1,3j`, `:2,3>`, `:2,3s/e/X/`, `:g/e/d`, `:2,3!tr a-z A-Z`) ; `":%d\r:u\r"` ; `":v/a\\/b/s/$/!/\r"`
- nvi: a status-row message once the count exceeds `report` (default 5; `report=0` reports even "1 line deleted"): "6 lines deleted", "6 lines yanked", "6 lines added", "6 lines shifted", "6 lines joined", "13 lines joined", "3 lines added; 3 lines deleted", "2 lines moved", "7 lines changed", "20 lines changed". `u` / `:u` report too ("8 lines added" / "deleted" / "changed").
- govi: the status row is empty in every case, whatever `report` is set to.
- Reproduced: 3/3 (modesearch: 2/2)
- Notes: options and exedit classed this as behavioral, since the `report` option has no effect in govi; normedit, normmisc, motion, and modesearch classed it as cosmetic. `5dd` is silent in both, and `:g/foo/s/$/!/` matches.
- Fixed (2026-12-08): nvi's mod_rpt is ported (engine/report.go): counts per screen for added, changed, deleted, joined, moved, shifted and yanked lines at nvi's counting sites, reported after each vi command, after each colon command (joined to its message or after its output) and after each ex-mode command, once over `report`; dropped for -c commands and in batch mode. About 150 probes match (`10dd` "10 lines deleted", `6!!sort` "6 lines added; 6 lines deleted", `:%d` `:u` "20 lines added"). As in nvi, `:yank`, `:r` and text input count nothing. Tests: engine/report_test.go TestReportOption, TestReportAfterColonOutput, TestReportExMode.
- Found by: options "report -- govi never prints ..."; exedit "report option -- no ... messages after ex commands"; normedit "Cosmetic / status-line-only divergences" (line-count reports); normmisc Cosmetic (`report` messages); motion "messages (cosmetic)" ("9 lines yanked"); modesearch "report: vi-mode \"N lines deleted\" messages"

<a id="D192"></a>

### D192 -- Trailing period and program prefix on messages [FIXED]
- Kind: cosmetic
- Operation(s): most messages
- Fixture: any
- Keys: e.g. `":w\r"` ; `":n\r"` at the end of the list ; `":e #\r"` with no alternate ; `":tagpop\r"` on an empty stack ; `":ta zzz\r"` ; `":zzz\r"` ; `"/\\(\r"`
- nvi: many messages end in `.` ("No more files to edit.", "3 lines, 40 characters.", "Reached end-of-file without finding the pattern.", "The zzz command is unknown.", "No filename to substitute for #.", "The tags stack is empty.", "zzz: tag not found.", "The second address is smaller than the first."). RE errors have no period. The program prefix is `vi:`.
- govi: no period on those messages; a trailing `.` on RE errors; the prefix is `govi:`. Some file messages use the basename where nvi uses the full path (`:w!` -> "f.txt: 3 lines..." vs "/tmp/.../f.txt: 3 lines, 40 characters.").
- Reproduced: 3/3
- Added from the re-check of earlier documents (section 12): the program prefix comes from argv[0]: `ex -r` with an empty recovery dir, via an `ex` symlink: nvi "ex: No files to recover", govi "govi: No files to recover" (corr, NVI_CORRECTNESS_REVIEW #37, 3/3).
- Fixed (2026-12-08, user: follow nvi): the trailing period follows nvi's message path, not the text (engine/msgarea.go, a port of vs_msg/vs_ex_resolve). A message drops a period it ends with. The last message of a vi colon command gets one, also when the command comes from a map; a message line followed by one that needs a new line gets one; joined messages read "a; b.". No period: vi commands, `/` and `?` errors, the file status after `:e`/`:n`, the report, "Interrupted" (in a map: "Interrupted: mapped keys discarded"), ex output (`:=`, `:set x?`, `:args`, `:p`), the `!cmd` echo, `:!` messages (nvi SC_SCR_EXWROTE), and everything in ex mode, batch, `-c` and startup files. `:w !cmd` gets one, as in nvi. Kept texts: [D193](#D193) gets no period; [D194](#D194) gets one after a colon command and none after ZZ; [D205](#D205) and [D302](#D302) get none. Also: the messages of `|`-joined commands are all kept (`:w|zzz` shows both); `:args` wraps by nvi's count; the program prefix is argv[0]'s base name ("ex: No files to recover"), and getopt errors use argv[0] as given; a refused `.nexrc`/`.exrc` is reported as a startup message with no prefix (nvi exrc_isok) instead of on stderr under the screen. File messages already used the full path with "..." shortening. Checked: 204 probes against the oracle, 87 -> 166 matching; what is left is [D193](#D193), [D194](#D194) and [D205](#D205) (kept), [D323](#D323) (startup output position), entries already in the catalog (D119, D158, D165, D169, D295, D313) and deliberate govi texts (`:version`, `:set all`, usage lines); the `:!` position differences were [D307](#D307), since fixed. Found, not changed: [D319](#D319)-[D323](#D323). Tests: engine/msgperiod_test.go (TestMsgPeriodHelpers, TestMsgAreaPeriods, TestColonMessagePeriod, TestFileCommandPeriod, TestColonOutputNoPeriod, TestBarCommandsKeepMessages, TestReportAfterColonMessage, TestBangMessagesNoPeriod, TestExPathsNoPeriod), TestExrcDenialIsStartupMessage, TestRun_prognamePrefix, TestRun_getoptName.
- Re-checked (research agent r4excfg, 2026-12-08; catmerge, HEAD 27ed928): the first `:s///c` prompt wrongly carries this entry's period ([D385](#D385)).
- Also (hunt1, 2026-12-10): the period is still added to the remaining screen's status when a split closes: [D511](#D511).
- Found by: exfile "Systematic cosmetic differences"; modesearch (systematic pattern); options Cosmetic; normmisc Cosmetic (`:e #`)

<a id="D193"></a>

### D193 -- File-entry status message, and "N files to edit" [KEEP]
- Kind: cosmetic
- Operation(s): startup, `:e`, `:e!`, `:ex`, `:n`, `:N`, `:prev`, `:rew`, `:tag`, `^^`, `^G`, `+N`, `-c N`
- Fixture: any; multi-file arg lists
- Keys: args `a.txt` ; args `a.txt b.txt` ; `":e b.txt\r"` ; `"\x07"` with 2 args
- nvi: "a.txt: unmodified: line 1"; with several args, "a.txt: 2 files to edit: unmodified: line 1" (also "+3: 2 files to edit: new file: line 1"). `^G` with 2 args: "a.txt: unmodified: line 1 of 2 [50%]".
- govi: "a.txt: 5 lines, 55 characters" (the initial-load text, also after a file switch); never mentions "N files to edit" there. `^G` with 2 args inserts it instead: "a.txt: 2 files to edit: unmodified: line 1 of 2 [50%]".
- Reproduced: 3/3
- **Decided (user, 2026-12-08):** keep govi's "a.txt: 5 lines, 55 characters" on file entry.
- Seen again on every `-t`, `-c` and startup case of the research agents (masked in their probes), as expected. Open question: whether the KEEP covers the recovery status line of `vi -r name` ([D351](#D351)); see section 7.
- **Decided (user, 2026-12-08):** the KEEP also covers the status line after `vi -r name` ([D351](#D351)).
- Changed (user, 2026-12-29): "N files to edit" follows nvi now ([D540](#D540)): it is in the file-entry line, "a.txt: 2 files to edit: 5 lines, 55 characters", and not in `^G` after it. The "5 lines, 55 characters" stays.
- Also (hunt2, 2026-12-10): `vi -R` on a missing file: nvi "new file, readonly: line 1", govi "new file: line 1". The readonly flag and the `:w` refusal match.
- Found by: exfile "Systematic cosmetic differences"; modesearch "initial file message"; normmisc Cosmetic (`^G` multi-file; file-entry status line); options Cosmetic (startup message)

<a id="D194"></a>

### D194 -- Refusing a modified buffer: message text [KEEP]
- Kind: cosmetic
- Operation(s): `:e` `:n` `:N` `:prev` `:rew` `:recover` `:q` `:tag` `^^` on a modified buffer; `:q` / `:wq` on a temporary buffer
- Fixture: any modified buffer
- Keys: `"x:q\r"` ; `"x:n\r"` ; `"x\x1e"` ; `"x:e b.txt\r"` ; `":wq\r"` on an unmodified empty untitled buffer ; `"x:q\r"` on an untitled buffer
- nvi: "File modified since last complete write; write or use ! to override." (for `^^`/`:e`: "...; write or use :edit! to override"). `:wq` on a temporary buffer: overlay "File is a temporary; exit will discard modifications.", then exits. `:q` on a modified temporary buffer: "File modified since last complete write".
- govi: "No write since last change (use ! to override)" / "(use :e! to override)" / "(use :n! to override)" / "No write since last change". `:wq` on a temporary buffer: exits silently. `:q` on a modified temporary buffer: "File is a temporary; exit will discard modifications".
- Reproduced: 3/3
- **Decided (user, 2026-12-08):** keep govi's "No write since last change (use ! to override)" wording.
- Found by: exfile "Systematic cosmetic differences" and "misc"; normmisc Cosmetic; modesearch "^^ cursor position" and "minor cosmetic"

<a id="D195"></a>

### D195 -- OS error messages, including a leaked temp-file name [FIXED]
- Kind: cosmetic
- Operation(s): `:e`, `:w`, `:r`, `:so` errors
- Fixture: `M` ; options `f.txt`
- Keys: `":e nonexist\r"` (with an error) ; `":w nodir/x\r"` (missing directory) ; `":set writeany\r:w /tmp\r"`
- nvi: "Error: nonexist: No such file or directory" ; "Error: /tmp: Is a directory."
- govi: bare or odd text: "nonexist" ; "open /private/tmp/.../nope: no such file or directory" ; "open \<dir>/.govi-56305109: no such file or directory" (leaks govi's temp-file name) ; "open /.govi-667255668: read-only file system" (for `:w /tmp`, govi tries to create a temp file in `/`).
- Reproduced: 3/3
- Fixed (2026-12-08): OS errors read `Error: <name as typed>: <reason>` for write, read, source, edit, split and `:cs add`; govi's temp file name (`.govi-*`) no longer shows. Behavior leftovers are new entries [D308](#D308), [D309](#D309), [D310](#D310). Tests: engine/l5msgs_test.go TestOSErrorsNameTheFile.
- Found by: exfile "Systematic cosmetic differences"; options Cosmetic (`:w` to a directory)

<a id="D196"></a>

### D196 -- Long or multiple messages: overlay (nvi) vs truncation (govi) [FIXED]
- Kind: cosmetic
- Operation(s): any long message; `:args` with a long list; `:wn` with two messages
- Fixture: args `M B C` ; a narrow terminal ; `a.txt` + `b.txt`
- Keys: `":args\r"` (long list) ; `"x:wn\r"` (with a next file)
- nvi: the "+=+=" multi-line overlay + "Press any key to continue"; `:wn` shows two messages + "Press any key to continue:".
- govi: one status row, truncated with a leading `"..."`; `:wn` shows one message.
- Reproduced: 3/3
- Added from the re-check of earlier documents (section 12): a second editor on a locked file: nvi shows a 2-line overlay ("\<path> already locked, session is read-only." / "\<path>: unmodified, readonly: line 1") and "Press any key to continue:"; govi one status line "\<path>: already locked, session is read-only". Because nvi waits for a key, a following `x` lands differently. Read-only behavior matches (gd2, GOTERM #45, 2/2; gd1, 3/3).
- Fixed (2026-12-07): ex output and messages share one path, a port of nvi vi/vs_msg.c (engine/msgarea.go). One line goes on the status row. More lines scroll up over the text with the +=+=+ divider, waiting 'Press any key to continue [q to quit]' per screenful. At the end, the prompt is '[: to enter more ex commands]', or 'Press any key to continue:' after a file or screen switch. ':' continues below the output. Long messages are split and joined with '; ' as in vs_msg, and the file-switch status is cut from the front (MSTAT_TRUNCATE). :wn shows both messages. Left: trailing periods (D192); :wn shows the new file behind the messages. Tests: engine/outputoverlay_test.go (TestExOutput*, TestLongMessageIsSplit, TestWriteNextShowsBothMessages, TestSeveralMessages, TestStatusLineIsCut, TestPendingOutputColonOnLastPage).
- Period (2026-12-08): the "Left: trailing periods (D192)" note above is done ([D192](#D192)).
- Found by: exfile "Systematic cosmetic differences"; modesearch "minor cosmetic"

<a id="D197"></a>

### D197 -- Continue-prompt cursor column and text [FIXED]
- Kind: cosmetic
- Operation(s): the "Press any key to continue" prompt
- Fixture: `f5` ; any
- Keys: `":2,3p\r"` ; `":set all\r"`
- nvi: cursor (23,57), right after "...commands]:"
- govi: cursor (23,79) (end of row), with a trailing space ("]: "). Long `:set all` pages end with "[q to quit]".
- Reproduced: 3/3
- Fixed (2026-12-07): ex output and messages share one path, a port of nvi vi/vs_msg.c (engine/msgarea.go). One line goes on the status row. More lines scroll up over the text with the +=+=+ divider, waiting 'Press any key to continue [q to quit]' per screenful. At the end, the prompt is '[: to enter more ex commands]', or 'Press any key to continue:' after a file or screen switch. ':' continues below the output. Long messages are split and joined with '; ' as in vs_msg, and the file-switch status is cut from the front (MSTAT_TRUNCATE). :wn shows both messages. Left: trailing periods (D192); :wn shows the new file behind the messages. Tests: engine/outputoverlay_test.go (TestExOutput*, TestLongMessageIsSplit, TestWriteNextShowsBothMessages, TestSeveralMessages, TestStatusLineIsCut, TestPendingOutputColonOnLastPage).
- Period (2026-12-08): the "Left: trailing periods (D192)" note above is done ([D192](#D192)).
- Found by: exedit "continue prompt -- cursor column and text"; normmisc "single-line ex output ..." (Notes); options Cosmetic

<a id="D198"></a>

### D198 -- No-match, no-previous-pattern, and RE error texts [FIXED]
- Kind: cosmetic
- Operation(s): `:s` `&` `:g` failures; RE errors
- Fixture: any
- Keys: `":s/zzz/X/\r"` ; `"&"` with no previous substitution ; `"/\\(\r"` ; `"/a\\{\r"` ; `":s/~/Q/\r"` ; `":set ts=3x\r"`
- nvi: "No match found." ; "No previous regular expression" ; "RE error: parentheses not balanced" ; "invalid repetition count(s)"
- govi: "No match on lines 1,5" / "No match on lines 1,1" / "No match" ; "No previous substitution" / "No previous search pattern" ; "empty (sub)expression." ; "braces not balanced."
- Reproduced: 3/3
- Notes: the `:s` usage strings also differ ("Usage: [line [,line]] s [[/;]RE[/;]repl..." vs "[range]s[ubstitute]..."). The "script, N:" prefix is missing from "false: exited with status 1" in batch mode.
- Fixed (2026-12-08, user: "use nvi's wording"): `:s` that matches nothing outside a `:g` says "No match found" (was "No match on lines N,M"), with or without the c flag. `:s` with an empty pattern and no earlier one says "No previous regular expression" (EXM_NOPREVRE). The regex parser reports errors in Spencer's order (regcomp.c p_simp_re / p_ere_exp / p_count): a `\(` or ERE `(` at the end of the pattern is "parentheses not balanced", and a missing, too large or reversed count is "invalid repetition count(s)" before a missing close is seen, so `/\(` and `/a\{` give nvi's errors. RE errors no longer end in "." (nvi's regerror text has none; the vi-mode colon-command period is [D192](#D192)). A `:!` failure in batch mode starts with "script, N: " (or "file, N: " in a `:source`d file), as nvi's msgq does. Checked against the oracle: 45 BRE and 41 ERE malformed patterns and all of this entry's keys. `:s/~/Q/` was not a no-previous-RE case: both editors say "RE error: empty (sub)expression". The `:s` usage text already matched. Left: the trailing period on colon-command messages in vi mode ([D192](#D192)). Found, not changed: [D299](#D299), [D300](#D300), [D301](#D301), [D302](#D302). Tests: engine/nomatchmsg_test.go TestNviMessageWording, TestNviMessageWordingEx; engine/regex/regex_test.go TestCompileErrors, TestERECompileErrors; internal/conformance/errmsg_test.go TestBatchErrorMessages; cmd/govi/stub_frontend_test.go TestRun_exBatchBangStatusPrefix.
- Period (2026-12-08): colon-command RE and no-match messages end in "." in vi; `/` and `?` errors do not, as in nvi ([D192](#D192)).
- Found by: exedit "s/g/& messages and no-match behaviour -- text only"; normedit Cosmetic; normmisc Cosmetic; insmap ":abbreviate in ex command line" (Notes); modesearch "search after an invalid regex" and "minor cosmetic"; options Cosmetic

<a id="D199"></a>

### D199 -- Missing "No command to repeat", "No following lines to join", and # messages [FIXED]
- Kind: cosmetic
- Operation(s): `.` `J` `#`
- Fixture: `ab` ; `f1` ; any
- Keys: `"."` with nothing to repeat ; `"dfz."` ; `"dfzj."` ; `"jj."` ; `.` after an ex command ; `"GJ"` (last line) ; `"#x"` ; `#+` overflow
- nvi: "No command to repeat" ; "No following lines to join" ; "Usage: [count]# +|-|#" ; "Resulting number too large"
- govi: silent (a bell after an ex command) ; silent ; silent ; "Number too large"
- Reproduced: 3/3
- Fixed (2026-12-08): J on the last line says "No following lines to join"; `#` with a bad key gives "Usage: [count]# +|-|#" with no bell; "No command to repeat" and "Resulting number too large" already matched. Test: engine/l5feedback_test.go TestJoinAndIncrementMessages.
- Found by: normedit Cosmetic; normmisc Cosmetic; motion "messages (cosmetic)"

<a id="D200"></a>

### D200 -- govi adds "Movement past the end-of-file" [KEEP]
- Kind: cosmetic
- Operation(s): `[count]G`, `[count]dd`, `[count]>>` on a short buffer
- Fixture: `f1` ; a short buffer ; `numbered 100`
- Keys: `"99G"` ; `"d99G"` ; `"2jd99G"` ; `"3dd"` ; `"5dd"` ; `"3>>"` ; `"99dd"` ; `"99999999999G"` ; `"4294967297G"`
- nvi: goes or acts silently.
- govi: the same result, plus "Movement past the end-of-file".
- Reproduced: 3/3
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** govi displays messages ("Movement past the end-of-file" etc.) where nvi only bells unless `verbose` is set. Recorded as accepted, systemic govi policy, but flagged as a candidate for a future audit. Decided by: earlier session. Source: qa/CEDIT.md P6.
- **Decided (user, 2026-12-09):** keep govi.
- Found by: motion "G with count beyond EOF (and operators)"; normedit "d/y/c/>/< with j k ..." (status-only); normmisc "huge counts -- overflow" (Notes)

<a id="D201"></a>

### D201 -- "Search wrapped" shown in different places [KEEP (typeahead)] [FIXED (verbose, ! prompt)]
- Kind: cosmetic
- Operation(s): `dN`, `^A`, `G/x`, `d/pat`
- Fixture: `f1` ; normedit fixture
- Keys: `"/o\rdN"` ; `"j\x01"` ; `"3j\x01"` ; `"G\x01"` ; `"G/x\r"` ; `"jd/alpha\r"`
- nvi: `j^A` / `3j^A` -> "Search wrapped"; the others are silent.
- govi: `dN` -> "Search wrapped"; `j^A` silent; `G^A`, `G/x`, `jd/alpha` -> "Search wrapped".
- Reproduced: 3/3
- nvi-bug review (nb3): **likely nvi bug**, confidence high. nvi bug for `G/x` / `G^A`: f_search wraps without setting `wrapped` when the search starts at the end of the last line (search.c:179-188), so the message is lost. `G0/pat` and `gg0?pat` both report the wrap. govi's message is the consistent one. Recommendation: govi keeps its current behavior ("Search wrapped" for `G/x`, `G^A`).
- Added from the re-check of earlier documents (section 12): `"/apple\rdn"` and `"/apple\rcnX\x1b"` that wrap: nvi silent, govi "Search wrapped". `":set verbose\rjd/berry\r"`: nvi "Search wrapped; Search wrapped to original position", govi only the second message (gd2, GOTERM #61, 3/3).
- **Decided -- keep govi's behavior:** "Search wrapped" is withheld only while a map, `@` buffer, or paste is replaying, not for OS typeahead -- so burst-typed cases differ from nvi by design. Other sub-cases (the `G/x` nvi bug, `dn`/`cn`, verbose) were not decided. Decided by: earlier session. Source: historical/GOTERM_DIVERGENCES.md #61; commit 7a6e603; Tasks.md "Search wrap not reported".
- Fixed (2026-12-08): with verbose a wrapped search says "Search wrapped; Search wrapped to original position"; in `!/pat` the wrap message is cleared once the ! prompt shows; j^A, 3j^A, dn, cn, dN match. Kept as govi: d / c search motions that delete or join screen lines (nvi's message is wiped by a vs_deleteln redraw, an nvi display bug), and the G/x end-of-file nvi bug. Test: engine/splitstatus_test.go TestSearchWrappedMessages.
- Found by: normedit Cosmetic ("dN"); motion "messages (cosmetic)" (^A)

<a id="D202"></a>

### D202 -- Empty-register and @ messages [FIXED]
- Kind: cosmetic
- Operation(s): `p` `P` `@` `:@` `:pu`
- Fixture: any
- Keys: `"3jy\x01P"` / `"ywP"` / `"ybP"` with an empty default register ; `"@b"` `"@B"` `"@!"` `"@ "` `"@\x01"` `"@1"` `"@\""` `"@*"` ; `"@@"` with no previous ; `":@\""` ; `":pu\r"` / `":pu a\r"` empty
- nvi: "The default buffer is empty" ; "Buffer b is empty" (or `Buffer " is empty`) ; "No previous buffer to execute" ; "Buffer a is empty"
- govi: nothing (`p`/`P`) ; a bell, no message (`@`) ; silent (`@@`) ; "The buffer is empty" (`:pu`)
- Reproduced: 3/3
- Notes: when a mid-buffer `@` fails, nvi rings 3 or 25 bells; govi rings none.
- Fixed (2026-12-08): nvi's empty-buffer messages with its key names ("The default buffer is empty", "Buffer b is empty", "Buffer ^A is empty", "Buffer ^? is empty", "No previous buffer to execute"), with no bell; a failed `3@z` drops its count. Not copied (nvi bug): v_at sets SC_AT_SET before saving the name, so after a failed `@b` nvi's `@@` says "Buffer ^@ is empty"; govi says "Buffer b is empty". Tests: engine/l5feedback_test.go TestBufferEmptyMessages, TestFailedAtDropsCount.
- Found by: motion "messages (cosmetic)"; normmisc Cosmetic (@ messages); exedit "@ / * buffer execution ..." (Notes) and "pu" (Notes)

<a id="D203"></a>

### D203 -- Unbound keys and boundary bells [FIXED]
- Kind: cosmetic
- Operation(s): unbound normal keys; scrolling and motions at a boundary
- Fixture: `text6` ; `numbered 100`
- Keys: `v V g K q gv gf gt gT` and `^O ^X ^K ^@ ^_ ^?` ; `dv` `dq` `dK` ; `^F` at the end of the file ; `^B` at the top ; `^D` at the end ; `^U` at the top ; `^E` at the end ; `^Y` at the top ; `3h` at col 0 ; `3k` `3X` `3b` `3B` `3-` `3[[` at the start ; `"Zx"` ; `@` on an empty register
- nvi: "X isn't a vi command" with no bell (just the message for `^O ^X ^K ^@ ^_`). One bell at each boundary listed. Message only (no bell) for `z`/`Z` + an unknown key and `@` on an empty register.
- govi: a bell for unbound keys, some with no message (`gf gt gT ^O ^X ^K ^@ ^_ ^?`). Silent at those boundaries. A bell for `z`/`Z` + an unknown key and for `@` on an empty register.
- Reproduced: 3/3
- Notes: `g` + the next key runs that key as a command in both. The bodies and cursors match, except for `DEL` ([D037](#D037)), `ESC[F`, `ESC O A/P`, and `ESC[1;5C` (normmisc lists these as differing; not characterized further).
- Added from the re-check of earlier documents (section 12): `$l` at the last column and `x` on an empty buffer: nvi rings one bell, govi none (parity, 3/3).
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** The bell-versus-message policy (see D200). Accepted but flagged for a future audit; the missing messages for unbound keys were not part of it. Decided by: earlier session. Source: qa/CEDIT.md P6.
- **Decided (user, 2026-12-08):** follow nvi: the earlier KEEP - ASK FIRST on the bell-versus-message policy is withdrawn.
- Fixed (2026-12-08): unbound keys say "X isn't a vi command" with no bell (v V g K q gv ^O ^X ^K ^@ ^_ ^? tab = * \\ g_); the boundary bells match nvi for h / 3h / ^H, X / 3X, b / B, [[, $l, w / W / e / E at the end of the file, G]], dh / db / yh, x / l / dl / cl on an empty line, and x / dd / yy / >> / << / Y on an empty buffer; H / L with a count past the screen match; cc / S / C on an empty file show "Append"; a bare `(` at the start of the file is silent. z / Z / @ failures ring no bell (their texts: [D036](#D036), [D133](#D133), [D202](#D202)). Left: gf / gt / gT ([D208](#D208), kept); `d(` at the start of the file deletes a character in nvi (nvi bug, not copied). New: [D316](#D316). Tests: engine/bells_test.go TestUnboundKeysNoBell, TestBoundaryBells, TestHLCountPastScreen, TestUnknownSecondKeyNoBell.
- Found by: normmisc Cosmetic ("Unbound normal keys", "Bell vs nothing at boundaries")

<a id="D204"></a>

### D204 -- "Interrupted" on ^C at prompts [FIXED]
- Kind: cosmetic
- Operation(s): `^C` on the `:`, `/`, `?`, and Q lines; at the "more" prompt
- Fixture: any
- Keys: `":foo\x03"` ; `"/foo\x03"` ; `"Q"`, then `"\x03"` ; `":%p\rq"` at the more prompt
- nvi: "Interrupted" (+ a bell on the colon line).
- govi: cancels silently.
- Reproduced: 3/3
- Correction from the re-check of earlier documents (section 12): at the "Press any key to continue [q to quit]" prompt of a multi-page `:%p`, govi does not "cancel silently": `^C` shows the next page. nvi ends the listing with "Interrupted" (parity, 3/3).
- Fixed (2026-12-08): ^C (or q) at the more-prompt ends the listing and shows "Interrupted"; ^C at a vi command rings the bell; in Q, ^C at the prompt prints a newline and prompts again, and in a / i / c input says "Interrupted" and ends the input. ^C on the `:` / `/` / `?` lines: see [D291](#D291). Error messages are not in reverse video ([D304](#D304)). Tests: engine/exprint_test.go TestInterruptAtMorePrompt, TestExInterrupt; cmd/govi/pty_test.go TestPtyExInterruptAtPrompt.
- Found by: normmisc Cosmetic; modesearch "^C at a / or : prompt"

<a id="D205"></a>

### D205 -- ! filter messages [KEEP (echo of the expanded command)] [FIXED]
- Kind: cosmetic
- Operation(s): `!!`, `!`, ex `!`
- Fixture: normedit fixture ; exedit `f5`
- Keys: `"!!echo %\r"` ; `"!!!\r"` ; `"!!\r"` (empty command) ; `":0!echo\r"`
- nvi: does not echo the expanded command; empty command -> nothing; "The ! command doesn't permit an address of 0".
- govi: echoes the expanded command on the status row (`"!echo hi"`); "Usage: [range]!command"; "Invalid address".
- Reproduced: 3/3
- **Decided (user, 2026-12-08):** keep govi's echo of the expanded command; use nvi's `:0!` message "The ! command doesn't permit an address of 0".
- Fixed (2026-12-08): `:!` and `:2!` with no command give `Usage: [line [,line]] ! command` (`:0!` already matched); an empty vi `!!<CR>` does nothing. govi's echo of the expanded command is kept (user decision). Tests: engine/l5msgs_test.go TestBangEmptyCommand.
- Found by: normedit Cosmetic; exedit "! filter -- batch-only/cosmetic"

<a id="D206"></a>

### D206 -- Tag error messages [FIXED]
- Kind: cosmetic
- Operation(s): `^]` `:ta`
- Fixture: tags files as in [D124](#D124)
- Keys: `^]` with the tags file missing ; a tag line number past the end of the file ; a nonexistent tag file ; a missing pattern
- nvi: appends "; Error: tags: No such file or directory"; shows a "+=+=" overlay + "Press any key" ("nof: the tag's line number is past the end of the file."); "miss: search pattern not found; DIR/t.c: unmodified: line 1".
- govi: "Search pattern not found" / "DIR/nofile.c: new file".
- Reproduced: 3/3
- Added from the re-check of earlier documents (section 12): with `taglength=3`, `^]` on `func`: nvi "fun: tag not found" (the truncated name), govi shows the full word (corr, NVI_CORRECTNESS_REVIEW #15).
- Partly fixed (2026-12-07): a failed tag search says "X: search pattern not found". Left: the missing-tags-file text and the overlay. (The missing-tags-file text done since: matches nvi, 2026-12-29.)
- Note (2026-12-07): the `taglength` sub-case now matches nvi (checked by the leftovers fix agent after the ^] keyword change).
- Fixed (2026-12-08): an unreadable tags file is reported (`Error: tags: <reason>`) after "tag not found", once per file until the option changes or the file reads. A tag address that fails after a file switch is shown before the new file's status line (joined with "; " after ^], an overlay after `:ta`). Tests: engine/l5msgs_test.go TestTagMissingTagsFile, TestTagAddressErrorThenStatus.
- Also (hunt2, 2026-12-10): an empty (zero-byte) tags file is [D497](#D497).
- Found by: normmisc Cosmetic ("^] errors")

<a id="D207"></a>

### D207 -- ^^ and :e # messages [FIXED]
- Kind: cosmetic
- Operation(s): `^^`, `:e #`
- Fixture: any
- Keys: `"\x1e"` with no alternate ; `":e #\r"` with none
- nvi: "No previous file to edit" ; "No filename to substitute for #."
- govi: "No alternate file" ; the same text without the period
- Reproduced: 3/3
- Fixed (2026-12-08): ^^ with no alternate file says `No previous file to edit` (`:e #` already matched). Tests: engine/l5msgs_test.go TestCtrlCaretNoAlternate.
- Period (2026-12-08): `:e #` messages now end in "." as in nvi ([D192](#D192)).
- Found by: normmisc Cosmetic; modesearch "^^ cursor position" (messages)

<a id="D208"></a>

### D208 -- Display while a command is pending (two-key commands, a bare count, ") [KEEP]
- Kind: cosmetic
- Operation(s): `` m ' ` f d y c < > ! z Z @ " [ ``, a bare count, with or without `showmode`
- Fixture: `f1` ; any
- Keys: `"3"` ; `"j3"` ; `"d"` ; `"\""` with `:set smd`
- nvi: does not repaint while waiting for the second key (the cursor and the old status line stay). After a bare count, the status line shows "\<file>: unmodified: line 1", and `"j3"` reports cursor (0,0). With showmode, after `"`, the previous command line stays.
- govi: repaints at once; the status line is blank; `"j3"` cursor (1,7); after `"` with showmode it shows "Command".
- Reproduced: 3/3
- Notes: visible only if the screen is read in the middle of a command.
- **Decided (user, 2026-12-08):** keep govi; govi repaints while a command is pending, nvi leaves a stale screen.
- Re-checked (research agents r2timing and r3motion, 2026-12-08; catmerge, HEAD 27ed928): the same mechanism shows through type-ahead and map prefixes. Typing `xy` or `xd` in one write leaves nvi's screen stale until the next key (nvi draws "lpha beta gamma" only when `w` arrives 900 ms later; govi draws it at once; with `:map xyz dd` the `x` times out in the buffer after keytime but nvi's screen is not updated; vi/vs_refresh.c:95-96 skips the update while keys are waiting). Pending-count cases `G3`, `jd`, `3`, `G"`, `2G5` differ the same way (89 sweep cases). Both research items (NEW-r2timing-5, NEW-r3motion-6) are this entry; no new entry. Worth knowing for harness authors: a harness that sends key bursts sees stale nvi screens.
- Found by: normmisc Cosmetic ("Pending two-key commands"); motion "messages (cosmetic)" (bare count); options Cosmetic (showmode after `"`)

<a id="D209"></a>

### D209 -- co / t / m, :k, and usage-string texts [FIXED]
- Kind: cosmetic
- Operation(s): `:co` `:t` `:m` `:k` `:e` `:vs`
- Fixture: `fq` ; `M`
- Keys: `":2,3m2\r"` (into its own range) ; `":2co\r"` ; `":1t9\r"` text ; `":4k\r"` ; `":e a b\r"` ; `":e *.txt\r"`
- nvi: "Destination line is inside move range" ; "Usage: [line [,line]] co[py] line [flags]" ; "Illegal address: only N lines in the file" ; "Usage: [line] k key." ; "Usage: [Ee][dit][!] [+cmd] [file]."
- govi: "Destination is inside the source range" ; "Destination address required" ; "Invalid address" ; "Usage: mark \<character>" ; "Usage: :e[dit][!] [file]"
- Reproduced: 3/3
- Fixed (2026-12-08): `:m` into its own range says `Destination line is inside move range`; the co / t / m / k usage texts already matched. Tests: engine/l5msgs_test.go TestMoveIntoItself.
- Found by: exedit "co / t / m -- messages only"; normmisc ":k" (Notes); exfile "misc"

<a id="D210"></a>

### D210 -- :set error texts [FIXED]
- Kind: cosmetic
- Operation(s): `:set` errors
- Fixture: any
- Keys: `":set nosuch\r"` ; `":set nosw\r"` ; `":set ai=1\r"` ; `":set number=3\r"` ; `":set nonumber=1\r"` ; `":set ts=0\r"` ; `":set sw=0\r"` ; `":set sw=abc\r"` ; `":set ts=abc\r"` ; `":set no\r"` ; `":set =\r"` ; `":set ts =4\r"` ; `":set ts& ts?\r"`
- nvi: "set: no such option: 'set all' gives all option values." ; "set: sw option isn't a boolean." ; "set: [no]ai option doesn't take a value." ; "set: the ts option may never be set to 0." ; "sw option: abc is an illegal number." ; `:set no` -> `noprint=""` ; `:set =` / `:set ts =4` -> usage line ; `:set ts& ts?` appends the next query to the error line.
- govi: "set: no nosuch option: ..." ; "set: shiftwidth is not a boolean option" ; "set: autoindent is not a settable-value option" (`nonumber=1`: "no nonumber option") ; "set: tabstop: may not be zero" ; `shiftwidth: illegal value "abc"` ; `:set no` / `:set =` -> "set: : ambiguous".
- Reproduced: 3/3
- Note (2026-12-07): the :set error texts are nvi's since the options port (D137 / D139); the trailing "." of nvi's vi-mode messages is not copied.
- Checked (2026-12-08): the `:set` error texts match apart from the trailing period ([D192](#D192)).
- Period (2026-12-08): `:set` errors now end in "." in vi, as in nvi ([D192](#D192)).
- Found by: exfile "set error texts -- cosmetic"; options Cosmetic

<a id="D211"></a>

### D211 -- Miscellaneous file-command messages [FIXED]
- Kind: cosmetic
- Operation(s): `:w` `:w>>` `:r` `:vi` `-S -c wq`
- Fixture: `M` ; `a.txt`
- Keys: `":w ~/tt.txt\r"` ; `":w>> new.txt\r"` ; `":r b.txt\r"` ; `":r big.txt\r"` (60 lines) ; `":vi\r"` with no argument in vi mode ; args `-S -c wq a.txt`
- nvi: shows the expanded path ; "new file:" ; "b.txt: 2 lines, 10 characters." ; the same form for big files ; re-edits with "main.txt: unmodified: line 1" ; prints "a.txt: 5 lines, 55 characters" on exit.
- govi: just the name ; "appended:" ; no message ; "60 lines added" ; silent ; nothing.
- Reproduced: 3/3
- Added from the re-check of earlier documents (section 12): `:visual` and `j:vi` behave like `:vi`: nvi "\<file>: unmodified: line N", govi silent (pnew, 3/3).
- Fixed (2026-12-08): `:r` gives "name: N lines, M characters"; write messages use the expanded name (`:w ~/tt.txt`), with nvi's ".../dir/file" trimming, and "new file:" for `:w>>` to a missing file; in vi mode `:vi` / `:visual` edit the current file again as `:e` does (the status text is govi's, [D193](#D193) KEEP). Left: `-S -c wq` prints its message on row 0 of the terminal after exit; nvi prints it at the bottom. Tests: engine/l5feedback_test.go TestReadFileMessage, TestWriteMessages, TestVisualReedits.
- Period (2026-12-08): write and read messages now end in "." in vi, as in nvi ([D192](#D192)). The `-S -c wq` message position is part of [D323](#D323).
- Fixed (2026-12-08): the `-S -c wq` message is printed at the bottom, as nvi does ([D323](#D323)).
- Found by: exfile "misc" and "read"; modesearch "minor cosmetic"

<a id="section-12"></a>

## 12. Still standing from earlier divergence documents

After the sweep above, five agents took every item of the older divergence documents
and re-ran it against the oracle with today's binaries (the ones named at the top of
this document):

- gd1: `GOTERM_DIVERGENCES.md` #1-#36 and its "Status:" paragraphs
- gd2: `GOTERM_DIVERGENCES.md` #37-#61, Undocumented, Inconclusive, Known/accepted,
  What matches, Appendix
- corr: `NVI_CORRECTNESS_REVIEW.md` and `NVI_CORRECTNESS_FIXPLAN.md`
- pnew: `parity-new.md`
- parity: `docs/parity.md`, `docs/parity-review.md`, `goterm/parity-gaps-report.md`

Unlike the first sweep, these agents read the old documents. They used the same goterm
harness, diffing the whole screen including the status row, the cursor, and where
relevant the files on disk. `Reproduced` gives k/n as each agent reported it. Only items
that still diverge and are not already covered by D001-D211 get an entry here. A case
that fits an existing entry was added to that entry ("Added from the re-check of
earlier documents"), and a problem found in an existing entry is noted in it
("Correction from the re-check ..."); the entries touched are listed at the end of this
section. Old-document claims that are now wrong are under [Stale claims in the older
documents](#phase2-stale). `Earlier status` quotes what
the old document said. **Regression** means the old document said the case was fixed or
matched nvi, and it diverges today. Probe files:
`.../scratchpad/{gd1,gd2,corr,pnew,parity}/goterm/probe_*_test.go`. Reports:
`.../scratchpad/findings/phase2-{gd1,gd2,corr,pnew,parity}.md`.

Tally: 36 new entries (D212-D247). 34 are `behavioral` and 2 are `cosmetic`; none is
`batch-only`. 3 are regressions: [D229](#D229), [D230](#D230), and [D237](#D237). A
fourth regression (`^A` on a non-word keyword, FIXPLAN E) fits [D189](#D189) and is
listed under the additions. Two new entries lose data and belong in
[Most serious](#most-serious) (added there): [D234](#D234) (`:9w` empties the file) and
[D243](#D243) (`:w` rewrites invalid UTF-8 as U+FFFD). 15 existing entries got
additions and 11 corrections (listed at the end of this section).

<a id="D212"></a>

### D212 -- . after an operator with a search motion (d/pat, d?pat, dn, c/pat) [FIXED]
- Kind: behavioral
- Operation(s): `.` after `d/` `d?` `dn` `c/`
- Fixture: `["aa bb aa bb aa bb aa", "second", "third"]`
- Keys: `"d/bb\r."` ; `"d/bb\r.."` ; `"$d?bb\r."` ; `"/bb\r0dn."` ; `"c/bb\rXY\x1bw."` ; `"d/bb\r2."`
- nvi: `.` repeats the operator with the same search motion: `"d/bb\r."` -> `"bb aa bb aa"`; `".."` -> `"bb aa"`; `"$d?bb\r."` -> `"aa bb aa a"`; `"c/bb\rXY<Esc>w."` -> `"XYbb XYbb aa bb aa"`.
- govi: `.` does nothing after `d/`, `d?`, and `dn` (the line stays `"bb aa bb aa bb aa"`). After `c/`, `.` leaves a stray `/` prompt on the status row (cursor (23,1)) and the line becomes `"XYbbaa bb aa bb aa"`.
- Reproduced: 3/3
- Earlier status: GOTERM #35 FIXED 2026-06-28 (verified `d/baz`, `y/baz P`, `d/foo` only). The plain `d/`, `y/`, `c/` forms still match.
- Notes: [D013](#D013) and [D014](#D014) cover `.` after a yank, `U`, and `!`, not after a search motion.
- Fixed (2026-12-07): an operator with a `/` or `?` motion sets dot when the search completes, and `dn` no longer clears it. `.` searches again with the last RE in the same direction, with no offset and no prompt (nvi v_exaddr VC_ISDOT), so `c/pat` no longer leaves a stray prompt. Test: TestDotRepeatsSearchMotion.
- Found by: gd1: GOTERM_DIVERGENCES.md #35

<a id="D213"></a>

### D213 -- > and ! with a / ? or { motion that ends at column 0 include the target line [FIXED]
- Kind: behavioral
- Operation(s): `>` `!` with `/pat` `?pat` `{`
- Fixture: `["foo bar foo baz", "hello world", "aaa bbb", "one", "two", "three"]` ; the GOTERM #36 `"One.  Two."` paragraph document
- Keys: `">/aaa\r"` ; `"w>/aaa\r"` ; `"!/aaa\rtr a-z A-Z\r"` ; `"G>?aaa\r"` ; `"G>{"` ; 3-line file `"w>/qux\r"`
- nvi: the exclusive motion ending at column 0 stops at the end of the previous line, so `>/aaa` shifts lines 1-2 and leaves `"aaa bbb"` alone, `!/aaa` filters lines 1-2 only, and `G>?aaa` and `G>{` leave the target line out. Cursor after `G>?aaa`: (4,8).
- govi: shifts or filters the target line too (`"        aaa bbb"`, `"AAA BBB"`, `"        Five."`). Cursor after `G>?aaa`: (2,8).
- Reproduced: 3/3
- Earlier status: GOTERM #35 FIXED 2026-06-28 (for `d/pat`). `d/aaa`, `y/aaa`, `c/aaa`, `</aaa`, `>}`, and `>j` match.
- Notes: the same column-0 rule as [D001](#D001) and [D069](#D069). [D007](#D007) is the cursor after a backward `>`, and [D062](#D062) is `d%`.
- Fixed (2026-12-07): operate does the column-0 back-up and the linewise promotion for every operator before the `!` and `<`/`>` branches, so `>/aaa`, `!/aaa`, `G>?aaa` and `G>{` leave the target line alone. After a shift whose back-up left the cursor's line out of the range, the cursor goes to the first nonblank of the last line shifted (ex/ex_shift.c), so `G>?aaa` ends at (4,8). b/B from column 0 is not backed up for `>` `<` `!`, as in nvi ([D057](#D057) keeps govi's back-up for d c y). Test: engine/opcol0_test.go TestShiftSearchColumn0.
- Found by: gd1: GOTERM_DIVERGENCES.md #35

<a id="D214"></a>

### D214 -- :pu of a characterwise buffer opens a new line [FIXED]
- Kind: behavioral
- Operation(s): `:pu`
- Fixture: `["foo bar foo baz", "hello world", "aaa bbb", "one", "two", "three"]`
- Keys: `"yw:pu\r"` ; `"\"ayw:pu a\r"` ; `"yw:2pu\r"` ; `"yw:$pu\r"` ; `"x:pu\r"` ; `"dw:pu\r"` ; `"yw:0pu\r"`
- nvi: inserts the text after the cursor character, like `p`: `"yw:pu"` -> `"ffoo oo bar foo baz"`, cursor (0,1). `:2pu` -> `"hfoo ello world"`. `:$pu` -> `"tfoo hree"`. `:0pu` -> "Error: unable to retrieve line 0", no change.
- govi: treats every buffer as linewise: a new line `"foo"` below the addressed line, cursor (1,0). `:0pu` puts it above line 1.
- Reproduced: 3/3
- Earlier status: GOTERM #25 OPEN (cursor line only; the characterwise case was not mentioned).
- Notes: linewise `:pu` content matches; its cursor is [D083](#D083).
- Fixed (2026-12-07): a characterwise buffer is put after the addressed character as p does, at the address's column (cursor column for no address, `.` or a search; the mark's for 'x; 0 for a number or `$`), and the cursor lands on the first character put. Not copied: nvi's `:0pu` / `:pu` in an empty file fail with "unable to retrieve line 0" (govi puts before the first character / makes the text the file), and nvi's cursor column comes from the old cursor, not the address (`$:2pu`). Test: engine/exputinput_test.go TestExPutCharwise.
- Found by: gd1: GOTERM_DIVERGENCES.md #25

<a id="D215"></a>

### D215 -- Ex print of more than 22 lines: nvi scrolls, govi pages through the overlay [FIXED]
- Kind: behavioral
- Operation(s): `:p` `:nu` `:l` `:%p` over more lines than the screen holds
- Fixture: `"001".."030"` ; `"001".."040"` ; `"001".."060"`
- Keys: `":1,30p\r"` ; `":1,24p\r"` ; `":1,23p\r"` ; `":%p\r"` (40 lines) ; `":1,30nu\r"` ; `":1,30l\r"` ; `":1,50p\r \r"` ; 10x40 screen `":1,30p\r"`
- nvi: the output scrolls up like a teletype. The first page is lines 001-023 on rows 0-22 with no divider, and "Press any key to continue [q to quit]:" on row 23, cursor (23,39). `:1,23p` ends with cursor (22,0) and no prompt. After `:1,50p` + space, row 0 shows 028.
- govi: the `+=+=` divider on row 0, lines 001-022, then the prompt, cursor (23,79). 23 and 24 lines already get the overlay and a prompt. After `:1,50p` + space, row 0 shows 039.
- Reproduced: 3/3
- Earlier status: GOTERM #17 FIXED 2026-06-28 ("the overlay uses vs_msg layout"; only `:1,3p/l/#` were verified).
- Notes: 22 lines or fewer match. The prompt column alone is [D197](#D197).
- Fixed (2026-12-07): ex output and messages share one path, a port of nvi vi/vs_msg.c (engine/msgarea.go). One line goes on the status row. More lines scroll up over the text with the +=+=+ divider, waiting 'Press any key to continue [q to quit]' per screenful. At the end, the prompt is '[: to enter more ex commands]', or 'Press any key to continue:' after a file or screen switch. ':' continues below the output. Long messages are split and joined with '; ' as in vs_msg, and the file-switch status is cut from the front (MSTAT_TRUNCATE). :wn shows both messages. Left: trailing periods (D192); :wn shows the new file behind the messages. Tests: engine/outputoverlay_test.go (TestExOutput*, TestLongMessageIsSplit, TestWriteNextShowsBothMessages, TestSeveralMessages, TestStatusLineIsCut, TestPendingOutputColonOnLastPage).
- Period (2026-12-08): the "Left: trailing periods (D192)" note above is done ([D192](#D192)).
- Found by: gd1: GOTERM_DIVERGENCES.md #17

<a id="D216"></a>

### D216 -- Wrapped lines and lines taller than the screen: viewport and cursor placement [KEEP (O/P above a cut top line)] [FIXED]
- Kind: behavioral
- Operation(s): `j` `k` `G` `NG` `n` `$` `^D` `^U` `^F` `^B` `^E` `^Y`, the end of a long insert, onto or across long wrapped lines
- Fixture: gd1 8x20: `"0123...XYZ"` (72 chars, 4 rows) / `"short"` / a 4-row line / `"end"`; gd1 5x20: `"1"` / `"abcdefghi "` x 20 / `"3"`. gd2 12x40: `["top", 604 x "a", "bot", "x", "y"]`; 10 lines of 90 chars. corr 12x40: `["aa", N x "y", "xx"]`. parity 24x80: A = `l1..l21`, a 200-char line, `"end"`; A2 (12x40) = 8 short lines, a 200-char line, `"end"`; B = `"a"`, a 2500-char line, `"b"`
- Keys / nvi / govi:
  - A line that only partly fits: gd1 `"jj"`: nvi does not scroll; line 3 starts at row 5 and is cut after 2 rows, cursor (5,0). govi scrolls until the whole line fits (top `"short"`, cursor (1,0)). parity A `"22G"`: nvi top `l1`, the long line on rows 21-22, cursor (21,0); govi top `l2`, cursor (20,0). A2 `"9G"`: nvi (8,0) top `l1`; govi top `l3`, (6,0).
  - `G`, `NG`, `n` with wrapped lines (gd2, 10 x 90 chars): `"G"`: nvi bottom-justifies, with the tail of the previous line on rows 0-1, cursor (8,0); govi starts the screen on a whole line and leaves `~` rows at the bottom, cursor (6,0). `"6G"`: (5,0) vs (3,0). `"/H1\rn"` also differs.
  - `j` or `NG` onto a line taller than the screen: nvi keeps the previous line on row 0 and draws the tall line from row 1, clipped at the bottom, cursor (1,0). govi scrolls the tall line to row 0, cursor (0,0). Seen by gd1 (`"j"`), gd2 (`"j"`, `"2G"`, `"2Gj"`), corr (`"j"` once N >= 401 at 12x40; N = 400 matches), and parity (B `"j"`). gd2 `"jj"`: nvi shows the tall line from row 0, cursor (8,0); govi shows `bot x y`, cursor (0,0).
  - `$` on a tall line: nvi shows the tail of the line, with the cursor on a text row. govi shows the head, with the cursor on the status row: corr 12x40 from 441 chars, govi (11,39); parity B `"j$"`: nvi (22,19), govi (23,79); gd1 5x20: nvi (3,19), govi (4,19). Ending a 450-600 char insert behaves the same way (corr: nvi cursor (10,9) for 450 chars).
  - Moving past a tall line: gd1 `"G"`: nvi shows the tail of the tall line with `"3"` on row 3; govi shows `"3"` on row 0. parity B `"jGk"`: nvi shows the tall line from its top, cursor (0,0); govi shows `"a"` on row 0.
  - Scrolling on a tall line: `^D` `^U` `^F` `^B` `^Y` `^E` (gd1 `"j\x04"`, `"\x06"`, `"G\x02"`, `"G\x15"`, `"G\x19"`, `"G\x05\x05"`). parity B `"j\x05\x05\x05"`: nvi scrolls by screen rows; govi jumps to `"b"`. corr `^F` on `["aa", 700 x "z", "yy"]`: nvi stays on line 1; govi jumps to the last rows of the long line.
- Reproduced: 3/3 (all five agents, every key listed)
- Earlier status: GOTERM #43 OPEN, architectural ("static wrapped rendering already MATCHES"); #44 OPEN ("scroll by logical line, no SMAP"). NVI_CORRECTNESS_REVIEW #18 "known soft-map gap". parity-gaps #18/#1 "RE-SCOPED, folded into the soft-map cluster".
- Notes: govi positions the screen by logical lines; nvi by screen rows. The static drawing of wrapped lines matches, as do `^F^F` and `^Y` (gd2) and `G`, `^F`, and `^E` x3 on fixture A (parity). [D033](#D033) is `^E`; [D217](#D217) and [D218](#D218) are related.
- Fixed (2026-12-07): govi now keeps nvi's screen map, a top line plus the wrapped row the screen starts on (HMAP lno/soff), and ports vs_sm_fill, vs_sm_scroll (vs_sm_up / vs_sm_down), vs_sm_1up/1down, vs_sm_cursor and vs_paint section 6 with its adjust step (engine/smap.go). The frontends draw from Viewport.TopSub. Every key in the entry matches. Left: an insert (O, P) above a partly shown top line shows that line from its first row; nvi keeps it cut. Tests: engine/smap_test.go TestScreenMapWrappedLines, frontend/grid TestComposeTopSub, frontend/tcell TestFrontendDrawsTopSub. Also: a scroll that cannot move (^E at the end of the file) now rings the bell, as nvi's does.
- KEEP (user, 2026-12-29), for `O` and `P` above a partly shown top line: govi shows that line from its first row. nvi keeps its first rows hidden, now below the new line, with no sign of it (`^L` does not bring them back, moving onto the line does), so the start of the line looks deleted. `^F` and `^B` from there then differ by the hidden rows. Do not ask about it again.
- Found by: gd1: GOTERM_DIVERGENCES.md #43/#44; gd2: GOTERM_DIVERGENCES.md #43 and #43/#44; corr: NVI_CORRECTNESS_REVIEW #18; parity: parity-gaps-report #18/#1

<a id="D217"></a>

### D217 -- A tab that crosses the right margin of a wrapped line [FIXED]
- Kind: behavioral
- Operation(s): display of tabs in wrapped lines
- Fixture: 8x20: `["a\tb\tc\td\te\tf\tg\th", "x"]` ; corr: lines with tabs and a `tabstop` that does not divide the width
- Keys: `"$"` ; corr: `"G:set ts=12\r"`
- nvi: the tab is cut at the margin, and the next character starts at column 0 of the next row: `"a       b       c"` / `"d       e       f"` / `"g       h"`, cursor (2,8).
- govi: the rest of the tab continues on the next row: `"a       b       c"` / `"    d       e"` / `"f       g       h"`, cursor (2,16). corr: govi pads the full tab on the next row.
- Reproduced: 3/3 (gd1); corr saw the same with `ts=12` during its D218 runs
- Earlier status: GOTERM #43 says non-wrapping and common cases MATCH.
- Notes: [D153](#D153) is a tabstop wider than the screen.
- Fixed (2026-12-08): a tab that crosses the right margin is cut there, and the next character starts at column 0 of the next row (nvi vs_columns); `$` on 8x20 gives (2,8) in both, and ts=12 matches. GoVi.app draws through the same frontend/grid code. Test: frontend/grid/tabfold_test.go TestTabCutAtMargin.
- Found by: gd1: GOTERM_DIVERGENCES.md #43; corr: NVI_CORRECTNESS_REVIEW #18 (Notes)

<a id="D218"></a>

### D218 -- Screen after :set nu / :set ts changes how many rows lines wrap into [FIXED]
- Kind: behavioral
- Operation(s): `:set number`, `:set tabstop` with wrapped lines on the screen
- Fixture: 20 lines of 38 `x`, 12x40 ; 20 lines `"\t\t\t\tlN"` ; 24x80: 50 lines of 75 `x` ; two long lines
- Keys: `"G:set nu\r"` ; `"10G:set nu\r"` ; `":set nu\rG:set nonu\r"` ; `"G:set nu\rk"` ; `"G:set nu\r\x05"` ; `":set ts=7\rG:set ts=10\r"` ; `":set ts=10\rG:set ts=7\r"` ; 24x80 `"G:set nu\r"` ; two long lines `"j$:set ts=2\r"`
- nvi: keeps the top of the screen at the same screen row, so row 0 can be a continuation row of a wrapped line (`"xxxxxx"`, then `"     16 xxxx..."`), cursor (9,8). With two long lines, `j$:set ts=2` keeps line 1 at the top.
- govi: redraws from the start of a line (row 0 is `"     16 xxxx..."`), cursor (8,8); every later row is one off. `j$:set ts=2` leaves line 2 at the top.
- Reproduced: 3/3 (11 of 14 variants; the `:set list` variants match)
- Earlier status: NVI_CORRECTNESS_REVIEW #18 "Basic redraw OK; tall-line case = known soft-map gap".
- Notes: same screen-row model gap as [D216](#D216).
- Fixed (2026-12-07): a reformat keeps the top row (vs_sm_fill OOBLNO P_TOP), and the refresh scrolls by rows, so row 0 can be a continuation row as in nvi. Test: engine/smap_test.go TestScreenMapReformat.
- Found by: corr: NVI_CORRECTNESS_REVIEW #18

<a id="D219"></a>

### D219 -- window smaller than the screen: G, NG, ^D, ^U [FIXED]
- Kind: behavioral
- Operation(s): `window` (`:set window=N`, `-w N`) with `G` `NG` `^D` `^U`
- Fixture: `"001".."060"` (gd2) ; `l1..l100` (parity) ; 24x80
- Keys: `":set window=6\r\x04"` ; `":set window=6\rG\x15"` ; `":set window=8\rG"` ; `":set window=8\r50G"` ; args `-w 8`, then `"G"`, `"50G"`, `"\x04"`
- nvi: the text area is N rows after a repaint. `window=8` `G` shows `l93..l100` on rows 0-7 with the rest blank, cursor (7,0); `50G` cursor (4,0). `window=6` `^D` shows 001-018, cursor (12,0) (parity: `^D` moves the cursor 12 lines and leaves stale rows). `G^U`: top 043, cursor (5,0).
- govi: `G` uses all 23 rows, cursor (22,0). `window=6` `^D`: top 013, cursor (0,0); parity: after `^D` only 8 rows are drawn (`l13..l20`). `G^U`: top 026, cursor (22,0).
- Reproduced: 3/3 (gd2) ; 2/2 (parity)
- Earlier status: GOTERM #51 FIXED 2026-07-01 (verified with `^F`; paging battery 0/8). parity-review #51: "window option now drives map resize".
- Notes: `^F`, `3^F`, `L`, `z.`, `z-`, `:set window?`, `window=1`, and `window=99` match. `^B` is [D152](#D152); `z^`/`z+` is [D035](#D035).
- Fixed (2026-12-07): the small-screen rules of vs_paint 6a and vs_sm_up / vs_sm_down apply. The map grows on ^D / ^U, ^F / ^B compress it, and far jumps compress it and refill it with P_FILL. -w sets the default ^D size, (window + 1) / 2, once at startup. Test: engine/smap_test.go TestWindowOptionScreens.
- Also (hunt1, 2026-12-10): with `window=5`, nvi leaves stale rows after `:10z`, `:10z.`, `:20z^`; govi repaints. Same area; cosmetic.
- Found by: gd2: GOTERM_DIVERGENCES.md #51; parity: docs/parity.md `window` row, parity-review #51

<a id="D220"></a>

### D220 -- z with a window size after the z (z3. z3- z3+ z3^) [FIXED]
- Kind: behavioral
- Operation(s): `z<size>.` `z<size>-` `z<size>+` `z<size>^`
- Fixture: `"001".."040"`, 12x40
- Keys: `"20Gz3."` ; `"20Gz3-"` ; `"20Gz3+"` ; `"20Gz3^"` ; `"20Gz5+"` ; `"z3+"`
- nvi: shrinks the screen to the given number of rows: `z3.` shows 019-021, cursor (1,0); `z3-` shows 018-020, cursor (2,0); `z3+` and `z3^` show 015-020 (6 rows), cursor (5,0).
- govi: ignores the size: after `z3.` and `z3-`, row 0 is 020, cursor (0,0); `z3+` and `z3^` show only 020-022.
- Reproduced: 3/3
- Earlier status: GOTERM #40 FIXED 2026-06-28 (the bare and line-number forms only).
- Notes: `z3<CR>` matches, and so do bare `z+`, `z^`, `20Gz+`, `20Gz^`, `30Gz^`, and `Gz+`. A count before the `z` is [D035](#D035).
- Fixed (2026-12-07): z\<size> shrinks the map (vs_crel) and the type then places the line. z3+ / z3^ fail when the cursor is off the new map, and the refresh grows the map, as in nvi. A plain z no longer resets the map size. Test: engine/smap_test.go TestZWindowSize; vimotion2_test.go TestZScreenPositionLineAndWindow updated.
- Found by: gd2: GOTERM_DIVERGENCES.md #40

<a id="D221"></a>

### D221 -- Insert mode drops ^Z and ^_ (and :s turns ^_ into NUL) [FIXED]
- Kind: behavioral
- Operation(s): `^Z` `^_` in insert, append, and replace mode; `^_` on the `:` line
- Fixture: `["x"]` ; `["xyz"]`
- Keys: `"i\x1a\x1b"` ; `"i\x1fabc\x1b"` ; `"A\x1a\x1b"` ; `"A\x1f\x1b"` ; `"R\x1a\x1b"` ; `"R\x1f\x1b"` ; `":s/x/\x1f/\r"`
- nvi: inserts the character literally: `"^Zx"`, `"^_abcx"`, `"xyz^Z"`, `"xyz^_"`, `"^Zyz"`, `"^_yz"`. The `:s` gives `"^_yz"`.
- govi: drops it: `"x"`, `"abcx"`, `"xyz"`, `"xyz"`, `"xyz"`. The `:s` gives `"^@yz"` (a NUL byte).
- Reproduced: 3/3
- Earlier status: GOTERM #31 FIXED 2026-06-28 ("default inserts the literal control rune"; verified for ^A ^B ^G ^K ^P only).
- Notes: ^A ^B ^G ^K ^P ^N ^E ^F ^L ^O ^R ^Y ^\ ^] ^^ ^T ^D and DEL match. `^X` is [D051](#D051); `^C`, `^S`, `^Q` are [D222](#D222).
- Fixed (2026-12-07): ^Z and ^_ are entered literally in insert and replace mode, and ^Z no longer suspends from insert mode. The terminal frontend passes ^_ through as Ctrl+_ instead of a NUL, which also fixes `:s/x/^_/`. Tests: engine/inskeys_test.go TestInsertCtrlZUnderscore, engine/suspend_test.go TestCtrlZInInsertIsLiteral, frontend/tcell/keys_test.go TestTranslateCtrlUnderscore.
- Found by: gd1: GOTERM_DIVERGENCES.md #31

<a id="D222"></a>

### D222 -- Insert-mode ^C ends the insert in nvi; ^S and ^Q are taken by the tty [FIXED] [KEEP (^S)]
- Kind: behavioral
- Operation(s): `^C` `^S` `^Q` in insert and replace mode
- Fixture: default text (line 1 `"alpha beta gamma"`)
- Keys: `"ifoo"`, then (separate send) `"\x03"`, then `"x"` ; the same with `R`, `o`, `3i` ; `^S` and `^Q` typed in insert mode
- nvi: `^C` leaves insert mode like `<Esc>`, so the following `x` deletes the last typed character: `"foalpha beta gamma"`. `^S` and `^Q` are taken by the tty and insert nothing.
- govi: inserts the characters: `"foo^Cxalpha beta gamma"`, cursor (0,6); `^S` and `^Q` appear as `^S` and `^Q`.
- Reproduced: 3/3 (`^C` with i, R, o, 3i); `^S`/`^Q`: gd1, count not stated
- Earlier status: GOTERM #31 (gd1 filed these under the same tty cause as D104/D204); parity-gaps #4 `<interrupt>`.
- Notes: [D038](#D038) is `^C` in normal mode, [D204](#D204) at prompts, [D104](#D104) `^Q`/`^S` on the `:` line, and [D050](#D050) `^V^Q`.
- Fixed (2026-12-07) for ^C: ^C ends insert and replace mode like `<Esc>` but without applying a count, and shows "Interrupted" (nvi E_INTERRUPT goes to k_escape); `.` of such an insert puts the text in once, even as `3.`. The terminal (a Ctrl+c key) and the GUI hosts (rune 3) reach the same code. ^V^C still inserts a literal ^C, as in nvi. Test: engine/inscount_test.go TestInsertInterrupt.
- **Decided -- keep govi's behavior (^S / ^Q):** govi inserts them. In nvi they are tty flow control (IXON); under `stty -ixon` nvi inserts them literally, as govi does, and dropping them would make them impossible to type in GoVi.app and on the iPad. Decided by: user (2026-12-07).
- Left (tty timing, not copied): `ifoo^Cx` sent in one write loses the queued `x` in nvi because the tty discards input on SIGINT.
- Re-checked (research agent r1term, 2026-12-08; catmerge, HEAD 27ed928): the KEEP premise is only half right. Under `stty -ixon`, nvi inserts ^S literally but treats ^Q as literal-next ([D366](#D366)); it never inserts a ^Q. Under ixon (the default) the ^S / ^Q behavior is confirmed: nvi never sees them (the tty takes them; with ixany any key restarts output; no wedge was seen). Also confirmed: in vi mode nvi keeps the user's IXON, ISIG and OPOST (susp, quit, dsusp, lnext, discard, status disabled), while govi's raw mode turns IXON, ISIG and OPOST off; both restore the modes on exit. The ^Q part goes back to the user (section 7).
- **Decided (user, 2026-12-08):** the ^Q half is changed by [D366](#D366): ^Q becomes literal-next as in nvi. ^S stays inserted.
- Fixed (2026-12-08, user, via [D366](#D366)): ^Q is literal-next, no longer inserted; ^S is still inserted (KEEP). Test: TestCtrlQLiteralNext.
- Found by: parity: parity-gaps-report #4 ("Insert-mode ^C"); gd1: GOTERM_DIVERGENCES.md #31

<a id="D223"></a>

### D223 -- Insert mode: Right, Del, Insert, PgUp, PgDn, Home, and End keys [KEEP (arrow keys)]
- Kind: behavioral
- Operation(s): terminal function keys in insert mode
- Fixture: `["alpha beta", "gamma delta"]` ; 60 numbered lines for PgDn
- Keys: `"i\x1b[Cx\x1b"` ; `"i\x1b[3~x\x1b"` ; `"i\x1b[2~x\x1b"` ; `"i\x1b[6~x\x1b"` ; `"A\x1b[Cx\x1b"` ; `"jI\x1b[Dx\x1b"` ; `"A\x1b[Dx\x1bj."` ; with a terminfo that defines kend=`\EOF` and khome=`\EOH`: `"i\x1bOFx\x1b"` ; `"A\x1bOHx\x1b"`
- nvi: the sequence goes through its default input map as `<Esc>` plus keys: Right at col 0 -> `"alxpha beta"`, cursor (0,2). Del, Insert, and PgDn end the insert and run `A`/`L` commands (`"Apha beta"`, `"Lne 1"`). Home/End are not keys in insert mode: `\EOF` becomes `<Esc>` `O` `F`, opening a new line `"Fx"`.
- govi: handles them as cursor keys inside the insert, or ignores them: `"axlpha beta"`; Del and Insert -> `"xalpha beta"`; Home -> start of line (`"xalpha beta"`), End -> end of line (`"alpha betax"`).
- Reproduced: 3/3 (Right, Del, Insert, PgDn, PgUp, Left at col 0, Right at end of line); Home/End 1/1 with the private terminfo
- Earlier status: NVI_CORRECTNESS_REVIEW #42 NOT PRESENT (true for command mode only).
- Notes: command mode matches for all of these keys, as do Up, Down, and Left (col > 0) in insert mode. The goterm terminfo has no kend/khome; the Home/End check used a scratch copy. [D104](#D104) is the `:` line; [D163](#D163) is `#N` maps.
- **Decided -- keep govi's behavior:** Left/Right/Up/Down in insert mode move the cursor and stay in insert (a map of `h j k l` does not change that: [D609](#D609)). This is the one decision on record as user-approved. Del, Insert, PgUp, PgDn, Home, End in insert mode were not part of it; Insert/PgUp/PgDn being inert in insert mode was an earlier agent's belief that this is nvi parity (qa/CORNERS.md Part C #10, TestSpecialKeysIgnoredInInsertMode), which this entry contradicts -- ask before changing those. Decided by: user (2026-07-04). Source: qa/VIMISMS.md "DELIBERATE deviation from nvi (user-approved) ... do NOT fix it back"; qa/CORNERS.md Part C #9; commit 0c67f79; engine/viinsert.go insertArrowHoriz/Vert; engine.TestInsertArrowKeys.
- nvi's behavior per key (inskeys fix agent, 2026-12-07; not changed, for the user's decision). nvi maps only the four arrow keys in insert mode (cl/cl_term.c m2_tklist); the others arrive as `<Esc>` plus their bytes:
  - Del `\E[3~`, Insert `\E[2~`, PgUp `\E[5~`, PgDn `\E[6~` (also `\E[1~`, `\E[4~`): the insert ends, `[` + digit is cancelled with the bell, `~` toggles the case of the character under the cursor, and the keys typed next run as commands. `wi<Del>x<Esc>` on "alpha beta" gives `"alpha eta"`; `5Gi<PgDn>x<Esc>` on "line 5" gives `"Lne 5"`.
  - Home / End as `\E[H` / `\E[F`: the insert ends, the bell, the next key runs as a command (`"alphabeta"`).
  - Home / End as `\EOH` / `\EOF`: the insert ends and `O` opens a line above holding `Hx` / `Fx`.
  - govi stays in insert mode and enters the x in every case. Choices: keep govi, or copy nvi (results depend on terminfo and are mostly a bell and stray commands).
- Found by: corr: NVI_CORRECTNESS_REVIEW #42

<a id="D224"></a>

### D224 -- ^T in Replace mode inserts the indent instead of overwriting [FIXED]
- Kind: behavioral
- Operation(s): `^T` in `R` mode
- Fixture: `["abcdef", "x"]`
- Keys: `":set sw=4\rR\x14z\x1b"` ; `":set sw=4\rlRZ\x14z\x1b"`
- nvi: the indent overwrites characters like any replaced text: `"    zf"` ; `"aZ  zf"`.
- govi: the indent is inserted and the rest shifts right: `"    zbcdef"` ; `"aZ  zdef"`.
- Reproduced: 3/3
- Earlier status: parity-review #49 FIXED (insert `^T` at the cursor; `R` mode not checked).
- Notes: `R` + `^D` matches.
- Fixed (2026-12-07): ^T in R mode overwrites with the indent, and `<BS>` restores what it overwrote (txt_dent enters the fill through txt_insch). Test: engine/inskeys_test.go TestInsertCtrlTReplaceMode.
- Found by: parity: parity-review #49

<a id="D225"></a>

### D225 -- Abbreviations in Replace mode and with wrapmargin / wraplen [FIXED]
- Kind: behavioral
- Operation(s): `:ab` expansion in `R` mode; `wm`/`wraplen` with an expanded abbreviation
- Fixture: `["abcdefgh"]` ; `["abcdefghijklmnop"]` ; empty buffer, 12x40
- Keys: `":ab xx hello\rRxx \x1b"` ; `":ab xx h\rRxx \x1b"` ; `":ab xx hello\rRq xx z\x1b"` ; `":ab xx hello\rRxx \x08\x08\x08\x1b"` ; `":ab xx hello_world_long\r:set wraplen=20\ria b c d xx z\x1b"` ; `":ab xx hello\r:set wm=30\rixx a b c d e f g h i j k l m n o p xx q\x1b"`
- nvi: in `R` mode the expansion overwrites: `"hello gh"` ; `"h cdefghijklmno"` ; `"q hello z"` ; `"heldefgh"` (BS restores). Wrapping uses the expanded width: `"a b c d"` / `"hello_world_long z"` ; `"m n o p"` / `"hello q"`.
- govi: only the typed trigger characters are replaced and the rest is inserted: `"hello defgh"` ; `"h defghijklmnop"` ; `"q hello zgh"` ; `"helabcdefgh"`. Wrapping uses the unexpanded width: `"a b c d hello_world_long"` / `"z"` ; `"m n o p hello"` / `"q"`.
- Reproduced: 3/3
- Earlier status: NVI_CORRECTNESS_REVIEW #31 (abbreviations); no status given for these cases.
- Notes: other abbreviation differences are [D166](#D166)-[D170](#D170).
- Fixed (2026-12-07): in R mode the word's overwritten characters come back and the expansion overwrites like typed text; wrapmargin and wraplen see the expanded width. Not copied (nvi bug): with an expansion shorter than the word nvi drops characters from the end of the line (`:ab xx h`, `Rxx ` on "abcdefghijklmnop" gives "h cdefghijklmno"); the nvi column above records that value. Test: engine/abbrevnvi_test.go TestAbbrevReplaceAndWrap.
- Found by: corr: NVI_CORRECTNESS_REVIEW #31

<a id="D226"></a>

### D226 -- :set list: while typing at the end of a line nvi leaves a blank cell before "$" [FIXED]
- Kind: behavioral
- Operation(s): `list` display during insert/replace at the end of a line
- Fixture: `["a"]` ; `[""]` ; a 38- and a 39-char line ; 12x40
- Keys: `":set list\rAx"` ; `":set list\rA"` ; `":set list\rox"` ; `":set list\r$Rxy"` ; `":set list\rA\t"` ; `":set list\rA\x16\x01"` ; `":set list nu\rAx"` (screen read before `<Esc>`)
- nvi: a blank cell at the cursor, then `$`: `"ax $"`, `"a $"`, `"x $"`, `"axy $"`, `"a^I $"`, `"a^A $"`. With a 39-char line, `Ax` moves the `$` to row 1; with 38 chars, `"...x $"`.
- govi: draws `$` in the cursor cell: `"ax$"`, `"a$"`, `"x$"`; on the 39-char line, `$` is at column 39 of row 0.
- Reproduced: 3/3
- Earlier status: NVI_CORRECTNESS_REVIEW #4 (list / partial cell); no status given.
- Notes: after `<Esc>` the screens match; `i` in mid-line matches.
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** Same principle as D056 (the blank cell before `$` under `list`). Decided by: earlier session. Source: NOTES.md.
- Fixed (2026-12-29, user: follow nvi; this replaces the decision above): the cursor's blank cell of [D538](#D538) comes before the `$`, with `leftright` too, and it also follows the `^` of a pending `^V` unless that covers a character (`R`, `s`). When the `$` no longer fits it goes to the next row, as in nvi. Left: after a `<BS>` nvi keeps the erased character drawn ([D056](#D056)). Test: engine/inputrow_d538_test.go.
- Found by: corr: NVI_CORRECTNESS_REVIEW #4

<a id="D227"></a>

### D227 -- J and :j drop the blanks before an indented ")"; :j! strips leading blanks [FIXED]
- Kind: behavioral
- Operation(s): `J` `:j` `:j!`
- Fixture: `["Hello", "  )World"]` ; `["Hello", "\t)World"]` ; `["Hello.", "  )World"]` ; `["Hello", "  World"]` ; `["a", "   ", "b"]` ; `["a", "\tb"]` ; `["a", " b", "  c"]`
- Keys: `"J"` ; `":1,2j\r"` ; `":1,2j!\r"` ; `":1,3j!\r"` ; `":j!\r"`
- nvi: `J` and `:j` test for `)` before stripping the next line's blanks: `"Hello )World"` ; `"Hello.  )World"`. `:j!` appends the next line verbatim: `"Hello  World"` ; `"a   b"` ; `"a<TAB>b"` ; `"a b  c"`.
- govi: `"Hello)World"` ; `"Hello.)World"`. `:j!` strips the leading blanks: `"HelloWorld"` ; `"ab"` ; `"ab"` ; `"abc"`.
- Reproduced: 3/3
- Earlier status: NVI_CORRECTNESS_FIXPLAN B DONE (two spaces after `. ? !`); the `)` detail was left as an "optional nicety". REVIEW #13/#14.
- Notes: `["Hello  ", "World"]` and `["a.", "b"]` match. [D025](#D025) (cursor) says the text matches "including `)`"; that holds only for an unindented `)`. [D085](#D085) is `:j` counts.
- Fixed (2026-12-07): joinRange follows ex/ex_join.c: the ")" test is on the next line's first character before its blanks are stripped (so an indented ")" gets a separator and loses its blanks: "Hello )World"), `:j!` appends each line unchanged, an empty line adds nothing (`["a",""]` J gives "a", not "a "), and while the joined text is still empty the next line keeps its indent (`["","  cd"]` J gives "  cd"). The last two were not in the entry; the screen harness trims trailing blanks. On the ")" rule: nvi's code, comment and vi.ref agree, and nvi2 has the same code, so it looks intended; historic 4BSD ex dropped the blanks before the test ("Hello)World"). govi matches nvi. Left: J cursor columns ([D025](#D025)); `:j!` on the last line in ex mode says "Invalid address" where nvi says "No following lines to join" ([D199](#D199)). Tests: engine/joincaseput_test.go TestJoinNviRules; join_equiv_test.go's pairwise reference updated. (`:j!` done since: matches nvi, 2026-12-29.)
- Found by: corr: NVI_CORRECTNESS_REVIEW #13/#14

<a id="D228"></a>

### D228 -- ^A as an operator motion (d^A, y^A, c^A) [FIXED]
- Kind: behavioral
- Operation(s): `d^A` `y^A` `c^A`
- Fixture: `["foo bar", "xx foo baz"]`
- Keys: `"d\x01"` ; `"y\x01P"` ; `"c\x01Z\x1b"`
- nvi: the word search is the motion: `d^A` deletes from the cursor to the next `foo` -> `["foo baz"]`, cursor (0,0). `y^A` + `P` puts the text up to the match. `c^A` -> `"Zfoo baz"`.
- govi: the operator is cancelled and `^A` runs as a plain search: buffer unchanged, cursor (1,3).
- Reproduced: 3/3
- Earlier status: NVI_CORRECTNESS_REVIEW #8-#11 (^A); no status given for the operator form.
- Notes: [D189](#D189) says plain-word `^A` "after d" matches; it does not.
- Fixed (2026-12-07): ^A after an operator is its motion: an exclusive search for the word at the cursor (blanks under the cursor skipped first). Test: engine/viops_test.go TestOpCtrlAMotion.
- Found by: corr: NVI_CORRECTNESS_REVIEW #8-#11

<a id="D229"></a>

### D229 -- [[:graph:]] matches a blank [FIXED]
- Kind: behavioral
- Operation(s): bracket class `[:graph:]` in `/` and `:s`
- Fixture: `["a b"]` ; `["a\tb"]` ; `["ab12-_ X\t,"]`
- Keys: `":s/[[:graph:]]/#/g\r"` ; `":s/[^[:graph:]]/#/g\r"` ; `":set extended\r:s/[[:graph:]]/#/g\r"`
- nvi: `"# #"` (space is not graph) ; negated: `"a#b"` ; third line `"###### #        #"`.
- govi: `"###"` (space replaced) ; negated: `"a b"` with "No match on lines 1,1" ; third line `"########        #"`.
- Reproduced: 3/3
- Earlier status: **Regression** (or never true): NVI_CORRECTNESS_REVIEW #7 NOT PRESENT ("each POSIX class maps to its own predicate").
- Notes: the other 11 classes match, and a tab is correctly not graph, so `graph` probably behaves as `print`.
- **Not protected:** a comment in `internal/conformance/regex_diff_test.go:40` calls govi's `[[:class:]]` handling a deliberate divergence from a broken nvi. That is stale against the current oracle (11 of 12 classes match); `[[:graph:]]` matching a blank is a govi defect.
- Fixed (2026-12-07): `[:graph:]` is C isgraph (no blank) and `[:punct:]` is C ispunct (the ASCII symbols `$ + < = > ^ | ~` and the backquote were missing too). All 12 classes now match nvi on every printable ASCII character. Test: engine/regex/regex_test.go TestPosixClassGraphPunct. The stale comment cited above no longer exists.
- Found by: corr: NVI_CORRECTNESS_REVIEW #7

<a id="D230"></a>

### D230 -- :g/re/:cmd -- a leading colon in the :g / :v command is not stripped [FIXED]
- Kind: behavioral
- Operation(s): `:g` `:v` with a `:`-prefixed command
- Fixture: `["alpha", "beta", "gamma", "delta", "epsilon"]`
- Keys: `":g/a/:s/a/X/\r"` ; `":g/a/:d\r"` ; `":v/a/:d\r"` ; `":g/a/ :s/a/X/\r"` ; batch `g/a/:s/a/X/`
- nvi: runs the command: `"Xlpha"`, `"betX"`, `"gXmma"`, `"deltX"`; `:g/a/:d` leaves only `"epsilon"`, cursor (0,0); `:v/a/:d` deletes `"epsilon"`.
- govi: does nothing, with no message; `:v/a/:d` leaves `"epsilon"`. Batch gives the same result.
- Reproduced: 3/3
- Earlier status: **Regression**: GOTERM #39 FIXED 2026-06-28 (the fix text names "inline idioms like `:g/re/:p`").
- Notes: top-level `:::2d`, `: 2d`, `:1d|:1d`, and `:source` of `:cmd` lines match.
- Fixed (2026-12-07): already fixed by the D248 rework (the body runs as written, and parseEx skips leading colons); all five repro keys match in vi and batch. Tests: TestExGlobalBodyLeadingColon (engine/global_body_test.go); conformance global-colon-subst, global-colon-delete, vglobal-colon-delete.
- Found by: gd2: GOTERM_DIVERGENCES.md #39

<a id="D231"></a>

### D231 -- ": :2d": a blank between colons is accepted [FIXED]
- Kind: behavioral
- Operation(s): ex command parsing
- Fixture: 5 lines
- Keys: `": :2d\r"` ; `":: :2d\r"`
- nvi: "Unknown command name."; line 2 is not deleted.
- govi: deletes line 2.
- Reproduced: 3/3
- Earlier status: GOTERM #39 FIXED 2026-06-28 (govi "strips a run of leading : and surrounding blanks"; nvi strips colons, then blanks, once).
- Notes: `:: 2d` and `: 2d` match.
- Fixed (2026-12-07): leading colons are stripped before blanks, and blanks and colons after the range, as in nvi's ex_cmd; the vi prompt's `:` counts, so `: :2d` is "Unknown command name". A | right after an address prints the line. Tests: engine/undoaddr_test.go TestExCommandNameParse; conformance addr-pipe-default.
- Found by: gd2: GOTERM_DIVERGENCES.md #39

<a id="D232"></a>

### D232 -- :g running an :s with an unclosed replacement drops its trailing blanks [FIXED]
- Kind: behavioral
- Operation(s): `:g` / `:v` + `:s/pat/repl` with no closing delimiter
- Fixture: `["abc", "bcd"]`, `:set list` to show blanks
- Keys: `":g/b/s/b/  \r"` ; `":v/z/s/b/  \r"` ; `":g/b/s/b/\t\r"` ; batch `g/b/s/b/  `
- nvi: keeps the blanks or tab: `"a  c$"`, `"  cd$"` ; `"a^Ic$"`.
- govi: trims them: `"ac$"`, `"cd$"`.
- Reproduced: 3/3
- Earlier status: GOTERM #60 FIXED 2026-07-13 (the fix covers the `:` line and the ex argument parser, not the `:g` command string).
- Notes: direct `:s/b/\t`, `:s/b/ `, `:%s/b/_ `, and `:s#b#  ` match.
- Fixed (2026-12-07) with [D096](#D096): the :g argument keeps its trailing blanks. Tests: TestExGlobalSubstSplit; conformance global-subst-trailing-blanks.
- Found by: gd2: GOTERM_DIVERGENCES.md #60

<a id="D233"></a>

### D233 -- :s///gc: cursor after confirming the last match; "Interrupted" on q [FIXED] [KEEP (cursor after y)]
- Kind: behavioral
- Operation(s): `:s` with the `c` flag
- Fixture: `["four score", "foo boo", "moo"]`
- Keys (steps, one key per send): `":s/o/0/gc\r"`, `"y"`, `"y"` ; also `"n"`, `"y"` ; `q` at a prompt
- nvi: line `"f0ur sc0re"`, cursor (0,5). `q` prints "Interrupted".
- govi: same line, cursor (0,7). `q` prints nothing.
- Reproduced: 3/3
- Earlier status: GOTERM "Inconclusive" (confirm needed a send per prompt); now tested per prompt.
- Notes: `y,n`, `n,n`, a single match, and `:%s///gc` sequences match.
- Fixed (2026-12-07), the message: q, a ^C key or an interrupt at the confirm prompt quits with "Interrupted" (ex_subst.c lquit sets G_INTERRUPTED); before, ^C at the prompt acted as n. Test: engine/substquit_test.go TestSubstConfirmQuitInterrupted. Not fixed, proposed nvi bug (the user decides): after a `y`, nvi sets sp->cno = match[0].rm_so without adding the search offset, so on "four score" `y`,`y` (or `n`,`y`) leaves the cursor in column 5, on the "s", which is not a changed position; govi stays on the last change (column 7). Recommendation: keep govi and move this sub-case to the nvi-bug group.
- **Decided (user, 2026-12-07): keep govi for the cursor after `y`** -- nvi's column (match[0].rm_so without the search offset) is an nvi bug; govi stays on the last change.
- Re-checked (research agent r4excfg, 2026-12-08; not re-run at HEAD): the same nvi cursor column (`match[0].rm_so` without the offset) shows after the LAST of several `y`s over several lines (`:%s/o/0/gc` and 8 `y`s: nvi (2,0), govi (2,2); `:s/foo/X/gc` y,y,y: nvi (0,1), govi (0,2)). Consistent with the KEEP; `u` after all of these matches. `q` and ^C print "Interrupted" alike in vi. The ex-mode forms are [D383](#D383).
- Found by: gd2: GOTERM_DIVERGENCES.md Inconclusive (`:s///c`)

<a id="D234"></a>

### D234 -- :w / :wq / :x / :q with an out-of-range address: the file is emptied, or the editor quits [FIXED]
- Kind: behavioral
- Operation(s): `:w` `:w!` `:wq` `:x` `:q` with an address past the end of the file or 0
- Fixture: `["a", "b"]`
- Keys: `":9w\r"` ; `":5,9w\r"` ; `":9wq\r"` ; `":9w!\r"` ; `":0w\r"` ; `":3x\r"` ; `":3wq\r"` ; `":3q\r"` ; `":9w {D}/o\r"`
- nvi: "Illegal address: only 2 lines in the file" or "The write command doesn't permit an address of 0"; the file is unchanged and the editor stays.
- govi: `:9w`, `:5,9w`, `:9w!`, and `:9wq` write 0 lines ("t: 0 lines, 0 characters") and **truncate the file to empty**. `:0w` writes a single empty line (`"\n"`). `:3x`, `:3wq`, and `:3q` quit. `:9w {D}/o` creates an empty file.
- Reproduced: 3/3
- Earlier status: not in the old documents (found while checking GOTERM #37 `:@`: a register holding `3x`, run as `:3x`, exits govi).
- Notes: `:1,9w` writes the whole file (content matches). [D111](#D111) is the same acceptance of bad addresses when writing another file; [D109](#D109) is a valid partial range to the file's own name.
- Fixed (2026-12-07): same address check as [D111](#D111) for `w`, `wn`, `wq`, `x`; `:Nq` gives "Usage: q[uit][!]" (nvi ex.c:926). 14 probe cases match. Test: engine/writequit_test.go.
- Found by: gd1: GOTERM_DIVERGENCES.md #37 (side finding)

<a id="D235"></a>

### D235 -- Under secure, the vi ! command is refused only after its line is typed [FIXED]
- Kind: behavioral
- Operation(s): vi `!` (`!!`, `!motion`) with `secure`
- Fixture: gd1 `["alpha beta gamma", "the quick brown fox", "  indented line here", "punct: foo, bar; baz.", "", "last line of file"]` ; gd2 `["c", "b", "a"]`
- Keys: `":set secure\r!!tr a-z A-Z\r"` ; `":set secure\r!jtr a-z A-Z\r"` ; `":set secure\r!!"` ; `":set secure\r!Gsort\r"`
- nvi: `!` fails at once with no prompt, and the rest of the keys run as vi commands (gd1: `"al-z A-Z"` / `"pha beta gamma"`, cursor (1,0); gd2: `!!tr a-z A-Z` -> `"c-z A-Z"`; `!Gsort` types over the line via `s`). `!!` alone: cursor (0,0) with the message.
- govi: shows the `!` prompt, takes the whole line, and on `<CR>` prints "The ! command is not supported when the secure edit option is set"; the buffer and cursor (0,0) are unchanged. `!!` alone leaves the `!` prompt open, cursor (23,1).
- Reproduced: 3/3
- Earlier status: GOTERM #41 FIXED 2026-06-28 (secure blocks the `!` filter path; that still holds in both editors).
- Notes: visible only when the keys arrive in one burst. The message texts are [D184](#D184); turning secure off is [D145](#D145). `:%!sort`, `:!cmd`, `:r !`, `:w !`, `:sh` match apart from messages.
- Fixed (2026-12-07): under secure, vi `!` (and `.` of it) is refused as soon as it is typed, and the following keys run as commands. Test: TestSecureBangRefusedAtOnce.
- Found by: gd1: GOTERM_DIVERGENCES.md #41; gd2: GOTERM_DIVERGENCES.md #41

<a id="D236"></a>

### D236 -- ^C during a filter: nvi leaves the range deleted, govi keeps it [KEEP]
- Kind: behavioral
- Operation(s): `^C` while `:%!`, `!!`, or `!G` runs
- Fixture: 5 lines (pnew: `"one two three"`, `"  four five"`, `""`, `"six seven eight nine ten"`, `"last"`) ; parity default 5 lines
- Keys: `":%!sleep 5\r"`, wait 0.8 s, `"\x03"` ; `"!Gsleep 5\r"` ; `":%!sleep 3; cat\r"` ; `":%!sleep 4; cat\r"` then (separate send) `"\x03"` ; `"!!sleep 4; cat\r"` ; `"!G sleep 4; cat\r"`
- nvi: "Interrupted" in a continue overlay ("Press any key to continue:"); the filtered lines are gone (an empty buffer for `:%!`; line 1 missing for `!!`). pnew: `u` after the prompt restores all 5 lines; parity: `u` does not bring them back the same way.
- govi: "Interrupted" on the status row, no prompt; the buffer is unchanged.
- Reproduced: 3/3 (pnew, plus 3 more runs of the `!G` and `cat` forms) ; 3/3 (parity, three forms)
- Earlier status: parity-new ^C row / Corrections 3: "^C aborts `:%!` and kills the child" (true for the child). parity-gaps-report #4: nvi "stops between lines".
- Notes: arguably govi's result is the safer one. `^C` during `:!sleep`, `:r !sleep`, and `:w !sleep` matches.
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** ^C aborts a blocking command at once in govi ("this is how govi improves on nvi"); whether that extends to restoring the filtered range was not stated. Decided by: earlier session. Source: engine/interrupt.go:93.
- **Decided (user, 2026-12-09):** keep govi.
- Found by: pnew: parity-new.md Corrections 3 (^C row); parity: parity-gaps-report #4

<a id="D237"></a>

### D237 -- autowrite is not honored by tag pop (^T, :tagpop) [FIXED]
- Kind: behavioral
- Operation(s): `^T` `:tagpop` with `autowrite`
- Fixture: `f.txt` (5 lines), `g.txt` = `g1 g2 g3`; sorted tags `bar f.txt /^last/`, `foo g.txt /^g2/`, `foo g.txt /^g3/` (absolute paths); `EXINIT='set nolock tags=<dir>/tags aw'`; start on f.txt
- Keys: `":tag foo\rx\x14"` ; `":tag foo\rx:tagpop\r"`
- nvi: writes the modified g.txt (on disk `"g1\n2\ng3\n"`; "g.txt: 3 lines, 8 characters." in the overlay) and pops back to f.txt.
- govi: "No write since last change"; stays in g.txt; g.txt on disk unchanged.
- Reproduced: 3/3 (both keys)
- Earlier status: **Regression**: GOTERM #53 / parity-review #53 FIXED 2026-07-01 ("applied at all seven guard sites"); docs/parity.md says autowrite is honored by "tag jumps/pop/push".
- Notes: `:n`, `:prev`, `:rew`, `^^`, `:tag` (push), `:tagtop`, `:wn`, `:E`, `:suspend`, `:!`, and `:sh` autowrite in both. Without `aw` both refuse (message text [D194](#D194)). `!` overrides are [D124](#D124).
- Fixed (2026-12-07): ^T, `:tagpop` and `:tagtop` leave the file through the autowrite check, so with autowrite they write and pop. Test: engine/tagstack_test.go TestTagPopAutowrite.
- Correction (research agent r1term, 2026-12-08; catmerge, HEAD 27ed928): the Notes line "...`:!`, and `:sh` autowrite in both" is wrong for `:sh`: neither editor autowrites on `:sh` (the file on disk is unchanged while the shell runs; nvi ex_shell.c never calls file_aw; 2/2). `:!`, `:stop`, `:suspend` and ^Z do autowrite in both, apart from the readonly case ([D362](#D362)). No behavior change.
- Found by: parity: docs/parity.md `autowrite` row, parity-gaps-report #14, parity-review #53

<a id="D238"></a>

### D238 -- `` ` `` to a mark whose column no longer exists [FIXED]
- Kind: behavioral
- Operation(s): `` ` `` motion and operator target
- Fixture: `["alpha beta gamma", ...]` ; `["  hello world", "b"]`
- Keys: ``"$ma0xxx`ax"`` ; ``"$ma:s/.*/ab/\r`ax"`` ; ``"$ma0xxxxxxxx`ax"`` (second fixture) ; ``"$ma0xxxxxxxxd`a"`` (second fixture) ; ``"jwmai\r\x1bgg`ax"``
- nvi: the mark acts as `'` (first nonblank of the mark's line), and as an operator target it is linewise: `"a beta gamma"` cursor (0,0) ; `"b"` ; `"orld"` cursor (0,0) ; ``d`a`` deletes line 1 -> `["b"]` ; cursor (1,0) `"he"`.
- govi: clamps the column to the last character, characterwise: `"ha beta gamm"` cursor (0,11) ; `"a"` ; `"worl"` cursor (0,3) ; leaves `["", "b"]` ; cursor (1,2) `"the"`.
- Reproduced: 3/3 (each of the 5 variants)
- Earlier status: parity-gaps-report #16 "intra-line column fixup (partial)".
- Notes: nvi vi/v_mark.c: "Historically, BQMARKS for character positions that no longer existed acted as FQMARKS". Edits before a mark on the same line match (neither editor fixes the column up). [D068](#D068), [D069](#D069), [D031](#D031) are other mark cases.
- Fixed (2026-12-07): a `` ` `` mark whose column is past its line's end acts as ' (first nonblank; linewise for an operator), as in nvi's v_mark.c. Test: engine/viops_test.go TestBackquoteMarkPastLineEnd.
- Found by: parity: parity-gaps-report #16

<a id="D239"></a>

### D239 -- . in a new :E screen repeats the last change [FIXED]
- Kind: behavioral
- Operation(s): `.` after `:E`
- Fixture: two files, each `"AAA BBB CCC"`
- Keys: `"dw:E <dir>/b\r."`
- nvi: "No command to repeat" in the new screen; the line stays `"AAA BBB CCC"`.
- govi: repeats `dw` (`"BBB CCC"`).
- Reproduced: 3/3
- Earlier status: GOTERM #55 FIXED 2026-07-06 (dot survives a file switch); it says nvi's new-screen path also carries the replay buffer.
- Notes: `dw:n!\r.`, `dw:w\r:e b\r.`, `:rew!`, tag moves, `^W` back, and `^^` match.
- Fixed (2026-12-07): the dot command belongs to the screen (nvi VIP(sp)->sdot, not copied by v_screen_copy), so `.` in a new :E / :N / :vs screen says "No command to repeat"; editing another file in the same screen keeps it. Test: engine/undoaddr_test.go TestDotPerScreen.
- Found by: gd2: GOTERM_DIVERGENCES.md #55

<a id="D240"></a>

### D240 -- The comment option is not implemented [FIXED]
- Kind: behavioral
- Operation(s): `comment`
- Fixture: `["#c", "#d", "x1", "x2"]` ; `["/*", " * c", " */", "code"]` ; `["//c", "//d", "x1"]` ; `EXINIT='set nolock comment'`
- Keys: none (open the file) ; also `:set comment`, then `:e!` or `:n` to a second file
- nvi: starts on the first line after a leading `#` or `//` comment (cursor (2,0)), but on the line that ends a leading `/* */` comment, not the one after it (cursor (2,1), on the ` */` line).
- govi: starts on line 1.
- Reproduced: 3/3 (three fixtures)
- Earlier status: docs/parity.md lists `comment` as inert.
- Notes: nvi common/exf.c file_comment(). The options sweep listed `comment` as matching (see the Coverage summary).
- **Decided -- keep govi's behavior unless the user decides otherwise (weak or disputed decision):** `comment` was listed out of scope from 2026-06-24 to 2026-07-01, then dropped from that list by commit d4ff489 with no stated reversal. Ask before implementing. Decided by: unclear. Source: commit d4ff489; historical/parity-new.md.
- Fixed (2026-12-28, user: just like nvi): engine/engine.go homeCursor and afterComment. Empty lines may come before the comment, but not blanks; a file that is nothing but the comment, or whose `/*` has no end, starts on line 1. Not in ex mode, and a file edited before returns to where it was left. The line is put where nvi puts it on the screen: in the middle for the first file, at the top after `:e`, `:n` and `:E`. Compared with nvi in tmux, 36 cases (cursor and screen). nvi's test for a `//` line looks past the end of a line of one `/`; govi takes such a line as not part of the comment. Tests: engine/comment_test.go.
- Found by: parity: docs/parity.md `comment` row

<a id="D241"></a>

### D241 -- The path option is not implemented [FIXED] [KEEP (one-letter directories)]
- Kind: behavioral
- Operation(s): `path` with `:e` `:n` (`:r` does not differ)
- Fixture: f.txt, `d/g.txt` containing `"gg"`
- Keys: `":set path=<dir>/d\r:e g.txt\r"` ; `":set path=<dir>/d\r:n g.txt\r"` ; `":set path=<dir>/d\r:r g.txt\r"`
- nvi: `:e` and `:n` find and edit `<dir>/d/g.txt` ("\<dir>/d/g.txt: unmodified: line 1"). nvi searches the path only for relative names, after the current directory. `:r` does not search it: "Error: g.txt: No such file or directory".
- govi: `:e` and `:n` open a new file `g.txt`; `:r` fails with the same message as nvi.
- Reproduced: 3/3; re-checked in vi and in `ex -s`, 2026-12-27
- Corrected (2026-12-27): this entry said that nvi searches the path on `:r`, and that govi's `:n g.txt` says "No more files to edit". Only common/exf.c file_init calls file_spath, the path search; ex/ex_read.c opens the name as given.
- Earlier status: docs/parity.md lists `path` as inert.
- Fixed (2026-12-27, user: "we can do path as well"): every file about to be edited is looked for as nvi's file_spath does: file arguments, `:e :n :prev :rew :vi :vs`, the new-screen forms, `^^` and tag files. The first directory that has it gives the file its name (`<dir>/d/g.txt`); a name that starts with `/`, `./` or `../` is not searched for, and `:args` keeps the names as given. `:r` and `:w` do not search. Tests: engine/pathopt_test.go; 45 commands compared with nvi in tmux.
- KEEP: nvi passes over a directory with a one-letter name (file_spath tests `t < p - 1`, off by one); govi looks there too. As in nvi, `~` in `path` is not expanded.
- Found by: parity: docs/parity.md `path` row

<a id="D242"></a>

### D242 -- The directory option is not implemented [FIXED]
- Kind: behavioral
- Operation(s): `directory`
- Fixture: default ; `EXINIT='set nolock directory=<dir>/nope'` (missing) and `directory=<dir>/tmpd` (exists)
- Keys: empty buffer, `"ihello\x1b:w <dir>/o.txt\r"` ; `":set directory=<dir>/nope\r:e <dir>/g.txt\r"`
- nvi: the temp file of an empty buffer (`vi.XXXX`) is created in `directory`; with a missing directory, "Unable to create temporary file: No such file or directory", and `:e` fails.
- govi: ignores the option (temp files stay under $TMPDIR); `:e` works.
- Reproduced: 2/2 (each case)
- Earlier status: docs/parity.md lists `directory` as inert.
- Fixed (2026-12-07): the temp file for a session with no file is made in `directory`, and editing a file that does not exist fails as in nvi when no temp file can be made there ("Error: Unable to create temporary file: ...", "No directory edit option specified"); the default is `$TMPDIR` as it is. Left: GoVi.app's launcher still makes its temp in `$TMPDIR`. Test: engine/setopts_test.go TestDirectoryOption.
- Found by: parity: docs/parity.md `directory` row

<a id="D243"></a>

### D243 -- :w rewrites invalid UTF-8 bytes as U+FFFD [FIXED] [KEEP]
- Kind: behavioral
- Operation(s): reading and writing a file that is not valid UTF-8
- Fixture: `"caf\xe9"`, `"x"` ; `"a\x80b\xffc"`, `"line2"`
- Keys: `"jx:w\r"` ; `":w <dir>/o.txt\r"` (no edit)
- nvi: keeps the bytes: disk `"caf\xe9\n\n"`; `:w` to a new file gives `"caf\xe9\nx\n"`.
- govi: writes each invalid byte as EF BF BD: `"caf\xef\xbf\xbd\n\n"`. **A plain `:w o.txt` of an unmodified Latin-1 file already corrupts it.**
- Reproduced: 3/3
- Earlier status: parity-gaps-report #19 (file encodings).
- Notes: `:set fileencoding=iso-8859-1` + `:e!` does not change the result. Only the on-disk round trip is compared; the oracle build shows non-ASCII as `\xNN`, so the display is not comparable (see Excluded).
- **Decided (user, 2026-12-07):** govi must change only the bytes the user actually edits. A file with invalid sequences that have the high bit set, such as `\x41\x82\x43` (a lone continuation byte) or `\xc7\x42` (a lead byte without its continuation), keeps those bytes through editing. Re-encoding files (`fileencoding`) stays out of scope (qa/CORNERS.md B-8). Checked 2026-12-07: 34 of 35 edit probes on those two examples match nvi byte for byte; the one difference is the cursor landing on another character after `j`, because govi draws a raw byte 4 columns wide. Test: TestRawBytesUserExamples.
- Fixed (2026-12-07): lossless round trip: on read, each byte that is not valid UTF-8 maps to one reserved code point U+10FF80-U+10FFFF, and on write maps back to the same byte (new engine/buffer/rawbyte.go), applied to file read/write, `:r`, filters, `:w !cmd`, `:r !cmd` and recovery files. No re-encoding was added (CORNERS B-8 untouched). Such bytes display as `\xNN` (4 columns), as nvi names non-printable bytes; the oracle build shows them raw, so display is still not comparable. All 14 on-disk probe cases match. Caveats: copying such a byte to the host clipboard (GoVi.app) gives the reserved character, not the byte; typing a code point in that range directly writes a single byte. Tests: engine/buffer/rawbyte_test.go, engine/rawbyte_test.go.
- Fixed (2026-12-08): with `nounicode` set, `^X` 80-ff enters the raw-byte code point, so text input can produce any single byte, which `:w` writes back unchanged, as in nvi ([D051](#D051)). Two such bytes that together form valid UTF-8 (`^Xc3^Xa9`) show as `\xc3\xa9` until the file is read again, when they show as the character. Test: engine/inskeys_test.go TestInsertHexByte.
- Found by: parity: parity-gaps-report #19

<a id="D244"></a>

### D244 -- :preserve recovery files: names, and no mail file [KEEP]
- Kind: behavioral
- Operation(s): `:preserve`, then leaving the editor
- Fixture: f.txt, `recdir` set to an empty directory
- Keys: `"x:preserve\r:q!\r"` (also `:x`, `ZZ`, no quit, `:e!` then `:q`)
- nvi: leaves two entries: `recover.XXXXXX` and a mail file `vi.XXXXXX`.
- govi: leaves one entry, `recover.f.txt.NNNNNNNNN`.
- Reproduced: 5/5 (parity) ; gd2 the same
- Earlier status: docs/parity.md notes "no companion recover-mail file"; GOTERM #52 FIXED 2026-07-01 (snapshot survives a clean exit; still holds in both).
- Notes: recovered content is [D132](#D132); the `:pre` messages are [D135](#D135).
- **Decided -- keep govi's behavior:** govi's own recovery-file format and names, and no recover-mail companion file. Decided by: earlier session. Source: README.md; docs/parity.md; historical/GOTERM_DIVERGENCES.md #52.
- Found by: parity: docs/parity.md `preserve` row; gd2: GOTERM_DIVERGENCES.md #52

<a id="D245"></a>

### D245 -- Q (ex mode) from a split screen, then vi [FIXED]
- Kind: behavioral
- Operation(s): `Q` + `vi` with two screens
- Fixture: `["one", "two", "three", "four"]`, 24x80, steps sent separately
- Keys: `":vs\r"`, `"Q"`, `"vi\r"`, `"x"` ; also `:vi` and `:E` in place of `:vs`
- nvi: after `Q` + `vi` only one full-width screen is shown; `x` edits it (`"ne"`).
- govi: both split screens remain, cursor (0,41). With `:E`, govi ends in the lower screen (12,0); nvi at (0,0).
- Reproduced: 3/3
- Earlier status: NVI_CORRECTNESS_REVIEW #24-#27 N/A ("single-screen").
- Notes: uncertain; may be an oracle quirk. `Q` + `vi` and `Q` + `q` without a split match. Ex-mode layout is [D176](#D176).
- Fixed (2026-12-07): not an oracle quirk. Leaving vi for ex sends the other screens to the background, as in nvi v_dtoh ('N screens backgrounded; use :display to list them'). :vi returns to the one screen at full size. An ex-mode :q that brings a background screen back keeps its status line. Test: TestQBackgroundsOtherScreens.
- Found by: corr: NVI_CORRECTNESS_REVIEW #24/#25

<a id="D246"></a>

### D246 -- Split screens: a long file name is not shortened on the left screen's status row [FIXED]
- Kind: cosmetic
- Operation(s): status rows of `:vsplit` / `:E` screens
- Fixture: two files whose paths are longer than half the screen
- Keys: `":vsplit\r"` ; `":vsplit {D}/t2\r"` ; `":vsplit\r\x17j"`
- nvi: shortens both labels: left `".../gd1_9966_69/n/t: unmodified: line 1"`, right `".../n/t: unmodified: line 1"`.
- govi: the left label keeps the full path (`"/tmp/gd1_9966_69/n/t: unmodified: line 1"`); only the right one is shortened.
- Reproduced: 3/3
- Earlier status: GOTERM #47 FIXED 2026-06-30 (split screens).
- Notes: gd2 and corr saw the same with `:E` and `:vs`. [D193](#D193) is the file-entry message text.
- Fixed (2026-12-08): split status messages are cut to each screen's width counting the trailing newline, as nvi's msgq_status does; `:vsplit` at 80 and 20 columns, `:E`, `:vsplit #`, `:vsplit t2` and ^W match. Test: engine/splitstatus_test.go TestTruncateSplitStatus.
- Found by: gd1: GOTERM_DIVERGENCES.md #47; gd2: GOTERM_DIVERGENCES.md #47; corr: NVI_CORRECTNESS_REVIEW #26/#27

<a id="D247"></a>

### D247 -- Starting as ex: the -l and -F messages [OUT OF SCOPE (-l lisp)] [NOT REPRODUCED] [CLOSED (see D398)]
- Kind: cosmetic
- Operation(s): `ex -l`, `ex -F`
- Fixture: f.txt
- Keys: args `-l f` and `-F f` when started as `ex`
- nvi: `-l`: "The lisp option is not implemented" at startup. `-F`: nothing visible.
- govi: `-l`: nothing. `-F`: "ex: -F option no longer supported." on the top row.
- Reproduced: 3/3
- Earlier status: none given (found while checking the docs/parity.md startup flags).
- Notes: `vi -F` and `vi -l` match. `:set lisp` is [D139](#D139); ex-mode layout ([D176](#D176)) may hide nvi's `-F` text.
- **Decided -- out of scope -- do not implement without asking:** lisp mode is out of scope; the message text may still be matched. Decided by: unclear. Source: commit b571974.
- Checked (2026-12-08): not a message difference: nvi prints the same `-F option no longer supported` text, hidden by its ex-mode screen clear ([D176](#D176), now fixed).
- Re-checked (research agent r4excfg, 2026-12-08; catmerge, HEAD 27ed928): "`vi -l` matches" stands for the plain `vi -l f.txt` run (silent in both), but with another startup message nvi lists "The lisp option is not implemented" first (`-l -c 'set nolisp'`, `-e -l`). Only the message question is left: [D398](#D398).
- Closed (main session, 2026-12-09): nothing left here: `-F` is the same message in both (hidden in nvi by the ex screen clear, [D176](#D176), fixed), and the `-l` lisp message is [D398](#D398), fixed.
- Found by: parity: docs/parity.md (startup flags)

### Existing entries amended by this re-check

- Additions (new sub-cases): [D033](#D033), [D082](#D082), [D086](#D086), [D116](#D116), [D125](#D125), [D134](#D134), [D135](#D135), [D139](#D139), [D189](#D189), [D192](#D192), [D196](#D196), [D201](#D201), [D203](#D203), [D206](#D206), [D211](#D211).
- Corrections: [D149](#D149), [D053](#D053), [D204](#D204), [D025](#D025), [D071](#D071), [D083](#D083), [D189](#D189), plus the Method paragraph and four lines of the Coverage summary.

<a id="phase2-stale"></a>

### Stale claims in the older documents

These documents were moved to `historical/` (govi) and `goterm/historical/` after this
re-check, except `docs/parity.md`, which stays as the user-facing parity matrix linked
from the README; the corrections the `docs/parity.md` bullets below
call for have since been made.

- GOTERM_DIVERGENCES.md Known/accepted `"0` / `"-` registers: they now match nvi (`yyjdd"0p`, `dwj"-p`, `"0P`, `"-P`); govi is no longer a superset (gd2).
- GOTERM_DIVERGENCES.md #34 NOT-A-BUG ("govi's `#` increment already matches nvi"): wrong; see [D026](#D026) (gd1).
- GOTERM_DIVERGENCES.md #41 says govi honors NOUNSET for `secure`; govi accepts `:set nosecure` ([D145](#D145)) (gd2).
- GOTERM_DIVERGENCES.md #55 says nvi's new-screen path carries the dot buffer; after `:E`, nvi says "No command to repeat" ([D239](#D239)) (gd2).
- GOTERM_DIVERGENCES.md #39 FIXED names `:g/re/:p`, and #53 FIXED says all seven guard sites: both regressed ([D230](#D230), [D237](#D237)).
- GOTERM_DIVERGENCES.md FIXED items that are only partly fixed: #17 ([D215](#D215)), #31 ([D221](#D221)), #35 ([D212](#D212), [D213](#D213)), #40 ([D220](#D220)), #41 ([D235](#D235)), #48 "verified byte-for-byte" ([D135](#D135), [D125](#D125) additions), #51 ([D219](#D219)), #60 ([D232](#D232)).
- GOTERM_DIVERGENCES.md #25: the nvi `:>`/`:<` cursor rule is "a cursor inside the range does not move" (ex_shift.c), not "first affected line" (gd1; [D086](#D086)).
- NVI_CORRECTNESS_FIXPLAN item E is marked DONE (commit d66c1bd), but `^A` on a non-word keyword never worked against the binary ([D189](#D189) addition) (corr).
- NVI_CORRECTNESS_REVIEW #7 NOT PRESENT: `[[:graph:]]` matches a blank ([D229](#D229)). #12 NOT PRESENT: true for vi `"A` only; ex `:ya A` diverges ([D082](#D082)). #42 NOT PRESENT: true for command mode only ([D223](#D223)) (corr).
- NVI_CORRECTNESS_REVIEW #17 (cscope), #35 (cedit), and #24-#27 (splits) are marked N/A as not implemented or single-screen; govi has all three (corr).
- NVI_CORRECTNESS_REVIEW #37 N/A ("no ex/view aliasing"): govi does behave as ex when started through an `ex` link (corr).
- parity-new.md says govi omits `fileencoding` and `inputencoding`; govi has both (`fileencoding="UTF-8"`) (pnew).
- parity-new.md `^E`/`^Y` row (GOTERM #44): its wrapped-line cases now match; what remains is [D033](#D033) (pnew).
- docs/parity.md marks `backup` and `extended` inert; both work and match nvi (`backup=` plain and `N`-versioned, `/a+b`, `/foo|bar`) (parity).
- docs/parity.md `autowrite` row and parity-review #53 say tag pop autowrites; it does not ([D237](#D237)) (parity).
- docs/parity-review.md #51 ("window option now drives map resize"): `G`, `NG`, `^D`, `^U` still differ ([D219](#D219)) (parity, gd2).
- parity-gaps-report.md #4 says nvi "stops between lines" on `^C` during a filter; nvi leaves the filtered range deleted ([D236](#D236)) (parity).
- parity-gaps-report.md #15 says `backup` is not implemented; it works (parity).
- parity-gaps-report.md #16 calls the mark column fixup the gap; nvi does no fixup either. The real gap is [D238](#D238) (parity).

<a id="section-13"></a>

## 13. Found while fixing the serious bugs (2026-12-07)

Found by the fix agents or while merging their work. "Reproduced" says how each was
checked; entries checked only by reading nvi's source say so.

<a id="D248"></a>

### D248 -- A :g body with its own address acts on the wrong line [FIXED]
- Kind: behavioral (data loss)
- Operation(s): `:g` / `:v` with a body that has an address
- Fixture: 30 lines `1`..`30`, line 2 = `"2 x"` ; 12 lines with `x` on 2, 5, 8, 11
- Keys: batch `"g/x/1d\nwq\n"` ; `g/x/3d` `g/x/=` `g/x/.=` `g/x/.,+1j` `g/x/.-1,.d` `g/x/$d` `g/x/co.` `g/x/1,2p`
- nvi: runs each body as written with the matched line current: `g/x/1d` deletes line 1.
- govi: prefixed the matched line number to the body (`"%d%s"`), so on line 2 `1d` became `21d`: **line 21 was deleted** (or "Invalid address" in a short file). `$d`, `.,+1j`, `=` and the others were misread the same way.
- Reproduced: 3/3 (batch); nine of the bodies above differed at HEAD.
- Fixed (2026-12-07): engine/exsearch.go runs the body as written after making the matched line current. 22 of 26 global bodies now match nvi; the other four are `>` (tab display, [D072](#D072)), `'ad` and `normal x` (nvi's extra "pending commands discarded" line, [D251](#D251)), and a bare `1` (nvi: "The  command is unknown"; govi prints line 1). Test: TestExGlobalBodyAddress.
- Decided (2026-12-07): nvi bug, keep govi. For :g/x/1 nvi reads the number past the end of the unterminated body copy (ex_g_setup's two copies; ex.c:2149, then ex_line's nget_slong): "The  command is unknown", and in batch a bus error (exit 138); :g/x/1,2 gives "The second address is smaller than the first". nvi's own :g/x/ 1, :g/x/1| and :g/x/1\<space> print line 1 per match, which govi does for :g/x/1. Test: TestExGlobalBareAddressBody.
- Found by: excrash fix agent (suspected), confirmed while merging

<a id="D249"></a>

### D249 -- :t / :m with an unset mark as the destination: message [FIXED]
- Kind: cosmetic (message)
- Operation(s): `:t'a` `:m'a`
- Fixture: 4 lines
- Keys: batch `"t'a\n"` ; `"m'a\n"`
- nvi: "Mark a: not set"
- govi: "Destination address required"; no data changes in either.
- Reproduced: 1/1 (batch)
- Checked (2026-12-08): already fixed with D075 (`Mark a: not set`).
- Found by: excrash fix agent

<a id="D250"></a>

### D250 -- A bare ' address with no mark name is accepted [FIXED]
- Kind: behavioral
- Operation(s): ex address `'`
- Fixture: `["one","two"]`
- Keys: batch script `"'\n%p\n"`
- nvi: "No mark name supplied", and the batch script stops.
- govi: accepted; the script goes on (prints both lines).
- Reproduced: 1/1 (batch)
- Fixed (2026-12-07): a ' with no mark name is "No mark name supplied". Test: engine/undoaddr_test.go TestExBareMarkAddress.
- Found by: excrash fix agent

<a id="D251"></a>

### D251 -- "Ex command failed: pending commands discarded" is never printed [FIXED]
- Kind: cosmetic (message)
- Operation(s): any ex command that fails with more commands queued (`|`, `:g` body, sourced file)
- Fixture: 12 lines
- Keys: batch `"g/x/'ad\n"` ; `"g/x/normal x\n"`
- nvi: the error, then "script, 1: Ex command failed: pending commands discarded".
- govi: only the error. (The discarding itself matches since the [D127](#D127) fix.)
- Reproduced: 1/1 (batch)
- Fixed (2026-12-08): a failure with commands still pending adds `Ex command failed: pending commands discarded` (after `|`, in a :g body, in a sourced file, in an ex @ buffer; in batch, Q, -c, EXINIT and :so). In vi it only rings the bell unless `verbose` is set, as in nvi; nvi rings it after the message is dismissed, govi at once ([D315](#D315)). Tests: engine/l5msgs_test.go TestPendingCommandsDiscarded.
- Found by: excrash fix agent; confirmed while merging

<a id="D252"></a>

### D252 -- New files are created with mode 0600 [FIXED]
- Kind: behavioral
- Operation(s): `:w newfile` (any write that creates a file)
- Fixture: umask 022
- Keys: batch `"w new.txt\n"`
- nvi: new.txt is 0644 (0666 less umask).
- govi: new.txt is 0600: the temp file from `os.CreateTemp` keeps its mode; only an existing file's mode is copied.
- Reproduced: 1/1 (batch); rechecked 2026-12-07 at umask 022, 002 and 077: nvi gives 0644, 0664 and 0600, govi gives 0600 every time, so it is not a umask effect. `os.CreateTemp` always makes 0600, and the umask can only take bits away.
- Notes: keep the atomic save ([D110](#D110) decision); give the temp file 0666 less umask when no file exists. The `:w>>` path creates a missing file with a fixed 0644 rather than 0666, so it gives 0644 instead of 0664 at umask 002.
- Fixed (2026-12-07): a save that creates a file makes its temp file with perm 0666, so the kernel applies the umask (createSaveTemp in engine/engine.go); when the file exists the temp file is still 0600 and gets the old mode after the write, as before. `:w>>` and the in-place fallback (writeLinesInPlace) create a missing file with 0666. Matches nvi at umask 022/002/077 for `:w`, `:Nw`, `:w>>`, `:wq`, `:x`. Recovery and backup files stay 0600, as nvi's (recover.c rcv_mktemp, exf.c file_backup). GoVi.app's launch path (cmd/govi/launch_darwin.go) still creates a missing file with a fixed 0644 (decided by the user 2026-12-07: GoVi.app files are 0644). Tests: TestWriteNewFileModeFollowsUmask, TestWriteExistingFileKeepsMode, TestWriteInPlaceNewFileModeFollowsUmask (engine/filemode_test.go).
- Found by: writes fix agent
- Note (2026-12-29): `createSaveTemp` and `writeLinesInPlace` went with [D522](#D522), which writes into the file itself. The tests are now TestWriteNewFileModeFollowsUmask and TestWriteExistingFileKeepsMode.

<a id="D253"></a>

### D253 -- c$ with a count spanning lines keeps a blank [KEEP]
- Kind: behavioral
- Operation(s): `[count]C`, `c[count]$`
- Fixture: `["abc def","xy","z"]`
- Keys: `"w2CX\x1b"` ; `"wc2$X\x1b"`
- nvi: `"abcX"` (the blank before the cursor goes too).
- govi: `"abc X"`.
- Reproduced: goterm probe (counts fix agent), present before and after the fixes
- Note (2026-12-07): the fix agents for D002 and D059 saw a related nvi quirk: a change that spans lines and ends on a line's last character puts the text one column early and leaves a blank at the end (`["ab","cd ef"]` `lc3wX` gives `"X "`; `w2CX` gives `"abcX "`), and `lc}X<Esc>` on `["a b","c d","","e f","g h"]` gives `"X"` in nvi and `"aX"` in govi while `ld}` matches. The D002 agent judged it an nvi bug (also seen with `ce` and `2C`); not nvi-bug reviewed.
- Note (2026-12-07, D001 fix): the multi-line change quirk above is an nvi bug: v_change sets the cursor column to the line length to append, but the delete repaints and vs_line clamps the column to length - 1 ("the cursor position may have fallen off"), so the text goes in one column early. govi gives the intended result (`w2CZ` gives "abc Z").
- Not fixed (2026-12-07), nvi bug per the fix agent: nvi's result is "abcX " (the blank stays, after the X), not "abcX" as recorded above. v_change deletes the range and sets TXT_APPENDEOL, but the repaint in vi/vs_line.c:198 (written for edits made in another screen) clamps sp->cno to len - 1 before v_txt reads it, so the text goes in one column early. The same shows on `$c)X` and `wwc)X`. govi gives the intended "abc X". Proposed for the nvi-bug table: keep govi.
- **Decided (user, 2026-12-10, parked doc):** keep govi (nvi bug).
- Found by: counts fix agent

<a id="D254"></a>

### D254 -- Mapped keys are not discarded after a failed command [FIXED]
- Kind: behavioral
- Operation(s): a `:map` whose expansion contains a command that fails
- nvi: "Vi command failed: mapped keys discarded" and the rest of the mapping is dropped (vi/vi.c:353).
- govi: has no such step; the rest of the mapping runs.
- Reproduced: not run (from nvi's source); 2026-12-07: goterm, `":map Q /zzz^V^Mdd"` and `":map Q kdd"` -- nvi deletes nothing
- Fixed (2026-12-07): a failed vi command (a bell, an error message, or `<Esc>` cancelling a partial command), a failed / ? search or a failed : command discards the mapped keys queued right after it (nvi v_event_flush(CH_MAPPED); ex/ex.c also flushes after a failed ex command); keys typed ahead or pushed by @ still run. The message shows only with verbose (otherwise a bell), as nvi's M_BERR. Not probed: nvi also discards mapped keys on ^C. Test: engine/mapsnvi_test.go TestMapFailedCommandFlushes.
- Also (hunt1, 2026-12-10): govi rings the bell twice for the discarded map: [D509](#D509).
- Found by: counts fix agent

<a id="D255"></a>

### D255 -- Splits: the old screen's view after the new screen takes the top [FIXED]
- Kind: display
- Operation(s): `:E` / `:sp` when the new screen goes on top
- nvi: the old screen keeps showing the lower part of what it had (vi/vs_split.c:105-110).
- govi: recenters the old screen.
- Reproduced: goterm probe `Edit-big-split` (shared fix agent), before and after the fixes
- Fixed (2026-12-08): after a split the old screen keeps the lower part of its map (nvi vs_split.c); 15G / 30G / 50Gz- / 50G / z. / G / 95G then `:E`, `:set nu`, ^W and short files match. Test: engine/splitstatus_test.go TestSplitKeepsLowerPart.
- Found by: shared fix agent

<a id="D256"></a>

### D256 -- Other split-screen differences seen while fixing D121 [FIXED (status refresh, empty file)]
- Kind: display / behavioral (minor)
- `:%d` then `^W`: govi's status says "empty file" where nvi says "line 1" (see [D100](#D100); not re-checked after the D100 fix).
- After `dG` through the other screen's cursor, nvi keeps that screen pointing past the end of the file; govi corrects it when you switch to it.
- nvi sometimes refreshes the other screen's status line after an edit (seen with vertical splits) and sometimes leaves it stale; govi does not refresh it until it is redrawn.
- `Ohello` then `^W` (switch screens) while in insert mode: nvi keeps "hello"; govi erases it.
- Reproduced: goterm probes (shared fix agent), not re-run individually
- Fixed (2026-12-08): `:%d` then ^W says "line 1" as in nvi; the other screen's status gives way to its modeline on the second change to the lines it shows (VIP_S_MODELINE; a text input counts once at Esc, plus once at its start for o / O / cc / S); 34 key sequences match, including `:vsplit`. `Ohello^W` is word erase in insert mode ([D056](#D056)). Not copied (nvi bugs): the other screen's status row blanked after dd / `:1d`; after dG through the other screen's cursor, that screen points past the end of the file ("line 10 of 9 [111%]", then "Error: unable to retrieve line 10"). Test: engine/splitstatus_test.go TestOtherScreenStatusRefresh.
- Found by: shared fix agent

<a id="D257"></a>

### D257 -- Counted . after a failed replay ran the leftover keys [FIXED]
- Kind: behavioral
- Operation(s): `[count].`
- Fixture: `["abcd","efgh"]`
- Keys: `"llCxx\x1b5."`
- nvi: `5.` repeats `C` with count 5, which fails; nothing else happens.
- govi (with the [D004](#D004)/[D065](#D065) fix, before this one): `.` replays recorded keys, so after the failed `C` the inserted text `xx` ran as commands (two `x` deletes) and replaced the dot command. HEAD did not show this only because `5C` used to clamp.
- Reproduced: engine test (found by TestInsertRepeatMatchesRuneByRune while merging)
- Fixed (2026-12-07): `repeatDot` stops when the replayed command is over before its last key (engine/vi.go). Test: TestDotStopsWhenReplayFails.
- Note (2026-12-07, D011 fix): nvi stores the new count before the command runs, so after a failed `5.` the next `.` is also a `5.` (it fails again in nvi). TestDotStopsWhenReplayFails now expects that, then checks that `1.` works.
- Found by: merge of the fix agents' work

<a id="D258"></a>

### D258 -- Writing the whole buffer to another file does not clear the modified flag [FIXED]
- Kind: behavioral
- Operation(s): `:w file`, then `:n` / `:q` / `:e`
- Fixture: args `M B`
- Keys: `"dd:w other.txt\r:n\r"`
- nvi: the write clears the modified flag (common/exf.c file_write: FS_ALL without FS_APPEND, whatever the file name), so `:n` switches to b.txt; `:q` and `:e` are allowed too.
- govi: "No write since last change" (the buffer stays modified).
- Reproduced: D113 fix agent (batch and goterm)
- Notes: govi's result was the safer one, since main.txt itself was not written; the user decided to follow nvi (2026-12-07).
- Fixed (2026-12-07): Save clears the modified flag after any whole-buffer write, whatever the name (recovery and lock state still follow only the buffer's own file). `:w other` / `:w! other` / `:1,$w other` then `:n`, `:q` or `:e` now succeed as in nvi; `:w >> other` and a partial range still leave the buffer modified. exWriteNext now always runs the file_m1 check, as nvi's ex_next does (the D113 special case for whole-buffer writes is no longer needed). Test: TestWriteOtherClearsModified (engine/writequit_test.go).
- Found by: D113 fix agent

<a id="D259"></a>

### D259 -- A filter does not save the lines it replaces into the default buffer [FIXED]
- Kind: behavioral
- Operation(s): `!` motions, `:range!cmd`
- Fixture: `["a","b","c","d"]` (batch) ; `f8` (vi)
- Keys: batch `"1y"`, `"2,3!sort -r"`, `"$pu"`, `"%p"` ; vi `"yy:%!true\rp"`
- nvi: the filtered lines are cut into the default buffer before they are deleted (ex/ex_filter.c:264): batch ends with "b c" put; vi `p` puts back the 8 filtered lines.
- govi: the default buffer keeps the earlier yank: batch puts "a"; vi `p` puts back line 1 only.
- Reproduced: D100 fix agent (batch and goterm)
- Fixed (2026-12-07): a filter cuts the lines it replaces into the default buffer (not "1) before replacing them (ex/ex_filter.c:264). Test: engine/registers_test.go TestFilterSavesDefaultBuffer.
- Found by: D100 fix agent

<a id="D260"></a>

### D260 -- -c on a file that does not exist [FIXED]
- Kind: behavioral
- Operation(s): `-c cmd`, `+cmd`
- Fixture: a missing file name, then another file in the argument list
- Keys: args `-c 's/a/A/' missing.txt a.txt`
- nvi: the command is kept for the next file that is loaded.
- govi: runs it on the empty buffer and reports an error.
- Reproduced: D174 fix agent
- Fixed (2026-12-07): -c / +cmd on a new first file, or with no file at all, waits for the next existing file that is loaded (common/exf.c file_cinit, !FR_NEWFILE); so `vi -c 'q!'` with no file stays in the editor, as in nvi. Not copied (nvi bug; the user may decide otherwise): nvi runs the held command when that file comes from `:e` but loses it when it comes from `:n` (only the cursor moves to the last line); govi runs it either way. Tests: engine/arglist_test.go TestStartupCmdWaitsForExistingFile; cmd/govi TestRun_commandCanQuit now passes an existing file.
- Found by: D174 fix agent

<a id="D261"></a>

### D261 -- w never stops on an empty line in nvi [FIXED]
- Kind: behavioral
- Operation(s): `w`, `W` (as a cursor motion)
- Fixture: `["abc","","x"]`
- Keys: `"w"`
- nvi: (2,0): the motion skips the empty line (vi/v_word.c says this is deliberate).
- govi: (1,0).
- Reproduced: D002/D003 fix agent (goterm)
- Notes: operator targets from an empty line already follow nvi since the D003 fix.
- Fixed (2026-12-07): w / W skip empty lines (vi/v_word.c fword, cs_fblank); an empty last line is still where they stop. Operator targets (the 3b0f0a4 fix) are unchanged. Test: engine/wordempty_test.go TestWordSkipsEmptyLines.
- Found by: D002/D003 fix agent

<a id="D262"></a>

### D262 -- { } also stop at a line starting with ^L in nvi [FIXED]
- Kind: behavioral
- Operation(s): `{`, `}` and operators with them
- Fixture: `["a","\fb","c","d"]`
- Keys: `"}"` ; `"d}"`
- nvi: `}` goes to line 1 (0-based); `d}` deletes only `"a"`. The form feed test is built in, not part of the `paragraphs` option.
- govi: `}` goes to line 3; `d}` deletes everything.
- Reproduced: D059/D061 fix agent (goterm)
- Fixed (2026-12-07): in text, `{` and `}` also stop at a line starting with ^L, which counts as one boundary and leaves the scan in text (nvi INTEXT_CHECK). Test: engine/vimisc_test.go TestParagraphFormFeed.
- Found by: D059/D061 fix agent

<a id="D263"></a>

### D263 -- ^T then ^D at the end of a line that is not indented [FIXED]
- Kind: behavioral
- Operation(s): insert-mode `^T`, `^D` with autoindent
- Fixture: `["foo"]`
- Keys: `":set ai sw=4\rA\x14\x04x\x1b"`
- nvi: `"foox"` (^D takes back what ^T added).
- govi: `"foo ^Dx"` (the ^D is inserted literally): govi counts autoindent only from column 0, while nvi's txt_dent and K_CNTRLD count it from where the insert started.
- Reproduced: autoindent fix agent (goterm)
- Fixed (2026-12-07): ^T / ^D measure the autoindent from where the insert began (tp->ai + tp->offset), so `A^T^D` takes back the ^T; ^T no longer consumes blanks from before the insert. Test: engine/inskeys_test.go TestInsertCtrlTCtrlDAfterText.
- Found by: autoindent fix agent (D052 re-check)

<a id="D264"></a>

### D264 -- cw in an empty buffer [FIXED]
- Kind: behavioral
- Operation(s): `cw`
- Fixture: an empty file
- Keys: `"cwX\x1b"`
- nvi: inserts nothing.
- govi: inserts `"X"`.
- Reproduced: D002/D003 fix agent (unchanged by that fix)
- Fixed (2026-12-07): the word motions fail in an empty file (nvi cs_init, "Empty file"), so cw / cb / ce / dw do nothing; C and cc still insert. Test: engine/viops_test.go TestEmptyBufferWordMotion.
- Found by: D002/D003 fix agent

<a id="D265"></a>

### D265 -- Tab after an address on the colon line panics govi [FIXED]
- Kind: behavioral (crash)
- Operation(s): colon-line file name completion (`filec`, Tab by default)
- Fixture: any
- Keys: `":$r f\t"` (also `.`, a mark or a search address before `:w`, `:r`, `:e` and the other file commands)
- nvi: completes the file name.
- govi: **panics** (nil pointer dereference): colonExpectsPathArg in engine/filecomplete.go parsed the address with a parser that had no editor attached.
- Reproduced: engine test (found by the D078 fix agent)
- Fixed (2026-12-07): the completion check skips the addresses by their syntax only, so nothing is evaluated (a search address no longer sets the last search pattern on Tab either). Test: TestColonFileCompleteAfterAddress (engine/filecomplete_test.go).
- Found by: D078/D129 fix agent

<a id="D266"></a>

### D266 -- . after u and another command undoes again [FIXED]
- Kind: behavioral
- Operation(s): `.` after `u`
- Fixture: `["abc def","ghi jkl"]`
- Keys: `"xuj."` ; `"xu0."`
- nvi: `.` repeats the `x` (any command after `u` ends the undo direction; vi/vi.c v_cmd u_ccnt != ccnt): line 2 `"hi jkl"` / line 1 `"bc def"`.
- govi: undoes again (nothing changes).
- Reproduced: dot fix agent (goterm)
- Fixed (2026-12-07): `.` repeats an undo only when it is the very next command after `u` (a per-screen check against the command counter, nvi u_ccnt); :undo does not count as `u`. Test: engine/undodot_test.go TestDotAfterUndoAndAnotherCommand.
- Found by: dot fix agent

<a id="D267"></a>

### D267 -- A register given to . is ignored [FIXED]
- Kind: behavioral
- Operation(s): `"x.`
- Fixture: `["alpha beta gamma delta"]`
- Keys: `"\"adw\"b.\"bP"`
- nvi: the dot uses buffer b (dp->buffer), so `"b` holds `"beta "` and the line is `"beta gamma delta"`.
- govi: the dot reuses buffer a: `"gamma delta"`.
- Reproduced: dot fix agent (goterm)
- Fixed (2026-12-07): a buffer given to `.` replaces the dot command's buffer and is kept for later dots. As in nvi, a dot command recorded without a buffer still uses none (`dw"b.` deletes into the unnamed buffer), and a repeated numbered put advances from the new buffer (`"1p"2.` puts "3). Test: engine/undodot_test.go TestDotBufferReplacesBuffer.
- Found by: dot fix agent

<a id="D268"></a>

### D268 -- d/re/+0 with the match on the cursor's own line does nothing [FIXED]
- Kind: behavioral
- Operation(s): `d/re/+0` (linewise search offset)
- Fixture: `["aa bb aa bb aa bb aa","second","third"]`
- Keys: `"d/bb/+0\r"`
- nvi: deletes the line.
- govi: nothing happens (probably the "wrapped to the original position" check firing on a linewise offset target).
- Reproduced: dot fix agent (goterm)
- Fixed (2026-12-07): the wrapped-to-the-start check of an operator search with a line offset compares the offset line at the match's column, as nvi's v_correct does. Test: engine/viops_test.go TestSearchOffsetSameLine.
- Found by: dot fix agent

<a id="D269"></a>

### D269 -- 3d$ from an empty line [FIXED]
- Kind: behavioral
- Operation(s): `[count]d$`, `[count]D`
- Fixture: `["", "a", "b", "c"]`
- Keys: `"3d$"`
- nvi: deletes the three lines from the empty one on.
- govi: deletes the next two and leaves the empty line. Also affects `D3.` from column 0 of an emptied line.
- Reproduced: dot fix agent (goterm)
- Fixed (2026-12-07): a counted `$` motion starting at or before the first nonblank is linewise (nvi v_dollar), and `$` as a motion fails on an empty line except for c, so D on an empty line fails (a bell) and does not set dot. Test: engine/viops_test.go TestOpDollarCount.
- Found by: dot fix agent

<a id="D270"></a>

### D270 -- An operator with `` ` `` to a mark at the cursor [FIXED]
- Kind: behavioral
- Operation(s): `` >`a ``, `` d`a `` with the mark under the cursor
- Fixture: `["a b","  c d","e f"]`
- Keys: `` "jjma>`a" ``
- nvi: the command fails (v_nomove) and the text is unchanged.
- govi: shifts the line.
- Reproduced: exclusive-motion fix agent (goterm)
- Fixed (2026-12-07): an operator with `` ` `` to the cursor's own position fails (nvi v_nomove). Test: engine/viops_test.go TestOpMarkAtCursor.
- Found by: D001/D069/D213/D062 fix agent

<a id="D271"></a>

### D271 -- ^@ in insert mode does not ring the bell [FIXED]
- Kind: cosmetic (bell)
- Operation(s): insert-mode `^@` (insert the last inserted text)
- Fixture: `F`
- Keys: `"ifoo\x1bo\x00\x1b"` ; `"3ifoo\x1bo\x00\x1b"` ; `"3i\x00\x1b"`
- nvi: the same text, and the bell rings once.
- govi: no bell.
- Reproduced: insert-count fix agent (goterm); not investigated
- Fixed (2026-12-08): ^@ typed first in an insert replays the previous input's keys and ends the insert (nvi v_txt.c), so the following Esc rings in command mode, which is nvi's bell. A count repeats the replay; an empty previous insert replays nothing; elsewhere ^@ enters a NUL. Also fixed on the way: a multi-line previous insert no longer puts a literal ^J in the line, and `abx<BS>c` replays as "abc". Tests: engine/l5feedback_test.go TestInsertNulReplay, TestInsertNulReplayAfterArrow.
- Found by: D222/D044/D043 fix agent

<a id="D272"></a>

### D272 -- . expands abbreviations again [FIXED]
- Kind: behavioral
- Operation(s): `.` after an insert that typed an abbreviation
- Fixture: any, with `:ab foo foobar`
- Keys: an insert typing `foo` where it is not expanded, then `.`
- nvi: replays with TXT_REPLAY, so abbreviations are off during `.`.
- govi: replays the raw keys, so the abbreviation is expanded during `.`.
- Reproduced: from nvi's source and the insert-count fix agent's notes; no exact key string recorded
- Fixed (2026-12-07): `.` replays with abbreviations off (TXT_REPLAY): `Ax foo<Esc>`, `:ab foo foobar`, `j0.` gives "x foo". Test: engine/abbrevnvi_test.go TestAbbrevDotNoExpansion.
- Found by: D222/D044/D043 fix agent

<a id="D273"></a>

### D273 -- :s flags after a count: nvi drops the next character [KEEP]
- Kind: behavioral
- Operation(s): `:s/re/repl/[count][flags]`
- Fixture: any line with several matches
- Keys: `":s/o/0/3g\r"`
- nvi: the character after the count is skipped by s()'s flag parsing, so the g is lost.
- govi: count 3 plus g (before the D092 fix it was a usage error).
- Reproduced: :s fix agent (batch)
- Notes: looks like an nvi bug; keep govi. Not nvi-bug reviewed.
- **Decided (user, 2026-12-09, round 2):** keep govi (nvi bug).
- Found by: D089/D027/D092 fix agent

<a id="D274"></a>

### D274 -- Shifts and :c do not save the replaced lines into the default buffer [FIXED]
- Kind: behavioral
- Operation(s): `>>` `<<` `:>` `:<` `:c`
- Fixture: f8 (vi); a 3-line file a1 b2 c3 (batch)
- Keys: vi `"yyj>>p"` ; batch `1y`, `2,3>`, `$pu` ; batch `1y`, `2c`, `new`, `.`, `$pu`
- nvi: the shift cuts the unshifted lines into the default buffer before changing them (ex/ex_shift.c:74, CUT_LINEMODE), and :c cuts the lines it replaces (ex/ex_append.c:109). `yyj>>p` puts "beta two"; the batch runs put "b2 c3" and "b2".
- govi: the default buffer keeps the earlier yank: "alpha one" / "a1".
- Reproduced: register fix agent (vi and batch)
- Notes: the same rule as [D259](#D259) (filters), which is fixed. Not nvi-bug reviewed.
- Fixed (2026-12-07): shiftLines and :c cut the lines they replace into the default buffer (no "1 rotation). Test: TestShiftAndChangeCutDefaultBuffer.
- Found by: D082/D019/D015/D016/D259/D020/D018 fix agent

<a id="D275"></a>

### D275 -- An ex command does not reset the sticky column [FIXED]
- Kind: behavioral
- Operation(s): any colon command, then j / k
- Fixture: a file whose lines are long enough for column 2
- Keys: `"ll:3\rj"`
- nvi: after a colon command the cursor's column becomes the desired column, so j goes to (3,0).
- govi: keeps the column from before the command: (3,2).
- Reproduced: first-nonblank fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-07): after a colon command the cursor's column becomes the sticky column (nvi v_ex_done, VM_RCM_SET). Test: engine/vimisc_test.go TestExCommandSetsStickyColumn.
- Found by: D006/D034/D066/D076/D171 fix agent

<a id="D276"></a>

### D276 -- Cursor after a linewise P that starts on an all-blank line [FIXED]
- Kind: behavioral
- Operation(s): `P` (and probably `p`) of a linewise buffer whose first line is all blanks
- Fixture: `["ab","   ","ef"]`
- Keys: `"jyGP"`
- nvi: (1,2), the last blank (nonblank() on an all-blank line).
- govi: (1,0).
- Reproduced: first-nonblank fix agent (goterm)
- Notes: same rule as [D066](#D066). Not nvi-bug reviewed.
- Fixed (2026-12-07): a linewise put lands on nonblank() of the first line put. Test: engine/opcursor_test.go TestLinewisePutCursor.
- Found by: D006/D034/D066/D076/D171 fix agent

<a id="D277"></a>

### D277 -- A command run from a map sets dot [FIXED]
- Kind: behavioral
- Operation(s): `.` after a mapped command
- Fixture: any two-line file with words
- Keys: `":map X x\rwXj."` ; `":map X xu\rwXj."`
- nvi: a command that comes from a map does not become the dot command, so `.` repeats the change made before the map, or none: line 2 is left alone.
- govi: `.` repeats the x from the map and deletes a character on line 2.
- Reproduced: undo fix agent (goterm); the original binary does this too. The `xu` form matched only by accident before the D266 fix and now diverges as well.
- Notes: possibly related and not probed: nvi does not record the undo cursor for commands that come from a map, so after `:map X wAabc^[`, `u` probably goes back to where X was typed; govi goes to the start of the change. Not nvi-bug reviewed.
- Fixed (2026-12-07): a command that read a mapped key does not become the dot command (vi/vi.c, "&& !mapped"); text typed through map! still does. The undo part of the note is [D283](#D283). Test: engine/mapsnvi_test.go TestMapCommandDoesNotSetDot.
- Found by: D009/D031/D266/D267 fix agent

<a id="D278"></a>

### D278 -- > and < leave lines of only blanks unshifted [FIXED]
- Kind: behavioral
- Operation(s): `>>` `<<` `>` `<` `:>` `:<`
- Fixture: `["a","   ","b"]`
- Keys: `"j>>"` ; batch `2>`, `w`
- nvi: skips only empty lines; the blank line becomes `"\t   "`, cursor (1,8). The batch run writes the shifted line to the file.
- govi: leaves `"   "` unchanged, cursor (1,0).
- Reproduced: operator-cursor fix agent (goterm and batch)
- Notes: the fix is to skip only empty lines in shiftLines (engine/excmds.go); the cursor code from the D007 fix already handles the column. Not nvi-bug reviewed.
- Fixed (2026-12-07): only empty lines are skipped; a left shift that changes nothing leaves the line alone. Test: TestShiftAllBlankLine.
- Found by: D005/D007/D008/D086 fix agent

<a id="D279"></a>

### D279 -- A register that runs itself crashes govi [FIXED]
- Kind: crash
- Operation(s): `@` with a buffer whose text runs `@` on the same buffer
- Fixture: a line reading `@a`
- Keys: `"\"ayy@a"`
- nvi: loops for ever. ^C prints "Interrupted" but the loop goes on and later keys never run; the editor has to be killed.
- govi: recurses until Go stops with "fatal error: stack overflow". Unsaved work is lost and no recovery snapshot is written.
- Reproduced: misc fix agent (goterm)
- Notes: copying nvi's hang is not wanted. Options: a depth limit that fails the `@` with an error, or queue the keys as nvi does (v_at pushes them onto the input queue rather than recursing) and let ^C throw the queue away. Needs a decision. Found while fixing [D039](#D039).
- Fixed (2026-12-07), user decision: not an nvi feature, so neither the crash nor nvi's endless loop. @ buffers may nest 10000 deep (real use nests a few levels; the deepest case peaks near 9 MB of stack); past that the @ fails with "@ buffers nested too deeply; execution stopped" and the keys every enclosing @ still had queued are dropped, so the editor returns to the user. Test: engine/atdepth_test.go TestExecBufferNestingLimit.
- Fixed (2026-12-24): the same for `:@` (`:@a` with `a` holding `@`, `@a` or `g/./@a`), which still overflowed the stack; there nvi loops until `^C`. Test: engine/s9_test.go TestExBufferRunsItself. Found by: fuzz run.
- Found by: D041/D025/D233/D021/D187/D261/D039 fix agent

<a id="D280"></a>

### D280 -- Keys run by @ are not map-expanded [FIXED]
- Kind: behavioral
- Operation(s): `@buffer` with a buffer that holds the left side of a map
- Fixture: any file
- Keys: `":map Q dd\r"`, a buffer a holding `Q`, then `"@a"`
- nvi: v_at pushes the buffer onto the input queue, where maps apply: Q runs dd and a line is deleted.
- govi: the keys bypass maps, so Q enters ex mode.
- Reproduced: misc fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-07): @ buffer keys go through the current mode's maps, except where nvi reads without maps ([D164](#D164)); a map's left side must end inside the buffer. The D039 ^J rule and the D279 limit still hold: `:map Q @a` with buffer a holding Q stops with "@ buffers nested too deeply" (nvi loops for ever). Test: engine/mapsnvi_test.go TestAtBufferKeysAreMapped.
- Found by: D041/D025/D233/D021/D187/D261/D039 fix agent

<a id="D281"></a>

### D281 -- r\<Esc> becomes the dot command in nvi [FIXED]
- Kind: behavioral
- Operation(s): `r<Esc>` then `.`
- Fixture: any line of text
- Keys: `"rxw3r\x1b."` ; `"r\x1b."`
- nvi: the cancelled `r` is recorded as the dot command, so `rxw3r<Esc>.` replaces three characters; `r<Esc>.` writes a NUL into the line.
- govi: the cancelled `r` is not recorded; `.` repeats the earlier `rx` (one character).
- Reproduced: misc fix agent (goterm)
- Notes: the NUL case looks like an nvi bug; do not copy it. Not nvi-bug reviewed.
- Fixed (2026-12-07): `r<Esc>` (and `r^C`) becomes the dot command, and `.` replaces with the last r character and the count (nvi vip->rlast). Not copied: with no earlier r character, nvi's `.` writes a NUL (`xr<Esc>.` gives `"^@pha ..."`); govi rings the bell (nvi-bug table). Test: engine/inskeys_test.go TestReplaceEscapeDot.
- Found by: D041/D025/D233/D021/D187/D261/D039 fix agent

<a id="D282"></a>

### D282 -- Batch mode: :args, :f and :set queries print nothing [FIXED]
- Kind: behavioral
- Operation(s): `:args` `:f` `:set opt?` in `-e -s` batch mode
- Fixture: any file
- Keys: batch `args`, `f`, `set ts?`
- nvi: prints `[f]`, `f: unmodified: line 2 of 2 [100%]` and `tabstop=8` (on stdout).
- govi: prints nothing for these commands.
- Reproduced: files fix agent and main session (batch, 2-line file)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-07) for `:set ts?` (the options port prints queries as command output). Left: `:args` and `:f`.
- Fixed (2026-12-07): in ex mode :args and :f print their line as command output, so a -s batch script shows them (nvi ex_printf / msgq_status). Test: TestExBatchArgsAndFile.
- Found by: D114/D123/D117/D115/D183/D128/D260 fix agent

<a id="D283"></a>

### D283 -- u after a map undoes only part of what the map did [FIXED]
- Kind: behavioral
- Operation(s): `u` after a mapped command that makes several changes
- Fixture: `["one two three","four five six"]`
- Keys: `":map X wjxx\rXu"` ; `":map X wAabc^V^[\rXu"`
- nvi: undoes everything the map did as one unit and puts the cursor where the map was typed: line 2 restored, cursor (0,0); for the A map, cursor (0,0).
- govi: undoes only the last x ("fourfive six", cursor (1,4)); for the A map the cursor is (0,4).
- Reproduced: maps fix agent (goterm)
- Notes: was a "not probed" note under [D277](#D277). Not nvi-bug reviewed.
- Fixed (2026-12-07): as in nvi's undo log (common/log.c; vi/vi.c calls log_cursor only outside a map), the changes a map makes are one undo event that starts where the map was typed. An ex command in the map starts a new event, which later vi commands of the map join (ex/ex.c log_cursor). A, I, o, O and c as the map's last key start the insert as an event of its own at nvi's LOG_CORRECT position (vi/v_itxt.c). Not copied (nvi bug): a `u` inside a map breaks nvi's log, and a later `u` does nothing or reports "log put error ... Log restarted" (`:map X xxu`, `wXuu`). Tests: engine/mapsnvi_test.go TestUndoAfterMap, engine/undo/undo_test.go TestBeginJoin.
- Found by: D160/D164/D254/D277/D280/D161 fix agent

<a id="D284"></a>

### D284 -- A register named after an operator is accepted [FIXED]
- Kind: behavioral
- Operation(s): `d"a<motion>` (a buffer name between the operator and its motion)
- Fixture: `["abc def","ghi"]`
- Keys: `"d\"aw\"aP"`
- nvi: fails with "Buffers should be specified before the command"; the rest of the keys are typed as commands, giving `aw"aPbc def`.
- govi: takes the register and deletes the word into it: `dPef`.
- Reproduced: vi-operator fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-07): a " after an operator fails the command with "Buffers should be specified before the command" (nvi vi.c VIM_COMBUF), and the keys after it run as new commands. Test: TestBufferAfterOperator.
- Found by: D058/D253/D264/D268/D269/D270/D228/D029/D238/D068 fix agent

<a id="D285"></a>

### D285 -- ^W / ^U after ^T erase text from before the insert in nvi [KEEP]
- Kind: behavioral
- Operation(s): insert-mode `^W` / `^U` after `^T` with autoindent
- Fixture: `["foo"]` ; `["foo bar"]`
- Keys: `":set ai sw=4\r"` then `"A\x14x\x17\x17\x1b"` ; the same with `\x15\x15` (^U ^U)
- nvi: the second ^W (or ^U) erases into the text that was there before the insert: `"foo"` becomes `"f"`.
- govi: never erases before the insert start: the line stays `"foo"`.
- Reproduced: inskeys fix agent (goterm)
- Notes: nvi loses data that predates the insert; its ^W / ^U normally stop at the insert start. govi's behavior is the intended one. Not nvi-bug reviewed.
- **Decided (user, 2026-12-09, round 2):** keep govi (nvi loses text from before the insert).
- Found by: D055/D049/D221/D050/D022/D051/D053/D224/D054/D263/D281 fix agent

<a id="D286"></a>

### D286 -- Buffer names other than a-z and 1-9 are dropped [FIXED]
- Kind: behavioral
- Operation(s): `:ya` / `:pu` / `:d` with a buffer such as `*` or `!`
- Fixture: `["a","b","c"]`
- Keys: batch `1ya *` then `2pu *`; also `:ya!` and `:d!`
- nvi: any character names a buffer: `:2pu *` puts `a`. In `:ya!` and `:d!` the `!` is buffer `!` (no force flag).
- govi: drops the name ("The buffer is empty" or the default buffer is used); `!` is taken as a force flag.
- Reproduced: puts fix agent (not re-checked by the main session)
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): `:delete` and `:yank` have no force flag (nvi ex_cmd.c syntax "bca1" / "bca"), so the `!` in `:d!` and `:ya!` names buffer `!`, as `:pu!` already did. `:1ya *` then `:2pu *` already worked: any non-digit names a buffer. Left: [D486](#D486). Test: engine/bufusage_test.go TestExBufferBang.
- Found by: D214/D083/D084/D102/D101/D274/D278 fix agent

<a id="D287"></a>

### D287 -- `""p` puts the default buffer [FIXED]
- Kind: behavioral
- Operation(s): vi `""p`
- Fixture: any
- Keys: `""p`
- nvi: treats `"` as a buffer name: 'Buffer " is empty'.
- govi: puts the default (unnamed) buffer.
- Reproduced: puts fix agent (not re-checked by the main session)
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-08):** `"` is a legal buffer name in nvi (vi.ref: nvi "permits the use of any character without another meaning in the position where a buffer name is expected"), so follow nvi: `""` names a buffer of its own, not the default buffer. See also [D303](#D303).
- Fixed (2026-12-08): with [D303](#D303): `""` names a buffer of its own. Test: engine/bufname_test.go TestBufferNameEveryChar.
- Found by: D214/D083/D084/D102/D101/D274/D278 fix agent

<a id="D288"></a>

### D288 -- ^D at the : prompt in terminal Q mode [FIXED]
- Kind: behavioral
- Operation(s): `^D` at the ex `:` prompt (Q mode, terminal)
- Fixture: any file of more than one screen
- Keys: `Q` then `^D` at the `:` prompt
- nvi: scrolls (ex ^D scroll).
- govi: goes back to vi.
- Reproduced: puts fix agent (not re-checked by the main session)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-08): ^D at the start of the `:` line in terminal Q mode runs the ex scroll command (nvi C_SCROLL): it prints the next `scroll` lines, and is an error at the end of the file. Tests: engine/exprint_test.go TestExScrollCommand; cmd/govi/pty_test.go TestPtyExCtrlDScrolls.
- Found by: D214/D083/D084/D102/D101/D274/D278 fix agent

<a id="D289"></a>

### D289 -- Cursor column after :a / :i / :c [FIXED]
- Kind: behavioral
- Operation(s): `:a`, `:i`, `:c` from vi
- Fixture: `["alpha beta","gamma"]`
- Keys: `w:2a\rx\r.\r`
- nvi: keeps the cursor column from before the command.
- govi: goes to column 0.
- Reproduced: puts fix agent (not re-checked by the main session)
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): after `:a`, `:i` or `:c` from vi the cursor keeps its column, pulled back onto the new line (v_ex_done). Test: engine/exinputcol_test.go TestExInputKeepsColumn.
- Found by: D214/D083/D084/D102/D101/D274/D278 fix agent

<a id="D290"></a>

### D290 -- A buffer name before a command that takes none is ignored [FIXED]
- Kind: behavioral
- Operation(s): `"a` before j, w, >>, J, r, i, #, and the other commands without V_OBUF
- Fixture: `["alpha beta gamma","line two","three"]`
- Keys: `"aj` ; `"aw` ; `"a>>` ; `"aJ` ; `"arx` ; `"aiX<Esc>` ; `"a#+`
- nvi: refuses the command with its usage message ("Usage: [count]j", "Usage: [count]>[count]motion", ...); only P X c d p s x y and C D S Y take a buffer (vi/vi.c "Illegal buffer").
- govi: ignores the buffer and runs the command. Only `~` was fixed ([D157](#D157)).
- Reproduced: vimisc fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Re-checked (research agent r1term, 2026-12-08; catmerge, HEAD 27ed928): `"a^Z` is one more case: nvi says "Usage: ^Z" and does not suspend; govi ignores the buffer and suspends (2/2). `"^Z` (^Z taken as the buffer name) matches in both.
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): a buffer before a vi command without V_OBUF (anything but P X c d p s x y, C D S Y and `.`) reports that command's usage and the command does not run; the keys after it run as new commands (nvi vi/vi.c v_cmd "Illegal buffer"). Control keys too: `"a^Z` says "Usage: ^Z" and does not suspend; `<CR>` and `<BS>` are named ^M and ^H. A key that is no command still says "isn't a vi command". Replaces the `~` special case of [D157](#D157). Tests: engine/bufusage_test.go TestViBufferUsage, TestViBufferUsageCtrl.
- Found by: D026/D067/D262/D157/D275/D142 fix agent

<a id="D291"></a>

### D291 -- ^C on the : or / line leaves the cursor column [KEEP (cursor)] [FIXED]
- Kind: behavioral
- Operation(s): `^C` on the `:` or `/` prompt
- Fixture: `["alpha beta gamma","line two"]`
- Keys: `$:^C` ; `5l:^Cx` ; `5l/^Cj`
- nvi: "Interrupted", and the cursor goes to column 0 (`5l:^Cx` deletes column 0).
- govi: no message, the cursor stays (`5l:^Cx` deletes column 5).
- Reproduced: vimisc fix agent (goterm)
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-08):** keep govi's cursor (nvi's jump to column 0 makes `5l:^Cx` delete the wrong character); add nvi's "Interrupted" message.
- Fixed (2026-12-08): ^C on a `:` / `/` / `?` line shows "Interrupted" and keeps govi's cursor (user decision); no bell, as in nvi. The column-0 cursor (and a colon-line bell in D204) seen earlier came from sending the keys in one write, where nvi's tty flush drops the keys before the ^C ([D038](#D038)); with ^C in its own write nvi's cursor stays too. Not copied: nvi runs the line on ^C (`:a` ^C enters input mode; `:foo` ^C shows a two-line "Press any key" page), an nvi bug. Test: engine/exprint_test.go TestInterruptOnPromptLines.
- Found by: D026/D067/D262/D157/D275/D142 fix agent

<a id="D292"></a>

### D292 -- Cursor after u of an o, O, c or I insert [FIXED]
- Kind: behavioral
- Operation(s): `u` after `o`, `O`, `cb`, `I`
- Fixture: `["alpha beta gamma","one two three"]` ; an all-blank line for I
- Keys: `wox<Esc>u` ; `jwOx<Esc>u` ; `wwcbX<Esc>u` ; `IX<Esc>u` (all-blank line)
- nvi: the cursor goes to the command's LOG_CORRECT position: (0,0) ; (1,0) ; (0,4) ; (0,2).
- govi: the cursor goes back to where the command was typed: (0,4) ; (1,5) ; (0,8) ; (0,0).
- Reproduced: leftovers fix agent (goterm)
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): `u` after `o`, `O`, `c` or `I` puts the cursor at nvi's LOG_CORRECT position (column 0 of the o/O line, the start of the c range, I's nonblank()); `I` on an all-blank line now inserts before the last blank. Left: [D476](#D476). Test: engine/logcorrect_test.go TestUndoCursorLogCorrect.
- Found by: D283/D189/D037 fix agent

<a id="D293"></a>

### D293 -- `<Esc>` and DEL in one read leave insert mode in nvi, not in govi [FIXED]
- Kind: behavioral
- Operation(s): insert mode, terminal: `<Esc>` followed at once by DEL
- Fixture: `["x"]`
- Keys: `Axy` then the bytes `\x1b\x7f` in one write
- nvi: leaves insert mode, then reports "^? isn't a vi command".
- govi: drops the `<Esc>`, erases the `y` and stays in insert mode.
- Reproduced: leftovers fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-08) by the tcell change of [D037](#D037): `Axy` then `\x1b\x7f` in one write leaves insert mode and says "^? isn't a vi command", cursor (0,2), as in nvi (goterm probe).
- Found by: D283/D189/D037 fix agent

<a id="D294"></a>

### D294 -- `:ab` messages: a single argument, and no abbreviations [FIXED]
- Kind: behavioral
- Operation(s): `:ab`
- Fixture: any
- Keys: `:ab x<CR>` ; `:ab<CR>` with no abbreviations defined
- nvi: "Usage: ab[brev] [word replace]." ; "No abbreviations to display".
- govi: shows nothing in both cases.
- Reproduced: exoutput fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-08): `:ab x` gives "Usage: ab[brev] [word replace]"; `:ab` with none defined gives "No abbreviations to display". The listing itself is [D169](#D169). Test: engine/l5feedback_test.go TestAbbreviateMessages.
- Found by: D071/D215/D196/D197/D104/D177/D155/D156/D245/D235/D038 fix agent

<a id="D295"></a>

### D295 -- `:map` with no arguments lists nothing [FIXED]
- Kind: behavioral
- Operation(s): `:map`
- Fixture: any
- Keys: `:map a b<CR>:map<CR>` ; batch `map a b` then `map`
- nvi: lists the maps: the terminal's cursor-key maps (`^[[A  k     cursor up`, ...) and `a     b`.
- govi: prints nothing, even after a user map, in vi and in batch mode.
- Reproduced: exoutput fix agent (goterm)
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-10, parked doc):** follow nvi (with [D158](#D158)).
- Fixed (2026-12-10, user: follow nvi): with [D158](#D158), in vi and in batch mode. Test: engine/maplist_d158_test.go TestMapListing.
- Found by: D071/D215/D196/D197/D104/D177/D155/D156/D245/D235/D038 fix agent

<a id="D296"></a>

### D296 -- `:r file` shows no line and character count [FIXED]
- Kind: behavioral
- Operation(s): `:r file` from vi
- Fixture: any, plus a one-line file `fa1`
- Keys: `:r fa1<CR>`
- nvi: "fa1: 1 lines, 1 characters."
- govi: no message.
- Reproduced: exoutput fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-08): `:r b.txt` says "b.txt: 2 lines, 8 characters", the same form for big files. Test: engine/l5feedback_test.go TestReadFileMessage.
- Found by: D071/D215/D196/D197/D104/D177/D155/D156/D245/D235/D038 fix agent

<a id="D297"></a>

### D297 -- Ex output in a split screen is drawn at the bottom of the terminal [FIXED]
- Kind: behavioral
- Operation(s): ex output in a split screen
- Fixture: two screens (`:split`)
- Keys: several lines of ex output typed in the top screen after `:split` (exact keys not recorded by the agent)
- nvi: draws the output inside the screen that ran the command.
- govi: draws the output block at the bottom of the terminal. The divider row is also not in reverse video.
- Reproduced: exoutput fix agent (goterm)
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-08): ex output in a split screen is drawn inside the screen that ran the command, with the divider and prompt in reverse video, in the tcell and grid frontends (`:E`, `^W`, `:1,3p`, `:1,9p` paging, `:vs`). Tests: engine/exprint_test.go TestSplitOutputInScreen; frontend/grid TestSplitOutputDrawnInScreen; frontend/tcell TestSplitOutputPaintedInScreen.
- Found by: D071/D215/D196/D197/D104/D177/D155/D156/D245/D235/D038 fix agent

<a id="D298"></a>

### D298 -- A prefix of an option name finds a govi-only option [FIXED]
- Kind: behavioral
- Operation(s): `:set` with an abbreviated option name
- Fixture: any
- Keys: `":set h?"` ; `":set fo?"` ; `":set ref?"`
- nvi: `hardtabs=0` ; "set: no fo option: 'set all' gives all option values" ; "set: no ref option: ..."
- govi: `foreground=""` for `fo`, `refresh="20ms"` for `ref`; with the new ^X option (then `hexbyte`), `h` became ambiguous and found nothing.
- Reproduced: 2026-12-08, ex batch mode
- Notes: nvi's opts_search takes a prefix that matches exactly one option. govi's own options (foreground, background, mode, refresh, unicode) took part in that match.
- Fixed (2026-12-08): govi's own options are found only by their full name or abbreviation (`fg`, `bg`), never by a prefix. Left: `mo` is nvi's `modeline` ("the mo option may never be turned on"); govi has no modeline option and says "no mo option". Test: engine/setopts_test.go TestSetPrefixSkipsGoviOptions.
- Found by: main session, reviewing the ^X option

<a id="D299"></a>

### D299 -- `:s` with a count of 0 [KEEP]
- Kind: behavioral
- Operation(s): `:s/a/b/ 0`
- Fixture: any file with an `a` on the last line
- Keys: `":s/a/b/ 0\r"`
- nvi: treats the count 0 as running to the last line and substitutes there, with no message.
- govi: "No match on lines 1,0" and no change (before D198's fix; the message is now "No match found").
- Reproduced: D198 fix agent (goterm), 2026-12-08
- Notes: not nvi-bug reviewed; nvi's behavior may be an accident of its count arithmetic.
- **Decided (user, 2026-12-08):** keep govi; nvi's count of 0 running to the last line looks like an accident of its arithmetic.
- Found by: D198 fix agent

<a id="D300"></a>

### D300 -- `:s` with an overflowing count is silent [FIXED]
- Kind: cosmetic
- Operation(s): `:s/a/b/ 99999999999999999999`
- Fixture: any
- Keys: `":s/a/b/ 99999999999999999999\r"`
- nvi: "Count overflow".
- govi: no message.
- Reproduced: D198 fix agent (goterm), 2026-12-08
- Notes: related to the huge-count entry [D030](#D030).
- Fixed (2026-12-08): the `:s` / `:&` / `:~` count is read as an unsigned 64-bit number, and past that it is "Count overflow" (before, govi wrapped silently). Test: engine/l5feedback_test.go TestSubstCountOverflow.
- Found by: D198 fix agent

<a id="D301"></a>

### D301 -- A failing `:w !cmd` or `:r !cmd` does not stop a batch script [FIXED]
- Kind: behavioral
- Operation(s): `:w !false`, `:r !false` in `-e -s` batch mode
- Fixture: any
- Keys: script lines `w !false` / `r !false` followed by more commands
- nvi: the command fails, so the script stops (exit status 1); `:r !false` also prints "!".
- govi: carries on with the rest of the script.
- Reproduced: D198 fix agent (batch mode), 2026-12-08
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-08, user: follow nvi): a filter read or write whose utility fails fails the command, as in nvi (ex_filter.c proc_wait), so a script stops with exit 1. `:r !` still reads the output in but does not move the cursor or autoprint; `:w !` shows the output and prints no closing "!". `:r !` prints its "!" even in a script (ex_read.c does not test SC_EX_SILENT). A utility killed by a signal reads "received signal: Killed" with nvi's signal names. `:!` and `:range!` still go on (ex_bang never fails). Checked: 26 batch scripts, with and without -s, byte for byte against the oracle. Found, not changed: [D329](#D329) (vi mode). Tests: engine/filterfail_test.go TestExFilterFailure, TestSigMsg; cmd/govi TestRun_exBatchStops; internal/conformance TestBatchErrorMessages (read-filter-*, write-filter-*, bang-*).
- Found by: D198 fix agent

<a id="D302"></a>

### D302 -- `:!false` in vi mode: the exit-status message [CLOSED (matches)]
- Kind: cosmetic
- Operation(s): `:!false` in vi mode
- Fixture: any
- Keys: `":!false\r"`
- nvi: the bottom rows are blank.
- govi: shows "false: exited with status 1".
- Reproduced: D198 fix agent (goterm), 2026-12-08; not looked into further
- Notes: not nvi-bug reviewed; the screen state may depend on when the probe read it.
- **Decided (user, 2026-12-08):** keep govi's exit-status message.
- **Revised (user, 2026-12-08, later):** not sure; mark for future research and do not change govi for now.
- Re-checked (catmerge, 2026-12-08, HEAD 27ed928, 2 runs, both screens captured): `:!false` in vi mode now matches. Both editors leave the alternate screen, print "false: exited with status 1" on the normal screen with "Press any key to continue [: to enter more ex commands]:", and return to vi after a key; the normal screens before and after are identical. nvi's "blank rows" in the first reading were most likely the screen read before the message was drawn (this answers Fable's challenge 8). The same-family `:sh` difference is [D363](#D363). The entry can be closed as "no divergence" if the user agrees (section 7).
- **Decided (user, 2026-12-08):** closed: `:!false` in vi mode matches nvi at HEAD (2 runs, both screens). Nothing to change.
- Found by: D198 fix agent

<a id="D303"></a>

### D303 -- A yank or delete into a punctuation buffer is lost [FIXED]
- Kind: behavioral
- Operation(s): `"<c>yy`, `"<c>dd`, `"<c>p` where `<c>` is not a letter or digit
- Fixture: `["one","two","three"]`
- Keys: `"%yyj"%p` ; `"!yyG"!p` ; `"-yyG"-p` ; `"<space>yyG"<space>p`
- nvi: the text goes into a buffer of that name and `p` puts it back (`one|two|one|three`).
- govi: the yank or delete does not reach the buffer: "Buffer % is empty" (`!`, `-`, space the same).
- Reproduced: main session (goterm), 2026-12-08
- Notes: nvi's vi.ref allows any character without another meaning as a buffer name; historic vi allowed only alphanumerics. `""` is [D287](#D287).
- Fixed (2026-12-08): any key after `"` or `@` names a buffer of its own, as in nvi (KEY / v_key, CBNAME, cut, v_at, ex_at): `0`, space, every punctuation mark including `"`, NUL and the control characters (^A no longer shares buffer `a`), tab, DEL and non-ASCII characters; A-Z append to a-z; `@@` / `@*` mean the previous buffer; Esc (also after ^V) cancels; an unquoted ^C interrupts; ^V quotes the next key. Ex `:y :d :pu :@ :*` take the same names (`:pu 1` is a usage error, `+ - ^ #` are `:d` flags, ^K / ^L are names). Probes: 488 vi cases over every byte 0x00-0x7f plus two non-ASCII letters, 483 match; the rest are the byte-build oracle's non-ASCII handling and ^Q / ^S, which the test pty swallows. Left: `:display b` lists only a-z ([D119](#D119)). Tests: engine/bufname_test.go TestBufferNameEveryChar, TestBufferNameDigits, TestBufferNameAppend, TestBufferNameEx, TestBufferNameCancelAndQuote. (Left part done since: matches nvi, 2026-12-29.)
- Found by: main session, checking D287

<a id="D304"></a>

### D304 -- Error messages are not in reverse video [FIXED]
- Kind: cosmetic
- Operation(s): error messages on the status row and in ex mode
- Fixture: any
- Keys: `:%p` on a long file, then ^C at the more-prompt ; Q then ^D at the end of the file
- nvi: the error text ("Interrupted", "Movement past the end-of-file") is in reverse video.
- govi: the same text, not in reverse video.
- Reproduced: ex-output fix agent (goterm attributes), 2026-12-08
- Fixed (2026-12-08, user: follow nvi, consider an option): error messages (M_ERR, and M_BERR when shown) are in inverse video as in nvi (vi/vs_msg.c vs_msg/vs_output SA_INVERSE). On the status row only the message text is inverse; in a "; " join the error's text and its `;` or final `.` are, not the blank; each line of a split or overlaid error is. In Q, in the startup output and on the terminal after `:!`, the line and its newline are written in standout, and only when stdin is a tty (nvi cl_ex_init), so batch output has no escape codes. The `+=+=+` divider and a split screen's status row were already inverse. New govi-only option `inverseerrors` (on) turns it off. The grid marks these cells StyleReverse, so GoVi.app draws them in its highlight style. Checked: 27 goterm probes compared cell by cell; 24 match, the other 3 differ only in temp file names, [D323](#D323) and [D193](#D193) (the status line after `-c`). Tests: engine/errinverse_test.go (TestErrorInverseStatusRow, TestErrorInverseInterrupted, TestErrorInverseJoined, TestErrorInverseOverlay, TestErrorInverseExMode, TestErrorInverseExTranscript, TestErrorInverseStartup, TestErrorInverseTerminal, TestInverseErrorsMkexrc); frontend/tcell TestErrorInversePainted, TestPrintMsgLine; frontend/grid TestGridErrorInverse.
- Found by: Level 5 ex-output fix agent

<a id="D305"></a>

### D305 -- Batch mode ignores COLUMNS; scroll is 0 [FIXED]
- Kind: behavioral
- Operation(s): `-e -s` batch mode
- Fixture: any
- Keys: `COLUMNS=40` with a `%p` script ; `set scroll?`
- nvi: wraps print output at COLUMNS; scroll=11.
- govi: ignores COLUMNS; scroll=0.
- Reproduced: ex-output fix agent, 2026-12-08
- Notes: not nvi-bug reviewed.
- Fixed (2026-12-08, user: follow nvi): batch mode sizes itself as nvi's cl_ssize does: standard error's window size, else $TERM's terminfo lines/cols, else 24x80, with LINES and COLUMNS overriding; scroll is (lines-1)/2 and window lines-1, each at least 1 (opts_init). Print, list, number, `:set` and `:args` output wraps at the columns. Not copied: a LINES or COLUMNS that is 0, negative or not a number is ignored (nvi gets nonsense such as scroll=9223372036854775807). Checked against the oracle in 15 environments (several TERMs, sizes, a 30x50 pty on stderr). Tests: cmd/govi TestBatchSize, TestRun_exBatchScreenSize; engine TestSetExSize; internal/conformance TestBatchScreenSize.
- Found by: Level 5 ex-output fix agent

<a id="D306"></a>

### D306 -- Q then `vi` rings a bell [FIXED]
- Kind: cosmetic
- Operation(s): `Q`, then `vi` at the ex prompt
- Fixture: any
- Keys: `"Q"` then `"vi\r"`
- nvi: no bell.
- govi: one bell (predates the 2026-12-08 ex-mode change; perhaps from tcell's resume sequence).
- Reproduced: ex-output fix agent, 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi (no bell). Cause: the tcell wake-up event posted when Q leaves the screen loop stays queued and is read as a typed ^C when the screen comes back.
- Fixed (2026-12-08, user: follow nvi): the wake-up event runVisual posts when it leaves the screen loop (Q) carries its own marker and is dropped when read, so it is no longer taken for a typed ^C when vi comes back; a real ^C still rings. `:sh`, `:!` on the terminal and ^Z/fg never leave the loop and had no bell; `:gui` quits. Tests: frontend/tcell TestWakeUpIsNotInterrupt, TestForwardInterruptsDropsWakeUp; cmd/govi TestPtyQThenViNoBell.
- Follow-up (2026-12-26): the fix of this entry sent an empty batch when the left-over wake-up came alone, which the screen loop took for the end of input. After `Q` then `vi`, govi repainted without pause at 100% CPU until the next key and sometimes lost that key. Fixed in frontend/tcell forwardInterrupts. Test: TestForwardInterruptsWakeUpAlone.
- Found by: Level 5 ex-output fix agent

<a id="D307"></a>

### D307 -- `:!cmd` in vi mode is not run on the terminal [FIXED]
- Kind: behavioral
- Operation(s): `:!cmd` (also `:w !cmd`, `:r !cmd`?) in the terminal
- Fixture: any
- Keys: `":!read x; echo got $x\r"` then `"hello\r"` ; `":!tty\r"`
- nvi: leaves the editor display (the terminal's normal screen) and runs the command with the terminal as its stdin and stdout: `read` gets "hello", prints "got hello", then "Press any key to continue". Interactive programs (`:!less f`, `:!vi g`) work, and the output stays in the terminal's scrollback.
- govi: captures the output and draws it over the vi screen; the command does not get the typed input, so `read` sees no "hello" and interactive programs cannot be used. (`:sh` does run on the terminal.)
- Reproduced: main session (goterm), 2026-12-08
- Notes: GoVi.app has no terminal to hand over; this is about the terminal frontend. The leftover of [D149](#D149).
- **Decided (user, 2026-12-08):** follow nvi in the terminal: `:!cmd` runs on the terminal's normal screen with the terminal as its input and output. A new govi-only option brings back the capture into the editor's output area; in GoVi.app, which has no terminal to hand over, that option is always on and cannot be turned off.
- Fixed (2026-12-08): in the terminal, `:!cmd` (no address) and `:sh` leave the full-screen display and run with the terminal as stdin, stdout and stderr, as nvi's ex_exec_proc does (ex/ex_shell.c): the warn message follows nvi's newline; "exited with status N" ([D302](#D302), KEEP) and the continue prompt are on the normal screen; `:` at the prompt runs more ex commands; ^C during the command or at the prompt gives "Interrupted" with no wait; ^Z stops govi and the child. Filters (`!!`, `:range!`, `:w !`, `:r !`) and ex batch mode are unchanged. The govi-only option `bangcapture` (default off) restores the captured output; it is always on, and refused off, in hosts that cannot hand over a terminal (GoVi.app), decided by the frontend implementing engine.TerminalRunner. Kept on purpose: the [D205](#D205) echo stays on the status row after the return. Left: the `:` line at the continue prompt has no history, cedit or filec. Probes (whole screens) match nvi. Tests: engine/bangterm_test.go TestBangTerminal*, TestBangCapture*; frontend/tcell/termline_test.go; cmd/govi/pty_test.go TestPtyBangOnTerminal.
- Found by: main session, checking the D149 fix

<a id="D308"></a>

### D308 -- `:e` of an unreadable file [KEEP]
- Kind: behavioral
- Operation(s): `:e f` where f is not readable
- Fixture: any
- Keys: `":e f\r"`
- nvi: `Error: f: record not found` (a database error) and an empty read-only buffer.
- govi: refuses: `Error: f: Permission denied`.
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: nvi's text looks like a bug; not nvi-bug reviewed.
- **Decided (user, 2026-12-08):** keep govi: `:e` of an unreadable file is refused.
- Found by: Level 5 wording fix agent

<a id="D309"></a>

### D309 -- `:w!` into a read-only directory [FIXED]
- Kind: behavioral
- Operation(s): `:w!` where the directory is read-only and the file writable
- Fixture: any
- Keys: `":w! ro/w.txt\r"`
- nvi: writes the file in place.
- govi: fails with Permission denied: its safe write needs a temp file in that directory.
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: govi's atomic save was kept on purpose ([D110](#D110)); a fallback to an in-place write would match nvi.
- **Decided (user, 2026-12-08):** keep govi's safe write for now. Future research: whether `:w` should write directly into the file (in place, as nvi does) when the directory does not allow a temp file, or always.
- **Decided (user, 2026-12-10):** superseded by [D522](#D522): writes go into the file itself after a safety copy, so a writable file in a read-only directory is written as nvi writes it.
- Fixed (2026-12-10, by [D522](#D522)): writes now go into the file itself, so a writable file in a read-only directory is written as nvi writes it; `:w!` of a file without write permission in such a directory still fails in both (no temp file can be made for the [D110](#D110) case).
- Found by: Level 5 wording fix agent

<a id="D310"></a>

### D310 -- Starting on an unreadable file [KEEP]
- Kind: behavioral
- Operation(s): `govi f` where f is not readable
- Fixture: any
- Keys: start the editor on it
- nvi: opens the editor and shows the error on the status line.
- govi: exits with `govi: Error: ...`.
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-08):** keep govi: starting on an unreadable file exits.
- Found by: Level 5 wording fix agent

<a id="D311"></a>

### D311 -- `!!<CR>` then `.` [FIXED]
- Kind: cosmetic
- Operation(s): `.` after an empty `!!`
- Fixture: any
- Keys: `"!!\r."`
- nvi: `No previous command to replace "!"`.
- govi: `No command to repeat`.
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): an empty `!` prompt (`<CR>`, `<Esc>`, or backspacing over the `!`) sets dot with no undo step, as nvi's v_filter does ("user changed their mind"); `.` then runs the last bang command over the lines, or says `No previous command to replace "!"` (ex_argv.c argv_fexp). Tests: engine/emptyfilter_test.go TestEmptyFilterSetsDot, TestEmptyFilterDotRunsLastBang, TestEmptyFilterKeepsUndoDirection.
- Found by: Level 5 wording fix agent

<a id="D312"></a>

### D312 -- A ^V-quoted `|` in `:exusage` and `:map` arguments [FIXED]
- Kind: behavioral
- Operation(s): `:exusage a^V|b`, `:map a^V|b x|map`
- Fixture: any
- Keys: `":exusage a\x16|b\r"`
- nvi: takes the ^V-quoted `|` as part of the argument: `:exusage a^V|b` gives "The a|b command is unknown", and `:map a^V|b x|map` maps `a|b` to `x`, then lists it.
- govi: splits the command at the quoted `|`.
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: unverified against nvi.
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi; with [D319](#D319)): govi takes the ^V-quoted `|` as part of the argument, as nvi does. Only the `:map` listing is missing, which is [D295](#D295). Test: TestBarSplitRule.
- Found by: Level 5 wording fix agent

<a id="D313"></a>

### D313 -- `:preserve` on an unchanged buffer [FIXED]
- Kind: cosmetic
- Operation(s): `:pre` with no changes
- Fixture: any
- Keys: `":pre\r"`
- nvi: writes a snapshot and says `File preserved`.
- govi: `No changes to preserve`.
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: not nvi-bug reviewed.
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): every `:preserve` writes its own snapshot, modified or not (also read-only, new and unnamed buffers), and says "File preserved" (nvi rcv_sync RCV_SNAPSHOT); the snapshots outlive a normal exit. After `:pre` and more edits, the snapshot keeps the text at `:pre` time, as in nvi. Tests: engine/recovery_test.go TestPreserveUnchanged, TestPreserveSnapshots.
- Found by: Level 5 wording fix agent

<a id="D314"></a>

### D314 -- `:cs find` with no match [KEEP]
- Kind: behavioral
- Operation(s): `:cs find` that finds nothing
- Fixture: any
- Keys: `":cs find s nosuch\r"`
- nvi: hangs waiting for cscope's output (nvi bug).
- govi: `No matches for query` (nvi's own text).
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: likely nvi bug: keep govi.
- **Decided (user, 2026-12-08):** keep govi (nvi hangs).
- Found by: Level 5 wording fix agent

<a id="D315"></a>

### D315 -- Small cscope, recover and bell-timing differences [FIXED]
- Kind: cosmetic
- Operation(s): cscope result buffers; `:recover`; the D251 bell
- Fixture: any
- Keys: see notes
- nvi: cscope result buffers are named `./m.c`; `:recover` sets the alternate file name; the pending-commands bell rings after the message is dismissed.
- govi: an absolute name; no alternate file name; the bell rings at once.
- Reproduced: Level 5 wording fix agent, 2026-12-08
- Notes: three small items from the wording agent.
- **Decided (user, 2026-12-08):** parts 1 (cscope buffer names) and 2 (`:recover` sets the alternate file name) follow nvi. Part 3 (the D251 bell timing) is only to be looked at: a probe with `:zzz|set ts=4` rang once at once in both.
- Fixed (2026-12-08, user: follow nvi), part 1: a cscope match is named as nvi's parse/csc_file names it: the database directory as `:cs add` was given ("." for a bare database file, the part before the last `/` of a path, a directory as typed), a `/`, and cscope's name, with no cleaning. So `./m.c`, `sub/m.c` and `sub//m.c`, not an absolute path; `:display connections` shows the same directory, and `cscope.tpath` entries are taken relative to the current directory. Not copied: nvi uses `cscope.tpath` entries raw (blanks and newline included). Test: engine/cscope_test.go TestCscopeResultNames.
- Fixed (2026-12-08, user: follow nvi), part 2: `:recover name` makes the expanded name the alternate file before anything else (nvi ex_preserve.c ex_recover's set_alt_name): when the buffer is modified, when there is nothing to recover, and after a recovery that works. With no name, or two, it is a usage error and the alternate is unchanged. Test: engine/recovery_test.go TestRecoverSetsAltName.
- Part 3 (bell timing): one bell, at once, in both (tested 2026-12-29). Found, not changed: [D339](#D339), [D340](#D340), [D341](#D341).
- Found by: Level 5 wording fix agent

<a id="D316"></a>

### D316 -- Bells and messages for f^A, [x, #x, U, u, ~ and o in corner cases [FIXED]
- Kind: behavioral
- Operation(s): `f^A` `t^A` `F^A` `T^A` ; `[x` `]x` ; `#x` ; `U` ; `u` ; `~` and `o` on an empty buffer
- Fixture: any ; an empty buffer
- Keys: `"f\x01"` (also t F T) ; `"[x"` ; `"]x"` ; `"#x"` ; `"U"` with nothing to undo ; `"GA\x1bu"` ; `"~"` and `"o"` on an empty buffer
- nvi: `f^A` and the others find the ^A character ; "Usage: [[" / "Usage: ]]" with no bell ; `#x` no bell (its message is [D199](#D199)) ; `U` with nothing to undo: no bell ; `GA<Esc>u`: no bell ; `~` on an empty buffer: a bell ; `o` on an empty buffer shows "Insert".
- govi: `f^A` searches for the letter "a" and rings ; `[x` / `]x` ring with no message ; `#x` rings ; `U` rings ; `GA<Esc>u` rings ; `~` on an empty buffer is silent ; `o` shows "*Insert".
- Reproduced: Level 5 display fix agent (goterm), 2026-12-08
- Notes: `r` on an empty buffer gives "Error: unable to retrieve line 1" in nvi (nvi bug, not copied).
- Fixed (2026-12-08, user: follow nvi): the character after f F t T m `` ` `` ' [ ] Z z # is read as typed, so `f^A` finds a ^A; a `^V` before it is skipped, `<Esc>` still cancels, and `^@` is NUL (nvi vi/vi.c KEY, v_key). `[x` and `]x` say "Usage: [[" or "Usage: ]]" with no bell. `U` with nothing logged fails silently (log_setline). An input that changed nothing is still a change for u and U (v_txt.c txt_resolve), so `GA<Esc>u` rings no bell; as in nvi, it also clears the redo chain. `~` in an empty file rings, or says "The file is empty" with verbose (v_ulcase). `o` and `O` in an empty file show "Insert". `#x` already matched ([D199](#D199)). Left: `r` in an empty file rings where nvi says "Error: unable to retrieve line 1" (nvi bug, not copied). Found, not changed: [D324](#D324). Tests: engine/cmdchar_test.go TestFindControlChar, TestBracketUsageNoBell, TestUndoEmptyInput, TestTildeEmptyFile, TestOpenEmptyFileShowMode.
- Also (hunt1, 2026-12-10): an empty insert must also set the dot command: [D499](#D499).
- Found by: Level 5 display fix agent

<a id="D317"></a>

### D317 -- A -c or +cmd argument with a comma [FIXED]
- Kind: behavioral
- Operation(s): `-c cmd`, `+cmd` on the command line
- Fixture: any file
- Keys: `govi -c 2,4d f`
- nvi: runs `2,4d`.
- govi: "only one -c command may be specified": the flag parser in cmd/govi/main.go splits the value on commas.
- Reproduced: Level 5 feedback fix agent, 2026-12-08
- Notes: any -c command with an address range, `:s` with a comma in the pattern and the like are refused.
- **Decided (user, 2026-12-08):** leave it for now: the fix needs a change in pborman/getopt.
- **Decided (user, 2026-12-10, parked doc):** follow nvi: `-c` takes its argument whole (an option type that does not split on commas).
- Fixed (2026-12-10, user: follow nvi): `-c` and `+cmd` take their argument whole (an option type that does not split on commas; the getopt library is unchanged), so `-c 2,4d`, `+2,4d` and `-c %s/c/x,y/` run; a real second `-c` or `+cmd` is still "only one -c command may be specified". Test: cmd/govi/batchscript_test.go TestRun_startupCmdCommaD317.
- Found by: Level 5 feedback fix agent

<a id="D318"></a>

### D318 -- `:r !cmd` does not give the utility the terminal as stdin [FIXED]
- Kind: behavioral
- Operation(s): `:r !cmd` in vi mode
- Fixture: any file
- Keys: `":r !read x; echo got $x\r"` then `"hello\r"`
- nvi: inserts "got hello": FILTER_READ (ex/ex_filter.c) gives the utility the terminal as stdin and reads its stdout through a pipe.
- govi: gives it an empty stdin, so it inserts "got" at once, and `hello<CR>` runs as vi commands.
- Reproduced: D307 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): in the terminal, `:r !cmd` gives the utility the terminal as its standard input, as nvi's FILTER_READ does (ex/ex_filter.c); its output and errors still go into the file through a pipe. As in nvi (ex_read.c) the full-screen display stays: the terminal is cooked with the cursor at the start of the bottom row, so typed input echoes over the colon line, and the screen is repainted with no continue prompt. In ex mode the "!" comes first and autoprint shows the last line; at the `:!` continue prompt the input goes over the `:` line. A ^C keeps the lines read so far, says "Interrupted" and leaves the cursor. Unchanged: with `bangcapture` set, in GoVi.app, and in batch and startup commands the utility gets an empty input. The other filters (`:range!`, `!{motion}`, `:w !`) already matched nvi: their input is a pipe. tcell stays on the alternate screen through TCELL_ALTSCREEN=disable around Suspend and Resume. Left: when the command line arrives in one burst (a paste), govi shows only ":" on the bottom row during the read. Tests: engine/readterm_test.go TestReadTerminal, TestReadTerminalInterrupt, TestReadTerminalNotGiven, TestReadTerminalExMode, TestReadTerminalAtPrompt; frontend/tcell TestKeepAltScreen, TestTermReadSuspended; cmd/govi TestPtyReadFilterOnTerminal.
- Found by: D307 fix agent

<a id="D319"></a>

### D319 -- `:e file|cmd` takes the whole argument as the file name [FIXED]
- Kind: behavioral
- Operation(s): `:e`, probably the other file-argument commands, followed by `|`
- Fixture: any file
- Keys: `":e g.txt|zzz\r"`
- nvi: splits at `|`: edits g.txt, then reports "The zzz command is unknown.".
- govi: edits a file named "g.txt|zzz".
- Reproduced: D192 fix agent (oracle probe), 2026-12-08
- Fixed (2026-12-08, user: split the same way nvi does): a `|` ends ex commands as in nvi's ex_cmd. Only `!`, `:g`, `:v`, `:r !` and `:w !` (a blank, then `!`) take the rest of the line. `:e`, `:ex`, `:n`, `:vs` and vi-mode `:vi` take their `+cmd` to the first unquoted blank, then split. `:s` skips its RE and replacement. A ^V (also ^Q, but not in `:source`, exrc, EXINIT or `-c`) quotes a `|` or newline and is dropped; a backslash quotes nothing (`:e g\|h` is `:e g\` then `:h`). A `+cmd` is put in front of the rest of the line with nothing between (`:e +2 f|zzz` runs `2zzz`, as nvi's "Prepend the + command"); ^V, not a backslash, quotes a blank in it, and a bare `+` runs nothing. After `:e f|cmd`, f's status line follows cmd's messages, except after a switch to a new screen. Not copied: a ^V inside a `+cmd` corrupts nvi's command buffer (`:e +set^V ts=3 g.txt` sets ts=33 and edits `g.tx`; `e +2^V m.txt|p` is a bus error). Checked: screen probes 39 -> 53 of 90 matching, batch 11 -> 18 of 26; what is left is D193, D295/D158, D101, D222, `:mk` option differences and [D332](#D332)-[D337](#D337). Tests: engine/barsplit_test.go (TestBarSplitRule, TestEditBarRunsRest, TestEditPlusCmdJoinsRest, TestNewScreenBarNoStatus, TestExMoreCommandsQuote).
- Found by: D192 fix agent

<a id="D320"></a>

### D320 -- Batch `-e -s -c zzz`: no "Press Enter to continue" after the error [FIXED]
- Kind: cosmetic
- Operation(s): batch ex with a failing `-c` command
- Fixture: any file
- Keys: `ex -e -s -c zzz f < /dev/null`
- nvi: after the -c error, writes "Press Enter to continue: " and a bell on stdout.
- govi: writes only the error.
- Reproduced: D192 fix agent (oracle probe), 2026-12-08
- Checked (2026-12-08): with a script on stdin, nvi's prompt reads its answer from the script: `printf '1p\n2p\n3p\n' | ex -e -s -c zzz f` prints the error, "Press Enter to continue: " and two bells, then loses `1p` and prints only b and c (exit 1). govi prints the error and runs none of the script (exit 1). Asked the user (who thinks nvi's prompt is a bug) how to proceed.
- **Decided (user, 2026-12-08):** print the `-c` error with no prompt (nvi's prompt reads its answer from the script, a bug), then run the whole script.
- Fixed (2026-12-08, user: no prompt, run the whole script): a `-c` command that fails in its parsing (unknown command, bad address, a `:g` body) is reported with no "Press Enter to continue", then the whole script runs and the exit status is the script's. One whose own function fails (no match, a bad `:set`, an empty tag stack) ends the session before the script is read, as nvi's SC_EXIT_FORCE does (ex.c, main.c); nvi exits 0 there, govi keeps exit 1 ([D172](#D172), user 2026-12-07). EXINIT and .exrc are not read in batch mode, in either editor. Tests: cmd/govi TestRun_batchStartupCmdFails; engine/batchmode_test.go TestStartupCmdEndsBatch; internal/conformance TestBatchScripts (c-*; keptExit1).
- Also (hunt2, 2026-12-10): the same swallow happens for a missing `-t` under `ex -s`; per this decision govi does not prompt. The interactive D479 prompt matched.
- Found by: D192 fix agent

<a id="D321"></a>

### D321 -- Batch `tagpop` on an empty stack is an error in govi [FIXED]
- Kind: behavioral
- Operation(s): `:tagpop` in a batch script
- Fixture: any file
- Keys: script `tagpop` run with `ex -s`
- nvi: "The tags stack is empty" is an informational message (M_INFO): silent under `-s`, and the script stops.
- govi: prints "script, 1: The tags stack is empty" as an error.
- Reproduced: D192 fix agent (oracle probe), 2026-12-08
- Fixed (2026-12-08, user: follow nvi): M_INFO messages are not shown in a script (with or without -s: a script on stdin is silent, main.c), but a command that fails with one still stops the script (exit 1), and a discarded rest of the line is still reported. This covers tagpop, tagtop and tagnext on an empty stack, and `:unmap` of a key that is not mapped, which now fails with "\"x\" isn't currently mapped" as in nvi (it used to succeed silently). `:tagprev` on an empty stack reports it and succeeds, as nvi's does. In vi, Q and -c these messages are information: not in inverse video ([D304](#D304)) and with no "-c option, 1: " prefix. The other M_INFO messages already matched. Found, not changed: [D325](#D325)-[D328](#D328), [D330](#D330), [D331](#D331). Tests: engine/infomsg_test.go TestInfoMessageFailures, TestInfoFailureDiscards, TestUnmapMapped; engine/errinverse_test.go TestInfoFailureNotInverse; cmd/govi TestRun_exBatchStops; internal/conformance TestBatchErrorMessages (tag*, unmap-*, display-tags-empty).
- Also (hunt2, 2026-12-10): `:recover <name>` was missed: see [D496](#D496).
- Found by: D192 fix agent

<a id="D322"></a>

### D322 -- nvi reports its own file lock on `:r` and `:w!` of the current file [KEEP]
- Kind: cosmetic
- Operation(s): `:r f.txt` and `:w! /full/path/f.txt` where f.txt is the file being edited
- Fixture: any file
- Keys: `":r f.txt\r"` ; `":w! /full/path/f.txt\r"`
- nvi: adds "f.txt: read lock was unavailable" (`:r`) or "...: write lock was unavailable" (`:w!`): it tries to lock the file it already holds locked.
- govi: no lock message.
- Reproduced: D192 fix agent (oracle probes c_read, b_read, c_wfull_bang), 2026-12-08
- Notes: looks like an nvi bug; keep govi.
- **Decided (user, 2026-12-08):** keep govi (nvi bug).
- Found by: D192 fix agent

<a id="D323"></a>

### D323 -- Startup messages are printed at the top of the terminal [FIXED]
- Kind: cosmetic
- Operation(s): errors from `-c`, EXINIT, .nexrc/.exrc and `-w` at startup, with "Press Enter to continue"
- Fixture: any file
- Keys: `govi -c zzz f` ; `EXINIT='set zzz' govi f`
- nvi: prints them on the bottom rows of the terminal.
- govi: prints them at the top of the terminal. The text matches.
- Reproduced: D192 fix agent (oracle probes, 12 cases), 2026-12-08
- Notes: broader than the `-S -c wq` message position left in [D211](#D211).
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): startup output (`-c`, EXINIT, .nexrc/.exrc and `-w` errors, and the `-c wq` message) starts on the terminal's last row and scrolls up from there, as nvi's ex screen does (cl/cl_screen.c moves to the last line; vs_msg writes there), only when stdin and stdout are terminals; errors stay inverse ([D304](#D304)). Checked: `-c zzz`, a wrapped EXINIT error, a 3-row .exrc error, `-w abc`, `-c 'zzz|yyy'`, an 8-row overflow and `-S -c wq` match nvi's screen and cursor. Left: with `EXINIT='set lines=6|...'` nvi starts on row 5, govi on the terminal's last row ([D142](#D142)'s leftover). Found, not changed: [D342](#D342), [D343](#D343), [D344](#D344). Tests: frontend/tcell/startup_test.go TestWriteStartupLinesFromLastRow, TestExScreenStart, TestWriteStartupLinesExported; cmd/govi/main_test.go TestRun_cWqMessage.
- Found by: D192 fix agent

<a id="D324"></a>

### D324 -- A text input in an empty file does not create line 1 [FIXED]
- Kind: behavioral
- Operation(s): `i`, `a`, `o` and other text input in an empty file
- Fixture: an empty file
- Keys: `"i\x1b:w\r"` ; `"i\x1bu"` ; `"o\x1b\x07"`
- nvi: any text input makes the file one empty line (v_txt.c txt_resolve db_sets line 1), so `:w` writes "\n" ("1 lines, 1 characters"); `u` after `i<Esc>` rings no bell and the line stays; `^G` after `o<Esc>` (also after `o<Esc>u`) says "modified: line 1 of 1 [100%]".
- govi: `i<Esc>` leaves 0 lines, so `:w` writes 0 bytes; `i<Esc>u` rings; `^G` after `o<Esc>` says "modified: empty file", although `:w` then writes "\n".
- Reproduced: D316 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): any text input in an empty file (i a A I o O R c S s C, with or without a count) leaves line 1, empty when nothing was typed (nvi v_txt.c txt_resolve db_set), so `i<Esc>:w` writes "\n" ("1 lines, 1 characters"). `u` and `uu` take the text back but not the line, and ring no bell (common/log.c log_line uses an empty line for line 1's old text). `^G` says "line 1 of 1"; "empty file" is only for a file with no lines. `cc`/`S` in an empty file no longer log a delete. Checked: 126 goterm cases match. Tests: engine/filescreen_test.go TestEmptyFileInputMakesLine1.
- Found by: D316 fix agent

<a id="D325"></a>

### D325 -- `^D` in a script prints no blank line [FIXED]
- Kind: cosmetic
- Operation(s): `^D` (scroll) in an ex script
- Fixture: any file longer than the screen
- Keys: script lines `1`, `^D`, with LINES=10
- nvi: ex_txt (ex_txt.c:247) ends the input line at a leading ^D and writes a newline; the rest of the line, here the bare newline, is read as a further command, so it prints a blank line, then scroll+1 lines, and later script line numbers shift.
- govi: prints scroll lines with no blank line.
- Reproduced: D305 fix agent (batch), 2026-12-08
- Notes: related to [D081](#D081).
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): in a script, a ^D with only blanks before it ends the line (ex_txt.c:247): a newline is written, ^D scrolls, and the rest of the line is read as the next command, so later script line numbers shift by one. Any other ^D is dropped, including in a/i/c text. Q mode is unchanged ([D081](#D081): nvi's tty ^D follows the same rule, then erases the ":" prompt and stays in ex). Found, not changed: [D345](#D345), [D346](#D346), [D347](#D347). Tests: cmd/govi TestRun_batchCtrlD; internal/conformance TestBatchScripts (ctrl-d-*).
- Found by: D305 fix agent

<a id="D326"></a>

### D326 -- Batch mode does not clear autoprint, prompt, verbose and warn [FIXED]
- Kind: behavioral
- Operation(s): `-s` batch mode
- Fixture: any file
- Keys: script `set` (also `set all`)
- nvi: batch mode clears autoprint, prompt, verbose and warn (main.c:260), so `:set` lists "noautoprint noprompt ... nowarn".
- govi: leaves them on; `:set` lists only term.
- Reproduced: D305 fix agent (batch), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): batch mode turns off autoprint, prompt, verbose and warn (nvi main.c:260), so `:set` lists them and `:set all` shows them off; a script that sets autoprint gets it. Everything else nvi's batch mode changes (SC_EX_SILENT, G_SCRIPTED) already matched. Tests: engine/batchmode_test.go TestSetBatchMode; cmd/govi TestRun_batchOptions; internal/conformance TestBatchScripts (set-*).
- Found by: D305 fix agent

<a id="D327"></a>

### D327 -- nvi prints the last line again after a print command with flags [KEEP]
- Kind: behavioral
- Operation(s): `:p`, `:#`, `:l` with flags in a script
- Fixture: any file
- Keys: script `1,2p l` (also `1,2#l`, `2#p`)
- nvi: prints the last line again after the range.
- govi: prints the range once.
- Reproduced: D305 fix agent (batch), 2026-12-08
- Notes: likely an nvi bug: ex.c tests E_CLRFLAG in ecp->iflags, where it is never set. Keep govi.
- **Decided (user, 2026-12-08):** keep govi (nvi bug).
- Found by: D305 fix agent

<a id="D328"></a>

### D328 -- `:unabbr` of a word that is not an abbreviation succeeds [FIXED]
- Kind: behavioral
- Operation(s): `:unabbreviate`
- Fixture: any file
- Keys: script `unabbr x`, `1p`
- nvi: "script, 1: \"x\" is not an abbreviation", exit 1 (the script stops).
- govi: succeeds silently.
- Reproduced: D321 fix agent (batch), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): `:unabbr` of a word that is not an abbreviation fails with "\"x\" is not an abbreviation", an M_ERR message (ex_abbrev.c): in inverse video in vi and Q, and shown by a script, which stops. No word, or more than one, is "Usage: una[bbrev] word". Tests: engine/batchmode_test.go TestUnabbreviateNotAbbreviation; internal/conformance TestBatchScripts (unabbr-*).
- Found by: D321 fix agent

<a id="D329"></a>

### D329 -- A failing `:r !cmd` in vi mode moves the cursor [FIXED]
- Kind: behavioral
- Operation(s): `:r !cmd` in vi mode with a utility that exits nonzero
- Fixture: any file
- Keys: `":r !echo a; false\r"`
- nvi: the command fails silently (ex_filter.c is silent in vi) and the cursor stays where it was.
- govi: succeeds and moves to the last line read.
- Reproduced: not yet; from the nvi source (D301 fix agent), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): in vi a read filter whose utility exits nonzero fails silently (ex_filter.c proc_wait silent for FILTER_READ in SC_VI): the output is read in, the cursor stays, and there is no message, bell or prompt. The rest of a map is thrown away with the bell, and a `:g` stops with the bell. A utility killed by a signal is reported: the message is written on the terminal and the continue prompt waits (vs_msg under SC_SCR_EXWROTE). `:range!` and `!!` already matched. Checked: 25 goterm cases match. Found, not changed: [D358](#D358)-[D361](#D361). Tests: engine/readterm_test.go TestReadFilterFailVi, TestReadFilterFailViFails, TestReadFilterSignalVi, TestReadFilterFailQuietSource, TestReadFilterFailAtPrompt; frontend/tcell TestTermReadHeld.
- Found by: D301 fix agent

<a id="D330"></a>

### D330 -- No TERM, or an unknown one, in batch mode [KEEP]
- Kind: behavioral
- Operation(s): batch ex with TERM unset or unknown
- Fixture: any file
- Keys: `env -u TERM ex -s f < script`
- nvi: "vi: unknown: unknown terminal type", exit 1.
- govi: runs the script.
- Reproduced: D305 fix agent (batch), 2026-12-08
- Notes: nvi refusing to run a script for want of a terminal type looks unhelpful; ask before copying.
- **Decided (user, 2026-12-08):** keep govi.
- Found by: D305 fix agent

<a id="D331"></a>

### D331 -- nvi aborts on `set list`, `1p`, `1`, `2,3p` in a script [KEEP]
- Kind: crash (nvi)
- Operation(s): batch script
- Fixture: any file of 3 or more lines
- Keys: script `set list`, `1p`, `1`, `2,3p`
- nvi: aborts ("Abort trap", exit 134).
- govi: prints the lines.
- Reproduced: D305 fix agent (batch), 2026-12-08
- Notes: nvi bug; record only, keep govi.
- **Decided (user, 2026-12-08):** keep govi (nvi bug).
- Note (2026-12-29): in a script `set list`, `p` prints the line without the `$` in nvi, with it in govi.
- Found by: D305 fix agent

<a id="D332"></a>

### D332 -- The text above the message block after a file switch [FIXED]
- Kind: cosmetic
- Operation(s): `:e file|cmd` with a message from cmd
- Fixture: two files
- Keys: `":e g.txt|zzz\r"`
- nvi: draws the block "The zzz command is unknown." / "g.txt: unmodified: line 1" / "Press any key to continue:" over the old file's text, which is not redrawn yet.
- govi: draws the same block over g.txt's text.
- Reproduced: D319 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): after a colon command switches files, the message area is drawn over the old file's text, which is repainted when the messages are dismissed (nvi refreshes only after vs_resolve). Tests: engine/filescreen_test.go TestFileSwitchKeepsOldText.
- Found by: D319 fix agent

<a id="D333"></a>

### D333 -- Screen placement after a file switch and a command that moves the cursor [FIXED]
- Kind: behavioral
- Operation(s): `:e file|cmd`
- Fixture: m.txt of 5 lines
- Keys: `":e m.txt|%s/m/M/\r"`
- nvi: line 5 (the cursor line) is at the top of the screen, as after a `+cmd`.
- govi: the screen shows lines 1-5, with the cursor on line 5.
- Reproduced: D319 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): a file not edited before is drawn from the line the whole command line leaves the cursor on (common/exf.c file_init SC_SCR_TOP, applied by vs_refresh), so `:e m.txt|%s/m/M/` puts line 5 at the top; this covers `:e +cmd`, `:n|cmd`, `:n +cmd|cmd` and `:rew|cmd`. A file edited before is still centered (FR_CURSORSET). Checked: 12 goterm cases match apart from the [D193](#D193) wording. Tests: engine/filescreen_test.go TestFileSwitchTopLine; arglist_test.go TestNextPlusCmd and TestStartupCmdWaitsForExistingFile now refresh before checking the top line.
- Found by: D319 fix agent

<a id="D334"></a>

### D334 -- `:h` is not `:help` [FIXED]
- Kind: behavioral
- Operation(s): `:h`
- Fixture: any
- Keys: `":h\r"`
- nvi: runs `:help` (the only command starting with h, so ex_comm_search takes it).
- govi: "The h command is unknown" (help needs at least `he`).
- Reproduced: D319 fix agent, 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): a command name is the first command in nvi's table that starts with it (ex/ex.c ex_comm_search, ex/ex_cmd.c order): `:h` is help, `:b` bg, `:ch` change (`:chd` is still chdir). Flags may follow any prefix of delete at once (`:dl`, `:2dp`, `:deletep`, `:dpa`) and come before the buffer (ex.c, the 'd' case). Left: govi's `:sub`...`:substitute`, `:vg`...`:vglobal` and `:gui`, which nvi does not know, are taken only where nvi finds nothing (`:sub` awaits the user's decision from [D130](#D130)). `:o`, `:pe`, `:sc`, `:tc` and `:z` name commands govi does not have and stay unknown ([D135](#D135), [D073](#D073)). Found, not changed: [D349](#D349). Tests: engine/filescreen_test.go TestExCommandLookupNvi, TestExDeleteFlagsAfterName. (`:z` works since [D073](#D073).)
- Found by: D319 fix agent

<a id="D335"></a>

### D335 -- `:f` after editing a file that does not exist says "unmodified" [FIXED]
- Kind: cosmetic
- Operation(s): `:e nofile` then `:f` (batch)
- Fixture: no such file
- Keys: batch `e nofile`, `f`
- nvi: "nofile: new file: empty file".
- govi: "nofile: unmodified: empty file".
- Reproduced: D319 fix agent (batch), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): "new file" follows nvi's FR_NEWFILE: it is set when a missing file or the temporary file is loaded, and the next status line shown says "new file" (instead of modified or unmodified) and clears it (common/msg.c msgq_status); a write does not clear it. In vi the file-entry message uses it up; a batch script shows none, so its first `:f` says "new file". On `:e nofile|f`, `:f` says "new file" and the status line after it "unmodified". The [D193](#D193) entry wording is unchanged. Checked: 21 batch and 14 goterm cases. Found, not changed: [D350](#D350). Tests: engine/filescreen_test.go TestFileStatusNewFile.
- Found by: D319 fix agent

<a id="D336"></a>

### D336 -- "pending commands discarded" after a quoted `|` in the argument [KEEP]
- Kind: cosmetic
- Operation(s): a failing command whose argument holds a quoted `|` (batch, or vi with `verbose`)
- Fixture: any
- Keys: batch `s/zz/b|c/` ; `set ts=4^V|set sw=2`
- nvi: after the error, also "Ex command failed: pending commands discarded": its err: path rescans the argument for a `|`, but only for commands whose argument parsing leaves the text in place (`:d ^V|x` does not do it).
- govi: only the error.
- Reproduced: D319 fix agent (batch), 2026-12-08
- Notes: looks like an nvi quirk; probably keep govi.
- **Decided (user, 2026-12-08):** keep govi (nvi quirk).
- Found by: D319 fix agent

<a id="D337"></a>

### D337 -- Ex-mode `:vi` with no terminal [FIXED]
- Kind: behavioral
- Operation(s): `:vi` in a batch script
- Fixture: any
- Keys: batch `vi`
- nvi: "ex/vi: Vi's standard input and output must be a terminal", exit status 1.
- govi: does nothing, exit status 0.
- Reproduced: D319 fix agent (batch), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): `:vi` and `:visual` in a script write "ex/vi: Vi's standard input and output must be a terminal" to stderr and exit 1; what the rest of that line prints goes to stderr, and an error there replaces the message, with "ex/vi: " in front (nvi's message queue, gs_end). In a `:g` it fails with no message. In `-c` it changes nothing. Ex mode's `:vi!` is a usage error (also in Q). Found, not changed: [D348](#D348). Tests: cmd/govi TestRun_batchVisual; engine/batchmode_test.go TestVisualBatch; internal/conformance TestBatchScripts (vi*, c-vi*).
- Found by: D319 fix agent

<a id="D338"></a>

### D338 -- `\>` at the start of a later `:s///g` match [KEEP]
- Kind: behavioral
- Operation(s): `:s` with `g` and a pattern that starts with `\>` (or another context-dependent assertion)
- Fixture: `["ab<e>)"]`
- Keys: batch `%s#\>..#Y#g`
- nvi: "abY>)": after the first match, the search goes on from the match end without seeing the character before it, so `\>` cannot match there.
- govi: "abYY": `\>` matches between "e" and ">", so ">)" is replaced too.
- Reproduced: main session (batch), 2026-12-08; found by TestRegexBREFuzz (seed 1796773375734737000), which fails on that seed at HEAD too
- Notes: govi's answer is the one the pattern asks for; nvi's comes from Spencer regexec's REG_NOTBOL start. Probably keep govi, and teach the fuzzer to skip this case.
- **Decided (user, 2026-12-08):** keep govi; teach TestRegexBREFuzz to skip the case.
- Kept (2026-12-08, user: keep govi): TestRegexBREFuzz and TestRegexEREFuzz skip a trial only when d338Explains shows that nvi's not seeing the character before a later g search (regexec REG_NOTBOL, engine.c OUT) accounts for the whole difference. 6 BRE and 6 ERE runs of 1000 random trials found no other D338 case; two BRE runs found [D359](#D359). Test: internal/conformance TestD338Model.
- Found by: main session, while merging D319

<a id="D339"></a>

### D339 -- `:recover` matches the recovery file by path, not by the recorded name [FIXED]
- Kind: behavioral
- Operation(s): `:recover name`
- Fixture: r.txt preserved with `:pre`
- Keys: in r.txt, `"ochanged\x1b:pre\r"`, quit; then in a session on other.txt, `":recover ./r.txt\r"`
- nvi: "No files named ./r.txt, readable by you, to recover.": rcv_read compares the X-vi-recover-file header (the name as edited) with strcmp. A successful `:recover r.txt` names the buffer `r.txt`.
- govi: recovers it, because it compares absolute paths. The recovered buffer is named by its absolute path, so `^G` and `:w` show `/.../r.txt`, and in a narrow window the status overflows into "Press any key".
- Reproduced: D315 fix agent, 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): `:recover name` and `-r name` find a recovery file by the name the file was edited by, compared as a string (nvi rcv_read strcmp), so `./r.txt` or an absolute path does not find a file edited as `r.txt`. The recovery file records that name, `-r` lists it, and the recovered buffer takes it. Found, not changed: [D351](#D351)-[D354](#D354). Tests: engine/recovery_test.go TestRecoverMatchesRecordedName; cmd/govi/main_test.go TestRun_recoverRecordedName.
- Re-checked (catmerge, 2026-12-08, HEAD 27ed928): research agent r2timing's note (govi shows the absolute path in the `-r` list and in `^G` after `vi -r a.txt`) predates the fix: at HEAD both editors list `a.txt` and show `a.txt` in the status. Nothing to change.
- Found by: D315 fix agent

<a id="D340"></a>

### D340 -- `:recover` after `:cd` looks in the launch directory [FIXED]
- Kind: behavioral (govi bug)
- Operation(s): `:cd`, then `:recover name`
- Fixture: sub/f.txt preserved
- Keys: `":cd sub\r:recover f.txt\r"`
- nvi: finds the recovery file for f.txt (it matches the recorded name, see [D339](#D339)).
- govi: does not find it: findRecovery resolves the name with filepath.Abs against the process directory, and govi's `:cd` never calls chdir, so it looks for `<launch dir>/f.txt`. GoVi.app sessions are affected the same way.
- Reproduced: D315 fix agent, 2026-12-08
- Notes: a govi bug whatever the D339 decision; resolving the name with the engine's resolvePath would fix it.
- **Decided (user, 2026-12-08):** fix (govi bug).
- Fixed (2026-12-08, user: fix): with [D339](#D339) the directory no longer matters: a file edited as `f.txt` in sub is found by `:cd sub`, `:recover f.txt` (as in nvi) and written back to `sub/f.txt`. A relative `recdir` and a recovery file named directly are taken from the editor's directory, not the process's. Tests: TestRecoverMatchesRecordedName, TestRecoverRelativeToEditorCwd.
- Found by: D315 fix agent

<a id="D341"></a>

### D341 -- cscope's "file older than the database" check uses sub-second times [FIXED]
- Kind: behavioral
- Operation(s): `:cs find` jumps
- Fixture: a cscope database and a source file changed in the same second the database was built
- Keys: build the database, change a source file within the same second, `:cs find g foo`
- nvi: compares whole seconds (sb.st_mtime < csc->mtime), so the file does not count as older and the jump searches for the pattern.
- govi: compares sub-second times, so the file counts as older and the jump goes by line number.
- Reproduced: D315 fix agent (from the source), 2026-12-08
- Notes: rarely visible.
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): the "file older than the database" test compares whole seconds, as nvi's csc_file does (sb.st_mtime < csc->mtime), so a file changed in the same second as the database is searched by pattern. Test: engine/cscope_test.go TestCscopeOlderWholeSeconds.
- Found by: D315 fix agent

<a id="D342"></a>

### D342 -- ^C at the startup "Press Enter to continue" kills govi [FIXED]
- Kind: behavioral
- Operation(s): the startup prompt after a `-c`, EXINIT or exrc error
- Fixture: any file
- Keys: `vi -c zzz f`, then `^C`, then `ix<Esc>`
- nvi: the wait ends and vi starts; the next command shows "Interrupted".
- govi: the process is killed by SIGINT (no handler is installed yet); the screen stays at "Press Enter to continue: ^C".
- Reproduced: D323 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-08):** fix (govi bug).
- Fixed (2026-12-08, user: fix): ^C at the startup prompt ends the wait (nvi common/main.c, E_INTERRUPT) and vi starts with no file status line. The first command runs with the interrupt set (a search or `:s` stops at once), then shows "Interrupted" after its own message; Q prints it before ex's first prompt. A fatal signal at the prompt ends the editor. Left: a `:`/`/` line as the first command shows "Interrupted" alone where nvi shows a two-line page (as [D291](#D291) chose); `:1,2p` still prints; `:g` rings no bell; after ^G nvi blanks the status text. Found, not changed: [D355](#D355). Tests: engine/startintr_test.go TestStartupInterrupted; frontend/tcell TestStartupWait; cmd/govi/pty_test.go TestPtyStartupPrompt.
- Found by: D323 fix agent

<a id="D343"></a>

### D343 -- No bell for other keys at the startup prompt [FIXED]
- Kind: cosmetic
- Operation(s): the startup prompt
- Fixture: any file
- Keys: `vi -c zzz f`, then `abc\r`
- nvi: one bell for each character other than Enter (3 here), from the wait loop in common/main.c.
- govi: no bell.
- Reproduced: D323 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): each character but a newline at the startup prompt rings the bell (`\a`), as nvi's wait loop does; a UTF-8 character rings once, ^C none. Checked: `abc<CR>` 3, `<Esc><CR>` 1, `a<Tab>b^V^A<CR>` 4, `<CR>` and `^J` 0. Tests: TestStartupWait, TestPtyStartupPrompt.
- Found by: D323 fix agent

<a id="D344"></a>

### D344 -- The `-c wq` exit message is not shortened to fit [FIXED]
- Kind: cosmetic
- Operation(s): `-c wq` on a long path
- Fixture: a file with a long absolute path
- Keys: `vi -S -c wq /long/abs/path/f.txt` on 60 columns
- nvi: shortens the path to fit one row: ".../TestL7Probe.../020/f.txt: 4 lines, 19 characters".
- govi: prints the full path, which wraps onto two rows.
- Reproduced: D323 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-08):** follow nvi.
- Fixed (2026-12-08, user: follow nvi): a write message made before the screen exists (`-c wq`, `-c x`, `-c 'w file'`) is cut to the terminal width found at startup, as nvi's file_write does with sp->cols (set before the startup files, so `:set columns` there does not change it). Checked at 60 and 40 columns, `-e`, a new file, and a path with no `/` that fits. Found, not changed: [D356](#D356), [D357](#D357). Tests: cmd/govi/main_test.go TestRun_cWqMessageShortened; engine/startintr_test.go TestWriteMsgStartupCols.
- Found by: D323 fix agent

<a id="D345"></a>

### D345 -- A script that ends without `q` exits 1 in nvi [KEEP]
- Kind: behavioral
- Operation(s): batch scripts that reach EOF
- Fixture: any file
- Keys: `printf '1p\n' | ex -e -s f; echo $?`
- nvi: prints "a", exit 1: ex_txt returns 1 at EOF, so ex() fails and main.c goes to err.
- govi: prints "a", exit 0.
- Reproduced: D325 fix agent (batch), 2026-12-08
- Notes: looks like an nvi bug (a script that does what it was asked fails); ask before copying.
- **Decided (user, 2026-12-09):** keep govi: a script that did everything it was asked exits 0.
- Found by: D325 fix agent

<a id="D346"></a>

### D346 -- a/i/c input lines are counted as script lines [KEEP]
- Kind: cosmetic
- Operation(s): `:a`, `:i`, `:c` in a script, then an error
- Fixture: any file
- Keys: script `a`, `x`, `.`, `zzz`
- nvi: "script, 2: The zzz command is unknown": ex_aci reads all its text in one ex_txt call, so if_lno does not advance.
- govi: "script, 4: The zzz command is unknown".
- Reproduced: D325 fix agent (batch), 2026-12-08
- Notes: nvi's count is arguably wrong (line 4 of the script is the bad one); ask before copying.
- **Decided (user, 2026-12-09):** keep govi: the line number names the line at fault.
- Found by: D325 fix agent

<a id="D347"></a>

### D347 -- Any `:g` leaves the buffer modified in a script [FIXED]
- Kind: behavioral (govi bug)
- Operation(s): `:g`, `:v` that change nothing, then `:q`
- Fixture: any file
- Keys: script `g/a/p`, `q` (also `g/zzz/d`, `v/./p`)
- nvi: exit 0.
- govi: "script, 2: No write since last change (use ! to override)", exit 1. Reproduces at 10148af; vi mode not checked.
- Reproduced: D325 fix agent (batch), 2026-12-08
- Also in vi mode (fixd435 agent, 2026-12-09, at 9c41710): see [D456](#D456).
- Fixed (2026-12-09, with [D456](#D456)): scripts running `:g`, `:v`, `:g/.../|w`, `:1,1j` on an empty line, no-op `:<`/`:>`, or 0-line `:a`/`:i`/`:r` leave the buffer unmodified, so `q` exits 0. Tests: internal/conformance/batchscript_test.go TestBatchScripts (noop-*); engine/noopmod_test.go.
- Found by: D325 fix agent

<a id="D348"></a>

### D348 -- `noopen` does not block `:visual` [FIXED]
- Kind: behavioral
- Operation(s): `:vi` with the open option off
- Fixture: any file
- Keys: script `set noopen`, `vi` (also Q, `set noopen`, `vi`)
- nvi: "script, 2: The visual command requires that the open option be set", exit 1 (ex_visual.c).
- govi: ignores the open option.
- Reproduced: D337 fix agent (batch), 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): with noopen, ex's :visual (Q, -e, a batch script, -c, a startup file) fails with "The visual command requires that the open option be set" after its usage check, and ex goes on; the vi/vis/visual shortcuts in Q no longer bypass it. Vi's :visual is :edit and does not look, as in nvi. Left: govi has no ex :open ([D135](#D135)). Test: engine TestVisualNoOpenD348.
- Found by: D337 fix agent

<a id="D349"></a>

### D349 -- Ex-mode `:bg`, `:fg`, `:resize`, `:vsplit` and `:E` do not fail as vi-only commands [FIXED]
- Kind: behavioral
- Operation(s): vi-only and new-screen commands in ex mode
- Fixture: any file
- Keys: batch `bg` ; `fg` ; `resize +1` ; `vsplit` ; `E f.x`
- nvi: "script, 1: bg: command not available in ex mode" (E_VIONLY, or a new-screen command in ex; ex/ex.c ex_cmd), likewise for fg, resize and vsplit; `E f.x` says "edit: command not available in ex mode".
- govi: "You may not background your only displayed screen", "There are no background screens", "The screen cannot grow"; `vsplit` and `E f.x` succeed silently.
- Reproduced: D334 fix agent (batch), 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi (with [D426](#D426)).
- Fixed (2026-12-09, user: follow nvi): on nvi's ex screen (Q, -e, a batch script, -c, a startup file) bg, fg, resize and vsplit (E_VIONLY) and any capitalized new-screen command (E, Ex, N, Prev, Tag, Fg) fail with "\<name>: command not available in ex mode", using nvi's table name, before their arguments; :Vi and :Visual are unknown there (ex's :visual has no new-screen form). P and Print still print. Left: [D483](#D483). Tests: engine TestExModeViOnlyBatchD349, TestExModeViOnlyInteractiveD349; TestGlobalScreenCommands updated.
- Found by: D334 fix agent

<a id="D350"></a>

### D350 -- The alternate file name after re-editing the same file, and the temp file as alternate [FIXED]
- Kind: behavioral
- Operation(s): `:e` of the current file; `:e #` after starting with no file
- Fixture: a.txt; no file
- Keys: batch with arg a.txt: `e a.txt`, `e a.txt`, `e #`, `f` ; with no file: `e nofile`, `f`, `e #`
- nvi: an `:e` of the file already being edited makes it the alternate name, so `e #` works ("a.txt: unmodified: line 1 of 1 [100%]"). The temporary file is never an alternate name, so after `:e nofile`, `e #` says "No filename to substitute for #".
- govi: `e #` fails ("No filename to substitute for #") after re-editing the same name, and edits the temp file (vi.NNN) in the no-file case.
- Reproduced: D335 fix agent (batch), 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): `:e` of the file being edited makes it the alternate name, so `:e #` and `^^` work. `:e file` sets the alternate even when the edit fails or a temporary file is edited; leaving the temporary file of a no-file start clears the alternate ("No filename to substitute for #", "No previous file to edit"); `:e` and `:e!` with no name keep it; `:vs file` follows the same rule (ex_edit, file_init). Left: [D477](#D477). Tests: engine/altname_d350_test.go TestEditSameFileAltD350, TestTempFileNotAltD350.
- Found by: D335 fix agent

<a id="D351"></a>

### D351 -- The `vi -r` success message [FIXED]
- Kind: cosmetic
- Operation(s): `vi -r name`, `:recover name`
- Fixture: r.txt preserved twice, other.txt once
- Keys: `vi -r r.txt`
- nvi: "There are older versions of this file for you to recover." and "There are other files for you to recover; r.txt: modified: line 1" (rcv_read messages 069/070, then the file status).
- govi: 'Recovered "r.txt" (3 lines); write to save'.
- Reproduced: D339 fix agent and r2timing research, 2026-12-08
- Re-checked (research agent r2timing, 2026-12-08; catmerge, HEAD 27ed928): the startup path `vi -r a.txt` after `x`, `:pre` and SIGTERM (two recovery files) still differs: nvi shows a message block "There are older versions of this file for you to recover." ending in "Press any key to continue:" and then "a.txt: modified: line 1"; govi shows 'Recovered "a.txt" (3 lines); write to save' and no notice. With one recovery file nvi shows only the status. nvi common/recover.c rcv_read, message 069/070 (line ~724). The "older versions" notice needs a count of recovery files for the name. Fable: follow nvi; decide how it meets [D193](#D193) (section 7). This is research item NEW-r2timing-6; no new entry. The `:recover` messages were matched under D135; this is the startup path.
- **Decided (user, 2026-12-08):** the D193 KEEP covers the status line after `vi -r name` too: keep govi's wording for it. The "older versions" notice is a separate question.
- **Decided (user, 2026-12-09):** follow nvi: add the "older versions" notice (the status line stays as [D193](#D193)).
- Fixed (2026-12-09, user: follow nvi; the status line stays as [D193](#D193)): `vi -r name` and `:recover name` show "There are older versions of this file for you to recover" when more than one recovery file is for the name, and "There are other files for you to recover" when the directory holds others (rcv_read 069/070), before govi's status line: on the first screen with Press any key, in `:recover`'s message area, before the screen in ex and `vi -c`, and not at all in a batch script. A recovery file named by its path gets none. The `:recover` status line no longer ends in a period. Tests: engine/recovernotice_d351_test.go TestRecoverStartupNoticesD351, TestRecoverColonNoticesD351, TestRecoverByPathNoNoticeD351; cmd/govi/recovernotice_test.go TestRun_recoverNoticesD351.
- Found by: D339-D344 fix agent

<a id="D352"></a>

### D352 -- A govi-only warning when a file has a recovery file [KEEP]
- Kind: cosmetic
- Operation(s): opening a file with a recovery file
- Fixture: r.txt preserved
- Keys: `vi r.txt`
- nvi: "r.txt: unmodified: line 1".
- govi: "r.txt: recovery file exists; use :recover % to restore it".
- Reproduced: D339 fix agent, 2026-12-08
- Notes: a govi-only warning; decide whether to keep it.
- Changed (2026-12-08, user: a flag to skip the look, tests use it and leave no files, a busy message with ^C to stop): the look reads only the headers of `recover.<name>.*` (a recovery file is renamed when its buffer is), says "Looking for recovery files; ^C to stop" after a second, and ^C stops it ("f.txt: search for recovery files interrupted") at terminal startup, in vi and ex mode, and in GoVi.app on macOS (not yet drawn on iPad). Batch mode does not look. `govi -N` turns the look off (govi-only flag; README.md, docs/parity.md). The warning itself is kept. Side effect: ^C now interrupts a long ex-mode command line, as in nvi. Tests: engine/recscan_test.go, frontend/tcell/busy_test.go, cmd/govi/recscan_test.go, gui/bridge/busy_test.go.
- Tagged [KEEP] 2026-12-09: the warning was kept by the user's 2026-12-08 decision (with -N and the interruptible look).
- Changed (2026-12-27, user): the look also runs for a file read into a new screen (`:E`, `:vs`, `:N`, `:Prev`, `:Ta`), which was left over from [D407](#D407). Not for a file another screen already shows. Tests: engine/recsplit_test.go TestSplitOpenRecoveryCheck, TestSplitSharedFileNoRecoveryCheck.
- Changed (2026-12-27, user): a file another editor has locked is not looked up, however it is opened. The recovery message used to replace "already locked, session is read-only", which nvi always shows ([D557](#D557) is about its wording); the recovery file is most likely the other editor's own. Tests: engine/recsplit_unix_test.go TestLockedFileNoRecoveryCheck, TestSplitLockedFileNoRecoveryCheck.
- Found by: D339-D344 fix agent

<a id="D353"></a>

### D353 -- `:recover` accepts the path of a recovery file [KEEP]
- Kind: behavioral
- Operation(s): `:recover /recdir/recover.r.txt.123`
- Fixture: a preserved file
- Keys: `:recover <path of the recovery file>`
- nvi: "No files named ..., readable by you, to recover".
- govi: recovers it (an undocumented govi extension).
- Reproduced: D339 fix agent, 2026-12-08
- Notes: decide whether to keep the extension.
- **Decided (user, 2026-12-09):** keep govi's extension and document it.
- Found by: D339-D344 fix agent

<a id="D354"></a>

### D354 -- `-r` listing order [KEEP]
- Kind: cosmetic
- Operation(s): `vi -r` with no name
- Fixture: several preserved files
- Keys: `vi -r`
- nvi: lists in directory order.
- govi: sorts by recovery-file name.
- Reproduced: D339 fix agent, 2026-12-08
- Notes: minor; nvi's order is not defined.
- **Decided (user, 2026-12-09):** keep govi's sorted order.
- Found by: D339-D344 fix agent

<a id="D355"></a>

### D355 -- Q after the startup prompt writes over the prompt row [FIXED]
- Kind: cosmetic
- Operation(s): Q right after the startup prompt
- Fixture: any file
- Keys: `vi -c zzz f`, then `<CR>` (or `^C`), then `Q`
- nvi: v_exmode writes "\n" after leaving vi, so the prompt text moves up a row and ex output starts below it.
- govi: writes over the bottom row, e.g. ":1pss Enter to continue: ^C".
- Reproduced: D342 fix agent (goterm), 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): already matched at 9616eed (the [D367](#D367) fix, Q writing nvi's newline after leaving vi, covers it); regression test added. Left: [D482](#D482). Test: cmd/govi/ptystartup_test.go TestPtyStartupPromptThenQD355.
- Found by: D339-D344 fix agent

<a id="D356"></a>

### D356 -- `lines` and `columns` during startup [FIXED]
- Kind: behavioral
- Operation(s): `:set lines? columns?` in -c or EXINIT
- Fixture: any file, a 60x10 terminal
- Keys: `vi -c 'set columns? lines?' f`
- nvi: "columns=60 lines=10" (opts_init reads the terminal size).
- govi: "columns=80 lines=24" (the size is set only when the screen starts).
- Reproduced: D344 fix agent (goterm), 2026-12-08
- Notes: related to [D142](#D142).
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): lines and columns during EXINIT, .exrc and -c are the terminal size, as the value and the default; scroll is (lines-1)/2 and window is lines-1, each at least 1. A -w size is kept and :set lists it. Left: an EXINIT `set lines=` does not survive the first screen (the first resize stores the live size). Tests: engine/exsize_test.go TestStartupSizeD356; cmd/govi/startenv_test.go TestRun_startupLinesColumnsD356.
- Found by: D339-D344 fix agent

<a id="D357"></a>

### D357 -- `-c 'e file'` shows the file status at a prompt [FIXED]
- Kind: cosmetic
- Operation(s): `-c e file`
- Fixture: a long path
- Keys: `vi -c 'e /long/dir/g.txt' f`
- nvi: starts vi and shows the file status on the status line, shortened.
- govi: shows "/long/.../g.txt: 1 lines, 2 characters" at a "Press Enter to continue" prompt.
- Reproduced: D344 fix agent (goterm), 2026-12-08
- Related (research agent r4excfg, 2026-12-08): `-c 'e g.txt'` is the one `e` form that runs in nvi and in govi; the startup-script `e`, `n`, `tag` forms are [D388](#D388).
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): a `-c` command that edits a file no longer prints its status line; vi starts with it on the status line, shortened, with no prompt (in govi's [D193](#D193) wording; the cut point differs because the text is longer). Also `-c 'e g.txt|p'`. Test: engine/startupout_test.go TestStartupCmdFileStatusD357.
- Found by: D339-D344 fix agent

<a id="D358"></a>

### D358 -- A failing command whose argument holds a `|` reports "pending commands discarded" [KEEP]
- Kind: cosmetic
- Operation(s): `:s`, `:r !`, `:w !` that fail with a `|` in the argument
- Fixture: a line with no match
- Keys: `":s/zz|q/x/\r"` ; `":r !true | false\r"` ; `":w !true | false\r"`
- nvi: the bell in vi; with verbose, "Ex command failed: pending commands discarded" too: ex.c err: scans the rest of the argument for a `|` with text after it.
- govi: no bell, and no message with verbose.
- Reproduced: D329 fix agent (goterm), 2026-12-08
- Notes: the same nvi err: scan as [D336](#D336) (kept); decide together.
- **Decided (user, 2026-12-09):** keep govi, as for [D336](#D336).
- Found by: D329/D338 fix agent

<a id="D359"></a>

### D359 -- `\<` or `\>` inside a bracket expression [KEEP]
- Kind: behavioral
- Operation(s): RE with `[\<]`
- Fixture: `["a<b-c x"]`
- Keys: batch `%s/[\<]/X/g` (seeds 1796779859280474000, 1796780127320746000)
- nvi: "RE error: invalid character class", exit 1: re_conv ignores brackets and rewrites `\<` to `[[:<:]]` inside them.
- govi: takes `\` and `<` as members of the bracket: "aXb-c x".
- Reproduced: D338 fix agent (TestRegexBREFuzz), 2026-12-08
- Notes: likely an nvi bug (re_conv does not track brackets); makes TestRegexBREFuzz fail on some random seeds.
- **Decided (user, 2026-12-09):** keep govi (nvi bug: re_conv rewrites `\<` inside a bracket). The regex fuzzers skip it.
- Found by: D329/D338 fix agent

<a id="D360"></a>

### D360 -- `-c 'r !cmd'` that fails prints no "!" [FIXED]
- Kind: cosmetic
- Operation(s): `-c` with a read filter
- Fixture: any file
- Keys: `vi -c 'r !echo a; false' f`
- nvi: prints "!" above "-c option, 1: echo a; false: exited with status 1".
- govi: prints only the error line.
- Reproduced: D329 fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi (recheck after [D458](#D458)).
- Fixed (2026-12-09, user: follow nvi): rechecked after [D458](#D458) and still different: the "!" went to the terminal before the ex screen existed and scrolled away. A `-c` read filter's "!" now stays with the startup output, above the failure or the autoprinted line. Test: engine/startupout_test.go TestStartupReadFilterBangD360.
- Found by: D329/D338 fix agent

<a id="D361"></a>

### D361 -- `:r !` in EXINIT [FIXED]
- Kind: behavioral
- Operation(s): a read filter in EXINIT or .exrc
- Fixture: any file
- Keys: `EXINIT='r !echo a; false' vi f`
- nvi: "EXINIT, 1: Command failed, no file read in yet." and the Press Enter prompt.
- govi: runs the read; a failing one now fails silently.
- Reproduced: D329 fix agent, 2026-12-08
- Related (research agent r4excfg, 2026-12-08): `r file` (not only `r !cmd`) in EXINIT is accepted silently by govi; nvi says "Command failed, no file read in yet." ([D388](#D388)). `!cmd` in EXINIT is [D389](#D389); fix the startup-output family together (D323, D343, D360, D361, D389).
- Fixed (2026-12-08, with [D388](#D388)): EXINIT 'r !cmd' fails with "EXINIT, 1: Command failed, no file read in yet." Test: engine TestStartupNoFileMessagesD390.
- Found by: D329/D338 fix agent

<a id="D362"></a>

### D362 -- Autowrite writes a file whose readonly option is set (^Z, :stop, :suspend, :!) [FIXED]
- Kind: behavioral
- Operation(s): `^Z` `:stop` `:suspend` `:!cmd` with `autowrite` and `readonly` on a modified buffer; `:n` (message only)
- Fixture: `file` (5 lines); for `:n`, `file file2`
- Keys: `":set aw ro\r"`, `"x"`, then `"\x1a"` ; `":stop\r"` ; `":!echo hi\r"` ; `":n\r"`
- nvi: "File readonly, modifications not auto-written." The command does not run: no suspend, no shell command, no file switch. The file on disk is unchanged.
- govi: ^Z, `:stop` and `:!` write the file (disk shows "ine one"), then suspend or run the command. `:n` does not write, as in nvi, but says "No write since last change (use :n! to override)."
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2 for ^Z, :stop, :!, :n)
- Notes: nvi common/exf.c:1370-1380 file_aw: "if (O_ISSET(sp, O_READONLY)) { msgq(... 266|File readonly, modifications not auto-written); return (1); }". The comment says nvi deliberately follows System V. In govi, engine/exfile.go checkModified skips the write for readonly, but engine/suspend.go doSuspend and engine/bang.go runBangNoRange call e.Save("") without checking readonly.
- Proposed (Fable, 2026-12-08): follow nvi. This is the only item in the four addenda where govi changes a file on disk that nvi leaves alone; use one shared autowrite helper that checks readonly, and nvi's wording for `:n` (D194's wording is for the non-autowrite case). GoVi.app: ^Z and :stop do not apply, but the `:!` path and any other autowrite site must use the same helper.
- **Decided (user, 2026-12-08):** follow nvi, ranked level 2: autowrite refuses a readonly file with "File readonly, modifications not auto-written." and the command does not run.
- Fixed (2026-12-08): one shared autowrite routine (autoWrite, nvi file_aw) is used by ^Z, :stop, :suspend, :!cmd and the file-switching commands (:n, :prev, :rewind, tags, ^^). With readonly set it says "File readonly, modifications not auto-written" (M_INFO) and the command does not run; :! then ends with no "!" and no error, as nvi's ex_bang does. GoVi.app uses the same path. Tests: TestAutowriteReadonlyRefused, TestRun_exBatchStopGoesOn.
- Found by: research agent r1term

<a id="D363"></a>

### D363 -- `:sh` exit status: where the message goes, and its text [FIXED]
- Kind: cosmetic
- Operation(s): `:sh` in vi mode and in ex mode, when the shell exits non-zero
- Fixture: `file`
- Keys: `":sh\r"`, then `"exit 3\r"` ; `":set shell=/usr/bin/false\r:sh\r"` ; `"Q"`, `"sh\r"`, `"exit 3\r"` ; `-e file`, `"sh\r"`, `"exit 4\r"`
- nvi: in vi mode, writes "/bin/sh -i: exited with status 3" on the terminal's normal screen after the shell's output, and goes back to vi with no message and no wait. With shell=/usr/bin/false: "/usr/bin/false -i: exited with status 1". In ex mode: "/bin/sh -i: exited with status 3" on the terminal.
- govi: in vi mode, shows "/bin/sh: exited with status 3." on the vi status row and nothing on the normal screen. In ex mode: "/bin/sh: exited with status 3" (no " -i").
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2)
- Notes: nvi ex/ex_shell.c builds the command "\<shell> -i" and calls ex_exec_proc; proc_wait names that command in the message; SC_EX_WAIT_NO skips the wait. At HEAD `:!false` matches nvi (see [D302](#D302)), so only `:sh` is left. Not an nvi bug.
- Proposed (Fable, 2026-12-08): needs the user: does the hold on [D302](#D302) also cover `:sh`, or may `:sh` follow nvi now (message "/bin/sh -i: exited with status N" on the normal screen, nothing on the vi status row)? nvi's behavior is deliberate; recommendation: follow nvi in the terminal. GoVi.app has no normal screen: if `:sh` exists there, the status row is the only place for the message.
- **Decided (user, 2026-12-08):** follow nvi: "/bin/sh -i: exited with status N" on the normal screen, nothing on the status row (GoVi.app keeps the status row).
- Fixed (2026-12-08): :sh runs on the terminal; a failing shell is reported there as "/bin/sh -i: exited with status N", with nothing on the status row and no wait. Ex mode uses the same text. GoVi.app keeps the status row. Tests: TestShellOnTerminal, TestPtyExShellNewline.
- Found by: research agent r1term

<a id="D364"></a>

### D364 -- A `shell` option naming a missing program: Go's error text [FIXED]
- Kind: cosmetic
- Operation(s): `:sh`, `:!cmd` with `shell=` naming a program that does not exist
- Fixture: `file`
- Keys: `":set shell=/no/such/sh\r:sh\r"` ; `":set shell=/no/such/sh\r:!echo hi\r"`
- nvi: on the normal screen, "Error: execl: /no/such/sh: No such file or directory", then "/no/such/sh -i: exited with status 127" (for `:!`: "echo hi: exited with status 127", then the continue prompt). After `:sh` it goes back to vi with no message.
- govi: `:sh` shows "fork/exec /no/such/sh: no such file or directory." on the vi status row. `:!` shows "echo hi: fork/exec /no/such/sh: no such file or directory" and the continue prompt.
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2)
- Notes: nvi ex_shell.c ex_exec_proc runs execl in the child, reports the failure with "execl: %s" and _exit(127). The "fork/exec" text is Go's os/exec error. Where the two lines go depends on [D363](#D363). Not an nvi bug.
- Proposed (Fable, 2026-12-08): follow nvi. A Go runtime text leaks out; nvi prints its two lines. Map the exec error in engine/shell.go and engine/bang.go.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): a missing shell gives nvi's two lines, "Error: execl: `<shell>`: No such file or directory", then "\<cmd>: exited with status 127", for :sh, :! (terminal, capture path, ex mode) and batch. Left: a relative shell name and a filter with a missing shell ([D412](#D412), [D413](#D413)). Tests: TestShellMissingProgram, TestRun_exBatchShell.
- Found by: research agent r1term

<a id="D365"></a>

### D365 -- An empty `shell` option: nvi refuses, govi runs /bin/sh [KEEP (message of `:r !`)] [FIXED]
- Kind: behavioral
- Operation(s): `:sh`, `:!cmd` with `shell=` empty, in vi mode and in batch
- Fixture: `file`
- Keys: `":set shell=\r:sh\r"` ; `":set shell=\r:!echo hi\r"` ; batch script `set shell=` then `sh`
- nvi: "No shell edit option specified." The command does not run (batch: "script, 2: No shell edit option specified", exit 1).
- govi: vi mode runs a shell anyway: `:sh` starts an interactive sh, `:!echo hi` prints "hi" and the continue prompt. Batch: "script, 2: Shell not available".
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2 vi mode, 2/2 batch)
- Notes: nvi ex_shell / ex_exec_proc call opts_empty(sp, O_SHELL, 0) (common/options_f.c): "No %s edit option specified". Not an nvi bug.
- Proposed (Fable, 2026-12-08): follow nvi. A user who empties `shell` to block shell escapes gets a shell anyway in govi. Check the other users of `shell` (filters, `:r !`, `:w !`, file name expansion) at the same time; the batch text should be nvi's message.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): with shell empty, :sh, :!, the filters, :r ! and :w ! say "No shell edit option specified" and run nothing (:! and the filters do not fail; ex still prints "!"), and file names are not expanded through the shell. Left: in vi, :r ! shows the message on the status row, nvi on the screen with the continue prompt. Tests: TestEmptyShellOption, TestRun_exBatchShell.
- KEEP (user, 2026-12-29): in vi the message of `:r !cmd` stays on the status row and nothing waits, as both editors do for `:!cmd` and a filter; nvi shows it on the ex screen with the continue prompt, as both do for `:w !cmd`. Do not ask about it again.
- Found by: research agent r1term

<a id="D366"></a>

### D366 -- With flow control off (`stty -ixon`), ^Q is nvi's literal-next character [FIXED]
- Kind: behavioral
- Operation(s): `^Q` in insert mode and on the colon line, when the user's terminal has flow control off
- Fixture: `file`; `stty -ixon` in the shell before starting the editor
- Keys: `"ia\x13b\x11c\x1b"` ; `"ia\x11\x1bb\x1b"` ; `":\x11\x1b"`, then `"\x1b"`
- nvi: ^S is inserted ("a^Sbc"). ^Q quotes the next character like ^V, so `ia^Q<Esc>b<Esc>` gives "a^[b", and `:^Q<Esc>` shows ":^[" with the line still open.
- govi: inserts ^Q itself: "a^Sb^Qc"; `ia^Q<Esc>` gives "a^Q", ends the insert, and `b` then moves back. `:^Q<Esc>` runs the line ("Unknown command name.").
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2)
- Notes: nvi common/key.c:82 `{K_VLNEXT, '\021'}` (^Q, "if not used in flow control") and vi/v_txt.c. This contradicts the premise of the [D222](#D222) KEEP ("under stty -ixon nvi inserts them literally, as govi does"): true for ^S only. govi always turns IXON off (its raw mode), so it is always in nvi's -ixon situation. With ixon (the default) nvi never sees ^S or ^Q (the tty takes them; with ixany any key restarts output), which matches [D222](#D222). Not an nvi bug: historic vi practice.
- Proposed (Fable, 2026-12-08): needs the user: D222 was decided believing nvi inserts both ^S and ^Q under -ixon; should ^Q become literal-next (a synonym for ^V) in govi? Recommendation: yes; ^S stays inserted and ^V^Q still types a ^Q, so the user's concern (the keys must stay typeable in GoVi.app and on the iPad) is met. GoVi.app has no tty; the -ixon behavior is the natural model there too.
- **Decided (user, 2026-12-08):** follow nvi: with flow control off, ^Q is literal-next like ^V (never inserted), in the terminal and GoVi.app. ^S stays inserted ([D222](#D222)).
- Fixed (2026-12-08, user: follow nvi): ^Q is literal-next like ^V wherever ^V is (text input, the colon and search line, r, f/t, "x, @x); a pending ^Q shows "^"; ^V^Q still enters a ^Q; ^S is still inserted. ex a/i/c text takes ^Q as itself, as nvi's cooked tty does. Terminal and GoVi.app. Left: ^V or ^Q alone in command mode gives "^V isn't a vi command" where nvi says nothing ([D409](#D409)). Tests: engine/ctrlq_test.go TestCtrlQLiteralNext, TestBufferNameEveryChar. (Left part done since: matches nvi, 2026-12-29.)
- Found by: research agent r1term

<a id="D367"></a>

### D367 -- Ex mode from vi, and `:sh` in ex mode: nvi writes a newline first [FIXED]
- Kind: cosmetic
- Operation(s): `Q` (vi to ex), and `sh` in ex mode (Q or `-e`)
- Fixture: `file`; for `Q`, the normal screen full of shell output (`seq 1 30`), then `./vi file`
- Keys: `"Q"` ; `"Q"`, `"sh\r"`, `"exit\r"` ; `-e file`, `"sh\r"`, `"exit 4\r"`
- nvi: after leaving the alternate screen it moves to the bottom row and writes "\r\n", so the shell's last row scrolls up and a blank row comes before the `:` prompt. `sh` in ex mode writes a blank row between ":sh" and the shell's prompt.
- govi: the `:` prompt goes straight onto the bottom row with no blank row (govi's output is one row lower than nvi's with a full normal screen). `sh` has no blank row.
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2 for Q-fullscreen; `sh` in ex mode 2/2)
- Notes: nvi vi/v_ex.c:83 v_exmode: `(void)ex_puts(sp, "\n"); /* Move out of the vi screen. */`. ex/ex_shell.c passes `need_newline = !F_ISSET(sp, SC_SCR_EXWROTE)` for `:sh`, while ex_bang.c passes `!F_ISSET(sp, SC_EX | SC_SCR_EXWROTE)` for `:!`. So `!echo hi` in Q mode has no blank row in either editor (matches at HEAD, 2/2). [D176](#D176) still matches with a blank primary screen; the extra newline shows only when the normal screen has content. Same family as [D355](#D355). Not an nvi bug (the `:sh` / `:!` asymmetry may be accidental).
- Proposed (Fable, 2026-12-08): follow nvi. Without the newline govi's `:` prompt overwrites the last row of the user's shell output. Confidence high for Q, medium for the `sh` row. GoVi.app: no normal screen, does not apply.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): Q and ^\ write nvi's newline after leaving the vi screen, and :sh in ex mode writes one before the shell runs. Tests: TestPtyExModeStartsAtBottom, TestPtyExShellNewline, TestShellOnTerminal.
- Found by: research agent r1term

<a id="D368"></a>

### D368 -- Q `stop` with autowrite: the write message comes after the resume [FIXED]
- Kind: cosmetic
- Operation(s): `stop` in ex mode with `autowrite` and a modified buffer
- Fixture: `file`
- Keys: `":set aw\rx"`, `"Q"`, `"stop\r"`, then the shell's `fg`
- nvi: "file: 5 lines, 48 characters" is printed before the job stops (above the shell's "Stopped" line).
- govi: writes the file before stopping (the same file on disk) but prints the message after `fg`, below "./vi file".
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2)
- Notes: nvi ex_stop.c calls file_aw; in ex mode the message is flushed before cl_suspend sends SIGTSTP. In vi mode both show the message after the resume (matches).
- Proposed (Fable, 2026-12-08): follow nvi. An ordering difference with no reason to keep govi's; flush ex output before stopping (engine/suspend.go). Low value. GoVi.app: does not apply.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): in ex mode the autowrite message is written on the terminal before the stop. Test: TestExStopWriteMessageBeforeStop.
- Found by: research agent r1term

<a id="D369"></a>

### D369 -- Batch `sh`: nvi runs the shell and goes on, govi refuses [FIXED]
- Kind: batch-only
- Operation(s): `sh` in an `-e -s` script
- Fixture: `file`; script `sh`, `echo from-shell`, `exit 5`, `1p`, `q`
- Keys: `./vi -e -s file < script` in a job-control shell; also with the script on a pipe and as a file, and a long script (`sh` then 4000 x `1p`)
- nvi: runs `$SHELL -c "$SHELL -i"` with the script as its stdin. For a short script nvi's stdio has already read it, so the shell sees EOF and exits at once, and nvi goes on ("script, 2: The echo command is unknown", exit 1). For a long script the shell reads the rest of the script as shell commands (here "1p: command not found" many times) and nvi ends with "script, 1: /bin/sh -i: exited with status 127".
- govi: "script, 1: Shell not available", exit status 1.
- Reproduced: research agent r1term (goterm job-control probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (pty 2/2; pipe, file and long script 1/1 each)
- Notes: nvi ex_shell.c has no batch check. The govi message comes from engine/shell.go:172. The same batch family: `:stop` / `:suspend` ([D130](#D130)).
- Proposed (Fable, 2026-12-08): keep govi (other reason): nvi's result depends on how much of the script its stdio has already read (confirmed by the long-script run), so it cannot be copied faithfully. One part could still follow nvi: go on with the script instead of stopping with exit 1 (engine/shell.go:172). Low value.
- **Decided (user, 2026-12-08):** follow nvi: batch `sh`, and batch `:stop` / `:suspend` ([D130](#D130)), let the script go on as nvi does.
- Fixed (2026-12-08): batch sh runs "\<shell> -i" with the editor's own streams after nvi's newline. A short script's shell sees end of input and the script goes on; a long script's rest is read by the shell, and its failing status stops the script, as in nvi. Only the split point differs (read buffer sizes). Tests: TestRun_exBatchShell, TestRun_exBatchShellReadsRestOfScript.
- Found by: research agent r1term

<a id="D370"></a>

### D370 -- matchtime=0: nvi holds the showmatch flash until the next key [FIXED]
- Kind: cosmetic
- Operation(s): `showmatch` with `matchtime=0`
- Fixture: `foo(bar`
- Keys: `":set showmatch matchtime=0\r"`, then `A)`, then `x` 0.5 s later
- nvi: the cursor moves to `(` (0,3) and stays there until the next key. `x` then goes in after `)` (cursor (0,9)).
- govi: the cursor is on `(` for no visible time: it goes (0,7) then (0,8) within 22 ms and never shows (0,3). `x` goes in at (0,9).
- Reproduced: research agent r2timing (goterm timing probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2)
- Notes: nvi vi/v_txt.c:2773 waits with `v_event_get(sp, NULL, matchtime*100, EC_TIMEOUT)`; with 0, cl/cl_read.c:97-103 sets `tp = NULL`, a read with no timeout: the same "0 means no timeout" rule as keytime=0, which govi already copies for maps (Engine.MapTimeout). Probably an accident of nvi's code rather than a design, but consistent. govi: frontend/tcell/screen.go runVisual arms `time.After(0)`. The matchtime 1, 7 and 30 timings match within 25 ms.
- Proposed (Fable, 2026-12-08): follow nvi. The next key ends the wait and is processed normally, so nothing is lost. Confidence medium: nvi's documentation does not describe 0. The GUI hosts (GoviMatchTimeMS) need the same "0 = until the next key" rule.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): matchtime=0 holds the showmatch flash until the next key, in the terminal and the GUI hosts. Test: frontend/tcell TestTermKeysWaits.
- Found by: research agent r2timing

<a id="D371"></a>

### D371 -- showmatch with no matching bracket: no bell, no "Unmatched )" [FIXED]
- Kind: behavioral
- Operation(s): `showmatch`; `)` or `}` typed with no open bracket before it in the file
- Fixture: `foo bar`
- Keys: `":set showmatch\r"`, `A)` ; also `foo(bar` with `A))` in one write ; `":set showmatch verbose\r"`, `A)`
- nvi: rings the bell (Term.Bell 0 -> 1). With `verbose` it shows "Unmatched )" on the bottom row and no bell. In `A))` the second `)` rings.
- govi: silent. No bell, no message.
- Reproduced: research agent r2timing (goterm timing probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2 for the bell and the verbose message)
- Notes: nvi vi/v_txt.c:2750-2754 `msgq(sp, M_BERR, "Unmatched %s", KEY_NAME(sp, endc))` when cs_prev reaches the start of the file; common/msg.c turns M_BERR into a bell alone unless `verbose` is set. Not an nvi bug. govi: engine/viinsert.go (findOpenMatch's false result is ignored).
- Proposed (Fable, 2026-12-08): follow nvi. The user followed nvi on bells ([D203](#D203)). GoVi.app: the same bell applies.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): an unmatched ")" or "}" rings the bell, or with verbose shows "Unmatched )", which the next key erases; skipped when keys are waiting (the tcell frontend reports keys read ahead). Left: "A)\<Esc>" sent in one write still rings, because tcell holds the `<Esc>` (needs a tcell API). Tests: TestShowmatchUnmatched, TestShowmatchKeysWaiting, frontend/tcell TestKeysTypedAhead.
- Found by: research agent r2timing

<a id="D372"></a>

### D372 -- showmatch with the match above the screen: govi parks the cursor [FIXED]
- Kind: cosmetic
- Operation(s): `showmatch`, match not on the screen
- Fixture: 60 lines; line 1 is `(open`, the rest `line N`; 24x80
- Keys: `":set showmatch\r"`, `50G`, `A)`
- nvi: no flash. The cursor stays after the `)`.
- govi: the cursor goes to the bottom-right cell (23,79), still reported visible, for matchtime (700 ms), then back to (11,8).
- Reproduced: research agent r2timing (goterm timing probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2; the probe's cursor-visibility flag stays true, so on a real terminal the cursor sits in the corner)
- Notes: vi/v_txt.c:2764-2766 returns without waiting when the match is before the first line on the screen. govi sets matchActive anyway; frontend/tcell/screen.go placeCursor parks the cursor when the match line is above the top. With matchtime=0 both show nothing.
- Proposed (Fable, 2026-12-08): follow nvi. Do not set matchActive when the match is above the top line (engine) or fix placeCursor; a govi defect, not a design.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): a match before the first character on the screen is not flashed; the cursor stays after the bracket. Test: TestShowmatchAboveScreen.
- Found by: research agent r2timing

<a id="D373"></a>

### D373 -- escapetime is ignored for a lone `<Esc>` and for cursor keys [FIXED]
- Kind: behavioral
- Operation(s): `escapetime`, `timeout`; `<Esc>` in insert and command mode; the terminal's cursor keys
- Fixture: `alpha beta gamma / second line / third line`; insert mode at the end of line 2 (`jA`)
- Keys: `":set escapetime=N\r"` (N = 1, 5, 20, 0) or `":set notimeout\r"`, then Esc ; Esc, a gap of G ms, `"[A"` (G = 0, 30, 80, 150, 300) ; command mode `":set escapetime=5\r"` then Esc
- nvi: `<Esc>` resolves after escapetime: about 110 ms (1), 510 ms (5), 2000 ms (20). With escapetime=0 or notimeout it waits for the next key, however long. In command mode the bell comes at about 500 ms (escapetime=5). Esc and `[A` up to escapetime apart are one cursor-up key (cursor up at G=80 with escapetime=1 and 5).
- govi: `<Esc>` resolves after 63-78 ms whatever escapetime or timeout say. Esc and `[A` form a cursor key only within about 50 ms. At G=80 and above, Esc leaves insert mode and `[A` gives "Usage: [[".
- Reproduced: research agent r2timing (goterm timing probe), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2/2: esc1 111/113 vs 63/64 ms, esc5 508/515 vs 63/64 ms, notimeout, arrow80 with escapetime 1 and 5)
- Notes: nvi installs the terminal's key strings as maps (cl/cl_term.c), so every `<Esc>` is a partial map match; common/key.c v_event_get times it with O_ESCAPETIME, or not at all for `notimeout` or 0 (cl_read.c `tp = NULL`). govi decodes escape sequences in tcell with a fixed timer (tcell input.go escTimeout), so the engine never sees `<Esc>` as a prefix. govi does honor escapetime for a user map whose left side starts with `<Esc>`. This is the "Left: escapetime for terminal escape sequences" part of [D151](#D151). Side effect: in `3A)<Esc>` sent in one write govi briefly flashes the showmatch (~40 ms) while tcell holds the `<Esc>`; nvi skips the flash because keys are waiting (v_txt.c:1411).
- Proposed (Fable, 2026-12-08): follow nvi in the terminal. A user on a slow link raises escapetime so that arrow keys split across packets still work; in govi such a key becomes Esc plus "[A". The escapetime=0 / notimeout result is nvi's documented timeout behavior, not a bug. Effort medium (the tcell fork's escTimeout must take the option's value, including "never"). At the default the difference is about 40 ms. GoVi.app differs: keys arrive as events, so `<Esc>` should resolve at once there.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): the tcell frontend gives the engine its key sequences (Engine.SetTermKeys), matched like maps: a lone `<Esc>` waits escapetime (less tcell's 60 ms), or with escapetime=0 / notimeout until the next key, and a split "\<Esc>[A" is still the up key. GoVi.app sets none, so `<Esc>` is taken at once. At the default escapetime a lone `<Esc>` now takes about 100 ms, as in nvi. Left: the one-write showmatch case of D371. Tests: TestTermKeysEscapeTime, TestNoTermKeysEscapeAtOnce, frontend/tcell TestTermKeysWaits, TestTermKeySeqsDecode, cmd/govi TestPtySplitCursorKey.
- Found by: research agent r2timing

<a id="D374"></a>

### D374 -- An operator whose range is empty (`d0 d^ y0 y^ c0 c^ <0 >0 !0`): nvi fails with a bell, govi does nothing silently or starts inserting [FIXED]
- Kind: behavioral
- Operation(s): `d0` `d^` `y0` `y^` `c0` `c^` `<0` `>0` `!0` (at column 0 for `0`; at the first non-blank for `^`)
- Fixture: `["a","bc","","d e","fgh ijk."]` ; `["  indented text","plain"]` (cursor opens on the first non-blank, col 2)
- Keys: `"d0"` ; `"y0P"` ; `"c0X\x1b"` ; `"c^X\x1b"` ; `"d^"` ; `"2Gd0"` ; `">0"` ; `"!0cat\r"`
- nvi: the command fails with one bell and changes nothing. `y0P` / `y^P`: the P then says "The default buffer is empty". `c0X<Esc>` / `c^X<Esc>`: the `c` fails (no insert mode), so the typed `X` and `<Esc>` run as vi commands: 3 bells in all, text unchanged on `["a",...]`; on the indented fixture `c^X<Esc>` leaves the line as " indented text" (the X deleted a blank) and 2 bells. `>0`, `<0` and `!0` fail with a bell.
- govi: no bell; `d0`, `y0`, `>0` do nothing; `y0P` pastes an empty string with no message; `c0X<Esc>` enters insert mode and gives "Xa" (`c^X<Esc>` gives "  Xindented text"); `>0` indents the line.
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (16 cases, 1 run each, final `<Esc>` followed by a 1.1 s wait)
- Notes: nvi vi/v_left.c v_zero: "The 0 command succeeded if used as a command in the first column but failed if used as a motion component in the same situation" (`v_sol` then `return (1)`); v_first: the same for `^` on the first non-blank. An historic compatibility rule, not an nvi bug. The `h` and `b` forms at column 0 already match ([D203](#D203): `dh` re-checked, same).
- Proposed (Fable, 2026-12-08): follow nvi. A stated historic rule. Note the visible consequence: `c0X<Esc>` at column 0 then runs `X` and `<Esc>` as commands, as in nvi.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): `0` as a motion from column 0 and `^` from the first non-blank fail with the bell (verbose: "Already in the first column"), also in an empty file, as nvi's v_zero/v_first. `y0P` says "The default buffer is empty", and `c0X<Esc>` runs `X` and `<Esc>` as commands. Left: with verbose govi also rings ([D416](#D416)). Test: engine/motionempty_test.go TestOperatorEmptyRangeFails. (Left part done since: matches nvi, 2026-12-29.)
- Found by: research agent r3motion

<a id="D375"></a>

### D375 -- An operator with G H L M } ' in an EMPTY file: nvi bells, govi is silent [FIXED]
- Kind: behavioral
- Operation(s): `dG` `dH` `dL` `dM` `d}` `d'a` `d_` `yG` `<G` `>G` and the like (d, y, <, > with those motions)
- Fixture: empty file
- Keys: `"dG"` ; `"dH"` ; `"dL"` ; `"dM"` ; `"d}"` ; `"maGd'a"` ; `"yGP"` ; `"<G"` ; `">G"` ; `"d_"`
- nvi: one bell for each, nothing changes (with `verbose`, "The file is empty"). `yGP`: the P then says "The default buffer is empty". `c` forms (`cGX<Esc>`) and `!G` run as historic vi allows and match govi.
- govi: no bell for `d y < >`; `yGP` pastes silently.
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (14 cases, 1 run each; `cG`, `!G`, `dd`, `x` match)
- Notes: nvi vi/vi.c:795-815 and 869-882: "If the current line is missing, i.e. the file is empty, historic vi allowed c\<motion> or !\<motion> to insert text. Otherwise fail -- most motion commands will have already failed, but some, e.g. G, succeed in empty files": `v_emsg(sp, NULL, VIM_EMPTY)` returns 1 (bell). Deliberate.
- Proposed (Fable, 2026-12-08): follow nvi. Only `c` and `!` may act on an empty file; the rest fail with VIM_EMPTY. One empty-file check in the operator dispatch. This also covers `d}` / `y}` in an empty file ([D061](#D061)).
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): in an empty file an operator other than c and ! fails with VIM_EMPTY after its motion succeeds (dG dH dL dM d} d'a yG \<G >G d_ ~G); d) rings as cs_init does. The dd/yy message is nvi's "The file is empty". Left: the verbose bell ([D416](#D416)); `` d`a `` keeps govi ([D380](#D380)). Test: TestOperatorEmptyFile. (The bell done since: matches nvi, 2026-12-29.)
- Found by: research agent r3motion

<a id="D376"></a>

### D376 -- `)` (also `d)` `y)` `c)`) on a last line that is empty or only blanks: nvi is silent, govi rings the bell [FIXED]
- Kind: cosmetic
- Operation(s): `)` `d)` `y)` `c)` with the cursor on the last line when that line is empty or whitespace-only
- Fixture: `["a. b",""]` ; `["a","",""]` ; `["x y","z."," "]` ; `["",""]`
- Keys: `"G)"` ; `"G$)"` ; `"Gd)"` ; `"Gy)P"` ; `"Gc)X\x1b"`
- nvi: no bell, no message, the cursor stays; the command quietly does nothing.
- govi: one bell and the cursor stays. For `c)X<Esc>` govi rings once more than nvi (the typed `X<Esc>` behaves the same).
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (20 cases, 1 run each: screens and cursors match, only the bell count differs)
- Notes: nvi vi/v_sentence.c:76-86: from an empty (CS_EMP) line `cs_fblank` runs to EOF and, when the position did not change, the code does `return (1)` without calling `v_eof`, so nothing is printed and no bell rings. On a last line that is not empty the bell still rings in both. Looks like an oversight in nvi (the neighboring EOF branch calls v_eof), harmless.
- Proposed (Fable, 2026-12-08): follow nvi. Only a missing bell, not a bug by the user's test; the weakest "follow" of the set (keeping govi's bell would also be defensible). Very low value.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): ) d) y) c) from an empty or blank-only last line fail without a bell; a count, or a last line with text, still rings. Left: `G$d)` from the middle of a blank last line, where nvi crashes ([D418](#D418)). Test: TestSentenceBlankLastLine.
- Found by: research agent r3motion

<a id="D377"></a>

### D377 -- `y]]` `d]]` `c]]` `>]]` with no section after the cursor: nvi cuts whole lines, govi cuts characters [FIXED]
- Kind: behavioral
- Operation(s): `y]]` `d]]` `c]]` `>]]` (and with a count that runs past the last section) when there is no later section boundary
- Fixture: `["a","bc","","d e","fgh ijk."]` ; `["a","b","\fc","d","","e","\ff","g"]`
- Keys: `"y]]P"` ; `"d99999]]"` ; `"3Gd99999]]"`
- nvi: the range goes to the end of the last line and is line mode when the start is at or before the first non-blank: `y]]P` on the 5-line fixture puts the five lines above the cursor line ("fgh ijk." then "a" as separate lines); `d99999]]` on the 8-line ^L fixture says "8 lines deleted"; `3Gd99999]]` leaves `["a","b"]`.
- govi: characterwise through the last character: `y]]P` joins the paste with the last line ("fgh ijk.a"); `d99999]]` says "7 lines deleted"; `3Gd99999]]` leaves `["a","b",""]`.
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (3 cases, 1 run each). Not reproduced on the 5-line fixture: `d]]`, `>]]`, `c]]X<Esc>` and `2Gld]]` now match.
- Notes: nvi vi/v_section.c v_sectionf: VM_LMODE is set when `m_start.cno == 0` or at or before the first non-blank (lines 86-93); `ret1:` then ends the range at the last line's last character (147-150). The same rule is why `d}` / `y}` to the end of the file is linewise ([D061](#D061), fixed for `}`); `]]` was missed. Not an nvi bug: historic rule. The ^L boundaries themselves match ([D262](#D262)).
- Proposed (Fable, 2026-12-08): follow nvi. nvi has no defect here (unlike bare `}` in D061); reuse the D061 code for `]]` as an operator target.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): with no later section, an operator with ]] from at or before the first non-blank cuts whole lines to the end of the file (y]]P, d99999]] "8 lines deleted", 3Gd99999]]). Left: a `}` line as the section end for an operator ([D417](#D417)). Test: TestSectionToEOFLinewise.
- Found by: research agent r3motion

<a id="D378"></a>

### D378 -- nvi crashes (SIGBUS) on `d(` `y(` `c(` from column 0 of an indented line [KEEP]
- Kind: behavioral (nvi bug; govi is fine)
- Operation(s): `d(` `y(` `c(`
- Fixture: `["a. b.","  c. d"]` (also a tab indent and a blank-only line before)
- Keys: `"jd("` ; `"jy("` ; `"jc(X\x1b"`
- nvi: the whole editor dies with signal 10 (SIGBUS) and the terminal is left raw. It does not crash when the line has no indent (`["a. b.","c. d"]`, `jd(`: only the data loss of [D058](#D058)(b)), when the cursor is past column 0, or for `<(` `>(` `!(` `d)` `y)`.
- govi: no crash; per the D058 decision govi keeps its result.
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (signal 10 for `jd(`, `jy(`, `jc(X<Esc>`, 2/2 at 3 s; no crash on the unindented fixture at 1.8 s)
- Notes: D058(b) taken further: v_sentenceb (vi/v_sentence.c:352) `--vp->m_start.cno` wraps below 0 as a size_t; with leading blanks the wrapped column reaches the cut-buffer code, which reads outside the line. The crash takes up to a second to show: a probe that reads the screen at once sees a live editor.
- Proposed (Fable, 2026-12-08): keep govi (nvi bug). A crash with the terminal left raw. It settles [D058](#D058) part (b): the KEEP - ASK FIRST there can become a plain KEEP.
- **Decided (user, 2026-12-08):** keep govi, as part of the [D058](#D058) decision (plain KEEP for the column-0 forms).
- Tagged [KEEP] 2026-12-09 (decided 2026-12-08, heading was untagged).
- Found by: research agent r3motion

<a id="D379"></a>

### D379 -- A count before ' or `` ` ``: nvi says "Usage: '['a-z]", govi says nothing [FIXED]
- Kind: cosmetic (message)
- Operation(s): `3'a` `3'z` `3''` `` 3`a `` `3'<` and as targets `d3'z`
- Fixture: `["a","bc","","d e","fgh ijk."]`
- Keys: `"3'z"` ; `"3''"` ; `` "G3`z" `` ; `"maG3'<"`
- nvi: the message "Usage: '['a-z]" (or `` "Usage: `[`a-z]" `` for the back-tick) and no bell. The cursor does not move. The character after the mark command is then read as a new command.
- govi: the same cursor and bells, but no message.
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (4 of 5 forms differ; `3'a` matches)
- Notes: the vikeys table has no V_CNT for ' and `` ` ``, so vi.c:638 prints the usage via `v_emsg(VIM_USAGE)` (vi/v_cmd.c:171 and 380). Fable's probe confirmed the key handling already matches (`3'aX<Esc>` appends "X" in both, `d3'zdd` leaves the same buffer), so only the message is missing.
- Proposed (Fable, 2026-12-08): follow nvi. Small: engine vi command dispatch.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): the usage message was set but cleared by the next key. As in nvi, a message now stays on the message line while the next command is only partly typed, and goes when that command ends or text input starts. This applies to every message (3'z, 3mz, `` 3`" ``). Left: after a colon error and a partial command nvi redraws the message without its period and parks the cursor on the message line. Test: TestMessageStaysWhileTyping.
- Found by: research agent r3motion

<a id="D380"></a>

### D380 -- In an empty file: search messages, and nvi does not remember the pattern [FIXED]
- Kind: behavioral
- Operation(s): `/pat` `?pat` `/^` `/$` `//` `/` then `n` `N` in an empty file; `` `a ``
- Fixture: empty file
- Keys: `"/o\rn"` ; `"?o\rN"` ; `"/\r"` ; `"//\r"` ; `"/^\r"` ; `"/$\r"` ; `` "maG`a" `` ; `"/o\r"`, then `"iab o\x1b"`, then `"0n"`
- nvi: `/o` says "File empty; nothing to search" and does not remember `o`, so the following `n` says "No previous search pattern". `/` and `//` with no previous pattern, `/^` and `/$` all say "File empty; nothing to search". After text is added, `0n` stays at (0,0) ("No previous search pattern"). `` `a `` after `ma` on an empty file says "Error: unable to retrieve line 1" (an nvi bug).
- govi: `/o` remembers the pattern, so `n` says "File empty; nothing to search"; `/` and `//` say "No previous search pattern"; `/^` and `/$` say "Search wrapped; Illegal address: the file is empty"; `` `a `` says nothing. After text is added, `0n` moves to (0,3).
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (8 cases, 1 run each; the last one changes the cursor, so this is not message-only)
- Notes: nvi's search code returns "File empty" before it stores the pattern (vi/v_search.c, common/search.c). Fable's challenge 2 asked for Kind behavioral: confirmed by the `0n` case.
- Proposed (Fable, 2026-12-08): follow nvi, except the `` `a `` case, which is keep govi (nvi bug: "Error: unable to retrieve line 1" is an internal error text). nvi answers "File empty" before it stores or looks at the pattern.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): in an empty file / ? // /^ /$ d/ and ex search addresses say "File empty; nothing to search" before looking at the pattern, which is not saved, so n says "No previous search pattern". `` `a `` keeps govi (silent). Test: TestSearchEmptyFile.
- Found by: research agent r3motion

<a id="D381"></a>

### D381 -- A bad count or buffer on an empty file: argument errors come before "Illegal address" [FIXED]
- Kind: cosmetic (message, error order)
- Operation(s): `:ya 0` `:ya 2 x` `:ya x y` `:ya "x` `:ya 1x`, and the same kind of argument errors for `:d` `:co` `:>` `:<` `:j` `:k`
- Fixture: empty file
- Keys: batch `ya 0`, `d 0`, `d x y`, `co`, `> 0`, `< 0`, `j 0`, `k` (each followed by `q!`); also in vi and Q mode for the `:ya` forms
- nvi: checks the arguments first: "Count may not be zero" (`ya 0`, `d 0`, `> 0`, `< 0`, `j 0`); "Usage: [line [,line]] ya[nk] [buffer] [count]" (the other `:ya` forms); the usage line of `d`, `co` and `k` for their bad forms.
- govi: "Illegal address: the file is empty" first. On a non-empty file all of these give the same message as nvi.
- Reproduced: research agent r3motion (goterm, batch), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (batch, 24 commands x empty and 3-line file, 1 run each; `co 0`, `t 0`, `m 0`, `d 1`, `ya`, `pu` match)
- Notes: observed order only: nvi reports the argument error before the empty-file address error. The nvi source was not traced. This answers Fable's challenge 15: the order applies to the other count/buffer commands too, so fix them together.
- Proposed (Fable, 2026-12-08): follow nvi. Check the argument-error order for every command with a count or buffer before fixing only `:ya`.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): nvi's argument parse (count, buffer, line, key, flags, leftovers) runs before address verification for # < = > @ c co d j k l ma m nu p pu t ya, so "Count may not be zero", the usage line or "x: bad line specification" comes before "Illegal address", also for :9ya 0 on a short file. Test: TestExArgErrorBeforeAddress.
- Found by: research agent r3motion

<a id="D382"></a>

### D382 -- On a whitespace-only LAST line, `w` `W` `e` `E` and the word operators act from column 0 in nvi [FIXED]
- Kind: behavioral
- Operation(s): bare `w` `W` `e` `E`; `dw` `dW` `de` `dE` `cw` `ce` `yw` `ye`
- Fixture: `["   "]` (three blanks) ; `["\t\t"]` ; `["a","   "]`; one-blank, and blank-line-not-last (`["a","   ","b"]`) fixtures agree
- Keys: `"Gw"` ; `"Gdw"` ; `"Gywp"` ; `"GceX\x1b"` ; `"Gwx"` ; `"GdE"`
- nvi: the cursor moves to column 0 with no bell on a bare w/W/e/E; `dw` / `de` / `cw` / `ce` and the W/E forms take all the blanks (the line becomes empty, `cwX` gives "X"); `ywP` yanks every blank. On `["\t\t"]` `dw` empties the line.
- govi: `w`/`W`/`e`/`E` bell and stay on the last blank; `dw` removes only the last blank; `ywP` yanks one blank; on `["\t\t"]` `dw` does nothing.
- Reproduced: research agent r3motion (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (3 of 5 fixtures x 8 forms, 1 run each; the one-blank file and the not-last-line file match)
- Notes: Fable's challenge 3 corrected the source: the rule is nvi vi/getc.c:55-57 (cs_init), which treats a whitespace-only line as empty (CS_EMP) and forces the column to 0; v_word.c fword follows from it. When the blank line is not the last line the results are those of the "empty line" family in [D003](#D003) and agree. A last-line sibling of D003.
- Proposed (Fable, 2026-12-08): follow nvi. cs_init deliberately treats a whitespace-only line as empty; only blanks are affected, so no text is lost. Confidence medium: the bare `w` landing on column 0 without a bell is odd but follows from the CS_EMP rule. Low value.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): on a blank-only last line w W e E go to column 0 without a bell (the bell only from column 0), and dw dW de dE cw ce yw ye take every blank from column 0 through the cursor; yw leaves the cursor in place. Left: the ruler on a tab ([D419](#D419)). Test: TestWordBlankLastLine.
- Found by: research agent r3motion

<a id="D383"></a>

### D383 -- `:s///c` in ex mode (batch, `-e`, `Q`): govi has no ex-mode confirm [FIXED]
- Kind: behavioral (missing feature)
- Operation(s): `:s` with the c flag when the editor is in ex mode: a script on stdin, `vi -e`, `Q` from vi
- Fixture: `f.txt` = `foo foo / foo / bar foo`
- Keys: batch stdin `%s/foo/X/gc` `y` `n` `y` `n` `%p` `wq` (one answer per line); interactive: `Q`, then `%s/foo/X/gc<CR>`, then `y<CR>` `n<CR>` ...
- nvi: ex_subst.c (the non-SC_VI branch) prints the line with the match, then a `^^^` marker line under the match and `[ynq]`, and reads a whole line; the first character is the answer (`yes` = y, an empty line = n, EOF = quit with exit 1, `q` = "Interrupted"). Batch: stdout "foo foo", "^^^[ynq]X foo", ...; file "X foo / X / bar foo", exit 0. EOF at the first prompt: exit 1, file unchanged.
- govi: no ex-mode path. Batch: the command pauses and the later input lines run as ordinary ex commands: `y` (yank, silent), `n` (`:next`: "script, 3: No more files to edit", exit 1); the file is never changed; with no answer lines it exits 0 silently. Q mode: shows "Confirm change? [n]" then a `:` prompt, and every answer line runs as a command (`:y`, `:n` -> "No more files to edit", `:yes` -> "The yes command is unknown").
- Reproduced: research agent r4excfg (goterm and batch), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (batch: 3 scripts x 2 runs; Q mode: 3 scripts)
- Notes: nvi ex/ex_subst.c lines ~600-675 (`ex_txt(sp, &tiq, 0, TXT_CR)` then `ev.e_c = tiq.cqh_first->lb[0]`). govi's own comment (engine/exsearch.go) says the c flag works through later key events (substConfirmKey), which exist only in the vi screen. Same family as [D233](#D233). Not an nvi bug.
- Proposed (Fable, 2026-12-08): follow nvi. In govi the answer lines run as ex commands and the substitution never happens, so an nvi script silently does the wrong thing. Effort medium to large: a confirm path that reads answer lines from the ex input source and handles EOF (exit 1), `q` and ^C. Do it together with [D384](#D384). GoVi.app: the vi-screen confirm works; if the app offers Q it needs the line-based form too.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): in ex mode (batch, -e, Q) :s///c prints the line and a ^ line under the match ending in "[ynq]" (8 columns in with number), and reads the answer line: first character y/q, anything else (an empty line too) no; a tty ^D is dropped. q stops with "Interrupted" (pending commands discarded first, as in nvi); in a script q or the end of the input stops the script (exit 1) with no message, or "pending commands discarded" in a :g. The undo bracket closes with the session (also Gemini G-7). ^C at the question is q (nvi hangs there). GoVi.app's Q mode takes the answer on its input line. Left: at end of input nvi drops the line being changed, govi keeps it (not visible in batch). Tests: cmd/govi TestRun_batchSubstConfirm, TestPtyExSubstConfirm; engine TestExModeSubstConfirm, TestExModeSubstConfirmUndo, TestExModeSubstConfirmKeys, TestConfirmMarker.
- Found by: research agent r4excfg

<a id="D384"></a>

### D384 -- `:g/pat/s//rep/c`: govi ignores the c flag inside `:g` [FIXED]
- Kind: behavioral
- Operation(s): `:g` (and `:v`) with an `:s` that has the c flag, in vi mode and in ex mode
- Fixture: `f.txt` = `foo foo / foo / bar foo / zzz / foo end`
- Keys: `:g/foo/s/foo/X/c<CR>` then `y` `y` `y` ; also `:g/foo/s/foo/X/gc<CR>` then `n` x4
- nvi: asks for each match: the first prompt on line 1 (`Confirm change? [n]`), each `y`/`n` moves on, the cursor ends on the last answered line. With `n` x4 the file is unchanged.
- govi: applies every substitution at once ("X foo / X / bar X / zzz / X end"), no prompt, cursor (4,0); the later `n` keys run as vi `n` ("Pattern not found").
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2 forms; staged y y y checked after each key)
- Notes: govi's own comment: "Inside a :g the body runs synchronously and cannot pause for input, so the flag is ignored there." nvi's :g runs `:s` with the same confirm code. Data-safety relevant: the user typed `c` to avoid exactly this.
- Proposed (Fable, 2026-12-08): follow nvi. Text is changed against the user's stated wish (it can be undone, but nothing tells the user it happened). Effort medium to large: engine `:g` runs its body synchronously and must be able to pause for answers; best done with [D383](#D383).
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): :g and :v with an :s///c body ask about each candidate; the :g goes on to its next line after that line's session, the rest of the body runs after the session, q stops the :g ("Interrupted"), and the :g undoes as one change. The rest of a | line ([D414](#D414)), :source files and :@ buffers also wait for the session. Left in vi: `:g/x/s//y/c|p` output is shown after the last answer (nvi shows it as it goes); `set verbose` + q in a :g shows "pending commands discarded" too. Tests: engine TestGlobalSubstConfirm, TestSubstConfirmBarRest, TestSubstConfirmSourceAt; cmd/govi TestRun_batchSubstConfirm.
- Found by: research agent r4excfg

<a id="D385"></a>

### D385 -- vi `:s///c`: the first prompt ends with a period [FIXED]
- Kind: cosmetic
- Operation(s): `:s///c` (first prompt of every confirm session) in vi
- Fixture: `f.txt` = `foo foo / foo / bar foo / zzz / foo end`
- Keys: `:%s/foo/X/gc<CR>` (look at the status row), then `y`
- nvi: `Confirm change? [n]`
- govi: `Confirm change? [n].` on the first prompt (the colon command's last message gets the [D192](#D192) period); the prompts after the first `y` / `n` have no period.
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (3 forms)
- Notes: nvi shows the prompt with vs_update (ex_subst.c), not as a message, so the D192 period rule does not apply; govi puts it through the message path (engine/exsearch.go confirmPrompt, MsgInfo).
- Proposed (Fable, 2026-12-08): follow nvi. Keep the prompt out of the message path; fix together with [D386](#D386).
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): the vi prompt is drawn on the status row from the session state, not set as a message, so the first one has no period. Test: engine TestSubstConfirmPromptRow.
- Found by: research agent r4excfg

<a id="D386"></a>

### D386 -- vi `:s///c` with a single candidate: the prompt stays on the status row after the answer [FIXED]
- Kind: cosmetic
- Operation(s): `:s///c` when only one match is offered (one match in the range, a range of one line, or a count that leaves one), answered y or n
- Fixture: `f.txt` = `foo foo / foo / bar foo / zzz / foo end`
- Keys: `:2s/foo/X/gc<CR>` `y` ; `:4,5s/foo/X/c<CR>` `y` ; `:%s/zzz/X/c<CR>` `y` ; `:%s/foo/X/gc 2<CR>` `y` ; `:2s/foo/X/gc<CR>` `n`
- nvi: the status row is empty after the answer.
- govi: the status row still shows `Confirm change? [n].`; it goes away only at the next key. (With two or more candidates the last answer clears it: matches.)
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (5 forms)
- Notes: probably the same cause as [D385](#D385): the prompt was set as the command's message and is not cleared when the session ends in the same key that started it.
- Proposed (Fable, 2026-12-08): follow nvi. A leftover "Confirm change?" after the session has ended wrongly suggests a question is still open. Same place as D385.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): the prompt goes when the session ends, also when the key that started it ends it. Left: after `:w|s/x/y/c` nvi leaves the old prompt and a stray "." on the row; govi's row is empty. Test: engine TestSubstConfirmPromptRow.
- Found by: research agent r4excfg

<a id="D387"></a>

### D387 -- cwd is HOME: govi sources the home .exrc / .nexrc twice [FIXED]
- Kind: behavioral
- Operation(s): startup files, `exrc` option, running vi in the home directory (or where the local .exrc is the same file as the home one)
- Fixture: HOME = D with D/.exrc containing `!echo exrc >> D/log` and `set exrc`, cwd D; variants: D/.nexrc only; a hard link `./.exrc` to `~/.exrc`
- Keys: start `vi f.txt`; read the log afterwards
- nvi: sources it once (log: `exrc`). ex_init.c remembers the stat of the home file and skips the local file when `st_dev` and `st_ino` match ("If the user started the historic of vi in $HOME ... we avoid this").
- govi: sources it twice (log: `exrc` `exrc`). A local copy with a different inode is sourced twice by both (matches).
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (4 variants, 1 run each)
- Notes: nvi ex/ex_init.c:218-236. Matters for non-idempotent .exrc content (`map` and `ab` are idempotent; `!cmd`, `so`, `e` are not).
- Proposed (Fable, 2026-12-08): follow nvi. The test is deliberate; running vi in the home directory with `set exrc` is common. govi startup-file code: os.SameFile on the home and local files.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): the local .nexrc/.exrc is not read when it is the home startup file (same device and inode, as nvi's ex_init.c), so starting in $HOME reads it once; a copy is still read twice, as in nvi. Also Gemini G-8. Test: engine TestStartupHomeExrcReadOnceD387.
- Found by: research agent r4excfg

<a id="D388"></a>

### D388 -- File-switching commands in EXINIT, .exrc and the other startup scripts: nvi runs them, govi ignores them [FIXED]
- Kind: behavioral
- Operation(s): `e`, `e!`, `edit`, `n`, `next`, `tag`, `so` of a file that holds `e`, and `r file` as startup-script commands (EXINIT, ~/.exrc, ./.exrc)
- Fixture: `f.txt` = `one / two`, `g.txt` = `gg1 / gg2`, tags file `foo g.txt /^gg2$/`; `vi f.txt`
- Keys / env: `EXINIT='e g.txt'` ; `'e! g.txt'` ; `'n g.txt'` ; `'edit g.txt'` ; `'tag foo'` ; `'so s.exrc'` (s.exrc = `e g.txt`) ; `'e g.txt|set ai'` ; `'e g.txt\nset ai'` ; `'r g.txt'` ; then `:args`
- nvi: all of these start on g.txt (`:args` shows `[g.txt] f.txt`); the `set ai` after the `e` is applied. `EXINIT='r g.txt'`: "EXINIT, 1: Command failed, no file read in yet." and "Press Enter to continue:".
- govi: ignores them with no message: starts on f.txt, `:args` = `[f.txt]`. `r g.txt` is accepted silently.
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (11 forms, 1 run each). `rew`, `prev`, `file`, `w`, `f` and `pwd` fail the same way in both, and `args` with arguments too.
- Notes: nvi's startup runs the ex commands before the first file is opened; `e`/`n`/`tag` change the file list that main() then uses. Related to [D183](#D183) (govi's no-file errors cover only commands that need a buffer) and [D361](#D361) (`r !cmd`). `-c 'e g.txt'` is [D357](#D357). The commands that work before a file is read are those whose handler needs no file (ex/ex_util.c:194 ex_epcheck gives "no file read in yet" for the rest); the set tested is above, the full table of ex/ex_cmd.c was not walked (Fable's challenge 7: partly answered).
- Proposed (Fable, 2026-12-08): follow nvi. govi drops these with no message, the worst outcome: the user's startup file is ignored silently. Effort medium (arglist changes before the first file is read; the no-file check for `r`). Re-run against the full command list before fixing.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): a startup :e, :e!, :edit, :ex, :n, :tag (also through :so) edits the first file; the command-line files follow it in the argument list, the file starts on its last line (centered on vi entry), and the commands after it (and later sources) run on it. :e with no name edits a temporary file. Before a file is read in, :r, :vi file, any address, and :a/:i/:pu/:=/:co/:m/:t fail with "Command failed, no file read in yet." Left: ex-only and screen commands in startup scripts, startup output, stop in EXINIT ([D426](#D426), [D427](#D427), [D428](#D428)). Tests: engine TestStartupEditsFirstFileD388, TestStartupEditsNoFileArgsD388, TestStartupEditNoNameD388, TestStartupLaterSourceHasFileD388, TestStartupNoFileMessagesD390; cmd/govi TestRun_startupEditsFirstFile.
- Found by: research agent r4excfg

<a id="D389"></a>

### D389 -- `!cmd` in EXINIT / .exrc: nvi stops with `!` and "Press Enter to continue:", govi does not [FIXED]
- Kind: behavioral
- Operation(s): `!` commands in startup scripts (EXINIT, ~/.exrc, ./.exrc)
- Fixture: any file
- Keys / env: `EXINIT='!true'`, `EXINIT='!echo hi'`, a .exrc line `!echo x >> log`
- nvi: the command runs, the terminal shows `!` at the bottom and "Press Enter to continue:"; the first key goes to the prompt.
- govi: the command runs, nothing is shown, the first key goes to vi (with `-c '!true'` both show the prompt: matches).
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2 EXINIT forms, 1 run each; `-c` matches)
- Notes: traced by Fable: nvi ex/ex_bang.c:179 writes "!\n" after every bang command, and any ex output during startup leads to the prompt. Same family as [D323](#D323), [D343](#D343), [D360](#D360), [D361](#D361).
- Proposed (Fable, 2026-12-08): follow nvi in the terminal. A .exrc with a `!` line asks for Enter at every start, exactly as nvi does. Effort small: engine bang at startup plus the existing tcell startupPause. GoVi.app differs ([D183](#D183) records that the GUI does not show startup messages).
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): a startup :! runs on the terminal and leaves ex's "!" (after any "exited with status" message, with its place) before "Press Enter to continue:". GoVi.app unchanged ([D183](#D183)). Test: engine TestStartupBangD389.
- Found by: research agent r4excfg

<a id="D390"></a>

### D390 -- Startup error text: the `Error:` prefix is in a different place; the "no file read in yet" wording differs [FIXED]
- Kind: cosmetic
- Operation(s): errors from system calls and from commands that need a file in EXINIT / .exrc
- Fixture: any file
- Keys / env: `EXINIT='so nonexist'` ; `EXINIT='map x dd\nso nonexist\nmap y yy'` ; `EXINIT='1,2d'`
- nvi: `Error: EXINIT, 1: nonexist: No such file or directory` (on line 2: `Error: EXINIT, 2: ...`); `EXINIT, 1: Command failed, no file read in yet.`
- govi: `EXINIT, 1: Error: nonexist: No such file or directory`; `EXINIT, 1: The delete command requires that a file have already been read in` (wrapped over two rows).
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (3 forms, 1 run each)
- Notes: the "Error: " prefix is msgq's M_SYSERR prefix, which nvi writes first. [D183](#D183) "Fixed" says the no-file errors fail "as in nvi": the failure matches, the wording does not.
- Proposed (Fable, 2026-12-08): follow nvi. Wording only; the user follows nvi on wording. Engine message formatting for startup sources.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): "Error: " comes before the place ("Error: EXINIT, 1: ..."), also in :so files and -c; an address before a file is read in gives "Command failed, no file read in yet."; an M_INFO message from a startup source has no place. Tests: engine TestStartupSysErrPrefixD390, TestStartupNoFileMessagesD390, TestStartupScriptNoFileYet.
- Found by: research agent r4excfg

<a id="D391"></a>

### D391 -- An unreadable .exrc: different message text [FIXED]
- Kind: cosmetic
- Operation(s): startup file that exists but cannot be opened (mode 0), `exrc` on
- Fixture: `./.exrc` (or `./.nexrc`) with mode 000, `EXINIT='set exrc'`, `vi f.txt`; 12x120
- Keys: none
- nvi: bottom row `Error: .exrc: Permission denied` (`Error: .nexrc: Permission denied`); the editor exits with status 1.
- govi: `govi: <full path>/.exrc: open <full path>/.exrc: permission denied` (a Go error text, the path twice, wrapped over several rows, program-name prefix); also exits with status 1.
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (2 forms, 1 run each)
- Notes: nvi ex_source fails with the name as given (`.exrc`) and the strerror text. A bare mode-0 .exrc is rare, but the text also shows what any open error looks like.
- Proposed (Fable, 2026-12-08): follow nvi. Both exit 1, so only the text changes; cmd/govi or engine startup-file open error.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): "Error: .exrc: Permission denied" (the home file by its path) on the ex screen, no program name, exit 1; a startup file stat cannot reach counts as absent, as in nvi's exrc_isok. Tests: engine TestStartupUnreadableExrcD391; cmd/govi TestRun_startupFailure.
- Found by: research agent r4excfg

<a id="D392"></a>

### D392 -- nvi crashes (SIGSEGV) on `cd` in a startup script [KEEP]
- Kind: behavioral (nvi bug; govi is fine)
- Operation(s): `cd` / `chdir` run from EXINIT, NEXINIT or an exrc file before the first file is read
- Fixture: `f.txt`, a directory `sub`
- Keys / env: `EXINIT='cd sub'` ; `EXINIT='chdir sub'` ; `vi f.txt` (also a .exrc line `cd sub`, and no file argument, per the addendum)
- nvi: dies with a segmentation fault at startup (blank screen, signal 11).
- govi: starts normally, `cd sub` applied. `-c 'cd sub'` does not crash in either.
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (EXINIT `cd sub` and `chdir sub`, signal 11 both times)
- Notes: traced by Fable: nvi ex/ex_cd.c begins with `F_ISSET(sp->ep, F_MODIFIED)`; before the first file is read there is no file structure, so it reads through a null pointer.
- Proposed (Fable, 2026-12-08): keep govi (nvi bug). A crash, 6 of 6 variants in the addendum.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Tagged [KEEP] 2026-12-09 (decided 2026-12-08, heading was untagged).
- Found by: research agent r4excfg

<a id="D393"></a>

### D393 -- `-t tag` on the command line, and `:tag` into another file: nvi puts the tag line on screen as it would for a new file, govi on the first row [FIXED]
- Kind: behavioral (screen placement)
- Operation(s): `vi -t tag` (found tag); `:tag` / `^]` to a tag in another file
- Fixture: `big.txt` = 30 lines `line 01` .. `line 30`; tags `big03` 3, `big15` 15, `big25` 25, `big30` 30, `bigpat` `/^line 27$/`, `bar f6.txt 4`; `f6.txt` 6 lines; 12x60 (tags file sorted)
- Keys: `vi -t big15` ; `vi -t big25` ; `vi -t big30` ; `vi -t bigpat` ; `vi -t big03` ; `vi -t bar` ; and from `vi f.txt`: `:tag big15` ; `:tag bar`
- nvi: `-t`: top line / cursor row: big03 -> 1 / row 2; big15 -> 10 / row 5; big25 -> 20 / row 5; big30 -> 25 / row 5; bigpat -> 22 / row 5; `bar` (line 4 of 6) -> top 1, cursor row 3. The tag line is centered, and not scrolled to the top when it already fits. `:tag` into another file places the line the same way (`:tag big15` -> top line 10; `:tag bar` -> top 1).
- govi: tag line on the first row (cursor row 0): big03 -> top 3; big15 -> 15; big25 -> 25; big30 -> 30; bigpat -> 27; `bar` -> top line 4, the lines above scrolled off. Same for `:tag` into another file. `:tag` inside the same file matches (`:ta big15` in big.txt).
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (-t: 6 cases, plus `-w 5` and `-c 'set nu'`; `:tag` into another file: 5 cases, new). `-c`, `-w 5` after `-t` differ the same way.
- Notes: same family as [D116](#D116) / [D172](#D172) (startup placement: nvi centers the first screen after a startup command); D172's fix covers +cmd and -c, not -t. The in-session part (`:tag` into another file) was not in the addendum; it is the same placement rule for a file just opened, and the 30-line file shows the same top line as `-t`.
- Proposed (Fable, 2026-12-08): follow nvi (for `-t`). The same rule as D172's fix; run the `-t` jump before the first-screen placement. The lines above the tag are scrolled off in govi even when the whole file fits. Include `:tag` / `^]` into another file (found at the re-check; not seen by Fable).
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): a tag jump into another file (-t, :tag, ^], :Ta) centers the tag line (nvi ex_tag_first / ex_tag_nswitch SC_SCR_CENTER); -c after -t runs on the tag line, and ex -t starts there. Left: how -c output is shown after -t ([D411](#D411)). Tests: engine TestStartupTagCentersLine, TestStartupTagThenCmd, TestTagIntoOtherFileCenters.
- Found by: research agent r4excfg

<a id="D394"></a>

### D394 -- A one-line message exactly as wide as the screen fits in nvi, wraps into an overlay in govi [FIXED]
- Kind: cosmetic (message wrapping boundary)
- Operation(s): any status-row message whose text is exactly `cols` characters: `:set x?` output and a plain error message
- Fixture: `:set tags=<N a's>` then `:set tags?` (output `tags="aaa..."` is 6+N+1 characters; N = 53 at 12x60, N = 73 at 24x80); `:tag <44 a's>` (message `aaaa: tag not found.`, 60 characters)
- Keys: `:set tags=<v><CR>` `:set tags?<CR>` ; `:tag aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa<CR>`
- nvi: 60/60 and 80/80: the whole message on the status row, no prompt. One character more (61, 81): the `+=+=+` overlay with the text cut to `cols` characters (the closing `"` is lost) and "Press any key to continue [: to enter more ex commands]:".
- govi: at exactly `cols` already uses the overlay: the text wrapped at `cols-1` with the last character alone on the next row, and "Press any key to continue:"; at `cols`+1 it wraps and shows the `"`.
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (both paths: ex output at 12x60 and 24x80, plain error message at 12x60; the `cols`-1 cases match; `cols`+1: the lost `"` seen in nvi at 24x80)
- Notes: Fable's challenge 4 asked to test the two paths separately: both show the same boundary (an ex output line and a plain `msgq` error). nvi's fit test accepts len == cols (vs_msg.c:343 sets `maxcols = sp->cols - 1`, which does not obviously agree: not traced). The dropped last character at cols+1 looks like an nvi bug (not for copying).
- Proposed (Fable, 2026-12-08): follow nvi when the text is exactly `cols` wide (one row, no prompt); keep govi (nvi bug) for the character nvi drops at `cols`+1. An extra "Press any key" prompt for a line that fits is a real nuisance. msgarea.go is a port of vs_msg; confidence low to medium until traced.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): what a colon command leaves on the status row is no longer split again at cols-1, so ex output and an ex message exactly cols wide stay on one row with no prompt; vi messages still split at cols-1. The character nvi drops at cols+1 is kept (nvi bug). Test: engine/exoutwidth_test.go TestColonLineExactWidth.
- Found by: research agent r4excfg

<a id="D395"></a>

### D395 -- `:Ta tag` then `:tagpop` in the new screen: nvi returns to line 1, govi to the line where `:Ta` was typed [KEEP]
- Kind: behavioral
- Operation(s): `:Tag` (new screen) + `:tagpop`
- Fixture: sorted tags (`bar f.txt /^bar here$/`, `foo g.txt /^foo in g$/`), `g.txt` = `g1 / foo in g / g3 / g4 / g5`, `f.txt` = `bar here / two / three`
- Keys: `:ta foo<CR>` (lands on g.txt line 2) `:Ta bar<CR>` `:tagp<CR>`
- nvi: the new screen goes back to g.txt with the cursor on line 1 (screen cursor (6,0), top line `g1`).
- govi: g.txt line 2 (top line `foo in g`).
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (1 run). A second fixture where the tag target is in the SAME file (`foo` and `bar` both in f.txt) matches in both editors, and so does `:ta bar` (no new screen) then `:tagp`.
- Notes: [D125](#D125) fixed the pop itself; the origin line differs. nvi ex/ex_tag.c tagq_push saves the old screen's lno/cno in rtqp, but when the new screen has copied the tag stack (ex_tag_copy) rtqp is the existing head queue, so the saved origin may land on the previous tag's entry; not traced to a conclusion (Fable's challenge 6: the same-file fixture is the second fixture asked for, and it matches). The `:ta foo` jump itself also differs in placement ([D393](#D393)).
- Proposed (Fable, 2026-12-08): needs the user: after `:Ta` in a new screen, should `:tagpop` return to line 1 as nvi does, or to the line the user was on? Recommendation: decide after the source is traced; if no intent is found, keep govi. nvi's result looks like a side effect of how the new screen is set up, but there is no crash, no loss and no source comment, so it does not meet the "clearly a bug" test; it does lose the user's place.
- **Decided (user, 2026-12-08):** trace nvi's source first; if nvi's code shows no intent to return to line 1, keep govi (return to the line where `:Ta` was typed).
- Kept (2026-12-08, user: trace first): nvi's line 1 is a bug. tag_pop (ex/ex_tag.c:440-443) sets FR_CURSORSET on the file being left (sp->frp), not on tp->frp, so the saved line survives only when no other screen has the file open (exf.c file_end). govi returns to the :Ta line, now centered like nvi's FR_CURSORSET return. Test: engine TestTaPopReturnsToOrigin.
- Found by: research agent r4excfg

<a id="D396"></a>

### D396 -- Tag address forms: `/pat/;/pat2/` and `$` [FIXED]
- Kind: behavioral
- Operation(s): `:tag` (and `-t`, `^]`) with a tags-file address that is more than `N` or `/pat/` or `?pat?`
- Fixture: `g.txt` = `g1 / g2 func2 / g3 funcx / g4 fun / g5`; tags lines `fun<TAB>g.txt<TAB>/^g4 fun$/;/g5/` and `func<TAB>f.txt<TAB>$`
- Keys: `:tag fun<CR>` ; `:tag func<CR>` ; also with `:set ic`
- nvi: `fun` jumps to line 4 silently (cursor (3,0)); `func` -> "No previous search pattern; func: search pattern not found."
- govi: `fun` -> overlay "fun: search pattern not found." + "Press any key to continue:"; `func` -> no message, the cursor stays at (0,0).
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (3 cases). The universal-ctags form `/pat/;"<TAB>kind` also finds the tag in govi (the screen differs only by the placement of [D393](#D393)).
- Notes: traced by Fable: nvi ex/ex_tag.c:949 calls f_search with SEARCH_PARSE, which reads one delimited pattern and ignores the rest, so `/pat/;/pat2/` jumps to the first pattern, and `$` is read as a delimiter with an empty pattern. Only the exotic forms; the common ctags forms match.
- Proposed (Fable, 2026-12-08): follow nvi. govi fails a tag nvi finds. Confidence high for `/pat/;/pat2/`, medium for the exact `$` message. Engine tag address parsing.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): tag addresses are read like f_search SEARCH_PARSE: any first character is the delimiter, text after the closing delimiter is ignored, and "$" or "//" use the last search pattern ("No previous search pattern; tag: search pattern not found" with none). Left: govi strips ctags `;"` fields before the cheap fallback cuts at the last "(", nvi does not (not probed). Tests: engine TestTagAddressForms, TestTagParsePattern.
- Found by: research agent r4excfg

<a id="D397"></a>

### D397 -- A tag jump sets the last search pattern: nvi `n` / `N` repeat it, govi does not [FIXED]
- Kind: behavioral
- Operation(s): `n`, `N` after `:tag`, `^]` or `-t`
- Fixture: `f.txt` = `alpha / void foo(int a, int b) / x = a*b; / cost $5 (net) / tail`; tags `foo<TAB>f.txt<TAB>/^void foo(int a)$/` (found by nvi's "cheap fallback" `^void foo`)
- Keys: `:tag foo<CR>` then `n` ; the same with `N` ; `/zzz<CR>` (not found), `:tag foo<CR>`, `n` ; `:tag foo<CR>`, `gg`, `n`
- nvi: after the jump `n` (and `N`) searches for the tag's pattern: "Search wrapped", the cursor stays on line 2. In the third form `n` also uses the tag's pattern instead of `zzz`.
- govi: `n` / `N` give "Pattern not found".
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (4 forms)
- Notes: nvi ex/ex_tag.c ctag_search: f_search records the pattern as the last RE; the comment says "Historically, tags set the search direction if it wasn't already set" (`sp->searchdir = FORWARD`).
- Proposed (Fable, 2026-12-08): follow nvi. Deliberate historic behavior; `n` after a tag jump is an nvi habit. Engine tag jump: store the pattern and direction.
- **Decided (user, 2026-12-08):** follow the proposal above.
- Fixed (2026-12-08): the tag's pattern (the fallback's when that matched) becomes the last search pattern even when not found; a found tag leaves an existing search direction alone; after a failed first tag search n/N say "No previous search pattern". Left: nvi reuses the tag's compiled pattern, so n ignores ignorecase/extended until one is set again; govi recompiles (source reading only). Test: engine TestTagSetsSearchPattern.
- Found by: research agent r4excfg

<a id="D398"></a>

### D398 -- lisp: nvi's "The lisp option is not implemented." message is not given by govi [FIXED]
- Kind: cosmetic (message; the option is accepted and stored by both)
- Operation(s): `:set lisp`, `:set nolisp`, `lisp` in EXINIT / a startup file / `-c`, `ex -l`
- Fixture: any file
- Keys / env: `:set lisp<CR>`, `:set nolisp<CR>`, `:set lisp ai<CR>`; `EXINIT='set lisp'`, `EXINIT='set ai lisp sw=2'`; `-c 'set lisp'`
- nvi: the status row says `The lisp option is not implemented.` for set AND for nolisp, and the word after it is still processed (`set lisp ai` sets both). EXINIT: `EXINIT, 1: The lisp option is not implemented` and "Press Enter to continue:" (the rest of EXINIT still runs). `-c`: `-c option, 1: The lisp option is not implemented` and the prompt. `ex -l` (with another startup message): the text above the other message.
- govi: silent in all of these; the stored values match (`:set lisp?`, `:set`, `:mkexrc`, the option survives `:e`). `vi -l f.txt` alone is silent in both.
- Reproduced: research agent r4excfg (goterm), 2026-12-08; re-checked at HEAD 27ed928 by catmerge (`:set lisp` sequence, EXINIT x2, `-c`, `-l`; `-e -l` not re-run)
- Notes: no lisp behavior differs (autoindent, `( )`, showmatch, `]]`: addendum). [D139](#D139) / [D247](#D247) are [OUT OF SCOPE (lisp)] and record that copying the messages was "never decided: ask".
- Proposed (Fable, 2026-12-08): needs the user: should govi print nvi's "The lisp option is not implemented."? Recommendation: yes; the statement is equally true of govi, the option's behavior already matches, and the user follows nvi on messages. Note the effect: `set lisp` in EXINIT then gives a Press Enter prompt at every start, as in nvi.
- **Decided (user, 2026-12-08):** follow nvi: print "The lisp option is not implemented." when lisp is set, as nvi does.
- Fixed (2026-12-08): any change of lisp says "The lisp option is not implemented" without failing the :set: on the status row, in ex, as "EXINIT, 1: ..." / "\<file>, N: ..." / "-c option, 1: ..." with the Press Enter prompt at startup; ex -l prints it before the file status, vi -l does not. Tests: engine TestLispMessageD398, TestLispArgD398; cmd/govi TestRun_lispFlagMessage.
- Found by: research agent r4excfg

<a id="D399"></a>

### D399 -- An empty NEXINIT or EXINIT counts as set in nvi: it suppresses the other variable and the home startup files [FIXED]
- Kind: behavioral
- Operation(s): startup with `NEXINIT=""` or `EXINIT=""` in the environment
- Fixture: `f.txt`; `~/.nexrc` = `set sw=2`
- Keys / env: `EXINIT=""` ; `NEXINIT=""` ; `NEXINIT=""` with `EXINIT="set ai"` ; then `:set ai? sw?`
- nvi: `shiftwidth=8` (the home .nexrc is not read) and `noautoindent` (EXINIT is not read after an empty NEXINIT).
- govi: `shiftwidth=2` for either empty variable (the home file is read); with `NEXINIT=""` and `EXINIT="set ai"` it runs the EXINIT (`autoindent`).
- Reproduced: catmerge (goterm), 2026-12-08, at HEAD 27ed928 (3 cases, 1 run each; an unset variable matches)
- Notes: found while answering Fable's challenge 11 (r1term's "NEXINIT, 1: " prefix side note, which did not reproduce in Q mode). nvi ex/ex_init.c:185-209: `if ((p = getenv("NEXINIT")) != NULL) ... else if ((p = getenv("EXINIT")) != NULL) ... else if HOME`: a set but empty variable still counts. govi treats an empty value as unset. Not an nvi bug.
- Proposed (catmerge, not yet reviewed by Fable): follow nvi. Treat a variable that is set to the empty string as set (os.LookupEnv); it is the documented way to turn the startup files off.
- **Decided (user, 2026-12-08):** follow nvi: a NEXINIT or EXINIT that exists with an empty value counts as set (nvi ex/ex_init.c:185 tests getenv() != NULL), so it suppresses EXINIT and the home startup files.
- Fixed (2026-12-08): a NEXINIT or EXINIT set to "" counts as set (os.LookupEnv). Test: engine TestStartupEmptyInitVarD399.
- Found by: catmerge (re-check of Fable's challenge 11)

<a id="D400"></a>

### D400 -- `:g` is quadratic in the number of matched lines [FIXED]
- Kind: performance
- Operation(s): `:g` / `:v` whose body inserts or deletes lines
- Fixture: 20000 / 40000 / 80000 lines of `x`
- Keys: batch `g/./d` then `q!`; also `g/./t.`
- nvi: 0.06 / 0.08 / 0.12 s; it marks each matched line in its line record (ex/ex_global.c).
- govi: 0.38 / 1.36 / 5.49 s; every line insert or delete walked the whole `:g` match list.
- Reproduced: Gemini code review (G-33), re-run by the main session, 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): the match list shifts lazily (gLines, a Fenwick tree over the matches, engine/glines.go), so each line edit costs O(log^2 n). Results unchanged (21 `:g` bodies compared with the old code); 80000 lines take 0.12 s. Tests: TestGLinesMatchesSliceModel, TestGlobalLinearTime, BenchmarkGlobalDelete.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-33)

<a id="D401"></a>

### D401 -- `:0s/pat/rep/ count`: the range from address 0 [FIXED]
- Kind: behavioral
- Operation(s): `:s` with a count, from address 0 or with a count of 0
- Fixture: `a1` `a2` `a3` `a4`
- Keys: batch `0s/a/Z/ 1` ; `0s/a/Z/ 0` ; `1s/a/Z/ 0` ; `0s/a/Z/ 2`
- nvi: addr2 = addr2+count-1, and the last line when that line does not exist (line 0 does not); the loop starts at line 1 (ex/ex_subst.c:418-431, 493). So `0s 1`, `0s 0` and `1s 0` change every line; `0s 2` changes line 1.
- govi: `0s 1`, `0s 0` and `1s 0` said "No match found"; `0s 2` changed line 1.
- Reproduced: Gemini code review (G-10), re-run by the main session, 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs, matched to nvi): nvi's rule as above; a count past the last line is clamped before the sum. Left: nvi's 32-bit wrap of a count of 2^32 or more ([D403](#D403)). Tests: TestExSubstCountFromZero.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-10)

<a id="D402"></a>

### D402 -- `:s` count followed directly by a flag [KEEP]
- Kind: behavioral
- Operation(s): `:s` with a count followed by a character
- Fixture: `aa1` `a2`
- Keys: batch `1s/a/Z/ 1p` ; `1s/a/Z/ 1g` ; `1s/a/Z/ 1x`
- nvi: the flags loop's `++s` skips the character right after the digits (ex_subst.c "Loop increment correction" covers only the end of the string): `1p` prints nothing, `1g` is not global ("Za1"), `1x` is accepted silently. With a blank between (`1 p`) the flag works.
- govi: `1p` prints "Za1", `1g` gives "ZZ1", `1x` is a usage error.
- Reproduced: gperf fix agent, 2026-12-08
- Notes: likely an nvi bug; govi's reading looks like the intended one.
- **Decided (user, 2026-12-09):** keep govi (nvi bug: the flag after a count is skipped).
- Found by: gperf fix agent

<a id="D403"></a>

### D403 -- `:s` count of 2^32 or more [KEEP]
- Kind: behavioral
- Operation(s): `:s` with a huge count
- Fixture: `a1` `a2` `a3` `a4`
- Keys: batch `2s/a/Z/ 4294967296`
- nvi: "No match found": addr2 wraps to line 1 in its 32-bit recno_t.
- govi: changes lines 2-4.
- Reproduced: gperf fix agent, 2026-12-08
- Notes: an nvi overflow bug.
- **Decided (user, 2026-12-09):** keep govi (nvi bug: 32-bit wrap).
- Found by: gperf fix agent

<a id="D404"></a>

### D404 -- A failed write is ignored and replaces the file with a truncated one [FIXED]
- Kind: behavioral (data loss)
- Operation(s): `:w`, `:wq`, `:w file`, `:w >> file`, range writes, when the write fails (disk full, file-size limit, I/O error)
- Fixture: a 2000-byte file
- Keys: `ulimit -f 1`; batch `1s/A/B/` then `wq`
- nvi: "Error: script, 2: f.txt: File too large" and "f.txt: WARNING: FILE TRUNCATED", exit 1; nvi writes in place, so the file is left at 512 bytes (with SIGXFSZ not ignored nvi is killed, exit 153). The buffer stays modified (ex/ex_write.c ex_writefp, common/exf.c file_write).
- govi: no message, exit 0; the truncated temp file was renamed over the file, modified was cleared and the recovery file deleted.
- Reproduced: Gemini code review (G-1), re-run by the main session, 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): writes go through a 64 KiB buffer (also Gemini G-34, two unbuffered syscalls per line before); every write, flush, fsync (regular files only, as nvi) and close is checked. A failure reports nvi's "Error: name: \<strerror>", removes the temp file so the old file stays whole (nvi's truncation is not copied), keeps the buffer modified and the recovery file, and `:wq` does not quit. The in-place fallback (iOS) adds nvi's "WARNING: FILE TRUNCATED" when it did truncate. Left: in the terminal the emergency signal handler still kills govi on SIGXFSZ ([D406](#D406)); filters ignore write errors on the child's stdin. Tests: engine/writefail_test.go TestWriteFailUnderFileSizeLimit, TestWriteAppendDevNull, TestWriteLargeBufferExact; cmd/govi/batchwrite_test.go TestRun_exBatchWriteFail.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-1, G-34)

<a id="D405"></a>

### D405 -- A batch script line over 64 KiB ends the script silently [FIXED]
- Kind: behavioral
- Operation(s): `-e -s` / `-s` scripts on stdin
- Fixture: `start`
- Keys: script `a`, a 70,000-byte line, `.`, `wq`
- nvi: appends the line and writes it; exit 0, 70007 bytes.
- govi: the line and everything after it were dropped; exit 0, file unchanged.
- Reproduced: Gemini code review (G-13), re-run by the main session, 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): batch lines are read whole, any length; a failed read says "Error: input: \<reason>" and exits 1 (nvi cl_read M_SYSERR "input"). Tests: cmd/govi/batchwrite_test.go TestRun_exBatchLongLine, TestRun_exBatchReadError.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-13)

<a id="D406"></a>

### D406 -- SIGXFSZ ignored by the parent: the terminal editor dies instead of reporting the write error [FIXED]
- Kind: behavioral
- Operation(s): a write past the file-size limit in vi mode in the terminal
- Fixture: a 2000-byte file
- Keys: `ulimit -f 1; trap '' XFSZ; vi f.txt`, then `:w! g2`
- nvi: "g2: WARNING: FILE TRUNCATED." with the continue prompt; the editor keeps running (without the trap nvi is killed too).
- govi: the screen is cleared, "Filesize limit exceeded", exit 153 with no preserve: the C emergency handler in frontend/tcell/emergency_unix.go replaces the inherited SIG_IGN.
- Reproduced: gwrite fix agent, 2026-12-08
- Notes: part of Gemini G-15 (the emergency handler); if SIGXFSZ is not caught there, the checked write path of [D404](#D404) reports EFBIG.
- Fixed (2026-12-08, with [D422](#D422)): the emergency handler no longer catches SIGXFSZ; the Go runtime ignores it, so the write fails with EFBIG and govi says "Error: g2: File too large." and keeps running, with the old file kept. Without the trap nvi is killed (exit 153); govi reports the error in both cases (keep govi: losing the session is an nvi defect). Checked in goterm under `ulimit -f 1`.
- Found by: gwrite fix agent

<a id="D407"></a>

### D407 -- Split screens share one recovery file and one lock [FIXED]
- Kind: behavioral (data loss)
- Operation(s): `:E` / `:vs` split screens with unsaved changes; `:w` / `:e` in one of them
- Fixture: `a.txt`, `b.txt`
- Keys: `x` in a.txt, `:E b.txt`, `x`, `:w`
- nvi: a.txt's recovery file and lock stay; b.txt is locked when `:E` reads it; `:E` puts the cursor on line 1's first nonblank (EXF holds rcv_path and the lock fd per file; common/exf.c file_init, file_end).
- govi: a.txt's recovery file was deleted and its lock dropped; edits in b.txt overwrote a's recovery file; b.txt was never locked; the cursor started at column 0.
- Reproduced: Gemini code review (G-3), re-run by the main session (goterm), 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): recovery and lock state are per file and dropped only when the last screen leaves the file; split screens take the lock and place the cursor as nvi does. The govi-only open-time recovery check ([D352](#D352)) did not run for a file opened in a new screen; it does since 2026-12-27. Tests: engine/recsplit_test.go TestSplitWriteKeepsOtherRecovery, TestSplitEditKeepsOtherRecovery, TestSplitQuitRemovesOnlyItsRecovery, TestSplitSyncKeepsFilesApart, TestSplitNewScreenHomeCursor; engine/recsplit_unix_test.go TestSplitLocksPerFile, TestSplitLockedFileReadonly.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-3)

<a id="D408"></a>

### D408 -- `:recover <path>` deletes the file it names [FIXED]
- Kind: behavioral (data loss)
- Operation(s): `:recover` / `:recover!` with a path (a govi extension, [D353](#D353))
- Fixture: a file outside recdir that starts with a govi recovery header; or a `:preserve` snapshot
- Keys: `:recover! /dir/victim.txt`, then `:q!` or `:w`
- nvi: accepts only a name, never a path ("No files named ..."); nothing is deleted.
- govi: recovered the file, then deleted it on `:q!` or `:w`, including a `:preserve` snapshot.
- Reproduced: Gemini code review (G-21), re-run by the main session, 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): a recovered file becomes the buffer's recovery file only when it is in recdir, is not a `:preserve` snapshot made this session, and is not another open file's recovery file; otherwise it is only read, and the text gets a new recovery file. Tests: TestRecoverPathOutsideRecdirKept, TestRecoverPreserveSnapshotKept, TestRecoverRecdirFileTakenOver, TestRecoverOwnRecoveryFile.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-21)

<a id="D409"></a>

### D409 -- ^V or ^Q alone in command mode [FIXED]
- Kind: cosmetic
- Operation(s): ^V / ^Q as a vi command
- Fixture: any file
- Keys: `"\x16"` ; `"\x11"` (with `stty -ixon`)
- nvi: no message; the next key is quoted and runs as a command (vi/vi.c:1204).
- govi: "^V isn't a vi command" (or "^Q ..."); the next key also runs.
- Reproduced: keysdisp fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): ^V and ^Q are skipped wherever a vi command key is read (nvi v_key K_VLNEXT): no message, and the next key runs as a command, count digit or motion (2^Vx, d^Vl); ^V\<esc> is a lone `<escape>`. Left: ^V then ^C still says "Interrupted", as the local nvi does (its quoting is at the tty). Test: engine/keysdisp_test.go TestCtrlVInCommandMode.
- Found by: keysdisp fix agent

<a id="D410"></a>

### D410 -- Text-input messages with verbose are not erased by the next key [FIXED]
- Kind: cosmetic
- Operation(s): `verbose` messages during text input
- Fixture: `abc`
- Keys: `":set verbose\r"`, `"A\x15\x15"`, then `"x"`
- nvi: "No more characters to erase" goes away at the next key.
- govi: the message stays.
- Reproduced: keysdisp fix agent, 2026-12-08
- Notes: the insMsg field added for [D371](#D371) handles this for showmatch; setting it in eraseBell would fix it.
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): eraseBell sets insMsg, so "No more characters to erase", "Already at the beginning of the insert" and "Illegal character; quote to enter" go at the next key. Test: engine/keysdisp_test.go TestTextInputVerboseMessageGoes.
- Found by: keysdisp fix agent

<a id="D411"></a>

### D411 -- `-t tag` with `-c cmd`: where the command's output goes [FIXED (vi mode)] [KEEP (ex mode)]
- Kind: cosmetic
- Operation(s): `-c` together with `-t`
- Fixture: a tags file and a 30-line file
- Keys: `vi -c p -t big15` ; `vi -c zzz -t big15` ; `vi -c 's/line/LINE/' -t big15` ; `ex -s -c 's/line/LINE/' -t big15`
- nvi: in vi mode -c runs as a vi colon command after the jump: output ("line 15") and errors ("-c option, 1: The zzz command is unknown.") go on the status row, with no "Press Enter" and no file status line. In ex mode the -c command is dropped (likely an nvi bug).
- govi: runs -c on the tag line on the startup ex screen: the output or error, then "Press Enter to continue:"; the vi status row keeps the file line. Ex mode runs the command.
- Reproduced: tags fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi in vi mode (the -c command runs after the jump as a colon command, output on the status row); keep govi in ex mode (nvi drops the command).
- Fixed (2026-12-09, user: follow nvi in vi mode, keep govi in ex mode): in vi the `-c` command runs after the `-t` jump as a colon command (nvi's file_cinit queues it); output and errors ("-c option, 1: ... .") go on the status row with no prompt and no file status line, and `''` goes to the last line as in nvi. Ex mode still runs the command on the tag line. Left: [D478](#D478). Tests: engine/startupout_test.go TestStartupColonAfterTagD411; cmd/govi/startupout_test.go TestRun_commandAfterTagD411.
- Found by: tags fix agent

<a id="D412"></a>

### D412 -- A relative `shell` name [KEEP]
- Kind: behavioral
- Operation(s): `:set shell=sh`, then `:!cmd`
- Fixture: any file
- Keys: batch `set shell=sh`, `!echo hi`, `1p`
- nvi: "Error: script, 2: execl: sh: No such file or directory", then "script, 2: echo hi: exited with status 127": execl does not search PATH.
- govi: prints "hi": Go's exec.Command finds /bin/sh through PATH.
- Reproduced: shellsusp fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** keep govi (PATH search); no nvi user depends on the failure.
- Found by: shellsusp fix agent

<a id="D413"></a>

### D413 -- A filter with a missing shell [KEEP (buffer)] [FIXED]
- Kind: behavioral
- Operation(s): `!` filter with `shell` naming a missing program
- Fixture: `line one`, `line two`
- Keys: batch `set shell=/no/such/sh`, `1!tr a-z A-Z`, `%p`
- nvi: line 1 is replaced by the empty output (deleted); `%p` prints "line two". The status-127 line comes before the execl line.
- govi: the buffer is unchanged; `%p` prints both lines; the two messages come in nvi's `:!` order.
- Reproduced: shellsusp fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** keep govi's buffer (nvi loses the lines); follow nvi's message order.
- Fixed (2026-12-09, user: keep govi's buffer, follow nvi's message order): a filter whose shell cannot be started reports the status-127 line before the execl line, as nvi's ex_filter does, and leaves the lines in place (nvi loses the filtered lines). `:!` and `:sh` keep execl then status ([D364](#D364)). Test: engine/shellsusp_test.go TestFilterMissingShellD413.
- Found by: shellsusp fix agent

<a id="D414"></a>

### D414 -- `:s///c|cmd`: the commands after it ran before the answers [FIXED]
- Kind: behavioral
- Operation(s): `:s` with the c flag followed by `|`
- Fixture: lines with `zzz`
- Keys: `:%s/zzz/Y/c|s/Y/W/<CR>` then `y`
- nvi: asks first; after y the line is "W" (nvi waits for the answers inside the :s).
- govi: ran `s/Y/W/` at once ("Confirm change? [n]; No match found."), leaving "Y".
- Reproduced: subconf fix agent, 2026-12-08
- Fixed (2026-12-08, with [D384](#D384)): the rest of the line runs after the session. Test: TestSubstConfirmBarRest.
- Found by: subconf fix agent

<a id="D415"></a>

### D415 -- `:@` runs a multi-line buffer's lines in reverse order in nvi [KEEP]
- Kind: behavioral
- Operation(s): `:@x` with a buffer of several ex lines
- Fixture: `foo foo`
- Keys: buffer a = `%s/foo/Y/c` and `1s/$/!/`, then `:@a<CR>`
- nvi: runs `1s/$/!/` first (line 1 is "foo foo!" before the first question): ex_at.c copies the buffer's lines starting from the last one.
- govi: runs the lines in buffer order.
- Reproduced: subconf fix agent, 2026-12-08
- Notes: likely an nvi bug.
- **Decided (user, 2026-12-09):** keep govi (nvi bug: lines run bottom first).
- Found by: subconf fix agent

<a id="D416"></a>

### D416 -- With verbose, a failed motion rings the bell as well as showing the message [FIXED]
- Kind: cosmetic
- Operation(s): failed motions and operators with `verbose` set
- Fixture: `abc`; an empty file
- Keys: `":set verbose\rh"` ; `"dh"` ; `"dk"` ; `"d|"` ; `"d0"` ; empty file `"dG"`
- nvi: the message (e.g. "Already in the first column") and no bell: with verbose M_BERR becomes M_ERR.
- govi: the same message and one bell (applyMotionOrOp and the dd path always ring).
- Reproduced: motion fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi (recheck after [D465](#D465)).
- Fixed (2026-12-09, user: follow nvi): already fixed by the [D465](#D465) merge (bbe37e4); rechecked h, dh, dk, d|, d0, empty-file dG, dd, 3dd, dj, yk, ch, $dl, Gj: the message with no bell. Test: engine/keysdisp_test.go TestFailedMotionVerboseNoBell.
- Found by: motion fix agent

<a id="D417"></a>

### D417 -- `]]` as an operator target stops at a `}` line in nvi [FIXED]
- Kind: behavioral
- Operation(s): `d]]` with a line starting with `}` below
- Fixture: `["a","bc","}","d e"]` ; `["ab","bc","}","d e"]`
- Keys: `"d]]"` ; `"ld]]"`
- nvi: `["d e"]` ; `["a","d e"]` (v_section.c: ISMOTION && p[0]=='}' -> adjust2: the `}` line ends the range and is included).
- govi: `[""]` ; `["a"]` (cuts to the end of the file).
- Reproduced: motion fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): as an operator target `]]` also stops at a line starting with `}`, and the range runs through it: whole lines from at or before the first nonblank, else characterwise through the `}`; a `{` on the last line ends the range before it. Bare `]]` is unchanged. Test: engine/sectionbrace_test.go TestSectionBraceStopsOperator.
- Found by: motion fix agent

<a id="D418"></a>

### D418 -- nvi crashes on `d)` `y)` `c)` from the middle of a blank-only last line [KEEP]
- Kind: behavioral
- Operation(s): `)` as an operator target
- Fixture: `["x y","   "]`
- Keys: `"G$d)"` ; `"G$y)P"` ; `"G$c)X\x1b"`
- nvi: the editor dies; the screen is left frozen. `--vp->m_stop.cno` wraps from column 0 in v_sentencef.
- govi: no crash; `G$d)` deletes the whole last line, leaving `["x y"]`.
- Reproduced: motion fix agent, 2026-12-08
- Notes: a sibling of [D378](#D378).
- **Decided (user, 2026-12-09):** keep govi (nvi crashes).
- Found by: motion fix agent

<a id="D419"></a>

### D419 -- The ruler column for a cursor on a tab [FIXED]
- Kind: cosmetic
- Operation(s): `ruler` with the cursor on a tab
- Fixture: `["\tx"]` ; `["a\tx"]`
- Keys: `":set ruler\r0"` ; `":set ruler\rl"`
- nvi: "1,8" ; "1,8" (the screen column of the cursor, at the tab's end).
- govi: "1,1" ; "1,2". The cursor is drawn in the same cell in both.
- Reproduced: motion fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): the ruler and the split modeline show the column the cursor is drawn in (nvi vs_column), "1,8" on a leading tab, the tab's first column in text input; on a wide character the cursor's cell (not compared: the local nvi shows bytes). Test: engine/keysdisp_test.go TestRulerTabColumn.
- Found by: motion fix agent

<a id="D420"></a>

### D420 -- File-name completion crashes when the longest name rounds up to the screen width [FIXED]
- Kind: behavioral (crash)
- Operation(s): `filec` completion listing on the colon line
- Fixture: files `aaaaaaaaaaaaaaaaaaa1`, `aaaaaaaaaaaaaaaaaaa2`; a 24-column screen
- Keys: `:e a<Tab><Tab>`
- nvi: the same arithmetic in vi/v_txt.c txt_fc_col divides by zero (SIGFPE on x86; on arm64 a divider and an empty list); nvi's filec is off by default.
- govi: panic, integer divide by zero (filec is on by default).
- Reproduced: Gemini code review (G-4), re-run by the main session (goterm), 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): the list goes one name per row there. nvi's divide by zero is not copied. Test: engine/filecomplete_test.go TestColonFileCompleteColwidthEqualsCols.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-4)

<a id="D421"></a>

### D421 -- A tab wider than 127 columns is drawn as width 0 [FIXED]
- Kind: behavioral
- Operation(s): `tabstop` of 128 or more
- Fixture: `\thello`; a 220-column screen
- Keys: `:set ts=200\r`
- nvi: `hello` at column 200 (tabstop has no upper limit, common/options.c).
- govi: `hello` at column 0: the width overflowed an int8.
- Reproduced: Gemini code review (G-5), re-run by the main session (goterm), 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): display widths are int32; a tab is cut at the right margin on the screen and is the whole tabstop elsewhere, as in nvi. Test: engine/displaywidth_test.go TestWideTabWidth.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-5)

<a id="D422"></a>

### D422 -- The crash handler replaced the Go runtime's fault handling; no build without cgo [FIXED]
- Kind: robustness (not an nvi divergence)
- Operation(s): any panic in vi mode; building with CGO_ENABLED=0 or for Linux
- Fixture: n/a
- Keys: n/a
- nvi: n/a
- govi: a C sigaction handler for SIGSEGV, SIGBUS, SIGFPE, SIGILL, ... turned every Go fault (nil pointer) into an immediate exit 139 with no stack trace and no deferred cleanup; it used BSD-only TCSASOFT, and CGO_ENABLED=0 builds failed on every OS. It also caught SIGXFSZ ([D406](#D406)).
- Reproduced: Gemini code review (G-15), confirmed by the main session (build), 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): pure Go. A panic restores the terminal through run's deferred Close or restoreOnPanic in the frontend's goroutines; fatal signals sent from outside are caught with os/signal, restore the terminal and exit 128+signal; SIGXFSZ is left to the runtime (ignored). Builds without cgo on darwin and linux. Not covered: on macOS kill -SEGV/-BUS/-ILL (the runtime takes them for faults), and Go runtime fatal errors. Tests: frontend/tcell/emergency_test.go TestEmergencyFatalSignalRestoresTTY, TestEmergencyPanicRestoresTTY, TestEmergencyKeepsRuntimePanics, TestRestoreOnPanic.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-15)

<a id="D423"></a>

### D423 -- TestPtyBangOnTerminal fails when SHELL is ksh [FIXED]
- Kind: test (not an nvi divergence)
- Operation(s): `go test ./cmd/govi` with SHELL=/bin/ksh
- Fixture: n/a
- Keys: `SHELL=/bin/ksh go test -run TestPtyBangOnTerminal ./cmd/govi`
- nvi: n/a
- govi: the test failed: ksh's `read` builtin sets the tty modes itself, so the test measured ksh, not govi.
- Reproduced: Gemini code review (G-29), re-run by the main session, 2026-12-08
- Fixed (2026-12-08, user: fix the confirmed review bugs): the pty tests run `:!` with SHELL=/bin/sh and also check the modes the command starts with through `stty -a`; passes under ksh, sh, zsh, bash and csh. Test: cmd/govi/pty_test.go TestPtyBangOnTerminal.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-29)

<a id="D424"></a>

### D424 -- A tab on the colon line that crosses the right margin [FIXED]
- Kind: cosmetic
- Operation(s): tabs typed on the colon line
- Fixture: any file; 80 columns
- Keys: `:set ts=50\r:<Tab><Tab>ab` (also `:set ts=100`, three tabs, on 220 columns)
- nvi: the tab is cut at the margin (TAB_RESET), so `ab` starts at column 0 of the second row.
- govi: the tab runs on past the margin, so `ab` is at column 20 (column 80 in the 220-column case).
- Reproduced: gcrash fix agent, 2026-12-08
- Notes: with a huge tabstop (`:set ts=1000000000`, then `:<Tab>`) govi's FormatColonLine builds the tab's spaces one by one and may hang; not run.
- Fixed (2026-12-09, user: lean on Grok): a tab that reaches the right margin of the colon line is cut there and the next character starts column 0 of the next row (`:set ts=50`, two tabs, `ab`; `ts=100`, three tabs, 220 columns). Only the spaces that fit are built, so `:set ts=1000000000` then a tab returns at once. Left: [D470](#D470). Tests: engine/colonfold_test.go TestFormatColonLineTabCutAtMargin, TestFormatColonLineHugeTabstop, TestColonDisplayHugeTabstop, TestColonTabCutAtMargin; frontend/tcell/colonfold_test.go TestFrontendColonTabCutAtMargin.
- Found by: gcrash fix agent

<a id="D425"></a>

### D425 -- A ^V-quoted tab in a `:set` value is not stored [FIXED]
- Kind: behavioral
- Operation(s): `:set` with a quoted control character in a string value
- Fixture: any file
- Keys: `:set filec=\^V<Tab>\r:set filec?\r`
- nvi: `filec="<Tab>"` (the tab is stored).
- govi: `filec=""`.
- Reproduced: gcrash fix agent, 2026-12-08 (seen once, not investigated)
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): the `:set` argument keeps its trailing blanks until the word split, so a blank quoted by `\`, ^V or ^Q (not ^Q in a startup file) is stored: typing `\ ^V <Tab>` sets filec to a tab. On the vi screen a tab in an option value shows as one space, as nvi's vs_output does (so `:set all` shows govi's default filec as `filec=" "`). Test: engine/bufusage_test.go TestSetQuotedTrailingBlank.
- Found by: gcrash fix agent

<a id="D426"></a>

### D426 -- Ex-only and screen commands in startup scripts [FIXED]
- Kind: cosmetic
- Operation(s): `N`, `Next`, `bg`, `fg`, `resize`, `vsplit`, `script` in EXINIT / .exrc
- Fixture: `f.txt`
- Keys: `EXINIT='N'` ; `'Next'` ; `'bg'` ; `'fg'` ; `'res +1'` ; `'vs g.txt'` ; `'sc'`; `vi f.txt`
- nvi: "EXINIT, 1: next: command not available in ex mode" (likewise bg, fg, resize, vsplit, each by its own name); "The script command is only available in vi mode".
- govi: "No more files to edit", "You may not background your only displayed screen", "There are no background screens", `res +1` accepted silently, "Screen must be larger than 40 columns to split", "The sc command is unknown".
- Reproduced: startup fix agent, 2026-12-08
- Notes: related to [D349](#D349).
- **Decided (user, 2026-12-09):** follow nvi (with [D349](#D349)).
- Fixed (2026-12-09, user: follow nvi): the startup files run on nvi's ex screen, so N, Next, bg, fg, res, vs, E give "EXINIT, 1: `<name>`: command not available in ex mode"; sc gives "The script command is only available in vi mode" (after the secure and address checks), though govi still has no :script; :vi in a startup file is ex's (usage error with a file name, open option checked). Test: engine TestStartupViOnlyD426.
- Found by: startup fix agent

<a id="D427"></a>

### D427 -- Output and informational messages from startup commands are not shown [FIXED]
- Kind: cosmetic
- Operation(s): output-producing commands in EXINIT / .exrc
- Fixture: `f.txt`
- Keys: `EXINIT='args'` ; `'display b'` ; `'exu'` ; `'help'` ; `'mk! x.exrc'` ; `'ve'` ; `'viu'` ; `'tagpr'` ; `'e g.txt\nd'`
- nvi: shows the output ("No file list to display", "New exrc file: x.exrc", the usage text, the autoprinted line) and then "Press Enter to continue:".
- govi: shows nothing; vi starts directly.
- Reproduced: startup fix agent, 2026-12-08
- Notes: related to [D323](#D323), [D343](#D343), [D360](#D360).
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): what a startup command writes (output, messages, autoprint, the change report) is shown before the first screen with "Press Enter to continue", as nvi's vs_msg and main do; error messages get the source's place ("EXINIT, 1: "); a file's status line is held for vi and a bare address prints nothing. Left: `map` with no arguments still lists nothing ([D169](#D169)); `EXINIT='cd a'` (nvi shows a blank screen) not looked at; [D481](#D481). Tests: engine/startupout_test.go TestStartupOutputD427; cmd/govi/startupout_test.go TestRun_startupSourceOutputD427; TestStartupLaterSourceHasFileD388 (startup `1d` autoprints).
- Found by: startup fix agent

<a id="D428"></a>

### D428 -- `stop` / `suspend` in EXINIT [FIXED]
- Kind: behavioral
- Operation(s): `stop` in a startup script
- Fixture: `f.txt`
- Keys: `EXINIT='stop' vi f.txt`
- nvi: suspends the editor at startup.
- govi: "EXINIT, 1: no suitable screen available" and Press Enter.
- Reproduced: startup fix agent, 2026-12-08
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): stop and suspend in EXINIT send SIGTSTP and do not resume a screen that was never started (nvi cl_suspend's SC_EX branch), so there is no "no suitable screen available". The local nvi crashes (SIGSEGV) here under the goterm pty; not copied. Tests: engine/suspend_test.go TestStartupStopD428; frontend/tcell/suspend_unix_test.go TestSuspendBeforeScreenD428; cmd/govi/startenv_test.go TestRun_exinitStopD428.
- Found by: startup fix agent

<a id="D429"></a>

### D429 -- `:so` of a directory: the error text [FIXED]
- Kind: cosmetic
- Operation(s): `:source` of a directory
- Fixture: any file
- Keys: `EXINIT='so /'`
- nvi: "Error: EXINIT, 1: /: Input/output error".
- govi: "Error: EXINIT, 1: /: Is a directory".
- Reproduced: startup fix agent, 2026-12-08
- Fixed (2026-12-09, with [D434](#D434)): the read of a directory fails and is EIO, as in nvi: "Error: EXINIT, 1: /: Input/output error". Tests: TestStartupSourceBoundedD434/exinit-directory, TestSourceReadsStSizeD434/directory.
- Found by: startup fix agent

<a id="D430"></a>

### D430 -- `-t` with a missing tag: no file status after the error [FIXED]
- Kind: cosmetic
- Operation(s): `-t` naming a tag that does not exist, with a file
- Fixture: `f.txt`, a tags file
- Keys: `vi -t nosuch f.txt`
- nvi: "nosuch: tag not found; f.txt: unmodified: line 1".
- govi: "nosuch: tag not found".
- Reproduced: startup fix agent, 2026-12-08 (seen with -l)
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): `vi -t nosuch f.txt` shows "nosuch: tag not found; f.txt: 3 lines, 14 characters" (the status in govi's [D193](#D193) wording). Left: [D479](#D479). Tests: engine/startupout_test.go TestStartupTagNotFoundD430; cmd/govi/startupout_test.go TestRun_tagNotFoundStatusD430, TestRun_tagFlagWithFiles.
- Found by: startup fix agent

<a id="D431"></a>

### D431 -- The buffer reads the open file lazily: an in-place rewrite of the file blanks or shifts buffer lines [FIXED]
- Kind: behavioral (data loss)
- Operation(s): any edit session while the file is rewritten in place (O_TRUNC) by another program; on iOS, govi's own in-place `:w`
- Fixture: a file of 3000 lines (or 500k lines)
- Keys: open the file; in another process `printf short > f.txt`; then `x`, `:w`. iOS (in-place fallback on): `:1,5w!` on a 3000-line file in a read-only directory; or `1d` then `:w` on 500k lines
- nvi: reads the whole file into its database at open (common/vi_db1.c, R_SNAPSHOT), so the buffer is unaffected; the later :w is refused ([D432](#D432)).
- govi: buffer.Paged reads lines from the file on demand: lines past the new end read as empty, or the text shifts; the next :w writes the damage with no warning. A read error also comes back as an empty line (original.go blockAt).
- Reproduced: verification agent vfile (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: Not reachable through govi's own writes on darwin/linux (the in-place fallback is set only in gui/bridge/cmdrunner_ios.go). Fix idea: after an in-place write swap the original for a snapshot; detect a changed backing file (size/mtime/inode) and fail loudly.
- Fixed (2026-12-08, user: fix one at a time): opening a file takes a private snapshot (an APFS clonefile or Linux FICLONE clone, else a copy made during the line scan into the directory option or TMPDIR, else memory up to 256 MiB; above that the open fails with "Unable to create temporary file"), unlinked at once, so an in-place rewrite of the file (by another program, or govi's own iOS in-place write) no longer changes the buffer. A line that cannot be read gives nvi's "Error: unable to retrieve line N" instead of an empty line. 1 GB open: 0.67 s before, 0.30 s after. Tests: TestD431RewriteUnderBuffer, TestD431InPlacePartialWrite, TestD431InPlaceDeleteThenWrite, TestD431ReadErrorReported, TestSnapshotImmuneToInPlaceRewrite, TestReadErrorIsNotAnEmptyLine.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-2); verified 2026-12-08

<a id="D432"></a>

### D432 -- `:w` does not check whether the file changed on disk since it was read [FIXED]
- Kind: behavioral
- Operation(s): `:w` after the file was changed by another program
- Fixture: `f.txt`
- Keys: open f.txt; in another process `echo new > f.txt`; then `x`, `:w`
- nvi: "f.txt: file modified more recently than this copy; use ! to override" (common/exf.c file_write, st_mtime / dev / inode test); `:w!` writes.
- govi: writes, replacing the other program's change.
- Reproduced: verification agent vfile (throwaway Go test plus nvi source), 2026-12-08, at 04a0b6e
- Fixed (2026-12-08, user: fix one at a time): an unforced, non-append write of the file's own name is refused with "f.txt: file modified more recently than this copy; use ! to override" when the file's dev/inode or mtime changed since it was read or written (no "; use ! to override" for ZZ or the autowrite of :stop/^Z and :!). Covers :w, :w %, :wq, :x, :wn, ranges with writeany, the autowrite of :n, and GoVi.app's Save (Save As writes forced: the save panel has asked). govi compares mtime to the nanosecond (as nvi2) where nvi 1.81 compares whole seconds, so it also refuses a change made in the same second. Tests: TestD432WriteRefusedWhenFileNewer, TestD432PartialWriteRefusedWhenFileNewer, TestD432NoBangForms, TestD432AutowriteAndWn, TestD432ReplacedRemovedCreated, TestD432HostSave; goterm probe matches nvi in 17 cases.
- **Decided (user, 2026-12-09):** keep the nanosecond mtime comparison; nvi 1.81's whole seconds are a leftover of the era it was written in and are not copied.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-2 (found while verifying)); verified 2026-12-08

<a id="D433"></a>

### D433 -- A dangling backup symlink makes `:w` create the file it points to [FIXED]
- Kind: behavioral (security)
- Operation(s): `:w` with the backup option set
- Fixture: `f.txt`; `f.txt.bak` a symlink to a file that does not exist
- Keys: `:set backup=%.bak`, `x`, `:w`
- nvi: opens the backup with O_CREAT|O_EXCL (common/exf.c file_backup): "%.bak: File exists"; nothing is created. It also refuses a backup owned by someone else.
- govi: os.WriteFile follows the link and creates the target with the file's text (engine/backup.go); no owner check.
- Reproduced: verification agent vfile (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: Following a link to an existing file of the user's own is the same in nvi.
- Fixed (2026-12-09, user: fix one at a time): the backup is opened as nvi's file_backup opens it. A name that is not there is created with O_CREAT|O_EXCL, so a dangling link is "Error: %.bak: File exists" and nothing is created at its target. An existing backup (a link is followed) must be a regular file owned by the user with no group or other read/write bits ("not a regular file", "not owned by you", "accessible by a user other than the owner"; execute bits no longer count); the tests are made again on the opened file before it is truncated. Messages name the option's value. A failed backup stops :w; :w! reports it and writes (GoVi.app Save As writes forced, so there it is a message). Left: [D454](#D454). Tests: engine/backup_test.go TestBackupDanglingLinkD433, TestBackupExistingD433, TestBackupNotOwnedD433, TestBackupSysErrorsD433, TestBackupVersionScanD433.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-23); verified 2026-12-08

<a id="D434"></a>

### D434 -- `:source` reads the whole file before any size check [FIXED]
- Kind: behavioral
- Operation(s): `:source` of a huge file or a device
- Fixture: none
- Keys: `:so /dev/zero`
- nvi: fstat, then a file over 1 MB fails with "Cannot allocate memory" (ENOMEM, ex/ex_source.c); reads only st_size bytes, so /dev/zero is an empty script.
- govi: reads until memory runs out (10.9 GB heap after 2 s, engine/startup.go). Startup files are bounded by their ownership checks only.
- Reproduced: verification agent vfile (throwaway Go test), 2026-12-08, at 04a0b6e
- Fixed (2026-12-09, user: fix one at a time): :source and the startup files (.nexrc, .exrc, EXINIT/NEXINIT :so) read through one routine, as nvi's ex_source: open, fstat, over 1 MB is "Error: name: Cannot allocate memory", then st_size bytes are read; a short or failed read is "Input/output error". :so /dev/zero is an empty script; a FIFO waits for a writer and reads nothing (as nvi). Tests: engine/sourceread_test.go TestSourceReadsStSizeD434, TestStartupSourceBoundedD434.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-23); verified 2026-12-08

<a id="D435"></a>

### D435 -- A failed recovery write is silent, and the recovery file is not fsynced [FIXED]
- Kind: behavioral
- Operation(s): recovery file updates
- Fixture: any modified buffer
- Keys: make the recovery directory unwritable after the first change (`chmod 0555`), then change the buffer and wait for the sync
- nvi: "File backup failed: ..." and recovery is turned off for the file (common/recover.c rcv_sync); the database sync calls fsync.
- govi: no message; the dirty flag is cleared, so the stale recovery file is not retried until the next change (engine/recovery.go syncRecovery); a failed first write leaves an empty placeholder; no Sync before the rename, so a power loss can leave an empty recovery file.
- Reproduced: verification agent vfile (throwaway Go test), 2026-12-08, at 04a0b6e
- Fixed (2026-12-09, user: fix one at a time): a recovery file that cannot be written is reported as nvi does and recovery is turned off for that file (shared by its split screens), as nvi clears F_RCV_ON. First change: "Error: `<recdir>`: \<reason>" or "Error: Preservation failed: `<file>`: \<reason>", then "Modifications not recoverable if the session fails". Later write: "Error: File backup failed: `<recovery file>`: \<reason>", once; the last good recovery file is kept. :preserve then says "Preservation of this file not possible"; only a new edit of the file (:e!) turns recovery on again, not :w (as nvi). Each write goes to a temporary file that is fsynced, then renamed (directory fsynced), so no empty or partial recovery file is left. A report raised while a prompt or the colon line is up is shown with the next command. Left: nvi reports an unwritable recdir when the file is opened ([D455](#D455)); a recdir made unwritable after the first change stops govi (atomic rename) where nvi goes on writing its backing file in place. Tests: engine/recoveryfail_test.go TestRecoveryFirstWriteFailsD435, TestRecoveryLaterWriteFailsD435, TestRecoveryWriteFaultD435, TestPreserveSyncFailsD435, TestRecoveryOffPerFileD435, TestRecoveryFailExModeD435, TestRecoveryFailShownLaterD435; cmd/govi TestRun_exBatchWriteFail.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-9); verified 2026-12-08

<a id="D436"></a>

### D436 -- The line cache is bounded by runes, not by entry count [FIXED]
- Kind: performance (memory)
- Operation(s): any whole-file pass (`:%s`, `:g`, `:w`, recovery write) on a large file
- Fixture: a file of 5M empty lines (4 MB)
- Keys: `:%s/x/y/`
- nvi: its page cache is bounded by pages.
- govi: origCache holds one entry per line with runes=0: 373 MB live heap (449 MB for 5M one-rune lines) (engine/buffer/original_cache.go).
- Reproduced: verification agent vfile (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: Fix idea: charge each entry a fixed cost, or cap the entry count.
- Fixed (2026-12-09, user: lean on Grok): the decoded-line cache also caps its entry count at 1,048,576 (the rune budget divided by a 16-rune line), so a whole-file pass no longer keeps one entry per blank line. 5M empty lines: 373 MB live heap before, 84 MB after; 5M one-character lines: 449 MB before, 100 MB after (those passes are somewhat slower: lines past the cap are re-read). A 100 MB source file is unchanged (103 MB, :%s and :w no slower), because its lines fill the rune budget first. Tests: engine/buffer/original_cache_test.go TestOrigCacheEntryLimitBoundsShortLines, TestOrigCacheEntryLimitLeavesRuneWindow, TestOrigCacheShortLinesRereadAfterEviction.
- Replaced (2026-12-27, dd30c5f): the cache is now a table of 1024 lines and at most 4M runes (engine/buffer/linecache.go, tests in linecache_test.go; original_cache.go is gone). `:g/x/p` on 5M empty lines: the whole process peaks at 4 MB, 172 MB before.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-35); verified 2026-12-08
- Note (2026-12-29): the tests are now in engine/buffer/linecache_test.go, TestOrigCacheShortLinesRereadAfterEviction and TestLineCacheBounded.

<a id="D437"></a>

### D437 -- GoVi.app: a colon line wider than the window is cut off, cursor off the grid [FIXED]
- Kind: behavioral (GUI)
- Operation(s): typing a long `:` command in GoVi.app
- Fixture: a 20-column window
- Keys: `:` followed by 30 characters
- nvi: wraps the colon line and scrolls (as govi's terminal frontend does).
- govi: GoVi.app truncates the line at the right edge and puts the cursor at column 31 of 20 (frontend/grid/grid.go drawSpansAt, placeCursor have no wrap).
- Reproduced: verification agent varch (grid compose test), 2026-12-08, at 04a0b6e
- Fixed (2026-12-09, user: lean on Grok): GoVi.app wraps a colon line as the terminal does, through engine.ColonLayout (one screen of columns per row; a wide character that does not fit starts the next row), and scrolls so the cursor stays on the grid. Left: after a wrapped colon line is shortened the terminal keeps the extra blank row until the command ends and the grid drops it (nvi leaves the erased glyphs, [D105](#D105)); [D467](#D467). Tests: frontend/tcell/gridmatch_test.go TestGridColonWrapMatchesTcell, TestGridWideColonWrapMatchesTcell.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-28); verified 2026-12-08

<a id="D438"></a>

### D438 -- GoVi.app ignores `:set columns` / `:set lines` on a single screen [FIXED]
- Kind: behavioral (GUI)
- Operation(s): `:set co=N`, `:set li=N` in GoVi.app
- Fixture: 10 lines of 50 characters; a 60x8 window
- Keys: `:set co=40` then `G`; `:set li=6` then `^G`
- nvi: lays the screen out at the new size ([D142](#D142)).
- govi: the engine wraps and scrolls for N, but the grid draws at the window size: `~` rows under real text, output and prompts at the window bottom, mouse clicks mapped through the wrong width (frontend/grid/grid.go composeEditor uses g.Cols/g.Rows).
- Reproduced: verification agent varch (grid compose test), 2026-12-08, at 04a0b6e
- Fixed (2026-12-09, user: lean on Grok): after `:set columns` or `:set lines` the grid composes text, the status line and ex output at the engine's screen size, clamped to the window, and maps the mouse through that width; the rest of the window stays blank, as nvi's v_init does. Tests: frontend/tcell/gridmatch_test.go TestGridSetColumnsMatchesTcell, TestGridSetLinesFileInfoMatchesTcell, TestGridSetLinesOutputMatchesTcell.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-28); verified 2026-12-08

<a id="D439"></a>

### D439 -- Wide characters on the status and colon lines are drawn one column each [FIXED]
- Kind: behavioral
- Operation(s): messages and colon commands containing CJK or other wide characters
- Fixture: none
- Keys: `:f \u65e5\u672c.txt`; `:e \u65e5\u672c\u8a9e.txt`
- nvi: not comparable: the local nvi build shows the raw bytes.
- govi: the terminal drops characters (`:f \u65e5\u672c.txt` reports `\u65e5.txt: name changed`, `:e \u65e5\u672c\u8a9e.txt` shows `:e \u65e5\u8a9etxt`); GoVi.app overlaps the glyphs; in both the cursor sits past the text. Buffer rows are correct. (frontend/tcell/screen.go drawStatus, drawSpansAt, drawText; frontend/grid the same.)
- Reproduced: verification agent varch (goterm and grid tests), 2026-12-08, at 04a0b6e
- Notes: names written as \u escapes (U+65E5 U+672C U+8A9E, each two columns wide).
- Fixed (2026-12-09, user: fix one at a time): the status, colon and message lines, ex output and the GoVi.app grid step by display width, a wide character taking two columns with a continuation cell as in the text rows; the cursor goes after the text, a wide character that does not fit at the end of a wrapped colon-line row goes to the next row, and messages are split and status lines and modelines cut by columns. [D437](#D437) (no wrap in GoVi.app) untouched. Tests: frontend/tcell/widestatus_test.go TestFrontendWideColonLine, TestFrontendWideStatusMessage, TestFrontendWideColonWrap, TestColonLayout; frontend/grid/widestatus_test.go TestGridWideColonLine, TestGridWideMessage; engine/unicodedisplay_test.go TestMessageWideCharsSplitByColumns, TestFitStatusWideColumns, TestTruncStatusWideColumns, TestModelineWideName.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-28); verified 2026-12-08

<a id="D440"></a>

### D440 -- GoVi.app crashes when a selection starting past the right margin is copied [FIXED]
- Kind: behavioral (crash)
- Operation(s): mouse selection and Cmd-C in GoVi.app
- Fixture: a 24x80 window
- Keys: start a drag on the status line or a `~` row, drag up and out past the right edge, Cmd-C
- nvi: n/a (no GUI).
- govi: ScreenLinearRangeText panics with "makeslice: len out of range"; the app exits with every window (recovery files remain). cellAt (GoviView.swift, GoviPadView.swift) clamps x only below 0; gui/bridge has no recover().
- Reproduced: verification agent vgui (throwaway Go test), 2026-12-08, at 04a0b6e
- Fixed (2026-12-08, user: fix one at a time): the grid selection, copy and hit-test functions clamp host cells to the grid (any order, negative, huge); Locate keeps a drag off a wrapped line on its own row; the engine's GUI range calls (RangeText, DeleteRange, ReplaceSelection*) move both ends to the nearest buffer position (a bogus line number used to hang RangeText); both hosts' cellAt clamp to the grid. The bridge's read-only query exports recover from a panic, log it and answer empty; exports that edit or take input are not guarded (a half-applied edit should crash, keeping the recovery file, not be saved). The Swift change is built (macOS app, iOS simulator) but not run. Tests: TestScreenLinearRangeTextOutOfRange, TestScreenRangeTextOutOfRange, TestApplyScreenSelOutOfRange, TestLocateOutOfRange, TestScreenToBufferOutOfRange, TestSelectionEditRangeOutOfRange, TestCellOfOutOfRange, TestPaneAtOutOfRange, TestActivePaneOutOfRange, TestGUIRangeOutOfRange, TestBridgeOutOfRangeInput, TestRecoverQuery.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-6); verified 2026-12-08

<a id="D441"></a>

### D441 -- GoVi.app: engine calls during a long command (tooltip race on macOS, tab close on iOS) [FIXED]
- Kind: behavioral (GUI)
- Operation(s): a long `:g` / `:s` in GoVi.app
- Fixture: 400k lines
- Keys: macOS: `:set tooltipfile=...`, hover, then start `:g/xx/s//yy/`. iOS: start `:g/xx/s//yy/`, then tap the tab's close button or "Save and Close"
- nvi: n/a (no GUI).
- govi: macOS: the tooltip timer fires while engineInput pumps the run loop and calls GoviTooltipAt -> WithView with no lock: the race detector reports a data race. iOS: the poll callback pumps the run loop; close does not check engineBusy, so the engine is closed mid-command (391,808 of 400k lines read back empty) and Save can write a half-applied buffer.
- Reproduced: verification agent vgui (throwaway Go test with -race), 2026-12-08, at 04a0b6e
- Notes: Gemini's own claim (GoviClose racing a command on macOS) is refuted: engineInput defers everything but ^C.
- Fixed (2026-12-09, user: fix one at a time): each engine has a command gate in gui/bridge (gate.go). A call made while the engine runs a command is turned away: queries give their last or an empty answer (GoviModified says modified), saves fail, input is dropped, a resize or mode change is applied after the command, and GoviClose closes the engine only when the command is done. Both apps wait for the command before running closes, saves, tab switches, settings changes and the tooltip timer. Built (macOS app, iOS simulator), not run. Left: a macOS window closed from another window's step() skips its close prompt (the engine is still safe). Tests: gui/bridge TestGateQueriesDuringCommand (-race), TestGateCommandWaitsForQuery, TestGateSaveDuringCommand, TestGateCloseDuringCommand.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-16); verified 2026-12-08

<a id="D442"></a>

### D442 -- `govi -g` / `:gui`: payload left behind on failure, newline in a name injects payload lines [FIXED]
- Kind: behavioral (GUI)
- Operation(s): handing files to GoVi.app
- Fixture: a file named `a<newline>file=..<newline>silent=1`; or GoVi.app not installed
- Keys: `govi -g *`; `:gui` when `open` fails
- nvi: n/a (no GUI).
- govi: a name with a newline adds payload lines (extra files opened, silent=1); when a step fails the ctx- payload, the govwait FIFO and a vi.* temp stay behind, and the next cold launch of GoVi.app replays the old payload (cmd/govi launch_darwin.go, main.swift pendingPayloadTokens).
- Reproduced: verification agent vgui (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: Gemini's FIFO TOCTOU claim is refuted.
- Fixed (2026-12-09, user: lean on Grok): `govi -g` and `:gui` refuse a working directory or payload value containing a character Swift treats as a newline (LF, VT, FF, CR, U+0085, U+2028, U+2029); the payload format is unchanged. Every failure path removes the ctx- payload, the govwait FIFO, the no-argument vi.* temp, and a :gui session copy and its unnamed-buffer temps; a file the user named is kept. GoVi.app deletes a ctx- payload older than 120 seconds on a cold-launch directory scan, after opening any URL token (compiled, not run). Tests: cmd/govi/launch_darwin_test.go TestWritePayload_rejectsLineBreaks, TestRunGUI_rejectsLineBreakInName, TestRunGUI_openFailureCleansUp, TestRunGUI_fifoFailureLeavesNoPayload, TestHandoffToGUI_openFailureReportsAndCleansUp, TestHandoffToGUI_openFailureKeepsUserFile.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-24); verified 2026-12-08

<a id="D443"></a>

### D443 -- `:gui` releases the file lock after launching GoVi.app [FIXED]
- Kind: behavioral (GUI)
- Operation(s): `:gui`
- Fixture: a modified buffer
- Keys: `:gui`
- nvi: n/a.
- govi: exgui.go runs guiHandoff (which runs open) before releaseLocks; if the app opens the file first it gets "already locked, session is read-only". The window is about a millisecond.
- Reproduced: verification agent vgui (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: Fix idea: release before the handoff, retake on failure.
- Fixed (2026-12-09, user: lean on Grok): `:gui` releases the advisory locks before the handoff and takes them back if it fails; success removes the recovery file and quits, failure keeps the modified buffer, the recovery text and the lock. Tests: engine/exgui_test.go TestGuiReleasesLockBeforeHandoff, TestGuiHandoffFailureRestoresLock.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-20); verified 2026-12-08

<a id="D444"></a>

### D444 -- A failed GoviStart leaves the startup temp file [FIXED]
- Kind: behavioral (GUI)
- Operation(s): opening a GoVi.app window whose startup file quits
- Fixture: `$HOME/.nexrc` = `e` / `q`
- Keys: open a window
- nvi: n/a.
- govi: GoviStart returns 0 without Close, leaving $TMPDIR/vi.XXXXXX each time.
- Reproduced: verification agent vgui (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: Gemini's NULL-argument claim is refuted (C.GoString(NULL) is "").
- Fixed (2026-12-09, user: lean on Grok): GoviStart closes the engine when startup fails, a startup file quits, or the open fails, so a `.nexrc` of `e` then `q` leaves no `$TMPDIR/vi.*`. Tests: gui/bridge/startfail_test.go TestGoviStartQuittingNexrcLeavesNoTemp, TestGoviStartOpenFailureLeavesNoTemp, TestGoviStartOpensFile.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-26); verified 2026-12-08

<a id="D445"></a>

### D445 -- ^C during a filter kills only the shell; its children keep running [FIXED]
- Kind: behavioral
- Operation(s): interrupting `:!`-family filters
- Fixture: `f.txt`
- Keys: `:%!sleep 48; echo done`, then ^C; `pgrep -f "sleep 48"`
- nvi: the whole process group gets SIGINT (raw mode keeps ISIG); no survivor.
- govi: `sleep 48` keeps running; the waiting goroutine and pipes live until it exits (engine/interrupt.go Process.Kill, no process group).
- Reproduced: verification agent vproc (goterm), 2026-12-08, at 04a0b6e
- Notes: The bangcapture PTY path does not leak (the shell is a session leader). Fix idea: Setpgid and kill -pid.
- Fixed (2026-12-09, user: fix one at a time): ^C stops the whole command, as nvi's terminal does. With a terminal the command stays in the editor's process group (so it can still read /dev/tty), and the shell and each process descended from it get SIGINT; with none (GoVi.app) it gets its own process group, which gets the SIGINT. What has not ended 1 s later is killed; a & job holding none of the command's pipes is kept, as in nvi. Unlike nvi's proc_wait, govi does not block on a command that ignores SIGINT or a & job holding the pipe (killed after 1 s). Terminal :! and :sh unchanged (the typed ^C reaches them); cscope unchanged (it ignores SIGINT in both editors). Tests: engine/procgroup_test.go TestInterruptFilterStopsChildren, TestInterruptFilterKillsIgnorer, TestInterruptFilterKeepsBackgroundJob, TestInterruptWriteFilterAndCaptureStopChildren, TestFilterProcessGroup, TestDescendants.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-18); verified 2026-12-08

<a id="D446"></a>

### D446 -- ^C cannot stop a backtick file-name expansion [FIXED]
- Kind: behavioral
- Operation(s): `:e` with a backtick or shell-glob argument
- Fixture: any file
- Keys: ``:e `sleep 38; echo zz` `` then ^C
- nvi: "Interrupted" within milliseconds.
- govi: waits the full 38 seconds (engine/shell.go shellExpand uses c.Output()).
- Reproduced: verification agent vproc (goterm), 2026-12-08, at 04a0b6e
- Notes: Names from % and # reach the shell unquoted in both editors (nvi ex/ex_argv.c).
- Fixed (2026-12-09, user: fix one at a time): shell file-name expansion is interruptible (awaitCmd); ^C shows "Interrupted" at once and leaves no process. Left: ex-mode messages ([D458](#D458)). Tests: engine/procgroup_test.go TestInterruptShellExpansion, TestShellExpansionOutput.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-25); verified 2026-12-08

<a id="D447"></a>

### D447 -- `:sh` from a startup file starts in the launch directory, not after `:cd` [FIXED]
- Kind: behavioral
- Operation(s): `:sh` in EXINIT / .exrc after `:cd`
- Fixture: none
- Keys: `EXINIT='cd /usr|sh' vi`, then `pwd`
- nvi: not comparable: nvi shows a blank screen whenever EXINIT holds `cd`.
- govi: `pwd` prints the launch directory (frontend/tcell/shell.go RunShell has no cmd.Dir); `-c 'cd /usr|sh'` is right.
- Reproduced: verification agent vproc (goterm), 2026-12-08, at 04a0b6e
- Fixed (2026-12-09, user: lean on Grok): `:sh` from a startup file or a batch script starts in the directory `:cd` last set: ShellRunner.RunShell receives that directory and the tcell, batch, macOS GUI (the AppleScript cds into it) and iOS hosts start the shell there. `:!`, filters, `:r !`, `:w !`, backticks and tag lookup already used it; cscope still starts in its database directory, as nvi's `cd dname && exec cscope` does. govi's `pwd` shows the path `:cd` was given (`/tmp/...`) where nvi's shows the physical one (`/private/tmp/...`); same directory. Tests: engine/shellcwd_test.go TestD447StartupShellCwd, TestD447ChildrenUseCd, TestD447StartupBangCwd; frontend/tcell/shell_test.go TestRunShellUsesCwd; cmd/govi/batchshell_test.go TestRun_exBatchShellCwd; gui/bridge/shellcwd_test.go TestTerminalShellScriptCds.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-19); verified 2026-12-08

<a id="D448"></a>

### D448 -- Linux: a successful captured `:!` may report an I/O error [FIXED]
- Kind: behavioral (unverified)
- Operation(s): `:!cmd` through the PTY capture (`bangcapture`, or a `:!` not typed on the colon line)
- Fixture: none
- Keys: on Linux: `:set bangcapture`, `:!true`
- nvi: n/a.
- govi: bangpty_unix.go keeps the copy error when the command succeeded, and a Linux pty master returns EIO after the child exits. Not run: no Linux host here.
- Reproduced: verification agent vproc (code reading), 2026-12-08, at 04a0b6e
- Notes: Plausible only. Fix idea: treat EIO from the copy as end of output.
- Fixed (2026-12-09, untested on Linux): EIO from the pty master is taken as end of output (copyPTY). Test: engine/procgroup_test.go TestCopyPTYEIO (simulated).
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-18); verified 2026-12-08

<a id="D449"></a>

### D449 -- An interrupted `:%!` keeps the lines; nvi deletes them [KEEP]
- Kind: behavioral
- Operation(s): interrupting a whole-file filter
- Fixture: `f.txt`, 30 lines
- Keys: `:%!sleep 10`, then ^C
- nvi: "Interrupted; 30 lines deleted": the range is replaced by the (empty) output.
- govi: keeps the 30 lines.
- Reproduced: verification agent vproc (goterm), 2026-12-08, at 04a0b6e
- Notes: govi's result is arguably better; proposed keep govi (user to decide).
- Unchanged by the D445 fix (2026-12-09); `!!` keeps its line too, where nvi deletes it (showing a `+=+=+` page).
- **Decided (user, 2026-12-09):** keep govi: an interrupted `:%!` or `!!` keeps its lines.
- Found by: verification agent, found while verifying G-18

<a id="D450"></a>

### D450 -- File-name completion splits a multibyte character [FIXED]
- Kind: behavioral
- Operation(s): `filec` completion on the colon line
- Fixture: files `caf\u00e9`, `caf\u00e8` (or `\u3042.txt`, `\u3044.txt`)
- Keys: `:e caf<Tab>`
- nvi: compares whole characters (vi/v_txt.c txt_fc), so the prefix stays `caf`.
- govi: compares bytes and inserts U+FFFD: `:e caf\ufffd`; Enter then opens a name that does not exist (engine/filecomplete.go).
- Reproduced: verification agent vtext (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: NFD names can also be split between a letter and its accent.
- Fixed (2026-12-09, user: fix one at a time): file-name completion cuts the shared prefix between whole characters (nvi txt_fc compares characters), and also stops before a combining mark or other part of a grapheme cluster the names do not share, so `caf\u00e9`/`caf\u00e8` and NFD names leave `caf` and no U+FFFD. Left: [D462](#D462). Tests: engine/filecomplete_test.go TestCommonNamePrefix, TestColonFileCompleteMultibyte.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-11); verified 2026-12-08

<a id="D451"></a>

### D451 -- C1 control characters are drawn as a blank column [FIXED]
- Kind: cosmetic
- Operation(s): displaying U+0080-U+009F
- Fixture: a line holding U+0080
- Keys: open it
- nvi: shows `\x80` (4 columns, common/key.c v_key_name).
- govi: one blank column; the character cannot be seen (engine/display.go runeWidth).
- Reproduced: verification agent vtext (throwaway Go test and raw terminal output), 2026-12-08, at 04a0b6e
- Notes: Gemini's claim that C1 bytes reach the terminal is refuted.
- Fixed (2026-12-09, user: fix one at a time): C1 control characters show as `\xNN` (4 columns; `\ooo` with octal in the text and ex print), as nvi's v_key_name does, in buffer rows, `:p`/`:l`, messages, the status line, the colon line and the `:!` prompt line; `|`, `$`, `l` and the cursor count the 4 columns. The local nvi draws a blank for the backslash and places its cursor as if each were 5 columns; govi follows the source. Left: octal on the colon line and in messages. Tests: engine/unicodedisplay_test.go TestC1ControlDisplay, TestC1ControlExPrint, TestC1ControlColonAndMessage, TestGlyphWidth; frontend/tcell/widestatus_test.go TestFrontendC1ColonLine; frontend/grid/widestatus_test.go TestGridC1Control; frontend/tcell/termline_test.go TestReadTermLine.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-11); verified 2026-12-08

<a id="D452"></a>

### D452 -- `:cs kill` hangs when cscope is still writing [FIXED]
- Kind: behavioral
- Operation(s): `:cscope kill` / `reset` / quitting with a connection
- Fixture: a cscope that writes 300 KB after its stdin closes
- Keys: `:cs add`, then `:cs kill 1`
- nvi: closes the read pipe first (ex/ex_cscope.c terminate), so the child gets EPIPE; nvi carries on.
- govi: closes only stdin, then waits: hangs for good (engine/cscope.go terminate).
- Reproduced: verification agent vtext (throwaway Go test and goterm, mock cscope), 2026-12-08, at 04a0b6e
- Notes: A real cscope rarely does this.
- Fixed (2026-12-09, user: lean on Grok): `:cs kill`, `:cs reset` and quit close cscope's read pipe before its stdin, as nvi's terminate fcloses from_fp before to_fp, so a child still writing gets EPIPE instead of blocking the wait; a child still running after one second is killed (nvi's waitpid has no bound). Left: [D468](#D468), [D469](#D469). Tests: engine/cscope_d452_test.go TestCscopeKillWhileWritingD452, TestCscopeResetWhileWritingD452, TestCscopeQuitWhileWritingD452, TestCscopeKillStuckChildD452, TestCscopeQuitStuckChildD452, TestCscopeKillWhileStderrWritingD452.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-12); verified 2026-12-08

<a id="D453"></a>

### D453 -- Regex: `*` recurses per repetition (stack overflow on long lines) and `.*X` is quadratic [FIXED]
- Kind: behavioral (crash)
- Operation(s): searches and substitutes with `*` / `.*` / `[^,]*` on long lines
- Fixture: one line of 5M characters; one of 40K
- Keys: `:s/.*/x/` on the 5M line; `/.*foo` on the 40K line (no match)
- nvi: 0.1 s and 0.025 s.
- govi: "fatal error: stack overflow" (about 256 bytes of stack per character; unsaved work since the last recovery sync is lost); the search takes 47 s and allocates tens of GB (engine/regex match.go, regex.go).
- Reproduced: verification agent vtext (throwaway Go test), 2026-12-08, at 04a0b6e
- Notes: Fix idea: loop for single-character or class operands of `*`; prune start positions (or a linear matcher without back-references). The per-column MatchLast cost is not a problem.
- Fixed (2026-12-09, user: general fix, Gemini 4 Neon, reviewed by Opus): the recursive continuation-passing matcher is replaced by Spencer-style engines: back-reference-free patterns compile to a flat NFA run as a state-set simulation (uint64 masks up to 64 instructions, bitsets above) that finds leftmost-longest bounds in one linear pass for MatchAt and MatchLast; an iterative PikeVM over the match span assigns captures in the old priority order; back-references run on an iterative backtracker with explicit stacks behind a prescreen NFA; Spencer's findmust literal prefilter; ^C polled on every path. Same results as the old engine in about 73M differential checks. :s/.*/x/ on 5M characters 0.08 s (nvi 0.12 s); /.*foo on 40K 0.01 s (nvi 0.03 s); [^,]*, on 10M 0.18 s. Left: patterns over 4096 NFA instructions without back-references (for example `\(a*b*\)\{0,255\}`) fall back to the backtracker and stay exponential, though interruptible ([D457](#D457)); the backtracker's heap stacks use 100-300 bytes per character on multi-megabyte lines with back-references. Tests: engine/regex TestLinearTimeAndStackSafety, TestMatchDifferential, TestMatchDifferentialStructured, TestMatchConcurrentAndReentrant, TestInterruptAbortsPathologicalMatch, TestBackrefPrescreenIgnoreCase; engine TestSearchInterruptibleInsideOneLine.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-36); verified 2026-12-08

<a id="D454"></a>

### D454 -- An appended or partial-range write makes no backup [FIXED]
- Kind: behavioral
- Operation(s): `:w >>`, `:N,Mw` with the backup option set
- Fixture: `f.txt`, 2 lines
- Keys: `:set backup=%.bak`, `:w >> %`; or `x`, `:1w!`
- nvi: file_write calls file_backup for every write, so `f.txt.bak` is created holding the old text.
- govi: only the whole-file save path makes a backup; the append and range path (engine/excmds.go exWrite, writeRange) makes none.
- Reproduced: fixd433 agent (goterm), 2026-12-09
- Fixed (2026-12-09, user: fix one at a time): appended and partial-range writes make the backup as nvi's file_write does for every write: :w >> %, :1w!, :w >> other, :1w! other (the other file's text goes to the expansion of the option, % being the current file); a new file has none; :w !cmd none. A failed backup stops the write unless forced. Tests: engine/backup_test.go TestBackupAppendAndRangeD454, TestBackupAppendFailsD454; goterm probe matches nvi in 12 cases.
- Found by: fixd433 agent

<a id="D455"></a>

### D455 -- An unwritable recovery directory is reported only at the first change [FIXED]
- Kind: behavioral
- Operation(s): opening a file when the recovery directory cannot be written
- Fixture: `f.txt`; recdir mode 0500
- Keys: `vi f.txt`; then `:pre`
- nvi: on open, "Error: `<recdir>`: Permission denied", "Modifications not recoverable if the session fails", Press any key (common/exf.c file_init -> recover.c rcv_tmp); `:pre` says "Preservation of this file not possible".
- govi: opens silently; the same two messages come at the first change.
- Reproduced: fixd435 agent (goterm), 2026-12-09
- Fixed (2026-12-09, user: lean on Grok): an unwritable, missing, non-directory or empty recovery directory is reported when the file is opened, as nvi's rcv_tmp does ("Error: `<recdir>`: \<errno>" or "No recdir edit option specified", then "Modifications not recoverable if the session fails"); vi with no -c shows it on the first screen ("Press any key to continue:"), ex, a batch script and vi -c print it first. Recovery stays off for that file until it is edited again (:e, :n, :e!); a split sharing the file does not report twice; :preserve says "Preservation of this file not possible". No file is created in the directory at open (nvi creates its vi.XXXXXX database there). A missing directory is made 01777, as nvi's (2026-12-24; it was 0700, so the first user to run govi locked the others out of the shared /var/tmp/vi.recover): TestRecdirIsShared. Left: a full disk or read-only filesystem still shows at the first change (D435's report); a batch script does not stop at Press Enter ([D320](#D320)); [D471](#D471). Tests: engine/recoveryopen_test.go TestRecoveryOpenUnwritableD455, TestRecoveryOpenExStartupD455, TestRecoveryOpenColonD455, TestRecoveryOpenSplitD455, TestRecoveryOpenDirFormsD455, TestRecoveryOpenNewlineD455; cmd/govi/recoveryopen_test.go TestRun_recoveryOpenStartupD455, TestRun_exBatchRecdirD455.
- Found by: fixd435 agent

<a id="D456"></a>

### D456 -- A `:s` or `:g` that changes nothing marks the buffer modified (vi mode too) [FIXED]
- Kind: behavioral
- Operation(s): `:s`, `:%s`, `:g` with no change, then `:q`
- Fixture: `hello`, `world`
- Keys: `j:s/h/j/` then `:q`; also `:%s/zzz/y/`, `:g/zzz/d`
- nvi: `:q` exits; `:f` says "unmodified"; no recovery file.
- govi: "No write since last change (use ! to override)"; `:f` says "modified"; a recovery file is made.
- Reproduced: fixd435 agent (goterm), 2026-12-09, at 9c41710
- Notes: the script form is [D347](#D347).
- Fixed (2026-12-09, user: Gemini picks it up): the line-edit primitives (setLine, extendLine, setLineKnown, insertLine, appendLine, deleteLine, setFirstLine, touchLine) set the modified flag and count a mutation, as nvi's db_set/db_append/db_insert/db_delete and log_line do; endChange starts recovery and resets the undo direction only when a line changed. `:s`, `:&`, `:~`, `&`, `g&`, `:g`, `:v`, `:s///c` answered n or q, `:g/.../|w`, empty `:r`/`:a`/`:i`, shifts of empty or unindented lines, `:1,1j` on an empty line and `~` on non-letters leave an unmodified buffer unmodified with no recovery file and keep the undo direction; `:s/h/h/`, `:2m1`, `!!cat`, `i<Esc>` still modify (as nvi). `x`, `:w`, `u` recreates the recovery file. Left: `~~` with tildeop on non-letters (nvi reads past the line, v_ulcase.c, and marks it modified; govi does not); [D465](#D465), [D466](#D466). Tests: engine/noopmod_test.go TestNoopCommandsStayUnmodified, TestNoopLikeCommandsThatModify, TestNoopCommandsPreserveUndoAndDot.
- Found by: fixd435 agent

<a id="D457"></a>

### D457 -- Regex: patterns over 4096 NFA instructions fall back to the exponential backtracker [FIXED]
- Kind: performance
- Operation(s): searches and substitutes with large counted repeats of nullable groups
- Fixture: one line `xy` repeated 40 times, then `z`
- Keys: `/\(x\{0,3\}y\{0,3\}\)\{1,200\}`; also `\(a*b*\)\{0,255\}` compiles over the cap
- nvi: Spencer's engine handles counted repeats by expanding them too (regcomp.c repeat); not measured.
- govi: each optional iteration of a nullable body costs about 30 instructions, so such patterns exceed maxNFAInsts (4096) and run on the backtracker: 1.09 s for 20 repeats of `xy`, not finished in 10 minutes for 40. ^C stops it.
- Reproduced: D453 review agent, 2026-12-09
- Notes: left over from the [D453](#D453) rewrite. Ideas: raise the cap, compile counted repeats of nullable bodies more compactly, or count iterations in the NFA.
- Fixed (2026-12-09, user: general fix, Gemini 4 Neon): no back-reference-free pattern falls back to the backtracker. The flat NFA shares non-empty repeat bodies between the zero and positive tracks, threads jumps and folds dead splits, and allows 8192 instructions, so `\(a*b*\)\{0,255\}` (2,041 instructions) and `\(x\{0,3\}y\{0,3\}\)\{1,200\}` (3,000) run on the bitset NFA: 0.12 ms and 0.14 ms on the examples (nvi 18 ms and 44 ms). Larger nested repeats compile in O(pattern) to a counter-based NFA (countnfa.go), linear in the line length for a fixed pattern (the constant grows with the nested counters: `(a{0,255}){0,255}` on 100 a's takes 126 ms; nvi's Spencer engine takes 452 ms, and segfaults on 4-deep `{0,255}`), ^C polled throughout; a minimum-length prefilter rejects short lines. Same results as the frozen reference in the differential tests (re-run by the main session with seven more seeds) and 563K counted-repeat checks. Tests: engine/regex TestCountNFADifferential, TestLargeCountedRepeatsDifferential, TestD457LargeAndNestedCountedRepeats; benchmarks BenchmarkD457*, BenchmarkOrdinaryWorkload, BenchmarkCompileLargePatterns.
- Found by: D453 review agent

<a id="D458"></a>

### D458 -- An interrupted shell command in ex mode or a startup command shows only "Interrupted" [FIXED]
- Kind: cosmetic
- Operation(s): ^C during a filter or a backtick expansion in ex mode, or from `-c`
- Fixture: `f.txt`
- Keys: `vi -e f.txt`, `%!sleep 9; echo done`, ^C; also ``e `sleep 9; echo zz` ``, ^C; also `vi -c '%!sleep 9; echo done' f.txt`, ^C
- nvi: proc_wait's messages (only vi mode drops them, vi/vs_msg.c): "sleep 9; echo done: received signal: Interrupt", "!", "Interrupted"; for the expansion "I/O error: zsh", "zsh: received signal: Interrupt", "Shell expansion failed", "Interrupted"; for `-c` "-c option, 1: sleep 9; echo done: received signal: Interrupt", then "!".
- govi: "Interrupted" only (`-c option, 1: Interrupted`).
- Reproduced: fixd445 agent (goterm), 2026-12-09
- Fixed (2026-12-09, user: fix one at a time): in ex mode and from `-c` an interrupted filter, `:w !`, `:r !` or expansion reports nvi's proc_wait messages ("cmd: received signal: Interrupt", and for an expansion the shell's I/O error and "Shell expansion failed") before "Interrupted"; vi mode still drops them. `:r !true` then `q` no longer reports the file modified (checked at the merge; fixed by D456). Tests: engine/intrmsg_test.go TestInterruptExFilterMessages, TestInterruptExWriteFilterMessages, TestInterruptExReadFilterMessages, TestInterruptExExpansionMessages, TestInterruptViNoMessages, TestStartupCmdInterrupted; cmd/govi/ptyhold_test.go TestPtyExFilterInterruptMessages, TestPtyStartupCmdInterrupted.
- Found by: fixd445 agent

<a id="D459"></a>

### D459 -- A filter that reads /dev/tty does not get the keys typed [FIXED]
- Kind: behavioral
- Operation(s): a filter that reads the terminal
- Fixture: any file
- Keys: `:1!sh -c 'read x </dev/tty; echo got $x'`, then type `hi` ^J
- nvi: line 1 becomes "got hi".
- govi: govi's own input reader takes the keys, and the filter waits until ^C.
- Reproduced: fixd445 agent (goterm), 2026-12-09; same at HEAD before the fix
- Notes: matters for `:w !sudo tee %`.
- Fixed (2026-12-09, user: fix one at a time): while a filter, `:w !cmd`, `:r !cmd` or a shell expansion runs, the terminal frontend hands over the terminal (engine TermHolder; frontend/tcell termhold_*.go): cooked mode is restored and govi stops reading keys, so a command reading /dev/tty gets the keys typed. The terminal's ^C interrupts the engine at once; other signals wait for the main loop. Left: `:!` through bangcapture, and stdin for ex-mode expansions. Tests: cmd/govi/ptyhold_test.go TestPtyFilterReadsTerminal, TestPtyWriteFilterReadsTerminal, TestPtyFilterInterruptOnTerminal; engine/intrmsg_test.go TestHoldTerminal, TestHoldTerminalReleasedOnStartFailure, TestTerminalInterruptRace, TestInterruptSignalSendsNoSecond; frontend/tcell/termhold_unix_test.go TestViHoldTermios, TestTermHoldNoTerminal, TestTakeHeldSignals.
- Found by: fixd445 agent

<a id="D460"></a>

### D460 -- Regex: `\>$` matches at the end of a line in govi only [KEEP]
- Kind: behavioral (nvi bug)
- Operation(s): a word-end assertion followed by `$`
- Fixture: a line `abc`
- Keys: `:%s#\>$#X#g`
- nvi: "No match found". Spencer's engine steps assertions one at a time (BOW/EOW before the end-of-line state), so `\>$`, `\<^`, `\<\<` fail where the position satisfies both.
- govi: `abcX` (the assertions are closed to a fixed point).
- Reproduced: fixd445 agent (conformance fuzzer TestRegexBREFuzz, GOVI_REGEX_FUZZ_SEED=1796843517260694000), re-run by the main session, 2026-12-09; the D453 agent counted 106 such cases against Spencer
- Notes: proposed keep govi (nvi bug). TestRegexBREFuzz uses a time-based seed, so it fails now and then on this category until the fuzzer skips it or the keep is decided.
- **Decided (user, 2026-12-09):** keep govi (nvi bug). TestRegexBREFuzz should stop counting this category as a divergence.
- The regex fuzzer (internal/conformance regex_fuzz_d460_test.go, d460Explains) counts a trial whose pattern has a word assertion next to another assertion as kept when contents or the exit status differ (2026-12-09).
- Found by: fixd445 agent

<a id="D461"></a>

### D461 -- U+0085 and U+00A0 split file-name arguments [FIXED]
- Kind: behavioral
- Operation(s): file-name arguments containing Unicode spaces
- Fixture: any file
- Keys: `:f a\u0085b` and `:f a\u00a0b`
- nvi: `a\x85b: name changed, ...` and `a\u00a0b: name changed, ...` (splits on blanks only).
- govi: `Usage: f[ile] [name].` for both: strings.Fields (engine/argvexp.go) splits on every Unicode space.
- Reproduced: fixuni agent (goterm), 2026-12-09
- Fixed (2026-12-09, user: lean on Grok): ex arguments and file names split on space and tab only, as nvi's isblank does (this nvi build has no wide-character support): `:f a\u0085b` and `:f a\u00a0b` rename the file, and U+2028, U+3000, form feed and vertical tab stay inside a word too. The ex parser, file-name and shell argument splits, `:k`, `:tag`, `:unab`, `:exu`, `:viu`, `:display`, `:q` and `:cs` use the blank test; `:set` and `:map` already did. `:cs` keeps nvi's isspace for its subcommand word but never splits a UTF-8 character. Left: the status line of a name holding U+0085, U+2028 or U+3000 shows the character where this nvi build prints its bytes (locale/build, not counted); `:cs kill` of U+00A0 followed by `1` names the argument where nvi prints atoi's 0; `:!` still trims space and tab at both ends; [D472](#D472). Tests: engine/blankargv_test.go TestSplitExBlanks, TestShellArgv, TestFileArgKeepsUnicodeSpace, TestMarkUnicodeSpace, TestDeleteLeftoverUnicodeSpace, TestQuitUnicodeSpace, TestExUsageUnicodeSpace, TestTagUnicodeSpace, TestUnabbreviateUnicodeSpace, TestDisplayFormFeed, TestCscopeUnicodeSpace.
- Found by: fixuni agent

<a id="D462"></a>

### D462 -- Completion fails again after completing an NFD name [FIXED]
- Kind: behavioral
- Operation(s): filec completion of decomposed (NFD) names, twice
- Fixture: files `cafe\u0301x1`, `cafe\u0301x2`; `:set filec=@`
- Keys: `:e caf@@`
- nvi: the second `@` lists both names.
- govi: the first `@` leaves NFC `caf\u00e9x` (replaceColonWord normalizes the colon line); the second rings the bell, because globFileNames compares the NFC word with the NFD names by HasPrefix.
- Reproduced: fixuni agent (goterm), 2026-12-09
- Fixed (2026-12-09, user: lean on Grok): file-name completion compares the typed word and the directory names as bytes or in NFC and puts the directory entry on the colon line as stored, so `:e caf@@` with `cafe\u0301x1` and `cafe\u0301x2` extends to the NFD prefix and the second `@` lists both; an NFC word completes to the stored NFD name. Tests: engine/filecomplete_test.go TestColonFileCompleteNFD, TestColonFileCompleteNFDSingle.
- Found by: fixuni agent

<a id="D463"></a>

### D463 -- A tab on the second row of a wrapped colon line [FIXED]
- Kind: cosmetic
- Operation(s): a literal tab on a colon line longer than the screen
- Fixture: 60 columns
- Keys: a colon line of 82 columns, then ^V Tab
- nvi: cursor at column 24 of the second row (tab stops counted from the row).
- govi: column 28 (counted from the start of the line, FormatColonLine).
- Reproduced: fixuni agent (goterm), 2026-12-09
- Notes: probably the same fix as [D424](#D424) (TAB_RESET).
- Fixed (2026-12-09, user: lean on Grok): a tab on a wrapped colon line takes its stops from the start of each screen row, as nvi's vs_line does (TAB_OFF counts from the row's column 0): on 60 columns, `:` plus 81 letters then ^V Tab leaves the cursor at column 24 of the second row. The painted ex prompt wraps the same way; the cooked `Q` line already matched (the tty expands the tab). Tests: engine/colonfold_test.go TestFormatColonLineSecondRowTab, TestFormatColonLineTabAfterWrap, TestColonDisplaySecondRowTab, TestColonTabSecondRow, TestColonTabMidSecondRow; frontend/tcell/colonfold_test.go TestFrontendColonTabSecondRow.
- Found by: fixuni agent

<a id="D464"></a>

### D464 -- Combining marks take a column of their own [FIXED]
- Kind: cosmetic
- Operation(s): display of combining characters
- Fixture: a line `e\u0301`; files `cafe\u0301x` (NFD)
- Keys: open the file; or a filec listing of the names
- nvi: not comparable (the local build shows bytes); its KEY_COL also gives a zero-width character one column and draws it on a space.
- govi: the mark gets its own blank cell (`cafe x`): runeWidth gives U+0301 width 1, and tcell draws a space for it, so the accent is lost.
- Reproduced: fixuni agent and the G-11 verification (goterm), 2026-12-09
- Notes: Gemini review G-11 part 2.
- Fixed (2026-12-09, user: keep govi): a combining mark (Mn, Me) has width 0 and is drawn on the preceding character, in buffer rows, the colon line, the ex prompt, messages and both frontends; `|`, `$`, `l` and `h` do not stop on it and `x` deletes it with its letter. On purpose govi does not follow nvi's KEY_COL / vs_line.c, which give a zero-width character a column and draw it after a space (the local nvi shows bytes, `e x81x`). Left: [D474](#D474); spacing marks (Mc) stay width 1; a mark whose base is on the previous wrapped row is not drawn. Tests: engine/combining_test.go TestCombiningMarkWidth, TestCombiningMarkMotions; engine/colonfold_test.go TestWalkDisplayStringCombiningMark; frontend/grid/widestatus_test.go TestGridCombiningMark; frontend/tcell/widestatus_test.go TestFrontendCombiningMark.
- Found by: Gemini code review (G-11), fixuni agent

<a id="D465"></a>

### D465 -- `u` with nothing to undo is silent under `verbose` [FIXED]
- Kind: cosmetic
- Operation(s): `u` in vi mode with verbose set
- Fixture: `hello`, `world`
- Keys: `:set verbose`, `u` (also after `:s/zzz/y/`)
- nvi: "No changes to undo" on the bottom row (common/log.c log_backward uses M_BERR, which msg.c prints when verbose is set).
- govi: rings the bell only (engine/vi.go doUndoCommand); `:u` already checks verbose.
- Reproduced: fixd456 agent (goterm), 2026-12-09
- Fixed (2026-12-09, user: lean on Grok): nvi's M_BERR rule: in vi mode without verbose it only rings; with verbose, or in ex mode, it shows the message and adds no bell. vi `u` with nothing to undo or redo shows "No changes to undo" / "No changes to re-do" under verbose; a vi `u` flips the direction before the attempt (v_undo.c), `:u` and `.` only after success. Bare Escape is "Already in command mode"; a count then Escape only rings and cancels the count (`5<Esc>x` deletes one character); `d<Esc>` cancels silently. `100dd` past the end ("The file is empty"), the early `r` failures, the empty colon-edit window and verbose motion errors follow the same rule (this also covers [D416](#D416)'s bell for motions). Tests: engine/berr_d465_test.go TestViUndoBoundaryVerbose, TestViEscapeVerbose, TestDoubledOpPastEndVerbose, TestReplaceCountVerbose; engine/cedit_test.go TestCeditEmptyBufferAndEmptyLineMessages; engine/motionempty_test.go.
- Found by: fixd456 agent

<a id="D466"></a>

### D466 -- `:q` inside `:g` quits instead of failing [FIXED]
- Kind: behavioral
- Operation(s): a file- or screen-changing command in the body of `:g`
- Fixture: `hello`, `world`
- Keys: script `g/h/s/h/j/|w|q`
- nvi: exit 1, "script, 1: Global/v command running when the file/screen changed", then "Ex command failed: pending commands discarded" (ex/ex.c).
- govi: the buffer is clean after `|w`, so `:q` quits (before [D456](#D456) it refused with "No write since last change" because the buffer was wrongly still modified).
- Reproduced: fixd456 agent (batch), 2026-12-09
- Fixed (2026-12-09, user: lean on Grok): a `:g` or `:v` body command that quits, switches files or switches screens runs, then fails with "Global/v command running when the file/screen changed" and "Ex command failed: pending commands discarded"; the rest of the global and the script stop, as ex.c's SC_EXIT / SC_FSWITCH / SC_SSWITCH check does. `g/h/s/h/j/|w|q` exits 1 and leaves `jello` / `world`. A command that fails first (`:q` on a modified buffer, `:n` with no next file) does not get the global line. An addressed `@` reports "@ with range running when the file/screen changed". Left: `:q` on a modified buffer keeps govi's wording ([D194](#D194), kept); [D473](#D473). Tests: engine/globalfs_d466_test.go TestGlobalFileScreenQuit, TestGlobalFileScreenSwitch, TestGlobalFileScreenViAndEx, TestGlobalScreenCommands, TestAddressedAtFileScreen; cmd/govi/batchglobal_test.go TestRun_exBatchGlobalFileScreen.
- Also (hunt2, 2026-12-10): an ordinary `q|p` outside `:g` is [D495](#D495).
- Rechecked 2026-12-29: `:g/v/e! f` from vi shows the global message with its period, the file status below it and the continue prompt, as nvi does (the period was once missing). For a new screen (`:g/four/E f`) nvi draws the message over and asks on a row between the screens; govi shows it on the new screen's status row.
- Found by: fixd456 agent

<a id="D467"></a>

### D467 -- A colon line taller than the screen shows its start, not the cursor [FIXED]
- Kind: cosmetic
- Operation(s): a colon line longer than rows times columns
- Fixture: any file
- Keys: on a 6x20 screen, `:` followed by 130 `b`s
- nvi: scrolls so the cursor stays on the last row, just past the text; the screen shows the tail of the line (last row 11 `b`s, cursor (5,11)).
- govi: the terminal and the GoVi.app grid draw from the start of the line and fill every row; the cursor is parked at (5,11) in the middle of a full row and the tail is off screen (frontend/tcell/screen.go wrapColonLine).
- Reproduced: fixgrid agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): the terminal keeps scrolling a colon line taller than the screen, so the cursor stays on the last row past the text; when the line gets shorter the rows stay until the cursor's row would be above the top. Left: the GoVi.app grid shows the same tail but keeps no rows between frames, so a shrinking line gives its rows back. Tests: frontend/tcell/colontall_test.go TestFrontendColonTallerThanScreen, TestGridColonTallerMatchesTcell; frontend/grid/colontall_test.go TestColonTallerThanWindow.
- Found by: fixgrid agent

<a id="D468"></a>

### D468 -- A cscope that exits mid-query keeps its connection [FIXED]
- Kind: behavioral
- Operation(s): `:cs find` when cscope dies
- Fixture: a mock cscope that writes `partial` and exits
- Keys: `:cs add <dir>`, then `:cs find g zz`
- nvi: `<dir>: "partial"`, then `Error: <dir>: Input/output error.`; parse's io_err calls terminate, which drops the connection.
- govi: `Error: <dir>: EOF.` and the connection stays (`connections=1`); a later `:cs kill` reaps it at once.
- Reproduced: fixd452 agent (mock cscope), 2026-12-09
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): a cscope that exits during parse shows the fragment already read as `<dir>: "..."`, then `Error: <dir>: Input/output error`, drops that connection, and does not query later ones. Left: [D491](#D491). Tests: engine TestCscopeDiesMidQueryD452, TestCscopeDieNewlineD468, TestCscopeDieStopsLaterConnectionsD468.
- Found by: fixd452 agent

<a id="D469"></a>

### D469 -- cscope output before the count line is discarded [FIXED]
- Kind: behavioral
- Operation(s): `:cs find` when cscope prints lines that are not `cscope: N lines`
- Fixture: a mock cscope that prints `noise` forever, or 300KB of `x` with no newline then `cscope: 0 lines`
- Keys: `:cs find g zz`
- nvi: reads with a 2048-byte fgets; each line that is not the count line is shown as `<dir>: "..."`, and the screen fills to `Press any key to continue [q to quit]`.
- govi: those lines are discarded. Endless `noise` never returns and the screen stays on `:`; for the 300KB of `x` the count shares its newline, so govi says `No matches for query`.
- Reproduced: fixd452 agent (mock cscope), 2026-12-09
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): lines before `cscope: N lines` are shown as `<dir>: "..."` in 2047-byte chunks (nvi's fgets); the count has to start a chunk and end with a newline. A full vi screen waits at `Press any key to continue [q to quit]`; a key reads more. Left: [D490](#D490). Tests: engine TestParseCscopeCountD469, TestCscopeNoiseBeforeCountD469, TestCscopePreambleChunksD469, TestCscopeEndlessNoisePagesD469, TestCscopePageSpaceThenQuitD469, TestCscopeGluedCountPagesD469, TestCscopeQueryStderrFloodD452.
- Found by: fixd452 agent

<a id="D470"></a>

### D470 -- A colon line with a tabstop larger than the screen [KEEP]
- Kind: cosmetic
- Operation(s): a literal tab on the colon line with a huge tabstop
- Fixture: any file; 40x8
- Keys: `:set ts=1000000000`, then `:` ^V Tab `X`
- nvi: the bottom row is `:`, the cursor is at column 1, the text stays put and `X` is not drawn: vs_columns counts the whole tab and vs_refresh refills instead of scrolling that far (HALFTEXT).
- govi: the tab is cut at the margin, the screen scrolls one row and `X` is at column 0 of the next row (as nvi does for `ts=100`).
- Reproduced: fixd463 agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09):** keep govi (nvi's result is a refresh bailout).
- Found by: fixd463 agent

<a id="D471"></a>

### D471 -- `:E` of another file with an unusable recovery directory [FIXED]
- Kind: cosmetic
- Operation(s): `:E file` when recdir is not writable
- Fixture: recdir mode 0500; a.txt, b.txt
- Keys: `vi a.txt`, dismiss the report, `:E b.txt`
- nvi: the overlay is "Error: `<recdir>`: Permission denied.", a padded "b.txt ... ." line, "b.txt: unmodified: line 1", then "Press any key to continue: ".
- govi: the overlay is the two recovery lines and "Press any key to continue: "; the new file's text is already drawn and its status is not in the overlay.
- Reproduced: fixd455 agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): the overlay is "Error: `<recdir>`: Permission denied.", the new screen's modeline over the second message with its period at the old end ("b.txt ... ."), the file status, then "Press any key to continue:", none of it in inverse video; the new screen's rows show the old text until the key, and when the new screen opens above, the old screen shows its modeline until then. Left: `:vs` gets the overlay order but not the old text. Test: engine/recoveryopen_test.go TestRecoveryOpenSplitOverlayD471.
- Found by: fixd455 agent

<a id="D472"></a>

### D472 -- `:k` with a non-ASCII mark name [KEEP]
- Kind: behavioral
- Operation(s): `:k` (`:mark`) with a multibyte character
- Fixture: any file
- Keys: `:k \u00e9`
- nvi: "Mark names must be a single character." (ex_mark.c checks the argument's byte length; this build has no wide-character support).
- govi: sets the mark.
- Reproduced: fixd461 agent (goterm), 2026-12-09
- Notes: an artifact of nvi's byte-only build; a wide-character nvi takes it. Probably keep govi.
- **Decided (user, 2026-12-09):** keep govi (an artifact of nvi's byte-only build).
- Found by: fixd461 agent

<a id="D473"></a>

### D473 -- `vi -e -s` on a terminal runs as a script [FIXED]
- Kind: behavioral
- Operation(s): `-e -s` with stdin a terminal
- Fixture: `hello`, `world`
- Keys: on a tty, `vi -e -s f`, then type `g/h/s/h/j/|w|q`
- nvi: stdin is a tty, so this is not a script (G_SCRIPTED is `!isatty(stdin)`, cl/cl_main.c): the two global messages have no `script, 1:` prefix and the exit status is 0.
- govi: treats `-s` as a script: `script, 1:` on both lines, exit 1. The file is the same (`jello`, `world`).
- Reproduced: fixd465 agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): ex input is a script when stdin is not a terminal (nvi G_SCRIPTED), not because of -s. On a terminal, -s is silent only: messages have no "script, N:" prefix, a failed command does not exit 1, and :q exits 0. Redirected stdin still prefixes errors and exits 1 on the first failure. Left: [D485](#D485). Test: cmd/govi/startenv_test.go TestRun_exDashSOnTTYD473.
- Found by: fixd465 agent

<a id="D474"></a>

### D474 -- `w` does not move off a letter with a combining mark [FIXED]
- Kind: behavioral
- Operation(s): `w` (and `f` of a mark) on decomposed text
- Fixture: a line `e\u0301x`
- Keys: cursor on `e`, `w`
- nvi: fword (vi/v_word.c) stops on the mark (inword is false for it); on this build the cursor goes to the mark's column.
- govi: the motion targets the mark, then command mode snaps back onto `e`, so `w` does not move. `dw` leaves the same buffer as nvi (the mark and `x`).
- Reproduced: fixd462 agent (goterm), 2026-12-09
- Notes: a side effect of [D464](#D464) (marks have no column of their own in govi); `w` should go on to `x`.
- **Decided (user, 2026-12-09):** fix: `w` moves on.
- Fixed (2026-12-09, user: fix: w moves on): a letter with combining marks is one character for w W e E b B, the operator word motion and f t F T, as a precomposed letter is (consistent with [D464](#D464), where x deletes a mark with its letter): w on e+U+0301+x y goes to y; dw, cw and de take the marks with their letter (nvi's buffer differs here: its fword stops on the mark); f of a mark lands on the letter it is drawn on and ; moves on. Test: engine/keysdisp_test.go TestCombiningMarkWordMotions.
- Found by: fixd462 agent

<a id="D475"></a>

### D475 -- `L` with a count on a screen the file does not fill [KEEP]
- Kind: behavioral
- Operation(s): `[count]L` when the file ends above the bottom row
- Fixture: `["a b","c d","e f","g h","i j","k l"]`, 10-row screen
- Keys: `"4L"` ; `"5L"` ; `"6L"` ; `"7L"` ; `"8L"`
- nvi: lines 6, 5, 4, 3, 2: vs_sm_position P_BOTTOM takes row TMAP-cnt directly when it holds a real line, so `3L` goes to line 4 but `4L` goes back to line 6.
- govi: counts back from the last real row: lines 3, 2, 1, then `7L` and `8L` fail.
- Reproduced: fixmotion agent (goterm), 2026-12-09
- Notes: looks like an nvi bug (the count jumps back); proposed keep govi.
- **Decided (user, 2026-12-09, round 2):** keep govi: nvi's jump back is a bug.
- Found by: fixmotion agent

<a id="D476"></a>

### D476 -- The undo report after a counted `o` [FIXED]
- Kind: cosmetic
- Operation(s): `u` after `[count]o`
- Fixture: `["alpha beta gamma","one two three"]`
- Keys: `"w3ox\x1bu"` ; `"w3ox\ry\x1bu"`
- nvi: no message ; "1 line changed; 6 lines deleted".
- govi: "3 lines changed; 3 lines deleted" ; "6 lines changed; 6 lines deleted" (the same before the D292 fix).
- Reproduced: fixmotion agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): undo and redo of a counted insert count a change only for the line nvi db_sets (the line `o`/`O` opened, or the line `cc`/`S` left) and a delete or add for every appended line: `w3ox<Esc>u` is "1 line changed; 3 lines deleted" (silent at the default report), `w3ox<CR>y<Esc>u` "1 line changed; 6 lines deleted". Also checked against nvi: `:a`, `:s` splitting a line, `3J`, `A` with newlines, `cc`, `p`, `:co`, `O`, redo. Tests: engine/report_d476_test.go TestUndoReportCountedInsertD476, TestUndoReportEmptyFileOpenD476.
- Also (hunt1, 2026-12-10): the `u` and `u u` reports match for 182 command forms except those that end in ex text input ([D500](#D500)); `U`'s count is [D504](#D504).
- Found by: fixmotion agent

<a id="D477"></a>

### D477 -- A new split screen starts with no alternate file name [FIXED]
- Kind: behavioral
- Operation(s): `#` and `^^` in a screen made by `:E` (and other splits)
- Fixture: a.txt, b.txt
- Keys: `vi a.txt`, `:e b.txt`, `:E`, `:!echo alt=#`
- nvi: "alt=.../a.txt": screen_init (common/screen.c) copies the alternate name into the new screen.
- govi: "No filename to substitute for #": newSiblingScreen copies no alternate (engine/screen.go says it starts with none).
- Reproduced: fixfiles agent (goterm), 2026-12-09
- Notes: related to [D040](#D040) (`^^` in a new `:E` screen), left for discussion.
- **Decided (user, 2026-12-09, round 2):** follow nvi (this settles the `#` half of D040).
- Fixed (2026-12-09, user: follow nvi): a new screen copies the old screen's alternate file name (nvi screen_init). `:E` and `:vs` with a file, and `:N` / `:Prev` with no file arguments, set that name to the target first (ex_edit); `:N` with file names and `:Tag` do not. `^^` then uses that name, as in nvi ([D040](#D040): `:E b.txt` then `^^` re-edits b.txt; `:e b.txt`, `:E`, `^^` edits a.txt in both). Tests: engine/altscreen_d477_test.go TestSplitScreenCopiesAltD477, TestTagNewScreenKeepsAltD477; TestEditNewScreenSetsAltName.
- Found by: fixfiles agent

<a id="D478"></a>

### D478 -- `-c` with a `-t` tag that is not found loses the tag error [FIXED]
- Kind: cosmetic
- Operation(s): `-c` with a missing `-t` tag
- Fixture: f.txt (`one`, `two`, `three`), a tags file
- Keys: `vi -c p -t nosuch f.txt`
- nvi: "nosuch: tag not found", then "three", then "Press Enter to continue:".
- govi: "three" and the prompt only; the tag error is not in the startup output.
- Reproduced: fixstartout agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): `vi -c p -t nosuch f.txt` prints "nosuch: tag not found", then "three", then "Press Enter to continue:" (the screen stays ex's through the tag lookup, common/main.c). Test: cmd/govi TestRun_tagNotFoundWithCommandD478.
- Found by: fixstartout agent

<a id="D479"></a>

### D479 -- Ex mode with a `-t` tag that is not found: no prompt [FIXED]
- Kind: cosmetic
- Operation(s): `vi -e -t` with a missing tag
- Fixture: f.txt, a tags file
- Keys: `vi -e -t nosuch f.txt`
- nvi: "nosuch: tag not found", then "Press Enter to continue:" before the first ":".
- govi: the error, then ":" straight away.
- Reproduced: fixstartout agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): `vi -e -t nosuch f.txt` prints the tag error and waits at "Press Enter to continue:" before the first ":". Test: cmd/govi TestRun_exTagNotFoundStartupD479.
- Found by: fixstartout agent

<a id="D480"></a>

### D480 -- Q mode: the status line of `:e` comes before the rest of the line's output [FIXED]
- Kind: cosmetic
- Operation(s): `:e file|cmd` in ex mode
- Fixture: f.txt, g.txt (`g1`, `g2`)
- Keys: `Q`, `e g.txt|p`
- nvi: "g2", then "g.txt: unmodified: line 2", then ":".
- govi: the status line first, then "g2".
- Reproduced: fixstartout agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): in Q mode `e g.txt|p` prints `g2` and then the file-entry status (nvi SC_STATUS, printed at the next ex loop). The text stays govi's "N lines, M characters" ([D193](#D193) KEEP). Silent and batch sessions omit it, so the first `:f` says "new file". Left: the recovery status is not routed this way. Tests: engine TestExFileStatusAfterOutputD480, TestExFileStatusSilentD480.
- Found by: fixstartout agent

<a id="D481"></a>

### D481 -- `:version` in ex mode and startup files has no final period [KEEP]
- Kind: cosmetic
- Operation(s): `:version` outside vi mode
- Fixture: any file
- Keys: `Q`, `ve` ; `EXINIT=ve vi f.txt`
- nvi: "... University of California, Berkeley." (ex/ex_version.c has the period; vi mode drops and re-adds it).
- govi: no final period (engine/version.go); govi's version text is its own. Since 2026-12-13 it also has no CSRG/Berkeley attribution at all ([D135](#D135)).
- Reproduced: fixstartout agent (goterm), 2026-12-09
- **Decided (user, 2026-12-09, round 2):** keep govi: govi's version text is its own.
- Found by: fixstartout agent

<a id="D482"></a>

### D482 -- Keys typed ahead at the startup prompt are lost after `Q` [FIXED]
- Kind: behavioral
- Operation(s): typeahead across the startup Press Enter prompt and `Q`
- Fixture: f.txt (`one`, ...)
- Keys: `vi -c zzz f.txt`, then `"\rQ1p\r"` in one burst
- nvi: runs `Q` and then `1p` (":one"); its prompt sits one row higher than govi's.
- govi: reaches ex mode, but `1p\r` is lost and nothing is printed.
- Reproduced: fixstartout agent (goterm), 2026-12-09
- Notes: compare [D178](#D178) (keys in the same burst as `Q`).
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): `vi -c zzz f.txt` then `"\rQ1p\r"` runs `Q` and then `1p`: keys queued at `Q` go to the ex reader, and a tty line feed (tcell's Ctrl-J) is a newline there. Left: govi echoes `:1p` on its own row where nvi overwrites the prompt (`:one`). [D178](#D178) (keep govi) still holds. Tests: frontend/tcell TestEventBytesCtrlJIsNewlineD482, TestPopAheadLineD482, TestProcessEventsTypeaheadD482; engine TestExTypeaheadViReturnsD178.
- Found by: fixstartout agent

<a id="D483"></a>

### D483 -- A capitalized name for a command without a new-screen form is accepted [FIXED]
- Kind: behavioral
- Operation(s): `:F`, `:Fi`, `:T`, `:Fz` and other capitalized names of commands that have no new-screen form
- Fixture: any file
- Keys: `:F` ; `:Fi` ; `:T x` ; `:Fz` (vi or batch)
- nvi: "The F command is unknown", "The Fi command is unknown", "The T command is unknown", "The Fz command is unknown". A capital asks for a new screen; on a command without one nvi reports it unknown, keeping the capital; print and preserve are the exceptions (ex/ex.c, "Test for a newscreen associated with this command").
- govi: `:F` and `:Fi` run `:file`, `:T x` runs `:t` ("x: bad line specification"), `:Fz` says "The fz command is unknown" in lower case. lookupName clears the new-screen request for every such command, not only print and preserve.
- Reproduced: fixexonly agent (batch, vi), 2026-12-09
- Notes: the ex-screen case of `:Vi` / `:Visual` is fixed with [D349](#D349).
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): a capital on a command with no new-screen form is unknown, with the capital kept ("The F command is unknown", "The Fz command is unknown", `:Vs` too), in vi, Q and batch; print and preserve still run (ex/ex.c "Test for a newscreen associated with this command"). The [D349](#D349) ex-screen rules are unchanged. Test: engine/excmdname_test.go TestExCapitalNameD483.
- Found by: fixexonly agent

<a id="D484"></a>

### D484 -- With `ignorecase`, a back-reference matches text of the other case [FIXED]
- Kind: behavioral
- Operation(s): back-references (`\1`...`\9`) under `ignorecase`
- Fixture: f.txt (`xDd`, `xdd`)
- Keys: batch `set ic` ; `%s/\(d\)\1/Z/` ; `%p`
- nvi: `xDd`, `xZ`: the group matches case-insensitively, but the back-reference compares the captured text exactly (Spencer regex, memcmp).
- govi: `xZ`, `xZ`: the back-reference compares without case, as vim and glibc do.
- Reproduced: fixexonly agent (TestRegexBREFuzz seed 1796869681356572000, `set ic`, `%s#.\(.\)\1\(.\)#\1#g` on `| Dd[`), main session (batch), 2026-12-09
- Notes: TestRegexBREFuzz can fail on it at random until it is fixed or kept with a skip.
- **Decided (user, 2026-12-09, round 2):** follow nvi: the back-reference compares the captured text exactly.
- Fixed (2026-12-09, user: follow nvi): with ignorecase a back-reference compares the captured text exactly, as Spencer's memcmp (regex/engine.c backref); the group itself still folds case. engine/regex btBackref; the prescreen keeps classes (still sound: the captured text already matched the group). Tests: engine TestSubstIgnoreCaseBackref; engine/regex TestBackrefPrescreenIgnoreCase; conformance TestRegexConformance ic-backref-*; TestRegexBREFuzz seed 1796869681356572000 passes.
- Found by: fixexonly agent

<a id="D485"></a>

### D485 -- `vi -e -s` at a terminal runs headless: `:vi` fails and text input does not autoindent [FIXED]
- Kind: behavioral
- Operation(s): `vi -e -s` (or `ex -s`) with stdin a terminal
- Fixture: f.txt
- Keys: `vi -e -s f.txt`, then `vi` ; or `set ai`, `a`, an indented line, a second line, `.`
- nvi: the ex screen is a real terminal screen, so `:vi` enters vi; text input autoindents, since nvi clears TXT_AUTOINDENT only when G_SCRIPTED (stdin not a terminal) is set.
- govi: `-s` always uses the headless batch host: `:vi` says "Vi's standard input and output must be a terminal" and exits 1; a/i/c do not autoindent.
- Reproduced: fixstartenv agent (code reading after the D473 fix), 2026-12-09
- Notes: [D473](#D473) fixed the message prefix and exit status for this case. Also: vi with redirected stdin does not make a later `Q` a script, where nvi does.
- **Decided (user, 2026-12-09, round 2):** follow nvi (low importance).
- Fixed (2026-12-09, user: follow nvi, low importance): `vi -e -s` at a terminal is silent (autoprint, prompt, verbose, warn off; no startup files) on the real ex screen, so `:vi` enters vi and a/i/c autoindent. Redirected stdin stays the headless batch host. Vi with redirected stdin is G_SCRIPTED: a later `Q` reads a script ("script, N:", exit 1 on the first failure). Left: nvi also reads vi keys from that stdin (cl/cl_read.c). Tests: engine TestExSilentNotScriptedD485; frontend/tcell TestScriptedExFeedStopsD485; cmd/govi TestRun_exDashSOnTTYD473, TestRun_viScriptedStdinD485.
- Found by: fixstartenv agent

<a id="D486"></a>

### D486 -- `!` is taken as a force flag on ex commands that have none [FIXED]
- Kind: behavioral
- Operation(s): `!` after print, number, `>`, `<`, copy, move, k, mark and other commands whose nvi syntax string has no `!`
- Fixture: a 3-line file (`a`, `b`, `c`)
- Keys: `:2p!` ; `:2nu!` ; `:2>!` ; `:2co! 0` ; `:2k! x`
- nvi: the `!` is left over as an argument: "Usage: [line [,line]] p[rint] [count] [#l]." (likewise nu and `>`), "! 0: bad line specification." for `:co`, "Usage: [line] k key." for `:k`; nothing changes.
- govi: ignores the `!` and runs the command (prints `b`, shifts line 2, copies line 2 to the top, sets the mark).
- Reproduced: fixbuffers agent (goterm), 2026-12-09
- Notes: govi keeps a list of exceptions in parseEx; a rule from nvi's syntax strings (ex/ex_cmd.c) would cover #, <, =, args, display, file, list, move, mark, open, preserve, resize, shell, source, t, undo, unabbreviate, version, z and the usage commands too. edit, ex, next, vi-mode visual and vsplit take `!` through a special case in ex/ex.c. Related: [D286](#D286).
- **Decided (user, 2026-12-09, round 2):** follow nvi, using nvi's command table to decide which commands take `!`.
- Fixed (2026-12-09, user: follow nvi, using nvi's command table): `!` is the force flag only for a command with `!` in its ex_cmd.c syntax string (a new bang field in exCmds) and for edit, ex, next, vi-mode visual and vsplit; for every other command it is left as the argument, giving nvi's usage messages (`:2p!`, `:2nu!`, `:2>!`, `:0z!`, `:50z!`), "! 0: bad line specification" (`:co`, `:t`, `:m`) and "Usage: [line] k key" (`:2k! x`; `:k` now takes exactly one word). `:gui!` (govi-only) is now "Usage: gui". Left: [D165](#D165) `:unmap` usage, [D169](#D169) `:ab!` word check, [D494](#D494). Test: engine/excmdname_test.go TestExBangSyntaxD486.
- Found by: fixbuffers agent

<a id="D487"></a>

### D487 -- Cursor after a pending ^V on the colon line [FIXED]
- Kind: cosmetic
- Operation(s): ^V on the `:` command line
- Fixture: any file
- Keys: `:ab^V`
- nvi: shows `:ab^` with the cursor on the `^` (column 3).
- govi: shows `:ab^` with the cursor after it (column 4).
- Reproduced: fixbuffers agent (goterm), 2026-12-09
- Notes: [D050](#D050) fixed the same thing in insert mode.
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): a pending ^V on the `:` `/` `?` `!` prompts and on the ex input line of an a/i/c from vi shows `^` with the cursor on it, also in the last column (no extra row), at the start of a new row and on a leftright line (View.ColonLiteralNext, engine.ColonCursorText; terminal and GUI). Test: frontend/tcell/colonlnext_test.go TestFrontendColonLiteralNextCursor.
- Found by: fixbuffers agent

<a id="D488"></a>

### D488 -- nvi drops a character where it wraps long output in the vi overlay [KEEP]
- Kind: cosmetic
- Operation(s): ex output longer than the screen width, in vi (`:z=` on a narrow screen)
- Fixture: any file of 10+ lines
- Keys: a 10x30 screen, `:5z=`
- nvi: each 40-hyphen line shows as 30 + 9 hyphens: vi/vs_msg.c vs_output, cutting a line at the screen width, still skips the `\n` that memchr found, so one character is lost at each wrap. Looks like an nvi bug.
- govi: shows 30 + 10.
- Reproduced: fixz agent (goterm), 2026-12-09
- Notes: proposed keep (nvi bug).
- **Decided (user, 2026-12-09, round 2):** keep govi (nvi bug).
- Found by: fixz agent

<a id="D489"></a>

### D489 -- Text behind the overlay when ex output scrolls up over a screen not at the top of the file [KEEP]
- Kind: cosmetic
- Operation(s): multi-line ex output in vi (`:p` of a range, `:z`) with the screen scrolled
- Fixture: a 40-line file (`l01`...`l40`)
- Keys: 24x80, `30G:31,33p` (also `:31z3`); likewise `:set nu|5,7p`
- nvi: the text rows behind the overlay stay where they were (l08 at the top, the overlay covering the bottom rows); after `:set nu` they are not redrawn with numbers before the overlay.
- govi: the rows behind it are scrolled (l11 at the top), and shown with numbers.
- Reproduced: fixz agent (goterm), 2026-12-09
- Notes: the screen and cursor after the overlay is dismissed are the same in both. Not specific to `:z`; compare [D071](#D071).
- **Decided (user, 2026-12-09, round 2):** keep govi: a transient picture; the screen after it is the same.
- Found by: fixz agent

<a id="D490"></a>

### D490 -- `q` at a cscope preamble page drops the connection [KEEP]
- Kind: behavioral
- Operation(s): `:cs find` while a cscope writes lines before its count line, then `q` at the page prompt
- Fixture: a mock cscope that prints `noise` forever
- Keys: `:cs add <dir>`, `:cs find g zz`, at `Press any key to continue [q to quit]` press `q`
- nvi: vs_wait sets G_INTERRUPTED, but parse does not look at it and keeps calling fgets; a child that writes forever never returns (the editor hangs).
- govi: drops the connection, says "Interrupted", and the editor comes back.
- Reproduced: fixshell agent (code reading, goterm up to the prompt), 2026-12-09
- Notes: proposed keep (nvi hangs). Related: [D469](#D469).
- **Decided (user, 2026-12-09, round 2):** keep govi (nvi hangs).
- Found by: fixshell agent

<a id="D491"></a>

### D491 -- A cscope that exits after the count line, before its `>> ` prompt [FIXED]
- Kind: behavioral
- Operation(s): `:cs find` against a cscope that exits after answering
- Fixture: a mock cscope that prints `>> `, reads one query, prints `cscope: 0 lines`, and exits
- Keys: batch `cscope add <dir>` ; `cscope find g zz` ; `display connections`
- nvi: exit 1 with no cscope message: read_prompt (ex/ex_cscope.c) calls terminate and returns 1; `display connections` does not run.
- govi: exit 1 with `script, N: <dir>: EOF`; that path does not remove the connection.
- Reproduced: fixshell agent (batch), 2026-12-09
- Notes: compare [D468](#D468) (exit during parse, now fixed).
- **Decided (user, 2026-12-09, round 2):** follow nvi.
- Fixed (2026-12-09, user: follow nvi): a cscope that prints the count and exits before `>> ` is dropped with no message (nvi read_prompt calls terminate), later connections are not queried and a command after `|` does not run. Left: `cscope add` when the first `>> ` never arrives still says "\<dir>: EOF" (nvi: no message). Test: TestCscopeEOFBeforePromptD491.
- Found by: fixshell agent

<a id="D492"></a>

### D492 -- `leftright` with tabs hangs nvi [KEEP]
- Kind: behavioral
- Operation(s): `leftright` on a long line of tabs
- Fixture: a line such as `a<Tab>b<Tab>c<Tab>...u`, longer than the screen
- Keys: `:set leftright sidescroll=3`, then `$`
- nvi: vs_paint recurses forever (the map comes back empty, nvi lays it out again and repaints; 9000+ paints logged): it hangs or crashes.
- govi: draws the shifted row and puts the cursor on the last column.
- Reproduced: fixleftright agent (goterm, instrumented nvi), 2026-12-09
- Notes: proposed keep (nvi bug). Related: [D143](#D143).
- **Decided (user, 2026-12-09, round 2):** keep govi (nvi hangs).
- Also (hunt1, 2026-12-10): another nvi failure in the leftright code, a SIGSEGV: [D505](#D505).
- Found by: fixleftright agent

<a id="D493"></a>

### D493 -- `leftright` with `number`: a shifted colon line repaints the text rows without line numbers [KEEP]
- Kind: cosmetic
- Operation(s): a colon line long enough to shift, with `leftright` and `number`
- Fixture: any file
- Keys: `:set leftright nu`, then `:` and about 75 characters
- nvi: repaints the text rows without line numbers (and without list's `$`), because the colon-line input flag is still set during the repaint.
- govi: keeps the line numbers on the text rows.
- Reproduced: fixleftright agent (goterm), 2026-12-09
- Notes: proposed keep (nvi bug). Related: [D143](#D143).
- **Decided (user, 2026-12-09, round 2):** keep govi (nvi bug).
- Found by: fixleftright agent

<a id="D494"></a>

### D494 -- `:*` accepts an address [KEEP]
- Kind: behavioral
- Operation(s): `:*` (execute a buffer) with a line address
- Fixture: a 3-line file
- Keys: batch `2*` ; `2*a` ; `2*!`
- nvi: "Usage: * [buffer]" (`*` has no address flags in ex/ex_cmd.c, so an address is a usage error).
- govi: "No previous buffer to execute" / "Buffer a is empty" / "Buffer ! is empty". `2@a` matches nvi.
- Reproduced: fixexcmd agent (batch), main session (batch), 2026-12-09
- Notes: related to [D486](#D486).
- Also (main session, 2026-12-09): plain `:*a` (no address) fails in nvi: the table entry has no address flags, so ex_at runs the buffer at line 0 (buffer `s/$/X/`, cursor on line 2: "No match found", command fails); `:@a` and govi's `:*a` run it on the current line (`bX`). POSIX gives both the same synopsis, `[2addr] @ buffer` and `[2addr] * buffer`: for each addressed line, set `.` and run the buffer (https://pubs.opengroup.org/onlinepubs/9799919799/utilities/ex.html). nvi's ex_at (shared by `@` and `*`) handles a range; only `*`'s table entry lacks E_ADDR2, which looks like an nvi bug.
- **Decided (user, 2026-12-09):** keep govi: `*` is `@`, with an optional range, as POSIX specifies; this also covers plain `:*` running on the current line.
- Found by: fixexcmd agent

<a id="D495"></a>

### D495 -- commands after a successful `q`, `wq` or `x` on a `|` line still run [FIXED]
- Kind: behavioral
- Operation(s): `|` after a quit that succeeds (`q`, `quit`, `q!`, `wq`, `wq!`, `x`, `xit`), outside `:g` / `:v` and an addressed `@`
- Fixture: `f.txt` = `alpha` / `beta` / `gamma` / `delta` (ex mode starts on `delta`)
- Keys: batch `q|p` ; `wq!|d|w` ; `x|s/delta/Z/|w` ; Q mode `:q|p`
- nvi: exits with no output and the file unchanged. After a successful quit nvi sets SC_EXIT / SC_EXIT_FORCE and, outside `:g` / `:v` and an addressed `@`, goes to rsuccess without running the rest of the line (ex/ex.c:1540-1569).
- govi: runs the rest. `q|p` prints `delta`; `wq!|d|w` rewrites the file without its last line; `x|s/delta/Z/|w` rewrites the last line as `Z`. exExecute keeps walking pipeRest after the quit (engine/ex.go:494-530).
- Reproduced: hunt2 (batch 3/3 for each form; Q-mode screen 1/1), main session (batch, HEAD 788fb7d), 2026-12-10
- Notes: not an nvi bug. Boundaries that already match: a quit refused for a modified buffer discards the rest in both (the refusal text is [D194](#D194)); `w|p` and `e g.txt|p` continue in both ([D319](#D319)). [D466](#D466) is the `:g` / `:v` case.
- Fixed (2026-12-10, follow nvi): a quit that succeeds (`q`, `quit`, `q!`, `wq`, `wq!`, `x`, `xit`) does not run the rest of a `|` line, including when the quit only closes one screen of a split. A refused quit still discards the rest. `:w` and `:e` still continue; `:g` / `:v` is unchanged ([D466](#D466)). Tests: engine/quitbar_d495_test.go TestQuitStopsBar, TestQuitBarBoundaries, TestQuitStopsBarInViAndQ.
- Found by: hunt2

<a id="D496"></a>

### D496 -- `:recover 2` with nothing to recover prints its M_INFO message in a script [FIXED]
- Kind: behavioral
- Operation(s): `:recover <name>` / `:rec <name>` in a batch script when there is no such recovery file
- Fixture: `f.txt` as in [D495](#D495), empty recover directory
- Keys: batch `recover 2` then `q!`
- nvi: no output, exit 1. "No files named %s, readable by you, to recover" is M_INFO (common/recover.c:716-719), which a script does not show; the script still stops.
- govi: prints `script, 1: No files named 2, readable by you, to recover`, exit 1. findRecovery returns the sentence as a plain error (engine/recovery.go:738).
- Reproduced: hunt2 (3/3 each for `recover 2` and `rec 2`), main session (batch, HEAD 788fb7d), 2026-12-10
- Notes: not an nvi bug. [D321](#D321) fixed this class for the tag and unmap messages; `:recover` was missed. Interactive Q prints the sentence in both.
- Fixed (2026-12-10, follow nvi): `:recover` with nothing to recover fails with the M_INFO sentence "No files named %s, readable by you, to recover"; a script does not print it and still stops. Interactive ex and a vi colon line still show it; `govi -r` is unchanged. Tests: engine/recovermsg_d496_test.go TestRecoverInfoSilentInScript, TestRecoverInfoShownInQ, TestRecoverInfoInVi.
- Found by: hunt2

<a id="D497"></a>

### D497 -- an empty tags file: nvi adds "Error: tags: Invalid argument" [KEEP]
- Kind: cosmetic
- Operation(s): `:tag` and `vi -t` / `ex -t` when the tags file exists and is zero bytes
- Fixture: `tags` is 0 bytes
- Keys: batch `tag foo` then `p` then `q!` ; `vi -t foo a.txt`
- nvi: "foo: tag not found" and then "Error: tags: Invalid argument" (batch: `Error: script, 1: tags: Invalid argument`). ctag_sfile mmaps the file (ex/ex_tag.c:1079-1084); mmap of zero bytes fails with EINVAL on Darwin, and ctag_slist reports that errno after "tag not found" (ex/ex_tag.c:1020-1029).
- govi: "foo: tag not found" only. An empty file is simply no match (engine/tags.go ctagSearchFile).
- Reproduced: hunt2 (batch 1/1, vi screen 1/1), 2026-12-10
- Notes: proposed keep (nvi bug: the file is readable, and the lookup result, not found, is the same). Related: [D206](#D206) (missing tags file).
- **Decided (user, 2026-12-10, parked doc):** keep govi (nvi bug).
- Found by: hunt2

<a id="D498"></a>

### D498 -- a CR inside a tag pattern is a silent miss in ex mode [FIXED]
- Kind: behavioral
- Operation(s): `:tag` in ex mode and `ex -t`, when the tag's search pattern contains a CR before its closing delimiter
- Fixture: tags line bytes `crin\tf.txt\t/^foo\r$/\n`; `f.txt` has a line `foo` (no CR). Not a CRLF tags file: CRLF after the closer matches in both.
- Keys: batch `tag crin` then `p` then `q!` ; `ex -s -t crin f.txt` with script `p` then `q!`
- nvi: `script, 1: crin: search pattern not found`, then `p` prints the unchanged current line. `ex -s -t` prints `crin: search pattern not found` (and the [D320](#D320) "Press Enter" swallow). nvi splits tag lines only on `\n` (ex/ex_tag.c:1114), so the CR stays in the pattern and it does not match.
- govi: the pattern also keeps the CR and misses, but no error is reported: `:tag` is silent and `ex -s -t` starts on line 1 with no message. Vi `-t` does report `crin: search pattern not found`, as nvi does.
- Reproduced: hunt2 (batch 1/1 each; vi screen 1/1 matches), 2026-12-10
- Notes: not an nvi bug. Not traced past tagParsePattern / tagConvPattern (engine/tags.go).
- Fixed (2026-12-10, follow nvi): a tag search that misses (a CR kept before the closing delimiter, or any other miss) is reported in ex batch and by `ex -s -t` ("%s: search pattern not found"). The command succeeds, ex starts on the last line, and `ex -s` does not ask "Press Enter" ([D320](#D320)). `vi -t` with no `-c` is unchanged. Tests: engine/tagcr_d498_test.go TestTagSearchMissInExBatch, TestTagSearchMissOnExStartup, TestTagSearchMissOnViStartup, TestTagSearchMissInQ; cmd/govi/tagcr_d498_test.go TestRun_exSilentTagSearchMissD498.
- Found by: hunt2

<a id="D499"></a>

### D499 -- An empty insert does not set the dot command [FIXED]
- Kind: behavioral
- Operation(s): `.` after `i<Esc>`, `a<Esc>`, `A<Esc>`, `I<Esc>`, `R<Esc>`, `3i<Esc>`, `3a<Esc>` (no text typed)
- Fixture: `["alpha beta gamma","one two three","\tindented line","    four spaces","seven eight","nine ten e","eleven twelve","thirteen"]`
- Keys: `2G4|x`, `i<Esc>`, `j`, `.` (separate sends); also with `dd`, `3x` or `ix<Esc>` before the empty insert, and with nothing before it
- nvi: `.` repeats the empty insert: nothing changes (line 3 stays `"\tindented line"`, cursor (2,7)). With no earlier command `.` is silent. A following `u` undoes the repeated (empty) insert and leaves the cursor on line 3.
- govi: the empty insert leaves the previous dot command in place, so `.` repeats the `x` (line 3 loses its tab: `"indented line"`, cursor (2,0)); after `3x` it deletes `"\tin"`; after `dd` it deletes line 3. With no earlier command govi says "No command to repeat". A following `u` undoes the earlier change instead, putting the cursor back on line 2 (`i<Esc>j.u`: nvi (2,7), govi (1,3)).
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (49 of 80 variants diverge; the rest differ only after `u`)
- Notes: nvi vi/vi.c:280 sets DOT after every successful command with V_DOT; `i<Esc>` succeeds even when nothing was typed (txt_resolve still logs it, which govi already copies for `u`: [D316](#D316)). Not an nvi bug. The risk for a user is real: `x` ... `i<Esc>` ... `.` deletes text in govi.
- Fixed (2026-12-10, follow nvi): every text input that ends sets dot, an empty `i`, `a`, `A`, `I` or `R` (counted too) included, as nvi's vi loop sets DOT after any successful V_DOT command (vi/vi.c). `.` then repeats the empty input and changes nothing, and `u` undoes that repeat with nvi's cursor; with no earlier command `.` is silent. Non-empty inserts and the [D316](#D316) undo are unchanged. Checked: all 80 variants match. Tests: engine/undodot_d499_test.go TestEmptyInsertSetsDotD499.
- Found by: hunt1

<a id="D500"></a>

### D500 -- A command that ends in ex text input loses its report (`:c`, `:d|a`) [FIXED]
- Kind: cosmetic
- Operation(s): `:c` (and any command line whose last command reads text, such as `:2,4d|a`), in vi (from `:`) and in Q mode
- Fixture: as [D499](#D499)
- Keys: `:set report=0`, `2G`, `:2,4c<CR>`, `x<CR>`, `.<CR>`, `<CR>` (one line per send); `:1,7c` at the default report; Q mode `2,4c`, `x`, `.`; vi `:2,4d|a<CR>x<CR>.<CR><CR>`
- nvi: "3 lines deleted" (vi: on the status row after the continue prompt; Q mode: a line before the `:` prompt); `:1,7c` with report=5: "7 lines deleted"; `:c` one line: "1 line deleted"; `:2,4d|a`: "3 lines deleted".
- govi: no report in any of these.
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (vi), 1/1 (Q mode, four forms)
- Notes: nvi ex/ex_append.c ex_aci calls del() for `c`, which counts L_DELETED (common/delete.c); the text input itself counts nothing (as [D191](#D191) says). govi reports `:2,4d` alone ("3 lines deleted") but not when text input follows. Not an nvi bug.
- Fixed (2026-12-10, follow nvi): `:c` counts the lines it deletes (ex_aci calls del), and a command line that ends in ex text input reports when the input ends: in vi on the status row after the continue prompt, in Q mode before the next `:` prompt, and after an interrupt as "Interrupted; 3 lines deleted". `:2,4d|a` reports too. Respects report. nvi scrolls the whole screen for the input; kept, see [D101](#D101). Tests: engine/undodot_d499_test.go TestExInputReportD500.
- Found by: hunt1

<a id="D501"></a>

### D501 -- The redo cursor after a filter [FIXED]
- Kind: behavioral
- Operation(s): `u` `u` (undo then redo) after `!!cmd`, `!{motion}cmd`
- Fixture: as [D499](#D499)
- Keys: `2G4|`, `!!sort<CR>`, `u`, `u` ; `!!true<CR>uu` ; `2!!tr a-z A-Z<CR>uu` ; `!jsort -r<CR>uu` ; `!Gsort<CR>uu`
- nvi: the redo leaves the cursor where the filter left it: (1,0) for `!!sort`; on the first non-blank of the line that took the deleted line's place for `!!true` (1,8).
- govi: the redo puts the cursor back on the column where the filter was typed: (1,3); for `!!true` byte column 3 of `"\tindented line"`, (1,10).
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (5 forms, at report=0 and the default)
- Notes: nvi's redo cursor is the LOG_CURSOR_END record, written with the cursor at the start of the next command (common/log.c log_cursor; the rule [D099](#D099) adopted for `:d`). The filter's own cursor and the undo cursor already match. Not an nvi bug.
- Fixed (2026-12-10, follow nvi): after a `!` filter (and the other `/`, `?` and `!` prompt commands) the cursor is logged as the redo cursor, as nvi's vi loop does (common/log.c log_cursor; the [D099](#D099) rule), so `u u` returns to where the filter left the cursor. The filter's own cursor and the undo cursor are unchanged. Tests: engine/undodot_d499_test.go TestFilterRedoCursorD501.
- Found by: hunt1

<a id="D502"></a>

### D502 -- `U` after an insert that typed a `<CR>`: govi rewrites the new line [FIXED]
- Kind: behavioral
- Operation(s): `U` after `i a A I o O s c R` with \<CR>s in the text, and after counted `o` / `O`
- Fixture: as [D499](#D499)
- Keys: `2G4|ix<CR>y<Esc>U` (also `3ix<CR>y`, `ax<CR>y`, `3ax<CR>y`, `Ax<CR>y`, `3Ax<CR>y`, `Ix<CR>y`, `3Ix<CR>y`, `3ox`, `ox<CR>y`, `3ox<CR>y`, `3Ox`, `Ox<CR>y`, `3Ox<CR>y`, `cwX<CR>Y`, `sX<CR>Y`, `RX<CR>Y`, `3RX<CR>Y`, `ccX<CR>Y`, `SX<CR>Y`, `3ccX<CR>Y`, `c2jX<CR>Y`, `3CX<CR>Y`, each then `<Esc>U`)
- nvi: `U` leaves the cursor line (the last line typed) as it is: `"y two three"`; for `3ox<Esc>U` the last `x` line stays `"x"`; for `c2jX<CR>Y<Esc>U` the line stays `"Y"`. It reports "1 line changed" (see [D504](#D504)).
- govi: restores that line to a text it never had as a whole line in nvi's log: `" two three"` (the tail split off by the `<CR>`), `""` for the opened lines, and for `c2jX<CR>Y` / `3ccX<CR>Y` / `3CX<CR>Y` the original third line (`"\tindented line"`), cursor (2,7).
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (25 forms)
- Notes: nvi's txt_resolve (vi/v_txt.c:2682-2691) db_sets only the first line of the input and db_appends every later one, so the later lines have only LOG_LINE_APPEND_F records; log_setline (common/log.c:550) restores only LOG_LINE_RESET_B records for the cursor line and so changes nothing. Not an nvi bug by the code's model; compare [D010](#D010), whose `oabc<Esc>U` single-line case already matches, and whose `ccU` / `SU` sub-case (restore kept) is a different line.
- **Decided (user, 2026-12-10, parked doc):** follow nvi: `U` leaves a line typed after a `<CR>` in the same insert as it is.
- Fixed (2026-12-10, user: follow nvi): a line text input adds for a `<CR>` (or a wrapmargin break) is logged as an append with its final text, as nvi's txt_resolve does, so `U` leaves it as it is (all 25 forms match; `3CX<CR>Y` still differs on line 2 by [D253](#D253)). [D503](#D503), [D504](#D504) and the [D010](#D010) `ccU` / `SU` restore are unchanged. Test: engine/undoaddr_test.go TestULineTypedD502.
- Found by: hunt1

<a id="D503"></a>

### D503 -- `U` after a filter restores the cursor line in govi; nvi does nothing [KEEP]
- Kind: behavioral
- Operation(s): `U` after `!!` / `!{motion}` / `:range!`
- Fixture: as [D499](#D499)
- Keys: `2G4|2!!tr a-z A-Z<CR>U` ; `!!printf 'a\nb\nc\n'<CR>U` ; `3!!echo z<CR>U` ; `!Gsort<CR>U` ; `:%!sort<CR>U` ; `:2,4!tr a-z A-Z<CR>U` ; `:2,3!echo one<CR>U` ; `:3!printf 'p\nq\nr\n'<CR>U` (report=0)
- nvi: no change and no message: `ONE TWO THREE` stays.
- govi: puts back the cursor line's text from before the filter (`one two three`; the other filtered lines stay filtered) and says "1 line changed". For `:3!printf` the cursor goes to (2,7) where nvi has (2,0).
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (8 forms)
- Notes: nvi's filter appends the output and then deletes the old lines (ex/ex_filter.c:250-266), so there is no LOG_LINE_RESET_B for log_setline to find. Same mechanism as the [D010](#D010) `ccU` sub-case, which the nvi-bug review called an nvi bug because vi.ref says U restores "the line to its state before the cursor last moved to it"; the same argument may apply here, so this needs a decision rather than a fix.
- **Decided (user, 2026-12-10, parked doc):** keep govi, as [D010](#D010).
- Found by: hunt1

<a id="D504"></a>

### D504 -- `U`'s report counts lines it did not change [KEEP]
- Kind: cosmetic
- Operation(s): `U` after multi-line changes (report=0)
- Fixture: as [D499](#D499)
- Keys: `2G4|` then `3>>U` ; `>jU` ; `5>>U` ; `3<<U` ; `<jU` ; `99~U` ; `:%s/e/E/g<CR>U` ; `:%s/e/\r/<CR>U` ; `:2,4s/$/\rX/<CR>U` ; `:%s/^/>/<CR>U` ; `:g/e/s/e/E/<CR>U` ; `:g/e/j<CR>U` ; `:g/n/s/$/\rZ/<CR>U` ; `:2,4><CR>U` ; `:> 3<CR>U` ; `:3,4<<CR>U` ; and `o<Esc>U`, `O<Esc>U`, `i<CR><Esc>U`, `a<CR><CR><Esc>U`, `o<CR><CR><Esc>U`, `s<CR><Esc>U`, `r<CR>U`, `3r<CR>U`
- nvi: "3 lines changed", "2 lines changed", "5 lines changed", "2 lines changed" (`3<<` from an unindented line: line 2 itself is unchanged), "1 line changed", "7 lines changed", "8 lines changed", ... ; "1 line changed" for the single-line inserts.
- govi: "1 line changed" for the first group, nothing for `3<<U`, `<jU` and the second group. The buffer is the same in both.
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (24 forms)
- Notes: nvi log_setline (common/log.c:606-615) counts every LOG_LINE_RESET_B it walks back over as a changed line, including lines other than the cursor line, which it does not touch; the case also falls through into LOG_MARK. Looks like an nvi bug (it reports lines it did not change); proposed keep govi for the multi-line group. The single-line group (`o<Esc>U` etc.) is nvi rewriting the line with the same text, a closer call.
- **Decided (user, 2026-12-10, parked doc):** keep govi (nvi bug): `U` reports only the line it changed.
- Found by: hunt1

<a id="D505"></a>

### D505 -- `leftright`: a sidescroll step that jumps past the cursor crashes nvi; govi draws the wrong window [FIXED]
- Kind: behavioral (nvi crash)
- Operation(s): `leftright` with `sidescroll` larger than the distance the cursor moved off the screen, so one step overshoots the cursor column
- Fixture: `["0123456789" x 30, "short"]`; also the default `sidescroll=16` with `number` on a 20-column screen
- Keys: 24x80 `:set leftright sidescroll=100`, then `80l` (also `81l`, `$`, `81|` with sidescroll=160); 10x20 `:set leftright sidescroll=40`, then `21|` (also `150|`, `200|`); 10x20 `:set leftright number` (sidescroll 16), then `13|` or `o` and 12 typed characters
- nvi: dies with SIGSEGV (wait status 11; the pty returns EIO); the terminal is left showing the unshifted screen.
- govi: stays up, but the window does not contain the cursor: after `80l` / `81l` it keeps the unshifted screen and puts the cursor on column 79 (the character there is not the cursor's); after `$` with sidescroll=100 it shifts past the end of the line, so every row is blank and the cursor sits on (0,0); 10x20 `21|ia<Esc>` shows `90123...` with the cursor on (0,0).
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: nvi crash 3/3 for each listed form (pty driver; cases where the step lands at or before the cursor, such as sidescroll=79 or 159, do not crash); govi screens 3/3
- Notes: nvi vi/vs_refresh.c 7e (lines 590-595) adds sidescroll until `off + cols >= cnt`, so `off` can end beyond the cursor column `cnt`; the cursor column later computed from `cnt - off` underflows (size_t) and nvi crashes. An nvi bug, like [D492](#D492). Since nvi gives no reference, govi needs its own rule; a natural one is to clamp the offset so the cursor stays on screen (for example `off = min(off, cnt)`), which is what D143 describes for "a large value puts the cursor column at the left". Related: [D143](#D143).
- Fixed (2026-12-10, nvi crashes; govi keeps the cursor on screen): a sidescroll step that would pass the cursor stops at the cursor's column, which goes to the left of the screen (lrShift); steps that do not overshoot are unchanged and match nvi. Tests: engine/leftright_test.go TestLeftRightOvershoot, TestLeftRightShiftMath.
- Found by: hunt1

<a id="D506"></a>

### D506 -- `:set columns=` larger than the terminal [KEEP]
- Kind: behavioral
- Operation(s): `:set columns=N` with N greater than the real terminal width
- Fixture: lines `"line NN " + "abcdefghij" * (NN % 4)`
- Keys: 10x20 terminal, `:set columns=30` (or 40), then nothing / `:set columns?` / `$`; with and without `leftright`
- nvi: lays the screen out 30 (40) columns wide on the 20-column terminal, so the terminal wraps its rows and the picture is garbled (`"cdefghijabcdefghijab"`, `"line 04jab"`).
- govi: keeps laying out at the real 20 columns; `:set columns?` still says `columns=30`.
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (12 cases at 10x20; widths below the terminal match, as [D142](#D142) says)
- Notes: [D142](#D142) tested only sizes smaller than the terminal. nvi's result is unusable; proposed keep govi (record only).
- **Decided (user, 2026-12-10, parked doc):** keep govi.
- Found by: hunt1

<a id="D507"></a>

### D507 -- `:vs` with no file: the new screen keeps the cursor column [FIXED]
- Kind: behavioral
- Operation(s): `:vs` / `:vsplit` with no file argument
- Fixture: 30 lines `"line NN some text here"`
- Keys: `5G8|:vs<CR>` ; `20G$:vs<CR>` ; `1G8|:vs<CR>` ; `15Gw:vs<CR>`; also with `leftright` (`$:vs` on a 349-column line, `40|:vs`)
- nvi: the new (right) screen's cursor is on the same line at column 0: (0,41), (0,41) ... With `leftright` the new screen is unshifted.
- govi: the new screen keeps the old column: (0,48), (0,62); with `leftright` the new screen is shifted to it (`w064 w065 ...`, the other rows blank).
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (4 positions, plus 3 leftright forms). `:vs file`, `:vs %`, `:E`, `:E file` and the old screen's cursor after `^W` all match.
- Notes: nvi vi/vs_split.c:250 vs_vsplit sets the old screen's `cno = 0`, and ex_N_edit (ex/ex_edit.c:136-137) then copies `sp->cno` into the new screen. govi already puts the old screen at column 0 but gives the new one the old column. Probably an nvi accident (`:E` keeps the column), but harmless; not nvi-bug reviewed.
- **Decided (user, 2026-12-10, parked doc):** follow nvi: the new screen's cursor goes to column 0.
- Fixed (2026-12-10, user: follow nvi): `:vs` with no file opens the new screen at column 0 of the same line, unshifted with leftright (nvi copies the cursor after vs_vsplit zeroed the column); `:vs file`, `:E` and the old screen unchanged. Test: engine/split_test.go TestVsplitNoFileColumnD507.
- Found by: hunt1

<a id="D508"></a>

### D508 -- A file switch inside a map, `@` buffer or tag jump followed by motions: the screen placement [FIXED]
- Kind: behavioral (display)
- Operation(s): `:e`, `:n`, `:tag` run from a map or `@` buffer, with motions after them in the same map
- Fixture: a.txt (6+ lines), b.txt `b1..b40`, tags `word<Tab>b.txt<Tab>20`
- Keys: `:map Q :e b.txt^V^Mjj<CR>` then `Q` (also `...jjx`, `:n^V^Mjj`, `:e b.txt^V^M20G`, `:tag word^V^Mjj`); an `@a` buffer holding `:e b.txt` / `jj` (two lines)
- nvi: the new file is painted from where the switch left the cursor and the motions move within it: `b1` on the top row, cursor on row 2 (`20G`: cursor on row 19; `:tag` then `jj`: line 20 centred, top `b9`).
- govi: the placement is computed from the cursor after the whole map: the cursor line is on the top row (`b3`, `b20`, `b4` for the `@a` case), or centred on the final line for the tag (top `b11`). The buffer and the cursor line are the same; `^L` keeps govi's placement.
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (8 forms). Typed keys (even typed ahead in one burst) match, and `:so` of a file with `e b.txt` and `3` matches.
- Notes: nvi does not repaint while mapped keys are pending, so the file switch's "fill the screen from this line" (top for a newly edited file, centred for a tag) is applied to the line the switch set, and the later motions only move the cursor on that screen. Not an nvi bug.
- Fixed (2026-12-10, follow nvi): while the keys of a map or an `@` buffer wait, govi places the screen after each command, as nvi's vs_refresh does without drawing (vs_paint sections 5-7): a file switch puts the line it set at the top (centred for a tag), and later motions move on that screen. This also fixes plain motions in a map (`:map Q 30Gkk`, `GH`) and the leftright shift in a map. Typed keys are unchanged. Left: [D513](#D513). Tests: engine/mapplace_d508_test.go TestMapPlacesEachCommand, TestMapPlacesLeftRight.
- Found by: hunt1

<a id="D509"></a>

### D509 -- A failed command in a map rings the bell twice [FIXED]
- Kind: cosmetic
- Operation(s): a map whose expansion has a command that fails (the rest is discarded, [D254](#D254))
- Fixture: a.txt `a1..a6`
- Keys: `:map Q 20Gjj<CR>Q` ; `:map Q kkx<CR>Q` (from line 1) ; `:map Q 10jx<CR>Q`
- nvi: one bell; nothing else runs.
- govi: two bells (the failed command's, and the "mapped keys discarded" M_BERR); nothing else runs. `:map Q 20G` (nothing after the failure) rings once in both.
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3
- Notes: nvi's bell is a flag (gp G_BELLSCHED) that both errors set, rung once at the next refresh; govi rings per error. `20G` also shows "Movement past the end-of-file" in govi ([D200](#D200), kept).
- Fixed (2026-12-10, follow nvi): an M_BERR bell is scheduled, as nvi's G_BELLSCHED, and rung once when no mapped keys wait or at the next screen update; bells nvi rings directly (`<Esc>` after a count, text input) still ring on their own. Test: engine/mapbell_d509_test.go TestMapFailureRingsOnce.
- Found by: hunt1

<a id="D510"></a>

### D510 -- `^^` and `^]` from a map or an `@` buffer are "not a vi command" [FIXED]
- Kind: behavioral
- Operation(s): `^^` (alternate file) and `^]` (tag) replayed from a map right-hand side or an `@` buffer
- Fixture: a.txt with line 1 `a1 word`, line 2 a single `^^` (0x1e), line 3 a single `^]` (0x1d); b.txt `b1..b40`; tags `word<Tab>b.txt<Tab>20`
- Keys: `:e b.txt<CR>:e #<CR>:map Q ^V^^<CR>Q` ; `w:map Q ^V^]<CR>Q` ; `:e b.txt<CR>:e #<CR>2G"ay$1G@a` ; `3G"ay$1Gw@a`
- nvi: `^^` edits b.txt ("b.txt: unmodified: line 1"); `^]` jumps to the tag (b.txt line 20).
- govi: "^^ isn't a vi command" / "^] isn't a vi command"; nothing happens. Typed `^^` / `^]` work, and a map whose left side is `^^` works.
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (map), 1/1 (`@` buffer and the messages)
- Notes: govi's terminal front end turns the typed keys into `'^'` / `']'` with the Ctrl modifier (frontend/tcell/keys.go:29-32), but a map or buffer replays the raw bytes 0x1e / 0x1d, which the engine's command table does not accept. The other control keys (^A..^Z except the tty ones, ^_ ) replay correctly from a map (34 of 34 match). Not tested: `^\` (0x1c) and `^@` from a map.
- Fixed (2026-12-10, follow nvi): the raw bytes ^@ ^\ ^] ^^ ^_ from a map or an `@` buffer reach the engine as the typed keys do, so `^^`, `^]` and `^\` run their commands; counts and operators are refused as for the typed key. `^@` in a map cannot be compared: see [D514](#D514). Test: engine/mapctl_d510_test.go TestMapCtrlCommandBytes.
- Also fixed (2026-12-10, no nvi reference: nvi does not catch SIGQUIT and dies): a SIGQUIT during text input ends the input as `<Esc>` does before going to ex mode, so `.` repeats the insert and not the next motion. Test: engine/mapctl_d510_test.go TestSigQuitDuringInsert. Left: [D515](#D515).
- Found by: hunt1

<a id="D511"></a>

### D511 -- The file status after closing a split screen gets a trailing period [FIXED]
- Kind: cosmetic
- Operation(s): `:q`, `:q!`, `:wq`, `:bg` in a split screen (the remaining or foreground screen's status)
- Fixture: args a.txt b.txt c.txt (a1..a5, b1..b3, c1..c3), cursor on a.txt line 3
- Keys: `:E b.txt<CR>:q<CR>` (also `:E`, `:vs`, `:vs b.txt`, `:N`, `:N d.txt`, `:n` `:N`, `:Ta foo`, `:e b.txt` then `:E`/`:vs`, each followed by `:q`, `:q!`, `:wq`, `x:q`, `x:wq`, `x^W:q` or `:bg`)
- nvi: "a.txt: unmodified: line 3" (no period); "a.txt: modified: line 3" after `x`.
- govi: "a.txt: unmodified: line 3." / "a.txt: modified: line 3."
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3 (56 of 69 re-run cases: every `:q`, `:bg` and `x:wq` form that leaves a screen; 100 cases in the sweep)
- Notes: [D192](#D192)'s fix lists "the file status after `:e`/`:n`" among the messages without a period; the status shown for the screen that remains after a split closes is the same msgq_status text in nvi, but govi treats it as the last message of the colon command. A D192 leftover.
- Fixed (2026-12-10, follow nvi): the screen left after `:q`, `:q!`, `:wq` or `:bg` in a split shows its file status without a period (96 of 96 goterm cases). Test: engine/splitstatus_d511_test.go TestSplitCloseStatusNoPeriod.
- Found by: hunt1

<a id="D512"></a>

### D512 -- `:Ta`, `:Tag` and `:E +cmd`: the new screen's status line reports line 1 [FIXED]
- Kind: cosmetic
- Operation(s): `:Ta tag` / `:Tag tag` (tag in another file), `:E +3 file`
- Fixture: a.txt (`a1 foo` ...), c.txt `c1..c5`, tags `foo<Tab>c.txt<Tab>4`
- Keys: `:Ta foo<CR>` ; `:Tag foo<CR>` ; `:E +3 c.txt<CR>`
- nvi: "c.txt: unmodified: line 4" ; the same ; "c.txt".
- govi: "c.txt: unmodified: line 1" for all three, although the cursor is on line 4 (line 3); the cursor and screen match.
- Reproduced: hunt1 (goterm, frozen govi 3df68d3), 2026-12-10: 3/3
- Notes: govi takes the status from the file load, before the tag search or the +cmd moves the cursor. (`:tag foo` and `^]` in the same screen give "c.txt: 5 lines, 15 characters", which is [D193](#D193), kept; `:E c.txt` with no +cmd matches.)
- Fixed (2026-12-10, follow nvi): `:Ta` / `:Tag` report the tag's line; the +cmd of `:E` / `:N` / `:vs` runs after the new screen's status is shown, so only the file name (or the +cmd's own message) is left. The wording is [D193](#D193) (kept). Test: engine/splitstatus_d511_test.go TestNewScreenStatusLine.
- Found by: hunt1

<a id="D513"></a>

### D513 -- a file switch in a map followed by one command: the status row [FIXED]
- Kind: cosmetic
- Operation(s): a map whose right side switches files and then runs one more command
- Fixture: a.txt, b.txt `b1..b40`
- Keys: `:map Q :e b.txt^V^M20G<CR>` then `Q` (also `5G`, `G`, `j`, `1G` or `l` in place of `20G`)
- nvi: "b.txt: unmodified: line 1" stays on the status row.
- govi: the status row is blank. With `jj`, `x` or `30G` after the switch both editors are blank.
- Reproduced: fixmapsplit agent (goterm), 2026-12-10; also so at HEAD before D508
- Notes: not traced. Related: [D508](#D508), [D193](#D193) (the status wording).
- Fixed (2026-12-10, follow nvi): nvi's VIP_S_MODELINE is modelled (engine/modeline.go): a one-line file status after `:e` in a map stays for one following command and goes on the next paint, or sooner when the row is scrolled off, a line on screen is deleted, or the first change's recovery busy line clears it. An insert that has not yet read a character keeps it; the next wait replaces it. Wording stays [D193](#D193). goterm's full suite gives identical results before and after. Tests: engine/mapstat_d513_test.go TestMapFileStatusOneCommand, TestMapFileStatusTypedStillClears, TestMapFileStatusSecondChangeKeeps, TestMapFileStatusInsert.
- Found by: fixmapsplit agent

<a id="D514"></a>

### D514 -- `^V^@` on the colon line [KEEP]
- Kind: behavioral
- Operation(s): a literal NUL typed with `^V` on the colon line
- Fixture: a.txt `a1..a4`
- Keys: `:map Q ^V^@x<CR>`
- nvi: the `^@` ends the colon line: `:map` gets only `Q ^` ... and the `x<CR>` runs as vi commands (line 1 loses its first character); `:map` then lists `Q ^`.
- govi: maps Q to `^@x`; `Q` then says "^@ isn't a vi command" and discards the `x`.
- Reproduced: fixmapsplit agent (goterm), 2026-12-10
- Notes: nvi stores the colon line as a C string, so a quoted NUL ends it; looks like an nvi bug.
- KEEP (user, 2026-12-29): the rest of the command must not run as vi commands on the file. Do not ask about it again.
- Found by: fixmapsplit agent

<a id="D515"></a>

### D515 -- the first ex line after SIGQUIT is lost [FIXED]
- Kind: behavioral
- Operation(s): SIGQUIT in vi (govi goes to ex mode; nvi does not catch SIGQUIT and dies)
- Fixture: any file
- Keys: `x`, SIGQUIT, `vi<CR>`
- nvi: dies (no reference).
- govi: enters ex mode, but the first line typed (`vi<CR>`) is lost; a second `vi<CR>` works.
- Reproduced: fixmapsplit agent (goterm), 2026-12-10
- Notes: govi-only behaviour. Probably the front end's pending raw-mode read swallows the line. Fix in govi (no nvi rule to follow).
- Fixed (2026-12-10, govi only): SIGQUIT drains the raw reader while its scanner is still running and keeps those bytes for the ex line, so the first ex line typed is run. A write in the same instant as the signal can still be a vi key. Test: cmd/govi/pty_test.go TestPtySigQuitFirstExLine.
- Fixed on Linux (2026-12-13): the line was still lost on Linux when it arrived a few milliseconds after the signal (TestPtySigQuitFirstExLine/immediate failed 10/10 there; a 1-15 ms gap lost it, 0 ms or 20 ms and up did not). Bytes that reach the terminal after the raw reader stops but before cooked mode is back keep their raw CR on Linux (n_tty does not reprocess them; the BSDs and macOS do, PENDIN), so the first cooked read got `vi\r` with no newline and waited for one. Now, right after the screen is suspended for ex mode (SIGQUIT or Q), govi takes what FIONREAD counts as waiting and replays it as typed-ahead lines (frontend/tcell/rawleftover_linux.go; a no-op elsewhere). Not covered: the same gap before a `:!` command, a filter or ^Z, where the child gets the raw CR; govi cannot hand the bytes back (TIOCSTI is disabled on Linux 6.2 and later). Tests: frontend/tcell/rawleftover_linux_test.go TestRawLeftoverLinux; TestPtySigQuitFirstExLine 20/20 on Linux, and 0 failures at 1-20 ms gaps.
- Found by: fixmapsplit agent

<a id="D516"></a>

### D516 -- `^V` before a cursor key's escape sequence on the colon line [FIXED]
- Kind: behavioral
- Operation(s): quoting a terminal escape sequence with `^V` on the colon line (for example to map it)
- Fixture: any file
- Keys: `:map Q ^V^[[A<CR>:map<CR>` with the bytes `\x16\x1b[A` sent together
- nvi: the `^V` quotes the `<escape>`; the map is `Q  ^[[A` and `:map` lists it.
- govi: the terminal front end decodes `^[[A` as the Up key before the colon line sees the `^V`, so no map is defined ("No command map entries").
- Reproduced: fixmaps2 agent (goterm), 2026-12-10; same at HEAD before the D159 change
- Notes: not an nvi bug. Related: [D517](#D517), [D366](#D366) (literal-next).
- Fixed (2026-12-10, follow nvi): the terminal front end records the bytes it reads (frontend/tcell/rawtty.go), and a cursor, editing or function key that follows a ^V goes to the engine as those bytes: the `<escape>` quoted and the rest as text, on the colon line, the ex a/i/c line and in text input (`:map Q ^V<Up>` lists `Q  ^[[A`). [D517](#D517) (cursor keys are not maps) unchanged; GoVi.app has no terminal keys. Left: `A<Up>^V<Down>x` is [D223](#D223). Tests: frontend/tcell/quotekey_test.go TestEscSeqLen, TestQuoteTrackerD516, TestQuotedKeyInputD516. 2026-12-29: an `<escape>` and the `^V` after it that are read together (`^V<Esc>^V<Home>` in one burst) are one event of the decoder, whose `^V` was not counted, so the next key was lost; it is counted now.
- Found by: fixmaps2 agent

<a id="D517"></a>

### D517 -- a cursor-key string in a map's right side is not the cursor key [FIXED]
- Kind: behavioral
- Operation(s): a map whose right side contains a terminal key sequence (`^[[A`)
- Fixture: a file of 3+ lines
- Keys: `:map Q ^V^[[A` (bytes split so the sequence is quoted), then `jjQ`
- nvi: `^[[A` is remapped through the terminal's cursor-up map to `k` (cursor on line 2).
- govi: runs `<Esc>`, `[`, `A` and shows "Usage: [[".
- Reproduced: fixmaps2 agent (goterm), 2026-12-10
- Notes: nvi's terminal keys are ordinary maps (seq.c, listed by `:map`); govi's are a fixed decode table in the terminal front end (and do not exist in GoVi.app), so they cannot be remapped or listed. Related: [D158](#D158), [D516](#D516). The keys above need a terminal whose Up is `^[[A`; an xterm's is `^[OA` in the mode an editor puts it in, and there nvi does not take `^[[A` as Up either.
- Fixed (2026-12-29, user: fix): the engine has the strings of the ten cursor and editing keys nvi maps (kcuu1 kcud1 kcub1 kcuf1 khome kend kich1 kdch1 kpp knp), read from the terminal's terminfo entry, an xterm's in GoVi.app. In a map's right side (with `remap`) and in an `@` buffer such a string is the key: in command mode its command takes its place, and is mapped in turn, and in text input the four arrows act, as in nvi. Only the terminal's own form of a key counts, so `iX^[OHello^[` and `^[OPlum^[` still open a line. The rare keys (kil1, kel, kind, kll, kdl1, kri, ked) are left out. Tests: engine/keystrings_test.go TestKeyStringsInMaps, frontend/tcell/keystrings_test.go TestKeyStrings.
- Found by: fixmaps2 agent

<a id="D518"></a>

### D518 -- `{ }` after `:set para= sect=`: nvi keeps using the last non-empty macro list [KEEP]
- Kind: behavioral
- Operation(s): `{` `}` after both `paragraphs` and `sections` are set empty
- Fixture: `["a b",".PP","c d","","e f",".SH x","g h"]`
- Keys: `:set para= sect=<CR>G{` ; `:set sect= para=<CR>}`
- nvi: `G{` gives (5,0) and `}` gives (1,0): `{ }` still stop at the old macros, because v_buildps (vi/v_paragraph.c) returns early when both strings are empty and keeps its previous list; which list survives depends on the order.
- govi: `G{` gives (3,0) and `}` gives (3,0): with both options empty only blank and ^L lines count.
- Reproduced: fixpara agent (goterm), 2026-12-10
- Notes: likely nvi bug (the early return guards the start-up case where both are NULL). Related: [D060](#D060).
- KEEP (user, 2026-12-29): with both options empty there are no macros to stop at. Do not ask about it again.
- Found by: fixpara agent

<a id="D519"></a>

### D519 -- the first prompt after `vi -t` lacks nvi's shorter form [FIXED]
- Kind: cosmetic
- Operation(s): ex output in vi right after starting with `-t`
- Fixture: tags as in [D125](#D125)
- Keys: `vi -t bar`, then `:1,2p<CR>`
- nvi: `Press any key to continue:`, so a following `:` is the key that dismisses the prompt.
- govi: `Press any key to continue [: to enter more ex commands]:`
- Reproduced: fixdisplay agent (goterm), 2026-12-10
- Notes: not traced; not an nvi bug as far as known.
- Fixed (2026-12-10, follow nvi): the -t lookup's SC_FSWITCH stays set until the first command is done (vi/vi.c), so when that command is a colon command its last prompt is "Press any key to continue:" (also a `-c` command after `-t`); the next one has the usual prompt. Test: engine/startupout_test.go TestStartupTagFirstPromptD519.
- Found by: fixdisplay agent

<a id="D520"></a>

### D520 -- `:tagprev` after a jump away goes to the repointed file in nvi [KEEP]
- Kind: behavioral
- Operation(s): `:tagprev` / `:tagnext` on a tag group whose current match was left by a later jump
- Fixture: `tags2` holds `bar<TAB>c.txt<TAB>1` (plus the D125 tags)
- Keys: `:set tags=tags\ tags2`, `:ta bar`, `:e main.txt`, `:ta baz`, `:tagp`, `:tagn`, `:tagpr`
- nvi: returns to `main.txt`: tagq_push repointed the match's file (frp) to the file left.
- govi: returns to the match's own file, `b.txt` line 2. (`:display t` shows nvi's repointed name, [D125](#D125).)
- Reproduced: fixdisplay agent (goterm), 2026-12-10
- Notes: nvi bug. To know where `:tagpop` returns to, nvi overwrites the file of the match it leaves (ex/ex_tag.c tagq_push), so later `:tagprev` goes to the match's line number in a file that may not have the tag.
- KEEP (user, 2026-12-29): `:tagprev` goes to the previous place where the tag is defined. Do not ask about it again.
- Found by: fixdisplay agent

<a id="D521"></a>

### D521 -- the first colon command's output after ex's `vi` [KEEP]
- Kind: cosmetic
- Operation(s): a colon command with output right after switching from ex to vi
- Fixture: main.txt, 4 lines
- Keys: `ex main.txt`, then `vi<CR>`, then `:1,2p<CR>` (also with `k` in between, or the `<CR>` sent separately)
- nvi: no output and no prompt; the screen still shows the file, cursor (1,0).
- govi: the two lines under the divider and "Press any key to continue [: to enter more ex commands]:".
- Reproduced: fixmisc3 agent (goterm), 2026-12-10; main session (goterm, 300 ms and 1500 ms between `vi` and the command: the same), 2026-12-10
- Notes: nvi bug. Ex's `vi` sets SC_EX_WAIT_NO, so that the switch does not wait for a key (ex/ex_visual.c), and the flag stays set until the next colon command is done (vi/vs_msg.c vs_ex_resolve). That command's output is drawn and wiped at once; `:set all` shows nothing either. From the second command on the output is shown. Related: [D519](#D519).
- KEEP (user, 2026-12-29): govi shows the output and waits. Do not ask about it again.
- Found by: fixmisc3 agent

<a id="D522"></a>

### D522 -- `:w` replaces the file instead of writing into it [FIXED]
- Kind: behavior
- Operation(s): `:w`, `:w!`, `:wq`, `:x`, ZZ, autowrite: any write that replaces a file's contents
- Fixture: `real` (one line `x`); `link`, a symlink to `real`; `hard`, a hard link to `real`
- Keys: `ex -s link` with `s/x/y/`, `w`, `q`
- nvi: writes into the existing file (open with O_TRUNC, common/exf.c file_write): `link` is still a symlink, and `real` and `hard` both read `y`.
- govi: writes a temp file beside the target and renames it over it: `link` becomes a plain file reading `y`; `real` and `hard` still read `x`. The same temp+rename also:
  - refuses `:w! /dev/null`, `/dev/stdout` and `/dev/stderr` (Permission denied: it tries to make a temp file in /dev);
  - cannot write a writable file in a read-only directory (nvi writes it in place);
  - gives the file a new inode: owner, group, ACLs and extended attributes of the old file are not kept.
- Reproduced: hunt3 (excmds F7, F8; files F5, F6; cross-checked vb, vs1), 2026-12-10; main session (symlink and hard link), 2026-12-10
- Notes: related [D110](#D110) (a forced write of a read-only file, kept), [D309](#D309) (`:w!` into a read-only directory), [D433](#D433).
- **Decided (user, 2026-12-10):** write into the file itself, as nvi does, but first write a full safety copy of the text elsewhere (the recovery directory) so an interrupted or failed write can be recovered; a govi-only option sets the file size above which the copy is skipped.
- Fixed (2026-12-10, user: write into the file itself after a safety copy; a govi-only option sets the size above which the copy is skipped): a write opens the file without O_TRUNC, makes the safety copy, then truncates and writes in place, as nvi's file_write does (engine/writefile.go writeLines). A symlink stays a link, hard links see the new text, and the inode, owner, mode and lock are kept; /dev/null and /dev/stdout can be written, and a writable file in a read-only directory is written ([D309](#D309)). Before an existing regular file is truncated, the text is written and fsynced to the recovery directory in the recovery-file format: the buffer's own recovery file (made even for an unmodified buffer), or, for another file or an unnamed buffer, a recovery file of the lines written named for the target, so `vi -r TARGET` gets them back. The copy is removed after a good write; after a failure past the truncation it is kept, even across `:q!`, and the message adds "The text is in a recovery file; recover it with vi -r NAME". New option `writecopy` (MB, default 256; 0 = no copy). If the copy cannot be made the write is refused ("NAME: no safety copy (WHY), not written; use ! to override") and `w!` writes without it; nvi would truncate. A ^C before the truncation leaves the file untouched; a ^C during the write counts as a failure (nvi: success). The [D110](#D110) forced write of a file without write permission still uses temp + rename and keeps the mode. Tests: engine/writeinplace_d522_test.go TestWriteSymlinkKeptD522, TestWriteHardLinkInodeModeD522, TestWriteDevNullD522, TestWriteReadOnlyDirD522, TestWriteSafetyCopyOwnFileD522, TestWriteSafetyCopyRemovedD522, TestWriteSafetyCopyOtherFileD522, TestWriteCopyOptionD522, TestWriteCopyFailRefusesD522, TestWriteKeepsLockD522, TestWriteInterruptBeforeTruncateD522; cmd/govi TestRun_exBatchWriteInPlaceD522. Main session: batch probe of symlink, hard link, /dev/null and a read-only directory matches nvi.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D523"></a>

### D523 -- After a failed write, `:q` can quit without `!` [FIXED]
- Kind: behavior (govi-only safety; nvi behaves the same)
- Operation(s): `:q`, `:n`, `:e` and the other commands that refuse to leave a modified buffer, after a write that failed
- Fixture: an unmodified buffer whose file cannot be written completely (for example a full disk)
- Keys: `:w<CR>` (fails), then `:q<CR>`
- nvi: the failed write reports "Error: name: reason" and "name: WARNING: FILE TRUNCATED" (common/exf.c:939-943) but does not mark the buffer modified, so `:q` quits and the file's text is lost.
- govi: the same (engine/excmds.go: a failed write leaves the modified flag as it was).
- Reproduced: main session (code reading), 2026-12-10
- **Decided (user, 2026-12-10):** any failed write must make the commands that leave the buffer refuse without `!`, and the refusal must say that the write failed.
- Fixed (2026-12-10, user: any failed write must make the commands that leave the buffer refuse without `!`, saying the write failed): a write that fails while opening or writing (whole buffer or range, own file or another, append or not) sets a failed-write state. Until a later successful write of the whole buffer, `:q`, `:e`, `:n`, `:prev`, `:rew`, the tag commands, ^^ and `:recover` refuse without `!` with "The last write of NAME failed; write or use ! to override"; `:x`/ZZ and autowrite write again and stay if that fails. Refusals that leave the file alone (readonly, exists, partial, newer, backup, no safety copy) do not set it. GoVi.app's close warning covers it (GoviModified). Not covered: `:cd`'s refusal and the `:!` warning, and the "modified" display (^G, showmode). Tests: TestWriteFailedRefusesLeaveD523, TestWriteFailedAutowriteD523. Main session: goterm probe (`:w /nonexist/x`, `:q`, `:e`) shows the refusal.
- Found by: main session, 2026-12-10

<a id="D524"></a>

### D524 -- A mark follows a line moved by `:m` in nvi; govi says the line was deleted [FIXED] [KEEP (moving up)]
- Kind: behavior
- Operation(s): `:k`/`ma`, `:m`, then a mark address or `'a` motion
- Fixture: `f`, 10 lines `one` .. `ten`
- Keys: `ex -s f` with the script `3ka`, `3m$`, `'a=`, `q!` (also `'ap`)
- nvi: `'a=` prints `10` (the mark moved with the line); `'ap` prints `three`; exit 0.
- govi: `script, 3: Mark a: the line was deleted`; exit 1.
- Reproduced: hunt3 (excmds F4, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: nvi does this on purpose (ex/ex_move.c logs the move and repositions marks on the moved lines), so govi is the one that differs. Not a nvi bug. Related: [D031](#D031) (marks and undo), [D075](#D075) (unset marks), [D209](#D209), [D249](#D249) (`:m` messages only).
- Correction (2026-12-27): nvi keeps the marks only of lines moved down. After `3ka`, `3m0`, nvi too says "Mark a: the line was deleted". Its test for marks to move is `lno >= fl && lno <= tl` (first line moved, destination), which no line meets when the destination is above; the code that follows for that direction is never used, so this is likely an nvi bug.
- Fixed (2026-12-27, user): lines moved down take their marks along, column included, through undo and redo. Moving up loses them, as in nvi. The `''` mark does not move, as in nvi. Not copied (nvi bug): a mark whose line was deleted can come back on the wrong line when nvi undoes a later change (`3ka`, `3d`, `3m$`, `u`: `'a` is line 3, where `four` was; nvi logs deleted marks too). Checked: 54 hand-made and 1,200 random scripts of `k`, `m`, `t` and `u` against nvi; the 14 random ones that differ are all that bug. Tests: engine/movemarks_test.go TestMoveMarks, TestMoveMarkColumn.
- **Decided (user, 2026-12-27):** marks follow lines moved up as well, a deliberate difference: nvi means to do it and loses the mark only through that test. Test: TestMoveMarks; 1,500 random scripts of moves both ways, undo and redo left every mark on its own line's text.
- Found on the way: [D592](#D592) (`:undo` and the `''` mark).
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D525"></a>

### D525 -- `:w ./f` onto the current file by another spelling: nvi refuses, govi writes [KEEP]
- Kind: behavior
- Operation(s): `:w NAME` where NAME is the edited file spelled differently
- Fixture: `f`, 10 lines
- Keys: `ex -s f` with the script `2d`, `w ./f`, `q!`
- nvi: `script, 2: ./f exists, not written; use ! to override`; exit 1; `f` unchanged.
- govi: writes the file (9 lines); exit 0, no message.
- Reproduced: hunt3 (excmds F9, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: `w f` (the same spelling) is a plain write in both. nvi compares the name as spelled, so it takes `./f` for another file. govi compares the full paths, and makes the checks of a plain `:w`: part of the file, `readonly`, and a file changed on disk are refused. A symbolic link to the file is another name in both. Related: [D109](#D109) (a partial range to the own name), [D322](#D322) (the lock message).
- KEEP (user, 2026-12-29): the refusal is there to protect another file, and there is none. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D526"></a>

### D526 -- Output of `!cmd` and `w !cmd` is passed through raw by nvi; govi re-lines it [FIXED]
- Kind: behavior
- Operation(s): `:!cmd`, `:w !cmd` (batch mode `ex -s`)
- Fixture: `f`, 10 lines
- Keys: script `!echo`, `!printf "a\n\n\n"`, `!printf "a\rb\n"`, `w !printf "a\n\n"`, `!printf a`, `p`, `q!`
- nvi: stdout is `` (blank line), `a`, ``, ``, `a^Mb` (the CR kept), `a`, ``, then `aten` (no newline is added after `a`, so the `p` output follows on the same line).
- govi: `a`, `a`, `b`, `a`, `a`, `ten`: blank-only output is dropped, trailing blank lines are dropped, a CR becomes a line break, and a final newline is added.
- Reproduced: hunt3 (excmds F14, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: `!echo hi`, `r !cmd` and `1,2!filter` match. Related: [D129](#D129), [D149](#D149), [D205](#D205). Only the batch stdout was compared; the vi-mode overlay was not.
- Fixed (2026-12-29, user: follow nvi): in an ex script `:!cmd` runs with the editor's own standard output, so its bytes are not changed, a last line without a newline runs into what is printed next, and its standard output and error come in the order they are written. What the line printed before it comes first. `:w !cmd` is not raw in nvi: each line, an empty one too, is printed as `:p` prints a line (`^M`, tabs expanded); so does govi now, also in vi. The output `:!cmd` gives with `bangcapture` (GoVi.app) is taken apart as before. Tests: conformance TestExBatchBinaryConformance bang-raw, bang-no-newline, bang-order, write-bang-lines, write-bang-list; engine TestExBangWritesOwnOutput, TestWriteBangOutputLines.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D527"></a>

### D527 -- `> >` and `< <` (with a space) are a usage error in nvi, a double shift in govi [FIXED]
- Kind: behavior
- Operation(s): `:>`, `:<` with a space between the shift characters
- Fixture: `f`, 10 lines
- Keys: script `2> >`, `%p`, `q!`; and `2< <`, `q!`
- nvi: `script, 1: Usage: [line [,line]] >[>...] [count] [flags]` (for `< <`: `... <[<...] ...`); exit 1; nothing shifted.
- govi: `2> >` shifts line 2 by two shiftwidths (`%p` shows it indented 16 columns); `2< <` shifts line 2 left; exit 0, no message.
- Reproduced: hunt3 (excmds F15, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: related [D086](#D086) (shift cursor, flags and counts). `>>` without a space matches.
- Fixed (2026-12-29, user: follow nvi): the repeated characters count only right after the first one, so `> >`, `> > 2` and `< <` are usage errors and shift nothing. Test: engine/shiftblank_d527_test.go.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D528"></a>

### D528 -- `\/` and `\?` addresses are not recognized by govi [FIXED]
- Kind: behavior
- Operation(s): the ex addresses `\/RE/` and `\?RE?`
- Fixture: `f`, 10 lines
- Keys: script `1`, `\/three/p`, `\?two?p`, `\&p`, `q!`
- nvi: `\/three/p` prints `three` and `\?two?p` prints `two` (the same as `/three/` and `?two?`); `\&p` gives `script, 4: \ not followed by / or ?`.
- govi: `script, 2: Unknown command name` for the first, and the script stops.
- Reproduced: hunt3 (excmds F17, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: vi.ref (Ex Addressing) lists `\/` and `\?` as accepted for historic reasons, and nvi's ex.c says it cannot find any difference from `//` and `??`. Not a nvi bug; govi lacks a documented form. Related: [D079](#D079) (adjacent and combined addresses).
- Fixed (2026-12-29, user: follow nvi): the two forms are read as `/` and `?` wherever an ex address is, the destination of `:m` and `:t` included; a backslash before anything else is nvi's "\ not followed by / or ?". Test: conformance TestExBatchBinaryConformance addr-backslash; engine TestExAddrBackslash.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D529"></a>

### D529 -- `:set window=0` is stored as 1 in govi [KEEP]
- Kind: behavior
- Operation(s): `:set window=0`, `:set window?`
- Fixture: any file
- Keys: script `set window=0`, `set window?`, `q!`
- nvi: `window=0`.
- govi: `window=1`.
- Reproduced: hunt3 (display F7, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: nvi accepts 0 without complaint; govi clamps it. No documented minimum was found. Related: [D139](#D139) (rejected numbers such as -1), [D152](#D152), [D219](#D219) (the effect of `window`). In vi mode `:set window=0` makes nvi crash at once (SIGBUS, a map of no lines; measured 2026-12-29). In a script nvi's `1z` then prints the whole file, because the count `window - 1` wraps around.
- KEEP (user, 2026-12-29): 0 is taken as 1, the smallest size a screen can have. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D530"></a>

### D530 -- The `backup` option value is shell-expanded in nvi (quotes removed); govi uses it literally [FIXED]
- Kind: behavior
- Operation(s): `:set backup=...` then `:w`
- Fixture: `f`, 10 lines
- Keys: `ex -s f` with the script `set backup='%.bak'`, `d`, `w`, `q`
- nvi: creates `f.bak` (mode 600) holding the old text; the quotes are removed by the expansion.
- govi: creates a file literally named `'f.bak'` (with the quotes), mode 600.
- Reproduced: hunt3 (files F23, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: set.opt.texi (backup) says only `#`, `%` and `!` are expanded, so nvi's quote removal goes beyond the documentation, but it is not clearly wrong. Related: [D433](#D433), [D454](#D454) (backup file creation).
- Fixed (2026-12-29, user: follow nvi, except for a file name with a blank): the value is expanded as a file name argument is: quotes, `~`, `$VAR`, `$(...)` and patterns go through the shell, `#` is the alternate file name (it was not replaced before), `%%` is the name twice, `\%` a percent sign, and a value that gives more than one name, or none, stops the write with nvi's message. In a buffer with no name `%` is the name being written. Test: engine/backup_d530_test.go.
- Deliberate difference (user, 2026-12-29): the file name put in for `%` or `#` stands for itself, whatever characters are in it. nvi splits it at a blank and has the shell read it, so with `%.bak` the files `my file` and `it's` cannot be written ("%.bak expanded into too many file names", "Shell expansion failed"). For the same reason a quoted blank in the value itself (`'old copy'`) is part of the name. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D531"></a>

### D531 -- `:!pwd` after `:cd` prints the physical path in nvi, the logical path in govi; `..` after a symbolic link names another file [FIXED]
- Kind: behavior
- Operation(s): `:cd`, then `:!pwd`
- Fixture: `/tmp/cwpwd` containing `f`, `sub/` and `home/`, started from the directory `/tmp/cwpwd` reached through the macOS `/tmp` symlink; HOME is `/tmp/cwpwd/home`
- Keys: `cd /tmp/cwpwd && ex -s f` with the script `cd sub`, `!pwd`, `cd`, `!pwd`, `q!`
- nvi: `/private/tmp/cwpwd/sub` and `/private/tmp/cwpwd/home`.
- govi: `/tmp/cwpwd/sub` and `/tmp/cwpwd/home`.
- Reproduced: hunt3 (files F24, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: only when the editor is started through a symlinked path; started from `/private/tmp/...` both print `/private/tmp/...`. Both paths are valid, so this is benign. Related: [D118](#D118) (`:cd` expansion), [D447](#D447) (`:sh` directory).
- Notes (2026-12-29): not benign. govi took `..` out of a path as text, so with `lnk` a link to `real/sub`, `lnk/../n` was the `n` beside the link and not `real/n`, in a file argument, `:e`, `:r`, `:w`, `:cd` and `cdpath`; also as `../n` in a directory entered through a link. `:w! ../n` wrote the wrong file, with no message.
- Fixed (2026-12-29, user: fix the cause): `..` is taken as the system takes it (`cleanPath` in engine/cwd.go), and `:cd` keeps the directory's own path, as nvi's getcwd gives it. The directory govi was started in keeps the name the shell gave it, as in nvi. Also for `govi -g` and file-name completion. 39 link and `..` cases compared with nvi. Tests: engine/cwd_d531_test.go; cmd/govi TestResolveOpenPathsThroughLink.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D532"></a>

### D532 -- Back in vi from ex mode (`Q`), the cursor column after `-` and after a search address [FIXED]
- Kind: behavior
- Operation(s): `Q`, then an ex command that moves the line (`-`, `/RE/`), then `vi`
- Fixture: 12 lines; line 1 `the quick brown fox`, line 2 `  jumps over (the) lazy dog.`, line 3 `foo.bar baz_qux  quux`, line 4 `(a b) {c d} [e f]`
- Keys: `jjQ`, then `-<CR>`, then `vi<CR>`, each sent as its own write (nvi flushes type-ahead after `Q`). Second case: `jjQ`, `/e/<CR>`, `vi<CR>`.
- nvi: after `-` the cursor is on row 1 col 2 (the first non-blank of line 2); after `/e/` it is on row 3 col 13 (the match).
- govi: row 1 col 0; row 3 col 0.
- Reproduced: hunt3 (vicmds F17, cross-check vs1), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: also with a `p` between the commands. Related: [D174](#D174) (start line), [D245](#D245), [D306](#D306), [D521](#D521) (output after `vi`).
- Fixed (2026-12-29, user: follow nvi): a bare address and a `<newline>` keep the address's column as `:p` does (the match's, the cursor's for `.`, `+` and `-`, 0 for a number), and `vi`, with an address or without, goes from there to the next nonblank. 70 cases compared with nvi; two still differ, both after a line too short for the column that begins with a blank (nvi column 0, govi the first nonblank or the last column). Test: engine/excol_d532_test.go.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D533"></a>

### D533 -- `R` crossing the wraplen margin loses one original character in nvi [KEEP]
- Kind: behavior
- Operation(s): `R` with `wraplen`
- Fixture: one line `the quick brown fox jumps over the lazy dog and keeps running far away`; `:set wl=20`
- Keys: `RXXXXXXXXXXXXXXXXXXXXXXXX YYY ZZZ<Esc>` (24 X)
- nvi: line 2 is `YYY ZZZthe lazy dog and keeps running far awa` (the final `y` is gone).
- govi: line 2 is `YYY ZZZhe lazy dog and keeps running far away`.
- Reproduced: hunt3 (input F8, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: an nvi bug. At each wrap the last character of the original line is lost, and one character that was typed over stays behind (the `t`); two wraps end the line in `far aw`. In govi each typed character replaces one. Non-R wraps (`i a o cw A`) match. Related: [D055](#D055), [D225](#D225), [D043](#D043).
- KEEP (user, 2026-12-29): text at the end of the line that was not typed over must stay. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D534"></a>

### D534 -- `wrapmargin` larger than the screen width: nvi never wraps, govi wraps at every word [FIXED]
- Kind: behavior
- Operation(s): `:set wm=N` with N >= the number of columns, then typing
- Fixture: empty buffer, 80 columns
- Keys: `:set wm=100<CR>`, then `iaaa bbb<Esc>`; also `iaaa bbb ccc<CR>ddd eee<Esc>`
- nvi: one line `aaa bbb` (file `aaa bbb`), cursor 0,6; the second case is 2 lines.
- govi: `aaa` and `bbb` on two lines, cursor 1,2; the second case is 5 lines.
- Reproduced: hunt3 (input F9, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: `wm=79` matches. In nvi (v_txt.c) the margin is columns minus wm, which goes negative, so nvi never wraps; that looks accidental but harmless. Related: [D055](#D055).
- Fixed (2026-12-29, user: follow nvi): a `wrapmargin` as wide as the screen or wider breaks no line, and `wraplen` does not take its place. It is measured against the screen, so `wm=45` stops wrapping in a `:vsplit` of 40 columns. 25 cases compared. Test: `engine/wrapmargin_d534_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D535"></a>

### D535 -- A failed `:s` with `\|` rings the bell in nvi, not in govi [KEEP]
- Kind: behavior
- Operation(s): `:s` with a pattern that does not match
- Fixture: three lines `abc`, `a+c`, `aac`
- Keys: `:%s/\(a\|b\)c/X/<CR>` (also `:%s/a\|b/X/<CR>`)
- nvi: `No match found.` and 1 bell.
- govi: `No match found.` and no bell.
- Reproduced: hunt3 (display F19, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: a plain non-matching `:%s/zzz/X/` gives no bell in either. Related: [D198](#D198) (wording), [D509](#D509).
- Cause (2026-12-29; the regex code, blamed here before, has no part in it): when a command fails, nvi looks for a `|` in the command's own text to guess whether more commands were waiting (ex/ex.c ex_cmd, `err:`). The `|` of the pattern is taken for a separator, so nvi reports "Ex command failed: pending commands discarded" though nothing was discarded; in vi that report is only a bell. In ex mode and with `verbose` set the text is shown. The same goes for a `|` in the replacement (`:s/zzz/a|b/`) and for a failed `:r !cmd|cmd`. Where commands are discarded (`:s/zzz/X/|p`), and for an address (`:/a\|b/`), both editors report it.
- KEEP (user, 2026-12-29): nvi's report is false. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D536"></a>

### D536 -- Counted `R` from the last character leaves a NUL after the text in nvi [KEEP]
- Kind: display
- Operation(s): `R` with a count, started on the last character
- Fixture: one line `abc`
- Keys: `$2RXY<Esc>` (also `$3RXY<Esc>`)
- nvi: the line shows `abXYXY^@` and `:w` writes 8 characters including a NUL byte; the cursor is at 0,5.
- govi: the line is `abXYXY` (7 characters); cursor 0,5.
- Reproduced: hunt3 (vicmds F6, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: nvi looks buggy (a stray NUL is written to the buffer). `l2RXY` matches. The first report also named `$3C` and `wc2$`; the cross-check found those are a different effect (see [D004](#D004), [D281](#D281), [D043](#D043)): `$3CXY` on `abc` matches. The same happens from further left when the repeats run past the end of the line (`$h2RXY`).
- KEEP (user, 2026-12-29): a NUL that was not typed must not get into the file. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D537"></a>

### D537 -- Abbreviation expansion overflow (`:ab aa aa x`): stale character and message lifetime [FIXED]
- Kind: display
- Operation(s): an abbreviation whose expansion contains its own lhs, then the trigger key
- Fixture: one line `x`; `:ab aa aa x`
- Keys: `Aaa ` (no Esc); and `Aaa <Esc>`; also `:ab q quick q` then `Aq <Esc>`
- nvi: without Esc the first row shows `xaa`; after Esc the message row is empty.
- govi: without Esc the first row shows `xa` (same cursor 0,2, same message text); after Esc the message row still shows `Abbreviation exceeded expansion limit: characters discarded`.
- Reproduced: hunt3 (input F19, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: related [D166](#D166), [D167](#D167), [D225](#D225) (abbreviations).
- Fixed (2026-12-29, user: follow nvi): the message goes at the next key typed, so the row shows the mode again. Kept (user, 2026-12-29): the stale `a` that nvi leaves on the screen past the cursor is not drawn, as in [D056](#D056); it is not in the text. Do not ask about it again. Test: `engine/abbrevmsg_d537_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D538"></a>

### D538 -- Typing exactly to the right margin: the wrapped row is blank in nvi, `~` in govi [FIXED]
- Kind: display
- Operation(s): insert text so the line is exactly the screen width (or a tab fills the row)
- Fixture: empty buffer, 80 columns
- Keys: `i` and 80 `a` (no Esc); also 160 `a`; `i`, 72 `a`, `<Tab>`; `i`, 81 `a`, `<BS>`
- nvi: the row below the text (where the cursor is, 1,0) is blank; after the `<BS>` over the wrapped character that row still shows `a`.
- govi: that row shows `~`; after the `<BS>` it shows `~`. Cursor positions are the same.
- Reproduced: hunt3 (input F20, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: 79 `a` matches. Related: [D216](#D216), [D217](#D217) (a tab cut at the margin), [D394](#D394) (a message exactly the screen width).
- Fixed (2026-12-29, user: follow nvi): while text is typed at the end of a line, the line has one more blank cell, for the cursor (nvi's CH_CURSOR, vi/v_txt.c TXT_APPENDEOL), so a line that ends at the right margin takes one more row and pushes the next lines down. In the middle of a file the cursor used to sit on the text of the next line. The row goes at `<Esc>`. The engine counts the cell in `screenLines` (`inputCell`) and the frontends get it as `DisplayLine.InputCell`. Tests: engine/inputrow_d538_test.go, TestComposeInputRow (frontend/grid), TestFrontendInputRow (frontend/tcell).
- Kept: after a `<BS>` govi draws the row blank, without the erased character (D056). With `list` the `$` comes after the cell ([D226](#D226), fixed the same day).
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D539"></a>

### D539 -- `^S` in command mode: govi shows `^S isn't a vi command`, nvi shows nothing [KEEP]
- Kind: display
- Operation(s): typing `^S` in vi command mode
- Fixture: 5 lines `one` .. `five`
- Keys: `^S` (0x13)
- nvi: the status row stays `f: unmodified: line 1`; no bell.
- govi: `^S isn't a vi command`.
- Reproduced: hunt3 (display F15, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: under the PTY the tty driver's IXON swallows `^S` before nvi reads it, as in insert mode ([D222](#D222), kept); govi puts the terminal in raw mode and sees the key. `^Q` also differs: nvi leaves the status row, govi shows the file info line `f: 5 lines, 24 characters` (the load-message difference, not new). Related: [D203](#D203), [D409](#D409).
- KEEP (user, 2026-12-29): nvi does not see the key, as the terminal takes `^S` to stop its output until `^Q`. govi does not bring that back; the message is harmless, and this goes with [D222](#D222). Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D540"></a>

### D540 -- `:f` after `:n`: govi repeats `N files to edit:` on the first `:f` after every `:n` [FIXED]
- Kind: display
- Operation(s): `:f` (file info) with several files in the argument list
- Fixture: `f`, `g`, `h` (10 lines each)
- Keys: `ex -s f g h` with the script `f`, `f`, `n`, `f`, `f`, `n`, `f`, `q!`
- nvi: `f: 3 files to edit: unmodified: line 10 of 10 [100%]` only for the first `:f` after startup; every later `:f` is `NAME: unmodified: line 10 of 10 [100%]`.
- govi: `3 files to edit` also on the first `:f` after each `:n` (`g: 3 files to edit: ...`, `h: 3 files to edit: ...`); not on a second `:f` in a row.
- Reproduced: hunt3 (excmds F33 and files F2, cross-check vs1), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: the first report said "every `:f`"; the cross-check corrected it to the first `:f` after each `:n`. Related: [D193](#D193) (kept: the load message), [D117](#D117).
- Fixed (2026-12-29, user: follow nvi): the count is in the first status line after the argument list changes, and nowhere else (nvi SC_STATUS_CNT): the line shown at the start, after `:n file ...`, `:N file ...` and `:rew`. It reads "f: 3 files to edit: 3 lines, 6 characters"; the wording after the count is still [D193](#D193). `^G` and `:f` have it only when no such line came first: in a silent session (`ex -s f g`, first `:f`), and on the same line as the command (`:n f g|f`). `:n`, `:prev`, `:e` and `^^` never show it. With it, `:E new`, `:N new` and `:vs new` lose the period after "new: new file: line 1", which nvi does not have, and `:E new|f` shows only what `:f` says. About 55 screen cases and two scripts compared. What still differs, and did before: after `:n f g|E h` nvi stops to show f's status line before it splits the screen, and govi does not. Test: `engine/filecount_d540_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D541"></a>

### D541 -- A huge line number: nvi `Address value overflow`, govi `Illegal address: only 10 lines in the file` [KEEP]
- Kind: cosmetic
- Operation(s): an address too large for a number
- Fixture: `f`, 10 lines
- Keys: script `99999999999p`, `q!` (also `1,99999999999p`)
- nvi: `script, 1: Address value overflow`; exit 1.
- govi: `script, 1: Illegal address: only 10 lines in the file`; exit 1.
- Reproduced: hunt3 (excmds F31, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: both refuse; only the wording differs. Related: [D030](#D030) (vi counts), [D080](#D080) (addresses past the end).
- KEEP (user, 2026-12-29): nvi keeps line numbers in 32 bits, so the overflow message comes from 4294967296 up; govi has 64 bits and gives it only for numbers that do not fit those. Up to 4294967295 the two agree, and both refuse the command in every case. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D542"></a>

### D542 -- In `ex -s`, a `set` error is printed after the output of later commands in govi [FIXED]
- Kind: behavior
- Operation(s): batch script with an error in the middle, then more output
- Fixture: any file
- Keys: script `set nu?`, `set ts=3;set nu?`, `set nu?`, `q!` (stdout and stderr to separate files)
- nvi: stdout is `nonumber`, then `script, 2: set: ts option: 3;set is an illegal number`, then `nonumber` (command order); exit 1.
- govi: `nonumber`, `nonumber`, then the error line; exit 1.
- Reproduced: hunt3 (display F18, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: both messages go to stdout and stderr is empty in both, so this is not a stream-merge artifact. Related: [D282](#D282), [D326](#D326).
- Correction (2026-12-29): the output came from the same command, not a later one: `set ts=3;set nu?` is one `set` with the arguments `ts=3;set` and `nu?`. nvi's opts_set writes every error as it finds it and the queried options at the end, so the errors always come first, whatever the order typed. govi did that in vi mode; in ex mode (a script, `Q`, `-c`, EXINIT) the list came first.
- Fixed (2026-12-29, user: follow nvi): in ex mode too the errors are written before the list. Also, a failure in a file that a `-c` command sources names the file's line only, not "-c option, 1: so, 2:". 83 batch cases compared: the same but for five with nvi's exit status 0 after a failed `-c` ([D172](#D172), kept). Test: `engine/setorder_d542_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D543"></a>

### D543 -- Backslash-newline continuation inside an ex command is not honored by govi [FIXED]
- Kind: behavior
- Operation(s): `:s` with `\<NL>` in the replacement, `:g` with `a`/`i`/`c` and a `\` line, in a script read from stdin
- Fixture: `f`, 10 lines
- Keys: `ex -s f` with scripts: (1) `s/e/\`, `/`, `%nu`, `q!`; (2) `g/one/a\`, `inserted`, `.`, `%nu`, `q!`; (3) `g/o/s/o/0/\`, `s/e/E/`, `%p`, `q!`; (4) `2a\`, `foo`, `.`, `q!`
- nvi: (1) splits line 10 `ten` into `t` and `n`; (2) appends `inserted` after `one`; (3) runs both substitutes on each line holding an `o` (`0nE`, `tw0`, `f0ur`); (4) `Usage: [line] a[ppend][!]` then `Ex command failed: pending commands discarded`.
- govi: reads the `\` line as a complete command and the next line as a separate one: (1) line 10 becomes the three characters `t\n` and the `/` line runs as a search; (2) and (3) `Usage: ...` (the s or a usage line) then `Ex command failed: pending commands discarded`; (4) the usage line without the `pending commands discarded` line.
- Reproduced: hunt3 (excmds F10 and input F3, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: extends [D095](#D095) (fixed: `:g` a/i/c text taken from after `|`) and [D106](#D106) (fixed: `^V^J` in the replacement), which did not cover a `\` at the end of an input line continued on the next line. vi.ref documents `\<newline>` in replacement text. A bare `2a\` fails in both. The first report's `g/./a|X` sub-case is a different cause (nvi fails with `Illegal address`, govi appends X after every line); not examined here. Related: [D346](#D346).
- Fixed (2026-12-29, user: follow nvi): a line that ends in a backslash takes in the next one in a script, a `:so` file, a startup file and ex mode, there with no prompt; in a file a `^V` at the end of the line does it, too. A `:g`, `:v` or `:!` ends at a `<newline>` with no backslash before it, `:r !` and `:w !` at any, and so does a comment; what follows is the next command (it was part of the command, also in `-c` and EXINIT). A script that ends after such a backslash does not run the command, and exits 1. Tests: engine/exlines_d543_test.go, cmd/govi TestRun_batchContinuedLines.
- Left: after a command of several lines nvi's line numbers in error messages are off (it counts the lines of a `:s` as one, and those of a `:g` twice); govi names the line in the file on which the command starts. A `set` line that ends in a backslash is [D559](#D559), where the line numbers after such a line were also put right.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D544"></a>

### D544 -- The initial previous-context mark `''` in ex batch mode: the last line in nvi, line 1 in govi [FIXED]
- Kind: behavior
- Operation(s): `''` as the first command of a session
- Fixture: `f`, 10 lines
- Keys: `ex -s f` with the script `''p`, `''=`, `q!`
- nvi: prints `ten` and `10`.
- govi: prints `one`; the `''=` line prints `10` (only the first command differs because `''p` moves the cursor).
- Reproduced: hunt3 (excmds F18, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: extends [D068](#D068) (fixed in vi mode: a loaded file gets the previous-context mark at the cursor, so `d''` right after startup deletes line 1). In ex mode the cursor starts on the last line ([D174](#D174)) but govi's mark is still line 1. After any real motion both agree. Run `''=` alone as the first command to see 10 vs 1.
- Fixed (2026-12-29, user: follow nvi): the mark starts with the cursor on the last line when a session starts in ex mode, with or without a script, and for a `-c` command, also when the session goes on in vi (`vi -c 'set ai' f`, then `kkd''`). Test: engine/viops_test.go TestInitialPrevContextMarkEx; conformance TestExBatchBinaryConformance start-context-mark. In an empty file the message for `''` still differs ("Illegal address: the file is empty", nvi "Mark ': not set").
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D545"></a>

### D545 -- `vi -v f` with stdin a pipe: nvi refuses with exit 1, govi tries /dev/tty and exits 0 [KEEP]
- Kind: behavior
- Operation(s): starting vi mode when stdin is not a terminal
- Fixture: `f`
- Keys: `printf 'q\n' | vi -v f`
- nvi: `ex/vi: Vi's standard input and output must be a terminal`; exit 1.
- govi: opens /dev/tty; with no controlling terminal it prints `govi: cannot initialize terminal: open /dev/tty: device not configured` and exits 0.
- Reproduced: hunt3 (files F19, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: extends [D337](#D337) and [D485](#D485) (fixed: `:vi` from a script gives the nvi message and exit 1), which did not cover starting in vi mode. The case needs a harness without a controlling tty; with one, govi would run on /dev/tty while nvi still refuses. The exit status 0 after a failed terminal setup looks like the govi bug.
- KEEP (user, 2026-12-29): at a terminal, vi mode works with standard input or output redirected (`vi f </dev/null`, `vi f >out`, `grep -l foo *.c | xargs vi`), where nvi refuses. Do not ask about it again. ex is different and the same as nvi: input that is not a terminal is its script, so `| xargs ex` reads an empty one and ends at once (`xargs -o ex` is interactive).
- Fixed (2026-12-29, user): with no terminal at all govi prints nvi's message on standard error and exits 1. Left: the messages of a failed `-t` waiting for the screen, which nvi writes there too, are not shown. Test: `cmd/govi/noterminal_d545_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D546"></a>

### D546 -- `"aX` failing at column 0 leaves the buffer prefix pending in govi [FIXED]
- Kind: behavior
- Operation(s): `"a` before `X` (or another command) that fails
- Fixture: one line `one`
- Keys: `"aX"ap`; also `"aXp`
- nvi: `"aX"ap`: bell, `Buffer a is empty`, text unchanged, cursor 0,0. `"aXp`: bell, `The default buffer is empty`.
- govi: `"aX"ap`: bell, the line becomes `opne` and the cursor is at 0,2 (the `"` is dropped, then `a` starts an append and `p` is typed). `"aXp`: bell, `Buffer a is empty` (the failed command keeps the buffer name).
- Reproduced: hunt3 (vicmds F9, cross-check vs1), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: `"ax"ap` matches. Extends [D290](#D290), [D019](#D019) and [D020](#D020) (fixed: register-prefix parsing, counts before the register, a failed counted put dropping its count), which did not cover a buffer-taking command that fails at column 0. nvi's behavior is sane; govi leaks the pending buffer prefix.
- Found by: hunt3 (fresh pass, 2026-12-10)
- Fixed (2026-12-24) with [D580](#D580): a command that fails no longer leaves its buffer name for the next one; `"aX"ap` and `"aXp` match nvi (tested 2026-12-29). Test: engine/diffrun_test.go TestFailedCommandDropsBuffer.

<a id="D547"></a>

### D547 -- `d)` `>)` `c)` `y)` when the motion runs to the last line without a sentence end [KEEP]
- Kind: behavior
- Operation(s): `)` as an operator target near the end of the file
- Fixture: three lines `a`, `b`, `xyz`
- Keys: `d)`; `>)`; `jd)`; `c)Q<Esc>`
- nvi: `d)` leaves `xyz`; `>)` indents `a` and `b` only; `jd)` leaves `a` and `xyz`; `c)Q<Esc>` gives `Q` and `xyz` (the region stops at column 0 of the last line).
- govi: `d)` empties the buffer; `>)` also indents `xyz`; `jd)` leaves `a`; `c)Q<Esc>` gives `Q` only.
- Reproduced: hunt3 (vicmds F10, cross-check vs1), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: plain `)` matches. Extends [D058](#D058) (fixed: `)` as a target ends on a line boundary or column 0; kept: the backward `(` column-0 forms), [D061](#D061) and [D376](#D376); the end-of-file case with no sentence end was not listed. Dot repeats of `>)`, `d)`, `c)` near the end of a 12-line file differ for the same reason. In vi/v_sentence.c the end of the file (CS_EOF) is handled as an end in column 0 is: from column 0 of an earlier line the last line is left out. From within a line, and with one line in the file, the two editors agree. D058 names it as an nvi bug that is not copied.
- KEEP (user, 2026-12-29): the last sentence includes the last line, and `d)` agrees with `d}`. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D548"></a>

### D548 -- `<Esc>` followed by `O` or `[` in the same input burst is swallowed by govi [FIXED]
- Kind: behavior
- Operation(s): leaving insert mode and typing `O` (or `[`) with no pause
- Fixture: `one two three`, `four five six`, `seven`
- Keys: `iab<Esc>Onew line<Esc>` sent as ONE write
- nvi: `new line` is opened above and the first line is `abone two three`; cursor 0,7.
- govi: one line `abew lineone two three`; cursor 0,8 (`<Esc>On` was read as an SS3 key sequence, insert continued, the `n` was lost).
- Reproduced: hunt3 (input F14, cross-check vs1), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: with `<Esc>` and `Onew line<Esc>` as separate writes both match nvi. More: `iab<Esc>[2` in one burst: nvi leaves insert and shows `Usage: [[`, govi stays in insert (cursor 0,2); `iab<Esc><Esc>x`: nvi bells once for the second `<Esc>`, govi does not. `:set esckeytime=0` changes neither. Extends [D373](#D373) (fixed: a split `<Esc>[A` is one key; escapetime) and [D163](#D163) (left: tcell decodes known sequences itself, so `<Esc>On` is eaten as a key), [D293](#D293). Matters for pasted text and fast typists; may depend on write timing in the harness.
- Fixed (2026-12-24, tcell v2.13.17): the decoder takes only real sequences, waits 50 ms for the rest of one (500 ms once a parameter has been read), and gives back as keys what is not one. The stress test of that day (S2) had found worse cases: `<Esc>` and `X`, `]`, `^` or `_` began a control string without an end, and govi ignored every later key; `N` and `\` were lost, `^V<Esc><Esc>:` typed the command into the text, and `<Esc>^^` or `<Esc>^]` said "isn't a vi command". Left: `<Esc>OA` to `OD`, `OF`, `OH`, `OP` to `OS` and `<Esc>[A` in one read are the terminal's cursor and function keys, as in nvi with such a terminal; `<Esc>O` and one of `E M j`-`y` with nothing after it in the read is taken for a keypad key and dropped. Tests: cmd/govi/ptyrawinput_test.go TestPtyEscThenText, frontend/tcell/inputkey_test.go, and input_test.go in the tcell fork.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D549"></a>

### D549 -- `:map ^A x` typed as caret and `A`: nvi takes only ^V-quoted bytes as control characters [FIXED]
- Kind: behavior
- Operation(s): `:map` with `^A` typed as two characters, and the listing
- Fixture: one line `abc def`
- Keys: (1) `:map ^A x<CR>`, then a real 0x01; (2) `:map ^A x<CR>`, then the two characters `^` `A`; (3) `:map ^A x`, `:map ^V^A y`, `:map`
- nvi: (1) the map does not fire; `^A` runs the search-word command: `Search wrapped`, text unchanged. (2) the map fires: `bc def`, cursor 0,0. (3) lists two separate `^A` entries (`^A y` and `^A x`).
- govi: (1) the map fires: `bc def`. (2) it does not fire: `^` moves, `A` appends: text unchanged, cursor 0,7. (3) lists one `^A` entry (the second replaces the first).
- Reproduced: hunt3 (input F4, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: govi expands caret notation in the lhs. nvi stores the literal characters; control characters need `^V` (vi.ref). Extends [D161](#D161) and [D158](#D158) (fixed: maps with ^V-quoted control lhs, map listing), which did not cover caret notation.
- Fixed (2026-12-29, user: follow nvi): both sides of a map are the characters typed. The right side had the same fault, which mattered more: `:map T ^D` (first nonblank, then `D`) scrolled. 16 cases compared in a pty: the same. Test: `engine/mapcaret_d549_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D550"></a>

### D550 -- `rx` on an empty file: 2 bells in govi, 1 in nvi [KEEP]
- Kind: behavior
- Operation(s): `r` on an empty buffer
- Fixture: an empty file (0 bytes)
- Keys: `rx`
- nvi: 1 bell; the screen is unchanged.
- govi: 2 bells; the screen is unchanged.
- Reproduced: hunt3 (display F14, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: also in one write, in chunks and key by key. `5rx` that fails on a non-empty file gives 1 bell in both. In the same file `rZ` differs the other way: nvi shows `Error: unable to retrieve line 1` and does not bell, govi bells and shows nothing (see [D316](#D316), an nvi bug). Extends [D203](#D203) (fixed: matching boundary bells on an empty buffer for `x dd yy >> << Y`), which did not list `r`.
- KEEP (2026-12-29): a duplicate of [D316](#D316), where nvi's `r` on an empty buffer was found to be an nvi bug and not copied. Tested key by key: `r` fails at once in both editors and the next key is a command of its own. On an empty file nvi's `r` shows "Error: unable to retrieve line 1" and does not ring; govi rings, as both do on an empty line. The `x` then rings once in both. 23 cases; only those seven on an empty file differ, all in the `r`. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D551"></a>

### D551 -- `:map` listing: nvi shows terminfo default maps, `map #N` maps and a prompt; govi only user maps [KEEP]
- Kind: display
- Operation(s): `:map`, `:map!`, `map #N`
- Fixture: 10 lines; TERM=xterm in batch, goterm's TERM on the screen
- Keys: batch: `map #1 dd`, `map`, `map x dd`, `map`, `q!`. Screen: `:map x dd<CR>`, `:map<CR>`; also `:map<CR>` and `:map!<CR>` alone.
- nvi: batch: the first `map` lists `^[OP  dd    function key 1`, the second lists that and `x     dd`. Screen: `:map` lists the seeded keypad maps (`^[[2~ i insert at cursor`, `^[[3~ x delete character`, `^[[5~ ^B page up`, ... ) and `x dd`, then `Press any key to continue [: to enter more ex commands]:`; `:map!` lists `^[[A ^[ka cursor up` and the other cursor maps with the prompt.
- govi: batch: the first `map` prints nothing, the second lists `x     dd` only. Screen: only `x     dd` and no prompt; an empty `:map` gives `No command map entries.` and `:map!` gives `No input map entries.`.
- Reproduced: hunt3 (excmds F24, input F5, display F12, files F21, vicmds F19, cross-check vs1), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: the seeded entries depend on the terminfo of TERM. The function-key map itself works in govi; only the listing differs. Extends [D158](#D158) and [D295](#D295) (fixed: listing of user maps; D158 asks to check the cursor-key maps) and [D163](#D163) (`#N` maps). nvi is not buggy here.
- Fixed in part (2026-12-29, user): `:map` and `:map!` list a function-key map, as it was typed: `#1    dd`. Before, `:map` said "No command map entries" after `:map #1 dd`. nvi shows the string the terminal sends for the key and its name (`^[OP  dd    function key 1`); govi has no such string for it, and none at all in GoVi.app. Test: engine/maplist_d158_test.go TestMapListing, TestMapListingFuncKey.
- KEEP (user, 2026-12-29): this is a real difference. In nvi the cursor and editing keys are maps, made from the terminal's terminfo entry when the screen starts, so `:map` lists them (12 for an xterm: `^[OA  k     cursor up` ...; 4 for `:map!`), with the prompt that a list of more than one line gets, and `:unmap` can remove them. In govi those keys are not maps, so `:map` does not list them and `:unmap` does not know them; a `:map` of one still replaces what it does ([D608](#D608)). Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D552"></a>

### D552 -- `q` at the more prompt of `:g/line/p` did not stop the command [FIXED]
- Kind: display
- Operation(s): answering `q` at the more prompt of a long `:g` listing
- Fixture: 40 lines `line`
- Keys: `:g/line/p<CR>`, then `q` (a second write)
- nvi: `Interrupted` on the status row; 1 bell. (When the cursor's move scrolls the screen by one line, as here, nvi writes the message and then draws the scrolled text over it, so the row ends up blank: a drawing bug, not copied.) nvi stops the command itself at the prompt, so `:g/line/s/l/L/p` and `q` changes 24 of 60 lines and leaves the cursor on line 24.
- govi: the status row shows `Interrupted`; no bell. The command had run to its end before the first page was shown: all 60 lines were changed, and `:%p|1,30d` and `q` still deleted the 30 lines.
- Reproduced: hunt3 (excmds F37, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: `:1,40p` then `q` matches in both. Extends [D204](#D204) and [D215](#D215) (fixed: `^C` or `q` at the more prompt ends the listing and shows Interrupted, tested for `:%p`), which did not cover the `:g` path.
- Fixed (2026-12-29, user: follow nvi): a command typed at the colon prompt, or run from a map or an `@` buffer, waits each time its output fills the screen (vs_msg.c vs_scroll, vs_wait) with only what is shown done, and goes on at a key. `q` or `^C` stops it there: `:g`, `:v`, `:s`, `@` and the commands after a `|` do no more, one `u` undoes what was done, the message is "Interrupted; 24 lines changed", and thrown-away commands ring the bell. Keys queued behind the command, the rest of a map for example, answer the prompts, the last one ("[: to enter more ex commands]") too; govi ran them as commands. The mapped keys left after a `q` or `^C` are thrown away with a bell and the message is plain "Interrupted" (govi said "Interrupted: mapped keys discarded", which nvi keeps for vi commands), with the report on the same row. In the apps a click or a scroll is ignored at such a prompt, and Save, a paste or closing the window ends the command first, as `q` does. A command given with `-c`, in a startup file or in ex mode still prints without stopping. 201 cases compared on the screen, at three sizes: what differs is the blank row above, `:set all` (other options), the row above the first page, and which rows show above a prompt when the message and the report take two lines. Code: `engine/pagewait.go`. Tests: `engine/pagewait_d552_test.go`, conformance TestViConformance page-*, gui/bridge TestPagedCommandAcrossThreads.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D553"></a>

### D553 -- Scrolling when typing a long wrapped line pushes the cursor row off the bottom [FIXED]
- Kind: display
- Operation(s): `o` or `O` with a long text line, then Enter and more text
- Fixture: 8 lines `line N text`; screen 8 rows by 40 columns
- Keys: `G`, `o`, 300 `x`, `<CR>`, 80 `y` (no Esc), in one write or key by key
- nvi: rows 0-2 are full `x` rows, row 3 is the last 20 `x`, rows 4 and 5 are `y` rows, row 6 is blank; cursor 6,0.
- govi: rows 0-3 are full `x` rows, row 4 is 20 `x`, rows 5 and 6 are `y` rows; cursor 7,39 (on the status row).
- Reproduced: hunt3 (input F17, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: nvi keeps a row for the cursor after the last `y`; govi scrolls only as far as the text. The first report's short-line cases (12 `x<CR>` after `GO`, `3Gox...` on a 4-row screen) differ only when the keys arrive in one write and are type-ahead artifacts. Extends [D216](#D216) (fixed: viewport placement for wrapped and tall lines, not O/P above a cut top line) and [D467](#D467) to the typing-time case.
- Fixed (2026-12-29) with [D538](#D538): the cursor's cell counts in the scroll too, so the screen scrolls until the cursor's row is on it. Two more rules of nvi's vs_sm_reset were missing for a line whose first rows are above the screen: every key typed on it, and `A` or `a` at its end, shows it again from its first row, and so does `<Esc>` for the first line of an input of several lines (txt_resolve stores that line then). Left: `O` above such a line ([D216](#D216)). Not copied: after `<CR><Esc>` with the first line of the input partly above the screen, nvi leaves the cursor on row 0 while the current line is lower down. Test: engine/inputrow_d538_test.go.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D554"></a>

### D554 -- When one command produces two messages, govi shows one; nvi shows both with a prompt [FIXED]
- Kind: display
- Operation(s): autowrite with `:n`, `:tag`; `:wq` on an unnamed buffer; `:e DIR`
- Fixture: files `f` (3 lines) and `g` (2 lines); `EXINIT='set aw'`; a `tags` file with `foo`; a directory `d`
- Keys: (1) `x:n<CR>`; (2) `x:tag foo<CR>`; (3) started with no file: `ix<Esc>:wq<CR>`; (4) `:e d<CR>`
- nvi: (1) `f: 3 lines, 5 characters.` and `g: unmodified: line 1` over a divider and `Press any key to continue:` (cursor 23,27); (2) the same with `g: unmodified: line 2`; (3) `<tmp>: 1 lines, 2 characters.`, `File is a temporary; exit will discard modifications.` and `Press any key to continue [: to enter more ex commands]:`; (4) `Warning: d is not a regular file.`, `d: unmodified, UNLOCKED: line 1` and the prompt. The next key typed is eaten by the prompt.
- govi: one status line each: (1) `g: 2 lines, 6 characters`; (2) the same; (3) `File is a temporary; exit will discard modifications.`; (4) `Warning: d is not a regular file.`.
- Reproduced: hunt3 (files F4, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: extends [D196](#D196) (fixed: ex output and messages share nvi's vs_msg path; `:wn` shows both messages), which tested only `:wn`. Related: [D194](#D194) (temporary file `:wq`). Not a nvi bug (a documented two-message prompt). The load-line wording (`unmodified: line 1` vs `2 lines, 6 characters`) is a separate known difference.
- Fixed (2026-12-29, user: follow nvi): a command that writes the file and goes on keeps the write's message: `:n`, `:prev`, `:rew`, `:tag`, `^]`, `^T`, `^^` with autowrite, and `:wn`, `:wq`, `:x` and `ZZ`. Both messages are shown, joined by "; " when they fit on one row, else on two with the prompt; ex mode prints them in turn. `:wq` in a temporary buffer now says what it wrote before it warns, and `:wn` there warns too (it went on to the next file). The refusal after `:wn>> file` has a line of its own ([D113](#D113)). A directory or a device has its warning ahead of the status line, in `:e`, a new screen, and at the start; with `-c` and in ex it is printed on the terminal before anything else, and a script's output has it without "script, 1: " in front. About 55 cases compared on both editors. What still differs: the wording of the status line ([D193](#D193)), and when the command also prints (`x:n|p`): nvi puts the write's message and the printed line on one row ("5 charactersfoo one"), govi on two. Tests: `engine/twomessages_d554_test.go`, TestRun_batchDirectory (cmd/govi).
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D555"></a>

### D555 -- A default-address command on an emptied buffer: nvi `doesn't permit an address of 0`, govi `Illegal address: the file is empty` [KEEP]
- Kind: cosmetic
- Operation(s): `:p`, `:d` and similar after the buffer was emptied in the session
- Fixture: `f`, 10 lines
- Keys: script `%d`, `p`, `q!`; and `1,10d`, `d`, `q!`
- nvi: `script, 2: The print command doesn't permit an address of 0` (and `The delete command ...`); exit 1.
- govi: `script, 2: Illegal address: the file is empty`; exit 1.
- Reproduced: hunt3 (excmds F26, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: a file that is empty from the start gives `the file is empty` in both. Extends [D100](#D100) (fixed: a central check gives `the file is empty` or `doesn't permit an address of 0` where nvi does) and [D080](#D080); a buffer emptied during the session was not covered.
- Cause and further effects (2026-12-29, about 40 commands compared in scripts): `%d` leaves nvi's current line at 0 (ex/ex_delete.c), where an empty file that was just opened has 1. So `s`, `&` and `~`, which permit 0, go on to "No match found" / "No previous regular expression"; `c` is refused, though it works on a file that was always empty; and one `u` after `%d` and then `pu`, `a` or `r` undoes both commands. The last looks like an nvi bug: common/log.c takes a saved cursor at line 0 (OOBLNO) to mean that none is saved, and logs no mark between the two commands. govi says "the file is empty", accepts `c`, and undoes one command at a time.
- KEEP (user, 2026-12-29): govi's result is the same however the file came to be empty, and it says what is wrong. Do not ask about it again.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D556"></a>

### D556 -- `-l` in batch mode: nvi prints `The lisp option is not implemented`, govi nothing [FIXED]
- Kind: cosmetic
- Operation(s): starting with `-l`
- Fixture: `f`
- Keys: `printf 'q!\n' | ex -e -l f`
- nvi: prints `The lisp option is not implemented`; exit 0.
- govi: prints nothing; exit 0.
- Reproduced: hunt3 (files F13, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: extends [D398](#D398) (fixed: ex `-l` prints the message; its test uses the program name `goex` and `-n`) and [D247](#D247). The `-e -l` start with a piped stdin still prints nothing, so the fix does not reach it (a gap or a regression on this path).
- Fixed (2026-12-29, user: follow nvi): with a script on standard input the message is the first line of output, with `-s` too, ahead of the messages of `-w`, `-t`, `-r`, `-c` and a directory. 16 command lines compared; what still differs is the "Press Enter to continue" that eats a script line ([D320](#D320)), the exit status without `q` ([D345](#D345)), and that nvi prints the message also before vi refuses to start without a terminal. Test: TestRun_batchLispFlag (cmd/govi).
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D557"></a>

### D557 -- `already locked, session is read-only`: the message and its prompt differ [FIXED]
- Kind: display
- Operation(s): starting a second editor on a file the first one holds
- Fixture: `f` (3 lines) and `g`, opened by a first editor; a second editor started on the same file
- Keys: second editor `vi f`; and `vi f g`
- nvi: `f already locked, session is read-only; f: unmodified, readonly: line 1`. With two files: `f already locked, session is read-only.`, then `f: 2 files to edit: unmodified, readonly: line 1`, then `Press any key to continue:`.
- govi: `f: already locked, session is read-only` (one line, no prompt in either case).
- Reproduced: hunt3 (files F14, cross-check vs2), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: with `set nolock` both open the file normally (only the load-line wording differs). Extends [D196](#D196) (its re-check list names this case, but the fix names only `:wn` and long messages), related [D443](#D443) (govi's own lock race) and [D322](#D322).
- Fixed (2026-12-29, user: follow nvi, the wording too): the warning, now "f already locked, session is read-only", is a message of its own ahead of the status line: on one row when both fit ("f already locked, session is read-only; f: 3 lines, 6 characters"), else on two with the prompt. With `-c` and in ex it is printed on the terminal before the first screen, which then waits for Enter; `ex -s` does not show it. The status line keeps govi's wording ([D193](#D193)). About 30 cases compared. Not copied: in a new screen (`:E f`, `:N`, `:vs f`, `:Ta`) nvi draws its mode line over the warning, so that only the file name is left ("f            ; f: unmodified, readonly: line 1"); govi shows it whole. Still different: `:e f|p` in vi, where nvi puts the warning and the printed line on one row (as in [D554](#D554)). Tests: `engine/locked_d557_unix_test.go`, `engine/recsplit_unix_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D558"></a>

### D558 -- `:mkexrc` writes `set noprint=` for the empty `noprint` option in govi [FIXED]
- Kind: cosmetic
- Operation(s): `:mkexrc FILE`
- Fixture: `f`, 10 lines
- Keys: `ex -s f` with the script `set ai nu ts=4`, `map Z dd`, `mkexrc x.rc`, `q!`
- nvi: `x.rc` has no `print` line.
- govi: `x.rc` has an extra line `set noprint=` (between `set msgcat=./` and `set number`).
- Reproduced: hunt3 (files F20 and excmds F25, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: `print` is a string option; its empty value is shown as `noprint=""` by `:set print?` in both, and sourcing `set noprint=` is harmless in both. govi writes the line, nvi skips an empty string. The other two differences in the file, nvi's `set nomodeline` and `set nosecure`, are known: [D128](#D128) (nvi writes `set nosecure`, which its own `:set` refuses; not copied), [D139](#D139), [D141](#D141). Related: [D140](#D140).
- Fixed (2026-12-29, user: follow nvi): `noprint`, a string option of its own, joins the options that are left out while they have no value; once set it is written. Test: `engine/mkexrc_d558_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D559"></a>

### D559 -- A trailing backslash in a sourced `set` line is an error in nvi, accepted in govi [FIXED]
- Kind: behavior
- Operation(s): `:so FILE` where a line ends in a backslash
- Fixture: `t.ex` containing the single line `set ai\`
- Keys: `ex -s f` with the script `so t.ex`, `q`
- nvi: `t.ex, 1: set: no ai^J option: 'set all' gives all option values`, then `t.ex, 1: Ex command failed: pending commands discarded`; exit 1 (the backslash-newline is read as part of the option name).
- govi: silent; exit 0 (the option is set).
- Reproduced: hunt3 (files F11, cross-check vb), 2026-12-10; re-checked at 31b89f8, 2026-12-10
- Notes: the same family as [D543](#D543) (backslash-newline continuation). The other half of the first report, an `a` command with text lines in a sourced file, fails in both at different points (nvi `s.ex, 1: Ex command failed: pending commands discarded`; govi `s.ex, 2: The line command is unknown` and the same pending-discarded line) and is already described in [D127](#D127). The nvi error looks like nvi treating the continuation as a literal.
- Cause: nvi finds the end of the command first, then makes every backslash of a `:set` a ^V (ex/ex.c), so one at the end quotes the <newline>, or the `|`, that ended the command. That character joins the last word: `set ai\` has no such option, `set tags=a\` sets a value with a <newline>, and the next command runs all the same.
- Fixed (2026-12-29, user: follow nvi): the same in govi, in a script, a `:so` file, EXINIT, `-c` and ex mode. Also, an error in the command after a line that ends in a backslash (`set`, `map`, `ab`) names its own line, not the one before it, and a `-c` text of several lines counts them. 96 cases compared; those that differ are doubled backslashes ([D137](#D137)) and the "Press Enter to continue" of a failed `-c` in a script ([D320](#D320)). On the `:` line govi shows a <newline> in a value as `^J`; nvi breaks the line there. Test: `engine/setnl_d559_test.go`.
- Found by: hunt3 (fresh pass, 2026-12-10)

<a id="D560"></a>

### D560 -- `:set noprompt` typed in a running ex session [KEEP]
- Kind: display
- Operation(s): `:set noprompt` in ex mode (`Q` from vi, or `ex file`)
- Fixture: any file
- Keys: `Q`, then `set noprompt<CR>`, then `p<CR>`
- nvi: keeps printing the `:` prompt before each command (its ex loop only ever sets the prompt flag; the option is read when the session starts).
- govi: drops the `:` prompt at once.
- Reproduced: parity review (options agent, goterm), 2026-12-10. With `-c 'set noprompt'` before the session starts, both drop the prompt.
- Notes: nvi's behavior looks like an implementation shortcut rather than a documented rule.
- KEEP (user, 2026-12-29): the option does what it says when it is set. nvi's ex loop sets TXT_PROMPT while the option is on and never clears it, so `set prompt` works at once and `set noprompt` only from the next `Q`. Do not ask about it again.
- Found by: parity review, 2026-12-10

<a id="D561"></a>

### D561 -- `:set combined`: the refusal message [FIXED]
- Kind: cosmetic
- Operation(s): `:set combined`
- Fixture: any file
- Keys: ex script `set combined`
- nvi: "set: the combined option may never be turned on"
- govi: "set: no combined option: 'set all' gives all option values"
- Reproduced: parity review (options agent); main session (batch), 2026-12-10
- Notes: govi has no `combined` option at all; nvi has it as an OPT_NOSET internal flag. Related: [D139](#D139).
- More than the message (2026-12-29): nvi takes `set nocombined`, `set nomodeline` and `set w300=5`, `w1200=5`, `w9600=5` without a word. govi had none of the five options, and a `:set` that fails ends the startup file it is in. `set w1200=...` is in old `.exrc` files, and nvi's `:mkexrc` always writes `set nomodeline`.
- Fixed (2026-12-29, user: accept them and ignore them, because of the startup files; they had been left out because slow dialup lines are gone, [D137](#D137), [D139](#D139)): the five options exist and do nothing. `modeline` (also `modelines`) and `combined` can be turned off, and turning them on is "the modeline option may never be turned on"; the `w` options take a number and are never listed. In nvi they do not change `window` either (checked on a terminal). `:set all` has `nomodeline`, and lists escapetime ahead of errorbells, so its columns are nvi's. As in nvi, `:set com` is no longer short for `comment` (`combined` starts the same). `:mkexrc` does not write `set nomodeline`. About 50 commands compared. Test: `engine/setignored_d561_test.go`.
- Found by: parity review, 2026-12-10

<a id="D562"></a>

### D562 -- beautify in ex command lines and ex text input [FIXED]
- Kind: behavior
- Operation(s): `:set beautify` with ex command lines and `:a`/`:i`/`:c` input
- Fixture: a line `abc`
- Keys: ex script `set bf`, `s/a/X^AY/` (a real ^A byte), `%p`; also `a` with the line `A^AB^B` and `.`
- nvi: drops ^A and ^B (keeps tab and ^L) from the substitute's text and from the appended line.
- govi: keeps them. vi-mode input matches ([D148](#D148)).
- Reproduced: parity review (option checks, batch), 2026-12-10
- Fixed (2026-12-29, user: follow nvi): the lines ex reads, from a script or at its prompt, and the text of `:a`, `:i` and `:c` lose their control characters but <tab> and <form-feed>, a ^V and the character it quotes too; also the <newline> after a backslash. A `:so` file and the answer to a `:s///c` question do not, as in nvi. Two nvi bugs are not copied: after `set nobf` nvi goes on dropping them in ex (ex/ex.c only ever sets the flag), and it drops the bytes 0x80-0x9f inside a UTF-8 character, which breaks the character. 25 batch cases and 9 in a pty. Test: `engine/beautify_d562_test.go`.
- Found by: parity review, 2026-12-10

<a id="D563"></a>

### D563 -- notimeout: a lone `<Esc>` is held for the next key [KEEP]
- Kind: behavior
- Operation(s): `:set notimeout` with `<Esc>` in input mode, and a map whose expansion ends in `<Esc>`
- Fixture: empty file
- Keys: `:set notimeout<CR>`, `ione<Esc>`, wait 1 s
- nvi: holds the `<Esc>` (it could start a mapped key sequence) until the next key; the cursor stays where it was, still in input mode.
- govi: ends the input at once (cursor (0,3)).
- Reproduced: parity review (option checks, goterm, twice), 2026-12-10
- Notes: related [D548](#D548) (escapetime).
- Re-checked (2026-12-29, 19 cases in a pty): in a terminal govi holds a typed `<Esc>` as nvi does, in text input, command mode and at the `:` and `/` prompts. GoVi.app gets the `<Esc>` as a key and does not wait. What differs is an `<Esc>` that ends a map or an `@` buffer: nvi holds that one too and does not show the text the map typed until the next key; govi runs the map to its end. The file is the same.
- KEEP (user, 2026-12-29): the `<Esc>` of a map has nothing to wait for, and in nvi the map seems to have done nothing. Do not ask about it again.
- Found by: parity review, 2026-12-10

<a id="D564"></a>

### D564 -- `scroll=0`: ex `^D` [FIXED]
- Kind: behavior
- Operation(s): ex `^D` with `:set scroll=0`
- Fixture: numbered lines
- Keys: `Q`, `set scroll=0`, `^D`
- nvi: prints nothing.
- govi: prints one line.
- Reproduced: parity review (option checks), 2026-12-10
- Fixed (2026-12-29, user: follow nvi): with `scroll=0` ex `^D` prints nothing and the current line stays, in ex mode, in `ex`, in a script and for `:^D` from vi. On the last line it still says "Illegal address". The prompt then stands one row above the foot of the screen, as in nvi. Tests: `TestExScrollZero` (engine), `ctrl-d-scroll-zero` (internal/conformance).
- Found by: parity review, 2026-12-10

<a id="D565"></a>

### D565 -- verbose: messages for failed character searches, marks and `%` [FIXED]
- Kind: cosmetic
- Operation(s): `:set verbose` with failing `` f F t T ; , ' ` % ``
- Fixture: a line `abc (def`
- Keys: `:set verbose<CR>`, then `fz`; `;` with no previous search; `'a` with mark a unset; `%` on a line with no bracket; `f(%`
- nvi: "z not found", "No previous F, f, T or t search", "Mark a: not set", "No match character on this line", "Matching character not found".
- govi: no message (the bell only).
- Reproduced: parity review (option checks, about 90 keys with and without verbose; only these differ), 2026-12-10
- Fixed (2026-12-29, user: follow nvi): with `verbose` these commands show nvi's message in place of the bell, also as the motion of an operator and when `.` repeats one; a mark whose line is gone says "Mark a: the line was deleted". Without `verbose` they ring as before. 70 cases compared. Test: `engine/verbosemotion_d565_test.go`.
- Found by: parity review, 2026-12-10

<a id="D566"></a>

### D566 -- octal: an invalid UTF-8 byte [FIXED]
- Kind: display
- Operation(s): `:set octal` with `:l` and the screen
- Fixture: a line `a`, byte 0xff, `b`
- Keys: ex script `set octal`, `l`
- nvi: `a\377b$` in the C locale; with a UTF-8 `LC_ALL` it writes the raw byte (tested 2026-12-29)
- govi: `a\xffb$`. C1 characters match (`\205`); a valid multibyte character is printed as itself in govi and as octal bytes in nvi ([D472](#D472), deliberate).
- Reproduced: main session and parity review (batch), 2026-12-10
- Notes: related [D451](#D451), [D243](#D243).
- Fixed (2026-12-29, user: follow nvi in the C locale): with `octal` set, a byte that is not valid UTF-8 shows as `\ooo` on the screen and in `:p`, `:l` and `:nu`, as C1 characters did. Without it the byte stays `\xNN`, in any locale: nvi's raw byte in a UTF-8 locale is not copied, as a terminal cannot show it. Left: a file name with such a byte in a message (`:f`): nvi follows `octal` there too (`a\377b`); govi shows `\xNN` in vi, and writes the byte itself in ex mode. Compared with nvi in the C locale on the screen (folded lines, `list`, `number`, `leftright`, cursor columns, edits) and in ex. Test: TestRawByteOctal (engine/unicodedisplay_test.go).
- Found by: main session, 2026-12-10

<a id="D567"></a>

### D567 -- autowrite before `:!` shows the write message [FIXED]
- Kind: cosmetic
- Operation(s): `:!cmd` with `autowrite` set and a modified buffer
- Fixture: any file
- Keys: `:set aw<CR>`, `x`, `:!true<CR>`
- nvi: writes the file without a message.
- govi: shows "f: 2 lines, 13 characters" for the write.
- Reproduced: parity review (option checks, goterm), 2026-12-10
- Notes: in ex mode nvi does show the message, ahead of the command's output; govi showed it after.
- Fixed (2026-12-29, user: follow nvi in both): from vi the message is left out, and in ex mode it comes before the output of the command. The file is written as before, and a readonly file is refused with the same message. 25 cases compared. Test: `engine/autowritebang_d567_test.go`.
- Found by: parity review, 2026-12-10

<a id="D568"></a>

### D568 -- `.` with a count and nothing to repeat: the count stayed, and could crash govi [FIXED]
- Kind: behavior
- Operation(s): `[count].` as the first change of a session, then another command
- Fixture: five lines `1a` to `5e`
- Keys: `2.`, `dd`, `.`; also `2.` `x`; `100.` `rb`
- nvi: `2.` says "No command to repeat" and is forgotten: `dd` and `.` delete a line each, `x` one character, `rb` replaces one.
- govi: `x` deleted two characters and `rb` failed. `dd` was recorded as `2.dd`, a dot command that ran itself: the next `.` ended govi with "fatal error: stack overflow".
- Fixed (2026-12-24): the failed `.` clears its count and buffer (engine/vi.go repeatDot), and a `.` inside a replayed command does nothing. Tests: engine/dotrepeat_test.go TestDotWithNothingToRepeatForgetsCount, TestDotDoesNotNest.
- Found by: stress test (S3), 2026-12-24

<a id="D569"></a>

### D569 -- undo of a change of all the lines adds an empty line [FIXED]
- Kind: behavior
- Operation(s): `u` after `cc`, `S`, `cj`, `cG` over the whole file
- Fixture: one line `one`
- Keys: `ccx<Esc>u`
- nvi: `one`.
- govi: `one` and an empty line, which `:w` wrote.
- Fixed (2026-12-24): only a file that was empty before the change keeps its line 1 on undo ([D324](#D324)), not one the change itself emptied (engine/viedit.go insertEmptyLineAt). `ccx<Esc>U` now restores the line in a one-line file too, as in longer ones ([D010](#D010), kept). Test: engine/undochangeall_test.go.
- Found by: stress test (S4), 2026-12-24

<a id="D570"></a>

### D570 -- a typed byte that is not valid UTF-8 hung govi [FIXED]
- Kind: behavior
- Operation(s): any key input
- Fixture: any file
- Keys: `i`, byte 0xe9, `x<Esc>`; byte 0x80 in command mode
- nvi: the byte goes into the text (or is no command).
- govi: 100% CPU for ever, no key read, and SIGHUP and SIGTERM did not end it: closing the screen waited for the looping goroutine.
- Fixed (2026-12-24, tcell v2.13.17): the byte is entered as a raw byte ([D243](#D243)) and written unchanged. A fatal signal ends govi after three seconds even if the screen cannot be closed (frontend/tcell/signals_unix.go shutdown). Tests: cmd/govi/ptyrawinput_test.go, frontend/tcell/shutdown_unix_test.go, tscreen_input_test.go in the tcell fork.
- Found by: stress test (S1), 2026-12-24

<a id="D571"></a>

### D571 -- the text of an unfinished insert was not in the recovery file [FIXED]
- Kind: behavior (lost text)
- Operation(s): any insert or replace that has not ended when govi is killed or gets SIGHUP or SIGTERM
- Fixture: `hello`, `world`
- Keys: `onew line<CR>more text`, then `kill -9` after a few seconds, or SIGHUP at once
- nvi: not compared: the recovery file of the bundled oracle is empty ([D132](#D132)).
- govi: the recovery file had only what the last finished change left; there was none if the insert was the first change. A dropped connection lost everything typed since insert mode was entered.
- Fixed (2026-12-24): each line the insert changes marks the recovery file as out of date, so the text is written two seconds after typing stops, every 30 seconds of typing without a pause, and on a fatal signal. Test: engine/recovery_test.go TestRecoveryHoldsUnfinishedInsert.
- Found by: stress test (S6), 2026-12-24

<a id="D572"></a>

### D572 -- a FIFO froze govi [FIXED]
- Kind: behavior
- Operation(s): `govi fifo`, `:e fifo`, `:so fifo`, `:r fifo`, `:w fifo`
- Fixture: a FIFO with no process at its other end, or one that does nothing
- Keys: the command, then `^C`; or SIGHUP or SIGTERM from outside
- nvi: `vi fifo` and `:e` do not wait and warn "is not a regular file". `:r`, `:so` and `:w` wait for the other end; `^C` and the signals end the wait, but not once a process that does nothing has the other end open.
- govi: every one of them waited in open(2) for ever; `^C`, SIGHUP and SIGTERM did nothing.
- Fixed (2026-12-24): files are opened with O_NONBLOCK, as in nvi, and `:r` and `:w` of a FIFO wait so that a `^C` or a fatal signal ends it at any time (engine/fifo_unix.go). `:so fifo` does not wait at all (a FIFO is an empty script in both). A fatal signal now also stops any other command that looks for `^C`, such as a long `:g`; a write into a regular file is left to finish. Test: cmd/govi/ptyfifo_test.go TestPtyFIFO.
- Found by: stress test (S7), 2026-12-24

<a id="D573"></a>

### D573 -- `:sh`: govi was deaf after its shell was killed [FIXED]
- Kind: behavior
- Operation(s): `:sh`, and a `:!` that runs an interactive shell
- Fixture: any file
- Keys: `:sh<CR>`, then `kill -9 $$<CR>` in the shell
- nvi: exits with an I/O error.
- govi: the screen came back, but no key was read: the dead shell's process group still had the terminal.
- Fixed (2026-12-24): govi takes the terminal back, with the modes it had (frontend/tcell/foreground_unix.go). Test: cmd/govi/ptyfifo_test.go TestPtyKilledShell.
- Found by: fuzz run after the stress test, 2026-12-24

<a id="D574"></a>

### D574 -- `^C` did not stop a put with a count [FIXED]
- Kind: behavior
- Operation(s): `[count]p`, `[count]P`
- Fixture: any file
- Keys: `yy400000000p`, then `^C`
- nvi: stops at once: "Interrupted; 5017503 lines added".
- govi: went on, using more and more memory (7 GB after 18 s).
- Fixed (2026-12-24): the put looks for the `^C` after each copy (engine/viedit.go put). The copies made stay, `u` removes them all, and `.` still repeats the command before the put. Test: engine/interrupt_stage2_test.go TestInterruptStopsCountedPut.
- Found by: stress test (S8), 2026-12-24

<a id="D575"></a>

### D575 -- the locale's character set [FIXED] [KEEP]
- Kind: behavior
- Operation(s): typing and showing non-ASCII text with `LC_ALL` (or `LC_CTYPE`, `LANG`) `C`, `POSIX`, or naming a character set other than UTF-8
- Fixture: any file; a UTF-8 terminal
- Keys: `LC_ALL=C govi f`, `iü<Esc>:w<CR>`
- nvi: writes the bytes typed, and shows each as `\xNN` in the C locale.
- govi: wrote U+FFFD twice for each byte and showed non-ASCII text as `?`. With `LC_ALL=en_US.ISO8859-1` it did not start ("character set not supported").
- Fixed (2026-12-24): govi reads and writes the terminal as UTF-8 in every locale (frontend/tcell/charset.go), so the bytes typed go into the file, as in nvi; one that is not UTF-8 is a raw byte ([D243](#D243)). Test: cmd/govi/ptylocale_test.go.
- KEEP: valid UTF-8 text is shown as text whatever the locale, where nvi shows `\xNN` in the C locale and converts from the locale's character set in others: govi edits UTF-8 only.
- Found by: stress test (S5), 2026-12-24

<a id="D576"></a>

### D576 -- `>(` from column 0 shifted the cursor's line too [FIXED]
- Kind: behavior
- Operation(s): `>` `<` `!` with `(`, from column 0, when the motion ends at the start of the file or on an empty line
- Fixture: `["One.","two three.","","four","five"]`
- Keys: `2G>2(`
- nvi: shifts line 1 (vi/v_sentence.c v_sentenceb: the range ends on the line before the cursor's).
- govi: shifted lines 1 and 2.
- Fixed (2026-12-24): engine/viedit.go operate. Test: engine/s9_test.go TestShiftSentenceBack.
- Not changed: when the motion ends inside a line, nvi's column underflow makes the range take in the cursor's line (`j>(`); govi leaves it out, for `d` `c` `y` too ([D058](#D058), [KEEP]).
- Found by: stress test (S9), 2026-12-24

<a id="D577"></a>

### D577 -- `:s` with `%` as the whole replacement [FIXED]
- Kind: behavior
- Operation(s): `:s/pat/%/`
- Fixture: `["a a","b b"]`
- Keys: `:s/a/x/<CR>`, `j`, `:s/b/%/<CR>`
- nvi: `%` alone is the last replacement (ex/ex_subst.c ex_s; documented): line 2 becomes `x b`.
- govi: put in a percent sign.
- Fixed (2026-12-24): engine/exsearch.go exSubstitute. `\%` is a percent sign. Test: engine/s9_test.go TestSubstPercentReplacement.
- Found by: stress test (S9), 2026-12-24

<a id="D578"></a>

### D578 -- shell commands after the working directory was removed [FIXED] [KEEP]
- Kind: behavior
- Operation(s): `:!`, `:sh`, `!`, `:r !`, `:w !`
- Fixture: any file, in a directory that another program then removes
- Keys: `:!echo hi<CR>`
- nvi: runs the command in the removed directory, where it finds no files.
- govi: "chdir ...: no such file or directory", and the command did not run.
- Fixed (2026-12-24): when it is the directory govi was started in, the command runs, as in nvi (engine/cwd.go commandDir). Test: engine/s9_test.go TestCommandInRemovedDirectory.
- KEEP: when it is the directory of a `:cd`, the command still fails. govi keeps `:cd`'s directory for itself (GoVi.app has one for each window) and never moves the process there, so the command could only be run somewhere else, which might do harm.
- Found by: stress test (S9), 2026-12-24

<a id="D579"></a>

### D579 -- undo after emptying a file left an extra empty line [KEEP]
- Kind: behavior
- Operation(s): `u` after text input into a file that a command emptied
- Fixture: `["one","two"]`
- Keys: `:%d<CR>`, `ihi<Esc>`, `u`, `.`
- nvi: `one`, `two` and an empty line that was never in the file; `:w` writes it. Undoing the insert leaves line 1 (common/log.c log_line; [D324](#D324)), and undoing the delete puts the old lines before it.
- govi: did the same; now gives `one`, `two`. Undoing the insert leaves the file with no lines, as it was before it.
- KEEP (user, 2026-12-24). A file that was empty when it was opened still keeps line 1 ([D324](#D324)). Test: engine/s9_test.go TestUndoIntoEmptiedFile (engine/undo/undo.go SetFirst).
- Found by: undo fuzz, 2026-12-24

<a id="D580"></a>

### D580 -- a failed `"ax` left its buffer for the next command [FIXED]
- Kind: behavior
- Operation(s): `x` `X` `D` with a buffer name, on an empty line
- Fixture: `["","ab cd"]`
- Keys: `"axix<Esc>` ; `"axjx`
- nvi: `x` fails and its buffer goes with it: `["x","ab cd"]` ; `["","b cd"]`.
- govi: kept `"a` for the next command, and `i` and `j`, which take no buffer, were refused: `["","ab cd"]` both times.
- Fixed (2026-12-24): synthOperator takes the buffer before the motion is worked out. Test: engine/diffrun_test.go TestFailedCommandDropsBuffer.
- Found by: diff fuzz, 2026-12-24

<a id="D581"></a>

### D581 -- `~` on an empty line did not become the `.` command [FIXED]
- Kind: behavior
- Operation(s): `~` on an empty line, then `.`
- Fixture: `["","foo bar"]`
- Keys: `~j.`
- nvi: `Foo bar`: v_ulcase succeeds on an empty line, so `.` repeats it.
- govi: nothing to repeat (or the change before it).
- Fixed (2026-12-24): engine/viedit.go toggleCase. Test: engine/diffrun_test.go TestTildeOnEmptyLineSetsDot.
- Found by: diff fuzz, 2026-12-24

<a id="D582"></a>

### D582 -- searches that match at the end of a line [FIXED]
- Kind: behavior
- Operation(s): `/` `?` `n` `N`, alone and after an operator, with `$` or a pattern that can match nothing (`x*`)
- Fixture: `["abc def"]`
- Keys: `d/$<CR>` ; `d?x*<CR>` ; `$d/b*<CR>`
- nvi: all three leave `f`. A typed search takes a match at the end of the line as one on its last character, also for an operator; `.` and `dn` take the end itself (common/search.c SEARCH_EOL). `?x*` finds the last character before the end, and a search from the last character starts on the next line.
- govi: `d/$` and `d?x*` deleted the whole line, and `$d/b*` failed.
- Fixed (2026-12-24): engine/search.go searchLineSearch, searchFrom. Tests: engine/diffrun_test.go TestSearchMotionToLineEnd, TestSearchMatchingNothingAtLineEnd.
- Found by: diff fuzz, 2026-12-24

<a id="D583"></a>

### D583 -- `:p` moved the cursor to column 0 [FIXED]
- Kind: behavior
- Operation(s): `:p` `:nu` `:#` `:l`
- Fixture: `["foo bar baz","  two three","xyz"]`
- Keys: `w:p<CR>` ; `G:/two/p<CR>`
- nvi: the cursor takes the last address's column: it stays on `bar` ; it goes to `two`. A line number gives column 0 (ex/ex_print.c ex_pr).
- govi: always column 0.
- Fixed (2026-12-24): engine/exmode.go printRange. Test: engine/diffrun_test.go TestPrintKeepsColumn.
- Found by: diff fuzz, 2026-12-24

<a id="D584"></a>

### D584 -- `:0,1d2`: a count replaces a first address of 0 [FIXED]
- Kind: behavior
- Operation(s): `:d` `:ya` `:p` `:#` `:l` `:j` `:>` `:<` with two addresses and a count
- Fixture: `["a","b","c","d"]`
- Keys: `:0,1d2<CR>`
- nvi: `["c","d"]`: the count starts at the second address, before the addresses are checked (ex/ex.c, syntax "ca").
- govi: "The delete command doesn't permit an address of 0".
- Fixed (2026-12-24): engine/ex.go checkAddrs. Test: engine/diffrun_test.go TestCountReplacesZeroAddress.
- Found by: diff fuzz, 2026-12-24

<a id="D585"></a>

### D585 -- `:g` did not always set the previous context mark [FIXED]
- Kind: behavior
- Operation(s): `:g` `:v`, then `''`
- Fixture: `["a",".b","c."]`
- Keys: `3G:g/a/p<CR>''`
- nvi: back to line 3: "The global commands always set the previous context mark" (ex/ex_global.c).
- govi: only an address like `1,3` or `/x/` set it, so `''` went to an older place.
- Fixed (2026-12-24): engine/exsearch.go global. Test: engine/diffrun_test.go TestGlobalSetsContextMark.
- Found by: diff fuzz, 2026-12-24

<a id="D586"></a>

### D586 -- `H` typed right behind an `<Esc>` used the old screen [FIXED]
- Kind: behavior
- Operation(s): `H` `L` `M` `^F` `^D` read together with the `<Esc>` that ends an insert which scrolls the screen
- Fixture: 40 lines, 24-row terminal
- Keys: `20G10oxx<Esc>H` in one write
- nvi: line 8, the top of the screen after the insert.
- govi: line 1. The `<Esc>` is held in case it begins a terminal key ([D373](#D373)) and then ran together with the `H`, with no screen placement between them.
- Fixed (2026-12-24): engine/maps.go placeBetweenCommands also runs between held keys. Test: engine/diffrun_test.go TestHeldEscapePlacesScreen.
- Found by: diff fuzz, 2026-12-24

<a id="D587"></a>

### D587 -- the cursor's column after `:g/x/d` [FIXED]
- Kind: behavior
- Operation(s): `:g` with a body that leaves the column alone (`d`, `>`)
- Fixture: `["one two three","foo bar baz qux","five six","foo x y z abc"]`
- Keys: `$:g/five/d<CR>`
- nvi: column 12: the cursor's column is not cut to the matched line's length on the way.
- govi: column 7, the last one of `five six`.
- Fixed (2026-12-24): engine/exsearch.go globalRun. Test: engine/diffrun_test.go TestGlobalKeepsColumn.
- Found by: diff fuzz, 2026-12-24

<a id="D588"></a>

### D588 -- `^T` and `^D` after control and wide characters [FIXED]
- Kind: behavior
- Operation(s): `^T` `^D` in text input
- Fixture: `[""]`, `sw=4`
- Keys: `i日本^Tx<Esc>`
- nvi: `日本<tab>x`: a control or wide character counts as the two columns it is drawn in (vi/v_txt.c txt_dent, KEY_COL).
- govi: counted one column, so the text went to column 4.
- Fixed (2026-12-24): engine/viinsert.go dentColumn. Test: engine/diffrun_test.go TestInsertIndentWidth.
- Found by: diff fuzz, 2026-12-24

<a id="D589"></a>

### D589 -- a `#` that fails after skipping blanks moves nvi's cursor [KEEP]
- Kind: behavior
- Operation(s): `##` `#+` `#-` on a blank before something that is no number
- Fixture: `["a b"]`
- Keys: `l##x`
- nvi: "Cursor not in a number", and the cursor is now on the `b`, so `x` deletes that. When the command succeeds the cursor stays on the blank.
- govi: the cursor does not move in either case.
- KEEP (user, 2026-12-24): a failed command should not move the cursor; v_increment.c sets sp->cno for its refresh and does not set it back.
- Found by: diff fuzz, 2026-12-24

<a id="D590"></a>

### D590 -- `^T` in `R` loses text at the end of the line in nvi [KEEP]
- Kind: behavior
- Operation(s): `R` with `^T`
- Fixture: `["abcdefghijklmnop qrst"]`
- Keys: `Rxy^T<Esc>`
- nvi: `xy<tab>defghijklmnop`: ` qrst`, which was never typed over, is lost.
- govi: `xy<tab>defghijklmnop qrst`.
- KEEP (user, 2026-12-24): nvi bug, it loses text. Related: [D285](#D285).
- Found by: diff fuzz, 2026-12-24

<a id="D591"></a>

### D591 -- an address past the end of the file before `;` [KEEP]
- Kind: behavior
- Operation(s): `:9;1p` in a shorter file
- Fixture: `["ab cd","ef gh","ij kl"]`
- Keys: `:9;1p<CR>`
- nvi: the `;` makes line 9 the current line; the command fails, the cursor goes to line 1, column 0, and the next key only dismisses the messages.
- govi: "Illegal address: only 3 lines in the file"; the cursor goes to the last line, and the next key is a command.
- KEEP (user, 2026-12-24): line 1 is only where nvi's vi/v_ex.c goes when the current line does not exist. With an address that exists (`:3;9p`) both leave the cursor there.
- Found by: diff fuzz, 2026-12-24

<a id="D592"></a>

### D592 -- `:undo` does not set the previous context mark [FIXED]
- Kind: behavior
- Operation(s): `:undo`, then `''`
- Fixture: 10 lines `one` .. `ten`
- Keys: `ex -s` with the script `$d`, `u`, `''=`, `q!` ; `3`, `5d`, `u`, `''=`, `q!`
- nvi: 9 ; 6. `:undo` first sets the mark to the current line ("Historic undo always set the previous context mark", ex/ex_undo.c), and the undo then moves it with the lines.
- govi: 10 ; 3. The mark is left as it was.
- Reproduced: ex batch, 2026-12-27.
- Fixed (2026-12-27, user): `:undo` sets the mark to the cursor before it undoes, also when there is nothing to undo. The vi `u` command does not, as in nvi. Checked in ex and in vi (`:u`, `''`). Test: engine/movemarks_test.go TestExUndoSetsPrevContext.
- Found by: D524 fix, 2026-12-27

<a id="D593"></a>

### D593 -- `''` as an ex address after its line was deleted: govi uses the current line [FIXED]
- Kind: behavior
- Operation(s): `''` in an ex address
- Fixture: 10 lines
- Keys: `ex -s` with the script `5`, `5d`, `''=`, `q!` ; also `4;4m9;u;''=`
- nvi: "Mark ': the line was deleted"; the command does not run.
- govi: uses the current line (prints 5), so `''d` deletes a line that was not named.
- Reproduced: ex batch, 2026-12-27; 41 of 1,500 random scripts
- Notes: engine/ex.go falls back to the current line for a `''` mark that is not set; it does so for a deleted one too. The other marks report the error ([D075](#D075)).
- Fixed (2026-12-27, user): a deleted `''` is the same error as for the other marks, and the command does not run. Checked with 1,500 random scripts against nvi, of which 217 use a deleted `''`; 4 differ. Those undo a `:m` of several lines (`6;5,7m9;u;''d`): nvi moves the lines one by one, so its undo puts back an older `''`; govi moves them together and gives the error (left as it is). Test: engine/movemarks_test.go TestExPrevContextDeleted.
- Found by: D592 fix, 2026-12-27

<a id="D594"></a>

### D594 -- a paste in insert mode is literal text; nvi reads it as typed keys [KEEP]
- Kind: behavior
- Operation(s): the terminal's paste, and Paste in GoVi.app, in insert and replace mode and on the `:` line
- Fixture: `["one"]`, `:set ai`
- Keys: `o`, then paste four lines: `    if a {`, `        b`, `    }`, `end`
- nvi: autoindent acts on each pasted `<CR>`, so every line is indented further than the one before; wrapmargin, wraplen, showmatch, abbreviations and `:map!` act on the paste too, a pasted `<Esc>` ends the insert and the rest runs as commands, and `^U` and `^W` erase text. nvi does not ask the terminal for bracketed paste, so it cannot tell a paste from typing.
- govi: the text goes in as it was copied. None of the above acts on it, and a control character in it is inserted, except that `<CR>`, `<NL>` or the pair ends the line. `.`, a count and `^@` repeat it as literally. beautify still drops control characters. Elsewhere a paste is typed keys, as in nvi, so pasted vi and ex commands run; on the `:` line a pasted `<Tab>` is a tab, and does not start filec completion or cedit.
- KEEP (user, 2026-12-27): no option and no mode, as vim's `paste` would be.
- Notes: what a paste does is settled by the mode it starts in: a paste of `ofoo<Esc>` in command mode is commands to its end, and autoindent acts on the text input in it. The text of an ex `:a`, `:i` or `:c` is not insert mode, and autoindent acts there as before. If the terminal never sends the end of a paste, an `<Esc>` or `^C` typed at least a second after the last input ends it. Tests: engine/paste_test.go, frontend/tcell/paste_test.go; also checked in the terminal program through tmux.
- Found by: review of feature suggestions, 2026-12-27

<a id="D595"></a>

### D595 -- filec completes file names in some commands only, and in a search and `:a` text [FIXED] [KEEP (only where a name goes)]
- Kind: behavior
- Operation(s): `filec` on the `:` and `!` lines
- Fixture: a file `hello.txt`; `filec` a `<Tab>`
- Keys: `:E he<Tab>`, `:n he<Tab>`, `:!cat he<Tab>`, `!!sort he<Tab>`, `/e he<Tab>`, `:a<CR>e he<Tab>`
- nvi: completes any word of a `:` line and of the `!` filter prompt (vi/v_txt.c, TXT_FILEC), whatever the command; a search and the text of `:a` have no completion.
- govi: completes only after `:edit :write :read :file :source :recover :cd :chdir`, and puts a tab in elsewhere, at the `!` prompt too. A search or a line of `:a` text that looks like one of those commands is completed as well (`/e he<Tab>` becomes `/e hello.txt`).
- Fixed (2026-12-27, user): completes in every command that takes a file name: also `:ex :next :vsplit :visual :wn :wq :xit :mkexrc`, `:cscope add`, the new-screen forms (`:E :N :Vi`), `:!` and the `!` prompt. The word may follow the `!` of `:!cmd`, `:r !cmd` and `:w !cmd`, or the `>>` of `:w >>file`, which nvi takes as part of the name and does not find. `:fg` and `:Fg` complete the names of the background screens, where nvi completes file names. Searches and `:a` text are left alone. Tests: engine/filecomplete_test.go TestColonFileCompleteCommands, TestColonFileCompleteExText, TestColonScreenComplete.
- KEEP: elsewhere the filec character is an ordinary one, because it is a `<Tab>` by default ([D141](#D141)) and `:s/a/<Tab>/` must work.
- Found by: review of feature suggestions, 2026-12-27

<a id="D596"></a>

### D596 -- windowname did nothing; the old title comes back [FIXED] [KEEP (the title restored, more terminals)]
- Kind: option
- Operation(s): `:set windowname`
- Fixture: two files, `a.txt` and `b.txt`, in an xterm-like terminal whose title is OLDTITLE
- Keys: `:set windowname<CR>`, `:n<CR>`, `:E a.txt<CR>`, `^W`, `:f new<CR>`, `Q`, `:sh<CR>`, `:set nowindowname<CR>`, `:q!<CR>`
- nvi: the window's title is the name of the file in the current screen, through every change of file or screen (cl/cl_funcs.c cl_rename). `Q` leaves it. `:sh`, `:set nowindowname` and the exit put the old title back, but nvi can learn it only from xwininfo(1), under X; elsewhere the title ends up empty. Only a TERM that starts with `xterm` is handled.
- govi: the option was stored and did nothing.
- Fixed (2026-12-27, user): the title follows the file name as in nvi. As there, the option goes for the whole terminal: setting it in one screen sets it in all of them.
- KEEP: the terminal itself saves and restores the title, so OLDTITLE comes back after each of those, and during `Q` and a `:!` command too. Every terminal tcell knows as xterm-like gets a title (tmux and kitty, for example). Control characters in a name are shown as on the status line, where nvi sends them raw. `:set windowname?` answers the same in every screen; nvi keeps the value per screen. GoVi.app ignores the option: its title bar always shows the file name.
- Notes: a terminal with no title stack keeps the file name after exit, as the nvi manual says xterm does. Tests: engine/windowname_test.go, frontend/tcell/title_test.go; both editors also compared in tmux.
- Found by: review of feature suggestions, 2026-12-27

<a id="D597"></a>

### D597 -- the first edit says when the file changed on disk; nvi waits for `:w` [KEEP]
- Kind: message
- Operation(s): the first edit of an unmodified buffer, `^G`, `:f`
- Fixture: `f.txt`, changed by another program after it was read
- Keys: `x`, or `i`; `^G`
- nvi: says nothing until `:w`, which it refuses with "f.txt: file modified more recently than this copy; use ! to override" ([D432](#D432)).
- govi: when text input begins, or a command changes a buffer with no unwritten changes, the file is looked at once, and "File changed on disk since it was read" is shown if `:w` would refuse. A message of the command itself follows it ("...; 7 lines deleted"). `^G` and `:f` add "changed on disk" after "modified" or "unmodified". The buffer is never read again without `:e`.
- KEEP (user, 2026-12-27): it is said before there is much to lose. There is no option: nothing shows unless another program changed the file.
- Notes: each change of the file is told once, a refused `:w` included. A change made while the buffer already has unwritten changes shows only in `^G`, `:f` and `:w`. It is not shown in ex mode (`Q`, `-e`), for a file that was removed (`:w` makes it again), or after `:f name`. Text input is never stopped for it: on a screen too narrow for the message it waits for the `<Esc>`. Tests: engine/diskchange_test.go; also checked in the terminal program through tmux.
- Found by: review of feature suggestions, 2026-12-27

<a id="D598"></a>

### D598 -- `:vresize` changes the width of a `:vsplit` screen; nvi has no way to [KEEP]
- Kind: govi-only command
- Operation(s): `:vr[esize] [+-]columns`
- Fixture: two screens side by side (`:vsplit`)
- Keys: `:vresize 60<CR>`, `:vresize +5<CR>`, `:vr -5<CR>`
- nvi: "The vresize command is unknown." `:resize` changes the height only.
- govi: sets, grows or shrinks the width of the current screen, by the rules `:resize` has for the height: a screen that grows takes the columns from the screen on its right, or from the left when the right has no room; one that shrinks gives them to the left, or to the right when it is the leftmost. A screen keeps at least 20 columns, nvi's least width for a split. When it cannot be done the bell rings, and with `verbose` a message says why. Beside a column of several screens the whole divider moves, as when it is dragged in GoVi.app.
- KEEP (user, 2026-12-27): it completes nvi's own `:vsplit` and `:resize`, and `^W` stays a single key. `:v`, `:vi`, `:viu` and `:vs` mean what they did; `:vr` was unknown.
- Notes: like `:resize`, it is refused in ex mode. The width counts the `number` column. Tests: engine/vresize_test.go; also checked in the terminal program through tmux.
- Found by: review of feature suggestions, 2026-12-27

<a id="D599"></a>

### D599 -- `[noeol]` marks a file without a final newline, and `nofixeol` keeps it so [KEEP]
- Kind: message; govi-only option
- Operation(s): opening a file, `^G`, `:f`, `:w`; `:set nofixeol`
- Fixture: `f.txt` holding `a\nb`, with no newline after `b`
- Keys: `^G`; `:w<CR>`; `:set nofixeol<CR>:w<CR>`
- nvi: says nothing, and `:w` writes `a\nb\n`.
- govi: `:w` writes `a\nb\n` too, by default. The status lines say so before it does: "f.txt: 2 lines, 3 characters [noeol]", "f.txt: unmodified [noeol]: line 1 of 2 [50%]". With `nofixeol` a last line that was read without a newline is written without one, and the message of the write ends in "[noeol]".
- KEEP (user, 2026-12-28): the mark is only an indicator, as in Vim. The option is on by default, so files are written as nvi writes them.
- KEEP (user, 2026-12-28): the missing newline is that of one line, not of the file. A line added after it means a newline for that line, and the new line brings its own, as every line vi adds does: `Goc<Esc>:w` writes `a\nb\nc\n`. (Vim's `nofixeol` writes `a\nb\nc`.) Deleting or moving the last line leaves one that has a newline. Changing its text keeps it as it is (`x`, `A`, `cc`, `:s`), and so do a join and a characterwise delete that ends in it. `u` and redo put back what the change did. A file that ends with a newline loses it only to a join on the last line (D600).
- Notes: the option is looked at when the file is written, so it can be set after the file is opened, but a `:w` before that has added the newline. `:w other` and a range that ends with the last line leave it out too; a range that ends earlier, `:w >> other` and `:w !cmd` do not. An empty last line keeps its newline, as the line would be lost. Recovery files (a "Noeol: 1" header line) and `:gui` carry the mark. Tests: engine/fixeol_test.go; also checked in the terminal program through tmux.
- Found by: review of feature suggestions, 2026-12-28

<a id="D600"></a>

### D600 -- with `nofixeol`, `J` and `:join` on the last line remove the final newline [KEEP]
- Kind: govi-only extension
- Operation(s): `J`, `:j[oin][!]`
- Fixture: `f.txt` holding `a\nb\n`
- Keys: `:set nofixeol<CR>GJ:w<CR>`
- nvi: has no `fixeol`; `J` on the last line says "No following lines to join" and changes nothing.
- govi: "Final newline removed", and `:w` writes `a\nb`. With `fixeol` on, the default, it does what nvi does.
- KEEP (user, 2026-12-28): a join takes away the newline at the end of a line, so on the last line it takes away the last one. With `fixeol` on, the next `:w` would only put it back.
- KEEP (user, 2026-12-28): only `J` or `:join` given on the last line does this, or `:$join` from anywhere. A `:join` that gets to the last line in another way fails as in nvi: in a `:g` or `:v` (`:g/^/j` joins lines in pairs, and an odd last line is left over), in an addressed `:@`, with a range (`:%j` in a file of one line), or by another address (`:2j`).
- Notes: `5J` and `:1j 5` that reach past the end join what is there. nvi's error stays where the newline is missing already, so a second `J` does nothing, and where the last line is empty. It is a change like any other: the file is modified, and `u` undoes it. A macro that repeats `J` until it fails takes the final newline too. Tests: engine/fixeol_test.go (TestJoinFinalNewline).
- Found by: user suggestion, 2026-12-28

<a id="D601"></a>

### D601 -- `cedit` works at the `/` and `?` prompts, on a history of searches [KEEP]
- Kind: govi-only extension
- Operation(s): `:set cedit`, `/`, `?`
- Fixture: any file
- Keys: `:set cedit=^V^E<CR>/one<CR>/two<CR>/^E`
- nvi: the option acts at the `:` prompt only; `^E` goes into the pattern.
- govi: opens "[Search edit window]", which holds `/one` and `/two`. As in the command window `<CR>` runs the line under the cursor, in the window it came from, and `:q` closes it.
- KEEP (user, 2026-12-28): the same mechanism for searches, with no effect while `cedit` is unset.
- Notes: the searches have a history of their own, kept while `cedit` is set; a repeat of the last one, an empty one (which repeats the last pattern) and a search of the history itself are not added. The first character of the line, `/` or `?`, gives the direction; without one it is that of the prompt. Text typed before the key moves into the history, as at `:`. An operator waits for the choice (`d/^E`), and `.` repeats it. The key does nothing special if it is `<Esc>` or `<CR>`, which run the search; and as at `:`, one that is also `filec` (`<Tab>`) opens the window only on an empty line. `^V` quotes it. The windows can be opened from each other. `:gui` takes both histories along. Tests: engine/cedit_test.go (TestCeditSearch*).
- Found by: review of feature suggestions, 2026-12-28

<a id="D602"></a>

### D602 -- `flash` was ignored: a bell always beeped [FIXED] [KEEP]
- Kind: option
- Operation(s): every bell; `:set flash`, `:set noflash`
- Fixture: any file
- Keys: `h` in column 0
- nvi: `flash` is on by default, and a bell is curses' flash(): the terminal's flash_screen sequence, or the bell if it has none. With `noflash`, and in ex mode, the bell.
- govi: had the option, on, and always rang the bell.
- Fixed (2026-12-28, user: honor it, on by default as in nvi): the terminal flashes with its terminfo sequence (frontend/tcell/flash.go), and GoVi.app shows the view in inverse video for 100 ms.
- KEEP: (1) Inside tmux ($TMUX, or a TERM of tmux*) govi rings the bell. tmux 3.8 drops both `ESC g`, which its own terminfo entries give, and `ESC [ ? 5 h`, so nvi's bell is lost there. (2) The next flash comes 350 ms after the last at the earliest, and a bell in between is taken as part of it: nvi sends a flash of 100 ms for each and reads no keys meanwhile, so a key held down at the end of the file goes on flashing after it is let go. govi's typing never waits.
- Notes: a terminal whose type claims a flash it does not have shows nothing, as with nvi; `:set noflash` helps. The flash is ended before ^Z, `:!`, Q, exit and a fatal signal. Tests: frontend/tcell/flash_test.go, engine/flash_test.go, gui/bridge TestTakeBell.
- Found by: review of feature suggestions, 2026-12-28

<a id="D603"></a>

### D603 -- `-r` and `:recover` took a recovery file another user had put in `recdir` [FIXED] [KEEP]
- Kind: behavioral (security)
- Operation(s): `govi -r`, `govi -r name`, `:recover`, and the look for a recovery file when a file is opened
- Fixture: `recdir` holds the user's recovery file for `f`, and another one for `f` made by somebody else, with a `Time:` in the future. The default `recdir`, /var/tmp/vi.recover, can be written by every user.
- Keys: `:recover! f`
- nvi: takes the newest file it can open for writing, by the file's own date; it does not look at the owner either, so a file made writable by everyone and dated ahead wins.
- govi: took any file it could read, by the `Time:` line inside, so the other user's text was recovered. The user's own recovery file was left alone.
- Fixed (2026-12-28, user: yes): a recovery file found in `recdir` is used, counted and listed only if it belongs to the user (the owner of the directory entry, so a symbolic link must be the user's own). `Time:` still says which is newest, as only the user's files are compared.
- KEEP: the owner test is govi's own. A recovery file named by its path ([D353](#D353)) is recovered whoever owns it, which is also how root recovers another user's file. Tests: engine/recovery_owner_test.go.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-21), the part [D408](#D408) left

<a id="D604"></a>

### D604 -- a count or a buffer before a key that is no vi command stayed for the next command [FIXED]
- Kind: behavioral
- Operation(s): `g K V q v = *` after a count; the same keys and `^K ^O ^X ^_` after a buffer
- Fixture: nine lines, `1` to `9`
- Keys: `3gjx`; `"agddj"ap`
- nvi: says "g isn't a vi command" and the count and the buffer are gone: `j` moves one line, and `dd` does not fill buffer `a`. In a map (`:map ; 3gj`) the command fails, so the rest of the map is discarded.
- govi: gave the same message, but `j` moved three lines, `dd` filled buffer `a`, and the map went on.
- Fixed (2026-12-28, user: yes): the count and the buffer are dropped with the command. Tests: engine/vicount_test.go TestUnknownKeyDropsPrefix.
- Reproduced: 12 key sequences against the oracle; the 10 that differed now match.
- Found by: testing the `g` commands of the `gopls` option, 2026-12-28

<a id="D605"></a>

### D605 -- a key typed right after `Q` could be lost [FIXED]
- Kind: behavioral
- Operation(s): `Q` with typing that goes on without a pause
- Fixture: f.txt (`one`, `two`, `three`)
- Keys: `Q`, `1s/one/abc/<CR>`, `vi<CR>`, one key at a time, up to 25 ms apart
- nvi: every key reaches ex.
- govi: a key on its way through the terminal front end while the screen was being left was dropped, or came out later in vi: `abcdefg` for `abcdefgh`, or the whole command lost.
- Fixed (2026-12-29, user: yes): at `Q` the front end stops reading the terminal and sends a mark after what it has read; every key up to the mark goes to ex, and ex reads the rest from the terminal (frontend/tcell/rawtty.go, cut). SIGQUIT ([D515](#D515)) uses the same way in place of its timed wait. Tests: frontend/tcell/rawcut_test.go; cmd/govi/pty_test.go TestPtyKeysAcrossQ.
- Reproduced: 30 of 60 runs on macOS and 58 of 280 on Linux lost or misplaced a key; none of 240 and 1400 after the fix.
- Found by: Gemini code review (GOVI_REVIEW_GEMINI.md, G-17)

<a id="D606"></a>

### D606 -- `^V` did not quote a blank in a file name or other ex word [FIXED]
- Kind: behavioral
- Operation(s): `:e :r :w :n :f :cd :so :vsplit` and the other commands that take a file; `:tag :tagpop :unabbr :mark :k :exusage`
- Fixture: a file `a b.txt`
- Keys: `:e a^V^V b.txt<CR>` (typed: the first ^V puts the second on the line)
- nvi: edits `a b.txt`. ex/ex_argv.c argv_exp3 skips a character after the literal-next character when it looks for the end of a word, and drops the quote. `:e a\ b.txt` and `:e "a b.txt"` are usage errors: the shell takes the quotes off, and its output is split again.
- govi: split at the quoted blank too, so there was no way to name such a file on the colon line.
- Fixed (2026-12-29): ex words are split with argv_exp3's quoting (engine/argvexp.go exWords); ^Q quotes too, except in a startup file or `:source`. Tests: engine/blankargv_test.go TestWordsLiteralNext.
- Reproduced: 20 commands in ex batch mode on both editors, all the same after the fix.
- Found by: the user, opening a file with a space in its name on the iPad, 2026-12-29

<a id="D607"></a>

### D607 -- a backslash quotes a blank in a file name [KEEP]
- Kind: govi-only extension
- Operation(s): every ex command that takes a file name; file-name completion
- Fixture: files `a b.txt`, `a` and `b`
- Keys: `:e a\ b.txt<CR>`; `:n a\ b<CR>`; `:e a<Tab>` with only `a b.txt` there
- nvi: hands `a\ b.txt` to the shell, which drops the backslash, and splits what the shell prints: a usage error for `:e`, two files for `:n`. Only `^V` quotes a blank ([D606](#D606)). Completion puts `a b.txt` on the line, which then fails.
- govi: the backslash quotes the blank, so both name one file. Completion writes `a\ b.txt`, and completes a name that already has a quoted blank in it.
- KEEP (user, 2026-12-29): `^V^V` before a blank is hard to guess, and what nvi does with `a\ b` is of no use.
- Notes: with no other shell character in the argument no shell runs, so it works with `secure` set. With one (`~/My\ Files/*.c`), the shell prints each name on a line of its own (`printf '%s\n'` for nvi's `echo`), so names it expands to keep their blanks too. `a\\ b` and quotation marks go to the shell as before. `:fg` takes a name as it is and needs no backslash. Tests: engine/argvspace_test.go; gui/ishrun TestPrintfWords.
- Found by: the user, 2026-12-29

<a id="D608"></a>

### D608 -- a map of an arrow or another special key did nothing [FIXED]
- Kind: behavioral
- Operation(s): `:map` and `:map!` whose left side is what a cursor, editing or function key sends, with or without modifiers
- Fixture: a file of 6 lines
- Keys: `:map ^V<Up> 0jj<CR>`, `2G`, `<Up>`; the same with `<PgUp>`, Shift-`<Up>`, Shift-Tab, `<F5>`; `:map! ^V<Up> Z<CR>`, `i<Up>`
- nvi: runs the map (cursor on line 4). A key is the string the terminal sends, and a map of that string replaces the terminal's own.
- govi: the map was listed, but the key moved up as before; only `#N` maps of function keys ran.
- Fixed (2026-12-29, user: fix): a key that is no character is looked up in the maps by the string a terminal sends for it, also after other keys (`:map ^W^V<Up> ...`). The host gives the engine the key and not the string, so the map may have any usual form of it: a map of `^[[A` runs for an Up that arrives as `^[OA`, where nvi ignores it, and maps in a startup file work in GoVi.app. Shift-Tab without a map put a NUL into the text; it does nothing now. Tests: engine/keystrings_test.go TestMapOfKey.
- Notes: where a key is read unmapped govi still sees one key and nvi its characters: `f<Up>` does nothing in govi, and opens a line with an `A` in nvi. A map of `k` is for `<Up>` too: [D609](#D609).
- Reproduced: 20 maps of keys in a pty on both editors, 2026-12-29
- Found by: follow-up of [D517](#D517), 2026-12-29

<a id="D609"></a>

### D609 -- a map of `k` was not run by `<Up>` [FIXED]
- Kind: behavioral
- Operation(s): the cursor and editing keys in command mode, with a map of the command they stand for
- Fixture: a file of 6 lines
- Keys: `:map k 0jj<CR>`, `2G`, `<Up>`
- nvi: runs the map (cursor on line 4). `<Up>` is itself a map to `k`, whose right side is mapped again with `remap`. The same for `h j l`, `^` (Home), `$` (End), `x` (Delete), `i` (Insert), `^B` and `^F` (Page Up and Down). With `noremap` the key keeps its meaning, and a map of the key itself comes first.
- govi: moved up.
- Fixed (2026-12-29, user: follow nvi): in command mode such a key is read as its command when a map begins with that, a longer one (`:map kk`) included. Test: engine/keystrings_test.go TestKeyFollowsMapOfItsCommand.
- Notes: only in command mode. In text input nvi's arrows are maps to `<Esc>`, the motion and `a`, so a map of `k` or `a` changes them, too; govi's arrows there move within the input ([D223](#D223), decided) and take no notice of such maps.
- Reproduced: 24 cases in a pty on both editors, 2026-12-29
- Found by: follow-up of [D517](#D517), 2026-12-29

<a id="D610"></a>

### D610 -- A name below a regular file (`f/x`): a new file in nvi, an error in govi [KEEP (the warning)] [FIXED]
- Kind: behavior
- Operation(s): a file argument, `:e`
- Fixture: `f`, a regular file
- Keys: `ex -s f/x` with the script `f`, `i`, `hi`, `.`, `w`, `q!`; or `:e f/x` in a session on `f`
- nvi: opens it as a new file ("f/x: new file: empty file"); the `w` then fails: "Error: script, 3: f/x: Not a directory".
- govi: "Error: f/x: Not a directory" at once; as an argument govi does not start, and `:e` stays in the file.
- Notes: such a file can never be written.
- Reproduced: 2026-12-29
- Fixed (2026-12-29): `f/x` opens as a new, empty file wherever a file is opened, as in nvi, so one such name among the arguments no longer keeps govi from starting.
- KEEP (user, 2026-12-29: "do what nvi does but also give the error that f is not a directory"): opening it shows "Warning: f is not a directory", ahead of the status line, as both editors warn of a directory; `:e` and `:n` then wait for a key. A write to such a name says "Error: f is not a directory", where nvi says "Error: f/x: Not a directory". The part named is the first one that is not a directory (`f` for `f/a/b`). Do not ask about it again. Tests: `engine/notdir_d610_test.go`, TestRun_batchNotDirectory (cmd/govi).
- Notes: `:e f/` opens `f` in govi; nvi opens a new file named `f/`. The other commands that take a file name (`:r`, `:so`, `:mkexrc`) keep nvi's "Error: f/x: Not a directory".
- Found by: follow-up of [D531](#D531), 2026-12-29

<a id="D611"></a>

### D611 -- `[line] vi[sual] [-|.|+|^] [window_size] [flags]` in ex mode: govi ignores the position, the size and the flags [FIXED]
- Kind: behavior
- Operation(s): `Q`, then `vi` with an argument
- Fixture: 100 lines, 24-row screen
- Keys: `Q`, `50vi -<CR>`, `H`
- nvi: types the command `50z-` when vi starts (ex/ex_visual.c): line 50 is the last on the screen, `H` goes to line 28. `50vi +`: line 50 is the first; `50vi ^`: lines 6 to 28. The flags `#` and `l` set the number and list options. A window size does not work: nvi types `50z-5`, but `z` takes its size before the type (`50z5-`), so the screen stays whole and the 5 becomes the count of the next command (after `50vi -5`, `H` acts as `5H` and goes to 32).
- govi: line 50 is in the middle of the screen in every case, as for `50vi` and `50vi .`, where nvi has it there too.
- Reproduced: 14 cases in a pty on both editors, 2026-12-29 (the flags were read in the source, not run)
- Fixed (2026-12-29, user: follow nvi): the position and the flags work as in nvi. The window size does what the manual says ("the number of lines initially displayed"), with the screen of vi's own `50z5-`: `50vi -5` shows lines 46 to 50. nvi's stray count is a bug and is not copied. The same fix keeps the small window of a `z` when a terminal reports an unchanged size, as after `:!`, also in a split. 65 cases compared in a pty: the 50 without a window size, or not affected by it, are the same; 60 cases of the window size against nvi's `z` are the same. Test: `engine/exvisual_d611_test.go`.
- Found by: follow-up of [D532](#D532), 2026-12-29

<a id="D612"></a>

### D612 -- `:1,3p|!echo hi`: govi prints the lines on the terminal too, nvi does not [KEEP]
- Kind: display
- Operation(s): a printing command, then `:!cmd`, on one colon line in vi
- Fixture: 60 lines, 24-row screen
- Keys: `:1,3p|!echo hi<CR>`
- nvi: writes the three lines on the vi screen, then leaves it for `!echo hi`: the terminal shows `hi` and the prompt only, and the lines cannot be read.
- govi: the terminal shows the three lines, `hi`, and the prompt. (Until 2026-12-29 `hi` came first; fixed with [D619](#D619).)
- Reproduced: 2026-12-29, also with `:1p|!echo hi` and with the last page of `:%p|!echo hi`
- Notes: govi writes what the line printed before the command on purpose (termFlush), see [D526](#D526).
- KEEP (user, 2026-12-29): the lines were asked for, and nvi loses them only because it leaves the vi screen at once; in ex mode both editors show them. Do not ask about it again.
- Found by: follow-up of [D552](#D552), 2026-12-29

<a id="D613"></a>

### D613 -- After `:w` in a buffer with no file name, `:e f`, `:n f` and `:tag foo` leave it and lose the text; nvi refuses [FIXED]
- Kind: behavior
- Operation(s): the commands that change the file, in the temporary buffer of a `vi` with no file
- Fixture: files `f` and `g`, a `tags` file with `foo`
- Keys: started with no file: `ix<Esc>:w<CR>`, then `:e f<CR>`, `:n f<CR>` or `:tag foo<CR>`; and with `set aw`: `ix<Esc>:n f<CR>`
- nvi: "File is a temporary; exit will discard modifications." and the buffer stays; `!` goes on. With autowrite it writes the temporary file, warns, and stays.
- govi: goes to the other file. The text was only in the temporary file, which is removed at the end of the session.
- Reproduced: 2026-12-29
- Notes: nvi's file_m1 and file_m2 end in file_m3 (common/exf.c), so every command that leaves a file makes this check. govi makes it for `:q`, `:wq`, `:x`, `ZZ` and `:wn` only.
- Fixed (2026-12-29, user: follow nvi): `:e`, `:n`, `:prev`, `:rew`, `:tag`, `^]`, `^T`, `^^` and `:recover` refuse without `!`, with nvi's message; with autowrite the file is written first. `:recover` in one of two screens on a modified file is no longer refused, as the other screen still has the text. About 40 cases compared. What still differs: an empty temporary buffer is left without a word ([D194](#D194)), and `:e!` with no name reads the temporary file again, where nvi makes a new empty one and the text is gone. Tests: `engine/templeave_d613_test.go`.
- Found by: follow-up of [D554](#D554), 2026-12-29

<a id="D614"></a>

### D614 -- The message of a command that failed in a map stays on the row for one key more than in nvi [FIXED]
- Kind: display
- Operation(s): `:map` whose text holds a colon command that fails, with more keys after it
- Fixture: any file of 3 lines
- Keys: `:map X :zzz^V<CR>j<CR>`, then `X`, then `<Space>`
- nvi: "The zzz command is unknown." after `X`; the row is blank after `<Space>`.
- govi: the message is still there after `<Space>`; the next key clears it.
- Reproduced: 2026-12-29
- Notes: with nothing after the command in the map (`:map X :zzz^V<CR>`) both clear it at `<Space>`.
- Fixed (2026-12-29, user: follow nvi): the message goes at the next key. govi threw the rest of the map away only after it had refreshed the screen for the failed command, so the message was kept as for a map that goes on. 28 cases compared, also with `verbose`, `noremap`, a map in a map and an `@` buffer. Test: `engine/mapfailmsg_d614_test.go`.
- Found by: follow-up of [D613](#D613), 2026-12-29

<a id="D615"></a>

### D615 -- `:E` and `:vsplit` from a buffer with no file name: nvi opens a new empty buffer, govi a second copy of the temporary file [FIXED]
- Kind: behavior
- Operation(s): `:E`, `:vsplit` (no argument) in the temporary buffer of a `vi` with no file
- Fixture: none
- Keys: started with no file: `ix<Esc>:E<CR>`; and `:E<CR>`, `ix<Esc>:w<CR>:q<CR>`
- nvi: the new screen is a temporary buffer of its own, empty ("new file"). `:q` there after `:w` is refused with "File is a temporary; exit will discard modifications."
- govi: the new screen reads the first buffer's temporary file from the disk: the text as it was last written, with "recovery file exists; use :recover % to restore it" when the first buffer has changes. The two screens are not tied: a change in one is not in the other, and each `:w` writes over the same file. The new screen is not marked as temporary, so `:q` after `:w` closes it without a warning.
- Reproduced: 2026-12-29
- Notes: nvi's ex_edit makes a new temporary file "because there is special exit processing of them, and reuse is tricky" (ex/ex_edit.c). The same rule is behind `:e!` with no name ([D613](#D613)).
- Fixed (2026-12-29, user: follow nvi): `:E`, `:vsplit` and `:Vi` with no name give a new empty buffer there, on a temporary file of its own in `directory`, with the warning on `:q`. The file is removed when the buffer is left or the session ends. `:E %` shows the same buffer in both screens. About 45 cases compared. What still differs: when the temporary file cannot be made, govi says so and nvi says nothing; `:e!` in a temporary buffer reads what was written ([D613](#D613)), and the buffer stays temporary, so that `:q` warns (after `:w`, `:e!` it did not). Also, `:gui` now takes the text of a temporary buffer along after a plain `:w`: GoVi.app read it from the file, which the ending terminal session removes. Tests: `engine/tempsplit_d615_test.go`.
- Found by: follow-up of [D613](#D613), 2026-12-29

<a id="D616"></a>

### D616 -- `u` in one screen, `^W`, then `u` in the other screen does nothing [FIXED]
- Kind: behavior
- Operation(s): `u` in two screens on different files
- Fixture: files `f` (`a`, `b`, `c`) and `g`
- Keys: on `f`: `x`, `:E g<CR>`, `x`, `u`, `^W`, `u`
- nvi: the last `u` undoes the `x` in `f`.
- govi: the last `u` changes nothing: it is taken as the `u` that undoes the first `u`.
- Reproduced: 2026-12-29
- Notes: nvi keeps the direction of `u` in the file (`ep->lundo`, F_UNDO; vi/v_undo.c). Without the `u` in `g`, `u` in `f` works in both.
- Fixed (2026-12-29, user: follow nvi): each file keeps its own direction, shared by the screens that show it, for `u`, `U`, `.` after `u` and `:undo`. A file read in starts afresh. 28 cases compared. Not copied: `u` after a map that runs `xu` from the start changes nothing in nvi, and the next one says "Error: log1.c/439: log put error: Invalid argument; Log restarted" (an nvi bug). Test: `engine/undodir_d616_test.go`.
- Found by: follow-up of [D615](#D615), 2026-12-29

<a id="D617"></a>

### D617 -- `:set ro` carries over to a new screen in govi, not in nvi [FIXED]
- Kind: behavior
- Operation(s): `:set readonly`, then `:E g`, `:N` or `:vsplit g`
- Fixture: files `f` and `g`
- Keys: on `f`: `:set ro<CR>`, `:E g<CR>`, `x`, `:w<CR>`
- nvi: writes `g`; `:set ro?` there says `noreadonly`.
- govi: "Read-only file, not written; use ! to override."
- Reproduced: 2026-12-29, also with `:E` from a buffer with no file name
- Notes: in both, `:set ro` then `:e g` in the same screen keeps `readonly`: nvi's SC_READONLY belongs to the screen, and a new screen does not copy it (common/exf.c file_init, common/options_f.c f_readonly).
- Fixed (2026-12-29, user: follow nvi): `readonly` set by `:set` or `-R` belongs to the screen it was set in, and holds for the files that screen opens. A new screen is readonly when its file cannot be written, and one on the same file (`:E` with no name) shows `readonly` until it opens another. This holds for `view` as well: after `view f`, `:E g` can be written, as in nvi. Three related cases now follow nvi too: `:set ro` on a file that is readonly by its mode holds for the next file; a file opened in a second screen that shares it is checked again; and `readonly` from another editor's lock goes with the next file. 41 cases compared. What still differs: a locked file that a second screen shares is readonly there as well; nvi's file_init forgets the lock (found by reading the source). Tests: `engine/readonlyscreen_d617_test.go`.
- Found by: follow-up of [D615](#D615), 2026-12-29

<a id="D618"></a>

### D618 -- ex mode: `^D` twice after typed text leaves ex mode [FIXED]
- Kind: behavior
- Operation(s): `^D` in the middle of a line, in ex mode on a terminal
- Fixture: ten numbered lines
- Keys: `Q`, `p`, `^D`, `^D`, `<CR>`; the same in a line of `1a` text and in an answer to `:1,2s/l/X/c`
- nvi: a `^D` after other characters is ignored (ex/ex_txt.c), however many are typed, and the line can be finished: `p` prints the line. After blanks only, the first `^D` scrolls at once.
- govi: the second `^D` goes back to vi mode. What was typed of the line is lost, and the keys that follow act as vi commands. After blanks only, the first `^D` does nothing. The file is not changed.
- Reproduced: 2026-12-29, all three places
- Notes: the terminal hands over the unfinished line at the first `^D` and reports an end of file at the second; frontend/tcell/screen.go (the ex line loop) takes that for the end of the input, where nvi counts to fifty.
- Fixed (2026-12-29, user: follow nvi, the blanks included): the line loop now takes a `^D` where nvi's ex_txt does. After typed text it is dropped, in a command, in `a`/`i`/`c` text, in an answer to `:s///c` and on a line a command goes on in; after blanks only it scrolls at once. A `^D` entered with `^V` counts as well. Found and fixed with it: with `noprompt` a `^D` at the start of a line left ex mode, and Return left the empty row above the line it printed; in ex mode `0^D` and `^^D` now take the autoindent away (from vi, `:a` leaves the `0` or `^` in the line, in both editors); a control key typed in the same burst as `Q` reached ex as an Escape. 40 cases compared, the text and the commands' results the same. What still differs: nvi does not show the line again after a `^D` has changed the autoindent, so the old indent stays on the screen (the line itself is right); govi shows the new one. Tests: `TestPtyExCtrlDInLine` (cmd/govi), `TestCutTyped` and `TestEventBytesControlKeys` (frontend/tcell), the `0^D` cases in `engine/exputinput_test.go`.
- Found by: comparison for [D564](#D564), 2026-12-29

<a id="D619"></a>

### D619 -- `:w|!cmd` from vi: the message before the `!` [KEEP]
- Kind: cosmetic
- Operation(s): a command that leaves a message, then `|!cmd`, from vi
- Fixture: a file of three lines
- Keys: `x`, `:w|!echo hi<CR>`; also `:w|f|!echo hi<CR>`, `:n|!echo hi<CR>` with `autowrite`
- nvi: shows only `hi`; the message is lost when it leaves the screen for the command.
- govi: shows "f: 3 lines, 5 characters", then `hi`, then the prompt (it was `hi` first until the decision below).
- Reproduced: 2026-12-29
- Notes: the same in ex mode in both: the message, then `hi`. [D567](#D567) was this for the write `autowrite` does.
- KEEP (user, 2026-12-29): the user asked for the write and should see that it was done, so govi shows the message, above the output, as both editors do in ex mode and nvi does for a line typed after `:` at the continue prompt. The lines that commands before the `!` printed come above the output too (they came below it: [D612](#D612)). With `bangcapture` and in GoVi.app the order is the same. Do not ask about it again. Test: `engine/bangmsgs_d619_test.go`.
- Found by: comparison for [D567](#D567), 2026-12-29

<a id="D620"></a>

### D620 -- A filter whose command is killed by a signal [KEEP]
- Kind: behavioral
- Operation(s): `!` filter, `:[range]!cmd`
- Fixture: a file of ten lines
- Keys: `!!echo hi; kill -9 $$<CR>`; `:2,3!kill -15 $$<CR>`; `!Gkill -9 $$<CR>`
- nvi: the lines are replaced with what the command wrote before it died: `hi`; lines 2 and 3 deleted; the whole file deleted. The message is "...: received signal: Killed". `u` brings the lines back.
- govi: the same message, but the lines stay and what the command wrote is dropped.
- Reproduced: 2026-12-29, 5 cases
- Notes: a command that exits nonzero has its output put in by both. A filter whose shell cannot start keeps the lines in govi by decision ([D413](#D413)). `^C` in the editor is [D449](#D449).
- KEEP (user, 2026-12-29): govi keeps the lines, as for a filter stopped with `^C` ([D236](#D236), [D449](#D449)) and one whose shell cannot start. Do not ask about it again.
- Found by: comparison for [D014](#D014), 2026-12-29

<a id="D621"></a>

### D621 -- The message of a vi command in a map is lost [FIXED]
- Kind: cosmetic
- Operation(s): a map that runs a vi command that leaves a message, then another command
- Fixture: a file of ten lines
- Keys: `:map X ^V^Gx<CR>X`; `:map X !Gcat;false^V<CR>x<CR>X`
- nvi: the message stays after the map: "n: unmodified: line 1 of 10 [10%]"; "cat;false: exited with status 1; 10 lines added; 10 lines deleted".
- govi: no message; "10 lines added; 10 lines deleted".
- Reproduced: 2026-12-29
- Notes: typed in one burst (`^Gx`) the two are the same. "Search wrapped" in a map is withheld by decision ([D201](#D201)).
- Fixed (2026-12-29, user: follow nvi): nvi's vi loop resolves messages only when no mapped key waits (vi/vi.c, vs_resolve), so they stay until the map ends, joined with "; " while they fit on the status row (vs_msg), else on lines that wait for a key; a message after a colon command's starts a new line. govi had treated each as the file status after `:e`, which goes after one more command ([D513](#D513)). A prompt or text input in the map takes the row, and so does scrolling. The change report of a map whose later command fails (`6ddj6ddj`) came one key late; now it comes at once. 134 cases compared. Left, all nvi's doing: after a prompt in the map nvi leaves its text on the row and writes the next message behind it (`:f          ; n: unmodified: ...`), or shows it as a line of its own and waits; after a scroll the next message starts with a stray "; "; and when a second line of messages comes up in mid-map its prompt swallows the next key of the map (`:f<CR>^Gx` does not delete), where govi asks at the end of the map and runs every key. When a map goes to another screen and on, that screen's file status stays one command longer than in nvi. Test: engine/mapmsgs_d621_test.go.
- Found by: comparison for [D014](#D014), 2026-12-29

## Excluded / not counted

These are left out of the entries above.

- **Locale-dependent:** `~` on non-ASCII text (`"\u00e9a\u00dfb"` with `5~`): nvi's output was garbled (`"  x9fb"`) in this environment (normedit). A multibyte abbreviation: govi expands `"\u00e9\u00e9"`, nvi does not (insmap). The ruler with multibyte text: nvi mangles UTF-8 in this locale (options).
- **Harness artifact:** the `^G` "UNLOCKED" flag. nvi prints it because the harness sets `nolock` (normmisc).
- **Not comparable in this environment:**
  - `:script`: nvi fails with "pty: No such file or directory", so only the message is compared ([D135](#D135)).
  - Recovered-file content of a first-generation recovery: the oracle's recovery db is empty because of two regressions in its bundled db.1.85 shim ([D132](#D132)). A second-generation recovery works and matches govi; nvi 1.81.6 matches govi for first-generation flows.
- **Explained:** the earlier `^S` on the colon line wedge in nvi's tty output was flow control: with ixon, ^S stops the output and only ^Q or (with ixany) another key restarts it; a probe that sends nothing more sees a frozen screen. See [D222](#D222), [D366](#D366).

## Not tested

Items the first pass left here were exercised by four research agents on 2026-12-08 and
re-checked at HEAD 27ed928 (their divergences are D362-D399; what matched is in the
Coverage summary). What is still not tested:

- `^Z`, `:stop`, `:suspend`: tested under a real job-control shell (stopped screen, repaint, autowrite, pending commands, ^Z during `:!`). Still untested: a terminal resize while the editor is stopped (goterm could not resize a running pty then; it has `Term.Resize` now), SIGCONT from anything other than the shell's `fg`, and `^Z` in a split screen (`:sp` is not an nvi command; `:E` / `:vs` screens were not tried). Differences: [D362](#D362), [D368](#D368), [D130](#D130), [D290](#D290).
- `:sh`: tested (way out and back, exit status, missing and empty `shell`, ^C and ^Z in the inner shell, Q mode, batch). A rare "child setpgid ... Operation not permitted" message seen once from govi's inner shell did not reproduce in 20 runs. Differences: [D363](#D363), [D364](#D364), [D365](#D365), [D367](#D367), [D369](#D369).
- `^S` and `^Q`: tested with ixon (the default) and with `-ixon`; tty modes compared. Differences: [D366](#D366), [D222](#D222).
- The bell for motions: tested (every motion bare and as a d / c / y target with counts, 12,060 cases). Still untested: `H M L ^N ^P` with a file longer than the screen (the sweep used a 12-row screen and files of up to 7 lines). The `c...<Esc>` cases that agreed in the sweep's first pass were not re-run with the longer `<Esc>` wait.
- The sentence-motion operator family: tested (3,990 cases). Differences: [D058](#D058), [D376](#D376), [D378](#D378). Cases that make nvi crash cannot be followed by further keys.
- A form-feed section boundary, `[[ ]] { }` over ^L lines and the section macros: tested (3,200 cases): ^L boundaries match; the macros are [D060](#D060); the end-of-file operator rule is [D377](#D377). The nroff names in `paragraphs` were not enumerated beyond the default list and the fixtures tried.
- The `c` (confirm) flag of `:s`: tested in batch, ex mode and vi (about 110 cases). Differences: [D383](#D383), [D384](#D384), [D385](#D385), [D386](#D386). Still untested: a two-byte UTF-8 answer key (nvi counts it as two answers, govi as one; locale dependent).
- The showmatch flash timing (`matchtime` 1, 7, 30, 0) and key timing (`keytime`, `escapetime`, `timeout`): tested, 58 cases, three runs each by the research agent and two by the re-check. Differences: [D370](#D370), [D371](#D371), [D372](#D372), [D373](#D373). Still untested: `matchtime` above 30, real slow links, `<Esc>` in ex mode (Q), on the colon line and at the search prompt, maps with three or more pending keys beyond the `xyz` case, and the GUI hosts (GoviMatchTimeMS and the host key paths).
- A local `./.exrc` with `exrc` set: tested (76 cases: sources, order, ownership and permission checks, errors, symlinks, hard links, other directories). Differences: [D387](#D387)-[D391](#D391), [D399](#D399). Still untestable without root: the system file /etc/vi.exrc and a file owned by another user other than through a symlink to a root-owned file.
- `:set tags=` with several files, `-t`, `taglength`, and tags behavior: tested (about 110 cases). Differences: [D393](#D393)-[D397](#D397). Still untested: tags files with Windows line endings, a tags file larger than a few lines (binary search was tested on 4-8 entries) and a TAB inside a tag pattern.
- `:ya[nk]`: tested in vi mode, Q mode and batch (4,662 cases). Difference: [D381](#D381) (and [D083](#D083)).
- `lisp`: tested: the option is stored and queried alike and changes no behavior in either editor; only the message differs ([D398](#D398)). `ex -e -l` was not re-run at HEAD.
- The recovered-file content of `:preserve` / `:recover`: tested against nvi 1.81.6 (first-generation flows) and against the oracle (second-generation recovery, 3/3): content, cursor, modified flag and undo match. Still untested: a first-generation recovery against the oracle (impossible: oracle bug, [D132](#D132)), SIGHUP (nvi mails the user through sendmail), batch mode (`-e -s`), several recovery files with different content (which one wins), and a recovered file whose original changed on disk since. The research agent's recovery flows ran on a build before the D339-D344 fixes; the `-r` list and `-r name` were re-run at HEAD ([D339](#D339), [D351](#D351)).
- Not re-run at HEAD 27ed928: the large sweeps (motion, sentence, section, yank and the ex-mode confirm families were re-checked by representative cases, not by re-running every case).

## Coverage summary (operations exercised that matched)

Per NVI_OPERATIONS.md section, condensed from the agents' Coverage sections. Each line
lists what matched; divergences are in the entries above. This describes the sweeps of
2026-12-07 and 08: most entries named here as exceptions have been fixed since, as their
headings say.

### 1. Normal-mode commands
- **c d y:** most motion targets match: `cl c$ c0 cf ct c/ c} cc 3cc`, `dd 3dd d3d 2d2d 99dd dG dgg d1G d$ d0 d^ d_ df dt dF dTo d; d, d/ d? dn dN d{ d} dh dl d99l dB dW de dE db d| d+ d- d<CR> d<space>`; marks at col > 0; registers, dot, and undo for these.
- **x X s S C D:** text, dot, registers, and `u` match.
- **p P:** characterwise and linewise without a count, `"1p..` stepping, the numbered ring, `"-`, `"0`, named a-z, an invalid register (`"!yy`).
- **J:** the joined text in every case (counts, spaces, `)`, `.`, `?`, empty lines, tabs, dot, `u`), except an indented `)` on the next line ([D227](#D227)).
- **Others:** `~` within a line; `r` basic, `3r`, `r<CR>` without ai, dot, `u`, tabs; `!` filter text, failing/unknown commands, undo; `u`/redo toggling after most commands; `&` basic; `#` with the cursor on the first digit, `-N` with the cursor on `-`, 0, counts, `##`, `u`, `.`.
- **Screen/misc:** `^B ^F` (all counts, ends, short and wrapped files, small screens, window=5); `^D ^U` unsplit (remembered count, scroll=3); `^G` text (other than multi-file); `^L ^R`; `^T ^]` with sorted tags (push, pop, nested, modified buffer, not found); `^W` with 2-4 screens; `^^` bodies and cursors (apart from the split and cursor-line cases); `m` (set, unset, `'`, `` ` ``, after delete/J/put/`:m`/`:t`); `@` with named, numbered, and uppercase registers, ex lines, counts, `@@`, undo; `z<CR> z. z-` (apart from the column); `ZZ` modified/unmodified/-R/empty/split; `^V` pending; `g`+key; most unbound-key bodies; colon-line backspace, `^H ^U ^V` (CR/Esc/Tab/^V/x), tab, Esc, `|` lists.
- **Job control:** ^Z, `:stop`, `:suspend`, `:su`, `:st`, `:stop!` and `:suspend!` under a real job-control shell: the stopped screen, the shell's message, the repaint and cursor after `fg`, and a second stop. Autowrite on stop (and no write with `!` or noaw). A count or pending command before ^Z (`2 d y c f r m g z Z ^V "x`; `"a^Z` is D290). ^Z on a partly typed `:` or `/` line (literal). ^Z during `:!` and at its continue prompt. `:stop|cmd`.
- **Operators:** `d0 d^ y0 y^` and d/y/</> in an empty file do not match (D374, D375); everything else in the 12,060-case bell sweep that is not listed in the entries matches.


### 2. Insert / replace modes
- `<Esc>` cursor and exit for `i a A I o O`, with and without a count (apart from `u` after `A`), on an empty buffer, empty inserts, and dot after each.
- `<CR>`/`^J` mid-line and at the end, with ai off; plain `<BS>`; single-line `^W` and `^U` with the default, altwerase, or ttywerase alone.
- `^D ^T 0^D ^^D` without a count and without `et` (sw 3/4/8, ts 4/8); `^V` with most characters (^A, Esc, CR, NL, Tab, BS, ^W, ^U, ^D, ^T, ^V^V, ^X, NUL, decimal forms).
- 2-digit `^X`; `R` with a count, past the end of the line, BS restore, dot, and `u`; showmatch without a count.
- Basic wm/wraplen (tabs, a long word, o/A/R, CR, dot, u); dot repeats of every insert kind (apart from abbreviation expansion).
- For `:a`/`:i`/`:c`: the `.` terminator, ranges, `!`, counts, the empty buffer, undo, and the resulting cursor line.
- ^Z in insert and R mode (literal). With ixon, ^S / ^Q in insert mode: the tty takes them in nvi (D222 KEEP); with `-ixon`, ^S is inserted by both (^Q: D366). showmatch / matchtime timing: flash length for matchtime 1, 7 and 30 within 25 ms; ends at once on a key; `)` and `}` (not `]`); multi-line and nested matches; R and cw input; no flash on the colon line, for a counted insert, for `.`, or for the first `)` of a burst (differences: D370-D372). `\x1b[A` within 30 ms is cursor-up in insert mode (Esc k a); escapetime for a lone `<Esc>`: D373.


### 3. Motions and text objects
- **Bare motions:** `w b e W B E` (punctuation, tabs, blank and whitespace-only lines, counts); `f F t T ; ,` (1579 cases, apart from the failed-t state); `%` (702 cases, all bracket kinds and nested/unmatched, apart from d% promotion); `( )`; `'` and `` ` `` basics and uppercase marks.
- **Line motions:** `G H M L` within the screen; `0 ^ $ h l <space> ^H j k ^J ^M ^N ^P + -` with valid counts; sticky column after `$` and short lines.
- **Search as a motion:** search semantics as motions and targets (1656 cases).
- **Bells:** every motion (h j k l w b e W B E 0 ^ $ | f F t T ; , % ( ) { } [[ ]] G H M L ' `` ` `` / ? n N + - `<CR>` ^N ^P ^H `<space>` ^J) bare, with counts 1, 3 and 99999, and after d c y with no count, 3 and 99999: bell count, cursor and screen match on 5 fixtures (short lines, empty lines, one line, empty file, brackets) at 5 start positions, apart from the entries (12,060 cases).
- **Sentence operators:** `(` and `)` with d c y < > ! and counts none/1/2/3/99999 over `. ! ?`, `) ] " '`, the two-space rule, tabs, empty and blank lines, one sentence per line and the file edges (3,990 cases): `(` from a column > 0 and `)` that ends mid-line match for every operator; the exceptions are the three D058 defects, D253, D376 and D378.
- **Form feed and sections:** `[[ ]] { }` bare and with d c y > over lines starting with ^L (4 fixtures, 800 cases) match apart from the end-of-file rule (D377); a ^L after blanks is not a boundary in either editor.
- **Whitespace-only lines:** `w b e W B E` and the word operators on blank lines match, except on a blank LAST line (D382).


### 4. Ex commands
- **Addresses:** `=` in every address form; `?RE?` addresses; `N . $ % 'x +/-` offsets.
- **:s and :g:** escapes `\u \l \U \L \e \E \& \0..\9 & ~ \< \>`, the empty pattern, and the `; , # @` delimiters (apart from the cases listed); the `^V^M` replacement outside `:g`; `:g` basics, `|` lists, marks, undo as one change.
- **Line editing:** the buffer results of `:d :co :t :m :>` with valid addresses; `:a/:i/:c` buffer results; filter text (`tr sort sed cat false exit N true echo`); `:u` single undo; autoprint (27 commands).
- **File and session:** `:args` display; `:cd` (dir, home, cdpath, `~`, `..`, `!`, relative `:w` after cd); `:cs` subcommands other than `add`; `:E :Ex :Vi :Vi!`; `:e` basics (`!`, `+N`, `$`, `/pat`, `%`, `#`, glob, backtick, `~`, nonexistent, modified); `:n` at the end of the list, `:N :Prev :rew` and their `!` forms; `:sh`; `:w !cmd`; `:x` not writing when unmodified; `:so` nested files, comments, and blank lines; tag push, pop, next, prev, top and multi-match `tagn`/`tagpr`; `:vs` layout; `fg`/`Fg`; `:resize` behavior (messages aside); `:version` and `:help` (text only).
- **:s confirm (vi):** y, n, q, ^C, Esc, Enter, space, Y, N, digits, ^L, ^R, DEL, ^H, `:` and other keys as answers; with and without `g`; one to five lines; single and several candidates; `$`, `^`, empty-match patterns; `\&`; a replacement with `\r`; counts (`gc 2`); `nowrapscan`; `u`, `uu`, `.`, `&`, `:&`, `:&&` after a session; the screen, the cursor (apart from D233) and "Interrupted" at each step (70 cases; exceptions D384, D385, D386).
- **:ya[nk]:** `:ya :yank :ya!` with ranges, counts, named and uppercase append buffers, `:g`, `|`, then p P `"xp` `:pu`: vi mode (1,260), Q mode (1,701) and batch (1,701) match, apart from D083 and D381.
- **File and session:** `:sh` way out and back, no continue prompt, no warn and no autowrite on `:sh`, ^C and ^Z inside the shell, `:sh` twice, `:sh` from the `:!` prompt, the shell's environment; `:!false` in vi mode (matches, D302).
- **Tags:** `:set tags=` with several files (missing, relative, absolute, a sub directory with entries relative to the tags file, spaces and TABs between names, `:cd` after setting it, colon and comma lists); `-t` found / missing / with files / with `-c` / `-R` / `-e` / joined `-ttag` / two `-t` / `-r`; taglength 0, 1, 2, 3, 4, 10 with `:tag`, `^]`, `-t`; duplicate tags, `:tagn`, `:tagp`, `:tagpop N`, `:tagtop`, `^T`, `:Ta`; address forms `N`, `/pat/`, `?pat?`, `N;"`, `/pat/;"` + fields, line 0, past EOF, missing tag file, patterns with `(`, `*`, `$`, `[`, nomagic, ic, and the "cheap fallback" to the last `(` (all match except D393-D397).


### 5. Options
- **Editing:** altwerase or ttywerase alone; autoindent in vi (`o O cc S J`, CR on blank, `^D 0^D ^^D ^T`, sw interplay); autoprint; cdpath. (`comment` was listed here, but a later re-check found it diverges: [D240](#D240).)
- **Search and regex:** edcompatible (6 cases, see [D092](#D092)); extended (11 cases); ignorecase/iclower (20 cases); magic/nomagic (17 cases); wrapscan (17 cases, messages aside).
- **Display:** list (tabs, long lines, wrap at 79/80 cols, cursor); matchtime/showmatch (25 cases); number on the vi screen; octal; readonly (21 cases, messages aside); ruler (ASCII); scroll; shiftwidth/tabstop (other than ts=100); verbose (other than `:unmap`); window with `^F`; wraplen/wrapmargin basics.
- **Other:** errorbells, flash, mesg, prompt (other than the Q layout); the inert options' queries; EXINIT/NEXINIT/.exrc precedence; the `:set opt&` error.
- **Display:** showmatch / matchtime timing (see 2). Message wrapping at cols-1 characters matches (D394 is exactly cols).
- **exrc / startup files:** the local `.exrc` / `.nexrc` with `exrc` set by EXINIT, ~/.nexrc, ~/.exrc; the ordering among NEXINIT, EXINIT, ~/.nexrc, ~/.exrc, ./.nexrc, ./.exrc; exrc_isok for group-writable, other-writable, 0600 / 0444 / 0755, symlinked and root-owned (via symlink) files; errors in the file (stop at the first error, option state afterwards); a local file in another directory than the edited file; `-c 'set exrc'` and `-c 'so .exrc'`; batch mode does not read startup files in either editor (all match except D387-D391, D399).
- **lisp:** `:set lisp`, `nolisp`, `lisp?`, `lisp!`, `lisp=1`, `lisp&`, in `:set`, `:mkexrc`, EXINIT, `-l`, `-ll`; no behavior change with lisp set in autoindent, `( )`, `{ }`, `%`, `]]`, `>>`, showmatch, in either editor (the message differs, D398).


### 6. Maps and abbreviations
- **Maps:** defining and using plain-key maps; `:unmap` / `:unmap!` deletion; ambiguous-prefix resolution (apart from latency); the `keytime`/`timeout` queries; `:set noremap` single-level maps when the keys arrive after the map (a burst differs; see [D159](#D159)).
- **Abbreviations:** expansion triggers on fixture G (space, punctuation, Esc, CR, Tab, NL, ^V-quoted trigger, backslash, I/o/R, `^W ^U BS` after expansion, `^T`); a multi-word or long rhs; a one-character lhs; `:unab` deletion.
- **Key timing:** keytime 2, 6 and 15 within 10 ms; keytime=0 and notimeout wait forever; a key within keytime completes the map; input-map prefixes; user maps starting with `<Esc>` honor escapetime (the lone `<Esc>` and terminal sequences do not: D373); map-prefix redraw while keys wait is D208.


### 7. Modes and startup
- **Startup flags:** `-c 3`, `-c $`, `-c /pat/`, `-c set`; `-e` with stdin; `-v`; `-F`; `-R` (messages aside); `-s` and `-`; `-S` (messages aside); `-r` exit codes; `-t` found, line number, missing; `-w` with a valid size; `+ +N +/pat - -- "+3"` (but the screen placement for `+`/`+$` differs: see [D116](#D116)).
- **Files:** a missing file; multiple files (`:n :prev :args :rew`).
- **Modes and screens:** `^W` screen switching; `:vi`/`:visual`/`:ex`/`:edit`; `^Z`/`:stop`/`:suspend` (no-ops under the PTY).
- **Ex mode:** prompt, lines, set noprompt, long lines, tabs, and `:g` content (placement aside); erase keys in Q mode.
- **Job control and tty:** see 1. ^S / ^Q with ixon and with `-ixon`; tty modes in vi and Q mode and after quitting (govi's raw mode turns IXON, ISIG and OPOST off; both restore the modes on exit).
- **Recovery:** recovered content, cursor (line 1, column 0), modified flag and undo after recovery match: against the oracle via second-generation recovery (3/3) and against nvi 1.81.6 for a simple edit, several edits, SIGTERM without `:pre`, a never-written file and a no-name buffer. Recovery files are kept after a recovery. `vi -r` list shows the name as edited at HEAD (D339).


### 8. Search and replacement syntax
- **Search:** `/ ? n N` with wrapscan on and off and all their messages; reuse of the empty pattern; direction after `?`; same-line matches; the cursor at `$` and `^`; search as a delete motion; offsets `+N -N + -` and valid `;` chains; `n` after an offset.
- **Regex syntax:** ignorecase, iclower, extended, magic and nomagic (other than `\[ \]`); `\< \>`; `~` and `&`; `[[:<:]]`; back-references; intervals; bracket classes; escaped delimiters in `/`, `?`, `:g`, `:v`, `:s`.
- **^A and prompt editing:** `^A` on a plain word (count, mid-word, wrap, nowrap, ic; but `d^A`/`y^A`/`c^A` diverge, [D228](#D228)); `^P` history, `^U ^W ^H ^V`, and backspace on an empty search prompt.
- **Empty file:** searches with `n`, `N` and `` ` `` marks in an empty file: messages differ (D380); cursor and bell agree except where the pattern was remembered.
