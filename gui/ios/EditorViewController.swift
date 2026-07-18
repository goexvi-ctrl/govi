import UIKit

// EditorViewController hosts one GoviPadView editing one document. It owns the
// document's security scope (Files-app documents are opened in-place), keeps
// the editor above the on-screen keyboard, and guards close against unsaved
// changes. The engine itself lives in the GoviPadView.
class EditorViewController: UIViewController {
    private let url: URL
    private let securityScoped: Bool
    private var goviView: GoviPadView!

    init?(url: URL, securityScoped: Bool) {
        self.url = url
        // startAccessing returns false for URLs that need no scope (our own
        // container); only balance it when it was actually taken.
        self.securityScoped = securityScoped && url.startAccessingSecurityScopedResource()
        guard let gv = GoviPadView(path: url.path) else {
            if self.securityScoped { url.stopAccessingSecurityScopedResource() }
            return nil
        }
        goviView = gv
        super.init(nibName: nil, bundle: nil)
        gv.onTitleChange = { [weak self] title in
            self?.navigationItem.title = title.isEmpty ? url.lastPathComponent : title
        }
        gv.onQuit = { [weak self] in self?.close() }
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        navigationItem.title = url.lastPathComponent
        navigationItem.leftBarButtonItem = UIBarButtonItem(
            title: "Done", style: .done, target: self, action: #selector(donePressed))

        goviView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(goviView)
        NSLayoutConstraint.activate([
            goviView.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            goviView.leadingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.leadingAnchor),
            goviView.trailingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.trailingAnchor),
            // keyboardLayoutGuide tracks the on-screen keyboard and collapses
            // to the bottom safe area when a hardware keyboard is attached.
            goviView.bottomAnchor.constraint(equalTo: view.keyboardLayoutGuide.topAnchor),
        ])

        // Flush the recovery file when the app is backgrounded: iPadOS may
        // terminate a suspended app without warning.
        NotificationCenter.default.addObserver(
            self, selector: #selector(appBackgrounded),
            name: UIApplication.didEnterBackgroundNotification, object: nil)
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        goviView.becomeFirstResponder()
        if let keys = pendingKeys {
            pendingKeys = nil
            goviView.feedKeys(keys)
        }
    }

    // pendingKeys is fed to the editor once it appears (the -keys launch
    // argument, for automated testing).
    var pendingKeys: String?

    @objc private func appBackgrounded() {
        goviView.syncRecovery()
    }

    // donePressed closes the editor, prompting when the buffer has unsaved
    // changes (like the macOS app's windowShouldClose).
    @objc private func donePressed() {
        guard goviView.modified else {
            close()
            return
        }
        let name = url.lastPathComponent
        let alert = UIAlertController(title: "\u{201C}\(name)\u{201D} has unsaved changes",
                                      message: nil, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "Save and Close", style: .default) { _ in
            if self.goviView.save() {
                self.close()
            } else {
                self.saveFailed()
            }
        })
        alert.addAction(UIAlertAction(title: "Discard Changes", style: .destructive) { _ in
            self.close()
        })
        alert.addAction(UIAlertAction(title: "Cancel", style: .cancel))
        present(alert, animated: true)
    }

    private func saveFailed() {
        let alert = UIAlertController(title: "Could not save \u{201C}\(url.lastPathComponent)\u{201D}",
                                      message: nil, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "OK", style: .default))
        present(alert, animated: true)
    }

    private func close() {
        goviView.shutdown()
        if securityScoped {
            url.stopAccessingSecurityScopedResource()
        }
        NotificationCenter.default.removeObserver(self)
        dismiss(animated: true)
    }
}
