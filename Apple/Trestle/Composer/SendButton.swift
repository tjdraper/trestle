import SwiftUI
import TrestleKit

/// Send, or Stop while a turn runs and there's nothing to send. While sending would turn down a
/// waiting permission request or form, it takes the note's symbol and red, since orange can be the
/// system's accent color. It spins while a prompt is on its way, and takes the accent color only
/// when pressing it would send, as the Mac's buttons do.
struct SendButton: View {
    let stops: Bool
    let isSending: Bool
    let canSend: Bool
    let setsAside: Bool
    let help: String
    let send: () -> Void
    let stop: () -> Void

    static func help(isTurnRunning: Bool, line: Line?) -> String {
        switch (isTurnRunning, line) {
        case (false, _): "Send the prompt (Return)"
        case (true, let line?) where line.canSteer:
            "Send it now, and \(line.name) reads it at its next step (Return), or stop the turn and send (⌥Return)"
        case (true, _): "Send after the turn ends (Return), or stop it and send (⌥Return)"
        }
    }

    #if os(macOS)
    private static let size = Font.title2
    #else
    /// Big enough for a finger.
    private static let size = Font.system(size: 32)
    #endif

    var body: some View {
        if stops {
            Button("Stop", systemImage: "stop.circle.fill", action: stop)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .font(Self.size)
                .help("Stop the turn (⌘.)")
        } else {
            Button("Send", systemImage: setsAside ? SendingInsteadNote.symbol : "arrow.up.circle.fill", action: send)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .font(Self.size)
                .foregroundStyle(style)
                // Over the symbol, hidden, so the button keeps its size.
                .opacity(isSending ? 0 : 1)
                .overlay {
                    if isSending { ProgressView().controlSize(.small) }
                }
                .disabled(!canSend)
                .help(isSending ? "Sending" : help)
        }
    }

    #if os(macOS)
    @Environment(\.appearsActive) private var appearsActive
    #else
    private let appearsActive = true
    #endif

    private var style: AnyShapeStyle {
        guard canSend else { return AnyShapeStyle(.tertiary) }
        guard appearsActive else { return AnyShapeStyle(.secondary) }
        return setsAside ? AnyShapeStyle(.red) : AnyShapeStyle(.tint)
    }
}
