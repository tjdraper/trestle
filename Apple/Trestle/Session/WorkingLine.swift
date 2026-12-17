import SwiftUI
import TrestleKit

/// "Working" with a spinner, just above the composer while a turn runs, where a person typing or
/// reading the end of the transcript sees it. The toolbar's spinner is small and among other
/// buttons. While the turn waits on a person, the bar above shows what it waits on instead.
struct WorkingLine: View {
    let state: SessionState
    let width: TranscriptWidth
    /// When the turn started, by the runner's clock, so every device shows the same time. A runner
    /// older than this sends none, and the line shows no time.
    let since: Date?

    var body: some View {
        Group {
            if state == .running {
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    TimelineView(.periodic(from: .now, by: 1)) { context in
                        Text(label(now: context.date))
                            .font(.callout)
                            .foregroundStyle(.secondary)
                            .monospacedDigit()
                    }
                    Spacer()
                }
                .padding(.vertical, 6)
                .transcriptColumn(width)
                .transition(.opacity)
                .accessibilityElement(children: .combine)
            }
        }
        .animation(.easeOut(duration: 0.2), value: state == .running)
    }

    private func label(now: Date) -> String {
        guard let since else { return "Working…" }
        // This device's clock can be a little behind the runner's.
        let seconds = max(0, Int(now.timeIntervalSince(since)))
        return "Working… \(Duration.seconds(seconds).formatted(.time(pattern: .minuteSecond)))"
    }
}
