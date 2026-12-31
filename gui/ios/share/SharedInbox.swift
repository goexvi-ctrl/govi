import Foundation

// SharedInbox passes files from the share extension to the app through their
// app group. The extension puts each file in a directory of its own, staged
// under a dot name and renamed when complete; the app moves the files out to
// its Documents/Shared folder, where they are ordinary documents (in Files,
// On My iPad > GoVi > Shared). Compiled into both the app and the extension.
enum SharedInbox {
    static let group = "group.io.github.goexvi-ctrl.govi"
    // openURL brings the app forward. It carries nothing: what to open is
    // whatever the inbox holds, so another app using the scheme gains nothing.
    static let openURL = URL(string: "govi-share://open")!

    private static var inbox: URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group)?
            .appendingPathComponent("Inbox", isDirectory: true)
    }

    // put copies the file at source into the inbox under name.
    static func put(_ source: URL, name: String) throws {
        guard let inbox = inbox else { throw CocoaError(.fileNoSuchFile) }
        let fm = FileManager.default
        let id = UUID().uuidString
        let staged = inbox.appendingPathComponent("." + id, isDirectory: true)
        try fm.createDirectory(at: staged, withIntermediateDirectories: true)
        do {
            try fm.copyItem(at: source, to: staged.appendingPathComponent(safe(name)))
            try fm.moveItem(at: staged, to: inbox.appendingPathComponent(id, isDirectory: true))
        } catch {
            try? fm.removeItem(at: staged)
            throw error
        }
    }

    // take empties the inbox into Documents/Shared and returns the documents
    // to open. A file identical to one already there is not saved twice.
    static func take() -> [URL] {
        let fm = FileManager.default
        guard let inbox = inbox,
              let dirs = try? fm.contentsOfDirectory(at: inbox, includingPropertiesForKeys: nil,
                                                     options: .skipsHiddenFiles),
              !dirs.isEmpty else { return [] }
        let shared = fm.urls(for: .documentDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("Shared", isDirectory: true)
        try? fm.createDirectory(at: shared, withIntermediateDirectories: true)
        var out: [URL] = []
        for dir in dirs {
            // Each directory holds one file. One that cannot be moved is
            // left to try again next time.
            guard let file = (try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil))?
                .first else {
                try? fm.removeItem(at: dir)
                continue
            }
            let dest = destination(for: file, in: shared)
            do {
                if !fm.fileExists(atPath: dest.path) { try fm.moveItem(at: file, to: dest) }
                try fm.removeItem(at: dir)
                out.append(dest)
            } catch {
                NSLog("GoVi: shared file %@: %@", file.lastPathComponent, error.localizedDescription)
            }
        }
        return out
    }

    // destination is where file goes in dir: its own name, or "name 2.ext"
    // and so on past files that hold something else.
    private static func destination(for file: URL, in dir: URL) -> URL {
        let fm = FileManager.default
        let ext = file.pathExtension
        let base = file.deletingPathExtension().lastPathComponent
        var dest = dir.appendingPathComponent(file.lastPathComponent)
        var n = 2
        while fm.fileExists(atPath: dest.path), !fm.contentsEqual(atPath: dest.path, andPath: file.path) {
            dest = dir.appendingPathComponent("\(base) \(n)" + (ext.isEmpty ? "" : "." + ext))
            n += 1
        }
        return dest
    }

    // safe makes a name from a URL or another app usable as one path element.
    static func safe(_ name: String) -> String {
        var s = name.replacingOccurrences(of: "/", with: "-")
            .components(separatedBy: .controlCharacters).joined()
        while s.hasPrefix(".") { s.removeFirst() }
        while s.utf8.count > 200 { s.removeFirst() } // keeps the extension
        return s.isEmpty ? "Shared.txt" : s
    }
}
