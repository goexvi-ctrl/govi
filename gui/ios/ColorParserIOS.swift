import UIKit

// ColorParserIOS turns a govi color specification into a UIColor: #RGB,
// #RRGGBB, or a named color from the shared ColorCatalog (case/spacing/
// apostrophe/hyphen insensitive). An empty or unknown spec returns nil,
// meaning "use the system default". UIKit twin of the macOS ColorParser.
enum ColorParserIOS {
    private static let nameLookup: [String: (UInt8, UInt8, UInt8)] = {
        var lookup: [String: (UInt8, UInt8, UInt8)] = [:]
        for color in ColorCatalog.colors {
            let rgb = (color.r, color.g, color.b)
            lookup[ColorCatalog.normalizeName(color.compact)] = rgb
            lookup[ColorCatalog.normalizeName(color.readable)] = rgb
        }
        return lookup
    }()

    static func parse(_ spec: String) -> UIColor? {
        let s = spec.trimmingCharacters(in: .whitespacesAndNewlines)
        if s.isEmpty { return nil }
        if s.hasPrefix("#") {
            return parseHex(s)
        }
        guard let rgb = nameLookup[ColorCatalog.normalizeName(s)] else { return nil }
        return color(rgb.0, rgb.1, rgb.2)
    }

    private static func parseHex(_ spec: String) -> UIColor? {
        var hex = String(spec.dropFirst())
        if hex.count == 3 {
            hex = hex.map { String($0) + String($0) }.joined()
        }
        guard hex.count == 6, hex.allSatisfy({ $0.isHexDigit }) else { return nil }
        var value: UInt64 = 0
        guard Scanner(string: hex).scanHexInt64(&value) else { return nil }
        return color(UInt8((value >> 16) & 0xFF), UInt8((value >> 8) & 0xFF), UInt8(value & 0xFF))
    }

    private static func color(_ r: UInt8, _ g: UInt8, _ b: UInt8) -> UIColor {
        UIColor(red: CGFloat(r) / 255, green: CGFloat(g) / 255,
                blue: CGFloat(b) / 255, alpha: 1)
    }
}
