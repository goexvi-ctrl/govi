import Carbon
import Cocoa
import Darwin

// GoVi: a native macOS application with the govi (Go nvi) editor engine embedded
// in-process. The engine is linked in as a C archive (libgovi); this app drives
// it and renders its screen in a custom NSView. nvi is *embedded*, not exec'd.
//
// The app is multi-window: each EditorWindow owns its own engine instance
// (a libgovi handle). Settings.openFilesIn controls whether opened files start
// in a new window or as a tab in the frontmost window.

// EditorWindow owns one window, its GoviView, and the embedded engine behind it.
// Instances keep themselves alive in a static set until their window closes.
final class EditorWindow: NSObject, NSWindowDelegate {
    private static var windows: Set<EditorWindow> = []
    private static var cascadePoint = NSPoint.zero

    let window: NSWindow
    let view: GoviView
    // path is the file the tab's active screen is editing ("" = untitled). It
    // follows the editor (:e, :n, :f, a switch of split screens): see
    // fileChanged.
    var path: String
    private let tempFileToDelete: String? // nvi-style vi.XXXXXX temp, removed on close

    // anyOpen reports whether any editor window exists.
    static var anyOpen: Bool { !windows.isEmpty }

    // anyEditing reports whether a window/tab is editing path, or will be:
    // a file waiting in a tab's argument list (:n) counts.
    static func anyEditing(path: String) -> Bool {
        let p = LaunchPath.normalize(path)
        return windows.contains { $0.edits(p, pending: true) }
    }

    // focus brings the window/tab editing path to the front, if it is open.
    static func focus(path: String) {
        let p = LaunchPath.normalize(path)
        existing(path: p)?.show(p)
    }

    // edits reports whether some screen of this tab, displayed or in the
    // background, is on the file at p (a normalized path). Mid-command the
    // editor cannot be asked: go by the file the tab was last seen on.
    private func edits(_ p: String, pending: Bool = false) -> Bool {
        if p.isEmpty { return false }
        let r = p.withCString {
            GoviHasFile(view.handle, UnsafeMutablePointer(mutating: $0), pending ? 1 : 0)
        }
        return r < 0 ? path == p : r != 0
    }

    // show brings the tab to the front for the file at p, which it edits. If
    // the file is in a split screen that is not the active one, that screen
    // becomes active.
    private func show(_ p: String) {
        window.makeKeyAndOrderFront(nil)
        if view.engineBusy || p == path { return }
        p.withCString { GoviShowFile(view.handle, UnsafeMutablePointer(mutating: $0)) }
        view.refresh()
    }

    // fileChanged follows the editor to the file its active screen is on now,
    // so the tab is named after what is in it, and a file it has left is no
    // longer taken for open here.
    private func fileChanged(_ file: String) {
        let p = LaunchPath.normalize(file)
        if p == path { return }
        path = p
        view.documentTitle = LaunchPath.displayTitle(for: p)
        // A `govi -G` waiting on the file this tab has left can go on.
        WaitCoordinator.shared.checkComplete()
    }

    // keyEditor returns the editor owning the key window, if any.
    static func keyEditor() -> EditorWindow? {
        guard let view = NSApp.keyWindow?.contentView as? GoviView else { return nil }
        return windows.first { $0.view === view }
    }

    // make creates an editor for path (empty path = an empty buffer) without
    // presenting it. Returns nil if the file could not be opened.
    private static func make(path: String, cwd: String = "", silent: Bool = false,
                             session: String? = nil, sessionIndex: Int = 0) -> EditorWindow? {
        let fg = Settings.defaultForegroundColorSpec
        let bg = Settings.defaultBackgroundColorSpec
        // Resolve the working directory before starting the engine so LoadStartup
        // reads ./.nexrc / .exrc from the right place. A fileless window (Finder
        // launch, File > New) has no launch-payload cwd, so use the configured
        // initial directory (home by default) instead of the process cwd ("/").
        var dir = cwd
        if dir.isEmpty && path.isEmpty {
            dir = Settings.resolvedInitialDirectory
        }
        let handle = path.withCString { pathPtr in
            fg.withCString { fgPtr in
                bg.withCString { bgPtr in
                    dir.withCString { cwdPtr in
                        GoviStart(UnsafeMutablePointer(mutating: pathPtr),
                                  UnsafeMutablePointer(mutating: fgPtr),
                                  UnsafeMutablePointer(mutating: bgPtr),
                                  UnsafeMutablePointer(mutating: cwdPtr),
                                  silent ? 1 : 0)
                    }
                }
            }
        }
        guard handle != 0 else {
            let alert = NSAlert()
            alert.messageText = "Could not open “\(path)”."
            if let c = GoviStartError() {
                alert.informativeText = String(cString: c) // an unreadable .exrc, for one
                GoviFree(c)
            }
            alert.runModal()
            return nil
        }
        if LaunchPath.isGoviTempFile(LaunchPath.normalize(path)) {
            GoviSetTemporary(handle)
        }
        // A :gui handoff from the terminal editor: restore this file's buffer
        // from the session -- its unwritten changes, cursor, undo history,
        // marks and registers -- over what was just read from disk.
        if let session {
            _ = session.withCString { sPtr in
                GoviLoadSession(handle, UnsafeMutablePointer(mutating: sPtr), Int32(sessionIndex))
            }
        }
        let w = EditorWindow(handle: handle, path: path)
        // GoviStart skipped the look for recovery files (see
        // GoviSetDeferRecoveryCheck); run it once the window is up. A :gui
        // handoff brings its own buffer, so it is not looked for.
        if session == nil {
            w.view.recoveryCheckPending = true
        }
        windows.insert(w)
        return w
    }

    // open presents path in a new standalone window.
    @discardableResult
    static func open(path: String, cwd: String = "", silent: Bool = false,
                     session: String? = nil, sessionIndex: Int = 0) -> EditorWindow? {
        guard let w = make(path: path, cwd: cwd, silent: silent,
                           session: session, sessionIndex: sessionIndex) else { return nil }
        w.showStandalone(alone: session != nil)
        return w
    }

    // scratchPath creates an empty $TMPDIR/vi.XXXXXX file and returns its path so
    // a no-file window edits a throwaway temp like nvi and `govi -g`. make()
    // detects it (isGoviTempFile), marks it temporary, and deletes it on close.
    // Returns "" if the temp file cannot be created (open then falls back to an
    // unnamed buffer).
    private static func scratchPath() -> String {
        let template = (NSTemporaryDirectory() as NSString).appendingPathComponent("vi.XXXXXX")
        var buf = Array(template.utf8CString)
        let fd = mkstemp(&buf)
        if fd < 0 { return "" }
        close(fd)
        return String(cString: buf)
    }

    // openScratch opens a new standalone window on a throwaway temp buffer, with
    // the configured initial directory as its working dir (the temp lives in
    // $TMPDIR, but :e/:r/:! should resolve from the user's chosen directory).
    @discardableResult
    static func openScratch() -> EditorWindow? {
        open(path: scratchPath(), cwd: Settings.resolvedInitialDirectory)
    }

    // openScratchTab opens a throwaway temp buffer as a tab in keyWindow's group.
    static func openScratchTab(in keyWindow: NSWindow?) {
        openTab(in: keyWindow, path: scratchPath(), cwd: Settings.resolvedInitialDirectory)
    }

    // existing returns the window already editing path, if any: in its
    // active screen for preference, else in any of its screens.
    private static func existing(path p: String) -> EditorWindow? {
        if p.isEmpty { return nil }
        return windows.first(where: { $0.path == p }) ?? windows.first(where: { $0.edits(p) })
    }

    // openPaths opens one or more files according to Settings.openFilesIn. In tab
    // mode, files join the frontmost window's tab group (or start a new window
    // when none exists). In new-window mode, each file gets its own window.
    // Already-open files are focused in place rather than duplicated.
    static func openPaths(_ paths: [String], cwd: String = "", fifo: String? = nil,
                          silent: Bool = false) {
        let normalized = paths.map { LaunchPath.normalize($0) }
        guard !normalized.isEmpty else { return }
        WaitCoordinator.shared.registerWait(paths: normalized, fifo: fifo)

        switch Settings.openFilesIn {
        case .newWindow:
            for p in normalized {
                if let w = existing(path: p) {
                    w.show(p)
                } else {
                    _ = open(path: p, cwd: cwd, silent: silent)
                }
            }
        case .tab:
            openAsTabs(normalized, in: frontWindow, cwd: cwd, silent: silent)
        }
        WaitCoordinator.shared.checkComplete()
    }

    // frontWindow is the front editor window (its selected tab).
    static var frontWindow: NSWindow? { FrontWindow.among(windows.map { $0.window }) }

    // openSession opens a :gui handoff: session is the path of a session file
    // whose i'th buffer belongs to the i'th file of paths. The files are tabs of
    // one window, as they were screens of one terminal. A file already open
    // keeps the editing in progress on it and is only focused, where it is --
    // the incoming session never overwrites a buffer someone may have unsaved
    // changes in. If the session has unwritten changes to that file too, they
    // get a tab of their own beside it.
    //
    // "pick" opens a window like "new", so that the session, unwritten changes
    // and all, is safe in the app before the user is asked where it should go.
    static func openSession(_ session: String, paths: [String], cwd: String,
                            silent: Bool, active: Int?, place: LaunchPath.SessionWindow?) {
        let normalized = paths.map { LaunchPath.normalize($0) }
        let place = place ?? (Settings.openFilesIn == .tab ? .front : .new)
        let (opened, landed) = openAsTabs(normalized, in: place == .front ? frontWindow : nil,
                                          cwd: cwd, silent: silent, session: session)
        // Land the user on the buffer they were editing, not on whichever tab
        // happened to open last.
        if let i = active, landed.indices.contains(i) {
            landed[i]?.window.makeKeyAndOrderFront(nil)
        }
        if place == .pick {
            WindowPicker.show(moving: opened.map { $0.window },
                              editors: { windows.map { $0.window } },
                              moved: {
                arrangeTabs()
                for w in opened where windows.contains(w) {
                    w.view.updateGeometry()
                    w.view.updateTitle()
                }
            })
        }
    }

    // openAsTabs opens paths as tabs of the given window, or of a new one, and
    // returns the tabs it opened, and for each path the tab it is in now (nil
    // if it could not be opened).
    @discardableResult
    private static func openAsTabs(_ paths: [String], in window: NSWindow?, cwd: String = "",
                                   silent: Bool = false, session: String? = nil)
        -> (opened: [EditorWindow], landed: [EditorWindow?]) {
        var anchor = window
        var opened: [EditorWindow] = []
        var landed: [EditorWindow?] = []
        for (i, p) in paths.enumerated() {
            // Two screens on one file share its buffer: the tab that this
            // session opened for the first one will do.
            let own = opened.first { !p.isEmpty && $0.path == p }
            let other = own == nil ? existing(path: p) : nil
            let beside = other != nil && session.map { sessionModified($0, i) } ?? false
            if let w = own ?? other, !beside {
                w.show(p)
                if session == nil { anchor = w.window }
                landed.append(w)
                continue
            }
            let new = anchor == nil
                ? open(path: p, cwd: cwd, silent: silent, session: session, sessionIndex: i)
                : openTab(in: anchor, path: p, cwd: cwd, silent: silent, session: session, sessionIndex: i)
            landed.append(new)
            if let w = new {
                anchor = w.window // the next one goes after it
                opened.append(w)
                if beside {
                    w.view.documentTitle += " (from terminal)" // two tabs of one name
                    w.view.updateTitle()
                }
            }
        }
        return (opened, landed)
    }

    // sessionModified reports whether buffer i of a session has unwritten changes.
    private static func sessionModified(_ session: String, _ i: Int) -> Bool {
        session.withCString {
            GoviSessionModified(UnsafeMutablePointer(mutating: $0), Int32(i)) != 0
        }
    }

    // arrangeTabs gives every tab the cut buffers of the window it is in now.
    static func arrangeTabs() {
        TabBuffers.arrange(windows.map { ($0.view.handle, $0.window) })
    }

    // openTab presents path as a new tab in keyWindow's tab group, or as a
    // standalone window if there is no key window to tab into.
    @discardableResult
    static func openTab(in keyWindow: NSWindow?, path: String, cwd: String = "", silent: Bool = false,
                        session: String? = nil, sessionIndex: Int = 0) -> EditorWindow? {
        guard let w = make(path: path, cwd: cwd, silent: silent,
                           session: session, sessionIndex: sessionIndex) else { return nil }
        if let key = keyWindow, key !== w.window {
            key.addTabbedWindow(w.window, ordered: .above)
            EditorWindow.arrangeTabs()
            w.window.makeKeyAndOrderFront(nil)
            w.window.makeFirstResponder(w.view)
            w.view.updateGeometry()
            w.view.updateTitle()
        } else {
            w.showStandalone()
        }
        return w
    }

    private init(handle: Int64, path: String) {
        self.path = LaunchPath.normalize(path)
        self.tempFileToDelete = LaunchPath.isGoviTempFile(self.path) ? self.path : nil
        let size = GoviView.contentSize(
            textRows: Settings.defaultTextRows, cols: Settings.defaultColumns)
        let frame = NSRect(x: 0, y: 0, width: size.width, height: size.height)
        window = NSWindow(
            contentRect: frame,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered, defer: false)
        view = GoviView(frame: frame, handle: handle)
        super.init()
        view.documentTitle = LaunchPath.displayTitle(for: self.path)
        view.fileChanged = { [weak self] file in self?.fileChanged(file) }
        window.contentView = view
        window.delegate = self
        window.isReleasedWhenClosed = false
        // Native macOS tabbing: a shared identifier lets these windows be tabbed
        // together and dragged between windows; .automatic respects the user's
        // "prefer tabs" setting for Cmd-N while still allowing explicit tabs.
        window.tabbingIdentifier = "govi"
        // Tabbing stays .automatic: where new files open is openFilesIn's job
        // (openPaths), and the bar's visibility is reconciled per
        // Settings.alwaysShowTabBar (GoviView.reconcileTabBar). .disallowed
        // would gray out the Show/Hide Tab Bar menu items and pin the bar in
        // whatever state it was in.
        window.tabbingMode = .automatic
    }

    // showStandalone shows the window. alone keeps macOS from making it a tab of
    // the front window, which it does with "Prefer tabs: Always".
    private func showStandalone(alone: Bool = false) {
        // Start cascading from the top-left of the main screen's visible area
        // (below the menu bar), not the bottom-left corner of the display.
        if EditorWindow.cascadePoint == .zero, let vf = NSScreen.main?.visibleFrame {
            EditorWindow.cascadePoint = NSPoint(x: vf.minX + 20, y: vf.maxY - 20)
        }
        EditorWindow.cascadePoint = window.cascadeTopLeft(from: EditorWindow.cascadePoint)
        if alone { window.tabbingMode = .disallowed }
        window.makeKeyAndOrderFront(nil)
        window.tabbingMode = .automatic
        EditorWindow.arrangeTabs()
        window.makeFirstResponder(view)
        fitWindowToGrid()
        view.updateGeometry()
        view.updateTitle()
        // The macOS tab bar (with "prefer tabs" on) appears as the window is
        // ordered front and steals editor rows; re-fit on the next tick once it
        // has been laid out.
        DispatchQueue.main.async { [weak self] in self?.fitWindowToGrid() }
    }

    // fitWindowToGrid grows/shrinks the window so the editor's content area is
    // exactly the configured rows x cols, compensating for chrome that steals
    // space after the window is shown -- notably the macOS tab bar. The top edge
    // stays fixed.
    private func fitWindowToGrid() {
        window.layoutIfNeeded()
        let desired = GoviView.contentSize(
            textRows: Settings.defaultTextRows, cols: Settings.defaultColumns)
        let deltaH = desired.height - view.bounds.height
        let deltaW = desired.width - view.bounds.width
        if abs(deltaH) < 0.5 && abs(deltaW) < 0.5 { return }
        var f = window.frame
        f.origin.y -= deltaH // keep the top edge fixed as the window grows down
        f.size.width += deltaW
        f.size.height += deltaH
        // Growing downward can push the window off the bottom of the screen; keep
        // it within the visible frame.
        if let vf = (window.screen ?? NSScreen.main)?.visibleFrame {
            if f.maxY > vf.maxY { f.origin.y = vf.maxY - f.size.height }
            if f.minY < vf.minY { f.origin.y = vf.minY }
            if f.maxX > vf.maxX { f.origin.x = vf.maxX - f.size.width }
            if f.minX < vf.minX { f.origin.x = vf.minX }
        }
        window.setFrame(f, display: true)
    }

    func windowDidBecomeKey(_ notification: Notification) {
        FrontWindow.lastKey = window
        EditorWindow.arrangeTabs() // the tab may have been dragged here
        view.syncWorkingDirectory()
        view.updateTitle()
        view.needsDisplay = true // refill the cursor (hollow box -> filled)
    }

    func windowDidResignKey(_ notification: Notification) {
        view.needsDisplay = true // hollow the box cursor while unfocused
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        // Mid-command (an Apple event or a timer in the command's pump):
        // ask again once the command is done, with its result to judge by
        // (D441).
        if view.engineBusy {
            view.afterCommand { [weak self] in self?.window.performClose(nil) }
            return false
        }
        return confirmClose()
    }

    func windowWillClose(_ notification: Notification) {
        let closedPath = path
        GoviClose(view.handle)
        EditorWindow.windows.remove(self)
        EditorWindow.arrangeTabs()
        WaitCoordinator.shared.editorClosed(path: closedPath)
        if let tmp = tempFileToDelete {
            try? FileManager.default.removeItem(atPath: tmp)
        }
    }

    // confirmQuit prompts for every modified window before the app terminates
    // (Cmd-Q), returning false if the user cancels any prompt. Mirrors :q's
    // unsaved-changes check, which Cmd-Q would otherwise bypass.
    static func confirmQuit() -> Bool {
        // A window still running a command cannot be asked about or saved
        // yet: quit again once it is done (D441).
        if let busy = windows.first(where: { $0.view.engineBusy }) {
            busy.view.afterCommand { NSApp.terminate(nil) }
            return false
        }
        for w in windows where GoviUnsaved(w.view.handle) != 0 {
            w.window.makeKeyAndOrderFront(nil) // show which document is prompting
            if !w.confirmClose() { return false }
        }
        return true
    }

    // confirmClose returns true when the window/tab may close. When
    // Settings.warnOnUnsavedClose is set, the user is asked to save, discard,
    // or cancel for each file the close would lose text of. That is every
    // such file of the tab, not the active screen's alone: closing the tab
    // ends its other split screens and its background screens too.
    private func confirmClose() -> Bool {
        // A temp buffer with content counts even when "unmodified" (after :w),
        // since closing still discards the throwaway -- like :q.
        if !Settings.warnOnUnsavedClose || GoviUnsaved(view.handle) == 0 {
            return true
        }
        GoviCloseCheckBegin(view.handle)
        while true {
            let next = GoviCloseCheckNext(view.handle)
            if next == 0 { return true }
            // The file asked about is now the active screen, if it is
            // displayed: show it behind the question. (Below zero, a command
            // is running and nothing could be asked: do not close.)
            view.refresh()
            if next < 0 || !confirmCloseFile() {
                GoviClearQuit(view.handle)
                view.refresh()
                return false
            }
        }
    }

    // confirmCloseFile asks about the file the close check is at, and saves
    // it if asked to. It returns false when the close is not to go on:
    // Cancel, or a save that failed.
    private func confirmCloseFile() -> Bool {
        let name = view.bridgeString(GoviCloseCheckName(view.handle))
        let kind = GoviCloseCheckKind(view.handle)
        let temporary = kind & 1 != 0
        let background = kind & 2 != 0

        let alert = NSAlert()
        alert.alertStyle = .warning
        if temporary {
            // A govi -g temp buffer has no real file name; writing it is pointless
            // (it is deleted on close), so make the discard explicit and offer
            // Save As rather than a misleading plain Save.
            alert.messageText = "This is a temporary buffer with no file name."
            alert.informativeText = "Its contents will be discarded when it closes. Save them to a file?"
            alert.addButton(withTitle: "Save As…")
            alert.addButton(withTitle: "Discard")
            alert.addButton(withTitle: "Cancel")
        } else {
            let displayName = name.isEmpty ? "Untitled" : (name as NSString).lastPathComponent
            alert.messageText = "Do you want to save the changes made to “\(displayName)”?"
            alert.informativeText = "Your changes will be lost if you don't save them."
            alert.addButton(withTitle: "Save")
            alert.addButton(withTitle: "Don't Save")
            alert.addButton(withTitle: "Cancel")
        }
        if background {
            alert.informativeText += " It is in a background screen of this tab."
        }

        switch alert.runModal() {
        case .alertFirstButtonReturn:
            return saveClosing(name: name, rename: temporary || name.isEmpty)
        case .alertSecondButtonReturn:
            return true
        default:
            return false
        }
    }

    // saveClosing writes the file the close check is at: to its own name, or,
    // for a buffer that has none worth keeping (rename), to one the user
    // chooses. Returns false on error or cancel.
    private func saveClosing(name: String, rename: Bool) -> Bool {
        var target = ""
        if rename {
            let panel = savePanel(named: name)
            guard panel.runModal() == .OK, let url = panel.url else { return false }
            target = (url.path as NSString).standardizingPath
        }
        let failed = target.isEmpty
            ? GoviCloseCheckSave(view.handle, nil) != 0
            : target.withCString { GoviCloseCheckSave(view.handle, UnsafeMutablePointer(mutating: $0)) != 0 }
        if failed {
            reportSaveFailure(of: target.isEmpty ? name : target)
            return false
        }
        return true
    }

    // reportSaveFailure says that a save failed, and why, in the editor's own
    // words (GoviSaveError): Cmd-S refuses what :w refuses.
    private func reportSaveFailure(of target: String) {
        let alert = NSAlert()
        alert.messageText = "The document could not be saved."
        var why = view.bridgeString(GoviSaveError(view.handle))
        let hint = "; use ! to override"
        if why.hasSuffix(hint) {
            why = String(why.dropLast(hint.count)) + ". To write it anyway, type :w! in the editor."
        }
        if !why.isEmpty {
            alert.informativeText = why
        } else if target.isEmpty {
            alert.informativeText = "No file name."
        } else {
            alert.informativeText = "“\(target)” could not be written."
        }
        alert.alertStyle = .warning
        alert.runModal()
    }

    // save writes the buffer with :w (current file). Returns false on error.
    @discardableResult
    func save() -> Bool {
        if view.engineBusy {
            // Not a half-done buffer: save once the command is done (D441).
            view.afterCommand { [weak self] in self?.save() }
            return false
        }
        if GoviSave(view.handle, nil) != 0 {
            reportSaveFailure(of: path)
            return false
        }
        view.refresh() // the message line says what was written, as after :w
        return true
    }

    // saveAs prompts for a destination and saves there (:f name then :w).
    // Cancel is a no-op. Returns false on error or cancel.
    @discardableResult
    func saveAs() -> Bool {
        if view.engineBusy {
            view.afterCommand { [weak self] in self?.saveAs() }
            return false
        }
        let panel = savePanel(named: path)
        guard panel.runModal() == .OK, let url = panel.url else { return false }
        return writeBuffer(path: url.path)
    }

    // savePanel is a save panel in the tab's working directory, offering the
    // name of the file at name.
    private func savePanel(named name: String) -> NSSavePanel {
        let panel = NSSavePanel()
        panel.canCreateDirectories = true
        if let c = GoviCwd(view.handle) {
            let dir = String(cString: c)
            GoviFree(c)
            if !dir.isEmpty {
                panel.directoryURL = URL(fileURLWithPath: dir)
            }
        }
        panel.nameFieldStringValue = LaunchPath.displayTitle(for: name)
        return panel
    }

    // writeBuffer saves to path via GoviSaveAs (:f then :w).
    @discardableResult
    private func writeBuffer(path target: String) -> Bool {
        let std = (target as NSString).standardizingPath
        let saved = std.withCString { ptr in
            GoviSaveAs(view.handle, UnsafeMutablePointer(mutating: ptr)) == 0
        }
        if !saved {
            reportSaveFailure(of: std)
            return false
        }
        path = std
        view.documentTitle = LaunchPath.displayTitle(for: path)
        view.refresh()
        return true
    }
}

// LaunchPath reads the validated, one-shot govi:// launch payload and normalizes
// file paths from it and from macOS open-documents (Finder) events.
enum LaunchPath {
    private static var supportDir: URL {
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("GoVi", isDirectory: true)
    }

    // launchDir is the fixed directory the launcher drops govi:// payloads in.
    // The app only ever reads payloads from here, so a crafted govi:// URL can't
    // make it read an arbitrary file.
    static var launchDirURL: URL {
        supportDir.appendingPathComponent("launch", isDirectory: true)
    }

    struct LaunchPayload {
        var cwd = ""
        var silent = false
        var files: [String] = []
        var fifo: String?
        // state is a :gui session file in the launch dir, holding the terminal
        // session's buffers (unwritten changes included) for the files above.
        var state: String?
        // active indexes the file that had the cursor in the handed-over
        // session; its tab is the one to focus. nil: focus whatever opens last.
        var active: Int?
        // window is where a :gui session goes. nil: as Settings.openFilesIn says.
        var window: SessionWindow?
    }

    // The arguments of :gui.
    enum SessionWindow: String { case front, new, pick }

    // payloadMaxAge is how long a ctx- file still counts as a launch in
    // progress. `govi -g` writes it and runs `open` immediately; a cold start
    // finds it by scanning this directory because the open URL event is
    // unreliable, and two minutes covers that start. Anything older was left
    // by a launch that never finished (the launcher died, or an older govi
    // failed `open` and did not clean up). Replaying it would open files the
    // user is no longer asking for. A token delivered by URL is not aged:
    // consumePayload still reads it.
    private static let payloadMaxAge: TimeInterval = 120

    // pendingPayloadTokens lists payloads the launcher left in the fixed dir.
    // Used on cold launch, where the open/URL Apple Event is unreliable but the
    // payload is already on disk (the launcher writes it before `open`).
    // A payload older than payloadMaxAge is deleted, along with the session
    // file and wait FIFO it names, and is not returned. The user's files are
    // left alone.
    static func pendingPayloadTokens() -> [String] {
        guard let names = try? FileManager.default.contentsOfDirectory(atPath: launchDirURL.path)
        else { return [] }
        var live: [String] = []
        for name in names where name.hasPrefix("ctx-") {
            if payloadIsStale(name) {
                discardStalePayload(name)
                continue
            }
            live.append(name)
        }
        return live
    }

    private static func payloadIsStale(_ name: String) -> Bool {
        let path = launchDirURL.appendingPathComponent(name, isDirectory: false).path
        guard let attrs = try? FileManager.default.attributesOfItem(atPath: path),
              let modified = attrs[.modificationDate] as? Date else {
            return false
        }
        return Date().timeIntervalSince(modified) > payloadMaxAge
    }

    // discardStalePayload removes a leftover payload. The session file it
    // names is removed only when the name is a real state- file in the launch
    // directory; a wait FIFO is unlinked only when it is actually a FIFO.
    private static func discardStalePayload(_ name: String) {
        let url = launchDirURL.appendingPathComponent(name, isDirectory: false)
        if let text = try? String(contentsOf: url, encoding: .utf8) {
            for line in text.split(whereSeparator: \.isNewline) {
                guard let eq = line.firstIndex(of: "=") else { continue }
                let key = String(line[..<eq])
                let val = String(line[line.index(after: eq)...])
                switch key {
                case "state":
                    if let path = sessionPath(val) {
                        try? FileManager.default.removeItem(atPath: path)
                    }
                case "fifo":
                    unlinkFifo(val)
                default:
                    break
                }
            }
        }
        try? FileManager.default.removeItem(at: url)
    }

    private static func unlinkFifo(_ path: String) {
        var st = stat()
        guard stat(path, &st) == 0, (st.st_mode & S_IFMT) == S_IFIFO else { return }
        _ = unlink(path)
    }

    // consumePayload validates a govi:// token, reads the one-shot payload from
    // the fixed launch dir, deletes it, and returns its data. The token must be a
    // bare "ctx-..." name (no path separators) resolving to a regular file
    // directly inside launchDir; anything else is rejected. The payload is pure
    // data -- the app only opens the listed files and never writes or executes
    // anything from it.
    static func consumePayload(token: String) -> LaunchPayload? {
        guard token.range(of: "^ctx-[A-Za-z0-9]+$", options: .regularExpression) != nil else {
            return nil
        }
        let url = launchDirURL.appendingPathComponent(token, isDirectory: false)
        guard url.deletingLastPathComponent().standardizedFileURL.path
                == launchDirURL.standardizedFileURL.path,
              let text = try? String(contentsOf: url, encoding: .utf8) else {
            return nil
        }
        try? FileManager.default.removeItem(at: url) // one-shot
        var p = LaunchPayload()
        for line in text.split(whereSeparator: \.isNewline) {
            guard let eq = line.firstIndex(of: "=") else { continue }
            let key = String(line[..<eq])
            let val = String(line[line.index(after: eq)...])
            switch key {
            case "cwd": p.cwd = val
            case "silent": p.silent = (val == "1")
            case "file": p.files.append(normalize(val))
            case "fifo": p.fifo = val
            case "state": p.state = sessionPath(val)
            case "active": p.active = Int(val)
            case "window": p.window = SessionWindow(rawValue: val)
            default: break
            }
        }
        return p
    }

    // sessionPath validates a payload's session-file name the way a payload token
    // is validated -- a bare "state-..." name resolving to a regular file
    // directly inside the fixed launch dir -- so a crafted govi:// URL cannot
    // point the app at an arbitrary file to load a session from.
    static func sessionPath(_ name: String) -> String? {
        guard name.range(of: "^state-[A-Za-z0-9]+$", options: .regularExpression) != nil else {
            return nil
        }
        let url = launchDirURL.appendingPathComponent(name, isDirectory: false)
        guard url.deletingLastPathComponent().standardizedFileURL.path
                == launchDirURL.standardizedFileURL.path,
              (try? url.checkResourceIsReachable()) == true else {
            return nil
        }
        return url.path
    }

    // isGoviTempFile reports whether path is a temp file `govi -g` (no files)
    // created for an empty editor (nvi-style vi.XXXXXX in the temp dir). Such a
    // file is deleted when its window/tab closes.
    static func isGoviTempFile(_ path: String) -> Bool {
        guard (path as NSString).lastPathComponent.hasPrefix("vi.") else { return false }
        let parent = URL(fileURLWithPath: (path as NSString).deletingLastPathComponent).standardizedFileURL.path
        return parent == URL(fileURLWithPath: NSTemporaryDirectory()).standardizedFileURL.path
    }

    // displayTitle is the name shown in the window title bar and tab label. Temp
    // buffers keep their vi.XXXXXX path in the engine (status line, :f) but read
    // as "Untitled" in chrome.
    static func displayTitle(for path: String) -> String {
        if path.isEmpty || isGoviTempFile(normalize(path)) { return "Untitled" }
        return (path as NSString).lastPathComponent
    }

    static func normalize(_ path: String) -> String {
        if path.isEmpty { return "" } // no file: stay empty, don't become the cwd
        let p = (path as NSString).standardizingPath
        if (p as NSString).isAbsolutePath { return p }
        let procCwd = FileManager.default.currentDirectoryPath
        if !procCwd.isEmpty {
            return (procCwd as NSString).appendingPathComponent(p)
        }
        return p
    }

    static func pathFromOpenURL(_ url: URL) -> String {
        normalize(url.standardizedFileURL.path)
    }
}

// WaitCoordinator unblocks `govi -G` launchers. Each -G invocation records a
// FIFO in launch-wait and is tracked as an independent session over only the
// files that invocation opened; its FIFO is signaled (opened for writing) once
// none of those files remain open in any window/tab. Later invocations -- with
// or without -G -- start their own session (or none) and never extend an
// existing one, so closing just the -G file releases its launcher.
final class WaitCoordinator {
    static let shared = WaitCoordinator()

    private struct Session {
        let fifo: String
        let paths: Set<String>
    }
    private var sessions: [Session] = []
    private let lock = NSLock()

    // registerWait starts a wait session when the just-launched invocation
    // recorded a FIFO in launch-wait; paths are the files it opened. Invocations
    // without -G leave no launch-wait and add no session. It is called before the
    // windows exist, so completion is first evaluated by the checkComplete() that
    // openPaths runs after opening them.
    func registerWait(paths: [String], fifo: String?) {
        lock.lock()
        defer { lock.unlock() }
        guard let fifo = fifo, !fifo.isEmpty else { return }
        sessions.append(Session(fifo: fifo, paths: Set(paths)))
    }

    func editorClosed(path: String) {
        lock.lock()
        defer { lock.unlock() }
        checkLocked()
    }

    func checkComplete() {
        lock.lock()
        defer { lock.unlock() }
        checkLocked()
    }

    // checkLocked signals and drops every session whose files are all closed.
    private func checkLocked() {
        sessions = sessions.filter { session in
            if session.paths.contains(where: { EditorWindow.anyEditing(path: $0) }) {
                return true // still waiting on at least one open file
            }
            signal(fifo: session.fifo)
            return false
        }
    }

    private func signal(fifo: String) {
        DispatchQueue.global(qos: .utility).async {
            // Only ever signal a real FIFO: never open/write/truncate a regular
            // file, even though the path comes from a fixed-location payload.
            var st = stat()
            guard stat(fifo, &st) == 0, (st.st_mode & S_IFMT) == S_IFIFO else { return }
            let fd = open(fifo, O_WRONLY)
            if fd >= 0 {
                var byte: UInt8 = 0
                _ = write(fd, &byte, 1)
                close(fd)
            }
            unlink(fifo)
        }
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    // Queued during a cold launch (handled in finishColdLaunch): file URLs from
    // Finder, and govi:// launch tokens from the `govi -g` launcher.
    private var pendingOpenPaths: [String] = []
    private var pendingLaunchTokens: [String] = []
    private var coldLaunchComplete = false

    // launchToken extracts the ctx token from a govi://open?ctx=... URL.
    private func launchToken(from url: URL) -> String {
        guard let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
              let val = comps.queryItems?.first(where: { $0.name == "ctx" })?.value
        else { return "" }
        return val
    }

    // handleLaunch reads a validated one-shot payload and opens its files with the
    // launcher's cwd (and -G FIFO). Data only: it never writes or runs anything.
    private func handleLaunch(_ token: String) {
        guard let p = LaunchPath.consumePayload(token: token), !p.files.isEmpty else { return }
        guard let state = p.state else {
            EditorWindow.openPaths(p.files, cwd: p.cwd, fifo: p.fifo, silent: p.silent)
            return
        }
        EditorWindow.openSession(state, paths: p.files, cwd: p.cwd, silent: p.silent,
                                 active: p.active, place: p.window)
        // The session file is one-shot like the payload: every buffer has been
        // loaded into its window, and it holds text that was never written to
        // disk, so it does not outlive the handoff -- on disk or in the
        // engine's parse cache.
        state.withCString { GoviReleaseSession(UnsafeMutablePointer(mutating: $0)) }
        try? FileManager.default.removeItem(atPath: state)
    }

    func applicationWillFinishLaunching(_ notification: Notification) {
        // Custom URL schemes (govi://) are delivered as a kAEGetURL Apple Event,
        // not via application(_:open:). Register early so a cold-launch URL is
        // caught.
        NSAppleEventManager.shared().setEventHandler(
            self,
            andSelector: #selector(handleGetURL(_:withReplyEvent:)),
            forEventClass: AEEventClass(kInternetEventClass),
            andEventID: AEEventID(kAEGetURL))
    }

    @objc func handleGetURL(_ event: NSAppleEventDescriptor, withReplyEvent: NSAppleEventDescriptor) {
        guard let s = event.paramDescriptor(forKeyword: AEKeyword(keyDirectObject))?.stringValue,
              let url = URL(string: s), url.scheme == "govi" else { return }
        let token = launchToken(from: url)
        if coldLaunchComplete { handleLaunch(token) } else { pendingLaunchTokens.append(token) }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Files passed by direct exec (GoVi.app/Contents/MacOS/GoVi file ...).
        let cwd = FileManager.default.currentDirectoryPath
        let paths = CommandLine.arguments.dropFirst().map { arg -> String in
            LaunchPath.normalize((arg as NSString).isAbsolutePath ? arg : "\(cwd)/\(arg)")
        }
        if !paths.isEmpty {
            EditorWindow.openPaths(Array(paths))
        }
        // Defer twice so launch-files is written and any open event is queued
        // before we create an empty window.
        DispatchQueue.main.async {
            DispatchQueue.main.async {
                self.finishColdLaunch()
            }
        }
        NSApp.activate(ignoringOtherApps: true)
    }

    private func finishColdLaunch() {
        // Cold-launch open/URL Apple Events are unreliable, so besides any token
        // delivered via application(_:open:), pick up the payload the launcher
        // already wrote to disk. URL tokens go first: pendingPayloadTokens
        // drops a payload older than payloadMaxAge, and a slow cold start must
        // not discard a launch whose URL already arrived. consumePayload is
        // one-shot, so a token seen both ways still opens exactly once.
        let urlTokens = pendingLaunchTokens
        pendingLaunchTokens.removeAll()
        for token in urlTokens { handleLaunch(token) }
        for token in LaunchPath.pendingPayloadTokens() { handleLaunch(token) }
        if !pendingOpenPaths.isEmpty {
            EditorWindow.openPaths(pendingOpenPaths)
        }
        pendingOpenPaths.removeAll()
        coldLaunchComplete = true
        if !EditorWindow.anyOpen {
            EditorWindow.openScratch()
        }
    }

    // applicationShouldHandleReopen fires when `open`-ing an already-running app
    // (and on Dock clicks). `govi -g` with no files leaves a sentinel so it opens
    // a fresh empty editor even when windows are already open; a plain reopen with
    // no windows opens one too.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        if !hasVisibleWindows {
            EditorWindow.openScratch()
        }
        return true
    }

    // application(_:open:) receives both govi://open?ctx=... launch URLs (from the
    // `govi -g` launcher; routed here by LaunchServices, cold or already running)
    // and plain file URLs (Finder double-clicks / drags). Launch URLs carry their
    // context in a validated one-shot payload; file URLs open with the default cwd.
    func application(_ application: NSApplication, open urls: [URL]) {
        var filePaths: [String] = []
        for url in urls {
            if url.scheme == "govi" {
                let token = launchToken(from: url)
                if coldLaunchComplete { handleLaunch(token) } else { pendingLaunchTokens.append(token) }
            } else if url.isFileURL {
                filePaths.append(LaunchPath.pathFromOpenURL(url))
            }
        }
        if !filePaths.isEmpty {
            if coldLaunchComplete { EditorWindow.openPaths(filePaths) } else { pendingOpenPaths.append(contentsOf: filePaths) }
        }
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    // applicationShouldTerminate gives Cmd-Q the same unsaved-changes check as
    // :q / closing a window, instead of quitting and losing modified buffers.
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        EditorWindow.confirmQuit() ? .terminateNow : .terminateCancel
    }

    // File > New: a new window on a throwaway temp buffer (like nvi / govi -g).
    @objc func newWindow(_ sender: Any?) {
        EditorWindow.openScratch()
    }

    // tabHost is the window a new tab goes to: the front editor window, also when
    // the keyboard is in Settings or the window list of :gui pick.
    private var tabHost: NSWindow? {
        NSApp.keyWindow == nil ? nil : EditorWindow.frontWindow
    }

    // File > New Tab: a throwaway temp buffer as a tab in the current window's group.
    @objc func newTab(_ sender: Any?) {
        EditorWindow.openScratchTab(in: tabHost)
    }

    // The "+" button in the tab bar routes here through the responder chain
    // when no editor view is in it (GoviView.newWindowForTab otherwise).
    @objc func newWindowForTab(_ sender: Any?) {
        EditorWindow.openScratchTab(in: tabHost)
    }

    // About GoVi: the standard panel. The name, version, icon and copyright
    // come from Info.plist. Without .version the panel would repeat the
    // version in parentheses, CFBundleVersion being the same.
    @objc func showAbout(_ sender: Any?) {
        let centered = NSMutableParagraphStyle()
        centered.alignment = .center
        let credits = NSAttributedString(
            string: "A reimplementation in Go of nvi, Keith Bostic's version of vi.",
            attributes: [.font: NSFont.systemFont(ofSize: NSFont.smallSystemFontSize),
                         .foregroundColor: NSColor.labelColor, .paragraphStyle: centered])
        NSApp.orderFrontStandardAboutPanel(options: [.credits: credits, .version: ""])
        NSApp.activate(ignoringOtherApps: true)
    }

    // Settings… (Cmd-,)
    @objc func showSettings(_ sender: Any?) {
        SettingsWindowController.shared.show()
    }

    // Edit > Spelling > Check Spelling While Typing.
    @objc func toggleSpelling(_ sender: Any?) {
        Settings.spellChecking.toggle()
    }

    // View > Increase/Decrease Font Size (Cmd-= / Cmd--). Settings clamps to the
    // allowed range and posts a change that resizes each window to keep its grid.
    @objc func increaseFontSize(_ sender: Any?) {
        Settings.fontSize = Settings.fontSize + 1
    }

    @objc func decreaseFontSize(_ sender: Any?) {
        Settings.fontSize = Settings.fontSize - 1
    }

    func validateMenuItem(_ item: NSMenuItem) -> Bool {
        if item.action == #selector(toggleSpelling(_:)) {
            item.state = Settings.spellChecking ? .on : .off
        }
        return true
    }

    // File > Save (Cmd-S): same as :w.
    @objc func saveDocument(_ sender: Any?) {
        EditorWindow.keyEditor()?.save()
    }

    // File > Save As… (Shift-Cmd-S): :f name then :w.
    @objc func saveDocumentAs(_ sender: Any?) {
        EditorWindow.keyEditor()?.saveAs()
    }

    // File > Open…: choose one or more files (placement follows Settings).
    @objc func openWindow(_ sender: Any?) {
        let panel = NSOpenPanel()
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = true
        panel.begin { response in
            guard response == .OK else { return }
            EditorWindow.openPaths(panel.urls.map { $0.path })
        }
    }
}

// Build the main menu. The app and Edit items use standard responder-chain
// selectors; File > New/Open target the app delegate.
func makeMenu(target: AppDelegate) -> NSMenu {
    let mainMenu = NSMenu()
    let name = ProcessInfo.processInfo.processName

    // Application menu.
    let appItem = NSMenuItem()
    mainMenu.addItem(appItem)
    let appMenu = NSMenu()
    appItem.submenu = appMenu
    let aboutItem = appMenu.addItem(withTitle: "About \(name)",
                                    action: #selector(AppDelegate.showAbout(_:)), keyEquivalent: "")
    aboutItem.target = target
    appMenu.addItem(NSMenuItem.separator())
    let settingsItem = appMenu.addItem(withTitle: "Settings…",
                                       action: #selector(AppDelegate.showSettings(_:)), keyEquivalent: ",")
    settingsItem.target = target
    appMenu.addItem(NSMenuItem.separator())
    appMenu.addItem(withTitle: "Quit \(name)",
                    action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")

    // File menu.
    let fileItem = NSMenuItem()
    mainMenu.addItem(fileItem)
    let fileMenu = NSMenu(title: "File")
    fileItem.submenu = fileMenu
    let newItem = fileMenu.addItem(withTitle: "New", action: #selector(AppDelegate.newWindow(_:)), keyEquivalent: "n")
    newItem.target = target
    let tabItem = fileMenu.addItem(withTitle: "New Tab", action: #selector(AppDelegate.newTab(_:)), keyEquivalent: "t")
    tabItem.target = target
    let openItem = fileMenu.addItem(withTitle: "Open…", action: #selector(AppDelegate.openWindow(_:)), keyEquivalent: "o")
    openItem.target = target
    let saveItem = fileMenu.addItem(withTitle: "Save", action: #selector(AppDelegate.saveDocument(_:)), keyEquivalent: "s")
    saveItem.target = target
    let saveAsItem = fileMenu.addItem(withTitle: "Save As…", action: #selector(AppDelegate.saveDocumentAs(_:)), keyEquivalent: "S")
    saveAsItem.keyEquivalentModifierMask = [.command, .shift]
    saveAsItem.target = target
    fileMenu.addItem(NSMenuItem.separator())
    fileMenu.addItem(withTitle: "Close Window", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")

    // Edit menu: Cut/Copy/Paste/Select All route through the responder chain to
    // GoviView's overrides.
    let editItem = NSMenuItem()
    mainMenu.addItem(editItem)
    let editMenu = NSMenu(title: "Edit")
    editItem.submenu = editMenu
    editMenu.addItem(withTitle: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
    editMenu.addItem(withTitle: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
    editMenu.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
    editMenu.addItem(NSMenuItem.separator())
    editMenu.addItem(withTitle: "Select All", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
    editMenu.addItem(NSMenuItem.separator())
    let spellingItem = NSMenuItem(title: "Spelling", action: nil, keyEquivalent: "")
    let spellingMenu = NSMenu(title: "Spelling")
    spellingItem.submenu = spellingMenu
    let checkItem = spellingMenu.addItem(withTitle: "Check Spelling While Typing",
                                         action: #selector(AppDelegate.toggleSpelling(_:)), keyEquivalent: "")
    checkItem.target = target
    editMenu.addItem(spellingItem)

    // View menu: font size. Cmd-= grows, Cmd-- shrinks (by 1 point); each open
    // window resizes to keep its rows x cols.
    let viewItem = NSMenuItem()
    mainMenu.addItem(viewItem)
    let viewMenu = NSMenu(title: "View")
    viewItem.submenu = viewMenu
    let biggerItem = viewMenu.addItem(withTitle: "Increase Font Size",
                                      action: #selector(AppDelegate.increaseFontSize(_:)), keyEquivalent: "=")
    biggerItem.target = target
    let smallerItem = viewMenu.addItem(withTitle: "Decrease Font Size",
                                       action: #selector(AppDelegate.decreaseFontSize(_:)), keyEquivalent: "-")
    smallerItem.target = target

    // Window menu. AppKit fills it with the window list and, because the windows
    // use native tabbing, the tab commands (Show Tab Bar, Show All Tabs, Merge
    // All Windows, Move Tab to New Window).
    let windowItem = NSMenuItem()
    mainMenu.addItem(windowItem)
    let windowMenu = NSMenu(title: "Window")
    windowItem.submenu = windowMenu
    windowMenu.addItem(withTitle: "Minimize", action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
    windowMenu.addItem(withTitle: "Zoom", action: #selector(NSWindow.performZoom(_:)), keyEquivalent: "")
    NSApplication.shared.windowsMenu = windowMenu

    return mainMenu
}

// applyModeDefault pushes the Settings selection mode to the bridge so engines
// created next (new windows) start with it, before their LoadStartup.
func applyModeDefault() {
    Settings.selectionMode.rawValue.withCString {
        GoviSetDefaultMode(UnsafeMutablePointer(mutating: $0))
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.regular)
let delegate = AppDelegate()
app.delegate = delegate
app.mainMenu = makeMenu(target: delegate)
applyModeDefault()
// Look for recovery files after a window is up, not inside GoviStart, so a
// slow look shows its message and ^C stops it (GoviView.recoveryCheckPending).
GoviSetDeferRecoveryCheck(1)
NotificationCenter.default.addObserver(
    forName: Settings.changed, object: nil, queue: .main) { _ in applyModeDefault() }
app.run()
