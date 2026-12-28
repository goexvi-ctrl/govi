import AppKit

// The cut buffers belong to the window: its tabs share one set, a tab moved to
// another window uses that window's, and a tab dragged out to a window of its
// own takes a copy (gui/bridge/buffers.go, which does the work).
//
// To AppKit every tab is an NSWindow, and the window the user sees is an
// NSWindowTabGroup. A group keeps its identity when tabs join and leave it, and
// a tab torn off gets a new one. AppKit has no notification for a tab that
// moves, so the bridge is told where the tabs are before each input instead.
enum TabBuffers {
    static func arrange(_ tabs: [(handle: Int64, window: NSWindow)]) {
        var handles: [Int64] = []
        var keys: [Int64] = []
        for t in tabs {
            let owner: AnyObject = t.window.tabGroup ?? t.window
            handles.append(t.handle)
            keys.append(Int64(Int(bitPattern: Unmanaged.passUnretained(owner).toOpaque())))
        }
        GoviArrangeTabs(&handles, &keys, Int32(tabs.count))
    }
}
