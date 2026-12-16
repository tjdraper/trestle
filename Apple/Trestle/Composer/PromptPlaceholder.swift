import SwiftUI

/// The gray text in the box: the harness's suggested next prompt or the placeholder while it's
/// empty, and a completed command's input hint after its name.
struct PromptPlaceholder: View {
    let text: String
    let placeholder: String
    let suggestion: String?
    let commandHint: String?
    let textSize: Int

    var body: some View {
        Group {
            if let suggestion {
                HStack(spacing: 8) {
                    Text(suggestion).foregroundStyle(.tertiary).layoutPriority(1)
                    // Tells a suggestion from the placeholder, and that it can be taken.
                    Text("Tab")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1)
                        .overlay(RoundedRectangle(cornerRadius: 4).strokeBorder(.separator))
                }
            } else if text.isEmpty {
                Text(placeholder).foregroundStyle(.tertiary)
            } else if let commandHint {
                Text("\(Text(text).foregroundStyle(.clear))\(Text(commandHint).foregroundStyle(.tertiary))")
            }
        }
        .font(.system(size: CGFloat(textSize)))
        .lineLimit(1)
        .allowsHitTesting(false)
    }
}
