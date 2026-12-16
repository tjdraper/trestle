import SwiftUI
import TrestleKit

/// The prompt box under a session's transcript, as wide as the conversation: the text, then a row
/// with the session's mode, context, model, effort, and send, and where the session runs below it.
/// On the Mac the text is a Markdown editor. iPad and iPhone keep a plain field until F2. A prompt
/// that fails stays in the box to send again.
struct Composer: View {
    let link: RunnerLink
    let follower: SessionFollower
    let width: TranscriptWidth
    /// Held by the tab, since a file dropped anywhere on it attaches.
    @Binding var attachments: [PromptAttachment]
    @AppStorage(TranscriptTextSize.key) private var textSize = TranscriptTextSize.standard
    @State private var text = ""
    @State private var isSending = false
    @State private var failure: String?
    /// Changes chosen while the session isn't open in its line, which the first send applies.
    @State private var held: [OptionChange] = []
    @State private var completer = PromptCompleter()
    /// The suggestion a person dismissed by typing or Escape, which stays hidden until the next.
    @State private var dismissedSuggestion: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            VStack(alignment: .leading, spacing: 4) {
                #if os(macOS)
                if !attachments.isEmpty {
                    AttachmentChips(attachments: attachments) { removed in attachments.removeAll { $0 === removed } }
                        .padding(.bottom, 4)
                }
                #endif
                editor
                controls
            }
            .padding(.leading, 12)
            .padding(.trailing, 6)
            .padding(.top, 10)
            .padding(.bottom, 4)
            .background(TranscriptBackground.color, in: .rect(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(.separator))
            .shadow(color: .black.opacity(0.06), radius: 3, y: 1)
            .overlay(alignment: .top) {
                // A line of no height at the box's top, so the list grows upward over the transcript.
                Color.clear.frame(height: 0).overlay(alignment: .bottom) {
                    if let completions {
                        CompletionList(items: completions, selected: completer.selected) { completer.complete($0, in: text) }
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(.bottom, 6)
                    }
                }
            }
            below
            if let failure {
                Text(failure).font(.callout).foregroundStyle(.red)
            }
        }
        .transcriptColumn(width)
        .padding(.top, 4)
        .padding(.bottom, 10)
        .background(TranscriptBackground.color)
        .focusedSceneValue(\.stopTurn, isTurnRunning ? TurnStop(stop: stopTurn) : nil)
        .onChange(of: trigger) { _, trigger in completer.triggerChanged(trigger) }
        .onChange(of: text.isEmpty) { _, isEmpty in
            if !isEmpty { dismissedSuggestion = follower.info.suggestion }
        }
        .task(id: trigger?.kind == .mention ? trigger?.query : nil) {
            await completer.searchFiles(for: trigger, in: follower.summary?.cwd, on: link.connection)
        }
    }

    /// Where the session runs, and how many prompts wait for the turn to end.
    private var below: some View {
        HStack(alignment: .firstTextBaseline) {
            SessionPlace(runner: link.name, path: follower.summary?.cwd ?? "")
            Spacer()
            if follower.queued > 0 {
                Text(follower.queued == 1 ? "1 prompt waits for the turn to end" : "\(follower.queued) prompts wait for the turn to end")
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.horizontal, 4)
    }

    @ViewBuilder private var editor: some View {
        #if os(macOS)
        MarkdownEditor(
            text: $text, fontSize: CGFloat(textSize), mentions: completer.mentions, isEditable: !isHeld, proxy: completer.proxy,
            onCaret: { completer.caret = $0 }, onAttach: { attachments += $0 }, onKey: handle
        )
        .overlay(alignment: .topLeading) {
            PromptPlaceholder(
                text: text, placeholder: placeholder, suggestion: suggestion, commandHint: commandHint, textSize: textSize
            )
        }
        .padding(.trailing, 6)
        #else
        PlainPromptField(text: $text, placeholder: placeholder, textSize: textSize, isHeld: isHeld) { send() }
        #endif
    }

    #if os(macOS)
    private func handle(_ key: MarkdownEditor.Key) -> Bool {
        if let completions { return completer.handle(key, in: completions, text: text) }
        if let suggestion, handle(key, suggestion: suggestion) { return true }
        switch key {
        case .send:
            send()
            return true
        case .optionReturn:
            guard isTurnRunning, canSend else { return false }
            send(stoppingTurn: true)
            return true
        case .escape:
            guard isTurnRunning, text.isEmpty else { return false }
            stopTurn()
            return true
        case .upArrow, .downArrow, .rightArrow, .tab:
            return false
        }
    }

    /// Tab or → fills in the suggestion without sending it, and Escape dismisses it.
    private func handle(_ key: MarkdownEditor.Key, suggestion: String) -> Bool {
        switch key {
        case .tab, .rightArrow:
            completer.proxy.replace(NSRange(location: 0, length: 0), with: suggestion)
        case .escape:
            dismissedSuggestion = suggestion
        default:
            return false
        }
        return true
    }
    #endif

    private var controls: some View {
        HStack(spacing: 2) {
            #if os(macOS)
            AttachButton { attachments += $0 }.disabled(isHeld)
            #endif
            SessionPickers(part: .mode, options: options, oversight: line?.oversight, choose: choose)
            if let usage = follower.info.usage { ContextRing(usage: usage) }
            Spacer(minLength: 8)
            SessionPickers(part: .modelAndEffort, options: options, oversight: line?.oversight, choose: choose)
            #if os(macOS)
            Button("Dictate", systemImage: "mic") {
                NSApp.sendAction(Selector(("startDictation:")), to: nil, from: nil)
            }
            .labelStyle(.iconOnly)
            .buttonStyle(.borderless)
            .foregroundStyle(.secondary)
            .padding(.horizontal, 4)
            .disabled(isHeld)
            .help("Dictate")
            #endif
            sendButton
        }
        .font(.callout)
        .controlSize(.small)
    }

    @ViewBuilder private var sendButton: some View {
        if isTurnRunning && text.isEmpty && attachments.isEmpty {
            Button("Stop", systemImage: "stop.circle.fill", action: stopTurn)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .font(.title2)
                .help("Stop the turn (⌘.)")
        } else {
            Button("Send", systemImage: "arrow.up.circle.fill") { send() }
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .font(.title2)
                .disabled(!canSend)
                .help(isTurnRunning ? "Send after the turn ends (Return), or stop it and send (⌥Return)" : "Send the prompt (Return)")
        }
    }

    /// The prompt the harness predicts next, shown in the empty box until it's dismissed.
    private var suggestion: String? {
        guard text.isEmpty, attachments.isEmpty, !isHeld, let suggestion = follower.info.suggestion,
              suggestion != dismissedSuggestion else { return nil }
        return suggestion
    }

    private var trigger: CompletionTrigger? { completer.trigger(in: text) }

    /// The session's commands once it has sent them, and until then the ones its line last offered.
    private var commands: [SessionCommand] {
        follower.info.commands.isEmpty ? line?.offered?.commands ?? [] : follower.info.commands
    }

    private var completions: [CompletionItem]? { completer.items(in: text, commands: commands) }

    private var commandHint: String? { PromptCompleter.commandHint(in: text, commands: commands) }

    private var line: Line? { link.lines.first { $0.lineId == follower.summary?.lineId } }

    /// The session's own options once it's open in its line, and until then what the line last
    /// offered, with the changes held for the first send.
    private var options: SessionOptions {
        let own = follower.info.options
        return (own.isEmpty ? line?.offered?.options ?? own : own).applying(held)
    }

    private var isHeld: Bool { follower.state == .heldByTerminal }

    private var isTurnRunning: Bool { follower.state == .running || follower.state == .waitingOnPerson }

    private var placeholder: String {
        isHeld ? "A terminal has this session open" : "Message the agent"
    }

    private var canSend: Bool {
        !isHeld && !isSending && (!text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !attachments.isEmpty)
    }

    private func choose(_ change: OptionChange) {
        guard follower.isOpenInLine else {
            held.removeAll { $0.target == change.target }
            held.append(change)
            return
        }
        failure = nil
        Task {
            do {
                try await link.change(change, on: follower)
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }

    private func stopTurn() {
        Task {
            do {
                try await link.stopTurn(follower)
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }

    private func send(stoppingTurn: Bool = false) {
        guard canSend else { return }
        let prompt = text.trimmingCharacters(in: .whitespacesAndNewlines)
        // A person typed and sent it, so a settings command in it carries their say-so (spec §5).
        let byPerson = line?.needsPerson(toSend: prompt) ?? false
        let changes = held
        let folder = follower.summary?.cwd ?? ""
        let content = prompt.isEmpty ? [] : MentionedPrompt.blocks(prompt, mentions: completer.mentions, folder: folder)
        let sending = attachments
        isSending = true
        failure = nil
        Task {
            defer { isSending = false }
            do {
                if stoppingTurn { try await link.stopTurn(follower) }
                try await link.send(content, attachments: sending, byPerson: byPerson, applying: changes, to: follower)
                held.removeAll { changes.contains($0) }
                attachments.removeAll { attachment in sending.contains { $0 === attachment } }
                if text.trimmingCharacters(in: .whitespacesAndNewlines) == prompt {
                    text = ""
                    completer.sent()
                }
            } catch let error as ProtocolError where error.code == ProtocolError.loginRequired {
                // The bar offers the login, and the prompt stays here to send again.
                return
            } catch {
                // A refused attachment shows why in its chip.
                if !sending.contains(where: { $0.failure != nil }) { failure = FailureText.describe(error) }
            }
        }
    }
}

/// Stops the turn under way in the key window's session, for the Session menu's Stop Turn.
struct TurnStop {
    let stop: () -> Void
}

extension FocusedValues {
    @Entry var stopTurn: TurnStop?
}

#if !os(macOS)
/// E4's field, until F2 brings the Markdown editor to iPad and iPhone.
private struct PlainPromptField: View {
    @Binding var text: String
    let placeholder: String
    let textSize: Int
    let isHeld: Bool
    let send: () -> Void
    @FocusState private var isFocused: Bool

    var body: some View {
        TextField(placeholder, text: $text, axis: .vertical)
            .textFieldStyle(.plain)
            .font(.system(size: CGFloat(textSize)))
            .lineLimit(1 ... 8)
            .focused($isFocused)
            .onSubmit(send)
            .disabled(isHeld)
            .onAppear { isFocused = true }
    }
}
#endif
