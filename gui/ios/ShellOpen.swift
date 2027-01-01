import QuickLook
import UIKit
import UniformTypeIdentifiers

// ShellOpen is the app's part of the shell's open, pbcopy and pbpaste. Text
// opens in a tab of the editor, other files in Quick Look, and links in the app
// for them. The clipboard is done by ClipboardAndLinks.swift, a copy of the file
// in smsh (swift/ClipboardAndLinks.swift); a test in gui/smshrun compares them.
//
// The shell calls from threads of its own. While a ":!" command runs the main
// thread waits for it, and what open shows can appear only afterwards.
enum ShellOpen {
    // An Item is one thing to show. Of path and link one is "".
    private struct Item: Decodable {
        let name: String // as it was typed
        let path: String
        let link: String

        enum CodingKeys: String, CodingKey {
            case name = "Name", path = "Path", link = "Link"
        }
    }

    // What becomes of an item.
    private enum Target {
        case tab(URL)
        case preview(URL) // a copy
        case link(String)
        case problem(String)
    }

    // start gives the shell its commands, before the first one is opened.
    @MainActor static func start() {
        ShellClipboard.start()
        try? FileManager.default.removeItem(at: copies) // of the last run
        // As C functions these can use only what is static.
        let open: @convention(c) (Int64, UnsafePointer<CChar>, Int32) -> Void = { request, json, inShell in
            let items = (try? JSONDecoder().decode([Item].self, from: Data(String(cString: json).utf8))) ?? []
            ShellOpen.begin(request, items, inShell: inShell != 0)
        }
        let cancel: @convention(c) (Int64) -> Void = { _ = ShellOpen.take($0) }
        GoviSetOpener(unsafeBitCast(open, to: UnsafeMutableRawPointer.self),
                      unsafeBitCast(cancel, to: UnsafeMutableRawPointer.self))

        let copy: @convention(c) (UnsafeRawPointer, Int) -> UnsafeMutablePointer<CChar>? = { text, n in
            ShellOpen.problem {
                try ShellClipboard.copy(String(decoding: UnsafeRawBufferPointer(start: text, count: n), as: UTF8.self))
            }
        }
        let paste: @convention(c) (UnsafeMutablePointer<UnsafeMutableRawPointer?>, UnsafeMutablePointer<Int>)
            -> UnsafeMutablePointer<CChar>? = { text, n in
            ShellOpen.problem {
                let bytes = Array(try ShellClipboard.paste().utf8)
                guard !bytes.isEmpty, let data = malloc(bytes.count) else { return }
                memcpy(data, bytes, bytes.count)
                (text.pointee, n.pointee) = (data, bytes.count)
            }
        }
        GoviSetClipboard(unsafeBitCast(copy, to: UnsafeMutableRawPointer.self),
                         unsafeBitCast(paste, to: UnsafeMutableRawPointer.self))
    }

    // problem returns what goes wrong in work, as C has it, or nil.
    private static func problem(_ work: () throws -> Void) -> UnsafeMutablePointer<CChar>? {
        do {
            try work()
            return nil
        } catch {
            return strdup(error.localizedDescription)
        }
    }

    // MARK: - Requests

    // The requests that nothing has been shown for yet.
    private static let lock = NSLock()
    private static var waiting: Set<Int64> = []

    // take reports whether a request still waits, and that it no longer does.
    private static func take(_ request: Int64) -> Bool {
        lock.withLock { waiting.remove(request) != nil }
    }

    private static func begin(_ request: Int64, _ items: [Item], inShell: Bool) {
        _ = lock.withLock { waiting.insert(request) }
        // A file in iCloud Drive may have to be downloaded first.
        DispatchQueue.global(qos: .userInitiated).async {
            let targets = items.map(target)
            guard !inShell else {
                DispatchQueue.main.async {
                    guard take(request) else { return }
                    show(items, targets) { answer(request, $0) }
                }
                return
            }
            // The main thread waits for the command. What can be said now is its
            // answer, and the rest comes in an alert.
            guard take(request) else { return }
            answer(request, zip(items, targets).compactMap {
                guard case .problem(let why) = $1 else { return nil }
                return "\($0.name): \(why)"
            })
            let good = zip(items, targets).filter {
                if case .problem = $1 { return false }
                return true
            }
            guard !good.isEmpty else { return }
            DispatchQueue.main.async {
                show(good.map(\.0), good.map(\.1)) { problems in
                    guard !problems.isEmpty, let top = top() else { return }
                    let alert = UIAlertController(title: "Could not open everything",
                                                  message: problems.joined(separator: "\n"),
                                                  preferredStyle: .alert)
                    alert.addAction(UIAlertAction(title: "OK", style: .default))
                    top.present(alert, animated: true)
                }
            }
        }
    }

    private static func answer(_ request: Int64, _ problems: [String]) {
        problems.joined(separator: "\n").withCString {
            GoviOpened(request, UnsafeMutablePointer(mutating: $0))
        }
    }

    // MARK: - What to do with a file

    private static let copies = FileManager.default.temporaryDirectory
        .appendingPathComponent("open", isDirectory: true)

    // target says where an item goes, and makes the copy for Quick Look, which is
    // not to see the file change or go. It reads the file, which downloads it.
    private static func target(_ item: Item) -> Target {
        guard item.link.isEmpty else { return .link(item.link) }
        let url = URL(fileURLWithPath: item.path)
        do {
            switch try FileManager.default.attributesOfItem(atPath: item.path)[.type] as? FileAttributeType {
            case .typeRegular?: break
            case .typeDirectory?: return .problem("is a directory")
            default: return .problem("not a regular file")
            }
            var refused: NSError?
            var result = Result<Target, Error> { throw CocoaError(.fileReadUnknown) }
            NSFileCoordinator().coordinate(readingItemAt: url, options: [], error: &refused) { at in
                result = Result {
                    if try isText(at) { return .tab(url) }
                    let dir = copies.appendingPathComponent(UUID().uuidString, isDirectory: true)
                    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
                    let copy = dir.appendingPathComponent(url.lastPathComponent)
                    try FileManager.default.copyItem(at: at, to: copy)
                    return .preview(copy)
                }
            }
            if let refused { throw refused }
            return try result.get()
        } catch {
            return .problem(error.localizedDescription)
        }
    }

    // isText reports whether the editor is the place for a file: one without a NUL,
    // in any character set, but for those of which one wants to see the picture or
    // the page.
    private static func isText(_ file: URL) throws -> Bool {
        if let type = UTType(filenameExtension: file.pathExtension),
           [.image, .pdf, .rtf, .audiovisualContent, .archive].contains(where: type.conforms) {
            return false
        }
        let handle = try FileHandle(forReadingFrom: file)
        defer { try? handle.close() }
        return !(try handle.read(upToCount: 64 << 10) ?? Data()).contains(0)
    }

    // MARK: - Showing

    // show shows everything at once, when no command runs, and calls done with a
    // line for each item that cannot be shown. Links come last: when another app
    // is in front, this one can open nothing more.
    private static func show(_ items: [Item], _ targets: [Target], done: @escaping ([String]) -> Void) {
        guard let tabs = EditorTabsViewController.shown else {
            return done(items.map { "\($0.name): the editor is not open" })
        }
        guard !tabs.isBusy else {
            return tabs.whenIdle { show(items, targets, done: done) }
        }
        var problems = [String?](repeating: nil, count: items.count)
        func failed(_ i: Int, _ why: String) { problems[i] = "\(items[i].name): \(why)" }

        var previews: [URL] = [], links: [(Int, String)] = [], first: URL?
        for (i, target) in targets.enumerated() {
            switch target {
            case .problem(let why): failed(i, why)
            case .link(let link): links.append((i, link))
            case .preview(let copy):
                if QLPreviewController.canPreview(copy as NSURL) {
                    previews.append(copy)
                } else {
                    failed(i, "not text, and there is no preview for it")
                }
            case .tab(let url):
                if tabs.open(url: url, securityScoped: false) {
                    first = first ?? url
                } else {
                    let why = GoviPadView.startError.trimmingCharacters(in: .newlines)
                    failed(i, why.isEmpty ? "cannot be edited" : why.replacingOccurrences(of: "\n", with: "; "))
                }
            }
        }
        if let first { _ = tabs.open(url: first, securityScoped: false) } // in front

        func rest() {
            if !previews.isEmpty { Previews.shared.show(previews) }
            var left = links.count
            func finish() { if left == 0 { done(problems.compactMap { $0 }) } }
            finish()
            for (i, link) in links {
                MainActor.assumeIsolated {
                    ShellLink.open(link) { why in
                        if let why { failed(i, why) }
                        left -= 1
                        finish()
                    }
                }
            }
        }
        if first != nil {
            tabs.putShellAside(then: rest) // it covers the tabs
        } else {
            rest()
        }
    }

    // top is the view controller to present another from.
    fileprivate static func top() -> UIViewController? {
        var top = EditorTabsViewController.shown?.navigationController as UIViewController?
        while let next = top?.presentedViewController, !next.isBeingDismissed { top = next }
        return top
    }

    // MARK: - Quick Look

    // Previews shows files in Quick Look. Those that come while it is open are
    // added, and shown.
    private final class Previews: NSObject, QLPreviewControllerDataSource, QLPreviewControllerDelegate {
        static let shared = Previews()
        private var files: [URL] = []
        private weak var controller: QLPreviewController?

        func show(_ new: [URL]) {
            let first = files.count
            files += new
            if let controller, controller.presentingViewController != nil {
                controller.reloadData()
                controller.currentPreviewItemIndex = first
                return
            }
            let preview = QLPreviewController()
            preview.dataSource = self
            preview.delegate = self
            preview.currentPreviewItemIndex = first
            // So that the view below appears again, and takes the keyboard back.
            preview.modalPresentationStyle = .fullScreen
            controller = preview
            ShellOpen.top()?.present(preview, animated: true)
        }

        func numberOfPreviewItems(in controller: QLPreviewController) -> Int { files.count }

        func previewController(_ controller: QLPreviewController, previewItemAt index: Int) -> QLPreviewItem {
            files[index] as NSURL
        }

        func previewControllerDidDismiss(_ controller: QLPreviewController) {
            for file in files { try? FileManager.default.removeItem(at: file.deletingLastPathComponent()) }
            files = []
        }
    }
}
