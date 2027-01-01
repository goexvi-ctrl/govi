import UIKit

// ShellViewController is the iPad's interactive :shell -- a small terminal-like
// pane over the editor, backed by an in-process smsh session (there is no
// external terminal or spawnable process on iOS). A read-only transcript shows
// what has been typed and printed; a single input line at the bottom, prefixed
// with the shell prompt, feeds one command at a time to the session
// (GoviShellFeed). The command runs outside the main thread; a timer appends its
// output as it comes, and Stop or ^C ends it. Tab completes the word before the
// cursor (GoviShellComplete). Running the shell's exit builtin,
// or tapping Done, closes the session and returns to the editor.
final class ShellViewController: UIViewController, UITextFieldDelegate {
    private let cwd: String
    private var session: Int64 = 0
    // The pane that is open, for a dialog of the shell. One that has been put
    // aside (EditorTabsViewController.putShellAside) is not.
    static var shown: ShellViewController? { last?.view.window == nil ? nil : last }
    private static weak var last: ShellViewController?
    // Invoked after the pane is dismissed so the host can refocus the editor.
    var onClose: (() -> Void)?

    private let transcript = Transcript()
    private let promptLabel = UILabel()
    private let input = UITextField()
    private lazy var stopButton = UIBarButtonItem(
        title: "Stop", style: .plain, target: self, action: #selector(interrupt))
    private var timer: Timer?
    private var running = false
    // The most text the transcript keeps, in UTF-16 units. Beyond it the oldest
    // goes, or a command that prints without end would slow the pane to a halt.
    private static let transcriptLimit = 200_000
    // The line that Tab has just listed the choices for, until more is printed.
    private var listedFor: String?
    private let mono = UIFont.monospacedSystemFont(ofSize: 15, weight: .regular)

    init(cwd: String) {
        self.cwd = cwd
        super.init(nibName: nil, bundle: nil)
    }
    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        title = "Shell"
        navigationItem.rightBarButtonItem =
            UIBarButtonItem(barButtonSystemItem: .done, target: self, action: #selector(done))
        stopButton.isEnabled = false
        navigationItem.leftBarButtonItem = stopButton

        transcript.isEditable = false
        transcript.font = mono
        transcript.backgroundColor = .clear
        transcript.textColor = .label
        transcript.alwaysBounceVertical = true
        transcript.textContainerInset = UIEdgeInsets(top: 8, left: 8, bottom: 8, right: 8)
        transcript.autocorrectionType = .no

        promptLabel.font = mono
        promptLabel.textColor = .secondaryLabel
        promptLabel.setContentHuggingPriority(.required, for: .horizontal)
        promptLabel.setContentCompressionResistancePriority(.required, for: .horizontal)

        input.font = mono
        input.borderStyle = .none
        input.autocorrectionType = .no
        input.autocapitalizationType = .none
        input.smartQuotesType = .no
        input.smartDashesType = .no
        input.spellCheckingType = .no
        input.keyboardType = .asciiCapable
        input.returnKeyType = .default
        input.delegate = self
        input.placeholder = "command"
        // Small iPads have no Tab on the on-screen keyboard. It goes into the bar
        // of shortcuts that is there anyway.
        let tab = UIBarButtonItem(title: "tab", style: .plain, target: self, action: #selector(complete))
        input.inputAssistantItem.leadingBarButtonGroups.insert(
            UIBarButtonItemGroup(barButtonItems: [tab], representativeItem: nil), at: 0)

        let inputRow = UIStackView(arrangedSubviews: [promptLabel, input])
        inputRow.axis = .horizontal
        inputRow.spacing = 4
        inputRow.alignment = .firstBaseline
        inputRow.isLayoutMarginsRelativeArrangement = true
        inputRow.layoutMargins = UIEdgeInsets(top: 6, left: 8, bottom: 6, right: 8)

        let separator = UIView()
        separator.backgroundColor = .separator

        for v in [transcript, separator, inputRow] {
            v.translatesAutoresizingMaskIntoConstraints = false
            view.addSubview(v)
        }
        NSLayoutConstraint.activate([
            transcript.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            transcript.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            transcript.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            transcript.bottomAnchor.constraint(equalTo: separator.topAnchor),

            separator.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            separator.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            separator.heightAnchor.constraint(equalToConstant: 1.0 / max(1, traitCollection.displayScale)),
            separator.bottomAnchor.constraint(equalTo: inputRow.topAnchor),

            inputRow.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            inputRow.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            inputRow.bottomAnchor.constraint(equalTo: view.keyboardLayoutGuide.topAnchor),
        ])
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        Self.last = self
        if session == 0 {
            let (cols, rows) = terminalSize()
            session = cwd.withCString { GoviShellOpen(UnsafeMutablePointer(mutating: $0), cols, rows) }
            if !cwd.isEmpty {
                append("[\(cwd)]\n")
            }
            collect() // .smshrc may still be running, or have printed something
            refreshPrompt()
            startCollecting()
        }
        input.becomeFirstResponder()
    }

    // terminalSize estimates COLUMNS/LINES from the transcript's size and the
    // monospace glyph so utilities like ls format to the visible width.
    private func terminalSize() -> (Int32, Int32) {
        let glyph = "M".size(withAttributes: [.font: mono])
        let w = transcript.bounds.width - 16
        let h = transcript.bounds.height - 16
        let cols = glyph.width > 0 ? Int32(max(20, w / glyph.width)) : 80
        let rows = glyph.height > 0 ? Int32(max(4, h / glyph.height)) : 24
        return (cols, rows)
    }

    private func refreshPrompt() {
        guard session != 0, let c = GoviShellPrompt(session) else {
            promptLabel.text = "$"
            return
        }
        promptLabel.text = String(cString: c)
        GoviFree(c)
    }

    private func append(_ s: String) {
        guard !s.isEmpty else { return }
        listedFor = nil
        let storage = transcript.textStorage
        let text = NSMutableAttributedString(
            string: s, attributes: [.font: mono, .foregroundColor: UIColor.label])
        drawClouds(in: text)
        storage.append(text)
        if storage.length > Self.transcriptLimit {
            // Down to three quarters, so that this is not done every time, and
            // from the start of a line.
            let text = storage.string as NSString
            let cut = storage.length - Self.transcriptLimit * 3 / 4
            let line = text.lineRange(for: NSRange(location: cut, length: 0))
            storage.deleteCharacters(in: NSRange(location: 0, length: line.location > 0 ? line.location : cut))
        }
        transcript.scrollRangeToVisible(NSRange(location: storage.length, length: 0))
    }

    // drawClouds puts the icon of the Files app, a cloud with an arrow, where ls
    // has the sign for a file that is not downloaded (CloudSign in session.go).
    private func drawClouds(in text: NSMutableAttributedString) {
        while true {
            let sign = (text.string as NSString).range(of: "\u{10FFFD}")
            guard sign.location != NSNotFound else { return }
            let icon = NSTextAttachment()
            // Small, or its line would be higher than the others. The color has to
            // be the image's own: an attachment does not take that of the text.
            icon.image = UIImage(systemName: "icloud.and.arrow.down",
                                 withConfiguration: UIImage.SymbolConfiguration(font: mono, scale: .small))?
                .withTintColor(.secondaryLabel, renderingMode: .alwaysOriginal)
            icon.accessibilityLabel = "not downloaded"
            let drawn = NSMutableAttributedString(attachment: icon)
            drawn.addAttribute(.font, value: mono, range: NSRange(location: 0, length: drawn.length))
            text.replaceCharacters(in: sign, with: drawn)
        }
    }

    // startCollecting looks for output for as long as the pane is open: a
    // background job may write after its command line is done.
    private func startCollecting() {
        let t = Timer(timeInterval: 0.05, repeats: true) { [weak self] _ in self?.collect() }
        RunLoop.main.add(t, forMode: .common) // while the transcript scrolls too
        timer = t
    }

    // collect shows what the shell has written, and the prompt when the command
    // has ended. It asks for running first: what a command writes last is there
    // by the time it is not.
    private func collect() {
        guard session != 0 else { return }
        let nowRunning = GoviShellRunning(session) != 0
        if let c = GoviShellOutput(session) {
            append(String(cString: c))
            GoviFree(c)
        }
        if GoviShellExited(session) != 0 {
            done()
            return
        }
        if nowRunning != running {
            running = nowRunning
            stopButton.isEnabled = running
            refreshPrompt()
        }
    }

    // textFieldShouldReturn feeds the typed line to the session, echoing the
    // prompt and line into the transcript. While a command runs the line stays
    // where it is, to be sent when that has ended.
    func textFieldShouldReturn(_ textField: UITextField) -> Bool {
        guard session != 0, !running else { return false }
        let line = textField.text ?? ""
        textField.text = ""
        append("\(promptLabel.text ?? "")\(line)\n")
        line.withCString { GoviShellFeed(session, UnsafeMutablePointer(mutating: $0)) }
        collect()
        if session != 0, !running { refreshPrompt() } // PS2, or a new PS1
        return false // keep the field; we handle the newline ourselves
    }

    override var keyCommands: [UIKeyCommand]? {
        let stop = UIKeyCommand(input: "c", modifierFlags: .control, action: #selector(interrupt))
        stop.wantsPriorityOverSystemBehavior = true
        let tab = UIKeyCommand(input: "\t", modifierFlags: [], action: #selector(complete))
        tab.wantsPriorityOverSystemBehavior = true // which is to move the focus
        return [stop, tab]
    }

    // The Tab key of the on-screen keyboard types a tab.
    func textField(_ textField: UITextField, shouldChangeCharactersIn range: NSRange,
                   replacementString string: String) -> Bool {
        guard string == "\t" else { return true }
        complete()
        return false
    }

    // complete is Tab: it completes the word before the cursor as far as the
    // choices agree, or else lists them in the transcript. The line stays.
    @objc private func complete() {
        guard session != 0, !running, input.markedTextRange == nil,
              let cursor = input.selectedTextRange?.end,
              let before = input.textRange(from: input.beginningOfDocument, to: cursor),
              let typed = input.text(in: before) else { return }
        var list: UnsafeMutablePointer<CChar>?
        let insert = typed.withCString {
            GoviShellComplete(session, UnsafeMutablePointer(mutating: $0), terminalSize().0, &list)
        }
        if let c = insert {
            let text = String(cString: c)
            GoviFree(c)
            if !text.isEmpty, let at = input.textRange(from: cursor, to: cursor) {
                input.replace(at, withText: text)
            }
        }
        if let c = list {
            // Not again for every Tab that follows.
            if listedFor != typed {
                append("\(promptLabel.text ?? "")\(input.text ?? "")\n" + String(cString: c))
                listedFor = typed
            }
            GoviFree(c)
        }
        collect() // a slow directory may still be being read
    }

    // interrupt is ^C: it stops the running command, or else drops the line
    // being typed and the unfinished command it belongs to.
    @objc private func interrupt() {
        guard session != 0 else { return }
        if running {
            append("^C\n")
        } else {
            append("\(promptLabel.text ?? "")\(input.text ?? "")^C\n")
            input.text = ""
        }
        GoviShellInterrupt(session)
        collect()
        refreshPrompt()
    }

    @objc private func done() {
        closeSession()
        let onClose = self.onClose
        guard navigationController?.presentingViewController != nil else {
            onClose?() // it was aside
            return
        }
        dismiss(animated: true) { onClose?() }
    }

    private func closeSession() {
        timer?.invalidate()
        timer = nil
        if session != 0 {
            GoviShellClose(session)
            session = 0
        }
    }

    deinit { closeSession() }

    // For the -selftest open launch argument: type runs a line, and lastLines is
    // what was printed since.
    private var typedAt = 0
    func type(_ line: String) {
        typedAt = transcript.textStorage.length
        input.text = line
        _ = textFieldShouldReturn(input)
    }
    var lastLines: String { (transcript.text as NSString).substring(from: min(typedAt, transcript.textStorage.length)) }

    // selfTestComplete drives Tab from the -selftest shellcomplete launch
    // argument. It leaves a listing on the screen.
    func selfTestComplete() {
        func run(_ line: String) {
            input.text = line
            _ = textFieldShouldReturn(input)
        }
        func log(_ what: String) {
            NSLog("GOVI-SELFTEST-SHELLCOMPLETE: %@", what)
        }
        // tab types line with the cursor at |, and then a Tab.
        func tab(_ line: String, onScreen: Bool = false) {
            let parts = line.components(separatedBy: "|")
            input.text = parts.joined()
            if let at = input.position(from: input.beginningOfDocument, offset: parts[0].utf16.count) {
                input.selectedTextRange = input.textRange(from: at, to: at)
            }
            let was = transcript.textStorage.length
            if onScreen {
                let end = NSRange(location: parts[0].utf16.count, length: 0)
                if textField(input, shouldChangeCharactersIn: end, replacementString: "\t") { log("typed a tab") }
            } else {
                complete()
            }
            let printed = (transcript.text as NSString).substring(from: was)
            let cursor = input.selectedTextRange.map { input.offset(from: input.beginningOfDocument, to: $0.start) }
            log("[\(line)] -> [\(input.text ?? "")] at \(cursor ?? -1), printed \(printed.debugDescription)")
        }
        run("d=$(mktemp -d) && cd \"$d\" && mkdir sub && touch 'my notes' part1 part2 caf\u{e9}")
        tab("cat my|")
        tab("cat caf|")
        tab("cat my| x")
        tab("cat pa|", onScreen: true)
        run("for i in 1; do")
        tab("ech|")
        interrupt()
        run("sleep 0.5")
        tab("cat my|") // nothing: the command is running
        DispatchQueue.main.asyncAfter(deadline: .now() + 1) {
            run("cd /; rm -r \"$d\"")
            tab("nope/|")
            tab("se|")
            tab("se|") // not listed again
        }
    }

    // selfTestAddFolder drives addfolder from the -selftest addfolder launch
    // argument. It answers the dialog through its delegate, as a tap would. The
    // folder Picked stays, for a look at what the next launch makes of it.
    func selfTestAddFolder() {
        let chosen = URL(fileURLWithPath: NSTemporaryDirectory() + "Picked", isDirectory: true)
        try? FileManager.default.createDirectory(at: chosen, withIntermediateDirectories: true)
        try? "text\n".write(to: chosen.appendingPathComponent("file"), atomically: true, encoding: .utf8)
        var picker: UIDocumentPickerViewController? {
            presentedViewController as? UIDocumentPickerViewController
        }
        func pick() {
            guard let picker else { return }
            picker.delegate?.documentPicker?(picker, didPickDocumentsAt: [chosen])
            picker.dismiss(animated: true)
        }
        func close() {
            guard let picker else { return }
            picker.delegate?.documentPickerWasCancelled?(picker)
            picker.dismiss(animated: true)
        }
        let steps: [(String, () -> Void)] = [
            ("addfolder", pick), ("ls -F; cat Picked/file; addfolder -l", {}),
            ("addfolder", close), ("addfolder", { self.interrupt() }),
            ("addfolder Two", close),
            ("addfolder Picked", {}), ("echo $ICLOUD $FOLDERS", {}),
        ]
        func run(_ i: Int) {
            guard i < steps.count else { return }
            let was = transcript.textStorage.length
            input.text = "cd; " + steps[i].0
            _ = textFieldShouldReturn(input)
            DispatchQueue.main.asyncAfter(deadline: .now() + 2) {
                let shown = self.dialog(picker)
                steps[i].1()
                DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                    let printed = (self.transcript.text as NSString).substring(from: was)
                    NSLog("GOVI-SELFTEST-ADDFOLDER: %@, now %@, printed %@", shown,
                          self.dialog(picker), printed.debugDescription)
                    run(i + 1)
                }
            }
        }
        run(0)
    }

    private func dialog(_ picker: UIDocumentPickerViewController?) -> String {
        picker == nil ? "no dialog" : "dialog"
    }
}

// Transcript copies the icon that drawClouds draws as the character for a cloud.
private final class Transcript: UITextView {
    override func copy(_ sender: Any?) {
        guard let range = selectedTextRange, let text = text(in: range), !text.isEmpty else { return }
        UIPasteboard.general.string = text.replacingOccurrences(of: "\u{FFFC}", with: "\u{2601}")
    }
}
