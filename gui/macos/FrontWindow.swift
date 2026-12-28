import AppKit

// The front editor window: where files open as tabs ("Tab of front window").
enum FrontWindow {
    // lastKey is the editor window or tab that last had the keyboard.
    static weak var lastKey: NSWindow?

    // among returns the front one of editors (nil if there is none). Another
    // window of the app, such as Settings, may be in front of it and is passed
    // over. NSApp.keyWindow will not do: it is nil while another app is active,
    // as it is when files arrive from the terminal.
    static func among(_ editors: [NSWindow]) -> NSWindow? {
        // While the app is hidden, orderedWindows is not in the order the
        // windows had, and a tab behind another one counts as visible.
        if !NSApp.isHidden, let w = NSApp.orderedWindows.first(where: {
            $0.isVisible && !$0.isMiniaturized && editors.contains($0)
        }) { return w }
        // None is on screen: the one used last.
        if let w = lastKey, editors.contains(w) { return w }
        return editors.first
    }
}
