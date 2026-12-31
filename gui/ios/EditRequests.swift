import UIKit

// EditRequests opens files for another app of the same developer: iPadSSH,
// whose local shell has a vi command. That app cannot let GoVi into its own
// folder, so it leaves copies in the app group, in a directory for each request:
//
//   Edit/<UUID>/request.json   {"files": ["0/notes.txt"], "command": "12",
//                               "back": "ipadssh-edited://done"}
//   Edit/<UUID>/files/0/notes.txt
//   Edit/<UUID>/done           made here, when the files are closed
//
// and opens govi-edit://open?id=<UUID>. The files are edited where they are; a
// file that does not exist is a new one, as for vi. The other app watches the
// directory, brings back what is saved, and removes it once done is there.
// command is an ex command for the first file ("" for none), and back is
// opened when the last file is closed, to return to the other app.
//
// The scheme is new with this, so an app can tell from the URL failing to open
// that GoVi is missing or too old. Another app that uses it gains nothing: only
// apps with the group can make a request.
enum EditRequests {
    static let scheme = "govi-edit"

    private struct Request: Decodable {
        let files: [String]
        let command: String?
        let back: String?
    }

    // An Open is a request with tabs still open.
    private struct Open {
        let directory: URL
        let back: URL?
        var paths: Set<String>
    }

    private static var open: [String: Open] = [:]

    private static var root: URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: SharedInbox.group)?
            .appendingPathComponent("Edit", isDirectory: true)
    }

    // take returns what the request in url asks for: the documents to open and
    // the keys to type in the first, if any. It is nil if there is nothing to
    // open. The same link once more brings back the tabs that are still open;
    // for a request that is done, whose files may be gone, it does nothing.
    static func take(_ url: URL) -> (documents: [URL], keys: String?)? {
        guard let id = id(in: url), let root = root else { return nil }
        if let request = open[id] {
            return (request.paths.sorted().map(URL.init(fileURLWithPath:)), nil)
        }
        let directory = root.appendingPathComponent(id, isDirectory: true)
        guard !FileManager.default.fileExists(
            atPath: directory.appendingPathComponent("done").path) else { return nil }
        guard let data = try? Data(contentsOf: directory.appendingPathComponent("request.json")),
              let request = try? JSONDecoder().decode(Request.self, from: data) else {
            NSLog("GoVi: no edit request %@", id)
            return nil
        }
        let files = directory.appendingPathComponent("files", isDirectory: true)
        let documents = request.files
            .filter { !$0.split(separator: "/").contains("..") }
            .map { files.appendingPathComponent($0) }
        guard !documents.isEmpty else { return nil }
        open[id] = Open(directory: directory, back: request.back.flatMap(URL.init(string:)),
                        paths: Set(documents.map(key)))
        let command = (request.command ?? "").filter { !$0.isNewline && $0 != "\u{1b}" }
        return (documents, command.isEmpty ? nil : ":" + command + "\r")
    }

    // closed is told of every document whose tab is closed, or that could not
    // be opened. After the last of a request the other app is told; the caller
    // opens the link returned, if any, to give it the screen back.
    static func closed(_ document: URL) -> URL? {
        var back: URL?
        for (id, var request) in open {
            guard request.paths.remove(key(document)) != nil else { continue }
            guard request.paths.isEmpty else {
                open[id] = request
                continue
            }
            open[id] = nil
            finish(request.directory)
            back = request.back
        }
        return back
    }

    // goBack opens a link that closed returned.
    static func goBack(_ link: URL?) {
        if let link = link { UIApplication.shared.open(link) }
    }

    // endOld finishes the requests of an earlier run of GoVi, whose tabs are
    // gone, so that nobody waits for them. Called when the window is made, before
    // the first request is taken: the one GoVi was launched for is left alone.
    static func endOld(except url: URL?) {
        open = [:]
        let new = url.flatMap(id(in:))
        guard let root = root, let all = try? FileManager.default.contentsOfDirectory(
            at: root, includingPropertiesForKeys: nil) else { return }
        for directory in all where directory.lastPathComponent != new { finish(directory) }
    }

    // id returns the request a link is about, as its directory is called.
    private static func id(in url: URL) -> String? {
        URLComponents(url: url, resolvingAgainstBaseURL: false)?
            .queryItems?.first { $0.name == "id" }?.value
            .flatMap(UUID.init(uuidString:))?.uuidString
    }

    private static func finish(_ directory: URL) {
        do {
            try Data().write(to: directory.appendingPathComponent("done"))
        } catch {
            NSLog("GoVi: cannot end edit request %@: %@", directory.lastPathComponent,
                  error.localizedDescription)
        }
    }

    private static func key(_ document: URL) -> String { document.standardizedFileURL.path }
}
