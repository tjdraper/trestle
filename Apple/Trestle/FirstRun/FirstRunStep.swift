#if os(macOS)
import SwiftUI

enum FirstRunProgress {
    case waiting, current, done, skipped
}

/// One step of the first run: its number, or a check once it's done, its title, and below them
/// what it says and offers while it's the step to act on.
struct FirstRunStep<Content: View>: View {
    let number: Int
    let title: String
    let progress: FirstRunProgress
    @ViewBuilder let content: Content

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            marker
                .font(.title3)
                .frame(width: 24)
            VStack(alignment: .leading, spacing: 8) {
                Text(title).font(.headline)
                content
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 0)
        }
        .padding(16)
        .background(.background.secondary, in: .rect(cornerRadius: 10))
        .opacity(progress == .waiting ? 0.55 : 1)
        .disabled(progress == .waiting)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("\(title), \(progressLabel)")
    }

    @ViewBuilder private var marker: some View {
        switch progress {
        case .done:
            Image(systemName: "checkmark.circle.fill").foregroundStyle(.green)
        case .skipped:
            Image(systemName: "minus.circle").foregroundStyle(.secondary)
        case .current, .waiting:
            Image(systemName: "\(number).circle").foregroundStyle(progress == .current ? .primary : .secondary)
        }
    }

    private var progressLabel: String {
        switch progress {
        case .waiting: "not yet"
        case .current: "to do"
        case .done: "done"
        case .skipped: "skipped"
        }
    }
}
#endif
