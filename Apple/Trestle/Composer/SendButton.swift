import SwiftUI

/// Send, or Stop while a turn runs and there's nothing to send. While sending would turn down a
/// waiting permission request or form, it takes the note's symbol and red, since orange can be the
/// system's accent color.
struct SendButton: View {
    let stops: Bool
    let canSend: Bool
    let setsAside: Bool
    let help: String
    let send: () -> Void
    let stop: () -> Void

    var body: some View {
        if stops {
            Button("Stop", systemImage: "stop.circle.fill", action: stop)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .font(.title2)
                .help("Stop the turn (⌘.)")
        } else {
            Button("Send", systemImage: setsAside ? SendingInsteadNote.symbol : "arrow.up.circle.fill", action: send)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .font(.title2)
                .foregroundStyle(setsAside && canSend ? AnyShapeStyle(.red) : AnyShapeStyle(.tint))
                .disabled(!canSend)
                .help(help)
        }
    }
}
