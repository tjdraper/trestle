#if os(iOS)
import SwiftUI

extension View {
    /// Keeps the composer's text to a part of the room the screen has, above the keyboard when it's
    /// up, so the transcript stays in view while a long prompt is typed: a quarter on a phone, whose
    /// room above the keyboard is small, and a third on iPad. Past that the text scrolls. The Mac's
    /// limit in lines is enough on a Mac's screen.
    func limitsComposerHeight() -> some View {
        modifier(ComposerHeightLimit())
    }
}

/// From the room `avoidsOnlyDockedKeyboard()` finds above the keyboard, so it goes outside this.
private struct ComposerHeightLimit: ViewModifier {
    @Environment(\.composerRoomHeight) private var room
    private var share: CGFloat { UIDevice.current.userInterfaceIdiom == .phone ? 1 / 4 : 1 / 3 }

    func body(content: Content) -> some View {
        content.environment(\.composerTextMaxHeight, room > 0 ? max(room * share, 48) : nil)
    }
}

extension EnvironmentValues {
    @Entry var composerTextMaxHeight: CGFloat?
    /// All the room the screen has above the keyboard, for the iPhone's composer to fill.
    @Entry var composerRoomHeight: CGFloat = 0
    /// Whether the composer's text takes all the height it's offered, whatever its length, as when
    /// the iPhone's composer fills the screen.
    @Entry var composerFillsHeight = false
}
#endif
