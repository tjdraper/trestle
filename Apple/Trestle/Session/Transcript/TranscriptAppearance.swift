import SwiftUI
import TrestleKit
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// Whether a session's code blocks start with their lines wrapped, on this device. Each block's
/// own toggle changes it for that block.
enum CodeBlockWrapping {
    static let key = "transcriptWrapsCode"
}

/// The platform's fonts and colors for the transcript's CSS custom properties, resolved for light
/// or dark mode (§10 of the plan). `Transcript/src/transcript.css` lists the properties.
struct TranscriptAppearance: Equatable {
    let colorScheme: ColorScheme
    let width: TranscriptWidth
    let textSize: Int
    let wrapsCode: Bool
    /// How much of the transcript's foot something floats over, such as the iPhone's composer, so
    /// its end can scroll up clear of it.
    var bottomInset: CGFloat = 0

    var message: JSONValue {
        var properties: [String: JSONValue] = [
            "--font-body": .string("-apple-system, system-ui, sans-serif"),
            "--font-mono": .string("ui-monospace, \"SF Mono\", Menlo, monospace"),
            "--content-width": .string(width.css),
            "--font-size": .string("\(textSize)px"),
            "--bottom-inset": .string("\(Int(bottomInset.rounded(.up)))px"),
        ]
        #if os(macOS)
        let appearance = NSAppearance(named: colorScheme == .dark ? .darkAqua : .aqua)
        let colors: [String: NSColor] = [
            "--text": .labelColor,
            "--text-secondary": .secondaryLabelColor,
            "--background": .textBackgroundColor,
            "--surface": .controlBackgroundColor,
            "--separator": .separatorColor,
            "--accent": .controlAccentColor,
            "--selection": .selectedTextBackgroundColor,
            "--error": .systemRed,
            "--status-working": .systemBlue,
            "--status-needs-you": .systemOrange,
        ]
        appearance?.performAsCurrentDrawingAppearance {
            for (name, color) in colors {
                if let css = Self.css(color) { properties[name] = .string(css) }
            }
        }
        #else
        // Elevated, as `TranscriptBackground` and the window are.
        let traits = UITraitCollection { traits in
            traits.userInterfaceStyle = colorScheme == .dark ? .dark : .light
            traits.userInterfaceLevel = .elevated
        }
        let colors: [String: UIColor] = [
            "--text": .label,
            "--text-secondary": .secondaryLabel,
            "--background": .systemBackground,
            "--surface": .secondarySystemBackground,
            "--separator": .separator,
            "--accent": .tintColor,
            "--selection": .tintColor.withAlphaComponent(0.3),
            "--error": .systemRed,
            "--status-working": .systemBlue,
            "--status-needs-you": .systemOrange,
        ]
        for (name, color) in colors {
            if let css = Self.css(color.resolvedColor(with: traits)) { properties[name] = .string(css) }
        }
        #endif
        return .object([
            "type": .string("appearance"),
            "colorScheme": .string(colorScheme == .dark ? "dark" : "light"),
            "properties": .object(properties),
            "wrapsCode": .bool(wrapsCode),
        ])
    }

    #if os(macOS)
    private static func css(_ color: NSColor) -> String? {
        guard let rgb = color.usingColorSpace(.sRGB) else { return nil }
        let channels = [rgb.redComponent, rgb.greenComponent, rgb.blueComponent].map { Int(($0 * 255).rounded()) }
        return "rgba(\(channels[0]), \(channels[1]), \(channels[2]), \(String(format: "%.3f", rgb.alphaComponent)))"
    }
    #else
    private static func css(_ color: UIColor) -> String? {
        var red: CGFloat = 0, green: CGFloat = 0, blue: CGFloat = 0, alpha: CGFloat = 0
        guard color.getRed(&red, green: &green, blue: &blue, alpha: &alpha) else { return nil }
        let channels = [red, green, blue].map { Int((min(max($0, 0), 1) * 255).rounded()) }
        return "rgba(\(channels[0]), \(channels[1]), \(channels[2]), \(String(format: "%.3f", alpha)))"
    }
    #endif
}
