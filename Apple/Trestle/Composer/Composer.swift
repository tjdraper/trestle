import SwiftUI
import TrestleKit

/// The prompt box under a session's transcript, as wide as the conversation: the text, then a row
/// with the session's mode, context, model, effort, and send, and where the session runs below it.
/// On the Mac the text is a Markdown editor. iPad and iPhone keep a plain field until F2. A prompt
/// that fails stays in the box to send again.
struct Composer: View {
    /// What the composer sends to.
    enum Target {
        case session(SessionFollower)
        /// A draft tab's session, which the first send starts.
        case draft(SessionDraft)
    }

    let link: RunnerLink
    let target: Target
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
    /// The suggestion showing when a prompt was sent, hidden until the harness predicts the next
    /// one. Typing only hides a suggestion until the box is empty again.
    @State private var dismissedSuggestion: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            VStack(alignment: .leading, spacing: 8) {
                #if os(macOS)
                if !attachments.isEmpty {
                    AttachmentChips(attachments: attachments) { removed in attachments.removeAll { $0 === removed } }
                        .padding(.bottom, 4)
                }
                #endif
                editor
                controls
            }
            .padding(.leading, 16)
            .padding(.trailing, 8)
            .padding(.top, 14)
            .padding(.bottom, 8)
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
            if let setAsideNote { SendingInsteadNote(text: setAsideNote) }
            ComposerFooter(runner: link.name, follower: follower)
            if let failure {
                Text(failure).font(.callout).foregroundStyle(.red)
            }
        }
        .transcriptColumn(width)
        .padding(.top, 4)
        .padding(.bottom, 10)
        .background(TranscriptBackground.color)
        .focusedSceneValueInFront(\.stopTurn, isTurnRunning ? TurnStop(stop: stopTurn) : nil)
        .onChange(of: trigger) { _, trigger in completer.triggerChanged(trigger) }
        .task(id: trigger?.kind == .mention ? trigger?.query : nil) {
            await completer.searchFiles(for: trigger, in: cwd, on: link.connection)
        }
    }

    @ViewBuilder private var editor: some View {
        #if os(macOS)
        MarkdownEditor(
            text: $text, fontSize: CGFloat(textSize), mentions: completer.mentions, isEditable: !isHeld, minLines: 2,
            proxy: completer.proxy,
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

    /// Tab or → fills in the suggestion without sending it.
    private func handle(_ key: MarkdownEditor.Key, suggestion: String) -> Bool {
        guard key == .tab || key == .rightArrow else { return false }
        completer.proxy.replace(NSRange(location: 0, length: 0), with: suggestion)
        return true
    }
    #endif

    private var controls: some View {
        HStack(spacing: 2) {
            #if os(macOS)
            AttachButton { attachments += $0 }.disabled(isHeld)
            #endif
            SessionPickers(part: .mode, options: options, oversight: line?.oversight, choose: choose)
            if let usage = info.usage {
                ContextRing(usage: usage, commands: Set(commands.map(\.name)), isHeld: isHeld, run: run(command:))
            }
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

    private var sendButton: some View {
        SendButton(
            stops: isTurnRunning && text.isEmpty && attachments.isEmpty, canSend: canSend,
            setsAside: setAsideNote != nil, help: setAsideNote ?? sendHelp, send: { send() }, stop: stopTurn
        )
    }

    private var setAsideNote: String? {
        SendingInsteadNote.text(for: follower?.waiting ?? [], canSteer: line?.canSteer == true)
    }

    private var sendHelp: String {
        switch (isTurnRunning, line) {
        case (false, _): "Send the prompt (Return)"
        case (true, let line?) where line.canSteer:
            "Send it now, and \(line.name) reads it at its next step (Return), or stop the turn and send (⌥Return)"
        case (true, _): "Send after the turn ends (Return), or stop it and send (⌥Return)"
        }
    }

    /// The prompt the harness predicts next, shown in the empty box until it's dismissed.
    private var suggestion: String? {
        guard text.isEmpty, attachments.isEmpty, !isHeld, let suggestion = info.suggestion,
              suggestion != dismissedSuggestion else { return nil }
        return suggestion
    }

    private var trigger: CompletionTrigger? { completer.trigger(in: text) }

    /// The session's commands once it has sent them, and until then the ones its line last offered.
    private var commands: [SessionCommand] {
        info.commands.isEmpty ? line?.offered?.commands ?? [] : info.commands
    }

    private var completions: [CompletionItem]? { completer.items(in: text, commands: commands) }

    private var commandHint: String? { PromptCompleter.commandHint(in: text, commands: commands) }

    private var follower: SessionFollower? { target.follower }

    private var draft: SessionDraft? { target.draft }

    /// A draft's info is empty, so it shows what the line last offered.
    private var info: SessionInfo { follower?.info ?? SessionInfo() }

    private var cwd: String? { follower?.summary?.cwd ?? draft?.cwd }

    private var line: Line? {
        let lineId = follower?.summary?.lineId ?? draft?.lineId
        return link.lines.first { $0.lineId == lineId }
    }

    /// The session's own options once it's open in its line, and until then what the line last
    /// offered, with the changes held for the first send.
    private var options: SessionOptions {
        let own = info.options
        return (own.isEmpty ? line?.offered?.options ?? own : own).applying(held)
    }

    private var isHeld: Bool { follower?.state == .heldByTerminal }

    private var isTurnRunning: Bool { follower?.state == .running || follower?.state == .waitingOnPerson }

    private var placeholder: String {
        isHeld ? "A terminal has this session open" : "Message the agent"
    }

    private var canSend: Bool {
        let hasPrompt = !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !attachments.isEmpty
        return !isHeld && !isSending && draft?.canStart != false && hasPrompt
    }

    private func choose(_ change: OptionChange) {
        guard let follower, follower.isOpenInLine else {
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
        guard let follower else { return }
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
        let sending = attachments
        submit(prompt, attachments: sending, stoppingTurn: stoppingTurn, settingAside: follower?.waiting ?? []) {
            attachments.removeAll { attachment in sending.contains { $0 === attachment } }
            if text.trimmingCharacters(in: .whitespacesAndNewlines) == prompt {
                text = ""
                completer.sent()
            }
        }
    }

    /// Sends a slash command on its own, leaving whatever is in the box where it is.
    private func run(command: String) {
        guard !isHeld, !isSending else { return }
        submit("/\(command)", attachments: [])
    }

    private func submit(
        _ prompt: String, attachments sending: [PromptAttachment], stoppingTurn: Bool = false,
        settingAside waiting: [SessionFollower.Waiting] = [], sent: (() -> Void)? = nil
    ) {
        // A person sent it, so a settings command in it carries their say-so (spec §5).
        let byPerson = line?.needsPerson(toSend: prompt) ?? false
        let changes = held
        dismissedSuggestion = info.suggestion
        let content = prompt.isEmpty ? [] : MentionedPrompt.blocks(prompt, mentions: completer.mentions, folder: cwd ?? "")
        isSending = true
        failure = nil
        Task {
            defer { isSending = false }
            do {
                let follower = try await target.session(on: link)
                if stoppingTurn { try await link.stopTurn(follower) }
                try await link.send(content, attachments: sending, byPerson: byPerson, applying: changes, to: follower)
                if !waiting.isEmpty { await link.setAside(waiting, for: follower) }
                draft?.sent(on: link)
                held.removeAll { changes.contains($0) }
                sent?()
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

extension Composer.Target {
    var follower: SessionFollower? {
        if case .session(let follower) = self { follower } else { nil }
    }

    var draft: SessionDraft? {
        if case .draft(let draft) = self { draft } else { nil }
    }

    /// The session to send to, which a draft starts on its first send.
    func session(on link: RunnerLink) async throws -> SessionFollower {
        switch self {
        case .session(let follower): follower
        case .draft(let draft): try await draft.session(on: link)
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

/// Where the session runs, and how many prompts wait for the turn to end. A draft shows where
/// it will run above the box instead, where it's chosen.
private struct ComposerFooter: View {
    let runner: String
    let follower: SessionFollower?

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            if let follower { SessionPlace(runner: runner, path: follower.summary?.cwd ?? "") }
            Spacer()
            if let queued = follower?.queued, queued > 0 {
                Text(queued == 1 ? "1 prompt waits for the turn to end" : "\(queued) prompts wait for the turn to end")
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.horizontal, 4)
    }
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
            .lineLimit(2 ... 8)
            .focused($isFocused)
            .onSubmit(send)
            .disabled(isHeld)
            .onAppear { isFocused = true }
    }
}
#endif
