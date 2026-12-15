import SwiftUI
import TrestleKit
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// The platform's fonts and colors for the transcript's CSS custom properties, resolved for light
/// or dark mode (§10 of the plan). `Transcript/src/transcript.css` lists the properties.
struct TranscriptAppearance: Equatable {
    let colorScheme: ColorScheme
    let width: TranscriptWidth

    var message: JSONValue {
        var properties: [String: JSONValue] = [
            "--font-body": .string("-apple-system, system-ui, sans-serif"),
            "--font-mono": .string("ui-monospace, \"SF Mono\", Menlo, monospace"),
            "--content-width": .string(width.css),
        ]
        #if os(macOS)
        properties["--font-size"] = .string("\(Int(NSFont.systemFontSize))px")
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
        ]
        appearance?.performAsCurrentDrawingAppearance {
            for (name, color) in colors {
                if let css = Self.css(color) { properties[name] = .string(css) }
            }
        }
        #endif
        return .object([
            "type": .string("appearance"),
            "colorScheme": .string(colorScheme == .dark ? "dark" : "light"),
            "properties": .object(properties),
        ])
    }

    #if os(macOS)
    private static func css(_ color: NSColor) -> String? {
        guard let rgb = color.usingColorSpace(.sRGB) else { return nil }
        let channels = [rgb.redComponent, rgb.greenComponent, rgb.blueComponent].map { Int(($0 * 255).rounded()) }
        return "rgba(\(channels[0]), \(channels[1]), \(channels[2]), \(String(format: "%.3f", rgb.alphaComponent)))"
    }
    #endif
}
