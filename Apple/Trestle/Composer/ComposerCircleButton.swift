#if os(iOS)
import SwiftUI

/// The composer's round buttons, such as + and formatting, at one size whatever their symbol, as the
/// system's own bordered circle is as big as what's in it.
struct ComposerCircleButtonStyle: ButtonStyle {
    var isOn = false

    private static let size: CGFloat = 32

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .frame(width: Self.size, height: Self.size)
            .composerButton(in: .circle, isOn: isOn, isPressed: configuration.isPressed)
    }
}

/// The composer's menus, such as the mode and the model.
struct ComposerCapsuleButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .padding(.horizontal, 12)
            .frame(minHeight: 32)
            .composerButton(in: .capsule, isPressed: configuration.isPressed)
    }
}

private extension View {
    func composerButton(in shape: some InsettableShape, isOn: Bool = false, isPressed: Bool) -> some View {
        modifier(ComposerButtonLook(shape: shape, isOn: isOn, isPressed: isPressed))
    }
}

private struct ComposerButtonLook<Outline: InsettableShape>: ViewModifier {
    let shape: Outline
    let isOn: Bool
    let isPressed: Bool
    @Environment(\.isEnabled) private var isEnabled
    @Environment(\.colorScheme) private var colorScheme

    /// Black over the light panel's fill reads as a harder line than white over the dark one's.
    private var outlineOpacity: Double { colorScheme == .dark ? 0.1 : 0.06 }

    func body(content: Content) -> some View {
        content
            .foregroundStyle(isOn ? AnyShapeStyle(.tint) : AnyShapeStyle(Color.primary))
            // The system's fills and bordered buttons all but vanish on the iPhone panel's glass.
            .background(isOn ? AnyShapeStyle(.tint.opacity(0.22)) : AnyShapeStyle(Color.primary.opacity(0.12)), in: shape)
            .overlay(shape.strokeBorder(isOn ? AnyShapeStyle(.tint.opacity(0.3)) : AnyShapeStyle(Color.primary.opacity(outlineOpacity))))
            .opacity(isPressed || !isEnabled ? 0.5 : 1)
            // As much room for a finger as the buttons beside it leave.
            .contentShape(Rectangle().inset(by: -6))
    }
}
#endif
