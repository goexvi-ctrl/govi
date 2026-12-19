import Foundation

// LinkDetector is iPadSSH's (TerminalKit/Sources/TerminalKit/Links.swift,
// copied without the Terminal extension), so a link is found and selected
// the same way in both apps: GoviPadView's double tap and long press on a
// URL, and Open URL in the edit menu.

/// Finding URLs in terminal text.
///
/// Only what plainly is a URL counts: a scheme followed by `://`, a `mailto:`
/// address, or a host that starts with `www.`.  A data detector would also
/// take `README.md` (Moldova) and `notes.sh` (St Helena) for web sites, and
/// in a terminal those are nearly always file names.
public enum LinkDetector {

    /// The links in a run of characters, as ranges of indices into it.
    public static func matches(in characters: [Character]) -> [(range: Range<Int>, url: URL)] {
        var found: [(range: Range<Int>, url: URL)] = []
        func overlaps(_ range: Range<Int>) -> Bool {
            found.contains { $0.range.overlaps(range) }
        }

        // scheme://...
        var index = 0
        while index + 3 <= characters.count {
            defer { index += 1 }
            guard characters[index] == ":", index + 2 < characters.count,
                  characters[index + 1] == "/", characters[index + 2] == "/" else { continue }
            var start = index
            while start > 0, isSchemeCharacter(characters[start - 1]) { start -= 1 }
            // A scheme starts with a letter: "1http://" is "http://".
            while start < index, !isASCIILetter(characters[start]) { start += 1 }
            guard start < index else { continue }
            let range = extent(in: characters, from: start, bodyStart: index + 3)
            guard let range, !overlaps(range),
                  let url = url(String(characters[range])) else { continue }
            found.append((range, url))
            index = range.upperBound - 1
        }

        // mailto:user@host and www.host
        index = 0
        while index < characters.count {
            defer { index += 1 }
            let previous = index > 0 ? characters[index - 1] : " "
            guard !isSchemeCharacter(previous), previous != "/", previous != "@" else { continue }
            var range: Range<Int>?
            var prefix = ""
            if hasPrefix(characters, at: index, "mailto:") {
                range = extent(in: characters, from: index, bodyStart: index + 7)
                if let candidate = range, !characters[candidate].contains("@") { range = nil }
            } else if hasPrefix(characters, at: index, "www.") {
                range = extent(in: characters, from: index, bodyStart: index + 4)
                // "www.example" alone is a word with a dot in it, not a host.
                if let candidate = range {
                    let host = characters[(index + 4)..<candidate.upperBound]
                        .prefix { !"/?#:".contains($0) }
                    if !host.contains(".") || host.last == "." { range = nil }
                }
                prefix = "https://"
            }
            guard let range, !overlaps(range),
                  let url = url(prefix + String(characters[range])) else { continue }
            found.append((range, url))
            index = range.upperBound - 1
        }
        return found.sorted { $0.range.lowerBound < $1.range.lowerBound }
    }

    /// The URL a piece of text is, if it is one: a single link, with nothing
    /// around it but the brackets, quotes and punctuation that a link in
    /// running text is so often wrapped in.
    public static func link(in text: String) -> URL? {
        let characters = Array(text.trimmingCharacters(in: .whitespacesAndNewlines))
        let found = matches(in: characters)
        guard found.count == 1, let only = found.first else { return nil }
        let outside = characters[..<only.range.lowerBound] + characters[only.range.upperBound...]
        guard outside.allSatisfy({ surrounding.contains($0) }) else { return nil }
        return only.url
    }

    // MARK: pieces

    /// Characters that may sit around a link without being part of it.
    static let surrounding: Set<Character> = Set(".,;:!?'\"*()[]{}<>`")

    /// The extent of a link that starts at `start` and whose body (what
    /// follows the scheme) starts at `bodyStart`, with trailing punctuation
    /// trimmed. Nil if nothing is left of the body.
    private static func extent(in characters: [Character], from start: Int,
                               bodyStart: Int) -> Range<Int>? {
        var end = bodyStart
        while end < characters.count, isURLCharacter(characters[end]) { end += 1 }
        // Trailing punctuation is the sentence's, and a closing bracket is
        // the text's unless the link opened one of its own, as Wikipedia
        // links do.
        trimming: while end > bodyStart {
            let last = characters[end - 1]
            switch last {
            case ".", ",", ";", ":", "!", "?", "'", "\"", "*":
                end -= 1
            case ")", "]", "}":
                let open: Character = last == ")" ? "(" : last == "]" ? "[" : "{"
                let body = characters[start..<end]
                let opened = body.filter { $0 == open }.count
                let closed = body.filter { $0 == last }.count
                guard closed > opened else { break trimming }
                end -= 1
            default:
                break trimming
            }
        }
        guard end > bodyStart else { return nil }
        return start..<end
    }

    private static func url(_ text: String) -> URL? {
        guard let url = URL(string: text), url.scheme != nil else { return nil }
        return url
    }

    private static func hasPrefix(_ characters: [Character], at index: Int,
                                  _ prefix: String) -> Bool {
        let prefix = Array(prefix)
        guard index + prefix.count <= characters.count else { return false }
        for (offset, character) in prefix.enumerated()
        where characters[index + offset].lowercased() != String(character) {
            return false
        }
        return true
    }

    private static func isASCIILetter(_ character: Character) -> Bool {
        character.isASCII && character.isLetter
    }

    private static func isSchemeCharacter(_ character: Character) -> Bool {
        character.isASCII && (character.isLetter || character.isNumber
                              || character == "+" || character == "-" || character == ".")
    }

    /// Whether a character can be part of a link. Everything printable but
    /// space, the few marks RFC 3986 rules out, and the box-drawing and block
    /// characters a full-screen program draws its frames with, which often
    /// sit right against the text inside.
    private static func isURLCharacter(_ character: Character) -> Bool {
        if character.isWhitespace { return false }
        switch character {
        case "<", ">", "\"", "`", "{", "}", "|", "\\", "^":
            return false
        default:
            break
        }
        guard let scalar = character.unicodeScalars.first else { return false }
        if scalar.value < 0x20 || scalar.value == 0x7F { return false }
        if (0x2500...0x259F).contains(scalar.value) { return false }
        return true
    }
}
