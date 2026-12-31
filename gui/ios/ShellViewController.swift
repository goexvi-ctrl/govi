import UIKit

// ShellViewController is the iPad's interactive :shell -- a small terminal-like
// pane over the editor, backed by an in-process smsh session (there is no
// external terminal or spawnable process on iOS). A read-only transcript shows
// what has been typed and printed; a single input line at the bottom, prefixed
// with the shell prompt, feeds one command at a time to the session
// (GoviShellFeed). The command runs outside the main thread; a timer appends its
// output as it comes, and Stop or ^C ends it. Running the shell's exit builtin,
// or tapping Done, closes the session and returns to the editor.
final class ShellViewController: UIViewController, UITextFieldDelegate {
    private let cwd: String
    private var session: Int64 = 0
    // Invoked after the pane is dismissed so the host can refocus the editor.
    var onClose: (() -> Void)?

    private let transcript = UITextView()
    private let promptLabel = UILabel()
    private let input = UITextField()
    private lazy var stopButton = UIBarButtonItem(
        title: "Stop", style: .plain, target: self, action: #selector(interrupt))
    private var timer: Timer?
    private var running = false
    // The most text the transcript keeps, in UTF-16 units. Beyond it the oldest
    // goes, or a command that prints without end would slow the pane to a halt.
    private static let transcriptLimit = 200_000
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
        let storage = transcript.textStorage
        storage.append(NSAttributedString(
            string: s, attributes: [.font: mono, .foregroundColor: UIColor.label]))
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
        return [stop]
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
}
