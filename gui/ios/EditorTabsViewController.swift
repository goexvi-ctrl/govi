import UIKit
import UniformTypeIdentifiers

// EditorTab is one open document: its engine view, the Files-app security
// scope held for it, and its button in the tab strip.
private final class EditorTab {
    let url: URL
    let securityScoped: Bool
    let view: GoviPadView
    let button = TabButton()

    init?(url: URL, securityScoped: Bool) {
        self.url = url
        self.securityScoped = securityScoped && url.startAccessingSecurityScopedResource()
        guard let v = GoviPadView(path: url.path) else {
            if self.securityScoped { url.stopAccessingSecurityScopedResource() }
            return nil
        }
        view = v
        button.label.text = url.lastPathComponent
    }

    // shut down releases the engine and the document's security scope.
    func shutDown() {
        view.shutdown()
        if securityScoped { url.stopAccessingSecurityScopedResource() }
    }

    func refreshButton(active: Bool) {
        button.label.text = (view.unsaved ? "\u{2022} " : "") + name
        button.setActive(active)
    }

    // name is that of the file the active screen is on. It follows the editor
    // (:e, :n, :f, a switch of split screens), as in the macOS app.
    var name: String {
        let path = view.filePath
        return path.isEmpty ? url.lastPathComponent : (path as NSString).lastPathComponent
    }
}

// TabButton is one entry in the tab strip: a close (x) button and the file
// name, highlighted when its tab is active.
private final class TabButton: UIView {
    let label = UILabel()
    let closeButton = UIButton(type: .system)
    var onSelect: (() -> Void)?
    var onClose: (() -> Void)?

    init() {
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        layer.cornerRadius = 8
        label.font = .preferredFont(forTextStyle: .subheadline)
        label.translatesAutoresizingMaskIntoConstraints = false
        let xmark = UIImage(systemName: "xmark",
                            withConfiguration: UIImage.SymbolConfiguration(pointSize: 10, weight: .bold))
        closeButton.setImage(xmark, for: .normal)
        closeButton.tintColor = .secondaryLabel
        closeButton.translatesAutoresizingMaskIntoConstraints = false
        closeButton.addTarget(self, action: #selector(closeTapped), for: .touchUpInside)
        addSubview(closeButton)
        addSubview(label)
        NSLayoutConstraint.activate([
            heightAnchor.constraint(equalToConstant: 32),
            closeButton.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 6),
            closeButton.centerYAnchor.constraint(equalTo: centerYAnchor),
            closeButton.widthAnchor.constraint(equalToConstant: 22),
            closeButton.heightAnchor.constraint(equalToConstant: 22),
            label.leadingAnchor.constraint(equalTo: closeButton.trailingAnchor, constant: 2),
            label.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -12),
            label.centerYAnchor.constraint(equalTo: centerYAnchor),
        ])
        addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapped)))
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    func setActive(_ active: Bool) {
        backgroundColor = active ? .systemFill : .clear
        label.textColor = active ? .label : .secondaryLabel
    }

    @objc private func tapped() { onSelect?() }
    @objc private func closeTapped() { onClose?() }
}

// EditorTabsViewController is the app's single editor window: every open
// document is a tab (each with its own embedded engine), like the tabs of the
// macOS app. The Files button returns to the document browser with the tabs
// kept alive; + opens another document into a new tab; a document that is
// already open is focused rather than duplicated.
class EditorTabsViewController: UIViewController, UIDocumentPickerDelegate {
    private var tabs: [EditorTab] = []
    private var activeIndex = -1

    private let tabStrip = UIScrollView()
    private let tabStack = UIStackView()
    private let contentArea = UIView()
    private var pendingKeys: (tab: EditorTab, keys: String)?

    // The editor window, for the shell's open.
    private(set) static weak var shown: EditorTabsViewController?

    // onAllClosed tells the owner the last tab closed and the controller was
    // dismissed, so a fresh one is built next time.
    var onAllClosed: (() -> Void)?

    var isEmpty: Bool { tabs.isEmpty }

    // isBusy reports whether a tab's engine is running a command. Its
    // interrupt poll pumps the run loop, so the controls here can be used
    // mid-command; what they do waits for the command (whenIdle), so a tab
    // is never closed, saved or switched away from under it (D441). ^C stops
    // the command.
    var isBusy: Bool { tabs.contains { $0.view.isEngineBusy } }

    // whenIdle runs action now, or once no tab is running a command.
    func whenIdle(_ action: @escaping () -> Void) {
        if let busy = tabs.first(where: { $0.view.isEngineBusy }) {
            busy.view.afterCommand { [weak self] in
                guard let self = self else { return }
                self.whenIdle(action)
            }
        } else {
            action()
        }
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        Self.shown = self
        view.backgroundColor = .systemBackground
        let folder = UIBarButtonItem(
            image: UIImage(systemName: "folder.badge.gearshape"), style: .plain,
            target: self, action: #selector(startFolderPressed))
        folder.accessibilityLabel = "Start Folder"
        navigationItem.leftBarButtonItems = [
            UIBarButtonItem(title: "Files", style: .plain,
                            target: self, action: #selector(filesPressed)),
            folder,
        ]
        navigationItem.rightBarButtonItem = UIBarButtonItem(
            barButtonSystemItem: .add, target: self, action: #selector(addPressed))

        tabStrip.translatesAutoresizingMaskIntoConstraints = false
        tabStrip.showsHorizontalScrollIndicator = false
        view.addSubview(tabStrip)
        tabStack.axis = .horizontal
        tabStack.spacing = 6
        tabStack.translatesAutoresizingMaskIntoConstraints = false
        tabStrip.addSubview(tabStack)
        let separator = UIView()
        separator.backgroundColor = .separator
        separator.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(separator)
        contentArea.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(contentArea)
        NSLayoutConstraint.activate([
            tabStrip.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            tabStrip.leadingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.leadingAnchor),
            tabStrip.trailingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.trailingAnchor),
            tabStrip.heightAnchor.constraint(equalToConstant: 44),
            tabStack.leadingAnchor.constraint(equalTo: tabStrip.contentLayoutGuide.leadingAnchor, constant: 8),
            tabStack.trailingAnchor.constraint(equalTo: tabStrip.contentLayoutGuide.trailingAnchor, constant: -8),
            tabStack.centerYAnchor.constraint(equalTo: tabStrip.frameLayoutGuide.centerYAnchor),
            tabStrip.contentLayoutGuide.heightAnchor.constraint(equalTo: tabStrip.frameLayoutGuide.heightAnchor),
            separator.topAnchor.constraint(equalTo: tabStrip.bottomAnchor),
            separator.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            separator.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            separator.heightAnchor.constraint(equalToConstant: 1.0 / UIScreen.main.scale),
            contentArea.topAnchor.constraint(equalTo: separator.bottomAnchor),
            contentArea.leadingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.leadingAnchor),
            contentArea.trailingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.trailingAnchor),
            contentArea.bottomAnchor.constraint(equalTo: view.keyboardLayoutGuide.topAnchor),
        ])

        // Flush every tab's recovery file when the app is backgrounded:
        // iPadOS may terminate a suspended app without warning.
        NotificationCenter.default.addObserver(
            self, selector: #selector(appBackgrounded),
            name: UIApplication.didEnterBackgroundNotification, object: nil)
    }

    deinit {
        NotificationCenter.default.removeObserver(self)
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        if activeIndex >= 0 {
            tabs[activeIndex].view.becomeFirstResponder()
        }
        if let pending = pendingKeys {
            pendingKeys = nil
            if tabs.contains(where: { $0 === pending.tab }) {
                pending.tab.view.feedKeys(pending.keys)
            }
        }
        let args = ProcessInfo.processInfo.arguments
        if !Self.selfTestRan, activeIndex >= 0,
           let i = args.firstIndex(of: "-selftest"), i + 1 < args.count {
            Self.selfTestRan = true
            switch args[i + 1] {
            case "closecheck": selfTestCloseCheck()
            case "reopen": selfTestReopen()
            case "open": selfTestOpen()
            case "shellcomplete", "addfolder":
                presentShell(cwd: tabs[activeIndex].view.workingDirectory)
                DispatchQueue.main.asyncAfter(deadline: .now() + 2) { [weak self] in
                    let nav = self?.presentedViewController as? UINavigationController
                    let shell = nav?.topViewController as? ShellViewController
                    if args[i + 1] == "addfolder" {
                        shell?.selfTestAddFolder()
                    } else {
                        shell?.selfTestComplete()
                    }
                }
            default: tabs[activeIndex].view.selfTest(args[i + 1])
            }
        }
    }

    private static var selfTestRan = false

    @objc private func appBackgrounded() {
        for tab in tabs { tab.view.syncRecovery() }
    }

    // MARK: - Opening

    // tab(editing:) is the tab that has the file at path open now, in any of
    // its screens, which need not be the file the tab was opened with. The
    // active tab is asked first, should two have it.
    private func tab(editing path: String) -> EditorTab? {
        let active = tabs.indices.contains(activeIndex) ? [tabs[activeIndex]] : []
        return (active + tabs).first { $0.view.edits(path) }
    }

    // open opens url in a new tab, or goes to the tab that already has it, and
    // to the split screen it is in. Returns false when the engine could not
    // open the file.
    func open(url: URL, securityScoped: Bool, keys: String? = nil) -> Bool {
        let path = url.standardizedFileURL.path
        if let existing = tab(editing: path) {
            select(tabs.firstIndex { $0 === existing }!)
            existing.view.showFile(path)
            if let keys = keys { queueKeys(existing, keys: keys) }
            return true
        }
        guard let tab = EditorTab(url: url, securityScoped: securityScoped) else { return false }
        tab.view.onStep = { [weak self] in self?.refreshChrome() }
        tab.view.onQuit = { [weak self, weak tab] in
            // The engine already enforced its quit rules (:q on a modified
            // buffer was refused), so close without prompting.
            guard let self = self, let tab = tab,
                  let i = self.tabs.firstIndex(where: { $0 === tab }) else { return }
            self.closeTab(at: i)
        }
        tab.view.onShellRequest = { [weak self, weak tab] in
            guard let self = self, let tab = tab else { return }
            self.presentShell(cwd: tab.view.workingDirectory)
        }
        tab.button.onSelect = { [weak self, weak tab] in
            self?.whenIdle {
                guard let self = self, let tab = tab,
                      let i = self.tabs.firstIndex(where: { $0 === tab }) else { return }
                self.select(i)
            }
        }
        tab.button.onClose = { [weak self, weak tab] in
            self?.whenIdle {
                guard let self = self, let tab = tab,
                      let i = self.tabs.firstIndex(where: { $0 === tab }) else { return }
                self.attemptClose(at: i)
            }
        }
        tabs.append(tab)
        tabStack.addArrangedSubview(tab.button)
        select(tabs.count - 1)
        if let keys = keys { queueKeys(tab, keys: keys) }
        return true
    }

    private let folderPicker = StartFolderPicker()

    // startFolderPressed picks another start folder (see StartFolder).
    @objc private func startFolderPressed() {
        whenIdle { [weak self] in
            guard let self = self else { return }
            self.folderPicker.present(from: self) { [weak self] in
                self?.startFolderChanged()
            }
        }
    }

    // startFolderChanged moves the tabs whose working directory GoVi cannot
    // list to the newly chosen start folder.
    func startFolderChanged() {
        whenIdle { [weak self] in
            for tab in self?.tabs ?? [] where !StartFolder.canList(tab.view.workingDirectory) {
                tab.view.setWorkingDirectory(
                    StartFolder.workingDirectory(forDocument: tab.url.path))
            }
        }
    }

    // queueKeys feeds an automation key sequence now, or after the controller
    // first appears (-keys at launch arrives before presentation finishes).
    private func queueKeys(_ tab: EditorTab, keys: String) {
        if view.window != nil {
            tab.view.feedKeys(keys)
        } else {
            pendingKeys = (tab, keys)
        }
    }

    // MARK: - Tab switching and closing

    // attachedView is the tab view currently installed in contentArea; it is
    // tracked separately from activeIndex so re-selecting never re-adds a view
    // (which would stack duplicate constraints).
    private var attachedView: GoviPadView?

    private func select(_ i: Int) {
        guard i >= 0 && i < tabs.count else { return }
        activeIndex = i
        let v = tabs[i].view
        if attachedView !== v {
            attachedView?.removeFromSuperview()
            attachedView = v
            v.translatesAutoresizingMaskIntoConstraints = false
            contentArea.addSubview(v)
            NSLayoutConstraint.activate([
                v.topAnchor.constraint(equalTo: contentArea.topAnchor),
                v.leadingAnchor.constraint(equalTo: contentArea.leadingAnchor),
                v.trailingAnchor.constraint(equalTo: contentArea.trailingAnchor),
                v.bottomAnchor.constraint(equalTo: contentArea.bottomAnchor),
            ])
        }
        if view.window != nil {
            v.becomeFirstResponder()
        }
        refreshChrome()
        tabStrip.scrollRectToVisible(tabs[i].button.frame.insetBy(dx: -8, dy: 0), animated: true)
    }

    // refreshChrome updates the navigation title and every tab button (name,
    // modified dot, active highlight).
    private func refreshChrome() {
        for (i, tab) in tabs.enumerated() {
            tab.refreshButton(active: i == activeIndex)
        }
        if activeIndex >= 0 && activeIndex < tabs.count {
            navigationItem.title = tabs[activeIndex].name
        }
    }

    // attemptClose closes tab i, asking first about each file in it that has
    // unsaved changes. That is every such file of the tab, not the active
    // screen's alone: closing the tab ends its other split screens and its
    // :bg screens too.
    private func attemptClose(at i: Int) {
        let tab = tabs[i]
        guard tab.view.unsaved else {
            closeTab(at: i)
            return
        }
        select(i) // the questions are about what is in this tab: show it
        tab.view.beginCloseCheck()
        askAboutNextUnsaved(tab)
    }

    // askAboutNextUnsaved asks about the next file of tab that has unsaved
    // changes, and closes the tab when there is none left to ask about. The
    // answer comes back through closeAnswered. A displayed screen that is
    // asked about has become the tab's active screen (nextUnsavedFile), so
    // the file in question is the one in view.
    private func askAboutNextUnsaved(_ tab: EditorTab) {
        guard let i = tabs.firstIndex(where: { $0 === tab }) else { return }
        switch tab.view.nextUnsavedFile() {
        case .busy:
            return // a command is running: nothing was asked, nothing closes
        case .done:
            closeTab(at: i)
        case .file(let file):
            let name = file.name.isEmpty ? "Untitled" : (file.name as NSString).lastPathComponent
            let alert = UIAlertController(
                title: "\u{201C}\(name)\u{201D} has unsaved changes",
                message: file.background ? "It is in a background screen of this tab." : nil,
                preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "Save and Close", style: .default) { [weak self] _ in
                self?.whenIdle { self?.closeAnswered(tab, name: name, save: true) }
            })
            alert.addAction(UIAlertAction(title: "Discard Changes", style: .destructive) { [weak self] _ in
                self?.whenIdle { self?.closeAnswered(tab, name: name, save: false) }
            })
            alert.addAction(UIAlertAction(title: "Cancel", style: .cancel))
            present(alert, animated: true)
        }
    }

    // closeAnswered acts on the answer to askAboutNextUnsaved's question
    // about the file name: it is saved or left as it is, and the close goes
    // on to the tab's next unsaved file. A save that fails stops the close.
    private func closeAnswered(_ tab: EditorTab, name: String, save: Bool) {
        guard tabs.contains(where: { $0 === tab }) else { return }
        if save, let why = tab.view.saveUnsavedFile() {
            refreshChrome()
            saveFailed(name: name, reason: why)
            return
        }
        refreshChrome()
        askAboutNextUnsaved(tab)
    }

    private func closeTab(at i: Int) {
        let tab = tabs.remove(at: i)
        tab.shutDown()
        defer { EditRequests.goBack(EditRequests.closed(tab.url)) }
        tab.button.removeFromSuperview()
        if attachedView === tab.view {
            attachedView = nil
        }
        tab.view.removeFromSuperview()
        if tabs.isEmpty {
            activeIndex = -1
            dismiss(animated: true)
            onAllClosed?()
            return
        }
        if i < activeIndex {
            activeIndex -= 1 // same tab stays active, shifted down
        }
        select(min(activeIndex, tabs.count - 1))
    }

    // saveFailed says that name was not saved, and why, in the editor's
    // words: Save and Close refuses what :w refuses (a read-only file, say).
    private func saveFailed(name: String, reason: String) {
        var why = reason
        let hint = "; use ! to override"
        if why.hasSuffix(hint) {
            why = String(why.dropLast(hint.count)) + ". To write it anyway, type :w! in the editor."
        }
        let alert = UIAlertController(title: "Could not save \u{201C}\(name)\u{201D}",
                                      message: why.isEmpty ? nil : why, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "OK", style: .default))
        present(alert, animated: true)
    }

    // selfTestCloseCheck drives the close question from the -selftest
    // closecheck launch argument (touches cannot be injected headlessly). It
    // changes one file in a split screen and one in a background screen,
    // leaves the tab's own file unchanged in the active screen, and closes
    // the tab: the answers are given through closeAnswered, as the alert's
    // buttons give them. Results are NSLog'd with a GOVI-SELFTEST prefix.
    private func selfTestCloseCheck() {
        guard activeIndex >= 0 else { return }
        let tab = tabs[activeIndex]
        // Named relative to the working directory: a name too long for the
        // message line would have vi wait for a key, and eat the next one.
        let dir = tab.view.workingDirectory
        let second = dir + "/selftest-second.txt", third = dir + "/selftest-third.txt"
        try? FileManager.default.removeItem(atPath: second)
        try? FileManager.default.removeItem(atPath: third)
        func log(_ what: String) {
            let alert = presentedViewController as? UIAlertController
            let read = { (p: String) in (try? String(contentsOfFile: p, encoding: .utf8))
                .map { $0.replacingOccurrences(of: "\n", with: "$") } ?? "(no file)" }
            NSLog("GOVI-SELFTEST-CLOSE: %@: tabs=%d alert=[%@] message=[%@] active=[%@] second=[%@] third=[%@]",
                  what, tabs.count, alert?.title ?? "none", alert?.message ?? "",
                  (tab.view.filePath as NSString).lastPathComponent, read(second), read(third))
        }
        // Each step runs once the alert of the one before is up or gone.
        var steps: [() -> Void] = []
        func run() {
            guard !steps.isEmpty else { return }
            steps.removeFirst()()
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { run() }
        }
        func answer(_ name: String, save: Bool) {
            dismiss(animated: false) { [weak self] in
                self?.closeAnswered(tab, name: name, save: save)
            }
        }
        steps = [
            { [self] in
                tab.view.feedKeys(":Edit selftest-third.txt\rithird\u{1b}:bg\r")
                tab.view.feedKeys(":Edit selftest-second.txt\risecond\u{1b}:set readonly\r\u{17}")
                NSLog("GOVI-SELFTEST-CLOSE: setup: activeModified=%d unsaved=%d",
                      tab.view.activeScreenModified ? 1 : 0, tab.view.unsaved ? 1 : 0)
                log("before")
                attemptClose(at: activeIndex)
            },
            { log("asked 1"); answer("selftest-second.txt", save: true) },
            { [self] in
                log("refused")
                dismiss(animated: false) { [self] in
                    tab.view.feedKeys(":set noreadonly\r")
                    attemptClose(at: activeIndex)
                }
            },
            { log("asked 2"); answer("selftest-second.txt", save: true) },
            { log("asked 3"); answer("selftest-third.txt", save: false) },
            { log("closed") },
        ]
        run()
    }

    // selfTestReopen checks, for the -selftest reopen launch argument, which
    // tab a picked file goes to when the tabs have moved to other files than
    // they were opened with. Results are NSLog'd with a GOVI-SELFTEST prefix.
    private func selfTestReopen() {
        guard activeIndex >= 0 else { return }
        let first = tabs[activeIndex]
        let dir = first.view.workingDirectory
        let names = ["reopen-a.txt", "reopen-b.txt", "reopen-c d.txt", "reopen-e.txt"]
        for n in names {
            try? n.write(toFile: dir + "/" + n, atomically: true, encoding: .utf8)
        }
        func log(_ what: String) {
            NSLog("GOVI-SELFTEST-REOPEN: %@: title=[%@] tabs=[%@] active=%d file=[%@]", what,
                  navigationItem.title ?? "",
                  tabs.map { $0.button.label.text ?? "" }.joined(separator: ", "), activeIndex,
                  (tabs[activeIndex].view.filePath as NSString).lastPathComponent)
        }
        func pick(_ name: String) {
            _ = open(url: URL(fileURLWithPath: dir + "/" + name), securityScoped: false)
            log("picked " + name)
        }
        func type(_ keys: String) {
            tabs[activeIndex].view.feedKeys(keys)
            log("typed " + keys.replacingOccurrences(of: "\r", with: "$"))
        }
        // One at a time: a new tab has no room for a split until it is laid out.
        var steps: [() -> Void] = [
            { pick(names[0]) },
            { type(":e reopen-b.txt\r") },
            { pick(names[1]) }, // the same tab
            { pick(names[0]) }, // left behind: a tab of its own
            { type(":vsplit reopen-c\\ d.txt\r") },
            { pick(names[1]) }, // the tab before
            { pick(names[0]) }, // the split screen that is not active
            { pick(names[2]) }, // and the other
            { type(":Edit reopen-e.txt\r:bg\r") },
            { [self] in select(0); log("the first tab") },
            { pick(names[3]) }, // the tab whose background screen has it
        ]
        func run() {
            guard !steps.isEmpty else { return }
            steps.removeFirst()()
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { run() }
        }
        run()
    }

    // selfTestOpen checks the shell's open, pbcopy and pbpaste for the -selftest
    // open launch argument, in :shell and in ":!" commands. Results are NSLog'd
    // with a GOVI-SELFTEST prefix. Every step runs in a block of the main queue,
    // which the main run loop does not enter again while a ":!" command waits.
    private func selfTestOpen() {
        guard activeIndex >= 0 else { return }
        let dir = NSTemporaryDirectory() + "opentest"
        let picture = UIGraphicsImageRenderer(size: CGSize(width: 90, height: 60)).pngData {
            UIColor.orange.setFill()
            $0.fill(CGRect(x: 0, y: 0, width: 90, height: 60))
        }
        try? FileManager.default.createDirectory(atPath: dir + "/sub", withIntermediateDirectories: true)
        for (name, data) in [("a.txt", Data("text a\n".utf8)), ("b", Data("caf\u{e9}\n".data(using: .isoLatin1)!)),
                             ("empty.go", Data()), ("p 1.png", picture), ("p2.png", picture),
                             ("x.bin", Data([0, 1, 2, 3])), ("ascii.pdf", Data("%PDF-1.4\n".utf8))] {
            try? data.write(to: URL(fileURLWithPath: dir + "/" + name))
        }
        let first = tabs[activeIndex]
        var shell: ShellViewController? {
            (presentedViewController as? UINavigationController)?.topViewController as? ShellViewController
        }
        func log(_ what: String) {
            var over: [String] = []
            var next = presentedViewController
            while let v = next {
                let alert = (v as? UIAlertController).map { ": " + ($0.message ?? "") } ?? ""
                over.append(String(describing: type(of: (v as? UINavigationController)?.topViewController ?? v)) + alert)
                next = v.presentedViewController
            }
            let text = (shell ?? shellAside?.topViewController as? ShellViewController)?.lastLines ?? ""
            NSLog("GOVI-SELFTEST-OPEN: %@: tabs=[%@] active=[%@] over=[%@] aside=%d shell=%@", what,
                  tabs.map { $0.button.label.text ?? "" }.joined(separator: ", "),
                  activeIndex >= 0 ? tabs[activeIndex].name : "", over.joined(separator: ", "),
                  shellAside == nil ? 0 : 1, text.debugDescription)
        }
        func ex(_ line: String) { tabs[activeIndex].view.feedKeys(":" + line + "\r") }
        func closeOver() { dismiss(animated: false) }
        var steps: [(String, () -> Void)] = [
            (":w !pbcopy", { ex("w !pbcopy") }),
            (":r !pbpaste", {
                ex("r !pbpaste")
                NSLog("GOVI-SELFTEST-OPEN: clipboard %@, modified %d",
                      (UIPasteboard.general.string ?? "nil").debugDescription, first.view.activeScreenModified ? 1 : 0)
                ex("u")
            }),
            ("shell", { [self] in presentShell(cwd: dir) }),
            ("shell text", { shell?.type("v=kept; open a.txt b empty.go; echo $?") }),
            ("shell again", { ex("shell") }),
            ("shell pictures", { shell?.type("echo $v; open 'p 1.png' p2.png ascii.pdf; echo $?") }),
            ("close Quick Look", { shell?.dismiss(animated: false) }),
            ("shell wrong", { shell?.type("open sub x.bin none a:b; echo $?") }),
            ("shell text and picture", { shell?.type("open b p2.png; echo $?") }),
            ("close Quick Look", { closeOver() }),
            (":!open", { ex("!open 'DIR/p 1.png' DIR/a.txt DIR/sub".replacingOccurrences(of: "DIR", with: dir)) }),
            ("close Quick Look", { closeOver() }),
            (":!open of a bad link", { ex("!open a:b") }),
            ("close the alert", { closeOver() }),
            ("shell, exit aside", { ex("shell") }),
            ("exits", { shell?.type("open a.txt; sleep 0.2; exit") }),
            ("a new shell", { ex("shell") }),
            ("which has no v", { shell?.type("echo [$v]; cat /dev/null | pbcopy; pbpaste; echo $?") }),
        ]
        func run() {
            guard !steps.isEmpty else { return }
            let (what, step) = steps.removeFirst()
            step()
            DispatchQueue.main.asyncAfter(deadline: .now() + 2) {
                log(what)
                run()
            }
        }
        run()
    }

    // MARK: - Navigation bar

    // filesPressed returns to the document browser; the tabs stay alive and
    // the next picked document lands back here.
    @objc private func filesPressed() {
        whenIdle { [weak self] in self?.dismiss(animated: true) }
    }

    // presentShell shows the interactive :shell view over the editor, seeded
    // with the active tab's working directory. Ignored if something is already
    // presented (e.g. a shell already open), so a repeated :shell is a no-op.
    // A shell that was put aside comes back as it was, in its own directory.
    private func presentShell(cwd: String) {
        guard presentedViewController == nil else { return }
        if let nav = shellAside {
            shellAside = nil
            present(nav, animated: true)
            return
        }
        let shell = ShellViewController(cwd: cwd)
        shell.onClose = { [weak self] in
            self?.shellAside = nil // it can end there
            guard let self = self, self.view.window != nil,
                  self.activeIndex >= 0, self.activeIndex < self.tabs.count else { return }
            self.tabs[self.activeIndex].view.becomeFirstResponder()
        }
        let nav = UINavigationController(rootViewController: shell)
        nav.modalPresentationStyle = .fullScreen
        present(nav, animated: true)
    }

    // The shell that open has put aside, if any.
    private var shellAside: UINavigationController?

    // putShellAside takes the shell off the tabs, if it is over them, and calls
    // then. The shell goes on, and :shell shows it again.
    func putShellAside(then: @escaping () -> Void) {
        guard let nav = presentedViewController as? UINavigationController,
              nav.topViewController is ShellViewController, !nav.isBeingDismissed else { return then() }
        shellAside = nav
        dismiss(animated: true, completion: then)
    }

    // addPressed opens the system document picker into a new tab, without
    // leaving the editor.
    @objc private func addPressed() {
        whenIdle { [weak self] in self?.presentPicker() }
    }

    private func presentPicker() {
        let picker = UIDocumentPickerViewController(
            forOpeningContentTypes: [.text, .plainText, .sourceCode, .data])
        picker.delegate = self
        picker.allowsMultipleSelection = false
        picker.directoryURL = StartFolder.url
        present(picker, animated: true)
    }

    func documentPicker(_ controller: UIDocumentPickerViewController,
                        didPickDocumentsAt urls: [URL]) {
        guard let url = urls.first else { return }
        if isBusy {
            whenIdle { [weak self] in self?.documentPicker(controller, didPickDocumentsAt: urls) }
            return
        }
        if !open(url: url, securityScoped: true) {
            let alert = UIAlertController(title: "Could not open file",
                                          message: url.lastPathComponent + GoviPadView.startError,
                                          preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "OK", style: .default))
            present(alert, animated: true)
        }
    }
}
