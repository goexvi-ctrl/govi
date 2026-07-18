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
    }

    required init?(coder: NSCoder) { fatalError("not used") }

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

    func presentEditor(url: URL, securityScoped: Bool, keys: String? = nil) {
        guard let editor = EditorViewController(url: url, securityScoped: securityScoped) else {
            let alert = UIAlertController(title: "Could not open file",
                                          message: url.lastPathComponent,
                                          preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "OK", style: .default))
            present(alert, animated: true)
            return
        }
        editor.pendingKeys = keys
        let nav = UINavigationController(rootViewController: editor)
        nav.modalPresentationStyle = .fullScreen
        // A document may be picked while a previous editor is still presented
        // (e.g. an -open URL arriving later); replace it.
        if let presented = presentedViewController {
            presented.dismiss(animated: false) {
                self.present(nav, animated: true)
            }
        } else {
            present(nav, animated: true)
        }
    }
}
