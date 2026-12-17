import SwiftUI
import TrestleKit

/// "Working" with a spinner, just above the composer while a turn runs, where a person typing or
/// reading the end of the transcript sees it. The toolbar's spinner is small and among other
/// buttons. While the turn waits on a person, the bar above shows what it waits on instead.
struct WorkingLine: View {
    let state: SessionState
    let width: TranscriptWidth
    /// When this window saw the turn start, for how long it has run. A turn already under way when
    /// the session opened shows no time, since its start isn't known.
    @State private var since: Date?
    @State private var sawStart = false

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
        .onChange(of: state, initial: true) {
            if state == .running {
                if since == nil { since = .now }
            } else if state != .waitingOnPerson, state != .unknown {
                // Not in a turn, so the next one's start is seen.
                since = nil
                sawStart = true
            }
        }
    }

    private func label(now: Date) -> String {
        guard sawStart, let since else { return "Working…" }
        let seconds = Int(now.timeIntervalSince(since))
        return "Working… \(Duration.seconds(seconds).formatted(.time(pattern: .minuteSecond)))"
    }
}
