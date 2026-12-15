import SwiftUI

/// A name edited where it shows, as the Finder renames: Return or clicking away keeps it, and
/// Escape puts it back.
struct InlineNameField: View {
    let initial: String
    var prompt = "Name"
    /// The trimmed name, or nil when the person cancelled or left it empty or unchanged.
    let onEnd: (String?) -> Void
    @State private var text = ""
    @State private var hasEnded = false
    @FocusState private var isFocused: Bool

    var body: some View {
        TextField(prompt, text: $text)
            .textFieldStyle(.roundedBorder)
            .focused($isFocused)
            .onSubmit { end(keeping: true) }
            #if os(macOS)
            .onExitCommand { end(keeping: false) }
            #endif
            .onChange(of: isFocused) { _, focused in
                if !focused { end(keeping: true) }
            }
            .onAppear {
                text = initial
                // A field can't take focus in the same pass it appears in.
                Task { isFocused = true }
            }
    }

    private func end(keeping: Bool) {
        guard !hasEnded else { return }
        hasEnded = true
        let name = text.trimmingCharacters(in: .whitespacesAndNewlines)
        onEnd(keeping && !name.isEmpty && name != initial ? name : nil)
    }
}
