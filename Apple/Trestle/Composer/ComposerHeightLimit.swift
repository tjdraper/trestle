#if os(iOS)
import SwiftUI

extension View {
    /// Keeps the composer's text to a third of the room the screen has, above the keyboard when it's
    /// up, so the transcript stays in view while a long prompt is typed. Past that the text scrolls.
    /// The Mac's limit in lines is enough on a Mac's screen.
    func limitsComposerHeight() -> some View {
        modifier(ComposerHeightLimit())
    }
}

private struct ComposerHeightLimit: ViewModifier {
    @State private var height: CGFloat = 0

    func body(content: Content) -> some View {
        content
            .environment(\.composerTextMaxHeight, height > 0 ? max(height / 3, 48) : nil)
            .onGeometryChange(for: CGFloat.self, of: \.size.height) { height = $0 }
    }
}

extension EnvironmentValues {
    @Entry var composerTextMaxHeight: CGFloat?
}
#endif
