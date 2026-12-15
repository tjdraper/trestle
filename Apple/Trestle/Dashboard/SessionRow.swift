import SwiftUI
import TrestleKit

/// A session in the dashboard: its title, where it runs, or the words a search matched, and its
/// state.
struct SessionRow: View {
    let item: SessionItem
    let isUnseenFinish: Bool
    var snippet: [SearchHit.Part]?
    /// Set while the title is being edited, to end editing.
    var onRename: ((String?) -> Void)?

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 4) {
                    if item.summary.pinned {
                        Image(systemName: "pin.fill")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .accessibilityLabel("Pinned")
                    }
                    if let onRename {
                        InlineNameField(initial: item.summary.title ?? "", prompt: "Title", onEnd: onRename)
                    } else {
                        Text(item.title)
                            .lineLimit(1)
                            .truncationMode(.tail)
                            .help(item.title)
                    }
                }
                if let snippet {
                    Text(highlighted(snippet))
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                }
                Text(location)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 12)
            VStack(alignment: .trailing, spacing: 2) {
                SessionStatusLabel(state: item.summary.status, isUnseenFinish: isUnseenFinish)
                if let updatedAt = item.summary.updatedAt {
                    Text(Self.time(updatedAt))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .monospacedDigit()
                }
            }
        }
        .padding(.vertical, 2)
    }

    private var location: String {
        "\(item.link.name) · \(item.project?.name ?? item.summary.cwd)"
    }

    private func highlighted(_ parts: [SearchHit.Part]) -> AttributedString {
        parts.reduce(into: AttributedString()) { text, part in
            var piece = AttributedString(part.text)
            if part.match == true {
                piece.foregroundColor = .primary
                piece.inlinePresentationIntent = .stronglyEmphasized
            }
            text += piece
        }
    }

    /// Today's sessions show their time, and older ones the day, since the list is grouped by day.
    private static func time(_ date: Date) -> String {
        Calendar.current.isDateInToday(date)
            ? date.formatted(date: .omitted, time: .shortened)
            : date.formatted(.dateTime.month(.abbreviated).day())
    }
}

/// A session's state as a short label, or nothing for a closed session with nothing new.
struct SessionStatusLabel: View {
    let state: SessionState
    let isUnseenFinish: Bool

    var body: some View {
        Group {
            switch state {
            case .waitingOnPerson:
                Label("Needs You", systemImage: "hand.raised.fill").foregroundStyle(.orange)
            case .running:
                Label("Working", systemImage: "ellipsis.circle").foregroundStyle(.blue)
            case .heldByTerminal:
                Label("In Terminal", systemImage: "terminal").foregroundStyle(.secondary)
            case .idle, .closed, .unknown:
                if isUnseenFinish {
                    Label("Finished", systemImage: "checkmark.circle.fill").foregroundStyle(.green)
                } else if state == .idle {
                    Label("Open", systemImage: "circle").foregroundStyle(.secondary)
                }
            }
        }
        .font(.caption)
        .labelStyle(.titleAndIcon)
    }
}
