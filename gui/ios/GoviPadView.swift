import UIKit

// GoviPadView is one embedded govi editor rendered as a character grid, the
// iPadOS counterpart of the macOS GoviView. It owns the engine handle, paints
// the composed grid in a monospaced font, and feeds input from both the
// on-screen keyboard (UIKeyInput, plus an Esc/Ctrl/Tab/arrows shortcut-bar row)
// and a hardware keyboard (UIKeyCommand for the keys the text-input system
// doesn't deliver: Escape, arrows, paging, and Control chords).
class GoviPadView: UIView, UIKeyInput {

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
        addGestureRecognizer(pan)
        addGestureRecognizer(UIPinchGestureRecognizer(target: self, action: #selector(pinched(_:))))
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    // shutdown releases the engine; the view must not be used afterwards.
    func shutdown() {
        timer?.invalidate()
        timer = nil
        GoviClose(handle)
        handle = 0
    }

    var modified: Bool { GoviModified(handle) != 0 }

    // save writes the buffer to its file (":w"); returns success.
    func save() -> Bool {
        let ok = GoviSave(handle, nil) == 0
        step()
        return ok
    }

    func syncRecovery() {
        GoviSyncRecovery(handle)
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
        guard handle != 0 else { return }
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

    // engineInput runs one unit of engine input, then refreshes everything.
    // Unlike the macOS app there is no separate engine queue: input runs on
    // the main thread, so a long-running command blocks the UI until done.
    private func engineInput(_ body: () -> Void) {
        guard handle != 0 else { return }
        timer?.invalidate()
        timer = nil
        body()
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
        notifyTitle()
        recompose()
        setNeedsDisplay()
        armTimer()
    }

    private func recompose() {
        GoviCompose(handle, Int32(rows), Int32(cols))
        syncColorsFromEngine()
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
            interval = Double(GoviMatchTimeMS(h)) / 1000.0
            fire = { GoviFireTimeout(h) }
        } else if GoviMapPending(h) != 0 {
            interval = 0.5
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
        if text == "\n" {
            engineInput { GoviKeySpecial(handle, SK.enter, 0) }
            return
        }
        let scalars = Array(text.unicodeScalars)
        engineInput {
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
    // reports "^? isn't a vi command" in command mode, matching nvi.
    func deleteBackward() {
        engineInput { GoviKeyRune(handle, 0x7f, 0) }
    }

    // sendControl delivers a character as its C0 control code (^A -> SOH).
    private func sendControl(_ scalar: Unicode.Scalar) {
        let v = scalar.value
        let code: Int32
        if v <= 31 {
            code = Int32(v)
        } else {
            code = Int32(v & 0x1f)
        }
        engineInput { GoviKeyRune(handle, code, 0) }
    }

    // MARK: - Hardware keys the text-input system does not deliver

    override var keyCommands: [UIKeyCommand]? {
        var cmds: [UIKeyCommand] = []
        let specials: [(String, Selector)] = [
            (UIKeyCommand.inputEscape, #selector(kcEscape)),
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
        // Control chords: ^A..^Z plus the C0 punctuation vi uses (^], ^^, ^_,
        // ^@, ^[, ^\). Each arrives via kcControl with its base character.
        for ch in "abcdefghijklmnopqrstuvwxyz@[]\\^_" {
            let c = UIKeyCommand(input: String(ch), modifierFlags: .control,
                                 action: #selector(kcControl(_:)))
            c.wantsPriorityOverSystemBehavior = true
            cmds.append(c)
        }
        return cmds
    }

    @objc private func kcEscape() { engineInput { GoviKeySpecial(handle, SK.escape, 0) } }
    @objc private func kcUp() { engineInput { GoviKeySpecial(handle, SK.up, 0) } }
    @objc private func kcDown() { engineInput { GoviKeySpecial(handle, SK.down, 0) } }
    @objc private func kcLeft() { engineInput { GoviKeySpecial(handle, SK.left, 0) } }
    @objc private func kcRight() { engineInput { GoviKeySpecial(handle, SK.right, 0) } }
    @objc private func kcPageUp() { engineInput { GoviKeySpecial(handle, SK.pageUp, 0) } }
    @objc private func kcPageDown() { engineInput { GoviKeySpecial(handle, SK.pageDown, 0) } }
    @objc private func kcHome() { engineInput { GoviKeySpecial(handle, SK.home, 0) } }
    @objc private func kcEnd() { engineInput { GoviKeySpecial(handle, SK.end, 0) } }

    @objc private func kcControl(_ sender: UIKeyCommand) {
        guard let scalar = sender.input?.unicodeScalars.first else { return }
        sendControl(scalar)
    }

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
    @objc private func tabTapped() { engineInput { GoviKeyRune(handle, 9, 0) } }
    @objc private func ctrlTapped() { ctrlArmed.toggle() }
    @objc private func colonTapped() { engineInput { GoviKeyRune(handle, Int32(UnicodeScalar(":").value), 0) } }
    @objc private func slashTapped() { engineInput { GoviKeyRune(handle, Int32(UnicodeScalar("/").value), 0) } }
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
                engineInput { GoviKeySpecial(handle, SK.escape, 0) }
            case "\n", "\r":
                engineInput { GoviKeySpecial(handle, SK.enter, 0) }
            default:
                engineInput { GoviKeyRune(handle, Int32(bitPattern: UInt32(scalar.value)), 0) }
            }
            if handle == 0 { return } // quit mid-sequence
        }
    }

    // MARK: - Touch

    private func cellAt(_ p: CGPoint) -> (x: Int32, y: Int32) {
        let x = max(0, Int((p.x - padding) / cellW))
        let y = max(0, Int((p.y - padding) / cellH))
        return (Int32(x), Int32(y))
    }

    // tapped focuses the pane under the finger and moves the caret there when
    // the tap lands on buffer text (click-to-position).
    @objc private func tapped(_ g: UITapGestureRecognizer) {
        if !isFirstResponder {
            becomeFirstResponder()
        }
        let (x, y) = cellAt(g.location(in: self))
        engineInput {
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
    }

    // panned scrolls the pane under the initial touch, terminal-style: the
    // content follows the finger, one whole cell row at a time; the cursor
    // stays put until the next edit or motion.
    @objc private func panned(_ g: UIPanGestureRecognizer) {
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
                engineInput { GoviPaneScrollBy(handle, pane, -lines) }
            }
        default:
            break
        }
    }

    // pinched adjusts the font size (there is no Settings window on iPad yet).
    @objc private func pinched(_ g: UIPinchGestureRecognizer) {
        guard g.state == .changed || g.state == .ended else { return }
        let size = min(28, max(9, font.pointSize * g.scale))
        g.scale = 1
        if abs(size - font.pointSize) < 0.5 { return }
        font = UIFont.monospacedSystemFont(ofSize: size, weight: .regular)
        updateMetrics()
        cols = 0 // force updateGeometry to resend even if rows/cols round the same
        updateGeometry()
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

        if GoviCursorVisible(handle) != 0 {
            drawCursor(col: Int(GoviCursorX(handle)), row: Int(GoviCursorY(handle)))
        }
    }

    // drawRow paints one grid row: reverse-video cells get an inverted
    // background first, then every non-blank glyph is drawn at its cell.
    private func drawRow(_ y: Int) {
        guard let s = rowText(y) else { return }
        let style = rowStyle(y).map(Array.init) ?? []
        for (i, ch) in s.enumerated() {
            let reverse = i < style.count && style[i] == "1"
            if reverse {
                fgColor.setFill()
                UIRectFill(cellRect(i, y))
            }
            if ch != " " {
                drawChar(ch, col: i, row: y, color: reverse ? bgColor : fgColor)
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
