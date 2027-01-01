// What pbcopy, pbpaste and open need from an app for iOS: the clipboard, and the
// way to other apps. This file needs no other and can be copied into an app.
#if os(iOS)
import UIKit

/// The clipboard, for pbcopy and pbpaste. Any thread can call it, and it never waits
/// for the main one, which may itself be waiting for the command.
public enum ShellClipboard {
    public struct Problem: LocalizedError {
        public let message: String
        public var errorDescription: String? { message }
    }

    private static let lock = NSLock()
    private static var away = false // under `lock`
    @MainActor private static var started = false

    /// Once, before the first shell: from here on it is known whether the app is on
    /// the screen.
    @MainActor
    public static func start() {
        guard !started else { return }
        started = true
        set(away: UIApplication.shared.applicationState == .background)
        // Kept for as long as the app runs.
        for (name, away) in [(UIApplication.didEnterBackgroundNotification, true),
                             (UIApplication.willEnterForegroundNotification, false)] {
            _ = NotificationCenter.default.addObserver(
                forName: name, object: nil, queue: nil) { _ in set(away: away) }
        }
    }

    private static func set(away now: Bool) { lock.withLock { away = now } }

    public static func copy(_ text: String) throws {
        try checkOnScreen()
        UIPasteboard.general.string = text
    }

    /// The text on the clipboard, or "" if there is none. iOS may ask the user
    /// whether the app can have it, and the text may have to come from another
    /// device: this waits for both.
    public static func paste() throws -> String {
        try checkOnScreen()
        // This is known without asking anybody.
        guard UIPasteboard.general.hasStrings else { return "" }
        guard let text = UIPasteboard.general.string else {
            throw Problem(message: "the paste was not allowed")
        }
        return text
    }

    /// In the background an app finds the clipboard empty, which would look like
    /// an answer.
    private static func checkOnScreen() throws {
        if lock.withLock({ away }) {
            throw Problem(message: "the app is not on the screen, and has no access to the clipboard")
        }
    }
}

/// Links, for open.
public enum ShellLink {
    /// Hands `link` to iOS, which opens it in the app for it. `done` gets what
    /// went wrong, or nil.
    @MainActor
    public static func open(_ link: String, done: @escaping @MainActor (String?) -> Void) {
        guard let url = URL(string: link), url.scheme != nil else {
            return done("not a link")
        }
        // iOS opens another app only for one that is on the screen.
        guard UIApplication.shared.applicationState != .background else {
            return done("the app is not on the screen, and cannot open a link")
        }
        UIApplication.shared.open(url) { opened in
            MainActor.assumeIsolated {
                done(opened ? nil : "there is no app for this link")
            }
        }
    }
}
#endif
