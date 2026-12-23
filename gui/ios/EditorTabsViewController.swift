import UIKit
import UniformTypeIdentifiers

// EditorTab is one open document: its engine view, the Files-app security
// scope held for it, and its button in the tab strip.
private final class EditorTab {
    let url: URL
    let securityScoped: Bool
    let view: GoviPadView
    let button = TabButton()
    var title: String

    init?(url: URL, securityScoped: Bool) {
        self.url = url
        self.securityScoped = securityScoped && url.startAccessingSecurityScopedResource()
        guard let v = GoviPadView(path: url.path) else {
            if self.securityScoped { url.stopAccessingSecurityScopedResource() }
            return nil
        }
        view = v
        title = url.lastPathComponent
        button.label.text = title
    }

    // shut down releases the engine and the document's security scope.
    func shutDown() {
        view.shutdown()
        if securityScoped { url.stopAccessingSecurityScopedResource() }
    }

    func refreshButton(active: Bool) {
        button.label.text = (view.modified ? "\u{2022} " : "") + url.lastPathComponent
        button.setActive(active)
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
    private var pendingKeys: (path: String, keys: String)?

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
            if let tab = tab(forPath: pending.path) {
                tab.view.feedKeys(pending.keys)
            }
        }
        let args = ProcessInfo.processInfo.arguments
        if !Self.selfTestRan, activeIndex >= 0,
           let i = args.firstIndex(of: "-selftest"), i + 1 < args.count {
            Self.selfTestRan = true
            tabs[activeIndex].view.selfTest(args[i + 1])
        }
    }

    private static var selfTestRan = false

    @objc private func appBackgrounded() {
        for tab in tabs { tab.view.syncRecovery() }
    }

    // MARK: - Opening

    private func tab(forPath path: String) -> EditorTab? {
        tabs.first { $0.url.standardizedFileURL.path == path }
    }

    // open opens url in a new tab, or focuses the tab that already has it.
    // Returns false when the engine could not open the file.
    func open(url: URL, securityScoped: Bool, keys: String? = nil) -> Bool {
        let path = url.standardizedFileURL.path
        if let existing = tab(forPath: path) {
            select(tabs.firstIndex { $0 === existing }!)
            if let keys = keys { queueKeys(path: path, keys: keys) }
            return true
        }
        guard let tab = EditorTab(url: url, securityScoped: securityScoped) else { return false }
        tab.view.onTitleChange = { [weak self, weak tab] title in
            guard let self = self, let tab = tab else { return }
            tab.title = title.isEmpty ? tab.url.lastPathComponent : title
            self.refreshChrome()
        }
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
        if let keys = keys { queueKeys(path: path, keys: keys) }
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
    private func queueKeys(path: String, keys: String) {
        if view.window != nil {
            tab(forPath: path)?.view.feedKeys(keys)
        } else {
            pendingKeys = (path, keys)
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
            navigationItem.title = tabs[activeIndex].title
        }
    }

    // attemptClose closes tab i, prompting first when it has unsaved changes.
    private func attemptClose(at i: Int) {
        let tab = tabs[i]
        guard tab.view.modified else {
            closeTab(at: i)
            return
        }
        let name = tab.url.lastPathComponent
        let alert = UIAlertController(title: "\u{201C}\(name)\u{201D} has unsaved changes",
                                      message: nil, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "Save and Close", style: .default) { [weak self] _ in
            self?.whenIdle {
                guard let self = self, let i = self.tabs.firstIndex(where: { $0 === tab }) else { return }
                if tab.view.save() {
                    self.closeTab(at: i)
                } else {
                    self.saveFailed(name: name)
                }
            }
        })
        alert.addAction(UIAlertAction(title: "Discard Changes", style: .destructive) { [weak self] _ in
            self?.whenIdle {
                guard let self = self, let i = self.tabs.firstIndex(where: { $0 === tab }) else { return }
                self.closeTab(at: i)
            }
        })
        alert.addAction(UIAlertAction(title: "Cancel", style: .cancel))
        present(alert, animated: true)
    }

    private func closeTab(at i: Int) {
        let tab = tabs.remove(at: i)
        tab.shutDown()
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

    func saveFailed(name: String) {
        let alert = UIAlertController(title: "Could not save \u{201C}\(name)\u{201D}",
                                      message: nil, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "OK", style: .default))
        present(alert, animated: true)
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
    private func presentShell(cwd: String) {
        guard presentedViewController == nil else { return }
        let shell = ShellViewController(cwd: cwd)
        shell.onClose = { [weak self] in
            guard let self = self, self.view.window != nil,
                  self.activeIndex >= 0, self.activeIndex < self.tabs.count else { return }
            self.tabs[self.activeIndex].view.becomeFirstResponder()
        }
        let nav = UINavigationController(rootViewController: shell)
        nav.modalPresentationStyle = .fullScreen
        present(nav, animated: true)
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
                                          message: url.lastPathComponent,
                                          preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "OK", style: .default))
            present(alert, animated: true)
        }
    }
}
