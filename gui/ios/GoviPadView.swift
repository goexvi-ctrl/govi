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
    // A flick keeps scrolling after the finger lifts, slowing to a stop (as
    // in iPadSSH); a touch, a key or the pane closing stops it.
    private var momentum: MomentumScroller?

    // onStep is called after every input: the file or its state may be another.
    var onStep: (() -> Void)?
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

    // filePath is the file the active screen edits ("" for a buffer with
    // no name).
    var filePath: String {
        guard handle != 0 else { return "" }
        return bridgeString(GoviFilePath(handle))
    }

    // edits reports whether some screen of this editor, displayed or in the
    // background, is on the file at path. Mid-command the editor cannot be
    // asked: go by the file its active screen was last seen on.
    func edits(_ path: String) -> Bool {
        guard handle != 0 else { return false }
        let r = path.withCString { GoviHasFile(handle, UnsafeMutablePointer(mutating: $0), 0) }
        return r < 0 ? filePath == path : r != 0
    }

    // showFile makes the split screen that is on the file at path the active
    // one, if another is. A file in a background screen stays there.
    func showFile(_ path: String) {
        guard handle != 0, !engineBusy else { return }
        path.withCString { GoviShowFile(handle, UnsafeMutablePointer(mutating: $0)) }
        step()
    }

    // setWorkingDirectory moves the editor to dir, as :cd would.
    func setWorkingDirectory(_ dir: String) {
        guard handle != 0 else { return }
        dir.withCString { GoviSetCwd(handle, UnsafeMutablePointer(mutating: $0)) }
    }

    // startError is why the last init?(path:) failed (an unreadable .exrc, for
    // one), for the message of an alert after the file's name.
    static var startError: String {
        guard let c = GoviStartError() else { return "" }
        defer { GoviFree(c) }
        let why = String(cString: c)
        return why.isEmpty ? "" : "\n" + why
    }

    // MARK: - Lifecycle

    init?(path: String) {
        let cwd = StartFolder.workingDirectory(forDocument: path)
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
        if h == 0 { return nil } // GoviPadView.startError says why
        GoviShareAppBuffers(h) // the app has one window: its tabs share the cut buffers
        handle = h
        super.init(frame: .zero)
        isOpaque = true
        backgroundColor = bgColor
        updateMetrics()

        // The gestures are iPadSSH's (TerminalKitUI's TerminalView): tap,
        // double tap for a word, triple tap for a line, long press and drag,
        // trackpad/mouse button drag; shift extends, Option makes a block.
        //
        // A single tap waits for a double to fail, and a double for a
        // triple: otherwise the second tap of a double also arrives as a
        // single tap, whose caret move clears the word just selected.
        let tap = UITapGestureRecognizer(target: self, action: #selector(tapped(_:)))
        addGestureRecognizer(tap)
        let double = UITapGestureRecognizer(target: self, action: #selector(doubleTapped(_:)))
        double.numberOfTapsRequired = 2
        addGestureRecognizer(double)
        tap.require(toFail: double)
        let triple = UITapGestureRecognizer(target: self, action: #selector(tripleTapped(_:)))
        triple.numberOfTapsRequired = 3
        addGestureRecognizer(triple)
        double.require(toFail: triple)

        let press = UILongPressGestureRecognizer(target: self, action: #selector(longPressed(_:)))
        press.minimumPressDuration = 0.35
        addGestureRecognizer(press)

        // A finger scrolls. A trackpad or mouse button drag selects instead,
        // which is what the same gesture does on a desktop; two-finger
        // trackpad scrolls and the wheel arrive as scroll events, which the
        // scroll pan opts into.
        let pan = UIPanGestureRecognizer(target: self, action: #selector(panned(_:)))
        pan.maximumNumberOfTouches = 2
        pan.allowedScrollTypesMask = .all
        pan.allowedTouchTypes = [NSNumber(value: UITouch.TouchType.direct.rawValue),
                                 NSNumber(value: UITouch.TouchType.pencil.rawValue)]
        addGestureRecognizer(pan)
        let selectPan = UIPanGestureRecognizer(target: self, action: #selector(pointerDragged(_:)))
        selectPan.allowedTouchTypes = [NSNumber(value: UITouch.TouchType.indirectPointer.rawValue)]
        addGestureRecognizer(selectPan)

        addGestureRecognizer(UIPinchGestureRecognizer(target: self, action: #selector(pinched(_:))))
        addInteraction(editMenu)
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    // shutdown releases the engine; the view must not be used afterwards.
    // The tab controller calls it only between commands (whenIdle); called
    // mid-command anyway, the bridge closes the engine when the command ends.
    func shutdown() {
        stopMomentum()
        timer?.invalidate()
        timer = nil
        GoviClose(handle)
        handle = 0
    }

    // unsaved reports whether closing the tab would lose text: unsaved
    // changes in any of its screens, the other split screens and those put
    // away with :bg included. Mid-command (the tab strip refreshed from the
    // interrupt poll's pump) it is what the engine last said.
    var unsaved: Bool {
        if handle != 0 && !engineBusy {
            lastUnsaved = GoviUnsaved(handle) != 0
        }
        return lastUnsaved
    }
    private var lastUnsaved = false

    // activeScreenModified reports unsaved changes in the active screen
    // alone, which is all a close used to look at (the selftest's contrast).
    var activeScreenModified: Bool { handle != 0 && !engineBusy && GoviModified(handle) != 0 }

    // The close check: closing the tab ends every screen in it, so the tab
    // controller asks about each file with unsaved changes in turn.
    // beginCloseCheck starts the walk over them; nextUnsavedFile gives the
    // next one, and saveUnsavedFile writes the one given last. Like save
    // before them they are for use between commands (the controller's
    // whenIdle); mid-command nextUnsavedFile says .busy, which is not a
    // reason to close.
    struct UnsavedFile {
        let name: String     // as the editor has it; "" for a buffer with no name
        let background: Bool // in a screen put away with :bg
    }

    enum CloseCheck {
        case file(UnsavedFile)
        case done
        case busy
    }

    func beginCloseCheck() {
        guard handle != 0, !engineBusy else { return }
        GoviCloseCheckBegin(handle)
    }

    func nextUnsavedFile() -> CloseCheck {
        guard handle != 0, !engineBusy else { return .busy }
        let next = GoviCloseCheckNext(handle)
        if next < 0 { return .busy }
        if next == 0 { return .done }
        step() // a displayed screen asked about is the active one now: show it
        guard handle != 0 else { return .busy }
        return .file(UnsavedFile(name: bridgeString(GoviCloseCheckName(handle)),
                                 background: GoviCloseCheckKind(handle) & 2 != 0))
    }

    // saveUnsavedFile writes the file nextUnsavedFile gave last to its own
    // name, as :w would in its screen. It returns nil, or why it was not
    // written, in the editor's words.
    func saveUnsavedFile() -> String? {
        guard handle != 0, !engineBusy else { return "A command is running" }
        let failed = GoviCloseCheckSave(handle, nil) != 0
        let why = bridgeString(GoviSaveError(handle))
        step()
        return failed ? why : nil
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
        onStep?()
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
        switch GoviTakeBell(handle) {
        case 0: break
        case 2: flash()
        default: UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        }
        if GoviTakeShell(handle) != 0 {
            onShellRequest?()
        }
        onStep?()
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

    // Every key must arrive as typed: vi commands are plain characters, and
    // the text is as often code as prose. With the defaults the system turns
    // "..." into an ellipsis (so u... undid too little), "--" into a dash and
    // straight quotes into curly ones, by sending deletes and new text. GoVi
    // does its own spell checking.
    var autocorrectionType: UITextAutocorrectionType = .no
    var autocapitalizationType: UITextAutocapitalizationType = .none
    var spellCheckingType: UITextSpellCheckingType = .no
    var smartQuotesType: UITextSmartQuotesType = .no
    var smartDashesType: UITextSmartDashesType = .no
    var smartInsertDeleteType: UITextSmartInsertDeleteType = .no

    func insertText(_ text: String) {
        noteHardwareInput { [weak self] in self?.insertText(text) }
        stopMomentum()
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
        noteHardwareInput { [weak self] in self?.deleteBackward() }
        stopMomentum()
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
        stopMomentum()
        clearSelection()
        engineInput { [self] in GoviKeySpecial(handle, key, 0) }
    }

    private func sendRune(_ r: Int32) {
        stopMomentum()
        clearSelection()
        engineInput { [self] in GoviKeyRune(handle, r, 0) }
    }

    // MARK: - Hardware keys and key repeat

    // Hardware key repeat: on iPadOS, pressesBegan fires only once per key
    // down, and UIKeyInput does not repeat letter keys (j/k/h/l, etc.) on a
    // Magic Keyboard. We track the held key and drive a repeat timer when
    // UIKit does not repeat it itself; if UIKit delivers a native repeat
    // (e.g. Backspace or arrows), noteHardwareInput cancels our timer so
    // native repeat takes over without doubling.
    private var keyRepeatTimer: Timer?
    private var activeKeyCode: UIKeyboardHIDUsage?
    private var repeatAction: (() -> Void)?
    private var firingKeyRepeat = false
    private let keyRepeatInitialDelay: TimeInterval = 0.45
    private let keyRepeatInterval: TimeInterval = 0.05

    private static func isModifierKey(_ code: UIKeyboardHIDUsage) -> Bool {
        switch code {
        case .keyboardLeftControl, .keyboardRightControl,
             .keyboardLeftShift, .keyboardRightShift,
             .keyboardLeftAlt, .keyboardRightAlt,
             .keyboardLeftGUI, .keyboardRightGUI,
             .keyboardCapsLock:
            return true
        default:
            return false
        }
    }

    private func startKeyRepeat(keyCode: UIKeyboardHIDUsage, delay: TimeInterval, action: @escaping () -> Void) {
        stopKeyRepeat()
        activeKeyCode = keyCode
        repeatAction = action
        keyRepeatTimer = Timer.scheduledTimer(withTimeInterval: delay, repeats: false) { [weak self] _ in
            guard let self = self else { return }
            self.fireKeyRepeat()
            guard self.activeKeyCode == keyCode else { return }
            self.keyRepeatTimer = Timer.scheduledTimer(withTimeInterval: self.keyRepeatInterval, repeats: true) { [weak self] _ in
                self?.fireKeyRepeat()
            }
        }
    }

    private func fireKeyRepeat() {
        guard handle != 0, window != nil, isFirstResponder, let action = repeatAction else {
            stopKeyRepeat()
            return
        }
        guard !engineBusy else { return }
        firingKeyRepeat = true
        action()
        firingKeyRepeat = false
    }

    private func stopKeyRepeat() {
        keyRepeatTimer?.invalidate()
        keyRepeatTimer = nil
        activeKeyCode = nil
        repeatAction = nil
    }

    private func noteHardwareInput(_ action: @escaping () -> Void) {
        guard !firingKeyRepeat, let code = activeKeyCode else { return }
        if repeatAction != nil {
            stopKeyRepeat()
            return
        }
        startKeyRepeat(keyCode: code, delay: keyRepeatInitialDelay, action: action)
    }

    override func resignFirstResponder() -> Bool {
        stopKeyRepeat()
        return super.resignFirstResponder()
    }

    // Escape and Control chords are handled from the raw press events: on
    // real iPadOS hardware the text-input system consumes them before a
    // UIKeyCommand ever fires (the simulator is more permissive). Consuming
    // the press here (not calling super) keeps the text system out of it.
    override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        stopMomentum() // any key stops a flick
        var handled = false
        for press in presses {
            guard let key = press.key else { continue }
            if Self.isModifierKey(key.keyCode) { continue }
            stopKeyRepeat()
            if handleHardwareKey(key) {
                handled = true
            } else if !key.modifierFlags.contains(.command) {
                activeKeyCode = key.keyCode
            }
        }
        if !handled {
            super.pressesBegan(presses, with: event)
        }
    }

    override func pressesEnded(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        for press in presses {
            guard let code = press.key?.keyCode else { continue }
            if code == activeKeyCode || Self.isModifierKey(code) {
                stopKeyRepeat()
                break
            }
        }
        super.pressesEnded(presses, with: event)
    }

    override func pressesCancelled(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        stopKeyRepeat()
        super.pressesCancelled(presses, with: event)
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
           let scalar = Self.controlScalar(typed: key.characters,
                                           unmodified: key.charactersIgnoringModifiers) {
            sendControl(scalar)
            startKeyRepeat(keyCode: key.keyCode, delay: keyRepeatInitialDelay) { [weak self] in
                self?.sendControl(scalar)
            }
            return true
        }
        return false
    }

    // controlScalar is the character a Control chord stands for, which
    // sendControl turns into a control character. typed is what the key gives
    // with its modifiers and unmodified what it gives without them. The key
    // that has ^ gives ^^ and the key that has _ gives ^_, with or without
    // Shift; on many layouts, the US one among them, those are 6 and -, which
    // unmodified reports even with Shift down.
    static func controlScalar(typed: String, unmodified: String) -> Unicode.Scalar? {
        for s in [typed, unmodified] {
            switch s.unicodeScalars.first {
            case "^", "6", "\u{1e}": return "^"
            case "_", "-", "\u{1f}": return "_"
            default: break
            }
        }
        guard let scalar = unmodified.unicodeScalars.first, scalar.isASCII else { return nil }
        return scalar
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

    private func sendKeyCommand(_ key: Int32) {
        noteHardwareInput { [weak self] in self?.sendSpecial(key) }
        sendSpecial(key)
    }

    @objc private func kcEscape() { sendSpecial(SK.escape) }
    @objc private func kcUp() { sendKeyCommand(SK.up) }
    @objc private func kcDown() { sendKeyCommand(SK.down) }
    @objc private func kcLeft() { sendKeyCommand(SK.left) }
    @objc private func kcRight() { sendKeyCommand(SK.right) }
    @objc private func kcPageUp() { sendKeyCommand(SK.pageUp) }
    @objc private func kcPageDown() { sendKeyCommand(SK.pageDown) }
    @objc private func kcHome() { sendKeyCommand(SK.home) }
    @objc private func kcEnd() { sendKeyCommand(SK.end) }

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
        let point = g.location(in: self)
        // Shift-tap, as a shift-click on a desktop: grow or trim the
        // selection to here, by whatever unit it was made in.
        if g.modifierFlags.contains(.shift) {
            shiftExtend(to: point, granularity: .character)
            return
        }
        let hadSelection = selActive
        clearSelection()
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
            stopMomentum()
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
        case .ended:
            startMomentum(velocityInLines: -g.velocity(in: self).y / cellH)
        default:
            break
        }
    }

    // startMomentum carries a flick on in the pane it scrolled, velocity in
    // lines a second; one slower than a line a second is no flick. It stops
    // at either end of the buffer.
    private func startMomentum(velocityInLines v: CGFloat) {
        stopMomentum()
        guard abs(v) > 1 else { return }
        let pane = panPane
        momentum = MomentumScroller(velocity: v) { [weak self] lines in
            guard let self = self, self.handle != 0, !self.engineBusy else { return false }
            guard let before = self.paneTop(pane) else { return false }
            self.engineInput { [self] in GoviPaneScrollBy(self.handle, pane, Int32(lines)) }
            return self.paneTop(pane) != before
        }
    }

    private func stopMomentum() {
        momentum?.stop()
        momentum = nil
    }

    private func paneTop(_ pane: Int32) -> Int64? {
        var top: Int64 = 0, lines: Int64 = 0, viewRows: Int32 = 0, scrollable: Int32 = 0
        guard GoviPaneScrollInfo(handle, pane, &top, &lines, &viewRows, &scrollable) != 0 else { return nil }
        return top
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window == nil {
            stopMomentum() // tab switched away or closed
            stopKeyRepeat()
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
        case "selext":
            // The iPadSSH selection model, driven below the gestures. Wants
            // a file whose line 1 is "one two three four five", line 2
            // "see https://example.com/a?b=c. now", and lines 3 on
            // "line N", far more than fit on screen.
            func copied(_ label: String) {
                copy(nil)
                let s = (UIPasteboard.general.string ?? "nil")
                    .replacingOccurrences(of: "\n", with: "\\n")
                NSLog("GOVI-SELFTEST-SEL %@: [%@]", label, s)
            }
            func at(_ line: Int64, _ col: Int) -> CGPoint { pointOf(posCell(line, col)) }
            // Shift-tap from the cursor (1:0) with nothing selected.
            shiftExtend(to: at(3, 2), granularity: .character)
            copied("fromcursor")
            // Double tap "three", then shift-tap one, five, two.
            selectWord(at: at(1, 9))
            copied("word")
            shiftExtend(to: at(1, 1), granularity: .character)
            copied("shift-one")
            shiftExtend(to: at(1, 21), granularity: .character)
            copied("shift-five")
            shiftExtend(to: at(1, 5), granularity: .character)
            copied("shift-two")
            shiftExtend(to: at(1, 10), granularity: .character)
            copied("shift-origin")
            // A double tap on a link takes all of it, and offers Open URL.
            selectWord(at: at(2, 12))
            copied("link")
            NSLog("GOVI-SELFTEST-SEL openurl: [%@]", selectedLink()?.absoluteString ?? "nil")
            // A triple tap takes the line and its newline; an edit, the text.
            selectLine(at: at(1, 3))
            copied("line")
            if let r = editRange() {
                NSLog("GOVI-SELFTEST-SEL lineedit: [%lld:%d-%lld:%d]", r.0, r.1, r.2, r.3)
            }
            // A drag, forwards, then back past where it began.
            beginDrag(at: posCell(3, 0), block: false)
            dragPoint = at(4, 3)
            extendDrag()
            copied("drag")
            dragPoint = at(2, 33)
            extendDrag()
            copied("dragback")
            endDrag(at: dragPoint, showMenu: false)
            // A drag held on the pane's last row scrolls, and the selection
            // runs on past the screen.
            beginDrag(at: posCell(5, 0), block: false)
            dragPoint = pointOf((0, Int32(rows - 2)))
            for _ in 0..<40 { autoscrollTick() }
            let top = activePane()?.top ?? 0
            endDrag(at: dragPoint, showMenu: false)
            copy(nil)
            let got = (UIPasteboard.general.string ?? "").components(separatedBy: "\n")
            NSLog("GOVI-SELFTEST-SEL autoscroll: top=%lld lines=%d first=[%@] last=[%@]",
                  top, got.count, got.first ?? "", got.last ?? "")
            // Scrolled back to the start, the selection is still all there.
            engineInput { [self] in GoviPaneScrollBy(handle, 0, -1000) }
            copy(nil)
            NSLog("GOVI-SELFTEST-SEL afterscroll: lines=%d",
                  (UIPasteboard.general.string ?? "").components(separatedBy: "\n").count)
            // Escape, then Select All still copies everything.
            clearSelection()
            selectAll(nil)
            NSLog("GOVI-SELFTEST-SEL all: lines=%d",
                  selectedText().components(separatedBy: "\n").count)
        case "momentum":
            // A 40 lines/s flick down: it should carry the view on and stop
            // by itself; then one back up should stop at line 1.
            panPane = activePane()?.index ?? 0
            let t0 = paneTop(panPane) ?? 0
            startMomentum(velocityInLines: 40)
            DispatchQueue.main.asyncAfter(deadline: .now() + 2) { [self] in
                let t1 = paneTop(panPane) ?? 0
                NSLog("GOVI-SELFTEST-MOMENTUM: down top %lld -> %lld", t0, t1)
                startMomentum(velocityInLines: -400)
                DispatchQueue.main.asyncAfter(deadline: .now() + 2) { [self] in
                    NSLog("GOVI-SELFTEST-MOMENTUM: up top %lld", paneTop(panPane) ?? 0)
                }
            }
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
        case "cwd":
            // Where the editor started, and that a relative :w lands there.
            NSLog("GOVI-SELFTEST-CWD: start=[%@] cwd=[%@]",
                  StartFolder.url?.path ?? "", workingDirectory)
            feedKeys(":w selftest-cwd.txt\r")
            NSLog("GOVI-SELFTEST-CWD: status=[%@]", rowText(rows - 1) ?? "")
        case "shell":
            // Drive an interactive shell session through the same bridge calls
            // the shell view uses, verifying the in-process REPL end to end:
            // output, persisted state (a var set on one line seen on the next),
            // a multi-line construct, ^C for a command that does not end, and
            // the exit builtin.
            let cwd = workingDirectory
            let s = cwd.withCString { GoviShellOpen(UnsafeMutablePointer(mutating: $0), 80, 24) }
            func feed(_ line: String) -> String {
                line.withCString { GoviShellFeed(s, UnsafeMutablePointer(mutating: $0)) }
                return output()
            }
            func output() -> String {
                var text = ""
                let end = CFAbsoluteTimeGetCurrent() + 5
                while CFAbsoluteTimeGetCurrent() < end {
                    let running = GoviShellRunning(s) != 0
                    guard let c = GoviShellOutput(s) else { break }
                    text += String(cString: c)
                    GoviFree(c)
                    if !running { return text }
                    usleep(1000)
                }
                return text + "[still running]"
            }
            let echo = feed("echo hello world").trimmingCharacters(in: .newlines)
            _ = feed("x=42")
            let vari = feed("echo $x").trimmingCharacters(in: .newlines)
            _ = feed("for n in a b c; do")
            let loop = feed("echo \"<$n>\"; done").replacingOccurrences(of: "\n", with: " ")
            "echo on; while :; do :; done; echo off".withCString {
                GoviShellFeed(s, UnsafeMutablePointer(mutating: $0))
            }
            let looping = GoviShellRunning(s) != 0
            GoviShellInterrupt(s)
            let stopped = output().replacingOccurrences(of: "\n", with: " ")
            NSLog("GOVI-SELFTEST-SHELL: looping=%d stopped=[%@] status=[%@]", looping ? 1 : 0,
                  stopped, feed("echo $?").trimmingCharacters(in: .newlines))
            let exited = GoviShellExited(s) != 0
            _ = feed("exit")
            let exitedAfter = GoviShellExited(s) != 0
            NSLog("GOVI-SELFTEST-SHELL: echo=[%@] var=[%@] loop=[%@] exitedBefore=%d exitedAfter=%d",
                  echo, vari, loop, exited ? 1 : 0, exitedAfter ? 1 : 0)
            GoviShellClose(s)
        case "interrupt", "interruptshell":
            // A long :g, or a filter that never ends.
            let keys = what == "interrupt" ? ":g/a/s/a/b/g\r" : ":%!while :; do :; done\r"
            // A timer can only fire if the engine's interrupt poll pumps the
            // run loop mid-command, so this exercises the whole chain short
            // of the physical keypress.
            Timer.scheduledTimer(withTimeInterval: 0.3, repeats: false) { [weak self] _ in
                guard let self = self, self.engineBusy else { return }
                NSLog("GOVI-SELFTEST-INTERRUPT: pump delivered timer, interrupting")
                GoviInterrupt(self.handle)
            }
            let t0 = CFAbsoluteTimeGetCurrent()
            feedKeys(keys)
            let dt = CFAbsoluteTimeGetCurrent() - t0
            NSLog("GOVI-SELFTEST-INTERRUPT: elapsed=%.2fs status=[%@]",
                  dt, rowText(rows - 1) ?? "")
        default:
            break
        }
    }

    // MARK: - Selection

    // Selection works as it does in iPadSSH (TerminalKitUI's TerminalView),
    // over two kinds of selection:
    //
    //  - On buffer text it is a buffer caret range [selA, selB), drawn by the
    //    engine (GoviSetSelection), so it follows the text through scrolling
    //    and wrapping and can run past the edges of the screen: a drag that
    //    reaches the top or bottom of its pane scrolls it. Select All is one.
    //    Edits (cut, paste-over, replace-on-type, delete) apply to it.
    //  - Anywhere else (status line, ~ filler, line-number gutter, overlay,
    //    ex transcript), and for an Option-drag block, it is a screen-cell
    //    selection, copy-only. setScreenSel still buffer-anchors one that
    //    lies wholly on buffer text (reanchorSelection).
    //
    // selGranularity is how it was made -- a drag (character), a double tap
    // (word) or a triple tap (the whole logical line, newline included); a
    // shift-tap extends by that unit, or by a coarser one.
    private typealias ScreenCell = (x: Int32, y: Int32)
    private typealias Caret = (line: Int64, col: Int)
    private typealias Span = (a: Caret, b: Caret) // half-open buffer range

    private enum SelGranularity: Int { case character, word, line }

    private var selActive = false
    private var selGranularity: SelGranularity = .character
    private var selBuffer = false // the selection is the buffer range [selA, selB)
    private var selA: Caret = (1, 0)
    private var selB: Caret = (1, 0)
    // selOrigin is what was selected before the first shift-tap -- the
    // double-tapped word, the dragged range -- which every later shift-tap
    // keeps selected. nil until a shift-tap needs it.
    private var selOrigin: Span?
    private var selBlock = false
    private var selBufBacked = false
    private var selEdit: (a: Caret, b: Caret) = ((0, 0), (0, 0))
    private var selDrawA: Caret = (0, 0)
    private var selDrawB: Caret = (0, 0)
    private var screenSelStart: ScreenCell = (0, 0)
    private var screenSelEnd: ScreenCell = (0, 0)

    // A drag (long press, or a trackpad or mouse button drag) keeps the cell
    // it began on selected whichever way it goes: dragSpan is that cell's
    // buffer range, nil when it began off buffer text (or makes a block),
    // when the drag is a screen selection from dragAnchor.
    private var dragging = false
    private var dragAnchor: ScreenCell = (0, 0)
    private var dragSpan: Span?
    private var dragBlock = false
    private var dragPoint: CGPoint = .zero
    private var autoscrollTimer: Timer?
    // A long press that began on a link selected all of it; moving off the
    // link turns the press into an ordinary drag from where it began.
    private var pressLink: Span?
    private var pressOrigin: CGPoint = .zero
    // Where a trackpad or mouse button last went down. A pan is recognised
    // only once the pointer has moved some way, too late to tell.
    private var pointerDownLocation: CGPoint?

    private lazy var editMenu = UIEditMenuInteraction(delegate: self)
    private var editMenuCell: ScreenCell = (0, 0)

    private func showEditMenu(at point: CGPoint) {
        editMenuCell = cellAt(point)
        editMenu.presentEditMenu(with: UIEditMenuConfiguration(identifier: nil, sourcePoint: point))
    }

    // The edit menu delegate puts Open URL first whenever what is selected is
    // a link, however it came to be selected (as iPadSSH does), then any
    // spelling suggestions for a misspelled word the menu was opened on (tap
    // at the cursor, or a selection ending there), then the standard
    // Copy/Cut/Paste/Select All items.
    func editMenuInteraction(_ interaction: UIEditMenuInteraction,
                             menuFor configuration: UIEditMenuConfiguration,
                             suggestedActions: [UIMenuElement]) -> UIMenu? {
        var items: [UIMenuElement] = []
        if let url = selectedLink() {
            items.append(UIAction(title: "Open URL", image: UIImage(systemName: "safari")) { _ in
                UIApplication.shared.open(url)
            })
        }
        items += spellingSuggestions()
        if items.isEmpty {
            return UIMenu(children: suggestedActions)
        }
        return UIMenu(children: items + [UIMenu(options: .displayInline, children: suggestedActions)])
    }

    private func editBeep() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
    }

    // clearSelection drops the selection and everything remembered about it
    // (its unit, the shift-tap origin).
    private func clearSelection() {
        let was = selActive
        selActive = false
        selGranularity = .character
        selBuffer = false
        selBlock = false
        selBufBacked = false
        selOrigin = nil
        if was {
            GoviSetSelection(handle, 0, 0, 0, 0, 0)
            GoviSetScreenSelection(handle, 0, 0, 0, 0, 0, 0)
        }
    }

    // setScreenSel stores and highlights a screen selection from a to b
    // (block: the rectangle they span; otherwise reading order); a == b is a
    // valid one-cell selection.
    private func setScreenSel(_ a: ScreenCell, _ b: ScreenCell, block: Bool = false,
                              granularity: SelGranularity = .character) {
        selActive = true
        selGranularity = granularity
        selBuffer = false
        selBlock = block
        selBufBacked = false // recomputed below; keep editRange on the engine path
        screenSelStart = a
        screenSelEnd = b
        GoviSetScreenSelection(handle, 1, block ? 0 : 1, a.x, a.y, b.x, b.y)
        // Anchor in buffer coordinates so the highlight tracks the text on
        // scroll; editRange is non-nil exactly when the selection lies
        // entirely on buffer rows.
        if !block, let r = editRange() {
            selBufBacked = true
            selEdit = ((r.0, r.1), (r.2, r.3))
            selDrawA = cellToPos(a)
            selDrawB = cellToPos(b)
        }
    }

    // setBufferSel stores and highlights the buffer range between a and b
    // (either order). An empty range clears the selection. The shift-tap
    // origin is kept: a new selection clears the old one first.
    private func setBufferSel(_ a: Caret, _ b: Caret, granularity: SelGranularity = .character) {
        var a = a, b = b
        if caretBefore(b, a) { swap(&a, &b) }
        if a.line == b.line && a.col == b.col {
            clearSelection()
            return
        }
        selActive = true
        selGranularity = granularity
        selBuffer = true
        selBlock = false
        selBufBacked = false
        selA = a
        selB = b
        GoviSetSelection(handle, 1, a.line, Int32(a.col), b.line, Int32(b.col))
    }

    private func caretBefore(_ a: Caret, _ b: Caret) -> Bool {
        a.line < b.line || (a.line == b.line && a.col < b.col)
    }

    private func cellBefore(_ a: ScreenCell, _ b: ScreenCell) -> Bool {
        a.y < b.y || (a.y == b.y && a.x < b.x)
    }

    private func runeCount(_ line: Int64) -> Int {
        lineText(line).unicodeScalars.count
    }

    // advance returns the caret one rune after p: the next column, or the
    // start of the next line at the end of one, clamped at the end of the
    // buffer (frontend/grid's advanceRune, which ends a screen selection's
    // edit range the same way).
    private func advance(_ p: Caret) -> Caret {
        if p.col < runeCount(p.line) { return (p.line, p.col + 1) }
        if p.line < GoviLineCount(handle) { return (p.line + 1, 0) }
        return p
    }

    // editRange returns the buffer caret range [a, b) for the current
    // selection when it is editable: a buffer selection, or a screen
    // selection lying entirely on buffer text. nil when it touches a
    // non-buffer cell (status, ~, gutter, overlay, ex transcript) or is a
    // block.
    private func editRange() -> (Int64, Int, Int64, Int)? {
        guard selActive else { return nil }
        if selBuffer {
            // A triple-tapped line edits as its text: typing or pasting over
            // it replaces what is on the line and keeps the line; only copy
            // and cut take the newline too (bufferCopyRange).
            if selGranularity == .line && selB.col == 0 && selB.line > selA.line {
                let last = selB.line - 1
                return (selA.line, selA.col, last, runeCount(last))
            }
            return (selA.line, selA.col, selB.line, selB.col)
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

    // bufferCopyRange is the buffer text copy and cut take: a buffer
    // selection whole (a line selection with its newline), otherwise
    // editRange, extended through the newline for a line selection.
    private func bufferCopyRange() -> (Int64, Int, Int64, Int)? {
        guard let r = editRange() else { return nil }
        if selBuffer {
            return (selA.line, selA.col, selB.line, selB.col)
        }
        if selGranularity == .line && r.2 < GoviLineCount(handle) {
            return (r.0, r.1, r.2 + 1, 0)
        }
        return r
    }

    // selectedText is what Copy puts on the pasteboard: buffer text when the
    // selection is editable (no line-number gutter), otherwise exactly what
    // is on screen.
    private func selectedText() -> String {
        if let r = bufferCopyRange() {
            return bridgeString(GoviRangeText(handle, r.0, Int32(r.1), r.2, Int32(r.3)))
        }
        if selBlock {
            return bridgeString(GoviScreenRangeText(handle, screenSelStart.x, screenSelStart.y,
                                                    screenSelEnd.x, screenSelEnd.y))
        }
        return bridgeString(GoviScreenLinearRangeText(handle, screenSelStart.x, screenSelStart.y,
                                                      screenSelEnd.x, screenSelEnd.y))
    }

    // selectedLink is the URL the selection is, if it is a link and nothing
    // else (LinkDetector.link). A buffer link sits on one line, so a buffer
    // selection over more than that (a Select All) is not looked at.
    private func selectedLink() -> URL? {
        guard selActive, !engineBusy else { return nil }
        if selBuffer && selB.line > selA.line + 1 { return nil }
        return LinkDetector.link(in: selectedText())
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

    // pointOf is the middle of a cell, in view coordinates.
    private func pointOf(_ c: ScreenCell) -> CGPoint {
        CGPoint(x: padding + (CGFloat(c.x) + 0.5) * cellW, y: padding + (CGFloat(c.y) + 0.5) * cellH)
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

    private struct PaneGeom {
        var index: Int32
        var roff: Int32, coff: Int32, rows: Int32, cols: Int32
        var top: Int64
    }

    private func activePane() -> PaneGeom? {
        let n = GoviPaneCount(handle)
        for i in 0..<n {
            var roff: Int32 = 0, coff: Int32 = 0, prows: Int32 = 0, pcols: Int32 = 0, active: Int32 = 0
            guard GoviPaneGeom(handle, i, &roff, &coff, &prows, &pcols, &active) != 0, active != 0 else {
                continue
            }
            var top: Int64 = 0, lines: Int64 = 0, viewRows: Int32 = 0, scrollable: Int32 = 0
            GoviPaneScrollInfo(handle, i, &top, &lines, &viewRows, &scrollable)
            return PaneGeom(index: i, roff: roff, coff: coff, rows: prows, cols: pcols, top: top)
        }
        return nil
    }

    // reanchorSelection recomputes a buffer-anchored screen selection's cells
    // from its buffer endpoints, so the highlight follows the text when the
    // view scrolls (endpoints past an edge are clamped; a selection scrolled
    // entirely off-screen keeps its anchors but shows no highlight). Called
    // before every compose; a no-op when nothing has moved. A buffer
    // selection needs none of this: the engine draws it where its text is.
    private func reanchorSelection() {
        guard selActive, selBufBacked, !selBuffer, !dragging,
              GoviExActive(handle) == 0, let pane = activePane() else { return }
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

    // MARK: - Word / line / link spans

    // bufferSpan is the buffer range a selection made at cell c by unit g
    // covers: the character (on an empty line or past a line's end, its
    // newline), the vi word (GoviWordRange; nil where there is none), or the
    // whole logical line with its newline (GoviLineRange), however many rows
    // it wraps onto. nil off buffer text.
    private func bufferSpan(at c: ScreenCell, _ g: SelGranularity) -> Span? {
        guard cellMapsToBuffer(c) else { return nil }
        var l1: Int64 = 0, c1: Int32 = 0, l2: Int64 = 0, c2: Int32 = 0
        switch g {
        case .character:
            let p = cellToPos(c)
            return (p, advance(p))
        case .word:
            GoviWordRange(handle, c.x, c.y, &l1, &c1, &l2, &c2)
            if l1 == l2 && c2 <= c1 { return nil }
        case .line:
            GoviLineRange(handle, c.x, c.y, &l1, &c1, &l2, &c2)
        }
        return ((l1, Int(c1)), (l2, Int(c2)))
    }

    // bufferTarget is where a buffer drag or shift-tap at cell c reaches by
    // unit g: the caret tapped and the span to take in. The cell is first
    // pulled into the active pane's text, so a drag past the pane's edge,
    // onto its status line or into the line-number gutter keeps extending
    // from the nearest text; a spot with no text of its own (the ~ rows
    // past the end of the buffer) is an empty span at the nearest caret.
    private func bufferTarget(_ c: ScreenCell, _ g: SelGranularity) -> (at: Caret, span: Span) {
        var c = c
        if let pane = activePane(), pane.rows > 0, pane.cols > 0 {
            c.y = min(max(c.y, pane.roff), pane.roff + pane.rows - 1)
            c.x = min(max(c.x, pane.coff), pane.coff + pane.cols - 1)
        }
        if !cellMapsToBuffer(c), let fx = firstBufferX(onRow: c.y), c.x < fx {
            c.x = fx
        }
        let p = cellToPos(c)
        if let s = bufferSpan(at: c, g) ?? bufferSpan(at: c, .character) {
            return (p, s)
        }
        return (p, (p, p))
    }

    // linkSpan is the URL covering buffer cell c, if one does, as the range
    // of its line it occupies. LinkDetector's rules are iPadSSH's: a scheme
    // and ://, a mailto: address, or a www. host, without the punctuation
    // that ends a sentence or a bracket that closes around the link.
    private func linkSpan(at c: ScreenCell) -> Span? {
        guard cellMapsToBuffer(c) else { return nil }
        let p = cellToPos(c)
        // One Character per rune, so indices are engine columns.
        let chars = lineText(p.line).unicodeScalars.map(Character.init)
        for m in LinkDetector.matches(in: chars) where m.range.contains(p.col) {
            return ((p.line, m.range.lowerBound), (p.line, m.range.upperBound))
        }
        return nil
    }

    private func spanContains(_ s: Span, _ c: ScreenCell) -> Bool {
        guard cellMapsToBuffer(c) else { return false }
        let p = cellToPos(c)
        return !caretBefore(p, s.a) && caretBefore(p, s.b)
    }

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

    // MARK: - Making and extending selections

    // focusPane makes the pane under point the active one, as a tap does, so
    // a selection begun in another pane lands there (the bridge maps cells
    // to buffer text in the active pane).
    private func focusPane(at point: CGPoint) {
        let (x, y) = cellAt(point)
        var region: Int32 = 0
        let pane = GoviPaneAt(handle, x, y, &region)
        guard region == 1, pane >= 0, pane != activePane()?.index else { return }
        engineInput { [self] in GoviPaneFocus(handle, pane) }
    }

    // selectWord is a double tap: the link under point, whole (a word would
    // stop at its first "?" or "="), or else the word.
    private func selectWord(at point: CGPoint) {
        let c = cellAt(point)
        clearSelection()
        if let link = linkSpan(at: c) {
            setBufferSel(link.a, link.b)
        } else if let s = bufferSpan(at: c, .word) {
            setBufferSel(s.a, s.b, granularity: .word)
        } else if !cellMapsToBuffer(c), let (a, b) = wordCells(at: c) {
            setScreenSel(a, b, granularity: .word)
        }
        step()
    }

    // selectLine is a triple tap: the whole logical line under point,
    // following a wrapped line, or off buffer text the screen row.
    private func selectLine(at point: CGPoint) {
        let c = cellAt(point)
        clearSelection()
        if let s = bufferSpan(at: c, .line) {
            setBufferSel(s.a, s.b, granularity: .line)
        } else {
            let (a, b) = lineCells(at: c)
            setScreenSel(a, b, granularity: .line)
        }
        step()
    }

    // shiftExtend is a shift-tap (shift-double for words, shift-triple for
    // lines), the way iPadSSH does it: the selection as it stood before the
    // first shift-tap always stays selected; a tap before it moves the start
    // there, a tap after it moves the end, and the other end stays where
    // earlier taps left it; a tap on it goes back to just that. So with
    // "three" double-tapped in "one two three four five", shift-taps on
    // one, five and then two give "one two three", the whole line, and "two
    // three four five". The unit is the one the selection was made with, or
    // the tap's if coarser. With nothing selected, the selection starts from
    // the cursor, as a shift-click does in the Mac app.
    private func shiftExtend(to point: CGPoint, granularity g: SelGranularity) {
        let c = cellAt(point)
        if selActive && !selBuffer {
            // A screen selection: from its far end to here.
            if selBlock || !cellBefore(c, screenSelStart) {
                setScreenSel(screenSelStart, c, block: selBlock, granularity: selGranularity)
            } else {
                setScreenSel(c, screenSelEnd, granularity: selGranularity)
            }
            step()
            showEditMenu(at: point)
            return
        }
        if !selActive {
            let cur: ScreenCell = (GoviCursorX(handle), GoviCursorY(handle))
            guard let s = bufferSpan(at: cur, g) ?? bufferSpan(at: cur, .character) else { return }
            setBufferSel(s.a, s.b, granularity: g)
            guard selActive else { return }
        }
        let unit = SelGranularity(rawValue: max(selGranularity.rawValue, g.rawValue)) ?? g
        let origin = selOrigin ?? (selA, selB)
        let t = bufferTarget(c, unit)
        let a: Caret, b: Caret
        if caretBefore(t.at, origin.a) {
            (a, b) = (t.span.a, selB)
        } else if !caretBefore(t.at, origin.b) {
            (a, b) = (selA, t.span.b)
        } else {
            (a, b) = origin
        }
        setBufferSel(a, b, granularity: unit)
        selOrigin = selActive ? origin : nil
        step()
        if selActive { showEditMenu(at: point) }
    }

    // beginDrag starts a drag selection on cell c, selecting that one cell.
    private func beginDrag(at c: ScreenCell, block: Bool) {
        clearSelection()
        dragging = true
        dragAnchor = c
        dragBlock = block
        dragSpan = block ? nil : bufferSpan(at: c, .character)
        if let s = dragSpan {
            setBufferSel(s.a, s.b)
        } else {
            setScreenSel(c, c, block: block)
        }
        step()
    }

    // dragTo moves the free end of the drag to the cell under point, then
    // scrolls if that is the edge of the pane.
    private func dragTo(_ point: CGPoint) {
        guard dragging else { return }
        dragPoint = point
        extendDrag()
        updateAutoscroll()
    }

    private func extendDrag() {
        let c = cellAt(dragPoint)
        if let s = dragSpan {
            let t = bufferTarget(c, .character).span
            if caretBefore(t.a, s.a) {
                setBufferSel(t.a, s.b)
            } else {
                setBufferSel(s.a, caretBefore(t.b, s.b) ? s.b : t.b)
            }
        } else {
            setScreenSel(dragAnchor, c, block: dragBlock)
        }
        step()
    }

    // endDrag finishes a drag and, if anything is selected, offers Copy.
    private func endDrag(at point: CGPoint, showMenu: Bool = true) {
        guard dragging else { return }
        dragging = false
        stopAutoscroll()
        if showMenu && selActive {
            showEditMenu(at: point)
        }
    }

    // A buffer drag that reaches its pane's first or last text row (or goes
    // past it) scrolls the pane a line every 50ms while it stays there, and
    // the selection follows, so it can run on beyond what is on screen.
    private func autoscrollDirection() -> Int32? {
        guard dragging, dragSpan != nil, GoviExActive(handle) == 0,
              let pane = activePane() else { return nil }
        let top = padding + CGFloat(pane.roff) * cellH
        let bottom = padding + CGFloat(pane.roff + pane.rows) * cellH
        if dragPoint.y < top + cellH { return -1 }
        if dragPoint.y >= bottom - cellH { return 1 }
        return nil
    }

    private func updateAutoscroll() {
        guard autoscrollDirection() != nil else {
            stopAutoscroll()
            return
        }
        guard autoscrollTimer == nil else { return }
        autoscrollTimer = Timer.scheduledTimer(withTimeInterval: 0.05, repeats: true) { [weak self] _ in
            self?.autoscrollTick()
        }
    }

    private func autoscrollTick() {
        guard !engineBusy, handle != 0, let dir = autoscrollDirection(),
              let pane = activePane() else {
            stopAutoscroll()
            return
        }
        engineInput { [self] in GoviPaneScrollBy(handle, pane.index, dir) }
        extendDrag()
    }

    private func stopAutoscroll() {
        autoscrollTimer?.invalidate()
        autoscrollTimer = nil
    }

    // MARK: - Selection gestures

    @objc private func longPressed(_ g: UILongPressGestureRecognizer) {
        // The end of a drag is taken even mid-command, or it would stay on.
        guard !engineBusy || [.ended, .cancelled, .failed].contains(g.state) else { return }
        let point = g.location(in: self)
        switch g.state {
        case .began:
            if !isFirstResponder { becomeFirstResponder() }
            focusPane(at: point)
            pressOrigin = point
            // Holding on a link selects all of it and offers to open it at
            // once, as holding on a link does everywhere else; moving off it
            // turns into the usual drag.
            if let link = linkSpan(at: cellAt(point)) {
                clearSelection()
                setBufferSel(link.a, link.b)
                pressLink = link
                step()
                showEditMenu(at: point)
            } else {
                pressLink = nil
                beginDrag(at: cellAt(point), block: false)
            }
        case .changed:
            if let link = pressLink {
                guard !spanContains(link, cellAt(point)) else { return }
                pressLink = nil
                editMenu.dismissMenu()
                beginDrag(at: cellAt(pressOrigin), block: false)
            }
            dragTo(point)
        case .ended:
            // A link's menu is already up; presenting it again would move it
            // to where the finger lifted.
            endDrag(at: point)
            pressLink = nil
        case .cancelled, .failed:
            endDrag(at: point, showMenu: false)
            pressLink = nil
        default:
            break
        }
    }

    // touchesBegan notes where a trackpad or mouse button goes down: touches
    // reach the view before any recognizer has decided anything, so this is
    // the true press point, which the select pan cannot report for itself.
    // Any touch also stops a flick, as it does in a scroll view.
    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        stopMomentum()
        if let touch = touches.first(where: { $0.type == .indirectPointer }) {
            pointerDownLocation = touch.location(in: self)
        }
        super.touchesBegan(touches, with: event)
    }

    // pointerDragged is a trackpad or mouse button drag, which selects
    // (Option-drag a block, as in Terminal.app); a finger drag scrolls.
    @objc private func pointerDragged(_ g: UIPanGestureRecognizer) {
        // The end of a drag is taken even mid-command, or it would stay on.
        guard !engineBusy || [.ended, .cancelled, .failed].contains(g.state) else { return }
        let point = g.location(in: self)
        switch g.state {
        case .began:
            // At .began the pointer is already some way along the drag;
            // starting there would put the anchor a cell or a row past the
            // one the button went down on.
            let t = g.translation(in: self)
            let origin = pointerDownLocation ?? CGPoint(x: point.x - t.x, y: point.y - t.y)
            if !isFirstResponder { becomeFirstResponder() }
            focusPane(at: origin)
            beginDrag(at: cellAt(origin), block: g.modifierFlags.contains(.alternate))
            dragTo(point)
        case .changed:
            dragTo(point)
        case .ended:
            endDrag(at: point)
        case .cancelled, .failed:
            endDrag(at: point, showMenu: false)
        default:
            break
        }
    }

    @objc private func doubleTapped(_ g: UITapGestureRecognizer) {
        guard !engineBusy else { return }
        if !isFirstResponder { becomeFirstResponder() }
        let point = g.location(in: self)
        if g.modifierFlags.contains(.shift) {
            shiftExtend(to: point, granularity: .word)
            return
        }
        focusPane(at: point)
        selectWord(at: point)
        if selActive { showEditMenu(at: point) }
    }

    @objc private func tripleTapped(_ g: UITapGestureRecognizer) {
        guard !engineBusy else { return }
        if !isFirstResponder { becomeFirstResponder() }
        let point = g.location(in: self)
        if g.modifierFlags.contains(.shift) {
            shiftExtend(to: point, granularity: .line)
            return
        }
        focusPane(at: point)
        selectLine(at: point)
        if selActive { showEditMenu(at: point) }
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

    // Cmd-C, Cmd-X and Cmd-V arrive here as well as the menu's own buttons,
    // and nothing else takes the menu down for them: it would stay up over
    // the text it offered to copy, or over what the paste put there.
    override func copy(_ sender: Any?) {
        editMenu.dismissMenu()
        guard selActive, !engineBusy else { return }
        UIPasteboard.general.string = selectedText()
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
        editMenu.dismissMenu()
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
            clearSelection()
            setScreenSel((0, 0), (max(0, c - 1), max(0, n - 1)))
        } else {
            var line: Int64 = 0, col: Int32 = 0
            GoviEndPos(handle, &line, &col)
            clearSelection()
            setBufferSel((1, 0), (line, Int(col)))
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

    private var flashing = false
    private var lastFlash: TimeInterval = 0

    // flash shows a bell while the flash option is on, as the macOS view does.
    private func flash() {
        let now = ProcessInfo.processInfo.systemUptime
        guard now - lastFlash >= 0.35 else { return }
        lastFlash = now
        flashing = true
        setNeedsDisplay()
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
            self?.flashing = false
            self?.setNeedsDisplay()
        }
    }

    override func draw(_ rect: CGRect) {
        guard handle != 0 else { return }
        defer {
            if flashing, let ctx = UIGraphicsGetCurrentContext() {
                ctx.setBlendMode(.difference)
                ctx.setFillColor(gray: 1, alpha: 1)
                ctx.fill(bounds)
            }
        }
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

    // drawRow paints one grid row. Selected cells have a tinted background and
    // normal glyphs, like the macOS view; the other reverse-video cells (error
    // messages, a split screen's status lines) render inverted.
    private func drawRow(_ y: Int) {
        guard let s = rowText(y) else { return }
        let style = rowStyle(y).map(Array.init) ?? []
        let selBG = tintColor.withAlphaComponent(0.3)
        for (i, ch) in s.enumerated() {
            let selected = i < style.count && style[i] == "2"
            let reverse = i < style.count && (style[i] == "1" || style[i] == "3")
            if selected || reverse {
                // UIRectFill copies (ignoring alpha compositing); the tinted
                // selection wash must blend over the background.
                (selected ? selBG : fgColor).setFill()
                UIRectFillUsingBlendMode(cellRect(i, y), .normal)
            }
            if ch != " " {
                let fg = reverse ? bgColor : fgColor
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

// DisplayLinkProxy is a display link's target. A CADisplayLink retains its
// target, so the target must not be the view: a link that outlived its tab
// would keep the view and its engine alive. (TerminalKitUI's, as is
// MomentumScroller.)
private final class DisplayLinkProxy: NSObject {
    private let action: () -> Void
    init(action: @escaping () -> Void) { self.action = action }
    @objc func fire() { action() }
}

// MomentumScroller is flick-to-scroll, decaying to a stop: each frame the
// velocity (lines a second) loses 6% and the whole lines it has built up are
// handed to step, which returns false when the view could not move (an end
// of the buffer) to stop early.
private final class MomentumScroller {
    private var link: CADisplayLink?
    private var proxy: DisplayLinkProxy?
    private var velocity: CGFloat
    private var carry: CGFloat = 0
    private let step: (Int) -> Bool

    init(velocity: CGFloat, step: @escaping (Int) -> Bool) {
        self.velocity = velocity
        self.step = step
        let proxy = DisplayLinkProxy { [weak self] in self?.tick() }
        self.proxy = proxy
        let link = CADisplayLink(target: proxy, selector: #selector(DisplayLinkProxy.fire))
        link.add(to: .main, forMode: .common)
        self.link = link
    }

    private func tick() {
        velocity *= 0.94
        carry += velocity / 60
        let lines = Int(carry)
        carry -= CGFloat(lines)
        if lines != 0, !step(lines) {
            stop()
            return
        }
        if abs(velocity) < 0.5 {
            stop()
        }
    }

    func stop() {
        link?.invalidate()
        link = nil
        proxy = nil
    }
}
