#if os(iOS)
import SwiftUI

/// The composer's round buttons, such as + and formatting, at one size whatever their symbol, as the
/// system's own bordered circle is as big as what's in it.
struct ComposerCircleButtonStyle: ButtonStyle {
    var isOn = false
    @Environment(\.isEnabled) private var isEnabled

    private static let size: CGFloat = 32

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .foregroundStyle(isOn ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
            .frame(width: Self.size, height: Self.size)
            .background(isOn ? AnyShapeStyle(.tint.opacity(0.18)) : AnyShapeStyle(.quaternary), in: .circle)
            .opacity(configuration.isPressed || !isEnabled ? 0.5 : 1)
            // As much room for a finger as the buttons beside it leave.
            .contentShape(Rectangle().inset(by: -6))
    }
}
#endif
