import UIKit

// StartFolder is the folder GoVi works in when a document's own folder is out
// of reach. Picking a document in the Files browser grants access to that one
// file, not to the folder it is in, so ":e other", ":w new", ":!ls" and :shell
// all fail there. iPadOS grants a folder (and everything below it) only when
// the user picks the folder itself; the grant is kept as a bookmark and taken
// up again at every launch.
enum StartFolder {
    private static let bookmarkKey = "startFolderBookmark"
    private static let declinedKey = "startFolderDeclined"

    // suggested is where the folder picker opens the first time: GoVi in
    // iCloud Drive. A path the picker cannot show is ignored by it.
    static let suggested = URL(
        fileURLWithPath: "/private/var/mobile/Library/Mobile Documents/com~apple~CloudDocs/GoVi",
        isDirectory: true)

    // url is the folder in use, its security scope held; nil when none has
    // been chosen or it can no longer be reached.
    private(set) static var url: URL?
    private static var scoped = false

    // declined remembers "Not Now", so the question is not asked every launch.
    static var declined: Bool {
        get { UserDefaults.standard.bool(forKey: declinedKey) }
        set { UserDefaults.standard.set(newValue, forKey: declinedKey) }
    }

    // restore takes up the folder chosen in an earlier launch.
    static func restore() {
        guard let data = UserDefaults.standard.data(forKey: bookmarkKey) else { return }
        var stale = false
        guard let u = try? URL(resolvingBookmarkData: data, options: .withoutUI,
                               relativeTo: nil, bookmarkDataIsStale: &stale),
              use(u) else { return }
        if stale { try? save(u) }
    }

    // choose switches to a folder the user picked and remembers it.
    static func choose(_ u: URL) throws {
        let old = url, oldScoped = scoped
        guard use(u) else { throw CocoaError(.fileReadNoPermission) }
        if oldScoped { old?.stopAccessingSecurityScopedResource() }
        try save(u)
        declined = false
    }

    private static func save(_ u: URL) throws {
        UserDefaults.standard.set(try u.bookmarkData(), forKey: bookmarkKey)
    }

    // use starts access to u, leaving the current folder alone if it fails.
    private static func use(_ u: URL) -> Bool {
        let s = u.startAccessingSecurityScopedResource()
        guard canList(u.path) else {
            if s { u.stopAccessingSecurityScopedResource() }
            return false
        }
        url = u
        scoped = s
        return true
    }

    // workingDirectory is the directory to work in for the document at path:
    // its own folder when GoVi may list it, otherwise the start folder.
    static func workingDirectory(forDocument path: String) -> String {
        let dir = (path as NSString).deletingLastPathComponent
        if let start = url, !canList(dir) { return start.path }
        return dir
    }

    static func canList(_ dir: String) -> Bool {
        guard let d = opendir(dir) else { return false }
        closedir(d)
        return true
    }
}

// StartFolderPicker runs the system folder picker for StartFolder. Its owner
// keeps it: a picker holds its delegate weakly.
final class StartFolderPicker: NSObject, UIDocumentPickerDelegate {
    private weak var host: UIViewController?
    private var onChange: (() -> Void)?

    // present asks for a folder over host; onChange runs once it is in use.
    func present(from host: UIViewController, onChange: @escaping () -> Void) {
        self.host = host
        self.onChange = onChange
        let picker = UIDocumentPickerViewController(forOpeningContentTypes: [.folder])
        picker.delegate = self
        picker.allowsMultipleSelection = false
        picker.directoryURL = StartFolder.url ?? StartFolder.suggested
        host.present(picker, animated: true)
    }

    func documentPicker(_ controller: UIDocumentPickerViewController,
                        didPickDocumentsAt urls: [URL]) {
        guard let url = urls.first else { return }
        do {
            try StartFolder.choose(url)
            onChange?()
        } catch {
            let alert = UIAlertController(title: "Could not use that folder",
                                          message: error.localizedDescription,
                                          preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "OK", style: .default))
            host?.present(alert, animated: true)
        }
    }
}
