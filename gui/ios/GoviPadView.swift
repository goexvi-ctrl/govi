import UIKit

// GoviPadView is one embedded govi editor rendered as a character grid, the
// iPadOS counterpart of the macOS GoviView. It owns the engine handle, paints
// the composed grid in a monospaced font, and feeds input from both the
// on-screen keyboard (UIKeyInput, plus an Esc/Ctrl/Tab/arrows shortcut-bar row)
// and a hardware keyboard (UIKeyCommand for the keys the text-input system
// doesn't deliver: Escape, arrows, paging, and Control chords).
class GoviPadView: UIView, UIKeyInput, UIEditMenuInteractionDelegate {

    // Engine special keys (engine.SpecialKey, see GoviKeySpecial).
    private enum SK {
        static let escape: Int32 = 1
        static let enter: Int32 = 2
        static let delete: Int32 = 5
        static let up: Int32 = 6
        static let down: Int32 = 7
        static let left: Int32 = 8
        static let right: Int32 = 9
        static let home: Int32 = 10
        static let end: Int32 = 11
        static let pageUp: Int32 = 12
        static let pageDown: Int32 = 13
    }

    private var handle: Int64
    private var timer: Timer?

    private var font = UIFont.monospacedSystemFont(ofSize: 15, weight: .regular)
    private var cellW: CGFloat = 8
    private var cellH: CGFloat = 18
    private let padding: CGFloat = 4
    private var rows = 0
    private var cols = 0

    private var fgColor = UIColor.label
    private var bgColor = UIColor.systemBackground

    // Sticky Control from the shortcut-bar button: the next typed character is
    // delivered as its C0 control code.
    private var ctrlArmed = false {
        didSet { ctrlButton.tintColor = ctrlArmed ? nil : UIColor.secondaryLabel }
    }
    private lazy var ctrlButton = UIBarButtonItem(
        title: "Ctrl", style: .plain, target: self, action: #selector(ctrlTapped))

    // Pan-to-scroll state: the pane under the initial touch and the vertical
    // distance not yet consumed as whole cells.
    private var panPane: Int32 = 0
    private var panResidual: CGFloat = 0

    var onTitleChange: ((String) -> Void)?
    var onQuit: (() -> Void)?
    // Invoked after input when :shell asked for an interactive shell; the host
    // presents its shell view (the engine has no terminal to hand off to).
    var onShellRequest: (() -> Void)?

    // The editor's working directory, used to seed an in-app shell session.
    var workingDirectory: String {
        guard handle != 0, let c = GoviCwd(handle) else { return "" }
        defer { GoviFree(c) }
        return String(cString: c)
    }

    // MARK: - Lifecycle

    init?(path: String) {
        let cwd = (path as NSString).deletingLastPathComponent
        let h = path.withCString { pathPtr in
            "".withCString { emptyPtr in
                cwd.withCString { cwdPtr in
                    GoviStart(UnsafeMutablePointer(mutating: pathPtr),
                              UnsafeMutablePointer(mutating: emptyPtr),
                              UnsafeMutablePointer(mutating: emptyPtr),
                              UnsafeMutablePointer(mutating: cwdPtr), 0)
                }
            }
        }
        if h == 0 { return nil }
        handle = h
        super.init(frame: .zero)
        isOpaque = true
        backgroundColor = bgColor
        updateMetrics()

        addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapped(_:))))
        let pan = UIPanGestureRecognizer(target: self, action: #selector(panned(_:)))
        pan.maximumNumberOfTouches = 2
        // Trackpad two-finger scroll and mouse wheels arrive as scroll events,
        // which a pan recognizer ignores unless it opts in.
        pan.allowedScrollTypesMask = .all
        addGestureRecognizer(pan)
        addGestureRecognizer(UIPinchGestureRecognizer(target: self, action: #selector(pinched(_:))))

        // Selection gestures, mirroring the macOS mouse model: long-press then
        // drag selects by character, double-tap selects the word, triple-tap
        // the row. Taps stack like mac click counts (the single-tap caret move
        // fires on the way to a double), so no require(toFail:) delays.
        let press = UILongPressGestureRecognizer(target: self, action: #selector(longPressed(_:)))
        addGestureRecognizer(press)
        let double = UITapGestureRecognizer(target: self, action: #selector(doubleTapped(_:)))
        double.numberOfTapsRequired = 2
        addGestureRecognizer(double)
        let triple = UITapGestureRecognizer(target: self, action: #selector(tripleTapped(_:)))
        triple.numberOfTapsRequired = 3
        addGestureRecognizer(triple)
        addInteraction(editMenu)
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    // shutdown releases the engine; the view must not be used afterwards.
    // The tab controller calls it only between commands (whenIdle); called
    // mid-command anyway, the bridge closes the engine when the command ends.
    func shutdown() {
        timer?.invalidate()
        timer = nil
        GoviClose(handle)
        handle = 0
    }

    // modified reports unsaved changes; mid-command (the tab strip refreshed
    // from the interrupt poll's pump) it is what the engine last said.
    var modified: Bool {
        if !engineBusy {
            lastModified = GoviModified(handle) != 0
        }
        return lastModified
    }
    private var lastModified = false

    // save writes the buffer to its file (":w"); returns success. It fails
    // mid-command rather than write a half-done buffer (callers wait for the
    // command with afterCommand).
    func save() -> Bool {
        guard !engineBusy else { return false }
        let ok = GoviSave(handle, nil) == 0
        step()
        return ok
    }

    // syncRecovery flushes the recovery file, once any running command is
    // done (the app can be backgrounded from inside one, D441).
    func syncRecovery() {
        afterCommand { [weak self] in
            guard let self = self, self.handle != 0 else { return }
            GoviSyncRecovery(self.handle)
        }
    }

    // MARK: - Geometry

    private func updateMetrics() {
        let attrs: [NSAttributedString.Key: Any] = [.font: font]
        cellW = ("0" as NSString).size(withAttributes: attrs).width
        cellH = ceil(font.lineHeight)
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        updateGeometry()
    }

    // updateGeometry recomputes the cell rows/cols for the current bounds and
    // tells the engine, then recomposes and repaints.
    private func updateGeometry() {
        guard handle != 0, !engineBusy else { return }
        // The epsilon keeps an exact fit from losing a column to sub-pixel
        // rounding (mirrors the macOS view).
        let w = max(1, Int((bounds.width - 2 * padding) / cellW + 1e-6))
        let h = max(2, Int((bounds.height - 2 * padding) / cellH + 1e-6))
        if w == cols && h == rows { return }
        cols = w
        rows = h
        GoviResize(handle, Int32(rows), Int32(cols))
        recompose()
        notifyTitle()
        setNeedsDisplay()
    }

    // MARK: - Engine step

    // engineBusy is set while a command runs inside engineInput. The engine's
    // interrupt poll pumps the run loop from within a long command, so input
    // handlers can fire re-entrantly: everything but ^C is queued in
    // pendingInput (type-ahead, replayed in order afterwards), and the direct
    // engine-touching paths (gestures, edit menu, resize) bail out while busy.
    // Actions from outside the view (the tab strip's close and select, Save,
    // backgrounding) wait in afterCommandQueue (D441: closing a tab inside a
    // running :g emptied the buffer). The bridge's command gate refuses
    // whatever slips through.
    private var engineBusy = false
    private var pendingInput: [() -> Void] = []
    private var afterCommandQueue: [() -> Void] = []

    var isEngineBusy: Bool { engineBusy }

    // afterCommand runs action now, or -- while a command runs -- once it and
    // the input typed during it are done.
    func afterCommand(_ action: @escaping () -> Void) {
        if engineBusy {
            afterCommandQueue.append(action)
        } else {
            action()
        }
    }

    // engineInput runs one unit of engine input, then refreshes everything.
    // Unlike the macOS app there is no separate engine queue: input runs on
    // the main thread. During a long command the engine's interrupt poll
    // keeps the run loop alive enough for a ^C to arrive (see sendControl).
    private func engineInput(_ body: @escaping () -> Void) {
        guard handle != 0 else { return }
        if engineBusy {
            pendingInput.append(body)
            return
        }
        runInput(body)
        while !pendingInput.isEmpty && handle != 0 {
            runInput(pendingInput.removeFirst())
        }
        pendingInput.removeAll() // closed by a :q in the type-ahead
        // Each action may close this tab (handle 0) or start more input.
        while !engineBusy && !afterCommandQueue.isEmpty {
            afterCommandQueue.removeFirst()()
        }
    }

    private func runInput(_ body: () -> Void) {
        engineBusy = true
        timer?.invalidate()
        timer = nil
        body()
        engineBusy = false
        step()
    }

    // step handles quit/bell/title, recomposes the grid, repaints, and arms
    // any pending timer, after every input (like the macOS view's step).
    private func step() {
        guard handle != 0 else { return }
        if GoviShouldQuit(handle) != 0 {
            onQuit?()
            return
        }
        if GoviTakeBell(handle) != 0 {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        }
        if GoviTakeShell(handle) != 0 {
            onShellRequest?()
        }
        notifyTitle()
        recompose()
        setNeedsDisplay()
        armTimer()
    }

    private func recompose() {
        reanchorSelection() // follow the text if the viewport scrolled
        GoviCompose(handle, Int32(rows), Int32(cols))
        syncColorsFromEngine()
        updateSpelling()
    }

    private func notifyTitle() {
        guard let c = GoviTitle(handle) else { return }
        let t = String(cString: c)
        GoviFree(c)
        onTitleChange?(t)
    }

    private func syncColorsFromEngine() {
        var fg = UIColor.label
        var bg = UIColor.systemBackground
        if let c = GoviForegroundSpec(handle) {
            if let parsed = ColorParserIOS.parse(String(cString: c)) { fg = parsed }
            GoviFree(c)
        }
        if let c = GoviBackgroundSpec(handle) {
            if let parsed = ColorParserIOS.parse(String(cString: c)) { bg = parsed }
            GoviFree(c)
        }
        if fg != fgColor || bg != bgColor {
            fgColor = fg
            bgColor = bg
            backgroundColor = bg
        }
    }

    // armTimer schedules the engine's pending timeout, if any: a showmatch
    // flash, an ambiguous map prefix, or a recovery-file sync.
    private func armTimer() {
        timer?.invalidate()
        timer = nil
        let h = handle
        var interval: TimeInterval = 0
        var fire: (() -> Void)?
        if GoviMatchPending(h) != 0 {
            // matchtime 0 holds the showmatch flash until the next key
            // (nvi: a 0 timeout is none, D370).
            guard GoviMatchTimeMS(h) > 0 else { return }
            interval = Double(GoviMatchTimeMS(h)) / 1000.0
            fire = { GoviFireTimeout(h) }
        } else if GoviMapPending(h) != 0 && GoviMapTimeoutMS(h) > 0 {
            // keytime / escapetime; with notimeout, wait for the next key.
            interval = Double(GoviMapTimeoutMS(h)) / 1000.0
            fire = { GoviFireTimeout(h) }
        } else if GoviNeedsRecoverySync(h) != 0 {
            interval = 2.0
            fire = { GoviSyncRecovery(h) }
        }
        guard let fire = fire else { return }
        timer = Timer.scheduledTimer(withTimeInterval: interval, repeats: false) { [weak self] _ in
            guard let self = self, self.handle == h else { return }
            self.engineInput(fire)
        }
    }

    // MARK: - Text input (on-screen and hardware keyboard)

    override var canBecomeFirstResponder: Bool { true }

    var hasText: Bool { true }

    func insertText(_ text: String) {
        if ctrlArmed {
            ctrlArmed = false
            if let scalar = text.unicodeScalars.first {
                sendControl(scalar)
                return
            }
        }
        if replaceWithText(text) { return } // typed over a selection
        if selActive { clearSelection() } // copy-only selection: drop it, type normally
        if text == "\n" {
            engineInput { [self] in GoviKeySpecial(handle, SK.enter, 0) }
            return
        }
        let scalars = Array(text.unicodeScalars)
        engineInput { [self] in
            for s in scalars {
                if s == "\n" {
                    GoviKeySpecial(handle, SK.enter, 0)
                } else {
                    GoviKeyRune(handle, Int32(bitPattern: UInt32(s.value)), 0)
                }
            }
        }
    }

    // deleteBackward is the Backspace key: ^? erases in insert mode and
    // reports "^? isn't a vi command" in command mode, matching nvi. With a
    // selection that captures input it deletes it; a copy-only selection is
    // just cleared.
    func deleteBackward() {
        if selActive && !engineBusy {
            if selectionCapturesInput() {
                deleteSelection()
            } else {
                clearSelection()
                step()
            }
            return
        }
        engineInput { [self] in GoviKeyRune(handle, 0x7f, 0) }
    }

    // sendControl delivers a character as its C0 control code (^A -> SOH).
    private func sendControl(_ scalar: Unicode.Scalar) {
        clearSelection() // a command cancels the selection
        let v = scalar.value
        let code: Int32
        if v <= 31 {
            code = Int32(v)
        } else {
            code = Int32(v & 0x1f)
        }
        // ^C while a command runs aborts it: GoviInterrupt only touches the
        // engine's atomic interrupt flag, the one call that is safe while the
        // engine is busy. It is not queued (matching the macOS app).
        if engineBusy && code == 3 {
            GoviInterrupt(handle)
            return
        }
        engineInput { [self] in GoviKeyRune(handle, code, 0) }
    }

    // sendSpecial / sendRune feed a key after cancelling any selection, the
    // shared path for special keys and the accessory-bar keys.
    private func sendSpecial(_ key: Int32) {
        clearSelection()
        engineInput { [self] in GoviKeySpecial(handle, key, 0) }
    }

    private func sendRune(_ r: Int32) {
        clearSelection()
        engineInput { [self] in GoviKeyRune(handle, r, 0) }
    }

    // MARK: - Hardware keys the text-input system does not deliver

    // Escape and Control chords are handled from the raw press events: on
    // real iPadOS hardware the text-input system consumes them before a
    // UIKeyCommand ever fires (the simulator is more permissive). Consuming
    // the press here (not calling super) keeps the text system out of it.
    override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        var handled = false
        for press in presses {
            if let key = press.key, handleHardwareKey(key) {
                handled = true
            }
        }
        if !handled {
            super.pressesBegan(presses, with: event)
        }
    }

    // handleHardwareKey consumes Escape and Control chords (^A..^Z and the
    // C0 punctuation vi uses: ^], ^^, ^_, ^@, ^[, ^\). Command shortcuts
    // (Cmd-C/X/V/A) and plain typing pass through to their usual paths.
    private func handleHardwareKey(_ key: UIKey) -> Bool {
        let mods = key.modifierFlags
        if mods.contains(.command) { return false }
        if key.keyCode == .keyboardEscape {
            sendSpecial(SK.escape)
            return true
        }
        if mods.contains(.control),
           let scalar = key.charactersIgnoringModifiers.unicodeScalars.first,
           scalar.isASCII {
            sendControl(scalar)
            return true
        }
        return false
    }

    // Arrows and paging do still arrive as key commands (with priority over
    // the system focus engine, which would otherwise navigate with them).
    override var keyCommands: [UIKeyCommand]? {
        var cmds: [UIKeyCommand] = []
        let specials: [(String, Selector)] = [
            (UIKeyCommand.inputUpArrow, #selector(kcUp)),
            (UIKeyCommand.inputDownArrow, #selector(kcDown)),
            (UIKeyCommand.inputLeftArrow, #selector(kcLeft)),
            (UIKeyCommand.inputRightArrow, #selector(kcRight)),
            (UIKeyCommand.inputPageUp, #selector(kcPageUp)),
            (UIKeyCommand.inputPageDown, #selector(kcPageDown)),
            (UIKeyCommand.inputHome, #selector(kcHome)),
            (UIKeyCommand.inputEnd, #selector(kcEnd)),
        ]
        for (input, action) in specials {
            let c = UIKeyCommand(input: input, modifierFlags: [], action: action)
            c.wantsPriorityOverSystemBehavior = true
            cmds.append(c)
        }
        return cmds
    }

    @objc private func kcEscape() { sendSpecial(SK.escape) }
    @objc private func kcUp() { sendSpecial(SK.up) }
    @objc private func kcDown() { sendSpecial(SK.down) }
    @objc private func kcLeft() { sendSpecial(SK.left) }
    @objc private func kcRight() { sendSpecial(SK.right) }
    @objc private func kcPageUp() { sendSpecial(SK.pageUp) }
    @objc private func kcPageDown() { sendSpecial(SK.pageDown) }
    @objc private func kcHome() { sendSpecial(SK.home) }
    @objc private func kcEnd() { sendSpecial(SK.end) }

    // MARK: - Accessory bar (above the on-screen keyboard)

    // The on-screen keyboard has no Escape, Control, Tab, or arrow keys, and
    // Escape at least is indispensable for vi; an accessory toolbar supplies
    // them. It only appears with the software keyboard, exactly when needed.
    private lazy var accessoryBar: UIToolbar = {
        ctrlButton.tintColor = UIColor.secondaryLabel
        let bar = UIToolbar(frame: CGRect(x: 0, y: 0, width: 320, height: 44))
        bar.autoresizingMask = .flexibleWidth
        let esc = UIBarButtonItem(title: "esc", style: .plain, target: self, action: #selector(escTapped))
        let tab = UIBarButtonItem(title: "tab", style: .plain, target: self, action: #selector(tabTapped))
        let colon = UIBarButtonItem(title: ":", style: .plain, target: self, action: #selector(colonTapped))
        let slash = UIBarButtonItem(title: "/", style: .plain, target: self, action: #selector(slashTapped))
        let left = UIBarButtonItem(image: UIImage(systemName: "arrow.left"), style: .plain,
                                   target: self, action: #selector(leftTapped))
        let down = UIBarButtonItem(image: UIImage(systemName: "arrow.down"), style: .plain,
                                   target: self, action: #selector(downTapped))
        let up = UIBarButtonItem(image: UIImage(systemName: "arrow.up"), style: .plain,
                                 target: self, action: #selector(upTapped))
        let right = UIBarButtonItem(image: UIImage(systemName: "arrow.right"), style: .plain,
                                    target: self, action: #selector(rightTapped))
        let flex = UIBarButtonItem(barButtonSystemItem: .flexibleSpace, target: nil, action: nil)
        bar.items = [esc, ctrlButton, tab, colon, slash, flex, left, down, up, right]
        return bar
    }()

    override var inputAccessoryView: UIView? { accessoryBar }

    @objc private func escTapped() { kcEscape() }
    @objc private func tabTapped() { sendRune(9) }
    @objc private func ctrlTapped() { ctrlArmed.toggle() }
    @objc private func colonTapped() { sendRune(Int32(UnicodeScalar(":").value)) }
    @objc private func slashTapped() { sendRune(Int32(UnicodeScalar("/").value)) }
    @objc private func leftTapped() { kcLeft() }
    @objc private func downTapped() { kcDown() }
    @objc private func upTapped() { kcUp() }
    @objc private func rightTapped() { kcRight() }

    // MARK: - Automation

    // feedKeys drives the editor from a launch argument (-keys), for testing
    // without a keyboard: \e (ESC), \n or \r (Enter), and \t are specials;
    // everything else is fed as typed characters.
    func feedKeys(_ s: String) {
        for scalar in s.unicodeScalars {
            switch scalar {
            case "\u{1b}":
                engineInput { [self] in GoviKeySpecial(handle, SK.escape, 0) }
            case "\n", "\r":
                engineInput { [self] in GoviKeySpecial(handle, SK.enter, 0) }
            default:
                engineInput { [self] in GoviKeyRune(handle, Int32(bitPattern: UInt32(scalar.value)), 0) }
            }
            if handle == 0 { return } // quit mid-sequence
        }
    }

    // MARK: - Touch

    // cellAt returns the grid cell under p, clamped into the grid: a drag that
    // leaves the view reports the nearest edge cell, so the engine is never
    // handed a cell it did not lay out (D440).
    private func cellAt(_ p: CGPoint) -> (x: Int32, y: Int32) {
        (Self.clampCell((p.x - padding) / cellW, cols),
         Self.clampCell((p.y - padding) / cellH, rows))
    }

    // clampCell turns a fractional cell coordinate into a cell index in
    // [0, count-1] (0 when count is 0 or v is not finite).
    private static func clampCell(_ v: CGFloat, _ count: Int) -> Int32 {
        guard v.isFinite, count > 0 else { return 0 }
        return Int32(min(max(v.rounded(.down), 0), CGFloat(count - 1)))
    }

    // tapped focuses the pane under the finger and moves the caret there when
    // the tap lands on buffer text (click-to-position). A tap on the cell the
    // cursor already occupies brings up the edit menu (the touch way to paste
    // with no selection).
    @objc private func tapped(_ g: UITapGestureRecognizer) {
        guard !engineBusy else { return }
        if !isFirstResponder {
            becomeFirstResponder()
        }
        let hadSelection = selActive
        clearSelection()
        let point = g.location(in: self)
        let (x, y) = cellAt(point)
        let atCursor = x == GoviCursorX(handle) && y == GoviCursorY(handle)
        engineInput { [self] in
            var region: Int32 = 0
            let pane = GoviPaneAt(handle, x, y, &region)
            if region == 1 { // text area
                GoviPaneFocus(handle, pane)
                var line: Int64 = 0
                var col: Int32 = 0
                GoviCellToPos(handle, x, y, &line, &col)
                GoviMoveCursor(handle, line, col)
            }
        }
        if !hadSelection && atCursor {
            showEditMenu(at: point)
        }
    }

    // panned scrolls the pane under the initial touch, terminal-style: the
    // content follows the finger, one whole cell row at a time; the cursor
    // stays put until the next edit or motion.
    @objc private func panned(_ g: UIPanGestureRecognizer) {
        guard !engineBusy else { return }
        switch g.state {
        case .began:
            let (x, y) = cellAt(g.location(in: self))
            var region: Int32 = 0
            panPane = GoviPaneAt(handle, x, y, &region)
            panResidual = 0
        case .changed:
            let dy = g.translation(in: self).y
            g.setTranslation(.zero, in: self)
            panResidual += dy
            let lines = Int32(panResidual / cellH)
            if lines != 0 {
                panResidual -= CGFloat(lines) * cellH
                let pane = panPane
                engineInput { [self] in GoviPaneScrollBy(handle, pane, -lines) }
            }
        default:
            break
        }
    }

    // pinched adjusts the font size (there is no Settings window on iPad yet).
    @objc private func pinched(_ g: UIPinchGestureRecognizer) {
        guard !engineBusy, g.state == .changed || g.state == .ended else { return }
        let size = min(28, max(9, font.pointSize * g.scale))
        g.scale = 1
        if abs(size - font.pointSize) < 0.5 { return }
        font = UIFont.monospacedSystemFont(ofSize: size, weight: .regular)
        updateMetrics()
        cols = 0 // force updateGeometry to resend even if rows/cols round the same
        updateGeometry()
    }

    // selfTest exercises the selection/clipboard plumbing from the -selftest
    // launch argument (gestures cannot be injected headlessly). Results are
    // NSLog'd with a GOVI-SELFTEST prefix for the harness to read.
    func selfTest(_ what: String) {
        switch what {
        case "select":
            // Select the word at line 1 col 6 and leave it highlighted.
            if let (a, b) = wordCells(at: posCell(1, 6)) {
                setScreenSel(a, b)
                step()
            }
        case "clipboard":
            // Copy a word.
            if let (a, b) = wordCells(at: posCell(1, 0)) {
                setScreenSel(a, b)
                step()
            }
            copy(nil)
            NSLog("GOVI-SELFTEST-A: [%@]", UIPasteboard.general.string ?? "nil")
            clearSelection()
            step()
            // Select All, copy the whole buffer.
            selectAll(nil)
            copy(nil)
            NSLog("GOVI-SELFTEST-B: [%@]", UIPasteboard.general.string ?? "nil")
            clearSelection()
            step()
            // Paste over a selection in insert mode (contextual mode captures).
            feedKeys("i")
            if let (a, b) = wordCells(at: posCell(1, 6)) {
                setScreenSel(a, b)
                step()
            }
            UIPasteboard.general.string = "ZULU"
            paste(nil)
            feedKeys("\u{1b}:wq\r")
        case "spell":
            step()
            let words = misspellings.map { m -> String in
                let t = lineText(m.line)
                let sc = Array(t.unicodeScalars)
                let w = String(String.UnicodeScalarView(sc[m.start..<min(m.end, sc.count)]))
                return "\(m.line):\(m.start)-\(m.end):\(w)"
            }
            NSLog("GOVI-SELFTEST-SPELL: [%@] lang=%@", words.joined(separator: " "), spellLanguage)
            if let m = misspellings.first {
                editMenuCell = posCell(m.line, m.start)
                NSLog("GOVI-SELFTEST-GUESSES: %d", spellingSuggestions().count)
            }
        case "spellfix":
            step()
            if let m = misspellings.first {
                replaceMisspelling(m, with: "This")
            }
            feedKeys(":wq\r")
        case "shell":
            // Drive an interactive shell session through the same bridge calls
            // the shell view uses, verifying the in-process REPL end to end:
            // output, persisted state (a var set on one line seen on the next),
            // a multi-line construct, and the exit builtin.
            let cwd = workingDirectory
            let s = cwd.withCString { GoviShellOpen(UnsafeMutablePointer(mutating: $0), 80, 24) }
            func feed(_ line: String) -> String {
                guard let c = line.withCString({
                    GoviShellFeed(s, UnsafeMutablePointer(mutating: $0))
                }) else { return "" }
                defer { GoviFree(c) }
                return String(cString: c)
            }
            let echo = feed("echo hello world").trimmingCharacters(in: .newlines)
            _ = feed("x=42")
            let vari = feed("echo $x").trimmingCharacters(in: .newlines)
            _ = feed("for n in a b c; do")
            let loop = feed("echo \"<$n>\"; done").replacingOccurrences(of: "\n", with: " ")
            let exited = GoviShellExited(s) != 0
            _ = feed("exit")
            let exitedAfter = GoviShellExited(s) != 0
            NSLog("GOVI-SELFTEST-SHELL: echo=[%@] var=[%@] loop=[%@] exitedBefore=%d exitedAfter=%d",
                  echo, vari, loop, exited ? 1 : 0, exitedAfter ? 1 : 0)
            GoviShellClose(s)
        case "interrupt":
            // A timer can only fire if the engine's interrupt poll pumps the
            // run loop mid-command, so this exercises the whole chain short
            // of the physical keypress.
            Timer.scheduledTimer(withTimeInterval: 0.3, repeats: false) { [weak self] _ in
                guard let self = self, self.engineBusy else { return }
                NSLog("GOVI-SELFTEST-INTERRUPT: pump delivered timer, interrupting")
                GoviInterrupt(self.handle)
            }
            let t0 = CFAbsoluteTimeGetCurrent()
            feedKeys(":g/a/s/a/b/g\r")
            let dt = CFAbsoluteTimeGetCurrent() - t0
            NSLog("GOVI-SELFTEST-INTERRUPT: elapsed=%.2fs status=[%@]",
                  dt, rowText(rows - 1) ?? "")
        default:
            break
        }
    }

    // MARK: - Selection

    // The selection model is the macOS view's, minus block (Option-drag)
    // selections: one screen-cell selection drives highlight and copy in
    // every mode. It is buffer-anchored whenever it lies wholly on buffer
    // text, so the highlight follows the text when the viewport scrolls, and
    // an edit (cut, paste-over, replace-on-type, delete) applies only then.
    private typealias ScreenCell = (x: Int32, y: Int32)
    private typealias Caret = (line: Int64, col: Int)

    private var selActive = false
    private var selLineGran = false // triple-tap: copy includes the newline
    private var selWholeBuffer = false
    private var selBufBacked = false
    private var selEdit: (a: Caret, b: Caret) = ((0, 0), (0, 0))
    private var selDrawA: Caret = (0, 0)
    private var selDrawB: Caret = (0, 0)
    private var screenSelStart: ScreenCell = (0, 0)
    private var screenSelEnd: ScreenCell = (0, 0)
    private var bufA: Caret = (0, 0)
    private var bufB: Caret = (0, 0)
    private var dragging = false
    private var dragAnchor: ScreenCell = (0, 0)
    private lazy var editMenu = UIEditMenuInteraction(delegate: self)
    private var editMenuCell: ScreenCell = (0, 0)

    private func showEditMenu(at point: CGPoint) {
        editMenuCell = cellAt(point)
        editMenu.presentEditMenu(with: UIEditMenuConfiguration(identifier: nil, sourcePoint: point))
    }

    // The edit menu delegate prepends spelling suggestions when the menu is
    // opened on a misspelled word (tap at the cursor, or a selection ending
    // there), ahead of the standard Copy/Cut/Paste/Select All items.
    func editMenuInteraction(_ interaction: UIEditMenuInteraction,
                             menuFor configuration: UIEditMenuConfiguration,
                             suggestedActions: [UIMenuElement]) -> UIMenu? {
        let suggestions = spellingSuggestions()
        if suggestions.isEmpty {
            return UIMenu(children: suggestedActions)
        }
        return UIMenu(children: suggestions + [UIMenu(options: .displayInline, children: suggestedActions)])
    }

    private func editBeep() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
    }

    private func clearSelection() {
        if !selActive { return }
        selActive = false
        selLineGran = false
        selWholeBuffer = false
        selBufBacked = false
        GoviSetSelection(handle, 0, 0, 0, 0, 0)
        GoviSetScreenSelection(handle, 0, 0, 0, 0, 0, 0)
    }

    // setScreenSel stores and highlights a reading-order screen selection from
    // a to b; a == b is a valid one-cell selection.
    private func setScreenSel(_ a: ScreenCell, _ b: ScreenCell) {
        selActive = true
        selWholeBuffer = false
        selBufBacked = false // recomputed below; keep editRange on the engine path
        screenSelStart = a
        screenSelEnd = b
        GoviSetScreenSelection(handle, 1, 1, a.x, a.y, b.x, b.y)
        // Anchor in buffer coordinates so the highlight tracks the text on
        // scroll; editRange is non-nil exactly when the selection lies
        // entirely on buffer rows.
        if let r = editRange() {
            selBufBacked = true
            selEdit = ((r.0, r.1), (r.2, r.3))
            selDrawA = cellToPos(a)
            selDrawB = cellToPos(b)
        }
    }

    // setBufferAll stores and highlights the Select All range in buffer
    // coordinates so it can cover text scrolled off screen.
    private func setBufferAll(_ a: Caret, _ b: Caret) {
        if a.line == b.line && a.col == b.col {
            clearSelection()
            return
        }
        selActive = true
        selLineGran = false
        selWholeBuffer = true
        selBufBacked = false
        bufA = a
        bufB = b
        GoviSetSelection(handle, 1, a.line, Int32(a.col), b.line, Int32(b.col))
    }

    private func caretBefore(_ a: Caret, _ b: Caret) -> Bool {
        a.line < b.line || (a.line == b.line && a.col < b.col)
    }

    // editRange returns the buffer caret range [a, b) for the current
    // selection when it is editable: the whole-buffer Select All, or a screen
    // selection lying entirely on buffer text. nil when it touches a
    // non-buffer cell (status, ~, gutter, overlay, ex transcript).
    private func editRange() -> (Int64, Int, Int64, Int)? {
        guard selActive else { return nil }
        if selWholeBuffer {
            if caretBefore(bufB, bufA) { return (bufB.line, bufB.col, bufA.line, bufA.col) }
            return (bufA.line, bufA.col, bufB.line, bufB.col)
        }
        // Buffer-anchored: return the stored range, since the on-screen cells
        // may have been clamped to the visible region after scrolling.
        if selBufBacked {
            return (selEdit.a.line, selEdit.a.col, selEdit.b.line, selEdit.b.col)
        }
        var l1: Int64 = 0, c1: Int32 = 0, l2: Int64 = 0, c2: Int32 = 0
        if GoviSelectionEditRange(handle, &l1, &c1, &l2, &c2) != 0 {
            return (l1, Int(c1), l2, Int(c2))
        }
        return nil
    }

    // bufferCopyRange is editRange, extended through the newline for a
    // triple-tap line selection.
    private func bufferCopyRange() -> (Int64, Int, Int64, Int)? {
        guard let r = editRange() else { return nil }
        if selLineGran && r.2 < GoviLineCount(handle) {
            return (r.0, r.1, r.2 + 1, 0)
        }
        return r
    }

    // selectionCapturesInput reports whether an editing input (typed text,
    // paste, Cut, Backspace) acts on the selection rather than passing to the
    // engine: never in terminal selection mode, always in gui mode, and while
    // inserting in contextual mode.
    private func selectionCapturesInput() -> Bool {
        guard selActive else { return false }
        switch GoviMode(handle) {
        case 0: return false // terminal
        case 1: return true // gui
        default: return GoviInsertActive(handle) != 0 // contextual
        }
    }

    // replaceWithText replaces the selection with s and returns true when the
    // selection captures the input; a captured but non-editable selection
    // beeps and is consumed. false passes the input through.
    private func replaceWithText(_ s: String) -> Bool {
        guard selActive, !engineBusy, selectionCapturesInput() else { return false }
        guard let r = editRange() else {
            clearSelection()
            editBeep()
            step()
            return true
        }
        var buf = Array(s.utf8CString)
        buf.withUnsafeMutableBufferPointer {
            GoviReplaceType(handle, r.0, Int32(r.1), r.2, Int32(r.3), $0.baseAddress)
        }
        clearSelection()
        step()
        return true
    }

    private func deleteSelection() {
        guard let r = editRange() else {
            clearSelection()
            editBeep()
            step()
            return
        }
        GoviDeleteRange(handle, r.0, Int32(r.1), r.2, Int32(r.3))
        clearSelection()
        step()
    }

    // MARK: - Selection geometry helpers

    private func cellMapsToBuffer(_ c: ScreenCell) -> Bool {
        var line: Int64 = 0, col: Int32 = 0
        return GoviScreenToBuffer(handle, c.x, c.y, &line, &col) != 0
    }

    private func cellToPos(_ c: ScreenCell) -> Caret {
        var line: Int64 = 0, col: Int32 = 0
        GoviCellToPos(handle, c.x, c.y, &line, &col)
        return (line, Int(col))
    }

    private func posCellVis(_ p: Caret) -> (cell: ScreenCell, visible: Bool) {
        var x: Int32 = 0, y: Int32 = 0, vis: Int32 = 0
        GoviPosToCell(handle, p.line, Int32(p.col), &x, &y, &vis)
        return ((x, y), vis != 0)
    }

    private func posCell(_ line: Int64, _ col: Int) -> ScreenCell {
        posCellVis((line, col)).cell
    }

    // firstBufferX is the first column on row y that maps to buffer text
    // (just past the line-number gutter), or nil if the row has none.
    private func firstBufferX(onRow y: Int32) -> Int32? {
        var x: Int32 = 0
        while x < Int32(cols) {
            if cellMapsToBuffer((x, y)) { return x }
            x += 1
        }
        return nil
    }

    private func activePaneGeom() -> (roff: Int32, coff: Int32, rows: Int32, cols: Int32, top: Int64)? {
        let n = GoviPaneCount(handle)
        for i in 0..<n {
            var roff: Int32 = 0, coff: Int32 = 0, prows: Int32 = 0, pcols: Int32 = 0, active: Int32 = 0
            guard GoviPaneGeom(handle, i, &roff, &coff, &prows, &pcols, &active) != 0, active != 0 else {
                continue
            }
            var top: Int64 = 0, lines: Int64 = 0, viewRows: Int32 = 0, scrollable: Int32 = 0
            GoviPaneScrollInfo(handle, i, &top, &lines, &viewRows, &scrollable)
            return (roff, coff, prows, pcols, top)
        }
        return nil
    }

    // reanchorSelection recomputes a buffer-anchored selection's screen cells
    // from its buffer endpoints, so the highlight follows the text when the
    // view scrolls (endpoints past an edge are clamped; a selection scrolled
    // entirely off-screen keeps its anchors but shows no highlight). Called
    // before every compose; a no-op when nothing has moved.
    private func reanchorSelection() {
        guard selActive, selBufBacked, !selWholeBuffer, !dragging,
              GoviExActive(handle) == 0, let pane = activePaneGeom() else { return }
        var lo = selDrawA, hi = selDrawB
        if caretBefore(hi, lo) { swap(&lo, &hi) }
        let loR = posCellVis(lo), hiR = posCellVis(hi)
        if (!hiR.visible && hi.line < pane.top) || (!loR.visible && lo.line >= pane.top) {
            screenSelStart = (0, 0)
            screenSelEnd = (0, 0)
            GoviSetScreenSelection(handle, 0, 0, 0, 0, 0, 0)
            return
        }
        let loCell: ScreenCell
        if loR.visible {
            loCell = loR.cell
        } else {
            let fx = firstBufferX(onRow: pane.roff)
            loCell = ((fx != nil && fx! >= pane.coff) ? fx! : pane.coff, pane.roff)
        }
        let hiCell: ScreenCell = hiR.visible ? hiR.cell
            : (pane.coff + pane.cols - 1, pane.roff + pane.rows - 1)
        screenSelStart = loCell
        screenSelEnd = hiCell
        GoviSetScreenSelection(handle, 1, 1, loCell.x, loCell.y, hiCell.x, hiCell.y)
    }

    // MARK: - Word / line spans (double / triple tap)

    private enum ClickClass { case blank, word, punct }

    private func clickClass(_ ch: Character) -> ClickClass {
        if ch == " " || ch == "\t" { return .blank }
        if ch.isLetter || ch.isNumber || ch == "_" { return .word }
        return .punct
    }

    private func wordBounds(in row: String, at col: Int) -> (Int, Int) {
        let chars = Array(row)
        guard !chars.isEmpty else { return (0, 0) }
        var c = col
        if c >= chars.count { c = chars.count - 1 }
        if c < 0 { c = 0 }
        let cls = clickClass(chars[c])
        var start = c, end = c + 1
        while start > 0 && clickClass(chars[start - 1]) == cls { start -= 1 }
        while end < chars.count && clickClass(chars[end]) == cls { end += 1 }
        return (start, end)
    }

    // wordCells returns the inclusive screen-cell span of the word at c:
    // engine (vi) word boundaries on buffer rows, screen-row boundaries
    // elsewhere. nil when c is not on a word.
    private func wordCells(at c: ScreenCell) -> (ScreenCell, ScreenCell)? {
        if cellMapsToBuffer(c) {
            var l1: Int64 = 0, c1: Int32 = 0, l2: Int64 = 0, c2: Int32 = 0
            GoviWordRange(handle, c.x, c.y, &l1, &c1, &l2, &c2)
            if l1 == l2 && c2 <= c1 { return nil }
            return (posCell(l1, Int(c1)), posCell(l2, Int(c2) - 1))
        }
        guard let row = rowText(Int(c.y)) else { return nil }
        let (s, e) = wordBounds(in: row, at: Int(c.x))
        if e <= s { return nil }
        return ((Int32(s), c.y), (Int32(e - 1), c.y))
    }

    // lineCells returns the inclusive screen-cell span of the visible row at
    // c, skipping the line-number gutter on buffer rows.
    private func lineCells(at c: ScreenCell) -> (ScreenCell, ScreenCell) {
        let len = rowText(Int(c.y))?.count ?? 0
        let startX = firstBufferX(onRow: c.y) ?? 0
        let endX = Int32(max(Int(startX), len - 1))
        return ((startX, c.y), (endX, c.y))
    }

    // MARK: - Selection gestures

    @objc private func longPressed(_ g: UILongPressGestureRecognizer) {
        guard !engineBusy else { return }
        let point = g.location(in: self)
        switch g.state {
        case .began:
            if !isFirstResponder { becomeFirstResponder() }
            dragging = true
            dragAnchor = cellAt(point)
            selLineGran = false
            setScreenSel(dragAnchor, dragAnchor)
            step()
        case .changed:
            guard dragging else { return }
            setScreenSel(dragAnchor, cellAt(point))
            step()
        case .ended, .cancelled, .failed:
            dragging = false
            if selActive {
                showEditMenu(at: point)
            }
        default:
            break
        }
    }

    @objc private func doubleTapped(_ g: UITapGestureRecognizer) {
        guard !engineBusy else { return }
        let point = g.location(in: self)
        guard let (a, b) = wordCells(at: cellAt(point)) else { return }
        selLineGran = false
        setScreenSel(a, b)
        step()
        showEditMenu(at: point)
    }

    @objc private func tripleTapped(_ g: UITapGestureRecognizer) {
        guard !engineBusy else { return }
        let point = g.location(in: self)
        let (a, b) = lineCells(at: cellAt(point))
        setScreenSel(a, b)
        selLineGran = true
        step()
        showEditMenu(at: point)
    }

    // MARK: - Clipboard (edit menu and hardware Cmd-C/X/V/A)

    override func canPerformAction(_ action: Selector, withSender sender: Any?) -> Bool {
        switch action {
        case #selector(copy(_:)):
            return selActive
        case #selector(cut(_:)):
            return selActive && selectionCapturesInput() && bufferCopyRange() != nil
        case #selector(paste(_:)):
            return UIPasteboard.general.hasStrings
        case #selector(selectAll(_:)):
            return true
        default:
            return false
        }
    }

    override func copy(_ sender: Any?) {
        guard selActive, !engineBusy else { return }
        let s: String
        if let r = bufferCopyRange() {
            // Editable buffer selection: copy buffer text (no line-number gutter).
            s = bridgeString(GoviRangeText(handle, r.0, Int32(r.1), r.2, Int32(r.3)))
        } else {
            // Non-buffer selection (status/overlay/ex/~): copy what is on screen.
            s = bridgeString(GoviScreenLinearRangeText(handle, screenSelStart.x, screenSelStart.y,
                                                       screenSelEnd.x, screenSelEnd.y))
        }
        UIPasteboard.general.string = s
    }

    override func cut(_ sender: Any?) {
        guard !engineBusy else { return }
        guard selActive, selectionCapturesInput() else { editBeep(); return }
        guard let r = bufferCopyRange() else { editBeep(); return }
        copy(sender)
        GoviDeleteRange(handle, r.0, Int32(r.1), r.2, Int32(r.3))
        clearSelection()
        step()
    }

    override func paste(_ sender: Any?) {
        guard !engineBusy else { return }
        guard let s = UIPasteboard.general.string else { return }
        if selActive && selectionCapturesInput() {
            // Replace the selection: a bounded edit, run directly.
            guard let r = editRange() else {
                clearSelection()
                editBeep()
                step()
                return
            }
            var buf = Array(s.utf8CString)
            buf.withUnsafeMutableBufferPointer {
                GoviReplaceText(handle, r.0, Int32(r.1), r.2, Int32(r.3), $0.baseAddress)
            }
            clearSelection()
            step()
        } else {
            // Copy-only or no selection: drop any highlight and feed the text
            // in the current mode, so a colon-line paste runs as a command,
            // insert mode inserts literally, command mode interprets it.
            if selActive { clearSelection() }
            var bytes = Array(s.utf8CString)
            engineInput { [self] in
                bytes.withUnsafeMutableBufferPointer { GoviText(handle, $0.baseAddress) }
            }
        }
    }

    override func selectAll(_ sender: Any?) {
        guard !engineBusy else { return }
        if GoviOverlayActive(handle) != 0 || GoviExActive(handle) != 0 {
            let n = Int32(GoviRows(handle)), c = Int32(GoviCols(handle))
            selLineGran = false
            setScreenSel((0, 0), (max(0, c - 1), max(0, n - 1)))
        } else {
            var line: Int64 = 0, col: Int32 = 0
            GoviEndPos(handle, &line, &col)
            setBufferAll((1, 0), (line, Int(col)))
        }
        step()
    }

    private func bridgeString(_ c: UnsafeMutablePointer<CChar>?) -> String {
        guard let c = c else { return "" }
        defer { GoviFree(c) }
        return String(cString: c)
    }

    // MARK: - Spell checking

    // Continuous spell checking, the macOS view's model: the visible buffer
    // lines are checked after every compose (with a per-line-text cache) and
    // misspelled words get a red squiggle anchored to buffer positions.
    // UITextChecker stands in for NSSpellChecker; unlike the Mac's, it needs
    // an explicit language, taken from the user's preferred languages.
    private struct Misspelling { let line: Int64; let start: Int; let end: Int }
    private var misspellings: [Misspelling] = []
    private var spellCache: [String: [(start: Int, end: Int)]] = [:]
    private let spellChecker = UITextChecker()
    private lazy var spellLanguage: String = {
        let available = UITextChecker.availableLanguages
        for pref in Locale.preferredLanguages {
            let norm = pref.replacingOccurrences(of: "-", with: "_")
            if available.contains(norm) { return norm }
            if let match = available.first(where: { $0.hasPrefix(String(norm.prefix(2))) }) {
                return match
            }
        }
        return "en_US"
    }()

    private func lineText(_ line: Int64) -> String {
        bridgeString(GoviLineText(handle, line))
    }

    // updateSpelling recomputes the misspelled words on the visible lines.
    private func updateSpelling() {
        misspellings.removeAll()
        // In ex (Q) mode the window shows a transcript, not the buffer, so
        // buffer-anchored squiggles would be misplaced.
        if GoviExActive(handle) != 0 { return }
        let count = GoviLineCount(handle)
        var line = GoviTopLine(handle)
        while line <= count {
            var x: Int32 = 0, y: Int32 = 0, vis: Int32 = 0
            GoviPosToCell(handle, line, 0, &x, &y, &vis)
            if vis == 0 { break } // first off-screen line ends the visible range
            for r in misspelledRanges(lineText(line)) {
                misspellings.append(Misspelling(line: line, start: r.start, end: r.end))
            }
            line += 1
        }
    }

    private func misspelledRanges(_ text: String) -> [(start: Int, end: Int)] {
        if let cached = spellCache[text] { return cached }
        var result: [(start: Int, end: Int)] = []
        let len = (text as NSString).length
        var start = 0
        while start < len {
            let r = spellChecker.rangeOfMisspelledWord(in: text, range: NSRange(location: 0, length: len),
                                                       startingAt: start, wrap: false,
                                                       language: spellLanguage)
            if r.location == NSNotFound || r.length == 0 { break }
            if let rr = runeRange(text, r) { result.append(rr) }
            start = r.location + r.length
        }
        spellCache[text] = result
        if spellCache.count > 4000 { spellCache.removeAll() }
        return result
    }

    // runeRange converts an NSRange (UTF-16) into rune (Unicode scalar)
    // indices, which is what the engine uses for columns.
    private func runeRange(_ s: String, _ ns: NSRange) -> (start: Int, end: Int)? {
        guard let range = Range(ns, in: s) else { return nil }
        let sc = s.unicodeScalars
        return (sc.distance(from: sc.startIndex, to: range.lowerBound),
                sc.distance(from: sc.startIndex, to: range.upperBound))
    }

    // utf16Range is runeRange's inverse, for handing a word back to
    // UITextChecker (guesses).
    private func utf16Range(_ s: String, start: Int, end: Int) -> NSRange? {
        let sc = s.unicodeScalars
        guard start <= end, end <= sc.count else { return nil }
        let a = sc.index(sc.startIndex, offsetBy: start)
        let b = sc.index(sc.startIndex, offsetBy: end)
        return NSRange(a..<b, in: s)
    }

    private func cellOf(_ line: Int64, _ col: Int) -> (x: Int, y: Int, vis: Bool) {
        var x: Int32 = 0, y: Int32 = 0, v: Int32 = 0
        GoviPosToCell(handle, line, Int32(col), &x, &y, &v)
        return (Int(x), Int(y), v != 0)
    }

    private func drawSpelling() {
        UIColor.systemRed.setStroke()
        for m in misspellings where m.end > m.start {
            let a = cellOf(m.line, m.start)
            let b = cellOf(m.line, m.end - 1)
            if a.vis && b.vis && a.y == b.y {
                squiggle(row: a.y, fromCol: a.x, toCol: b.x + 1)
            } else {
                // Wrapped or partially scrolled word: underline per row.
                var byRow: [Int: (Int, Int)] = [:]
                for r in m.start..<m.end {
                    let c = cellOf(m.line, r)
                    if !c.vis { continue }
                    if let e = byRow[c.y] {
                        byRow[c.y] = (min(e.0, c.x), max(e.1, c.x))
                    } else {
                        byRow[c.y] = (c.x, c.x)
                    }
                }
                for (row, span) in byRow {
                    squiggle(row: row, fromCol: span.0, toCol: span.1 + 1)
                }
            }
        }
    }

    private func squiggle(row: Int, fromCol: Int, toCol: Int) {
        let x0 = padding + CGFloat(fromCol) * cellW
        let x1 = padding + CGFloat(toCol) * cellW
        let yB = padding + CGFloat(row) * cellH + cellH - 1.5
        let path = UIBezierPath()
        let amp: CGFloat = 1.5
        let stepX: CGFloat = 2
        var x = x0
        var up = true
        path.move(to: CGPoint(x: x, y: yB))
        while x < x1 {
            x = min(x + stepX, x1)
            path.addLine(to: CGPoint(x: x, y: yB - (up ? amp : 0)))
            up.toggle()
        }
        path.lineWidth = 1
        path.stroke()
    }

    // misspelling(at:) finds the misspelled word covering a buffer caret.
    private func misspelling(at line: Int64, col: Int) -> Misspelling? {
        misspellings.first { $0.line == line && col >= $0.start && col < $0.end }
    }

    // spellingSuggestions builds replace actions for the misspelled word
    // under the edit menu's cell, capped at five guesses.
    private func spellingSuggestions() -> [UIAction] {
        guard !engineBusy, cellMapsToBuffer(editMenuCell) else { return [] }
        let p = cellToPos(editMenuCell)
        guard let m = misspelling(at: p.line, col: p.col) else { return [] }
        let text = lineText(m.line)
        guard let r = utf16Range(text, start: m.start, end: m.end) else { return [] }
        let guesses = spellChecker.guesses(forWordRange: r, in: text, language: spellLanguage) ?? []
        return guesses.prefix(5).map { guess in
            UIAction(title: guess) { [weak self] _ in
                self?.replaceMisspelling(m, with: guess)
            }
        }
    }

    private func replaceMisspelling(_ m: Misspelling, with word: String) {
        guard !engineBusy else { return }
        clearSelection()
        var buf = Array(word.utf8CString)
        buf.withUnsafeMutableBufferPointer {
            GoviReplaceText(handle, m.line, Int32(m.start), m.line, Int32(m.end), $0.baseAddress)
        }
        step()
    }

    // MARK: - Rendering

    override func draw(_ rect: CGRect) {
        guard handle != 0 else { return }
        bgColor.setFill()
        UIRectFill(bounds)

        let n = Int(GoviRows(handle))
        for y in 0..<n {
            drawRow(y)
        }

        if !misspellings.isEmpty {
            drawSpelling()
        }

        if GoviCursorVisible(handle) != 0 {
            drawCursor(col: Int(GoviCursorX(handle)), row: Int(GoviCursorY(handle)))
        }
    }

    // drawRow paints one grid row. Reverse-video cells are the selection
    // highlight while one is active (tinted background, normal glyphs, like
    // the macOS view); otherwise they render inverted.
    private func drawRow(_ y: Int) {
        guard let s = rowText(y) else { return }
        let style = rowStyle(y).map(Array.init) ?? []
        let selBG = tintColor.withAlphaComponent(0.3)
        for (i, ch) in s.enumerated() {
            let reverse = i < style.count && style[i] == "1"
            if reverse {
                // UIRectFill copies (ignoring alpha compositing); the tinted
                // selection wash must blend over the background.
                (selActive ? selBG : fgColor).setFill()
                UIRectFillUsingBlendMode(cellRect(i, y), .normal)
            }
            if ch != " " {
                let fg = (reverse && !selActive) ? bgColor : fgColor
                drawChar(ch, col: i, row: y, color: fg)
            }
        }
    }

    private func drawCursor(col: Int, row: Int) {
        let rect = cellRect(col, row)
        fgColor.set()
        if isFirstResponder {
            UIRectFill(rect)
            if let ch = charAt(col, row), ch != " " {
                drawChar(ch, col: col, row: row, color: bgColor)
            }
        } else {
            let outline = UIBezierPath(rect: rect.insetBy(dx: 0.5, dy: 0.5))
            outline.lineWidth = 1
            outline.stroke()
        }
    }

    private func drawChar(_ ch: Character, col: Int, row: Int, color: UIColor) {
        let attrs: [NSAttributedString.Key: Any] = [.font: font, .foregroundColor: color]
        (String(ch) as NSString).draw(at: cellRect(col, row).origin, withAttributes: attrs)
    }

    private func cellRect(_ col: Int, _ row: Int) -> CGRect {
        CGRect(x: padding + CGFloat(col) * cellW, y: padding + CGFloat(row) * cellH,
               width: cellW, height: cellH)
    }

    private func rowText(_ y: Int) -> String? {
        guard let c = GoviRowText(handle, Int32(y)) else { return nil }
        defer { GoviFree(c) }
        return String(cString: c)
    }

    private func rowStyle(_ y: Int) -> String? {
        guard let c = GoviRowStyle(handle, Int32(y)) else { return nil }
        defer { GoviFree(c) }
        return String(cString: c)
    }

    private func charAt(_ col: Int, _ row: Int) -> Character? {
        guard let s = rowText(row) else { return nil }
        let arr = Array(s)
        return col < arr.count ? arr[col] : " "
    }
}
