import UIKit
import UniformTypeIdentifiers

// DocumentBrowser is the system Files browser rooted in every scene: it shows
// the user's file providers (On My iPad, iCloud Drive, third-party providers),
// creates new documents, and opens picked files in-place in the editor.
class DocumentBrowser: UIDocumentBrowserViewController, UIDocumentBrowserViewControllerDelegate {

    init() {
        // Open anything text-like; public.data admits extensionless files
        // (Makefile, .exrc, ...) that Files types as plain data.
        super.init(forOpening: [.text, .plainText, .sourceCode, .data])
        delegate = self
        allowsDocumentCreation = true
        allowsPickingMultipleItems = false
        localizedCreateDocumentActionTitle = "New Text File"
        let licenses = UIBarButtonItem(
            image: UIImage(systemName: "info.circle"), style: .plain,
            target: self, action: #selector(licensesPressed))
        licenses.accessibilityLabel = "Licenses"
        additionalTrailingNavigationBarButtonItems = [licenses]
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    @objc private func licensesPressed() {
        guard presentedViewController == nil else { return }
        present(UINavigationController(rootViewController: LicensesViewController()), animated: true)
    }

    // MARK: - Start folder

    private var askedForStartFolder = false
    private let folderPicker = StartFolderPicker()

    // The first launch asks for the start folder: only the user can grant one
    // (see StartFolder), and without it GoVi can reach nothing but the
    // documents picked here.
    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        guard StartFolder.url == nil, !StartFolder.declined, !askedForStartFolder,
              presentedViewController == nil, editorNav == nil,
              !ProcessInfo.processInfo.arguments.contains("-open") else { return }
        askedForStartFolder = true
        let alert = UIAlertController(
            title: "Choose a start folder",
            message: "GoVi can list and write files only in a folder you choose, "
                + "such as GoVi in iCloud Drive. The folder button in the editor changes it.",
            preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "Not Now", style: .cancel) { _ in
            StartFolder.declined = true
        })
        let choose = UIAlertAction(title: "Choose Folder", style: .default) { [weak self] _ in
            guard let self = self else { return }
            self.folderPicker.present(from: self) { [weak self] in
                self?.editorTabs?.startFolderChanged()
            }
        }
        alert.addAction(choose)
        alert.preferredAction = choose
        present(alert, animated: true)
    }

    // MARK: - UIDocumentBrowserViewControllerDelegate

    func documentBrowser(_ controller: UIDocumentBrowserViewController,
                         didRequestDocumentCreationWithHandler importHandler:
                             @escaping (URL?, UIDocumentBrowserViewController.ImportMode) -> Void) {
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("Untitled.txt")
        FileManager.default.createFile(atPath: url.path, contents: Data())
        importHandler(url, .move)
    }

    func documentBrowser(_ controller: UIDocumentBrowserViewController,
                         didPickDocumentsAt documentURLs: [URL]) {
        guard let url = documentURLs.first else { return }
        presentEditor(url: url, securityScoped: true)
    }

    func documentBrowser(_ controller: UIDocumentBrowserViewController,
                         didImportDocumentAt sourceURL: URL, toDestinationURL destinationURL: URL) {
        presentEditor(url: destinationURL, securityScoped: true)
    }

    func documentBrowser(_ controller: UIDocumentBrowserViewController,
                         failedToImportDocumentAt documentURL: URL, error: Error?) {
        let alert = UIAlertController(title: "Could not create file",
                                      message: error?.localizedDescription ?? "Unknown error",
                                      preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "OK", style: .default))
        present(alert, animated: true)
    }

    // MARK: - Editor presentation

    // The single editor window: one tab per open document. It survives being
    // dismissed (the Files button), so picking another document adds a tab
    // instead of replacing the session; it is discarded when its last tab
    // closes.
    private var editorNav: UINavigationController?
    private var editorTabs: EditorTabsViewController?

    private func ensureEditor() -> EditorTabsViewController {
        if let tabs = editorTabs { return tabs }
        let tabs = EditorTabsViewController()
        tabs.onAllClosed = { [weak self] in
            self?.editorTabs = nil
            self?.editorNav = nil
        }
        let nav = UINavigationController(rootViewController: tabs)
        nav.modalPresentationStyle = .fullScreen
        editorTabs = tabs
        editorNav = nav
        return tabs
    }

    func presentEditor(url: URL, securityScoped: Bool, keys: String? = nil) {
        // A document handed over while a tab runs a command opens after it
        // (D441: opening selects the new tab, taking the keyboard -- and ^C
        // -- from the running one).
        if let tabs = editorTabs, tabs.isBusy {
            tabs.whenIdle { [weak self] in
                self?.presentEditor(url: url, securityScoped: securityScoped, keys: keys)
            }
            return
        }
        let tabs = ensureEditor()
        guard tabs.open(url: url, securityScoped: securityScoped, keys: keys) else {
            let back = EditRequests.closed(url)
            let alert = UIAlertController(title: "Could not open file",
                                          message: url.lastPathComponent + GoviPadView.startError,
                                          preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "OK", style: .default) { _ in
                EditRequests.goBack(back) // once the reason has been read
            })
            (presentedViewController ?? self).present(alert, animated: true)
            if tabs.isEmpty {
                editorTabs = nil
                editorNav = nil
            }
            return
        }
        presentEditorWindow()
    }

    // presentEditorWindow shows the editor if it is not already up. Presents
    // are coalesced through presentScheduled: UIKit queues a present() made
    // during another transition and throws "already being presented" when the
    // queued one runs (two -open launch arguments arrive back to back), so at
    // most one present is issued per runloop turn, re-checking state when it
    // actually runs.
    private var presentScheduled = false

    private func presentEditorWindow() {
        guard let nav = editorNav else { return }
        if nav.presentingViewController != nil || nav.isBeingPresented || presentScheduled {
            return
        }
        presentScheduled = true
        DispatchQueue.main.async {
            self.presentScheduled = false
            guard let nav = self.editorNav, nav.presentingViewController == nil,
                  !nav.isBeingPresented else { return }
            if let presented = self.presentedViewController {
                presented.dismiss(animated: false) { self.presentEditorWindow() }
            } else {
                self.present(nav, animated: true)
            }
        }
    }
}
