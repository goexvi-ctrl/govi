# NVI OPERATIONS CATALOG

- Source commit: ad2ee16e (nvi tree at /Users/claude/src/nvi, HEAD short hash as of 2026-12-07).
- Date: 2026-12-07; corrected 2026-12-29.
- How built: read-only inspection of the nvi source. Command table parsed from vi/v_cmd.c (vikeys) and ex/ex_cmd.c (cmds[]); option table and defaults from common/options.c (optlist, abbreviation table, opts_init); insert-mode keys from vi/v_txt.c and common/key.c; startup from common/main.c; ex and search details from ex/ex_subst.c, ex/ex_global.c, ex/ex_map.c, ex/ex_abbrev.c, ex/ex.c, common/search.c. Function locations were resolved by a script over the function definitions. Entries whose behaviour was not read in source are marked "unverified" or "not traced". Nothing was executed against nvi for the first version; the corrections of 2026-12-29 were checked in the source, and some of them by running nvi.

Line format: `CATEGORY | operation | short description | source file:line (function)`.

Categories: NORMAL, INSERT, MOTION, EX, OPTION, MAP, MODE, SEARCH.

## 1. NORMAL-MODE COMMANDS

From the vi/v_cmd.c vikeys table; the function location is in the last column of each row.

Source table: vi/v_cmd.c:31 (vikeys). Rows with NULL handlers and the keys handled in vi/vi.c, vi/v_txt.c or vi/getc.c are listed separately below. Motions (V_MOVE flag) are in section 3.

```text
NORMAL | [count]^B | ^B scroll up by screens | vi/v_cmd.c:39 v_pageup (vi/v_scroll.c:370)
NORMAL | [count]^D | ^D scroll down by half screens (setting count) | vi/v_cmd.c:47 v_hpagedown (vi/v_scroll.c:296)
NORMAL | [count]^E | ^E scroll down by lines | vi/v_cmd.c:51 v_linedown (vi/v_scroll.c:436)
NORMAL | [count]^F | ^F scroll down by screens | vi/v_cmd.c:55 v_pagedown (vi/v_scroll.c:324)
NORMAL | ^G | ^G file status | vi/v_cmd.c:59 v_status (vi/v_status.c:35)
NORMAL | ^L | ^L redraw screen | vi/v_cmd.c:75 v_redraw (vi/v_redraw.c:34)
NORMAL | ^R | ^R redraw screen | vi/v_cmd.c:95 v_redraw (vi/v_redraw.c:34)
NORMAL | ^T | ^T tag pop | vi/v_cmd.c:101 v_tagpop (vi/v_ex.c:224)
NORMAL | [count]^U | ^U half page up (set count) | vi/v_cmd.c:105 v_hpageup (vi/v_scroll.c:272)
NORMAL | ^W | ^W move to next screen | vi/v_cmd.c:113 v_screen (vi/v_screen.c:34)
NORMAL | [count]^Y | ^Y page up by lines | vi/v_cmd.c:119 v_lineup (vi/v_scroll.c:416)
NORMAL | ^Z | ^Z suspend editor | vi/v_cmd.c:123 v_suspend (vi/v_ex.c:158)
NORMAL | ^[ | <escape>: exit input mode, cancel partial commands | vi/v_cmd.c:127
NORMAL | ^\ | ^\ switch to ex mode | vi/v_cmd.c:131 v_exmode (vi/v_ex.c:59)
NORMAL | ^] | ^] tag push cursor word | vi/v_cmd.c:135 v_tagpush (vi/v_ex.c:208)
NORMAL | ^^ | ^^ switch to previous file | vi/v_cmd.c:139 v_switch (vi/v_ex.c:175)
NORMAL | [count]![count]motion command(s) | ! filter through command(s) to motion | vi/v_cmd.c:149 v_filter (vi/v_ex.c:239)
NORMAL | [count]# +|-|# | # number increment/decrement | vi/v_cmd.c:155 v_increment (vi/v_increment.c:53)
NORMAL | & | & repeat substitution | vi/v_cmd.c:167 v_again (vi/v_ex.c:42)
NORMAL | :command [| command] ... | : ex command | vi/v_cmd.c:227 v_ex (vi/v_ex.c:331)
NORMAL | [count]<[count]motion | < shift lines left to motion | vi/v_cmd.c:235 v_shiftl (vi/v_ex.c:124)
NORMAL | [count]>[count]motion | > shift lines right to motion | vi/v_cmd.c:241 v_shiftr (vi/v_ex.c:141)
NORMAL | @buffer | @ execute buffer | vi/v_cmd.c:249 v_at (vi/v_at.c:36)
NORMAL | [count]A | A append to the line | vi/v_cmd.c:253 v_iA (vi/v_itxt.c:69)
NORMAL | [count]I | I insert before first nonblank | vi/v_cmd.c:285 v_iI (vi/v_itxt.c:126)
NORMAL | [count]J | J join lines | vi/v_cmd.c:289 v_join (vi/v_ex.c:95)
NORMAL | [count]O | O insert above line | vi/v_cmd.c:307 v_iO (vi/v_itxt.c:178)
NORMAL | [buffer]P | P insert before cursor from buffer | vi/v_cmd.c:311 v_Put (vi/v_put.c:36)
NORMAL | Q | Q switch to ex mode | vi/v_cmd.c:315 v_exmode (vi/v_ex.c:59)
NORMAL | [count]R | R replace characters | vi/v_cmd.c:319 v_Replace (vi/v_itxt.c:387)
NORMAL | U | U Restore the current line | vi/v_cmd.c:331 v_Undo (vi/v_undo.c:37)
NORMAL | [buffer][count]X | X delete character before cursor | vi/v_cmd.c:341 v_Xchar (vi/v_xchar.c:81)
NORMAL | ZZ | ZZ save file and exit | vi/v_cmd.c:349 v_zexit (vi/v_zexit.c:35)
NORMAL | [count]a | a append after cursor | vi/v_cmd.c:384 v_ia (vi/v_itxt.c:89)
NORMAL | [buffer][count]c[count]motion | c change to motion | vi/v_cmd.c:392 v_change (vi/v_itxt.c:247)
NORMAL | [buffer][count]d[count]motion | d delete to motion | vi/v_cmd.c:396 v_delete (vi/v_delete.c:35)
NORMAL | [count]i | i insert before cursor | vi/v_cmd.c:414 v_ii (vi/v_itxt.c:145)
NORMAL | m[a-z] | m set mark | vi/v_cmd.c:430 v_mark (vi/v_mark.c:38)
NORMAL | [count]o | o append after line | vi/v_cmd.c:438 v_io (vi/v_itxt.c:190)
NORMAL | [buffer]p | p insert after cursor from buffer | vi/v_cmd.c:442 v_put (vi/v_put.c:67)
NORMAL | [count]r character | r replace character | vi/v_cmd.c:448 v_replace (vi/v_replace.c:46)
NORMAL | [buffer][count]s | s substitute character | vi/v_cmd.c:452 v_subst (vi/v_itxt.c:421)
NORMAL | u | u undo last change | vi/v_cmd.c:464 v_undo (vi/v_undo.c:71)
NORMAL | [buffer][count]x | x delete character | vi/v_cmd.c:474 v_xchar (vi/v_xchar.c:34)
NORMAL | [buffer][count]y[count]motion | y copy text to motion into a cut buffer | vi/v_cmd.c:478 v_yank (vi/v_yank.c:45)
NORMAL | [line]z[window_size][-|.|+|^|<CR>] | z reposition the screen | vi/v_cmd.c:486 v_z (vi/v_z.c:34)
NORMAL | [count]~ | ~ reverse case | vi/v_cmd.c:502 v_ulcase (vi/v_ulcase.c:50)
NORMAL | "x | Select register x (named buffer; uppercase appends) | vi/vi.c:507 (getc key == '"' sets vp->buffer)
NORMAL | count prefix (1-9, then digits) | Repeat count before a command; 0 alone is a motion | vi/vi.c:524-525 (v_count)
NORMAL | . | Repeat the last command that changed text (count replaces original count) | vi/vi.c (V_DOT handling; table entry is NULL)
NORMAL | C | Alias: change to end of line, i.e. c$ | vi/vi.c:1121 v_alias
NORMAL | D | Alias: delete to end of line, i.e. d$ | vi/vi.c:1125 v_alias
NORMAL | S | Alias: change whole line(s), i.e. c_ | vi/vi.c:1129 v_alias
NORMAL | Y | Alias: yank whole line(s), i.e. y_ | vi/vi.c:1133 v_alias
NORMAL | ^V | Quoted/literal input (insert mode); table entry is NULL | vi/v_cmd.c:108 (NULL); handled in vi/v_txt.c:1232 (K_VLNEXT)
NORMAL | ^C | Interrupt operation; table entry is NULL | vi/v_cmd.c:42 (NULL)
NORMAL | v, V, g, K, q, gQ, gv, *, =, \, ^I, ^K, ^O, ^Q, ^S, ^X, ^_ | No table entry: unbound in normal mode (no visual mode in nvi; no gQ) | vi/v_cmd.c (NULL / absent)
```

## 2. INSERT / REPLACE / VISUAL-LIKE MODES

nvi has no visual mode (v, V, and gv are unbound). Entry into insert mode: a A i I o O c C s S R r (all in section 1). Keys below are handled in the text-input routine vi/v_txt.c (input key switch); the tty's eof, erase, kill and werase characters work as well as the fixed ^D, ^H, ^U and ^W (common/key.c:130-133).

```text
INSERT | <Esc> | Leave insert/replace mode (K_ESCAPE case; repeat-count behaviour not traced) | vi/v_txt.c:839 (K_ESCAPE)
INSERT | <CR> / ^M | Start a new line (K_CR case; autoindent handling not traced) | vi/v_txt.c:661 (K_CR)
INSERT | <NL> / ^J | Start a new line (K_NL case, same case as CR) | vi/v_txt.c:662 (K_NL)
INSERT | <BS> / ^H (tty erase) | Erase the character before the cursor (K_VERASE case; line-join detail unverified) | vi/v_txt.c:987 (K_VERASE)
INSERT | ^W (tty werase) | Erase the word before the cursor; at column 0 may drop back to a previously inserted line | vi/v_txt.c:1045 (K_VWERASE)
INSERT | ^U (tty kill) | Erase the input typed on this line: first back to the autoindent, then to the start of the insert; at column 0, back onto the previous inserted line | vi/v_txt.c:1144 (K_VKILL)
INSERT | ^D | Outdent (autoindent); ignored in column 1 or with nothing to erase; literal when not autoindenting or after non-autoindent text (per source comment) | vi/v_txt.c:939 (K_CNTRLD)
INSERT | ^T | Indent by one shiftwidth via txt_dent; only when TXT_CNTRLT is set for the input mode (mode condition not traced) | vi/v_txt.c:1196 (K_CNTRLT)
INSERT | ^ then ^D | Remove the autoindent for this line (sets carat state C_CARATSET); the next line gets it back | vi/v_txt.c:931 (K_CARAT)
INSERT | 0 then ^D | Remove the autoindent for this line (sets carat state C_ZEROSET); the next line does not get it back | vi/v_txt.c:935 (K_ZERO)
INSERT | } or ) | Insert the character; if showmatch is set, briefly shows the matching bracket | vi/v_txt.c:1202 (K_RIGHTBRACE / K_RIGHTPAREN)
INSERT | \ (backslash) | Quote the next erase or kill character so it is inserted literally | vi/v_txt.c:1207 (K_BACKSLASH)
INSERT | ^V / ^Q | Quote the next character (K_VLNEXT sets Q_VNEXT) | vi/v_txt.c:1232 (K_VLNEXT); common/key.c:82-83
INSERT | ^X | Hex entry: the digits become that character at the first non-hex character, or after sizeof(CHAR_T)*2 digits (2 in a narrow build); with no digits the ^X stays | vi/v_txt.c:1250 (K_HEXCHAR), hexcnt check at 654
INSERT | .-only line in ex text input | In :append/:insert/:change, a line containing only "." ends input | ex/ex_txt.c:186-190
INSERT | [count]a/i/o/O/A/I | Count is accepted by these commands; repeat semantics unverified | vi/v_itxt.c (v_ia, v_ii, v_io, v_iO, v_iA, v_iI)
INSERT | ^@ as the first character | Replay the previous insert, and end this one | vi/v_txt.c:539
INSERT | ^C | Interrupt: end the input | vi/v_txt.c:510
INSERT | the cedit and filec keys | On the colon line only: open the command history; complete a file name | vi/v_txt.c:556-574
INSERT | R (replace mode) | Overwrite-mode input (count semantics unverified) | vi/v_itxt.c:387 (v_Replace)
INSERT | r[char] | Replace character(s) under cursor with char (count and <CR> behaviour unverified) | vi/v_replace.c:46 (v_replace)
```

## 3. MOTIONS AND TEXT OBJECTS

The vikeys entries with V_MOVE; operator-pending use is noted in section 1.

Operators are d, c, y, <, >, !, and ~ (when tildeop is set); they take any motion below. Text-object-like forms in nvi are the motion pairs: w/W, e/E, b/B, (, ), {, }, [[, ]], %, and the mark/search motions.

```text
MOTION | [count]^A | ^A search forward for cursor word | vi/v_cmd.c:35 v_searchw (vi/v_search.c:348)
MOTION | [count]^H | ^H move left by characters | vi/v_cmd.c:63 v_left (vi/v_left.c:34)
MOTION | [count]^J | ^J move down by lines | vi/v_cmd.c:69 v_down (vi/v_scroll.c:251)
MOTION | [count]^M | ^M move down by lines (to first non-blank) | vi/v_cmd.c:79 v_cr (vi/v_scroll.c:230)
MOTION | [count]^N | ^N move down by lines | vi/v_cmd.c:83 v_down (vi/v_scroll.c:251)
MOTION | [count]^P | ^P move up by lines | vi/v_cmd.c:89 v_up (vi/v_scroll.c:208)
MOTION | [count]' ' | <space> move right by columns | vi/v_cmd.c:145 v_right (vi/v_right.c:34)
MOTION | [count]$ | $ move to last column | vi/v_cmd.c:159 v_dollar (vi/v_right.c:84)
MOTION | % | % move to match | vi/v_cmd.c:163 v_match (vi/v_match.c:35)
MOTION | '['a-z] | ' move to mark (to first non-blank) | vi/v_cmd.c:171 v_fmark (vi/v_mark.c:73)
MOTION | [count]( | ( move back sentence | vi/v_cmd.c:175 v_sentenceb (vi/v_sentence.c:194)
MOTION | [count]) | ) move forward sentence | vi/v_cmd.c:179 v_sentencef (vi/v_sentence.c:55)
MOTION | [count]+ | + move down by lines (to first non-blank) | vi/v_cmd.c:185 v_down (vi/v_scroll.c:251)
MOTION | [count], | , reverse last F, f, T or t search | vi/v_cmd.c:189 v_chrrepeat (vi/v_ch.c:67)
MOTION | [count]- | - move up by lines (to first non-blank) | vi/v_cmd.c:193 v_up (vi/v_scroll.c:208)
MOTION | /RE[/ offset] | / search forward | vi/v_cmd.c:201 v_searchf (vi/v_search.c:54)
MOTION | 0 | 0 move to first character | vi/v_cmd.c:205 v_zero (vi/v_left.c:261)
MOTION | [count]; | ; repeat last F, f, T or t search | vi/v_cmd.c:231 v_chrepeat (vi/v_ch.c:38)
MOTION | ?RE[? offset] | ? search backward | vi/v_cmd.c:245 v_searchb (vi/v_search.c:42)
MOTION | [count]B | B move back bigword | vi/v_cmd.c:257 v_wordB (vi/v_word.c:386)
MOTION | [count]E | E move to end of bigword | vi/v_cmd.c:269 v_wordE (vi/v_word.c:240)
MOTION | [count]F character | F character in line backward search | vi/v_cmd.c:273 v_chF (vi/v_ch.c:218)
MOTION | [count]G | G move to line | vi/v_cmd.c:277 v_lgoto (vi/v_scroll.c:70)
MOTION | [count]H | H move to count lines from screen top | vi/v_cmd.c:281 v_home (vi/v_scroll.c:107)
MOTION | [count]L | L move to screen bottom | vi/v_cmd.c:295 v_bottom (vi/v_scroll.c:145)
MOTION | M | M move to screen middle | vi/v_cmd.c:299 v_middle (vi/v_scroll.c:124)
MOTION | N | Reverse last search (nvi's own table says "n") | vi/v_cmd.c:303 v_searchN (vi/v_search.c:285)
MOTION | [count]T character | T before character in line backward search | vi/v_cmd.c:327 v_chT (vi/v_ch.c:193)
MOTION | [count]W | W move to next bigword | vi/v_cmd.c:337 v_wordW (vi/v_word.c:80)
MOTION | [[ | [[ move back section | vi/v_cmd.c:353 v_sectionb (vi/v_section.c:172)
MOTION | ]] | ]] move forward section | vi/v_cmd.c:359 v_sectionf (vi/v_section.c:65)
MOTION | ^ | ^ move to first non-blank | vi/v_cmd.c:368 v_first (vi/v_left.c:139)
MOTION | _ | _ move to first non-blank | vi/v_cmd.c:376 v_cfirst (vi/v_left.c:72)
MOTION | `[`a-z] | ` move to mark | vi/v_cmd.c:380 v_bmark (vi/v_mark.c:59)
MOTION | [count]b | b move back word | vi/v_cmd.c:388 v_wordb (vi/v_word.c:398)
MOTION | [count]e | e move to end of word | vi/v_cmd.c:400 v_worde (vi/v_word.c:252)
MOTION | [count]f character | f character in line forward search | vi/v_cmd.c:404 v_chf (vi/v_ch.c:137)
MOTION | [count]h | h move left by columns | vi/v_cmd.c:410 v_left (vi/v_left.c:34)
MOTION | [count]j | j move down by lines | vi/v_cmd.c:418 v_down (vi/v_scroll.c:251)
MOTION | [count]k | k move up by lines | vi/v_cmd.c:422 v_up (vi/v_scroll.c:208)
MOTION | [count]l | l move right by columns | vi/v_cmd.c:426 v_right (vi/v_right.c:34)
MOTION | n | n repeat last search | vi/v_cmd.c:434 v_searchn (vi/v_search.c:310)
MOTION | [count]t character | t before character in line forward search | vi/v_cmd.c:456 v_cht (vi/v_ch.c:106)
MOTION | [count]w | w move to next word | vi/v_cmd.c:470 v_wordw (vi/v_word.c:92)
MOTION | [count]{ | { move back paragraph | vi/v_cmd.c:490 v_paragraphb (vi/v_paragraph.c:205)
MOTION | [count]| | | move to column | vi/v_cmd.c:494 v_ncol (vi/v_left.c:201)
MOTION | [count]} | } move forward paragraph | vi/v_cmd.c:498 v_paragraphf (vi/v_paragraph.c:67)
```

## 4. EX COMMANDS

From the ex/ex_cmd.c table, with nvi's own usage strings. A bracketed ending may be left out (`a[ppend]`); in `[exu]sage` and `[viu]sage` the brackets hold the short form instead, and `[Ee]` means that the capital form opens a new screen. The strings do not always show the shortest form: any prefix is accepted, and the first match in table order wins (`:h`, `:di`, `:mk`, `:rec`, `:res`, `:ver`).

Table order matters: the first matching entry wins for ambiguous abbreviations (see comment at ex/ex_cmd.c:~30). The "!" after a command name means it accepts a force flag.

```text
EX | ^D | scroll lines | ex/ex_cmd.c:53 ex_pr (ex/ex_print.c:80)
EX | [line [,line]] ! command | filter lines through commands or run commands | ex/ex_cmd.c:58 ex_bang (ex/ex_bang.c:50)
EX | [line [,line]] # [count] [l] | display numbered lines | ex/ex_cmd.c:63 ex_number (ex/ex_print.c:62)
EX | [line [,line]] & [cgr] [count] [#lp] | repeat the last subsitution | ex/ex_cmd.c:68 ex_subagain (ex/ex_subst.c:256)
EX | * [buffer] | execute a buffer | ex/ex_cmd.c:73 ex_at (ex/ex_at.c:37)
EX | [line [,line]] <[<...] [count] [flags] | shift lines left | ex/ex_cmd.c:78 ex_shiftl (ex/ex_shift.c:37)
EX | [line] = [flags] | display line number | ex/ex_cmd.c:83 ex_equal (ex/ex_equal.c:31)
EX | [line [,line]] >[>...] [count] [flags] | shift lines right | ex/ex_cmd.c:88 ex_shiftr (ex/ex_shift.c:48)
EX | @ [buffer] | execute a buffer | ex/ex_cmd.c:93 ex_at (ex/ex_at.c:37)
EX | [line] a[ppend][!] | append input to a line | ex/ex_cmd.c:98 ex_append (ex/ex_append.c:39)
EX | ab[brev] [word replace] | specify an input abbreviation | ex/ex_cmd.c:103 ex_abbr (ex/ex_abbrev.c:37)
EX | ar[gs] | display file argument list | ex/ex_cmd.c:108 ex_args (ex/ex_args.c:264)
EX | bg | put a foreground screen into the background | ex/ex_cmd.c:113 ex_bg (ex/ex_screen.c:36)
EX | [line [,line]] c[hange][!] [count] | change lines to input | ex/ex_cmd.c:118 ex_change (ex/ex_append.c:51)
EX | cd[!] [directory] | change the current directory | ex/ex_cmd.c:123 ex_cd (ex/ex_cd.c:37)
EX | chd[ir][!] [directory] | change the current directory | ex/ex_cmd.c:128 ex_cd (ex/ex_cd.c:37)
EX | [line [,line]] co[py] line [flags] | copy lines elsewhere in the file | ex/ex_cmd.c:133 ex_copy (ex/ex_move.c:34)
EX | cs[cope] command [args] | create a set of tags using a cscope command | ex/ex_cmd.c:138 ex_cscope (ex/ex_cscope.c:111)
EX | [line [,line]] d[elete][flags] [buffer] [count] [flags] | delete lines from the file | ex/ex_cmd.c:148 ex_delete (ex/ex_delete.c:33)
EX | display b[uffers] | c[onnections] | s[creens] | t[ags] | display buffers, connections, screens or tags | ex/ex_cmd.c:153 ex_display (ex/ex_display.c:40)
EX | [Ee][dit][!] [+cmd] [file] | begin editing another file | ex/ex_cmd.c:158 ex_edit (ex/ex_edit.c:49)
EX | [Ee]x[!] [+cmd] [file] | begin editing another file | ex/ex_cmd.c:163 ex_edit (ex/ex_edit.c:49)
EX | [exu]sage [command] | display ex command usage statement | ex/ex_cmd.c:168 ex_usage (ex/ex_usage.c:58)
EX | f[ile] [name] | display (and optionally set) file name | ex/ex_cmd.c:173 ex_file (ex/ex_file.c:35)
EX | [Ff]g [file] | bring a backgrounded screen into the foreground | ex/ex_cmd.c:178 ex_fg (ex/ex_screen.c:48)
EX | [line [,line]] g[lobal][!] [;/]RE[;/] [commands] | execute a global command on lines matching an RE | ex/ex_cmd.c:183 ex_global (ex/ex_global.c:41)
EX | he[lp] | display help statement | ex/ex_cmd.c:188 ex_help (ex/ex_usage.c:37)
EX | [line] i[nsert][!] | insert input before a line | ex/ex_cmd.c:193 ex_insert (ex/ex_append.c:64)
EX | [line [,line]] j[oin][!] [count] [flags] | join lines into a single line | ex/ex_cmd.c:198 ex_join (ex/ex_join.c:35)
EX | [line] k key | mark a line position | ex/ex_cmd.c:203 ex_mark (ex/ex_mark.c:34)
EX | [line [,line]] l[ist] [count] [#] | display lines in an unambiguous form | ex/ex_cmd.c:208 ex_list (ex/ex_print.c:44)
EX | [line [,line]] m[ove] line | move lines elsewhere in the file | ex/ex_cmd.c:213 ex_move (ex/ex_move.c:87)
EX | [line] ma[rk] key | mark a line position | ex/ex_cmd.c:218 ex_mark (ex/ex_mark.c:34)
EX | map[!] [keys replace] | map input or commands to one or more keys | ex/ex_cmd.c:223 ex_map (ex/ex_map.c:45)
EX | mkexrc[!] file | write a .exrc file | ex/ex_cmd.c:228 ex_mkexrc (ex/ex_mkexrc.c:40)
EX | [Nn][ext][!] [+cmd] [file ...] | edit (and optionally specify) the next file | ex/ex_cmd.c:233 ex_next (ex/ex_args.c:45)
EX | [line [,line]] nu[mber] [count] [l] | change display to number lines | ex/ex_cmd.c:238 ex_number (ex/ex_print.c:62)
EX | [line] o[pen] [/RE/] [flags] | enter "open" mode (not implemented) | ex/ex_cmd.c:243 ex_open (ex/ex_open.c:33)
EX | [line [,line]] p[rint] [count] [#l] | display lines | ex/ex_cmd.c:248 ex_pr (ex/ex_print.c:80)
EX | pe[rl] cmd | run the perl interpreter with the command | ex/ex_cmd.c:253 ex_perl (ex/ex_perl.c:44)
EX | perld[o] cmd | run the perl interpreter with the command, on each line | ex/ex_cmd.c:259 ex_perl (ex/ex_perl.c:44)
EX | pre[serve] | preserve an edit session for recovery | ex/ex_cmd.c:265 ex_preserve (ex/ex_preserve.c:34)
EX | [Pp]rev[ious][!] | edit the previous file in the file argument list | ex/ex_cmd.c:270 ex_prev (ex/ex_args.c:177)
EX | [line] pu[t] [buffer] | append a cut buffer to the line | ex/ex_cmd.c:275 ex_put (ex/ex_put.c:34)
EX | q[uit][!] | exit ex/vi | ex/ex_cmd.c:281 ex_quit (ex/ex_quit.c:32)
EX | [line] r[ead] [!cmd | [file]] | append input from a command or file to the line | ex/ex_cmd.c:286 ex_read (ex/ex_read.c:43)
EX | recover[!] file | recover a saved file | ex/ex_cmd.c:291 ex_recover (ex/ex_preserve.c:68)
EX | resize [+-]rows | grow or shrink the current screen | ex/ex_cmd.c:296 ex_resize (ex/ex_screen.c:72)
EX | rew[ind][!] | re-edit all the files in the file argument list | ex/ex_cmd.c:301 ex_rew (ex/ex_args.c:226)
EX | [line [,line]] s [[/;]RE[/;]repl[/;] [cgr] [count] [#lp]] | substitute on lines matching an RE | ex/ex_cmd.c:311 ex_s (ex/ex_subst.c:51)
EX | sc[ript][!] [file] | run a shell in a screen | ex/ex_cmd.c:316 ex_script (ex/ex_script.c:63)
EX | se[t] [option[=[value]]...] [nooption ...] [option? ...] [all] | set options (use ":set all" to see all options) | ex/ex_cmd.c:321 ex_set (ex/ex_set.c:32)
EX | sh[ell] | suspend editing and run a shell | ex/ex_cmd.c:326 ex_shell (ex/ex_shell.c:41)
EX | so[urce] file | read a file of ex commands | ex/ex_cmd.c:331 ex_source (ex/ex_source.c:38)
EX | st[op][!] | suspend the edit session | ex/ex_cmd.c:336 ex_stop (ex/ex_stop.c:36)
EX | su[spend][!] | suspend the edit session | ex/ex_cmd.c:341 ex_stop (ex/ex_stop.c:36)
EX | [line [,line]] t line [flags] | copy lines elsewhere in the file | ex/ex_cmd.c:346 ex_copy (ex/ex_move.c:34)
EX | [Tt]a[g][!] [string] | edit the file containing the tag | ex/ex_cmd.c:351 ex_tag_push (ex/ex_tag.c:98)
EX | tagn[ext][!] | move to the next tag | ex/ex_cmd.c:356 ex_tag_next (ex/ex_tag.c:149)
EX | tagp[op][!] [number | file] | return to the previous group of tags | ex/ex_cmd.c:361 ex_tag_pop (ex/ex_tag.c:318)
EX | tagpr[ev][!] | move to the previous tag | ex/ex_cmd.c:366 ex_tag_prev (ex/ex_tag.c:189)
EX | tagt[op][!] | discard all tags | ex/ex_cmd.c:371 ex_tag_top (ex/ex_tag.c:399)
EX | tc[l] cmd | run the tcl interpreter with the command | ex/ex_cmd.c:376 ex_tcl (ex/ex_tcl.c:41)
EX | u[ndo] | undo the most recent change | ex/ex_cmd.c:382 ex_undo (ex/ex_undo.c:33)
EX | una[bbrev] word | delete an abbreviation | ex/ex_cmd.c:387 ex_unabbr (ex/ex_abbrev.c:101)
EX | unm[ap][!] word | delete an input or command map | ex/ex_cmd.c:392 ex_unmap (ex/ex_map.c:108)
EX | [line [,line]] v [;/]RE[;/] [commands] | execute a global command on lines NOT matching an RE | ex/ex_cmd.c:397 ex_v (ex/ex_global.c:54)
EX | version | display the program version information | ex/ex_cmd.c:402 ex_version (ex/ex_version.c:33)
EX | [line] vi[sual] [-|.|+|^] [window_size] [flags] | enter visual (vi) mode from ex mode | ex/ex_cmd.c:407 ex_visual (ex/ex_visual.c:37)
EX | [Vv]i[sual][!] [+cmd] [file] | edit another file (from vi mode only) | ex/ex_cmd.c:412 ex_edit (ex/ex_edit.c:49)
EX | [viu]sage [key] | display vi key usage statement | ex/ex_cmd.c:417 ex_viusage (ex/ex_usage.c:139)
EX | vs[plit] [+cmd] [file] | split the current screen vertically | ex/ex_cmd.c:422 ex_edit (ex/ex_edit.c:49)
EX | [line [,line]] w[rite][!] [ !cmd | [>>] [file]] | write the file | ex/ex_cmd.c:427 ex_write (ex/ex_write.c:88)
EX | [line [,line]] wn[!] [>>] [file] | write the file and switch to the next file | ex/ex_cmd.c:432 ex_wn (ex/ex_write.c:42)
EX | [line [,line]] wq[!] [>>] [file] | write the file and exit | ex/ex_cmd.c:437 ex_wq (ex/ex_write.c:62)
EX | [line [,line]] x[it][!] [file] | exit | ex/ex_cmd.c:442 ex_xit (ex/ex_write.c:101)
EX | [line [,line]] ya[nk] [buffer] [count] | copy lines to a cut buffer | ex/ex_cmd.c:447 ex_yank (ex/ex_yank.c:32)
EX | [line] z [-|.|+|^|=] [count] [flags] | display different screens of the file | ex/ex_cmd.c:452 ex_z (ex/ex_z.c:34)
EX | [line [,line]] ~ [cgr] [count] [#lp] | replace previous RE with previous replacement string, | ex/ex_cmd.c:457 ex_subtilde (ex/ex_subst.c:279)
EX | [range] s/RE/repl/[cgr] [count] [#lp] | Substitute; flags: c confirm, g all matches per line, r use last RE, # number, l list, p print; count = lines from range end | ex/ex_subst.c:396-454 (flag parser)
EX | s flag: g (toggles) | Global flag; each g inverts g_suffix. Without edcompatible it starts at 0 for every substitute, so & does not keep an earlier g; with edcompatible it is kept until a new RE is given | ex/ex_subst.c:445
EX | s flag: c (toggles) | Confirm flag toggles c_suffix (which starts at 0 as g_suffix does); prompts per match when set | ex/ex_subst.c:436
EX | s replacement: ~ and % | ~ inserts the previous replacement; a replacement of % alone is the previous one | ex/ex_subst.c
EX | s replacement: ^V<CR> | Splits the line | ex/ex_subst.c
EX | s flag: r | With the last search pattern when no pattern given; error if no previous RE | ex/ex_subst.c:454 (EXM_NOPREVRE)
EX | s replacement: & | Matched text (\& gives a literal &) | ex/ex_subst.c:1387-1398
EX | s replacement: \0 .. \9 | Sub-expression / whole match references | ex/ex_subst.c:1405-1406
EX | s replacement: \u \l \U \L \e \E | Case conversion for next char (u,l) or until \e/\E (U,L) | ex/ex_subst.c:1415-1432
EX | s pattern: \< \> | Word start / word end anchors in the pattern | ex/ex_subst.c:1044-1048
EX | & (ex) | Repeat last :s with same pattern and replacement | ex/ex_subst.c:ex_subagain (table entry "&")
EX | ~ (ex) | Repeat last :s using last RE with previous replacement string | ex/ex_cmd.c:457 (table entry "~")
EX | [range] g/RE/cmds and g!/RE/cmds | Run cmds on each line matching RE; ! form = v; the pattern delimiter is the first non-blank non-alnum char; empty pattern reuses last RE; default cmd is p | ex/ex_global.c:ex_g_setup (lines 60-160)
EX | [range] v/RE/cmds | Run cmds on each line NOT matching RE | ex/ex_cmd.c:397 (table "v")
EX | [range] (bare) address forms | Addresses: N (line number), . (current), $ (last), % (whole file), 'x (mark), /RE/ and ?RE? (search), + and - offsets, ; and , separators | ex/ex.c:1640-1960 (address parser)
EX | !cmd with range | Filter lines through shell command; without range, run command only | ex/ex_cmd.c:58 (table "!")
EX | @buffer / *buffer | Execute a cut buffer as ex commands (* is same as @) | ex/ex_cmd.c:73 and 93 (table "*" and "@")
EX | ex :visual / :vi | Enter vi mode from ex mode | ex/ex_visual.c; ex/ex_cmd.c table "visual"
EX | ex :Q (vi) - Q key | Switch to ex mode from vi; error if screen does not support it | vi/v_ex.c:59 (v_exmode); message 207
EX | ex :open | Table entry exists but its help says "not implemented" | ex/ex_cmd.c:243 (ex_open)
```

## 5. OPTIONS (:set)

Types: BOOL (OPT_0BOOL off / OPT_1BOOL on by default), NUM, STR.

Source: common/options.c optlist (line numbers below) and opts_init for defaults. Abbreviations come from the table in common/options.c (second list). Descriptions are given only where the code was read ("traced"); other options say "unverified" and list the files that reference them (grep of O_ names).

```text
OPTION | altwerase (abbr: -) | BOOL, default off; unverified; consumer: vi/v_txt.c, vi/v_itxt.c | common/options.c:54
OPTION | autoindent (abbr: ai) | BOOL, default off; new lines inherit indent (vi/v_txt.c, ex/ex_append.c consumers; not traced in detail) | common/options.c:56
OPTION | autoprint (abbr: ap) | BOOL, default on; unverified; consumer: ex/ex.c | common/options.c:58
OPTION | autowrite (abbr: aw) | BOOL, default off; unverified; consumer: ex/ex_bang.c, common/exf.c | common/options.c:60
OPTION | backup (abbr: -) | STR, default (empty); unverified; consumer: common/exf.c | common/options.c:62
OPTION | beautify (abbr: bf) | BOOL, default off; unverified; consumer: vi/v_itxt.c, ex/ex.c, ex/ex_append.c | common/options.c:64
OPTION | cdpath (abbr: -) | STR, default :; unverified; consumer: ex/ex_cd.c | common/options.c:66
OPTION | cedit (abbr: -) | STR, default (empty); unverified; consumer: vi/v_txt.c, vi/v_ex.c | common/options.c:68
OPTION | columns (abbr: co) | NUM, default terminal (not saved); unverified; consumer: vi/vi.c, ex/ex_util.c, common/main.c | common/options.c:70
OPTION | combined (abbr: -) | BOOL, default off; cannot be turned on (OPT_NOSET); unverified; no consumer found by grep | common/options.c:72
OPTION | comment (abbr: -) | BOOL, default off; unverified; consumer: common/exf.c | common/options.c:74
OPTION | directory (abbr: dir) | STR, default $TMPDIR or _PATH_TMP; where temporary files go; consumer: common/exf.c:197 | common/options.c:76
OPTION | edcompatible (abbr: ed) | BOOL, default off; unverified; consumer: ex/ex_subst.c | common/options.c:78
OPTION | escapetime (abbr: -) | NUM, default 1; unverified; consumer: common/key.c | common/options.c:80
OPTION | errorbells (abbr: eb) | BOOL, default off; unverified; no consumer found by grep | common/options.c:82
OPTION | exrc (abbr: ex) | BOOL, default off; unverified; consumer: ex/ex_init.c | common/options.c:84
OPTION | extended (abbr: -) | BOOL, default off; extended RE syntax (REG_EXTENDED in ex/ex_subst.c:re_compile) | common/options.c:86
OPTION | filec (abbr: -) | STR, default (empty); unverified; consumer: vi/v_txt.c | common/options.c:88
OPTION | fileencoding (abbr: fe) | STR, default unverified (no initializer found in opts_init); unverified; consumer: common/conv.c | common/options.c:90
OPTION | flash (abbr: -) | BOOL, default on; unverified; consumer: cl/cl_funcs.c:240 | common/options.c:92
OPTION | hardtabs (abbr: ht) | NUM, default 0; unverified; no consumer found by grep | common/options.c:94
OPTION | iclower (abbr: -) | BOOL, default off; ex/ex_subst.c:re_compile jumps to iclower path (exact rule unverified) | common/options.c:96
OPTION | ignorecase (abbr: ic) | BOOL, default off; ignore case in :s and searches (REG_ICASE in ex/ex_subst.c:re_compile) | common/options.c:98
OPTION | inputencoding (abbr: ie) | STR, default unverified (no initializer found in opts_init); unverified; consumer: common/conv.c | common/options.c:100
OPTION | keytime (abbr: -) | NUM, default 6; unverified; consumer: common/key.c | common/options.c:102
OPTION | leftright (abbr: -) | BOOL, default off; unverified; consumer: vi/vs_refresh.c, vi/v_txt.c, vi/vs_relative.c, vi/vs_line.c, vi/vs_smap.c | common/options.c:104
OPTION | lines (abbr: li) | NUM, default terminal (not saved); unverified; consumer: vi/vi.c, ex/ex_util.c, common/main.c, common/options.c, common/options_f.c | common/options.c:106
OPTION | lisp (abbr: -) | BOOL, default off; set by -l (common/main.c:238) | common/options.c:112
OPTION | list (abbr: -) | BOOL, default off; unverified; consumer: vi/vs_relative.c, vi/vs_line.c, ex/ex_print.c | common/options.c:114
OPTION | lock (abbr: -) | BOOL, default on; unverified; consumer: common/exf.c (as O_LOCKFILES) | common/options.c:120
OPTION | magic (abbr: -) | BOOL, default on; pattern metacharacter default (ex/ex_subst.c; partially traced) | common/options.c:122
OPTION | matchtime (abbr: -) | NUM, default 7; unverified; consumer: vi/v_txt.c | common/options.c:124
OPTION | mesg (abbr: -) | BOOL, default on; unverified; consumer: cl/cl_term.c:273 | common/options.c:126
OPTION | modeline (abbr: modelines) | BOOL, default off; cannot be turned on (OPT_NOSET); unverified; no consumer found by grep | common/options.c:135
OPTION | msgcat (abbr: -) | STR, default _PATH_MSGCAT; unverified; no consumer found by grep | common/options.c:137
OPTION | noprint (abbr: -) | STR, default (empty); unverified; consumer: common/key.c | common/options.c:139
OPTION | number (abbr: nu) | BOOL, default off; unverified; consumer: vi/vs_refresh.c, vi/vs_relative.c, vi/vs_line.c, ex/ex_txt.c, ex/ex.c, ex/ex_print.c | common/options.c:141
OPTION | octal (abbr: -) | BOOL, default off; unverified; consumer: common/key.c | common/options.c:143
OPTION | open (abbr: -) | BOOL, default on; unverified; consumer: ex/ex_visual.c, ex/ex_open.c | common/options.c:145
OPTION | optimize (abbr: opt) | BOOL, default on; unverified; no consumer found by grep | common/options.c:147
OPTION | paragraphs (abbr: para) | STR, default IPLPPPQPP LIpplpipbp; unverified; consumer: vi/v_init.c | common/options.c:149
OPTION | path (abbr: -) | STR, default (empty); unverified; consumer: common/exf.c | common/options.c:151
OPTION | print (abbr: -) | STR, default (empty); unverified; consumer: common/key.c | common/options.c:153
OPTION | prompt (abbr: -) | BOOL, default on; unverified; consumer: ex/ex.c | common/options.c:155
OPTION | readonly (abbr: ro) | BOOL, default off; set by -R (common/main.c:242) | common/options.c:157
OPTION | recdir (abbr: -) | STR, default $GOTERM_ORACLE_PRESERVE or _PATH_PRESERVE; unverified; consumer: common/recover.c, common/vi_db.c | common/options.c:159
OPTION | redraw (abbr: re) | BOOL, default off; unverified; no consumer found by grep | common/options.c:161
OPTION | remap (abbr: -) | BOOL, default on; unverified; consumer: common/key.c | common/options.c:163
OPTION | report (abbr: -) | NUM, default 5; unverified; consumer: common/msg.c | common/options.c:165
OPTION | ruler (abbr: -) | BOOL, default off; unverified; consumer: vi/vs_refresh.c | common/options.c:167
OPTION | scroll (abbr: scr) | NUM, default (lines-1)/2 from screen size; unverified; consumer: ex/ex_z.c, ex/ex.c | common/options.c:169
OPTION | searchincr (abbr: -) | BOOL, default off; unverified; consumer: vi/v_search.c | common/options.c:171
OPTION | sections (abbr: sect) | STR, default NHSHH HUnhsh; unverified; consumer: vi/v_section.c, vi/v_init.c | common/options.c:173
OPTION | secure (abbr: -) | BOOL, default off; set by -S (common/main.c:244); consumers in ex/ex_argv.c, ex_read.c, ex_write.c | common/options.c:175
OPTION | shell (abbr: sh) | STR, default $SHELL or _PATH_BSHELL; unverified; consumer: ex/ex_shell.c, ex/ex_script.c, ex/ex_argv.c, ex/ex_filter.c | common/options.c:177
OPTION | shellmeta (abbr: -) | STR, default ~{[*?$`'"\; unverified; consumer: vi/v_txt.c, ex/ex_argv.c | common/options.c:179
OPTION | shiftwidth (abbr: sw) | NUM, default 8; unverified; consumer: vi/v_txt.c, ex/ex_txt.c, ex/ex_shift.c | common/options.c:181
OPTION | showmatch (abbr: sm) | BOOL, default off; set by -l (common/main.c:239); used in vi/v_itxt.c | common/options.c:183
OPTION | showmode (abbr: smd) | BOOL, default off; unverified; consumer: vi/vs_refresh.c | common/options.c:185
OPTION | sidescroll (abbr: -) | NUM, default 16; unverified; consumer: vi/vs_refresh.c | common/options.c:187
OPTION | slowopen (abbr: slow) | BOOL, default off; unverified; no consumer found by grep | common/options.c:189
OPTION | sourceany (abbr: -) | BOOL, default off; cannot be turned on (OPT_NOSET); unverified; no consumer found by grep | common/options.c:198
OPTION | tabstop (abbr: ts) | NUM, default 8; unverified; consumer: vi/v_txt.c, ex/ex_txt.c, ex/ex_print.c, ex/ex_shift.c | common/options.c:200
OPTION | taglength (abbr: tl) | NUM, default 0; unverified; consumer: ex/ex_tag.c | common/options.c:202
OPTION | tags (abbr: tag) | STR, default _PATH_TAGS; unverified; consumer: ex/ex_init.c:124 | common/options.c:204
OPTION | term (abbr: tty,ttytype) | STR, default $TERM; unverified; consumer: cl/cl_screen.c:204, cl/cl_term.c:265 | common/options.c:210
OPTION | terse (abbr: -) | BOOL, default off; unverified; no consumer found by grep | common/options.c:212
OPTION | tildeop (abbr: -) | BOOL, default off; unverified; consumer: vi/vi.c, ex/ex_usage.c | common/options.c:214
OPTION | timeout (abbr: to) | BOOL, default on; unverified; consumer: common/key.c | common/options.c:216
OPTION | ttywerase (abbr: -) | BOOL, default off; unverified; consumer: vi/v_txt.c, vi/v_itxt.c | common/options.c:218
OPTION | verbose (abbr: -) | BOOL, default off; unverified; consumer: common/msg.c | common/options.c:220
OPTION | w1200 (abbr: -) | NUM, default unverified (no initializer found in opts_init); unverified; no consumer found by grep | common/options.c:222
OPTION | w300 (abbr: -) | NUM, default unverified (no initializer found in opts_init); unverified; no consumer found by grep | common/options.c:224
OPTION | w9600 (abbr: -) | NUM, default unverified (no initializer found in opts_init); unverified; no consumer found by grep | common/options.c:226
OPTION | warn (abbr: -) | BOOL, default on; unverified; consumer: ex/ex_bang.c | common/options.c:228
OPTION | window (abbr: w,wi) | NUM, default from baud rate (8/16) or lines-1; unverified; consumer: vi/vi.c, vi/v_z.c, vi/v_scroll.c, vi/vs_split.c, ex/ex_z.c, common/main.c, common/options_f.c | common/options.c:230
OPTION | windowname (abbr: -) | BOOL, default off; unverified; consumer: cl/cl_term.c:276 | common/options.c:232
OPTION | wraplen (abbr: wl) | NUM, default 0; unverified; consumer: vi/v_txt.c, vi/v_itxt.c | common/options.c:234
OPTION | wrapmargin (abbr: wm) | NUM, default 0; unverified; consumer: vi/v_txt.c, vi/v_itxt.c | common/options.c:236
OPTION | wrapscan (abbr: ws) | BOOL, default on; searches wrap around the file ends (common/search.c) | common/options.c:238
OPTION | writeany (abbr: wa) | BOOL, default off; unverified; consumer: common/exf.c | common/options.c:240
```

## 6. MAPS AND ABBREVIATIONS

Command maps (:map) apply in normal/command mode; input maps (:map!) apply in insert/ex-text mode. Source: ex/ex_map.c, ex/ex_abbrev.c, common/seq.c.

```text
MAP | :map lhs rhs | Define command-mode map from lhs keys to rhs keys | ex/ex_map.c:44 (ex_map), SEQ_COMMAND
MAP | :map! lhs rhs | Define input-mode map (insert/replace/ex text input) | ex/ex_map.c:44 (ex_map), SEQ_INPUT (stype when E_C_FORCE)
MAP | :map (no args) | List command maps; :map! (no args) lists input maps; message 133/132 if none | ex/ex_map.c:54-56
MAP | :map #N rhs | Map function key #N to rhs; N is one or more digits ("#1x" is not a function key) | ex/ex_map.c:72-82 (SEQ_FUNCMAP)
MAP | Command map of : ESC or NL | Refused: "The X character may not be remapped" in command mode | ex/ex_map.c:87-93 (K_COLON, K_ESCAPE, K_NL)
MAP | :unmap lhs / :unmap! lhs | Delete a command or input map; ! flag selects input map | ex/ex_map.c:105-112 (ex_unmap), ex/ex_cmd.c table "unmap"
MAP | :abbreviate lhs rhs | Define input-mode abbreviation (SEQ_ABBREV; expansion trigger per ex_abbrev.c comment, expansion code unverified) | ex/ex_abbrev.c (ex_abbr)
MAP | :abbreviate (no args) | List abbreviations; message 105 if none | ex/ex_abbrev.c:44-45
MAP | abbrev lhs must end in word char | Error 106 if lhs ends in non-word char | ex/ex_abbrev.c:66-69 (msg 106)
MAP | abbrev lhs has blanks | Error 107 if lhs has tab or space | ex/ex_abbrev.c:72-75 (msg 107)
MAP | abbrev lhs mixes word and non-word | Error 108 (except last char may differ) | ex/ex_abbrev.c:77-84 (msg 108)
MAP | :unabbreviate lhs | Delete an abbreviation | ex/ex_cmd.c table "unabbreviate"; ex/ex_abbrev.c ex_unabbr
MAP | map rhs / lhs recursion | Recursive mapping controlled by remap option (usage not traced; unverified) | common/key.c (O_REMAP)
MAP | key notation in :map | The lhs and rhs are the characters themselves, typed with ^V where needed. There are no key names such as <C-k>; only #N is special | ex/ex_map.c
MAP | built-in terminal maps | The arrow keys, Home, End, Insert, Delete, Page Up and Page Down are maps made at startup | cl/cl_term.c:47-73
```

## 7. MODES AND STARTUP

Source: common/main.c (getopt at line ~106), ex/ex_cmd.c, vi/v_ex.c, vi/v_cmd.c.

```text
MODE | nvi -c cmd | Run ex command cmd at startup (only one -c allowed) | common/main.c:111-122
MODE | nvi -e | Start in ex mode | common/main.c:139-141
MODE | nvi -v | Start in vi mode | common/main.c:186-189
MODE | nvi -F | Prints "-F option no longer supported." and starts normally | common/main.c:143-146
MODE | nvi -l | Sets lisp and showmatch options (argv translation) | common/main.c:147-149; main.c:238-239
MODE | nvi -R | Read-only: sets readonly option | common/main.c:150-152; main.c:242
MODE | nvi -r | Recover mode flag; error if combined with -t | common/main.c:153-160
MODE | nvi -S | Sets the secure option: shell access is refused (:!, :shell, :script, :stop, :suspend, :perl, :tcl, :r !, :w !, the ! operator and ^Z); :w file still works | common/main.c:161-163; main.c:244
MODE | nvi -s | Ex only (in vi: "-s option is only applicable to ex."): skips the startup files, and turns autoprint, prompt, verbose and warn off | common/main.c:164-166, 206, 260-271
MODE | nvi -t tag | Tag file argument; error if combined with -r or repeated | common/main.c:172-185
MODE | nvi -w size | Sets the window option | common/main.c:190-192, 249-258
MODE | nvi -T / -D (DEBUG builds only) | Trace / debug flags; not in normal build | common/main.c:124-138, 168-171 (#ifdef DEBUG/TRACE)
MODE | nvi + | Start at last line (converted to -c$) | common/main.c:434-450
MODE | nvi +cmd | Start with ex command cmd (converted to -ccmd) | common/main.c:444-450
MODE | nvi - | Converted to -s (see there; so an error in vi) | common/main.c:434-450
MODE | nvi -- | Stops the +/- conversion loop; a later +foo is a file name | common/main.c:434-450
MODE | program name ex / nex | Start in ex mode | common/main.c:80-86
MODE | program name view / nview | Read-only, as -R | common/main.c:80-86
MODE | startup files | /etc/vi.exrc; then $NEXINIT, else $EXINIT, else $HOME/.nexrc or .exrc; then ./.nexrc or ./.exrc if exrc is set | ex/ex_init.c:137-245
MODE | Q (vi normal) | Switch to ex mode; errors (message 207) if screen does not support ex | vi/v_ex.c:v_exmode, vi/v_cmd.c:"Q" entry
MODE | ^\ (vi normal) | Switch to ex mode | vi/v_cmd.c table entry (v_exmode)
MODE | :vi / :visual (ex) | Switch from ex to vi mode | ex/ex_cmd.c table "visual"; ex/ex_visual.c
MODE | :ex / :edit | Edit another file; :ex is the same command as :edit and does not change mode | ex/ex_cmd.c table "ex", "edit"
MODE | ^Z / :stop / :suspend / :shell | Suspend the editor; shell escape (E_SECURE commands) | vi/v_cmd.c:123 (^Z); ex/ex_cmd.c:326, 336, 341 (shell, stop, suspend)
MODE | ^^ (vi normal) | Switch to previous file (alternate) | vi/v_cmd.c table entry v_switch
MODE | ^W (vi normal) | Move to next screen (window) | vi/v_cmd.c table entry v_screen
MODE | ^] / :tag / :tagnext / :tagpop / :tagprev / :tagtop | Tag navigation (ctags file) | vi/v_cmd.c "^]"; ex/ex_cmd.c tag entries
MODE | ZZ (vi normal) | Save if modified and exit | vi/v_zexit.c:v_zexit
MODE | :xit / :wq / :wn / :quit | Exit commands with write variants | ex/ex_cmd.c table
MODE | :recover / :preserve | Recovery file commands | ex/ex_cmd.c table
```

## 8. SEARCH AND REPLACEMENT SYNTAX

Regex engine: BSD regex under regex/ (POSIX BRE by default; REG_EXTENDED with the extended option). Search in common/search.c; :s compiles in ex/ex_subst.c:re_compile (lines ~880-910).

```text
SEARCH | /RE[/offset] | Search forward; offset may be line offset; wraps per wrapscan | vi/v_search.c:v_searchf; common/search.c:152
SEARCH | ?RE[?offset] | Search backward | vi/v_search.c:v_searchb
SEARCH | n | Repeat last search in same direction | vi/v_search.c:v_searchn
SEARCH | N | Repeat last search in reverse direction | vi/v_search.c:v_searchN
SEARCH | ^A | Search forward for word under cursor (keyword search) | vi/v_search.c:v_searchw
SEARCH | wrapscan option | Searches wrap around end/start of file | common/search.c:152, 295 (O_WRAPSCAN)
SEARCH | ignorecase option | Case-insensitive search via REG_ICASE | ex/ex_subst.c:re_compile; common/search.c
SEARCH | searchincr option | Incremental search option (behaviour unverified; consumer vi/v_search.c) | vi/v_search.c (O_SEARCHINCR)
SEARCH | extended option | Use ERE syntax (REG_EXTENDED) | ex/ex_subst.c:re_compile
SEARCH | magic / nomagic | Controls metachar meanings for . [ * ~ in patterns and replacement | ex/ex_subst.c:1040-1148 (pattern pre-scan); unverified in full
SEARCH | \< \> | Word start and end anchors (converted to regex word markers) | ex/ex_subst.c:1044-1048, 1106-1111
SEARCH | \ before delimiter in :g pattern | Backslash before the delimiter is skipped so the delimiter is part of the pattern | ex/ex_global.c:ex_g_setup (pattern scan loop)
SEARCH | empty pattern | Reuses last search RE; error if none (EXM_NOPREVRE) | ex/ex_global.c:ex_g_setup; ex/ex_subst.c
```
