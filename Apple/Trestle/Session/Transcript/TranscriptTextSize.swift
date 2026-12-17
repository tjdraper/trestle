import SwiftUI

/// The size of a session's text on this device, in points, for every window at once. The
/// transcript sizes everything else relative to it.
enum TranscriptTextSize {
    static let key = "transcriptTextSize"
    /// The system's own text size.
    #if os(macOS)
    static let standard = 13
    #else
    static let standard = 17
    #endif
    static let range = 9 ... 32
}

/// The size with − and + beside it, and the number typed in to choose any size in range, for a
/// window's toolbar and for Settings.
struct TranscriptTextSizeControl: View {
    @AppStorage(TranscriptTextSize.key) private var size = TranscriptTextSize.standard
    @State private var typed = ""
    @FocusState private var isTyping: Bool

    var body: some View {
        HStack(spacing: 4) {
            Button("Smaller", systemImage: "minus") { size -= 1 }
                .disabled(size <= TranscriptTextSize.range.lowerBound)
                .help("Smaller text (⌘−)")
            HStack(spacing: 2) {
                TextField("Text size", text: $typed)
                    .labelsHidden()
                    .textFieldStyle(.plain)
                    .multilineTextAlignment(.trailing)
                    .monospacedDigit()
                    .frame(width: 22)
                    .focused($isTyping)
                    .onSubmit(commit)
                Text("pt").foregroundStyle(.secondary)
            }
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(.background, in: .rect(cornerRadius: 5))
            .overlay(RoundedRectangle(cornerRadius: 5).strokeBorder(.separator))
            .help("Text size, from \(TranscriptTextSize.range.lowerBound) to \(TranscriptTextSize.range.upperBound) points")
            Button("Bigger", systemImage: "plus") { size += 1 }
                .disabled(size >= TranscriptTextSize.range.upperBound)
                .help("Bigger text (⌘=)")
        }
        .labelStyle(.iconOnly)
        .buttonStyle(.borderless)
        .imageScale(.large)
        .padding(.horizontal, 6)
        .onAppear { typed = String(size) }
        .onChange(of: size) { typed = String(size) }
        .onChange(of: isTyping) { if !isTyping { commit() } }
    }

    /// Clamps a typed size into range, and puts back the current size for anything that isn't a number.
    private func commit() {
        if let number = Int(typed.trimmingCharacters(in: .whitespaces)) {
            size = min(max(number, TranscriptTextSize.range.lowerBound), TranscriptTextSize.range.upperBound)
        }
        typed = String(size)
    }
}

/// View › Bigger, Smaller, and Actual Size. ⌘0 already shows the dashboard, so Actual Size takes ⇧⌘0.
struct TranscriptTextSizeMenu: Commands {
    @AppStorage(TranscriptTextSize.key) private var size = TranscriptTextSize.standard

    var body: some Commands {
        CommandGroup(after: .sidebar) {
            // A "+" shortcut needs Shift on most keyboards, and ⌘= doesn't match it.
            Button("Bigger") { size += 1 }
                .keyboardShortcut("=")
                .disabled(size >= TranscriptTextSize.range.upperBound)
            Button("Smaller") { size -= 1 }
                .keyboardShortcut("-")
                .disabled(size <= TranscriptTextSize.range.lowerBound)
            Button("Actual Size") { size = TranscriptTextSize.standard }
                .keyboardShortcut("0", modifiers: [.command, .shift])
                .disabled(size == TranscriptTextSize.standard)
            Divider()
        }
    }
}
