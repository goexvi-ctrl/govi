# GoVi for iPad — the editor engine in a UIKit document-browser app

This is the iPadOS port of GoVi.app: the same govi editor engine, compiled to
an iOS C archive (`libgovi.a`) and driven by a Swift/UIKit host. The system
Files browser is the front door — GoVi opens documents **in place** from any
Files-app provider (On My iPad, iCloud Drive, third-party providers), edits
them with the embedded engine, and `:w` writes straight back to the picked
file. The app's own Documents folder is also visible in Files ("On My iPad >
GoVi"), and the browser's "New Text File" creates documents wherever the user
chooses.

The app is **single-window**: every open document is a **tab** in one editor,
each tab with its own embedded engine instance (like the tabs of the macOS
app). The tabs share their yank and delete buffers, which last as long as the
app runs. Picking a document that a tab has open, in any of its screens, goes to
that tab rather than duplicating it. The **Files** button returns to the browser with the tabs kept
alive; **+** opens another document into a new tab via the system picker
without leaving the editor; the **x** on a tab closes it (asking about each
file in it that has unsaved changes), as do `:q` / `:wq`. Closing the last tab
returns to the browser. A tab shows a dot while any of its screens, `:bg` ones
included, has unsaved changes.

## Architecture

```
  ┌──────────────────────────────────────────────────┐
  │  GoVi.app  (Swift / UIKit)                        │
  │                                                   │
  │  DocumentBrowser : UIDocumentBrowserViewController│
  │      └─ EditorTabsViewController (one window)     │
  │           └─ tabs, one per document, each:        │
  │              GoviPadView : UIView, UIKeyInput     │
  │                keys ────────► GoviKeyRune/Special │  C ABI
  │                draw(_:) ◄──── GoviRowText/Cursor* │ (libgovi.h)
  └───────────────┬───────────────────────────────────┘
                  │  cgo c-archive (GOOS=ios)
  ┌───────────────▼───────────────────────────────────┐
  │  gui/bridge  ──  engine  ──  frontend/grid        │
  │  (shared with the macOS app; a few iOS files)     │
  └───────────────────────────────────────────────────┘
```

The engine and the grid composer are the same packages the macOS app and the
terminal editor use. `gui/bridge` is shared with the macOS app and has a few
parts for iPadOS: the in-process shell (`cmdrunner_ios.go`, `runshell_ios.go`
and `shellsession.go`, built with the `ios` tag), `GoviSetPollFunc` (for `^C`,
see below), `GoviShareAppBuffers` (all tabs share the cut buffers), and
`GoviSetDefaultRecdir`: the engine's default recovery directory
(`/var/tmp/vi.recover`) is outside an iOS sandbox, so the host points it at
`<container>/Library/vi.recover` (an `.exrc` `:set recdir` still overrides
it). `GoviSetHome` makes the app's Documents the home directory of the
editor and the shell: on an iPad, though not in the simulator, the container itself, which is
`$HOME`, cannot be written. `GoviSetFolders` connects the shell's `addfolder`
(`gui/smshrun/folders.go`) to `ShellFolders.swift`. `AddedFolders.swift`, which
shows the dialog and keeps the bookmarks, is a copy of `swift/AddedFolders.swift`
in smsh, where changes to it belong; a test in `gui/smshrun` compares the two.
`GoviSetOpener` and `GoviSetClipboard` connect `open`, `pbcopy` and `pbpaste` in the
same way to `ShellOpen.swift` and `ClipboardAndLinks.swift`, which is smsh's too. A
`:!` command holds the main thread until it ends, so none of this may wait for it.
`ColorCatalog.swift` is shared with the macOS app; `ColorParserIOS` is
its UIColor twin.

## Files-app integration

- `UISupportsDocumentBrowser`: every window is rooted in the system document
  browser (`UIDocumentBrowserViewController`), so Recents / Shared / Browse
  and every Files location work with no custom picker code.
- `LSSupportsOpeningDocumentsInPlace`: a picked document is opened at its real
  location under a security-scoped URL — no import copies. The editor holds
  the scope for the document's whole session and releases it on close.
- The engine performs its own file I/O on the scoped path, exactly as on
  macOS: `:w`, `:w!`, `:e!`, and crash recovery all behave like nvi.
- **Start folder**: picking a document grants access to that one file, not to
  its folder, so relative `:e`, `:w new`, `:!ls` and `:shell` would fail
  there. GoVi asks once for a start folder (the picker opens at GoVi in
  iCloud Drive) and keeps the grant as a bookmark. A document whose own folder
  GoVi may list, which includes everything below the start folder, is edited
  in that folder; any other is edited in the start folder. The folder button
  beside **Files** changes it.
- **Share sheet**: the GoViShare extension (`share/`) offers GoVi for links
  and selected text. It leaves out files: the document types open one shared
  from Files in place, so `:w` writes the original, and the share sheet lists
  only the extension when both apply. A link is downloaded, because Safari
  shares only the address of the page it shows, even for a plain text file.
  The download does not have Safari's cookies, and GoVi is offered for any
  link, since the share sheet cannot tell what one leads to; anything that is
  not text is refused. The extension leaves the text in the app group
  `group.io.github.goexvi-ctrl.govi` and opens the app, which moves it to
  **On My iPad > GoVi > Shared** and opens it there. iPadOS may ask "Open in
  GoVi?"; after Cancel it opens the next time GoVi comes forward.
- **Files of iPadSSH**: its `vi` command opens files here with a
  `govi-edit://` link. They are copies in the app group, edited where they
  are; iPadSSH takes back what is saved, and closing the last of them goes back
  to it. `EditRequests.swift` describes the files the two apps exchange.
- `UIFileSharingEnabled`: the app's Documents folder appears in Files, so
  files can be dropped into GoVi from anywhere.
- **Licenses**: the info button in the browser shows the licenses of GoVi, nvi
  and the Go packages in the app, copied from the top of the source tree.

Closing a tab with the **x** asks Save and Close / Discard Changes / Cancel
about each file in it that has unsaved changes, in split and `:bg` screens
too. A save that `:w` would refuse stops the close and shows the editor's
reason. `:q` and `:wq` follow nvi's rules (the engine refuses `:q` on a
modified buffer), and a completed quit closes the tab; closing the last tab
returns to the browser.

## Input

- **Hardware keyboard**: letters, digits, and punctuation arrive through the
  text-input system. Escape and Control chords (`^A`..`^Z`, `^]`, `^[`, `^\`,
  and Control-Space for `^@`) are taken from the raw key events (`pressesBegan`) before
  the text-input system can swallow them — on a real iPad it consumes both
  before a `UIKeyCommand` ever fires — so `^F`, `^D`, `^]` (tags) and friends
  reach the engine. The arrows and PageUp/PageDown/Home/End are
  `UIKeyCommand`s with priority over the system focus engine. Control with
  `6` or `-` is `^^` or `^_` whether or not Shift is down, since
  `charactersIgnoringModifiers` leaves Shift out (`controlScalar`).
- **On-screen keyboard**: a toolbar above the keyboard supplies what it
  lacks — `esc`, a sticky `Ctrl` (arms the next tapped character as its C0
  control code), `tab`, `:`, `/`, and the arrow keys. Backspace is `^?`,
  matching nvi (erases in insert mode, "`^?` isn't a vi command" in command
  mode).
- **Touch**: tap focuses the pane under the finger and moves the caret
  (click-to-position); a one- or two-finger vertical pan scrolls the pane
  terminal-style (the cursor stays put until the next motion, like the macOS
  app), and a flick carries on scrolling, slowing to a stop as in iPadSSH
  (a touch or a key stops it); pinch adjusts the font size.
- **Trackpad / mouse**: a button drag selects (as on a desktop; see below),
  two-finger scroll and the wheel scroll the pane under the pointer,
  trackpad pinch adjusts the font size, and clicks act as taps (the app
  declares `UIApplicationSupportsIndirectInputEvents` and the scroll pan
  opts into pointer scroll events).
- **`^C` aborts a running command**: a long `:g`, `:s`, or search can be
  interrupted with Ctrl-C (hardware keyboard, or the accessory bar's `Ctrl`
  then `c`), keeping any partial results, like nvi. Engine input runs on the
  main thread, which would normally block the very run loop the `^C` must
  arrive through; the engine's interrupt poll (`InterruptPoller` /
  `GoviSetPollFunc`) calls back out of long commands every ~25ms so the host
  can pump one run-loop pass, forward a pending `^C` to `GoviInterrupt`, and
  queue any other input as type-ahead for when the command finishes.

## Selection, copy and paste

Selection works as it does in iPadSSH (its TerminalKitUI terminal view):

- **Long press and drag** selects by character. Reaching the top or bottom
  row of the pane scrolls it, so a selection can run on past the screen.
- **Double tap** selects the word (engine vi word rules on buffer text),
  **triple tap** the whole line (all of a wrapped line, with its newline).
- **Trackpad / mouse button drag** selects too; **Option-drag** selects a
  rectangular block.
- **Shift-tap** (shift-click) extends the selection: the selection as it was
  before the first shift-tap stays selected, a tap before it moves the start,
  a tap after it the end, a tap on it goes back to just that. It extends by
  whole words or lines when the selection was made that way (or with
  shift-double / shift-triple tap). With nothing selected it starts from the
  cursor, as a shift-click does in the Mac app.
- **Links**: double tap a URL, or hold on one, to select all of it (query
  string and all) and get **Open URL** in the edit menu, which is also offered
  whenever what is selected is a URL. The rules are iPadSSH's
  (`LinkDetector.swift`): a scheme and `://`, a `mailto:` address, or a
  `www.` host; a sentence's closing punctuation or bracket is left out.

On buffer text the selection is kept as a buffer range, so the highlight
follows the text through scrolling and wrapping. It can also span anything
else visible -- the status line, `~` filler, the ex transcript -- as a
copy-only screen selection.

Finishing a selection shows the system edit menu (Copy / Cut / Paste /
Select All); tapping the cell the cursor already occupies shows it too (the
touch way to paste with no selection). Hardware **Cmd-C / Cmd-X / Cmd-V /
Cmd-A** do the same. Copy takes buffer text when the selection is wholly
editable (line numbers excluded), otherwise exactly what is on screen;
Select All covers the whole buffer while editing, the visible screen in
overlay/ex mode.

Whether typing or pasting acts on the selection follows the engine's `mode`
option, as on macOS (default **contextual**: replace while inserting,
copy-only in command mode; `:set mode=gui` or `terminal` to taste). An edit
only applies when the selection lies wholly on editable buffer text;
elsewhere it is copy-only. A no-selection paste is fed mode-aware, so pasting
on the `:` line runs it as an ex command and insert mode inserts literally.

## Spell checking

Continuous spell checking, as on macOS: the visible lines are checked after
every change and misspelled words get a red squiggle, anchored to buffer
positions (they follow the text through scrolling and line wrap). Opening the
edit menu on a misspelled word — tap the cell the cursor is on, or
double-tap the word — lists up to five suggestions above Copy/Cut/Paste;
choosing one replaces the word in the buffer.

The checker is `UITextChecker` with the first of the user's preferred
languages it supports (falling back to `en_US`); unlike the Mac's
`NSSpellChecker` it does not auto-detect the text's language. There is no
off switch yet (the macOS app has one in Settings).

## Shell commands (an in-process shell)

iOS forbids spawning processes, so GoVi cannot exec `/bin/sh` the way the Mac
and terminal editors do. Instead the iPad build runs shell escapes through an
**in-process shell** ([smsh](https://github.com/goexvi-ctrl/smsh), adapted by
`gui/smshrun`): a small ksh-like shell in which every command is a builtin — `echo`, `printf`, `cat`, `ls`,
`grep`, `sed`, `find`, `diff`, `sort`, `uniq`, `head`, `tail`, `tr`, `cut`, `wc`, `xargs`,
`fmt`, `cfmt`, arithmetic, `for`/`while`/`if`, functions, pipelines, redirection — and
nothing is ever exec'd.

With it the usual vi shell escapes work with no external process:

- **`!Gsh`** — write a shell script into the buffer, then filter it through the
  shell: `!` (operator) `G` (to end of file) `sh` runs the lines and replaces
  them with the script's output. `!!sh` does one line, `!}sh` a paragraph, and
  so on.
- **`:[range]!cmd`** — filter the addressed lines through `cmd` (e.g.
  `:%!sort`, `:1,5!grep foo`).
- **`!}fmt`** — fill the paragraph the cursor is on, with the options and the
  output of the macOS `fmt` (`!}fmt -72` for 72 columns). It is smsh's
  package `shell/textfmt`, which lists the few differences.
- **`!}cfmt`** — reformat the block comment the cursor is on to 80 columns.
  smsh's `cfmt` works like [the original](https://github.com/pborman/cfmt): the comment lines at
  the start of its input (`//`, `#` or `-- `, indented or not, or `-d DELIM`)
  are filled to `-n N` columns and the rest is copied through unchanged.
  The original's `--spell`, which runs `aspell`, is missing.
- **`:!cmd`** — run a command and show its output in the overlay.
- **`:r !cmd`** / **`:w !cmd`** — read a command's output into the buffer / pipe
  the buffer to a command.
- Shell filename expansion (`:e *.go`, `:r ~/...`) also resolves in-process.
- **`:shell`** — opens an interactive shell pane over the editor (see below).

The shell runs in GoVi's working directory (the open document's folder, or the start folder) and is
stateless per command, exactly like spawning a fresh `/bin/sh`. There is no
child process to kill for a `^C`. The command runs in a goroutine while the
main thread waits for it, asks the interrupt poll (above) every 25 ms, and at a
`^C` tells smsh to stop. The buffer is then left as it was. A command that has
not stopped after a second, because it is held up in opening a file, is left to
end by itself.

Only the iPad build swaps in this shell (`engine.SetCommandRunner`, installed
under the `ios` build tag in `gui/bridge`); macOS and the terminal editor keep
spawning a real shell, which is more capable.

Go does not look up the time zone on iOS and takes the local time for UTC. The
app passes the zone on with `GoviSetTimeZone`, at the start and when it changes,
so that `date` and `ls -l` agree with the clock of the iPad.

### Interactive `:shell`

`:shell` (`:sh`) opens a shell pane over the editor: a scrolling transcript
with a prompt and a single input line at the bottom. Each line you enter runs
in a persistent in-process session — variables, functions, and the working
directory carry across commands, and multi-line constructs (`for`, `if`, an
open quote) continue on the next line with a `>` prompt, just like a real
shell. The session starts in the document's directory; `cd` moves only the
session, not the app. A command runs in a goroutine, and a timer collects its
output for the transcript, which keeps the last 200,000 characters. **Stop**
or `^C` ends the command; with none running, `^C` drops the line being typed.
Tab, or `tab` in the bar above the on-screen keyboard, completes the word before
the cursor or lists the choices (`GoviShellComplete`, smsh's
`LineREPL.Complete`); a directory that takes over a second to read is given up on.
Closing the pane ends whatever runs in it. Running the `exit` builtin or tapping **Done**
returns to the editor. Unlike the Mac app (which hands `:shell` to Terminal),
this runs entirely inside GoVi — there is no external terminal on iOS. It is
driven by the smsh REPL through the bridge's `GoviShell*` session calls.

## Build and install on an iPad (Xcode)

`gui/ios/GoVi.xcodeproj` is the way onto a real device — it handles signing
and provisioning. Requires a Go toolchain and full Xcode (the iOS SDKs; the
Command Line Tools alone are not enough):

1. Open `gui/ios/GoVi.xcodeproj` in Xcode.
2. In the target's **Signing & Capabilities** tab, select your **Team**
   (a free personal team works; apps signed with one expire after 7 days).
   With a team of your own, change the bundle identifier
   `io.github.goexvi-ctrl.govi` to something of yours, in both targets
   (GoViShare is the same with `.share` added), and the app group to match in
   `GoVi.entitlements` and `share/SharedInbox.swift`.
3. Plug in the iPad, select it as the run destination, and **Run**. On first
   install, trust the developer profile on the iPad under
   Settings > General > VPN & Device Management.

A "Build govi engine" script phase cross-compiles `gui/bridge` with
`GOOS=ios` for whatever SDK/architectures Xcode is building, so the Go side
rebuilds automatically inside Xcode. The phase looks for `go` on `PATH` plus
`/usr/local/go/bin`, `/usr/local/bin`, `/opt/homebrew/bin`, and `~/go/bin`.

## Build from the command line

```sh
./gui/ios/build.sh            # simulator app (arm64, ad-hoc signed)
./gui/ios/build.sh device     # device app (arm64; unsigned unless CODESIGN_ID is set)
```

This produces `gui/build/ios/<target>/GoVi.app` without Xcode's project
machinery (the same sources and archive; deployment target iPadOS 16,
`GOVI_IOS_MIN` overrides). `xcodebuild -project gui/ios/GoVi.xcodeproj
-scheme GoVi` also works.

Run in a simulator:

```sh
xcrun simctl boot "iPad Pro (11-inch) (4th generation)"   # or any iPad
xcrun simctl install booted gui/build/ios/sim/GoVi.app
xcrun simctl launch booted io.github.goexvi-ctrl.govi
```

### Automation hooks

Four launch arguments exist for headless testing (used from `simctl launch`):

```sh
xcrun simctl launch booted io.github.goexvi-ctrl.govi \
    -open /path/inside/container/file.txt \
    -keys "$(printf 'cwEdited\033:wq\r')"
```

`-open` bypasses the browser and opens a path directly (repeat it to open
several tabs); `-keys` feeds a key sequence to the last opened tab after the
editor appears (`\033` is Escape, `\r` is Enter).

`-startfolder path` sets the start folder without the picker.

`-selftest name`, with `-open`, runs a built-in check on the open tab: `select`,
`clipboard`, `selext`, `momentum`, `spell`, `spellfix`, `cwd`, `shell`,
`shellcomplete`, `addfolder`, `open`, `interrupt`, `interruptshell`, `closecheck` or
`reopen`. The results go to the system log, on lines that start with `GOVI-SELFTEST`; for `select` look at the screen, and for
`spellfix` at the file.

## Build for the App Store

```sh
./gui/ios/appstore.sh           # signed for the App Store, in gui/ios/build/appstore
./gui/ios/appstore.sh upload    # the same, sent to App Store Connect (TestFlight)
```

The version is the one in the `Version` file and the build number is the count
of commits, so commit before an upload: App Store Connect takes each build
number of a version only once. `GOVI_IOS_BUILD` sets another number. The
comments at the top of the script say how it signs. An upload needs the app's
record in App Store Connect, which is made by hand on its web site.

`PrivacyInfo.xcprivacy` is the privacy manifest the App Store asks for. It
gives a reason for each use of file times, of the time since boot and of user
defaults. A change that calls another API on
[Apple's list](https://developer.apple.com/documentation/bundleresources/describing-use-of-required-reason-api),
or has the app collect data, has to be added to it.

The app icon is the top-level `icon.png` with its corners filled in. The App
Store refuses an icon with transparent parts, and iPadOS rounds the corners
itself.

## Not (yet) ported from the macOS app

The honest list:

- no gopls navigation and no `:cscope` (an iPad app cannot run other programs),
  no `:gui`, one window only
- no tooltips or Settings window (pinch-to-zoom stands in for font settings; spell checking
  has no off switch)
- engine input runs on the main thread: the screen does not repaint during a
  long `:g`/`:s` or `:!` command (but `^C` aborts it, see above)
- no command history or job control in the `:shell` pane; the shell (escapes and the interactive pane
  alike) runs in-process, unlike a spawned `/bin/sh` (see "Shell commands")
- split-pane dividers are not draggable (`:resize` and `:vresize` work; `^W`, `:vsplit`,
  `:bg`/`:fg` all function)
- ex (Q) mode, showmatch, maps, registers, marks, search, options, and crash
  recovery all come with the engine and work as on macOS
