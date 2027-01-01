import UIKit

// ShellFolders connects the shell's addfolder to AddedFolders.swift, which
// shows the dialog and remembers the folders. That file is a copy of the one in
// smsh (swift/AddedFolders.swift); a test in gui/smshrun compares them.
enum ShellFolders {
    // The links are in Documents, which is the shell's home unless .smshrc sets
    // another.
    private static let added = AddedFolders(
        home: URL(fileURLWithPath: NSHomeDirectory() + "/Documents", isDirectory: true))

    // The request whose dialog is open. Main thread only.
    private static var asking: Int64?

    // start opens the folders added before, and gives the shell its command.
    static func start() {
        added.restore()
        // These are called on any thread, and as C functions can use only what
        // is static.
        let ask: @convention(c) (Int64, UnsafePointer<CChar>, UnsafePointer<CChar>) -> Void = {
            let (request, name, path) = ($0, String(cString: $1), String(cString: $2))
            DispatchQueue.main.async { ShellFolders.ask(request, name: name, path: path) }
        }
        let cancel: @convention(c) (Int64) -> Void = { request in
            DispatchQueue.main.async {
                guard ShellFolders.asking == request else { return }
                ShellFolders.asking = nil
                ShellFolders.added.cancelAdd()
            }
        }
        let release: @convention(c) (UnsafePointer<CChar>) -> UnsafeMutablePointer<CChar>? = {
            do {
                try ShellFolders.added.release(String(cString: $0))
                return nil
            } catch {
                return strdup(error.localizedDescription)
            }
        }
        let list: @convention(c) () -> UnsafeMutablePointer<CChar>? = { strdup(ShellFolders.json(ShellFolders.added.list)) }
        added.iCloudLink.withCString {
            GoviSetFolders(UnsafeMutablePointer(mutating: $0),
                           unsafeBitCast(ask, to: UnsafeMutableRawPointer.self),
                           unsafeBitCast(cancel, to: UnsafeMutableRawPointer.self),
                           unsafeBitCast(release, to: UnsafeMutableRawPointer.self),
                           unsafeBitCast(list, to: UnsafeMutableRawPointer.self))
        }
    }

    private static func ask(_ request: Int64, name: String, path: String) {
        guard let pane = ShellViewController.shown else {
            answer(request, nil, "the shell is not open")
            return
        }
        asking = request
        added.add(name: name.isEmpty ? nil : name, at: path.isEmpty ? nil : path, over: pane) { result in
            asking = nil
            switch result {
            case .success(let folder): answer(request, folder.map { json($0) }, nil)
            case .failure(let error): answer(request, nil, error.localizedDescription)
            }
        }
    }

    private static func answer(_ request: Int64, _ folder: String?, _ message: String?) {
        let f = folder.flatMap { strdup($0) }, m = message.flatMap { strdup($0) }
        GoviFolderAnswer(request, f, m)
        free(f)
        free(m)
    }

    private static func json<T: Encodable>(_ value: T) -> String {
        (try? JSONEncoder().encode(value)).flatMap { String(data: $0, encoding: .utf8) } ?? ""
    }
}
