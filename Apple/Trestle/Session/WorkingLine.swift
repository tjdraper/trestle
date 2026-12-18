import SwiftUI
import TrestleKit

/// "Working" with a spinner, just above the composer while a turn runs, where a person typing or
/// reading the end of the transcript sees it. The toolbar's spinner is small and among other
/// buttons. While the turn waits on a person, the bar above shows what it waits on instead.
///
/// Between turns, it says when the agent will go on by itself: while something it started in the
/// background runs, and while it works on a turn it started when that finished.
struct WorkingLine: View {
    let state: SessionState
    let work: [BackgroundWork]
    let width: TranscriptWidth
    /// When the turn started, by the runner's clock, so every device shows the same time. A runner
    /// older than this sends none, and the line shows no time.
    let since: Date?

    private enum Shown: Equatable {
        case hidden, turn, ownTurn, waiting
    }

    private var shown: Shown {
        if state == .running { return .turn }
        guard state == .idle, !work.isEmpty else { return .hidden }
        return work.contains(where: \.isOwnTurn) ? .ownTurn : .waiting
    }

    var body: some View {
        Group {
            if shown != .hidden {
                HStack(spacing: 8) {
                    if shown == .waiting {
                        Image(systemName: "hourglass")
                            .foregroundStyle(.secondary)
                            .frame(width: 16)
                    } else {
                        ProgressView().controlSize(.small)
                    }
                    TimelineView(.periodic(from: .now, by: 1)) { context in
                        Text(label(now: context.date))
                            .font(.callout)
                            .foregroundStyle(.secondary)
                            .monospacedDigit()
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                    Spacer()
                }
                .padding(.vertical, 6)
                .transcriptColumn(width)
                .transition(.opacity)
                .accessibilityElement(children: .combine)
                .help(shown == .waiting ? work.map(\.name).joined(separator: "\n") : "")
            }
        }
        .animation(.easeOut(duration: 0.2), value: shown)
    }

    private func label(now: Date) -> String {
        switch shown {
        case .ownTurn:
            return "Working on its own…"
        case .waiting:
            let what = work.count == 1 ? "\u{201C}\(work[0].name)\u{201D}" : "\(work.count) background tasks"
            return "Waiting on \(what), and continues when it\u{2019}s done"
        case .turn, .hidden:
            guard let since else { return "Working…" }
            // This device's clock can be a little behind the runner's.
            let seconds = max(0, Int(now.timeIntervalSince(since)))
            return "Working… \(Duration.seconds(seconds).formatted(.time(pattern: .minuteSecond)))"
        }
    }
}
