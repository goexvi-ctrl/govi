import UIKit

// LicensesViewController shows the license texts the app must carry: GoVi's
// own, nvi's (parts of GoVi are ported from it), and those of Go and the Go
// packages linked into the engine. They are the files of the same names at the
// top of the source tree, copied into the bundle.
final class LicensesViewController: UIViewController {
    private static let files = ["LICENSE", "LICENSE.nvi", "THIRD_PARTY_LICENSES"]

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "Licenses"
        view.backgroundColor = .systemBackground
        navigationItem.rightBarButtonItem =
            UIBarButtonItem(barButtonSystemItem: .done, target: self, action: #selector(done))

        let text = UITextView()
        text.isEditable = false
        // Small enough for the texts' 80 columns to fit the sheet unwrapped.
        text.font = .monospacedSystemFont(ofSize: 10.5, weight: .regular)
        text.textColor = .label
        text.backgroundColor = .clear
        text.alwaysBounceVertical = true
        text.textContainerInset = UIEdgeInsets(top: 12, left: 12, bottom: 12, right: 12)
        text.text = Self.files.map(Self.contents).joined(separator: "\n\n")
        text.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(text)
        NSLayoutConstraint.activate([
            text.topAnchor.constraint(equalTo: view.topAnchor),
            text.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            text.leadingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.leadingAnchor),
            text.trailingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.trailingAnchor),
        ])
    }

    private static func contents(of name: String) -> String {
        guard let url = Bundle.main.url(forResource: name, withExtension: nil),
              let s = try? String(contentsOf: url, encoding: .utf8) else {
            return "\(name) is missing from this build of GoVi."
        }
        return s
    }

    @objc private func done() { dismiss(animated: true) }
}
