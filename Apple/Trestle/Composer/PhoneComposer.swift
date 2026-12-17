#if os(iOS)
import SwiftUI
import TrestleKit

/// The composer on iPhone, out of the transcript's way until it's wanted: a pill of glass over the
/// transcript's foot with the context, +, and the start of an unsent prompt, which opens the
/// composer on a glass panel with the keyboard. A swipe down the panel, or hiding the keyboard,
/// puts it back, and its corner button grows it to the top of the screen and back.
struct PhoneComposer: View {
    let link: RunnerLink
    let follower: SessionFollower
    @Binding var text: String
    @Binding var attachments: [PromptAttachment]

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

    private var pill: some View {
        HStack(spacing: 10) {
            if let usage = follower.info.usage {
                ContextRing(usage: usage, commands: [], isHeld: false) { _ in
                    // With no commands, the pill's ring offers none to run; the open panel's does.
                }
            }
            AttachButton { attachments += $0 }
            Button(action: open) {
                Text(pillText)
                    .lineLimit(1)
                    .foregroundStyle(text.isEmpty ? .secondary : .primary)
                    .frame(maxWidth: .infinity, minHeight: 36, alignment: .leading)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(text.isEmpty ? "Message the agent" : "Continue the message")
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
        .glassEffect(.regular.interactive(), in: .capsule)
    }

    /// The prompt's first line when one is waiting, so it isn't forgotten behind the pill.
    private var pillText: String {
        let first = text.split(separator: "\n", omittingEmptySubsequences: true).first.map(String.init)
        if let first { return attachments.isEmpty ? first : "\(first) · \(attachments.count) attached" }
        return attachments.isEmpty ? "Message the agent" : "\(attachments.count) attached"
    }

    private var panel: some View {
        VStack(spacing: 0) {
            ZStack {
                Capsule()
                    .fill(.secondary)
                    .frame(width: 36, height: 5)
                    .padding(.top, 8)
                    .accessibilityHidden(true)
                HStack {
                    Spacer()
                    Button(isExpanded ? "Make Smaller" : "Fill Screen",
                           systemImage: isExpanded ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right") {
                        isExpanded.toggle()
                    }
                    .labelStyle(.iconOnly)
                    .buttonStyle(.borderless)
                    .foregroundStyle(.secondary)
                    .frame(width: 44, height: 36)
                }
            }
            .frame(height: 36)
            .contentShape(.rect)
            // On the grabber's strip alone, so it doesn't take a drag meant for the text.
            .gesture(swipeDown)
            Composer(
                link: link, target: .session(follower), width: .full, text: $text, attachments: $attachments,
                panel: ComposerPanel(hideKeyboard: close, sent: close)
            )
            .environment(\.composerFillsHeight, isExpanded)
        }
        .frame(maxWidth: .infinity)
        // All the room above the keyboard, which the text takes whatever the controls leave.
        .frame(maxHeight: isExpanded ? .infinity : nil, alignment: .top)
        .glassEffect(.regular, in: .rect(cornerRadius: 26))
        .offset(y: drag)
    }

    private var swipeDown: some Gesture {
        DragGesture(minimumDistance: 12)
            .onChanged { value in drag = max(0, value.translation.height) }
            .onEnded { value in
                if value.translation.height > 80 || value.predictedEndTranslation.height > 200 {
                    close()
                }
                withAnimation(.snappy) { drag = 0 }
            }
    }

    private func open() {
        isOpen = true
    }

    private func close() {
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
        isExpanded = false
        isOpen = false
    }
}
#endif
