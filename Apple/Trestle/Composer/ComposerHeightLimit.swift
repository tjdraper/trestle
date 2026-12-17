#if os(iOS)
import SwiftUI

extension View {
    /// Keeps the composer's text to a part of the room the screen has, above the keyboard when it's
    /// up, so the transcript stays in view while a long prompt is typed: a quarter on a phone, whose
    /// room above the keyboard is small, and a third on iPad. Past that the text scrolls, and the
    /// composer offers to fill the screen. The Mac's limit in lines is enough on a Mac's screen.
    func limitsComposerHeight() -> some View {
        modifier(ComposerHeightLimit())
    }
}

extension View {
    /// The editor's corner button to fill the screen and back, and the editor filling it.
    func expandable(_ isExpanded: Binding<Bool>, overflows: Bool) -> some View {
        environment(\.composerFillsHeight, isExpanded.wrappedValue)
            .overlay(alignment: .topTrailing) {
                ComposerExpandButton(isExpanded: isExpanded, isShown: overflows)
            }
    }

    /// The whole composer taking the screen's height from the transcript above it.
    func fillsScreen(_ fills: Bool) -> some View {
        frame(maxHeight: fills ? .infinity : nil, alignment: .bottom)
            .layoutPriority(fills ? 1 : 0)
    }
}

private struct ComposerHeightLimit: ViewModifier {
    @State private var height: CGFloat = 0
    private var share: CGFloat { UIDevice.current.userInterfaceIdiom == .phone ? 1 / 4 : 1 / 3 }

    func body(content: Content) -> some View {
        content
            .environment(\.composerTextMaxHeight, height > 0 ? max(height * share, 48) : nil)
            .onGeometryChange(for: CGFloat.self, of: \.size.height) { height = $0 }
    }
}

/// Grows the composer's text to fill the screen above its controls, and back, once the text runs
/// past the height limit.
struct ComposerExpandButton: View {
    @Binding var isExpanded: Bool
    let isShown: Bool

    var body: some View {
        if isShown || isExpanded {
            Button(isExpanded ? "Make Smaller" : "Fill Screen",
                   systemImage: isExpanded ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right") {
                withAnimation(.snappy) { isExpanded.toggle() }
            }
            .labelStyle(.iconOnly)
            .buttonStyle(.bordered)
            .buttonBorderShape(.circle)
            .controlSize(.small)
            .tint(.secondary)
            // Into the box's corner, beside the text rather than over its first line.
            .offset(x: 8, y: -8)
        }
    }
}

extension EnvironmentValues {
    @Entry var composerTextMaxHeight: CGFloat?
    /// Whether the composer's text takes all the height it's offered, as when it fills the screen.
    @Entry var composerFillsHeight = false
}
#endif
