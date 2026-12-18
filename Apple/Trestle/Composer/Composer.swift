import SwiftUI
import TrestleKit

/// The prompt box under a session's transcript, as wide as the conversation: the text, then a row
/// with the session's mode, context, model, effort, and send, and where the session runs below it.
/// A prompt that fails stays in the box to send again.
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
    /// Held by the tab, so an unsent prompt outlasts the composer, a file dropped anywhere on the tab
    /// attaches, and a dropped path goes in the text. A reference rather than bindings, since
    /// SwiftUI compares a view's inputs on every keystroke, and a long prompt is slow to compare.
    let prompt: PromptDraft
    /// Set when the composer sits in the iPhone's panel, which draws its own surface around it.
    var panel: ComposerPanel?
    /// Called as a prompt is sent, for the transcript to follow the reply.
    var onSend: (() -> Void)?
    @AppStorage(TranscriptTextSize.key) private var textSize = TranscriptTextSize.standard
    @State private var isSending = false
    @State private var failure: String?
    /// Changes chosen while the session isn't open in its line, which the first send applies.
    @State private var held: [OptionChange] = []
    @State private var completer = PromptCompleter()
    /// The suggestion showing when a prompt was sent, hidden until the harness predicts the next
    /// one. Typing only hides a suggestion until the box is empty again.
    @State private var dismissedSuggestion: String?
    @AppStorage(FormattingBar.shownKey) private var showsFormatting = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            VStack(alignment: .leading, spacing: 8) {
                if !attachments.isEmpty {
                    AttachmentChips(
                        attachments: attachments,
                        remove: { removed in attachments.removeAll { $0 === removed } },
                        pasteAsText: pasteAsText
                    )
                    .padding(.bottom, 4)
                }
                textEditor
                    .fillsComposer(panel?.isExpanded == true, atLeast: 48)
                if showsFormatting {
                    FormattingBar(proxy: editor, isEnabled: !isHeld)
                }
                controls
                    .swipesDown(panel)
            }
            .padding(.leading, 16)
            .padding(.top, 14)
            #if os(macOS)
            .padding(.trailing, 8)
            .padding(.bottom, 8)
            #else
            // Room for a finger around the controls along the bottom.
            .padding(.trailing, 10)
            .padding(.bottom, 10)
            #endif
            .composerBox(isShown: panel == nil)
            .overlay(alignment: .top) {
                // A line of no height at the box's top, so the list grows upward over the transcript.
                Color.clear.frame(height: 0).overlay(alignment: .bottom) {
                    if let completions {
                        CompletionList(items: completions, selected: completer.selected) {
                            completer.complete($0, in: text, editor: editor)
                        }
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(.bottom, 6)
                    }
                }
            }
            .fillsComposer(panel?.isExpanded == true)
            Group {
                if let setAsideNote { SendingInsteadNote(text: setAsideNote) }
                ComposerFooter(runner: link.name, follower: follower)
                    .swipesDown(panel)
                if let failure {
                    Text(failure).font(.callout).foregroundStyle(.red)
                }
            }
            // In line with the text and the controls, clear of the panel's round corners.
            .padding(.horizontal, panel == nil ? 0 : 12)
        }
        .composerColumn(width, isInPanel: panel != nil)
        .background(FormattingShortcuts(proxy: editor))
        .focusedSceneValueInFront(\.stopTurn, isTurnRunning ? TurnStop(stop: stopTurn) : nil)
        .onChange(of: trigger) { _, trigger in completer.triggerChanged(trigger) }
        .task(id: trigger?.kind == .mention ? trigger?.query : nil) {
            await completer.searchFiles(for: trigger, in: cwd, on: link.connection)
        }
    }

    private var textEditor: some View {
        MarkdownEditor(
            prompt: prompt, fontSize: CGFloat(textSize), mentions: completer.mentions, isEditable: !isHeld, minLines: 2,
            proxy: editor,
            onCaret: { completer.caret = $0 }, onAttach: { attachments += $0 }, onKey: handle
        )
        .overlay(alignment: .topLeading) {
            PromptPlaceholder(
                isEmpty: text.isEmpty, command: commandHint == nil ? nil : text, placeholder: placeholder, suggestion: suggestion,
                commandHint: commandHint, textSize: textSize, takeSuggestion: takeSuggestion
            )
        }
        .padding(.trailing, 6)
        #if os(iOS)
        .onKeyboardPutAway(from: editor) { panel?.close() }
        .onAppear {
            // The panel opens for typing, so the keyboard comes up with it.
            guard panel != nil else { return }
            Task { editor.textView?.becomeFirstResponder() }
        }
        #endif
    }

    private func handle(_ key: MarkdownEditor.Key) -> Bool {
        if let completions { return completer.handle(key, in: completions, text: text, editor: editor) }
        if suggestion != nil, takesSuggestion(key) { return true }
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
    private func takesSuggestion(_ key: MarkdownEditor.Key) -> Bool {
        guard key == .tab || key == .rightArrow else { return false }
        takeSuggestion()
        return true
    }

    private func pasteAsText(_ attachment: PromptAttachment) {
        guard let text = attachment.pastedText else { return }
        attachments.removeAll { $0 === attachment }
        editor.insert(text)
    }

    private func takeSuggestion() {
        guard let suggestion else { return }
        editor.replace(NSRange(location: 0, length: 0), with: suggestion)
    }

    private var controls: some View {
        ComposerControlRows(isHeld: isHeld) {
            AttachButton { attachments += $0 }.disabled(isHeld)
            FormattingToggle()
        } mode: {
            SessionPickers(part: .mode, options: options, oversight: line?.oversight, choose: choose)
        } ring: {
            if let usage = info.usage {
                ContextRing(
                    usage: usage, showsCost: line?.login?.isSubscription != true,
                    commands: Set(commands.map(\.name)), isHeld: isHeld, run: run(command:)
                )
            }
        } pickers: {
            SessionPickers(part: .modelAndEffort, options: options, oversight: line?.oversight, choose: choose)
        } send: {
            sendButton
        }
    }

    private var sendButton: some View {
        SendButton(
            stops: isTurnRunning && text.isEmpty && attachments.isEmpty, isSending: isSending, canSend: canSend,
            setsAside: setAsideNote != nil, help: setAsideNote ?? SendButton.help(isTurnRunning: isTurnRunning, line: line),
            send: { send() }, stop: stopTurn
        )
    }

    private var setAsideNote: String? {
        SendingInsteadNote.text(for: follower?.waiting ?? [], canSteer: line?.canSteer == true)
    }

    /// The prompt the harness predicts next, shown in the empty box until it's dismissed.
    private var suggestion: String? {
        guard text.isEmpty, attachments.isEmpty, !isHeld, let suggestion = info.suggestion,
              suggestion != dismissedSuggestion else { return nil }
        return suggestion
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
                panel?.close()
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
        onSend?()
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

/// What the composer shows, worked out from the session, the draft, and the text.
private extension Composer {
    private var text: String {
        get { prompt.text }
        nonmutating set { prompt.text = newValue }
    }

    private var attachments: [PromptAttachment] {
        get { prompt.attachments }
        nonmutating set { prompt.attachments = newValue }
    }

    private var editor: EditorProxy { prompt.editor }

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
        // Stops at the first character that isn't a space, where trimming would copy a long prompt.
        let hasPrompt = text.contains { !$0.isWhitespace } || !attachments.isEmpty
        return !isHeld && !isSending && draft?.canStart != false && hasPrompt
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
