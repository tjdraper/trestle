import SwiftUI
#if os(iOS)
import GameController
#endif

/// The gray text in the box: the harness's suggested next prompt or the placeholder while it's
/// empty, and a completed command's input hint after its name.
struct PromptPlaceholder: View {
    let isEmpty: Bool
    /// What's typed, while a command's hint follows it. Only then, since SwiftUI compares a view's
    /// inputs on every keystroke, and a long prompt is slow to compare.
    let command: String?
    let placeholder: String
    let suggestion: String?
    let commandHint: String?
    let textSize: Int
    /// Fills in the suggestion, for a tap on its key where there's no Tab key to press.
    let takeSuggestion: () -> Void

    var body: some View {
        Group {
            if let suggestion {
                HStack(spacing: 8) {
                    Text(suggestion).foregroundStyle(.tertiary).layoutPriority(1)
                        .allowsHitTesting(false)
                    // Tells a suggestion from the placeholder, and that it can be taken.
                    suggestionKey
                }
            } else if isEmpty {
                Text(placeholder).foregroundStyle(.tertiary)
                    .allowsHitTesting(false)
            } else if let command, let commandHint {
                Text("\(Text(command).foregroundStyle(.clear))\(Text(commandHint).foregroundStyle(.tertiary))")
                    .allowsHitTesting(false)
            }
        }
        .font(.system(size: CGFloat(textSize)))
        .lineLimit(1)
    }

    @ViewBuilder private var suggestionKey: some View {
        #if os(macOS)
        // The editor is an AppKit view, which takes a click before an overlay on it could.
        key("Tab").allowsHitTesting(false)
        #else
        Button(action: takeSuggestion) {
            key(GCKeyboard.coalesced == nil ? "Use" : "Tab")
                .padding(6)
                .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .padding(-6)
        .accessibilityLabel("Use Suggestion")
        #endif
    }

    private func key(_ name: String) -> some View {
        Text(name)
            .font(.caption)
            .foregroundStyle(.secondary)
            .padding(.horizontal, 5)
            .padding(.vertical, 1)
            .overlay(RoundedRectangle(cornerRadius: 4).strokeBorder(.separator))
    }
}
