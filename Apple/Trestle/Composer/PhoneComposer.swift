#if os(iOS)
import SwiftUI
import TrestleKit

/// The composer on iPhone, out of the transcript's way until it's wanted: a pill of glass over the
/// transcript's foot with +, the start of an unsent prompt, and the context, which opens the
/// composer on a glass panel with the keyboard. A swipe down the panel or the transcript puts it
/// back, as sending does, and its corner button grows it to the top of the screen and back.
struct PhoneComposer: View {
    let link: RunnerLink
    let target: Composer.Target
    let prompt: PromptDraft
    var onSend: (() -> Void)?

    @State private var isOpen = false
    @State private var isExpanded = false
    @State private var drag: CGFloat = 0

    var body: some View {
        Group {
            if isOpen {
                panel.transition(.move(edge: .bottom).combined(with: .opacity))
            } else {
                pill.transition(.opacity)
            }
        }
        .padding(.horizontal, 12)
        .padding(.bottom, 6)
        .animation(.snappy(duration: 0.3), value: isOpen)
        .animation(.snappy(duration: 0.3), value: isExpanded)
    }

    private var showsCost: Bool {
        let lineId = target.follower?.summary?.lineId
        return link.lines.first { $0.lineId == lineId }?.login?.isSubscription != true
    }

    private var pill: some View {
        HStack(spacing: 10) {
            AttachButton { prompt.attachments += $0 }
            Button { isOpen = true } label: {
                Text(pillText)
                    .lineLimit(1)
                    .foregroundStyle(prompt.text.isEmpty ? .secondary : .primary)
                    .frame(maxWidth: .infinity, minHeight: 36, alignment: .leading)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(prompt.text.isEmpty ? "Message the agent" : "Continue the message")
            if let usage = target.follower?.info.usage {
                ContextRing(usage: usage, showsCost: showsCost, commands: [], isHeld: false) { _ in
                    // With no commands, the pill's ring offers none to run; the open panel's does.
                }
                .padding(.trailing, 6)
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
        .glassEffect(.regular.interactive(), in: .capsule)
    }

    /// The prompt's first line when one is waiting, so it isn't forgotten behind the pill.
    private var pillText: String {
        let first = prompt.text.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true).first.map(String.init)
        if let first { return prompt.attachments.isEmpty ? first : "\(first) · \(prompt.attachments.count) attached" }
        return prompt.attachments.isEmpty ? "Message the agent" : "\(prompt.attachments.count) attached"
    }

    private var panel: some View {
        VStack(spacing: 0) {
            Capsule()
                .fill(.secondary)
                .frame(width: 36, height: 5)
                .padding(.top, 8)
                .frame(maxWidth: .infinity)
                .accessibilityHidden(true)
            Composer(
                link: link, target: target, width: .full, prompt: prompt, panel: hooks, onSend: onSend
            )
            .environment(\.composerFillsHeight, isExpanded)
            .layoutPriority(isExpanded ? -1 : 0)
        }
        .frame(maxHeight: isExpanded ? .infinity : nil, alignment: .top)
        .overlay(alignment: .topTrailing) { expandButton }
        // Behind everything, for a swipe that starts between the controls.
        .background { Color.clear.swipesDown(hooks) }
        .glassEffect(.regular, in: .rect(cornerRadius: 26))
        .offset(y: drag)
    }

    private var expandButton: some View {
        Button(isExpanded ? "Make Smaller" : "Fill Screen",
               systemImage: isExpanded ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right") {
            isExpanded.toggle()
        }
        .labelStyle(.iconOnly)
        .font(.system(size: 15))
        .buttonStyle(.borderless)
        .foregroundStyle(.secondary)
        .frame(width: 48, height: 36)
        .contentShape(.rect)
    }

    private var hooks: ComposerPanel {
        ComposerPanel(
            isExpanded: isExpanded, close: close,
            swiped: { drag = max(0, $0) },
            swipeEnded: { distance, predicted in
                if distance > 80 || predicted > 200 { close() }
                withAnimation(.snappy) { drag = 0 }
            }
        )
    }

    private func close() {
        guard isOpen else { return }
        isOpen = false
        isExpanded = false
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
    }
}

/// Content the whole height of an iPhone's screen, with what floats over its foot, such as the
/// composer, never taller than the screen.
struct PhoneFloatingFoot<Content: View, Foot: View>: View {
    /// Given how much of its foot is covered.
    @ViewBuilder let content: (CGFloat) -> Content
    @ViewBuilder let foot: Foot
    @State private var footHeight: CGFloat = 0

    var body: some View {
        // Exactly the room it's offered, whatever is in it. The keyboard's reader measures this view,
        // and the composer's height comes from that, so a foot that could make it taller would never
        // stop growing.
        GeometryReader { proxy in
            ZStack(alignment: .bottom) {
                content(footHeight)
                    .frame(width: proxy.size.width, height: proxy.size.height)
                foot
                    // Its own height, not the frame's around it, which is as tall as the screen.
                    .onGeometryChange(for: CGFloat.self, of: \.size.height) { footHeight = $0 }
                    .frame(maxHeight: proxy.size.height, alignment: .bottom)
            }
            .frame(width: proxy.size.width, height: proxy.size.height, alignment: .bottom)
        }
    }
}
#endif
