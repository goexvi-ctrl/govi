import UIKit
import UniformTypeIdentifiers

// ShareViewController is GoVi's entry in the share sheet. It saves what was
// shared into the app group (SharedInbox) and opens the app on it.
//
// Selected text is saved as a file. A link is fetched: Safari shares only the
// address of what it shows, even for a plain text file, so the text has to be
// downloaded again (without Safari's cookies, so a page behind a login gives
// what a stranger would see).
@objc(ShareViewController)
final class ShareViewController: UIViewController {
    private struct Failure: LocalizedError {
        let errorDescription: String?
        init(_ s: String) { errorDescription = s }
    }

    private var work: Task<Void, Never>?

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        let spinner = UIActivityIndicatorView(style: .large)
        spinner.startAnimating()
        let label = UILabel()
        label.text = "Opening in GoVi\u{2026}"
        label.textColor = .secondaryLabel
        let cancel = UIButton(type: .system, primaryAction: UIAction(title: "Cancel") { [weak self] _ in
            self?.work?.cancel()
            self?.finish()
        })
        let stack = UIStackView(arrangedSubviews: [spinner, label, cancel])
        stack.axis = .vertical
        stack.alignment = .center
        stack.spacing = 16
        stack.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            stack.centerYAnchor.constraint(equalTo: view.centerYAnchor),
        ])
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        guard work == nil else { return }
        work = Task { @MainActor [weak self] in
            guard let self = self else { return }
            do {
                try await self.save()
                try Task.checkCancellation()
                // Without this the files still open when GoVi is next used.
                _ = await self.view.window?.windowScene?.open(SharedInbox.openURL, options: nil)
                self.finish()
            } catch {
                if !Task.isCancelled { self.fail(error) }
            }
        }
    }

    private func finish() {
        extensionContext?.completeRequest(returningItems: nil)
    }

    private func fail(_ error: Error) {
        let alert = UIAlertController(title: "Could not open in GoVi",
                                      message: error.localizedDescription, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "OK", style: .default) { [weak self] _ in
            self?.extensionContext?.cancelRequest(withError: error)
        })
        present(alert, animated: true)
    }

    // save puts everything shared into the inbox. Links count only when no
    // text came with them: an app may send both forms of one thing.
    private func save() async throws {
        let all = (extensionContext?.inputItems ?? [])
            .compactMap { $0 as? NSExtensionItem }.flatMap { $0.attachments ?? [] }
        let texts = all.filter { Self.textType($0) != nil }
        for p in texts {
            try await saveText(p, type: Self.textType(p)!)
        }
        guard texts.isEmpty else { return }
        let links = all.filter { $0.hasItemConformingToTypeIdentifier(UTType.url.identifier) }
        guard !links.isEmpty else { throw Failure("There is no text in what was shared.") }
        for p in links {
            guard let url = try await p.loadItem(forTypeIdentifier: UTType.url.identifier) as? URL else {
                throw Failure("The link could not be read.")
            }
            try await saveLink(url)
        }
    }

    // textType is the type to take text from p as: plain text if it has it.
    private static func textType(_ p: NSItemProvider) -> String? {
        let types = p.registeredTypeIdentifiers.filter { UTType($0)?.conforms(to: .text) == true }
        return types.first { UTType($0)?.conforms(to: .plainText) == true } ?? types.first
    }

    private func saveText(_ p: NSItemProvider, type: String) async throws {
        // Selected text comes as a string, which only loadItem gives as it is:
        // Safari's cannot be had as a String object, and its file
        // representation is an archive.
        if p.suggestedName == nil,
           let text = try await p.loadItem(forTypeIdentifier: type) as? String {
            let tmp = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
            defer { try? FileManager.default.removeItem(at: tmp) }
            try Data((text.hasSuffix("\n") ? text : text + "\n").utf8).write(to: tmp)
            try Self.put(tmp, name: "Shared text.txt")
            return
        }
        try await withCheckedThrowingContinuation { (c: CheckedContinuation<Void, Error>) in
            // The file exists only until this handler returns.
            p.loadFileRepresentation(forTypeIdentifier: type) { url, error in
                do {
                    guard let url = url else { throw error ?? Failure("The file could not be read.") }
                    try Self.put(url, name: url.lastPathComponent)
                    c.resume()
                } catch {
                    c.resume(throwing: error)
                }
            }
        }
    }

    private func saveLink(_ url: URL) async throws {
        if url.isFileURL {
            let scoped = url.startAccessingSecurityScopedResource()
            defer { if scoped { url.stopAccessingSecurityScopedResource() } }
            try Self.put(url, name: url.lastPathComponent)
            return
        }
        guard ["http", "https"].contains(url.scheme?.lowercased() ?? "") else {
            throw Failure("GoVi cannot open \(url.scheme ?? "this kind of"): links.")
        }
        let (file, response) = try await URLSession.shared.download(from: url)
        defer { try? FileManager.default.removeItem(at: file) }
        if let http = response as? HTTPURLResponse, !(200..<300).contains(http.statusCode) {
            throw Failure("The server answered \(http.statusCode) "
                + HTTPURLResponse.localizedString(forStatusCode: http.statusCode) + ".")
        }
        // The address's own name first: suggestedFilename adds .txt to
        // names whose extension it does not know.
        let last = url.lastPathComponent
        let name = (last as NSString).pathExtension.isEmpty ? response.suggestedFilename ?? last : last
        try Self.put(file, name: name)
    }

    // put saves file to the inbox if it is text: no NUL near its start.
    private static func put(_ file: URL, name: String) throws {
        let h = try FileHandle(forReadingFrom: file)
        defer { try? h.close() }
        if let head = try h.read(upToCount: 8192), head.contains(0) {
            throw Failure("\u{201C}\(name)\u{201D} is not a text file.")
        }
        try SharedInbox.put(file, name: name)
    }
}
