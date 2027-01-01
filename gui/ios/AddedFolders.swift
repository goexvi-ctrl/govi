// What addfolder needs from an app for iOS: the Files dialog, and the folders
// chosen in it. This file needs no other and can be copied into an app.
#if os(iOS)
import UIKit
import UniformTypeIdentifiers

/// The folders outside the app's container that the user has added to the
/// shell. iOS lets an app into such a folder, and all below it, only once the
/// user has chosen that folder in the Files dialog. The app keeps a bookmark,
/// with which it is let in again each time it starts.
///
/// Each folder has a name, and a symbolic link of that name in the shell's home.
/// The links are made again at each start, for the real path of a folder can
/// change. Only links are ever replaced or removed, never a file or a folder.
///
/// Any thread can call the methods, except where it says otherwise.
public final class AddedFolders {
    public struct Folder: Codable, Equatable {
        public var name: String
        /// Where it really is.
        public var path: String
        /// The symbolic link that leads there.
        public var link: String
        /// It could not be opened when the app was started.
        public var missing: Bool
    }

    public struct Problem: LocalizedError {
        public let message: String

        public init(message: String) { self.message = message }
        public var errorDescription: String? { message }
    }

    /// Where iCloud Drive is on a device. Its name has a space, and the shell
    /// splits an unquoted variable there.
    public static let iCloudDrive =
        "/private/var/mobile/Library/Mobile Documents/com~apple~CloudDocs"

    /// A link to iCloud Drive that has no space in its path, for the variable
    /// ICLOUD. It leads to all of iCloud Drive, but the shell can open only
    /// what has been added of it.
    public let iCloudLink: String

    private struct Saved: Codable {
        var name: String
        var path: String
        var bookmark: Data
    }

    private struct Entry {
        var saved: Saved
        /// Nil if the folder is missing.
        var access: Access?
    }

    /// Access to a folder that could be opened, until end() is called.
    private final class Access {
        private let url: URL
        private let scoped: Bool

        /// Nil if the app cannot list the folder now. startAccessing... returns
        /// false for one that needs no permission, and true for some that are
        /// gone.
        init?(_ url: URL) {
            self.url = url
            scoped = url.startAccessingSecurityScopedResource()
            guard let listing = opendir(url.path) else {
                end()
                return nil
            }
            closedir(listing)
        }

        /// The app is out of the folder after this, unless it has access for
        /// another reason, such as a folder above it.
        func end() {
            if scoped { url.stopAccessingSecurityScopedResource() }
        }
    }

    private let home: URL
    private let defaults: UserDefaults
    private let key: String
    private let lock = NSLock()
    // Under `lock`.
    private var entries: [Entry] = []

    /// The open dialog. Main thread only.
    private var dialog: Dialog?

    /// `home` is the directory for the links. Call restore() before the first
    /// shell starts.
    public init(home: URL, defaults: UserDefaults = .standard, key: String = "addedFolders") {
        self.home = home
        self.defaults = defaults
        self.key = key
        iCloudLink = FileManager.default.urls(for: .libraryDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("iCloud").path
    }

    /// Opens the folders added before, and makes the links.
    public func restore() {
        makeLink(iCloudLink, to: Self.iCloudDrive)
        guard let data = defaults.data(forKey: key),
              let saved = try? JSONDecoder().decode([Saved].self, from: data) else { return }
        lock.withLock {
            entries = saved.map { saved in
                var entry = Entry(saved: saved, access: nil)
                var stale = false
                // Without the option, this would start the access a first time,
                // and the one stop in end() would not end it.
                guard let url = try? URL(resolvingBookmarkData: saved.bookmark,
                                         options: [.withoutUI, .withoutImplicitStartAccessing],
                                         relativeTo: nil, bookmarkDataIsStale: &stale),
                      let access = Access(url) else { return entry }
                entry.access = access
                entry.saved.path = Self.realPath(url.path)
                if stale, let bookmark = try? url.bookmarkData() { entry.saved.bookmark = bookmark }
                makeLink(link(saved.name), to: entry.saved.path)
                return entry
            }
            save()
        }
    }

    public var list: [Folder] { lock.withLock { entries.map(folder) } }

    /// Gives up the folder of that name: its link, and the access to it, also
    /// for a shell that is in it. The folder itself stays as it is.
    public func release(_ name: String) throws {
        try lock.withLock {
            guard let i = entries.firstIndex(where: { $0.saved.name == name }) else {
                throw Problem(message: "\(name): not an added folder")
            }
            if Self.destination(ofLink: link(name)) == entries[i].saved.path { unlink(link(name)) }
            entries.remove(at: i).access?.end()
            save()
        }
    }

    // MARK: adding

    /// Shows the Files dialog over `host`, and adds the folder that the user
    /// chooses. It opens at `path`, if it can show that. Without a name the
    /// folder is called as in the dialog. `done` is called once, with nil if
    /// the user chose none, unless cancelAdd() comes first. Main thread only.
    public func add(name: String?, at path: String?, over host: UIViewController,
                    done: @escaping (Result<Folder?, Error>) -> Void) {
        guard dialog == nil else {
            done(.failure(Problem(message: "the dialog is open already")))
            return
        }
        // Before the user goes looking for the folder.
        if let name, lock.withLock({ isTaken(name) }) {
            done(.failure(Problem(message: "\(name): exists already")))
            return
        }
        let dialog = Dialog { [weak self] url in
            guard let self else { return }
            self.dialog = nil
            done(Result { try url.map { try self.add($0, name: name) } })
        }
        self.dialog = dialog
        dialog.show(at: path.map(reachable), over: host)
    }

    /// Closes the dialog, if it is open. Main thread only.
    public func cancelAdd() {
        dialog?.cancel()
        dialog = nil
    }

    /// Adds a folder that the user has chosen in a dialog.
    public func add(_ url: URL, name: String?) throws -> Folder {
        try lock.withLock {
            guard let access = Access(url) else {
                throw Problem(message: "\(url.lastPathComponent): cannot be opened")
            }
            var added = false
            defer { if !added { access.end() } }
            let path = Self.realPath(url.path)
            let bookmark = try url.bookmarkData()
            if let i = entries.firstIndex(where: { $0.saved.path == path }) {
                let known = entries[i].saved.name
                guard name == nil || name == known else {
                    throw Problem(message: "\(path): added already, as \(known)")
                }
                entries[i].access?.end()
                entries[i] = Entry(saved: Saved(name: known, path: path, bookmark: bookmark),
                                   access: access)
                added = true
                makeLink(link(known), to: path)
                save()
                return folder(entries[i])
            }
            if let name, isTaken(name) { throw Problem(message: "\(name): exists already") }
            let entry = Entry(saved: Saved(name: name ?? freeName(for: url), path: path,
                                           bookmark: bookmark), access: access)
            guard makeLink(link(entry.saved.name), to: path) else {
                throw Problem(message: "\(entry.saved.name): the link could not be made")
            }
            entries.append(entry)
            added = true
            save()
            return folder(entry)
        }
    }

    // MARK: with `lock` held

    private func folder(_ entry: Entry) -> Folder {
        Folder(name: entry.saved.name, path: entry.saved.path,
               link: link(entry.saved.name), missing: entry.access == nil)
    }

    private func save() {
        defaults.set(try? JSONEncoder().encode(entries.map(\.saved)), forKey: key)
    }

    private func isTaken(_ name: String) -> Bool {
        var info = stat()
        return entries.contains { $0.saved.name == name } || lstat(link(name), &info) == 0
    }

    /// The folder's name in the dialog, with a number if that is taken. It has
    /// no spaces, which would have to be quoted in the shell.
    private func freeName(for url: URL) -> String {
        // The two at the top have names that the dialog does not show.
        let tops = ["com~apple~CloudDocs": "iCloud Drive",
                    "File Provider Storage": "On My \(UIDevice.current.userInterfaceIdiom == .phone ? "iPhone" : "iPad")"]
        let shown = (try? url.resourceValues(forKeys: [.localizedNameKey]))?.localizedName
        var name = (tops[url.lastPathComponent] ?? shown ?? url.lastPathComponent)
            .replacingOccurrences(of: "/", with: "-")
            .split(whereSeparator: \.isWhitespace).joined(separator: "-")
        if ["", ".", ".."].contains(name) { name = "folder" }
        var free = name, n = 1
        while isTaken(free) {
            n += 1
            free = "\(name)-\(n)"
        }
        return free
    }

    private func link(_ name: String) -> String { home.appendingPathComponent(name).path }

    // MARK: paths

    /// Makes a link, in place of one that is there but of nothing else.
    @discardableResult
    private func makeLink(_ link: String, to path: String) -> Bool {
        if let old = Self.destination(ofLink: link) {
            if old == path { return true }
            unlink(link)
        }
        return symlink(path, link) == 0
    }

    /// Nil if it is no link.
    private static func destination(ofLink link: String) -> String? {
        try? FileManager.default.destinationOfSymbolicLink(atPath: link)
    }

    private static func realPath(_ path: String) -> String {
        guard let real = realpath(path, nil) else { return path }
        defer { free(real) }
        return String(cString: real)
    }

    /// Where the dialog has to open for `path`. What is behind the link to
    /// iCloud Drive need not be open to the app, and then realpath fails.
    private func reachable(_ path: String) -> String {
        if path == iCloudLink || path.hasPrefix(iCloudLink + "/") {
            return Self.iCloudDrive + path.dropFirst(iCloudLink.count)
        }
        return Self.realPath(path)
    }
}

/// The Files dialog for one folder. Its owner keeps it, as the picker holds its
/// delegate weakly.
private final class Dialog: NSObject, UIDocumentPickerDelegate {
    private var done: ((URL?) -> Void)?
    private weak var picker: UIDocumentPickerViewController?
    private var watch: Timer?

    init(done: @escaping (URL?) -> Void) { self.done = done }

    func show(at path: String?, over host: UIViewController) {
        let picker = UIDocumentPickerViewController(forOpeningContentTypes: [.folder])
        picker.delegate = self
        picker.allowsMultipleSelection = false
        if let path { picker.directoryURL = URL(fileURLWithPath: path, isDirectory: true) }
        self.picker = picker
        host.present(picker, animated: true)
        // It can go without a word to its delegate, with its window or with what
        // it was presented from, and the shell would wait for ever. The delegate
        // has two seconds to be first. The first dialog takes some to come up.
        var shown = false, gone = 0
        watch = .scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in
            guard let self else { return }
            if self.picker?.presentingViewController != nil {
                shown = true
                gone = 0
            } else {
                gone += 1
                if gone == (shown ? 3 : 30) { finish(nil) }
            }
        }
    }

    func cancel() {
        watch?.invalidate()
        done = nil
        picker?.dismiss(animated: true)
    }

    private func finish(_ url: URL?) {
        watch?.invalidate()
        let done = self.done
        self.done = nil
        done?(url)
    }

    func documentPicker(_ controller: UIDocumentPickerViewController,
                        didPickDocumentsAt urls: [URL]) { finish(urls.first) }

    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) { finish(nil) }
}
#endif
