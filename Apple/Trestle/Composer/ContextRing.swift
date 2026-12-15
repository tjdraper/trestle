import SwiftUI
import TrestleKit

/// How full the session's context window is, as a small ring, with the numbers in its help tag.
struct ContextRing: View {
    let usage: ContextUsage

    var body: some View {
        ZStack {
            Circle().stroke(.quaternary, lineWidth: 2.5)
            Circle()
                .trim(from: 0, to: fraction)
                .stroke(
                    nearlyFull ? AnyShapeStyle(.orange) : AnyShapeStyle(.secondary),
                    style: StrokeStyle(lineWidth: 2.5, lineCap: .round)
                )
                .rotationEffect(.degrees(-90))
        }
        .frame(width: 13, height: 13)
        .padding(4)
        .contentShape(.rect)
        .help(summary)
        .accessibilityElement()
        .accessibilityLabel("Context")
        .accessibilityValue(summary)
    }

    private var fraction: Double {
        guard usage.size > 0 else { return 0 }
        return min(Double(usage.used) / Double(usage.size), 1)
    }

    private var nearlyFull: Bool { fraction >= 0.9 }

    private var summary: String {
        let percent = fraction.formatted(.percent.precision(.fractionLength(0)))
        let tokens = "\(usage.used.formatted()) of \(usage.size.formatted()) tokens of context used (\(percent))"
        guard let cost = usage.cost else { return tokens }
        return "\(tokens)\nCost so far: \(cost.amount.formatted(.currency(code: cost.currency)))"
    }
}
