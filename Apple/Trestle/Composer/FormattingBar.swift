import SwiftUI

/// Buttons for the Markdown that's awkward to type, above the composer's controls, shown while the
/// formatting button beside + is on. The choice is kept on the device, so the bar stays until it's
/// turned off.
struct FormattingBar: View {
    let proxy: EditorProxy
    let isEnabled: Bool

    var body: some View {
        ScrollView(.horizontal) {
            HStack(spacing: Self.spacing) {
                ForEach(MarkdownStyle.allCases, id: \.self) { style in
                    Button(style.title, systemImage: style.systemImage) { proxy.format(style) }
                        .help(style.title)
                }
            }
        }
        .scrollIndicators(.hidden)
        .labelStyle(.iconOnly)
        #if os(macOS)
        .buttonStyle(.borderless)
        .foregroundStyle(.secondary)
        #else
        .font(.system(size: 13, weight: .medium))
        .buttonStyle(ComposerCircleButtonStyle())
        #endif
        .disabled(!isEnabled)
    }

    #if os(macOS)
    private static let spacing: CGFloat = 10
    #else
    private static let spacing: CGFloat = 8
    #endif

    static let shownKey = "showsFormattingBar"
}

/// Turns the formatting bar on and off.
struct FormattingToggle: View {
    @AppStorage(FormattingBar.shownKey) private var isShown = false

    var body: some View {
        Button("Formatting", systemImage: "textformat") { isShown.toggle() }
            .labelStyle(.iconOnly)
            #if os(macOS)
            .buttonStyle(.borderless)
            .foregroundStyle(isShown ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
            #else
            .font(.system(size: 13, weight: .medium))
            .buttonStyle(ComposerCircleButtonStyle(isOn: isShown))
            #endif
            // A tap animates the button it was on. With the bar's row coming or going in the same step,
            // the button alone would slide in from where it was in a composer of the other height,
            // unless it moves as one with the row around it.
            .geometryGroup()
            .accessibilityAddTraits(isShown ? .isSelected : [])
            .help(isShown ? "Hide formatting" : "Show formatting")
    }
}

/// ⌘B, ⌘I, and ⌘E for bold, italic, and inline code, whether the bar shows or not.
struct FormattingShortcuts: View {
    let proxy: EditorProxy

    var body: some View {
        ZStack {
            Button("Bold") { proxy.format(.bold) }.keyboardShortcut("b")
            Button("Italic") { proxy.format(.italic) }.keyboardShortcut("i")
            Button("Code") { proxy.format(.code) }.keyboardShortcut("e")
        }
        .opacity(0)
        .accessibilityHidden(true)
    }
}
