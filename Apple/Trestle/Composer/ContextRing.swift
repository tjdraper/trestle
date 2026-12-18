import SwiftUI
import TrestleKit

/// How full the session's context window is, as a small ring. Hovering shows the percentage, and
/// clicking opens the numbers, with the session's command to compact its context.
struct ContextRing: View {
    let usage: ContextUsage
    /// Off on a subscription, whose cost the harness works out at API prices, which isn't what the
    /// subscription pays.
    let showsCost: Bool
    /// The session's command names, so Compact shows only when the harness offers it.
    let commands: Set<String>
    let isHeld: Bool
    let run: (String) -> Void
    @State private var isShowingDetails = false
    @State private var isHovering = false
    @State private var isShowingTip = false

    var body: some View {
        Button {
            isShowingTip = false
            isShowingDetails.toggle()
        } label: {
            ZStack {
                Circle().stroke(.quaternary, lineWidth: 2.5)
                Circle()
                    .trim(from: 0, to: fullness.fraction)
                    .stroke(fullness.color, style: StrokeStyle(lineWidth: 2.5, lineCap: .round))
                    .rotationEffect(.degrees(-90))
            }
            .frame(width: 13, height: 13)
            .padding(4)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .onHover { isHovering = $0 }
        .task(id: isHovering) {
            guard isHovering else {
                isShowingTip = false
                return
            }
            try? await Task.sleep(for: .milliseconds(400))
            if !Task.isCancelled, !isShowingDetails { isShowingTip = true }
        }
        #if os(macOS)
        .background(FloatingTip(text: isShowingTip ? tip : nil))
        #else
        .overlay(alignment: .top) {
            // A line of no height at the ring's top, so the tip sits above it without taking room.
            Color.clear.frame(height: 0).overlay(alignment: .bottom) {
                if isShowingTip {
                    ContextTip(text: tip).fixedSize().padding(.bottom, 8).transition(.opacity)
                }
            }
        }
        .animation(.easeOut(duration: 0.12), value: isShowingTip)
        #endif
        .popover(isPresented: $isShowingDetails, arrowEdge: Self.arrowEdge) {
            ContextDetails(usage: usage, showsCost: showsCost, fullness: fullness, commands: isHeld ? [] : commands) { command in
                isShowingDetails = false
                run(command)
            }
            .presentationCompactAdaptation(.popover)
        }
        .accessibilityLabel("Context")
        .accessibilityValue("\(fullness.percent) used")
    }

    private var fullness: ContextFullness { ContextFullness(usage) }

    #if os(macOS)
    private static let arrowEdge = Edge.top
    #else
    /// Above the ring, which sits near the bottom of the screen.
    private static let arrowEdge = Edge.bottom
    #endif

    private var tip: String { "Context: \(fullness.percent) used" }
}

/// The context's share used, and the color that warns as it fills.
struct ContextFullness {
    let fraction: Double

    init(_ usage: ContextUsage) {
        fraction = usage.size > 0 ? min(Double(usage.used) / Double(usage.size), 1) : 0
    }

    var percent: String { fraction.formatted(.percent.precision(.fractionLength(0))) }

    var color: Color {
        switch fraction {
        case ..<0.6: .green
        case ..<0.85: .yellow
        default: .red
        }
    }
}

struct ContextTip: View {
    let text: String

    var body: some View {
        Text(text)
            .font(.callout)
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(.regularMaterial, in: .rect(cornerRadius: 8))
            .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(.separator))
            .shadow(color: .black.opacity(0.12), radius: 4, y: 2)
            .allowsHitTesting(false)
    }
}

private struct ContextDetails: View {
    let usage: ContextUsage
    let showsCost: Bool
    let fullness: ContextFullness
    let commands: Set<String>
    let run: (String) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .firstTextBaseline) {
                Text("Context Window")
                    .textCase(.uppercase)
                    .font(.caption.weight(.semibold))
                    .tracking(0.6)
                    .foregroundStyle(.secondary)
                Spacer(minLength: 16)
                Text("\(compact(usage.used)) / \(compact(usage.size)) · \(fullness.percent)")
                    .monospacedDigit()
            }
            bar
            if showsCost, let cost = usage.cost {
                Text("Cost so far: \(cost.amount.formatted(.currency(code: cost.currency)))")
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
            if commands.contains("compact") {
                HStack {
                    Spacer()
                    Button("Compact") { run("compact") }
                }
            }
        }
        .padding(16)
        .frame(width: 320)
        // An iPad's popover otherwise takes its greatest height, and centers the numbers off its top.
        .fixedSize(horizontal: false, vertical: true)
    }

    private var bar: some View {
        Capsule()
            .fill(.quaternary)
            .frame(height: 6)
            .overlay(alignment: .leading) {
                GeometryReader { geometry in
                    Capsule()
                        .fill(fullness.color)
                        .frame(width: geometry.size.width * fullness.fraction)
                }
            }
    }

    private func compact(_ tokens: Int) -> String {
        tokens.formatted(.number.notation(.compactName).precision(.fractionLength(0 ... 1)))
    }
}
