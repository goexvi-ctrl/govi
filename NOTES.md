# govi — an embeddable Go rewrite of nvi

`govi` reimplements the BSD `nvi` vi/ex editor in Go with two goals:

1. **User-perceptible bug-for-bug compatibility with nvi.** Same modes, commands,
   key bindings, semantics, and messages. The implementation is free to differ
   (no Berkeley DB, GC instead of manual memory, a fresh regex engine); nvi's
   actual *defects* (manual-refresh artifacts, last-character-in-line glitches)
   are deliberately **not** reproduced.
2. **Embeddability.** The editor core (`engine/`) depends on no screen or GUI
   library. Hosts drive it across a small interface and render a semantic
   document model, so the same engine powers the terminal editor, GoVi.app on the
   Mac and the iPad app.

The conformance tests compare govi with a C `nvi` binary, found through
`$GOVI_NVI_ORACLE`, `internal/conformance/oracle/nvi` or `$PATH`. Without one they
are skipped.

## Layout

```
engine/            embeddable core: vi and ex commands, options, maps, recovery
  frontend.go      Frontend + View (semantic document model) + ChangeSet
  event.go         input Event sum type
  buffer/          LineStore: line-addressed text storage (in-memory + paged)
  regex/           regular expressions as nvi has them
  mark/ register/ undo/
frontend/tcell/    terminal frontend (renders View to cells)
frontend/grid/     lays a View out as a grid of characters, for the apps
frontend/tips/     the files of GoVi.app's tooltips
cli/               the govi command (govi -g launches GoVi.app), for cmd/govi and
                   for a program that has the command inside it (Host)
cmd/govi/          its main function
gui/bridge/        C interface between the engine and the Swift apps
gui/macos/         GoVi.app for the Mac
gui/ios/           the iPad app
gui/smshrun/       runs smsh, the iPad app's built-in shell
                   (github.com/goexvi-ctrl/smsh)
internal/lsp/      client for gopls
internal/conformance/  oracle harness: drives C nvi + govi, diffs observable output
docs/              the nvi manual, and parity.md, govi compared with nvi
historical/        superseded documents, kept as a record
scripts/           release, disk image, license and manual scripts
```

## The embedding boundary

The host calls into the engine (`Input`, `Resize`, `Open`, `RunEx`); the engine
calls back through `Frontend.Render(View, ChangeSet)`. The `View` exposes buffer
lines, cursor, mode, viewport, and the message line as data. A frontend also has
`Bell` and `SetTitle`, and may have more, each an interface of its own that the
engine looks for: `Flasher`, `Suspender`, `ShellRunner`, `TerminalRunner` and
others. See `engine/frontend.go` and `engine/cmdrunner.go`.

A program that has a terminal and a shell of its own, as iPadSSH does, does not
need a frontend: `cli.Run` is the whole govi command on a terminal the program
gives it (`tcell.Terminal`), and leaves the process alone. In its go.mod:

    require govi v0.0.0
    replace govi => github.com/goexvi-ctrl/govi vX.Y.Z

and the `replace` of tcell that is in govi's, as Go uses only those of the main
module.

## Status

In use. [`docs/parity.md`](docs/parity.md) says how closely it matches nvi, and
[`NVI_OPERATIONS_DIVERGENCES.md`](NVI_OPERATIONS_DIVERGENCES.md) has every
difference found. Run the tests with `TERM=xterm-256color go test ./...`; nvi will
not start without a `TERM`.
