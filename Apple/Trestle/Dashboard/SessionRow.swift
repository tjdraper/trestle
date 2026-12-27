import SwiftUI
import TrestleKit

/// A session in the dashboard: its title, where it runs, or the words a search matched, and its
/// state.
struct SessionRow: View {
    let item: SessionItem
    var snippet: [SearchHit.Part]?
    /// Set while the title is being edited, to end editing.
    var onRename: ((String?) -> Void)?
    /// Answers what the session waits on without opening it.
    var onAnswer: (() -> Void)?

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
                if let onAnswer, item.status == .needsYou {
                    Button("Answer", action: onAnswer)
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                        .tint(.orange)
                } else {
                    SessionStatusLabel(status: item.status)
                }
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
        [item.link.name, item.project?.name ?? item.summary.cwd, item.summary.importedFrom.map { "Imported from \($0)" }]
            .compactMap(\.self).filter { !$0.isEmpty }.joined(separator: " · ")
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
