# GoVi for iPad — the editor engine in a UIKit document-browser app

This is the iPadOS port of GoVi.app: the same govi editor engine, compiled to
an iOS C archive (`libgovi.a`) and driven by a Swift/UIKit host. The system
Files browser is the front door — GoVi opens documents **in place** from any
Files-app provider (On My iPad, iCloud Drive, third-party providers), edits
them with the embedded engine, and `:w` writes straight back to the picked
file. The app's own Documents folder is also visible in Files ("On My iPad >
GoVi"), and the browser's "New Text File" creates documents wherever the user
chooses.

## Architecture

```
  ┌──────────────────────────────────────────────────┐
  │  GoVi.app  (Swift / UIKit)                        │
  │                                                   │
  │  DocumentBrowser : UIDocumentBrowserViewController│
  │      └─ EditorViewController (one document)       │
  │           └─ GoviPadView : UIView, UIKeyInput     │
  │                keys ────────► GoviKeyRune/Special │  C ABI
  │                draw(_:) ◄──── GoviRowText/Cursor* │ (libgovi.h)
  └───────────────┬───────────────────────────────────┘
                  │  cgo c-archive (GOOS=ios)
  ┌───────────────▼───────────────────────────────────┐
  │  gui/bridge  ──  engine  ──  frontend/grid        │
  │  (identical to the macOS app; no iOS-only forks)  │
  └───────────────────────────────────────────────────┘
```

The bridge, engine, and grid composer are byte-for-byte the same packages the
macOS app and the terminal editor use; `gui/bridge` cross-compiles to iOS
unchanged. The only bridge addition made for iPadOS is
`GoviSetDefaultRecdir`: the engine's default recovery directory
(`/var/tmp/vi.recover`) is outside an iOS sandbox, so the host points it at
`<container>/Library/vi.recover` (an `.exrc` `:set recdir` still overrides
it). `ColorCatalog.swift` is shared with the macOS app; `ColorParserIOS` is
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
- `UIFileSharingEnabled`: the app's Documents folder appears in Files, so
  files can be dropped into GoVi from anywhere.

Closing an editor with unsaved changes (the **Done** button) prompts
Save-and-Close / Discard / Cancel; `:q` and `:wq` follow nvi rules (the engine
refuses `:q` on a modified buffer, and a completed quit closes the editor and
returns to the browser).

## Input

- **Hardware keyboard**: letters, digits, and punctuation arrive through the
  text-input system; Escape, the arrows, PageUp/PageDown, Home/End, and
  Control chords (`^A`..`^Z`, `^]`, `^^`, `^_`, `^@`, `^[`, `^\`) are
  registered as `UIKeyCommand`s with priority over system behavior, so `^F`,
  `^D`, `^]` (tags) and friends reach the engine instead of the system.
- **On-screen keyboard**: a toolbar above the keyboard supplies what it
  lacks — `esc`, a sticky `Ctrl` (arms the next tapped character as its C0
  control code), `tab`, `:`, `/`, and the arrow keys. Backspace is `^?`,
  matching nvi (erases in insert mode, "`^?` isn't a vi command" in command
  mode).
- **Touch**: tap focuses the pane under the finger and moves the caret
  (click-to-position); a one- or two-finger vertical pan scrolls the pane
  terminal-style (the cursor stays put until the next motion, like the macOS
  app); pinch adjusts the font size.

## Build and install on an iPad (Xcode)

`gui/ios/GoVi.xcodeproj` is the way onto a real device — it handles signing
and provisioning. Requires a Go toolchain and full Xcode (the iOS SDKs; the
Command Line Tools alone are not enough):

1. Open `gui/ios/GoVi.xcodeproj` in Xcode.
2. In the target's **Signing & Capabilities** tab, select your **Team**
   (a free personal team works; apps signed with one expire after 7 days).
   If the bundle identifier collides with another team's, change
   `org.govi.editor.ios` to something of your own.
3. Plug in the iPad, select it as the run destination, and **Run**. On first
   install, trust the developer profile on the iPad under
   Settings > General > VPN & Device Management.

A "Build govi engine" script phase cross-compiles `gui/bridge` with
`GOOS=ios` for whatever SDK/architectures Xcode is building, so the Go side
rebuilds automatically inside Xcode. The phase looks for `go` on `PATH` plus
`/usr/local/go/bin`, `/opt/homebrew/bin`, and `~/go/bin`.

## Build from the command line

```sh
./gui/ios/build.sh            # simulator app (arm64, ad-hoc signed)
./gui/ios/build.sh device     # device app (arm64, unsigned)
```

This produces `gui/build/ios/<target>/GoVi.app` without Xcode's project
machinery (the same sources and archive; deployment target iPadOS 16,
`GOVI_IOS_MIN` overrides). `xcodebuild -project gui/ios/GoVi.xcodeproj
-scheme GoVi` also works.

Run in a simulator:

```sh
xcrun simctl boot "iPad Pro (11-inch) (4th generation)"   # or any iPad
xcrun simctl install booted gui/build/ios/sim/GoVi.app
xcrun simctl launch booted org.govi.editor.ios
```

### Automation hooks

Two launch arguments exist for headless testing (used from `simctl launch`):

```sh
xcrun simctl launch booted org.govi.editor.ios \
    -open /path/inside/container/file.txt \
    -keys "$(printf 'cwEdited\033:wq\r')"
```

`-open` bypasses the browser and opens a path directly; `-keys` feeds a key
sequence to the editor after it appears (`\033` is Escape, `\r` is Enter).

## Not (yet) ported from the macOS app

The honest list:

- one document per editor — no tabs or multiple engine instances per window
  (iPad multi-window via the app switcher does work: each window gets its own
  browser and editor)
- no selection model (tap-drag select / copy / paste), spell checking,
  tooltips, or Settings window (pinch-to-zoom stands in for font settings)
- engine input runs on the main thread: a long `:g`/`:s` blocks the UI until
  it finishes, and there is no `^C` interrupt path
- `:!` shell commands fail at runtime — iOS forbids spawning processes
- split-pane dividers are not draggable (`:resize` works; `^W`, `:vsplit`,
  `:bg`/`:fg` all function)
- ex (Q) mode, showmatch, maps, registers, marks, search, options, and crash
  recovery all come with the engine and work as on macOS
