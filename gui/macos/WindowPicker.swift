import AppKit

// WindowPicker is the list `:gui pick` shows: which window should the session
// go to? The session is in a window of its own by then, so nothing depends on
// the answer, and closing the list leaves it there.
//
// Selecting a row brings that window up to be looked at; nothing moves until
// the choice is confirmed. Cmd-` steps through the windows as it does
// elsewhere, and clicking a window selects it, but the list keeps the keyboard
// so that Return and Escape are always its own.
final class WindowPicker: NSObject, NSTableViewDataSource, NSTableViewDelegate, NSWindowDelegate {
    private(set) static var current: WindowPicker?

    // A window to choose: its tabs, in order.
    private typealias Choice = [NSWindow]

    private let moving: [NSWindow]
    private let editors: () -> [NSWindow]
    private let moved: () -> Void
    private var choices: [Choice] = [] // the session's own window is first
    private var following = false      // selecting a row without raising its window
    private var peeked: NSWindow?      // a minimized window opened to be looked at

    let panel: NSPanel
    let table = NSTableView()

    // show asks where the tabs in moving should go. editors lists all the open
    // editor tabs, and moved is called once the tabs have a new window. With no
    // other window there is nothing to ask.
    static func show(moving: [NSWindow], editors: @escaping () -> [NSWindow],
                     moved: @escaping () -> Void) {
        current?.panel.close()
        guard !moving.isEmpty else { return }
        let p = WindowPicker(moving: moving, editors: editors, moved: moved)
        guard p.choices.count > 1 else { return }
        current = p
        p.listen()
        p.panel.center()
        p.panel.makeKeyAndOrderFront(nil)
    }

    private init(moving: [NSWindow], editors: @escaping () -> [NSWindow],
                 moved: @escaping () -> Void) {
        self.moving = moving
        self.editors = editors
        self.moved = moved
        panel = NSPanel(contentRect: NSRect(x: 0, y: 0, width: 460, height: 260),
                        styleMask: [.titled, .closable, .resizable], backing: .buffered, defer: false)
        super.init()
        panel.title = "Move Session to Window"
        panel.isReleasedWhenClosed = false
        panel.isFloatingPanel = true // stays above the windows it brings up
        panel.tabbingMode = .disallowed
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        panel.delegate = self
        buildContent()
        reload()
    }

    // listen starts following the windows and Cmd-`. finish ends it.
    private func listen() {
        let nc = NotificationCenter.default
        nc.addObserver(self, selector: #selector(windowBecameKey(_:)),
                       name: NSWindow.didBecomeKeyNotification, object: nil)
        nc.addObserver(self, selector: #selector(windowClosing(_:)),
                       name: NSWindow.willCloseNotification, object: nil)
        keyMonitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] ev in
            guard let self, ev.window === self.panel, let by = Self.cycleStep(ev) else { return ev }
            self.step(by)
            return nil
        }
    }

    private var keyMonitor: Any?

    private func buildContent() {
        let label = NSTextField(wrappingLabelWithString:
            "Select a window to see it. The session moves only when you choose Use This Window.")
        let col = NSTableColumn(identifier: NSUserInterfaceItemIdentifier("window"))
        col.isEditable = false
        table.addTableColumn(col)
        table.headerView = nil
        table.allowsEmptySelection = false
        table.dataSource = self
        table.delegate = self
        table.target = self
        table.doubleAction = #selector(use(_:))
        let scroll = NSScrollView()
        scroll.documentView = table
        scroll.hasVerticalScroller = true
        scroll.borderType = .bezelBorder

        let keep = NSButton(title: "Keep New Window", target: self, action: #selector(keepNew(_:)))
        keep.keyEquivalent = "\u{1b}"
        let use = NSButton(title: "Use This Window", target: self, action: #selector(use(_:)))
        use.keyEquivalent = "\r"
        let buttons = NSStackView(views: [keep, use])

        let content = NSView()
        for v in [label, scroll, buttons] {
            v.translatesAutoresizingMaskIntoConstraints = false
            content.addSubview(v)
        }
        NSLayoutConstraint.activate([
            label.topAnchor.constraint(equalTo: content.topAnchor, constant: 14),
            label.leadingAnchor.constraint(equalTo: content.leadingAnchor, constant: 16),
            label.trailingAnchor.constraint(equalTo: content.trailingAnchor, constant: -16),
            scroll.topAnchor.constraint(equalTo: label.bottomAnchor, constant: 10),
            scroll.leadingAnchor.constraint(equalTo: label.leadingAnchor),
            scroll.trailingAnchor.constraint(equalTo: label.trailingAnchor),
            scroll.heightAnchor.constraint(greaterThanOrEqualToConstant: 90),
            buttons.topAnchor.constraint(equalTo: scroll.bottomAnchor, constant: 12),
            buttons.trailingAnchor.constraint(equalTo: label.trailingAnchor),
            buttons.bottomAnchor.constraint(equalTo: content.bottomAnchor, constant: -14),
        ])
        panel.contentView = content
        panel.setContentSize(NSSize(width: 460, height: 260))
        panel.initialFirstResponder = table
    }

    // MARK: - The list

    private static func front(_ c: Choice) -> NSWindow { c[0].tabGroup?.selectedWindow ?? c[0] }

    // reload reads the windows and their tabs again, keeping the order of the
    // list and the selected window.
    private func reload(without closing: NSWindow? = nil) {
        let open = editors().filter { $0 !== closing }
        let selected = choices.indices.contains(table.selectedRow) ? choices[table.selectedRow] : []
        var order = moving + choices.flatMap { $0 }
        order += NSApp.orderedWindows + open
        var seen = Set<NSWindow>()
        choices = []
        for w in order where open.contains(w) && !seen.contains(w) {
            let tabs = (w.tabGroup?.windows ?? [w]).filter { open.contains($0) }
            seen.formUnion(tabs)
            choices.append(tabs)
        }
        table.reloadData()
        let row = choices.firstIndex { c in selected.contains { c.contains($0) } } ?? 0
        follow(row)
    }

    func numberOfRows(in tableView: NSTableView) -> Int { choices.count }

    func tableView(_ tableView: NSTableView, viewFor col: NSTableColumn?, row: Int) -> NSView? {
        let text = NSTextField(labelWithString: title(row))
        text.lineBreakMode = .byTruncatingTail
        text.translatesAutoresizingMaskIntoConstraints = false
        let cell = NSTableCellView()
        cell.addSubview(text)
        cell.textField = text
        NSLayoutConstraint.activate([
            text.leadingAnchor.constraint(equalTo: cell.leadingAnchor, constant: 2),
            text.trailingAnchor.constraint(equalTo: cell.trailingAnchor, constant: -2),
            text.centerYAnchor.constraint(equalTo: cell.centerYAnchor),
        ])
        return cell
    }

    func title(_ row: Int) -> String {
        let names = choices[row].map { $0.title }.joined(separator: ", ")
        return row == 0 ? "New window: \(names)" : names
    }

    // MARK: - Looking at a window

    func tableViewSelectionDidChange(_ notification: Notification) {
        guard !following, choices.indices.contains(table.selectedRow) else { return }
        raise(Self.front(choices[table.selectedRow]))
    }

    private func raise(_ w: NSWindow) {
        putBackPeeked()
        if w.isMiniaturized {
            w.deminiaturize(nil)
            peeked = w
        }
        // Making a window key is what brings its desktop up when it is on
        // another one; windowBecameKey gives the keyboard back.
        if w.isOnActiveSpace { w.orderFront(nil) } else { w.makeKeyAndOrderFront(nil) }
        panel.makeKeyAndOrderFront(nil)
    }

    private func putBackPeeked() {
        peeked?.miniaturize(nil)
        peeked = nil
    }

    // follow selects row for a window that is in front already.
    private func follow(_ row: Int) {
        following = true
        table.selectRowIndexes([row], byExtendingSelection: false)
        table.scrollRowToVisible(row)
        following = false
    }

    func step(_ by: Int) {
        let n = choices.count
        guard n > 0 else { return }
        let row = (table.selectedRow + by + n) % n
        table.selectRowIndexes([row], byExtendingSelection: false)
        table.scrollRowToVisible(row)
    }

    // cycleStep is 1 for Cmd-`, -1 for Shift-Cmd-`, nil for any other key.
    static func cycleStep(_ ev: NSEvent) -> Int? {
        let mods = ev.modifierFlags.intersection([.command, .shift, .control, .option])
        guard let c = ev.charactersIgnoringModifiers, c == "`" || c == "~" else { return nil }
        if mods == .command { return 1 }
        return mods == [.command, .shift] ? -1 : nil
    }

    // An editor window that becomes key was clicked, or the system's own
    // window shortcut chose it.
    @objc private func windowBecameKey(_ n: Notification) {
        guard let w = n.object as? NSWindow, editors().contains(w) else { return }
        reload() // it may be a new window, or a tab dragged elsewhere
        guard let row = choices.firstIndex(where: { $0.contains(w) }) else { return }
        if peeked.map({ !choices[row].contains($0) }) ?? false { putBackPeeked() }
        follow(row)
        DispatchQueue.main.async { [weak self] in
            guard let self, Self.current === self else { return }
            self.panel.makeKeyAndOrderFront(nil)
        }
    }

    @objc private func windowClosing(_ n: Notification) {
        // (editors may have dropped the window already.)
        guard let w = n.object as? NSWindow, choices.contains(where: { $0.contains(w) }) else { return }
        if w === peeked { peeked = nil }
        reload(without: w)
        // Nothing left to move, or nowhere else to move it.
        let open = editors().filter { $0 !== w }
        if !moving.contains(where: { open.contains($0) }) || choices.count < 2 {
            panel.close()
        }
    }

    // MARK: - The answer

    @objc private func keepNew(_ sender: Any?) { panel.close() }

    @objc private func use(_ sender: Any?) {
        let row = table.selectedRow
        guard row > 0, choices.indices.contains(row) else {
            panel.close()
            return
        }
        peeked = nil // chosen: it stays open
        let tabs = moving.filter { editors().contains($0) }
        let active = tabs.first { $0.tabGroup?.selectedWindow === $0 } ?? tabs[0]
        var after = Self.front(choices[row])
        finish()
        panel.close()
        for w in tabs where !(after.tabGroup?.windows ?? [after]).contains(w) {
            after.addTabbedWindow(w, ordered: .above)
            after = w
        }
        active.makeKeyAndOrderFront(nil)
        moved()
    }

    // Closed without an answer: the session keeps its window.
    func windowWillClose(_ notification: Notification) {
        guard Self.current === self else { return }
        finish()
        let open = editors()
        if let w = moving.first(where: { open.contains($0) && ($0.tabGroup?.selectedWindow ?? $0) === $0 }) {
            w.makeKeyAndOrderFront(nil)
        }
    }

    private func finish() {
        putBackPeeked()
        Self.current = nil
        NotificationCenter.default.removeObserver(self)
        if let m = keyMonitor { NSEvent.removeMonitor(m) }
        keyMonitor = nil
    }
}
