import SwiftUI
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// How wide a session's conversation runs: a few readable widths, or the whole window. The device
/// keeps a default, and each window can choose its own.
enum TranscriptWidth: String, CaseIterable, Identifiable {
    case narrow, medium, wide, full

    /// The device's default, kept in its user defaults.
    static let defaultKey = "transcriptWidth"
    /// The default until someone chooses another.
    static let standard = Self.narrow

    var id: String { rawValue }

    var title: String {
        switch self {
        case .narrow: "Narrow"
        case .medium: "Medium"
        case .wide: "Wide"
        case .full: "Full Width"
        }
    }

    /// The width of the text, or nil for the whole window.
    var points: CGFloat? {
        switch self {
        case .narrow: 640
        case .medium: 860
        case .wide: 1100
        case .full: nil
        }
    }

    /// A window with lines of text as wide as this width, drawn as a template so it tints like a
    /// symbol. SF Symbols has no set that grows step by step from narrow to full.
    var icon: Image {
        let size = CGSize(width: 20, height: 15)
        #if os(macOS)
        let image = NSImage(size: size, flipped: false) { rect in
            NSGraphicsContext.current.map { draw(in: $0.cgContext, rect: rect) }
            return true
        }
        image.isTemplate = true
        return Image(nsImage: image)
        #else
        let image = UIGraphicsImageRenderer(size: size).image { draw(in: $0.cgContext, rect: CGRect(origin: .zero, size: size)) }
        return Image(uiImage: image.withRenderingMode(.alwaysTemplate))
        #endif
    }

    private func draw(in context: CGContext, rect: CGRect) {
        let fraction: CGFloat = switch self {
        case .narrow: 0.3
        case .medium: 0.55
        case .wide: 0.78
        case .full: 1
        }
        context.setFillColor(CGColor(gray: 0, alpha: 1))
        context.setStrokeColor(CGColor(gray: 0, alpha: 1))
        context.setLineWidth(1.5)
        context.addPath(CGPath(roundedRect: rect.insetBy(dx: 0.75, dy: 0.75), cornerWidth: 3, cornerHeight: 3, transform: nil))
        context.strokePath()
        let inner = rect.insetBy(dx: 3.5, dy: 3.5)
        let width = inner.width * fraction
        for y in [inner.minY, inner.midY - 0.75, inner.maxY - 1.5] {
            let line = CGRect(x: inner.midX - width / 2, y: y, width: width, height: 1.5)
            context.addPath(CGPath(roundedRect: line, cornerWidth: 0.75, cornerHeight: 0.75, transform: nil))
        }
        context.fillPath()
    }

    /// The transcript's `--content-width`.
    var css: String {
        points.map { "\(Int($0))px" } ?? "none"
    }
}

extension View {
    /// Keeps native content, such as the bar and the prompt field, in line with the transcript's
    /// text, which has the same width, 20 points beside it, and room for a scrollbar on each side.
    func transcriptColumn(_ width: TranscriptWidth) -> some View {
        frame(maxWidth: width.points ?? .infinity)
            .padding(.horizontal, 20 + Self.scrollbarGutter)
            .frame(maxWidth: .infinity)
    }

    /// The width the transcript's scrollbar keeps, which overlay scrollbars don't.
    private static var scrollbarGutter: CGFloat {
        #if os(macOS)
        NSScroller.scrollerWidth(for: .regular, scrollerStyle: NSScroller.preferredScrollerStyle)
        #else
        0
        #endif
    }
}

/// A window's choice of width, for the View menu. Empty when it follows the device's default.
struct TranscriptWidthKey: FocusedValueKey {
    typealias Value = Binding<String>
}

extension FocusedValues {
    var transcriptWidth: Binding<String>? {
        get { self[TranscriptWidthKey.self] }
        set { self[TranscriptWidthKey.self] = newValue }
    }
}

/// The widths as pill buttons, one click to change, for a window's toolbar and for Settings.
struct TranscriptWidthPills: View {
    @Binding var width: TranscriptWidth

    var body: some View {
        Picker("Conversation Width", selection: $width) {
            ForEach(TranscriptWidth.allCases) { width in
                width.icon
                    .accessibilityLabel(width.title)
                    .help(width.title)
                    .tag(width)
            }
        }
        .pickerStyle(.segmented)
    }
}

#if os(iOS)
/// The widths as one menu, for a window too narrow for the pills, showing the width chosen.
struct TranscriptWidthChoice: View {
    @Binding var width: TranscriptWidth

    var body: some View {
        Menu {
            Picker("Conversation Width", selection: $width) {
                ForEach(TranscriptWidth.allCases) { width in
                    Label { Text(width.title) } icon: { width.icon }
                        .tag(width)
                }
            }
        } label: {
            width.icon.accessibilityLabel("Conversation Width: \(width.title)")
        }
    }
}
#endif

#if os(macOS)
/// A window's own width, each with its shortcut, or the device's default, which only the menu
/// offers. ⌘1 to ⌘9 already select tabs, so the widths take ⌥⌘ and the same digits.
private struct WindowWidthChoices: View {
    @Binding var choice: String
    @AppStorage(TranscriptWidth.defaultKey) private var defaultWidth = TranscriptWidth.standard

    var body: some View {
        ForEach(Array(TranscriptWidth.allCases.enumerated()), id: \.element) { index, width in
            Toggle(isOn: Binding(get: { current == width }, set: { if $0 { choice = width.rawValue } })) {
                Label { Text(width.title) } icon: { width.icon }
            }
            .keyboardShortcut(KeyEquivalent(Character(String(index + 1))), modifiers: [.command, .option])
        }
        Divider()
        Toggle("Use Default Width (\(defaultWidth.title))", isOn: Binding(get: { choice.isEmpty }, set: { if $0 { choice = "" } }))
            .keyboardShortcut("0", modifiers: [.command, .option])
    }

    private var current: TranscriptWidth { TranscriptWidth(rawValue: choice) ?? defaultWidth }
}

/// View › Conversation Width, for the session window in front.
struct TranscriptWidthMenu: Commands {
    @FocusedValue(\.transcriptWidth) private var choice

    var body: some Commands {
        CommandGroup(after: .sidebar) {
            Menu("Conversation Width") {
                if let choice {
                    WindowWidthChoices(choice: choice)
                }
            }
            .disabled(choice == nil)
        }
    }
}
#endif
