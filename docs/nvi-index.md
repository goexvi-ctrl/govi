# Index to `nvi.md` (the Vi/Ex Reference Manual)

`nvi.md` is the reference manual of nvi (Keith Bostic, "Vi/Ex Reference
Manual"), converted from its source, `docs/vi.ref` in the nvi tree, by
`scripts/nvi-manual.py`. Use this index to jump straight to the description of a
command, option, or feature when implementing or verifying parity. Line numbers
are 1-based into `nvi.md`; the manual also has an index of its own at the end,
with links.

## Top-level sections

| # | Section | Line |
|---|---|---|
| 1 | Description | 79 |
| 2 | Additional Features in Nex/Nvi | 113 |
| 3 | Startup Information | 213 |
| 4 | Recovery | 267 |
| 5 | Sizing the Screen | 335 |
| 6 | Character Display | 359 |
| 7 | Multiple Screens | 379 |
| 8 | Tags, Tag Stacks, and Cscope | 426 |
| 9 | Regular Expressions and Replacement Strings | 554 |
| 10 | Scripting Languages | 615 |
| 11 | General Editor Description | 710 |
| 12 | Vi Description | 871 |
| 13 | Vi Commands | 1068 |
| 14 | Vi Text Input Commands | 2426 |
| 15 | Ex Addressing | 2533 |
| 16 | Ex Description | 2621 |
| 17 | Ex Commands | 2692 |
| 18 | Set Options | 3616 |
| 19 | Index | 4324 |

### Section 2 — additional nex/nvi features

| Feature | Line |
|---|---|
| 8-bit clean data, large lines, files | 119 |
| Background and foreground screens | 126 |
| Command Editing (cedit) | 132 |
| Displays | 138 |
| Extended Regular Expressions | 143 |
| File Name Completion | 148 |
| Infinite undo | 154 |
| Left-right scrolling | 160 |
| Message Catalogs | 165 |
| Incrementing numbers | 171 |
| Previous file | 175 |
| Scripting languages | 179 |
| Split screens | 186 |
| Tag stacks | 194 |
| Usage information | 203 |
| Word search | 209 |

### Section 11 — general editor terms

| Term | Line |
|---|---|
| `<interrupt>` | 751 |
| `<literal-next>` | 756 |
| current pathname | 763 |
| alternate pathname | 770 |
| buffer | 778 |
| unnamed buffer | 841 |
| whitespace | 855 |
| `<carriage-return>` | 859 |
| `<newline>` | 865 |

### Section 12 — vi concepts

| Concept | Line |
|---|---|
| previous context | 950 |
| motion | 957 |
| count | 1001 |
| word | 1011 |
| bigword | 1026 |
| paragraph | 1035 |
| section | 1046 |
| sentence | 1054 |

## Section 13 — Vi commands

| Command | Line |
|---|---|
| `^A` (word search fwd) | 1075 |
| `^B` (page back) | 1092 |
| `^D` (scroll down) | 1104 |
| `^E` (scroll line down) | 1117 |
| `^F` (page forward) | 1129 |
| `^G` (file info) | 1141 |
| `^H` / `h` (left) | 1153 / 1155 |
| `^J` / `^N` / `j` (down) | 1170 / 1172 / 1174 |
| `^L` / `^R` (repaint) | 1187 / 1189 |
| `^M` / `+` (next line) | 1197 / 1201 |
| `^P` / `k` (up) | 1213 / 1215 |
| `^T` (tag pop) | 1227 |
| `^U` (scroll up) | 1236 |
| `^W` (switch screen) | 1249 |
| `^Y` (scroll line up) | 1258 |
| `^Z` (suspend) | 1269 |
| `<escape>` | 1280 |
| `^]` (tag push) | 1293 |
| `^^` (alternate file) | 1309 |
| `<space>` / `l` (right) | 1323 / 1325 |
| `!` (filter) | 1344 |
| `#` (increment number) | 1378 |
| `$` (eol) | 1405 |
| `%` (match) | 1426 |
| `&` (repeat subst) | 1448 |
| `'` / `` ` `` (mark motions) | 1460 / 1462 |
| `(` (sentence back) | 1492 |
| `)` (sentence fwd) | 1509 |
| `,` (reverse f/F/t/T) | 1526 |
| `-` (prev line) | 1541 |
| `.` (repeat) | 1556 |
| `/` `?` `N` (search) | 1572 / 1576 / 1580 |
| `n` (repeat search) | 1582 |
| `0` (first column) | 1631 |
| `:` (ex command) | 1646 |
| `;` (repeat f/F/t/T) | 1671 |
| `<` (shift left) | 1688 |
| `>` (shift right) | 1692 |
| `@` (execute buffer) | 1707 |
| `A` (append eol) | 1725 |
| `B` (back bigword) | 1736 |
| `C` (change to eol) | 1753 |
| `D` (delete to eol) | 1764 |
| `E` (end bigword) | 1775 |
| `F` (find back) | 1792 |
| `G` (goto line) | 1803 |
| `H` (home) | 1815 |
| `I` (insert at first nonblank) | 1827 |
| `J` (join) | 1836 |
| `L` (last screen line) | 1855 |
| `M` (middle) | 1867 |
| `O` (open above) | 1881 |
| `P` (put before) | 1894 |
| `Q` (to ex mode) | 1906 |
| `R` (replace mode) | 1914 |
| `S` (substitute line) | 1927 |
| `T` (till back) | 1936 |
| `U` (restore line) | 1948 |
| `W` (fwd bigword) | 1956 |
| `X` (delete back) | 1972 |
| `Y` (yank line) | 1985 |
| `ZZ` (save-quit) | 1993 |
| `[[` (section back) | 2009 |
| `]]` (section fwd) | 2028 |
| `^` (first nonblank) | 2047 |
| `_` (count line, first nonblank) | 2060 |
| `a` (append) | 2073 |
| `b` (back word) | 2083 |
| `c motion` (change) | 2100 |
| `d motion` (delete) | 2112 |
| `e` (end word) | 2122 |
| `f` (find) | 2138 |
| `i` (insert) | 2150 |
| `m` (set mark) | 2160 |
| `o` (open below) | 2173 |
| `p` (put after) | 2186 |
| `r` (replace char) | 2198 |
| `s` (substitute char) | 2213 |
| `t` (till) | 2223 |
| `u` (undo) | 2235 |
| `w` (fwd word) | 2252 |
| `x` (delete char) | 2267 |
| `y motion` (yank) | 2280 |
| `z` (screen position) | 2291 |
| `{` (paragraph back) | 2321 |
| `\|` (column) | 2336 |
| `}` (paragraph fwd) | 2354 |
| `~` (reverse case) | 2369 |
| `~ motion` (tildeop) | 2394 |
| `<interrupt>` | 2407 |

## Section 14 — Vi text input commands

| Command | Line |
|---|---|
| `<nul>` (replay input) | 2449 |
| `^D` (autoindent erase) | 2454 |
| `^^D` (erase all indent) | 2466 |
| `0^D` (reset indent) | 2472 |
| `^T` (shift to shiftwidth) | 2477 |
| `<erase>` / `^H` | 2489 / 2491 |
| `<literal-next>` (`^V`) | 2495 |
| `<escape>` (end input) | 2502 |
| `<line erase>` | 2509 |
| `^W` / `<word erase>` | 2513 / 2515 |
| `^X[0-9A-Fa-f]+` (hex) | 2520 |
| `<interrupt>` | 2526 |

## Section 15/16 — Ex addressing & description

| Topic | Line |
|---|---|
| Ex addressing | 2533 |
| `<end-of-file>` | 2625 |
| line / range / count | 2631 / 2637 / 2645 |
| flags | 2652 |
| file | 2662 |

## Section 17 — Ex commands

Some headings are blank in the conversion; the resolved command name is shown.

| Command | Line |
|---|---|
| `"` (comment) | 2707 |
| `^D` / `<end-of-file>` (scroll) | 2712 / 2714 |
| `!` / `[range]!` (filter) | 2731 / 2733 |
| `[range] #` / `[range] nu[mber]` | 2770 / 2772 |
| `@ buffer` / `* buffer` | 2783 / 2787 |
| `[range] <` (shift left) | 2795 |
| `[line] =` (line number) | 2813 |
| `[range] >` (shift right) | 2823 |
| `ab[brev]` | 2835 |
| `[line] a[ppend][!]` | 2879 |
| `ar[gs]` | 2890 |
| `bg` | 2899 |
| `[range] c[hange][!]` | 2908 |
| `chd[ir][!]` / `cd[!]` | 2919 / 2921 |
| `[range] co[py]` / `[range] t` | 2936 / 2938 |
| `cs[cope]` | 2946 |
| `[range] d[elete]` | 2952 |
| `di[splay]` | 2966 |
| `e[dit][!]` / `ex[!]` / `vs[plit][!]` | 2981 / 2983 / 2985 |
| `exu[sage]` | 3009 |
| `f[ile]` | 3018 |
| `fg` | 3027 |
| `[range] g[lobal]` / `[range] v` | 3042 / 3044 |
| `he[lp]` | 3074 |
| `[line] i[nsert][!]` | 3081 |
| `[range] j[oin][!]` | 3092 |
| `[range] l[ist]` | 3113 |
| `map[!]` | 3121 |
| `ma[rk]` / `k` | 3149 / 3151 |
| `[range] m[ove]` | 3159 |
| `mk[exrc][!]` | 3167 |
| `n[ext][!]` | 3177 |
| `o[pen]` | 3192 |
| `pre[serve]` | 3205 |
| `prev[ious][!]` | 3213 |
| `[range] p[rint]` | 3226 |
| `[line] pu[t]` | 3233 |
| `q[uit][!]` | 3242 |
| `[line] r[ead]` | 3256 |
| `rec[over]` | 3275 |
| `res[ize]` | 3283 |
| `rew[ind][!]` | 3294 |
| `se[t]` | 3305 |
| `sh[ell]` | 3325 |
| `so[urce]` | 3333 |
| `[range] s[ubstitute]` / `&` / `~` | 3340 / 3344 / 3348 |
| `su[spend]` / `st[op]` / `^Z` | 3388 / 3390 / 3392 |
| `ta[g][!]` | 3400 |
| `tagn[ext][!]` | 3418 |
| `tagp[op][!]` | 3433 |
| `tagp[rev][!]` | 3449 |
| `tagt[op][!]` | 3464 |
| `una[bbrev]` | 3475 |
| `u[ndo]` | 3482 |
| `unm[ap][!]` | 3491 |
| `ve[rsion]` | 3500 |
| `vi[sual]` (ex -> vi) | 3504 |
| `vi[sual][!]` (vi, new screen) | 3516 |
| `viu[sage]` | 3525 |
| `[range] w[rite]` / `wn` / `wq` family | 3534 / 3536 / 3538 / 3540 |
| `[range] x[it][!]` | 3571 |
| `[range] ya[nk]` | 3586 |
| `[line] z` (window) | 3594 |

### Section 8 — cscope subcommands

| Command | Line |
|---|---|
| `:cs[cope] a[dd]` | 486 |
| `:cs[cope] f[ind]` | 501 |
| `:cs[cope] h[elp]` | 531 |
| `:display c[onnections]` | 536 |
| `:cs[cope] k[ill] #` | 541 |
| `:cs[cope] r[eset]` | 546 |

### Section 10 — Tcl/Tk scripting API

| Function | Line |
|---|---|
| viFindScreen | 628 |
| viAppendLine | 632 |
| viDelLine | 637 |
| viGetLine | 641 |
| viInsertLine | 645 |
| viLastLine | 650 |
| viSetLine | 654 |
| viGetMark | 659 |
| viSetMark | 664 |
| viGetCursor | 669 |
| viSetCursor | 673 |
| viMsg | 677 |
| viNewScreen | 681 |
| viEndScreen | 685 |
| viSwitchScreen | 689 |
| viMapKey | 693 |
| viUnmMapKey | 698 |
| viGetOpt | 702 |
| viSetOpt | 706 |

## Section 18 — Set options

| Option | Line |
|---|---|
| altwerase | 3644 |
| autoindent (ai) | 3653 |
| autoprint (ap) | 3688 |
| autowrite (aw) | 3696 |
| backup | 3715 |
| beautify (bf) | 3729 |
| cdpath | 3737 |
| cedit | 3748 |
| columns (co) | 3769 |
| comment | 3775 |
| directory (dir) | 3782 |
| edcompatible (ed) | 3787 |
| escapetime | 3794 |
| errorbells (eb) | 3799 |
| exrc (ex) | 3805 |
| extended | 3813 |
| filec | 3819 |
| flash | 3843 |
| hardtabs (ht) | 3848 |
| iclower | 3856 |
| ignorecase (ic) | 3861 |
| keytime | 3866 |
| leftright | 3871 |
| lines (li) | 3877 |
| lisp | 3884 |
| list | 3892 |
| lock | 3898 |
| magic | 3906 |
| matchtime | 3915 |
| mesg | 3920 |
| msgcat | 3928 |
| modelines (modeline) | 3945 |
| noprint | 3962 |
| number (nu) | 3968 |
| octal | 3972 |
| open | 3977 |
| optimize (opt) | 3982 |
| paragraphs (para) | 3991 |
| path | 4008 |
| print | 4018 |
| prompt | 4024 |
| readonly (ro) | 4029 |
| recdir | 4046 |
| redraw (re) | 4065 |
| remap | 4074 |
| report | 4081 |
| ruler | 4090 |
| scroll (scr) | 4094 |
| searchincr | 4103 |
| sections (sect) | 4111 |
| secure | 4120 |
| shell (sh) | 4128 |
| shellmeta | 4135 |
| shiftwidth (sw) | 4143 |
| showmatch (sm) | 4148 |
| showmode (smd) | 4154 |
| sidescroll | 4161 |
| slowopen (slow) | 4167 |
| sourceany | 4175 |
| tabstop (ts) | 4185 |
| taglength (tl) | 4189 |
| tags (tag) | 4195 |
| term (ttytype, tty) | 4200 |
| terse | 4205 |
| tildeop | 4210 |
| timeout (to) | 4214 |
| ttywerase | 4221 |
| verbose | 4228 |
| w300 | 4234 |
| w1200 | 4239 |
| w9600 | 4244 |
| warn | 4249 |
| window (w, wi) | 4254 |
| windowname | 4275 |
| wraplen (wl) | 4284 |
| wrapmargin (wm) | 4292 |
| wrapscan (ws) | 4311 |
| writeany (wa) | 4317 |
