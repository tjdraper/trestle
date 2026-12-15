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
    @AppStorage(TranscriptTextSize.key) private var textSize = TranscriptTextSize.standard
    @State private var text = ""
    @State private var isSending = false
    @State private var failure: String?
    /// Changes chosen while the session isn't open in its line, which the first send applies.
    @State private var held: [OptionChange] = []

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            VStack(alignment: .leading, spacing: 4) {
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
        MarkdownEditor(text: $text, fontSize: CGFloat(textSize), isEditable: !isHeld) { key in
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
            }
        }
        .overlay(alignment: .topLeading) {
            if text.isEmpty {
                Text(placeholder)
                    .font(.system(size: CGFloat(textSize)))
                    .foregroundStyle(.tertiary)
                    .allowsHitTesting(false)
            }
        }
        .padding(.trailing, 6)
        #else
        PlainPromptField(text: $text, placeholder: placeholder, textSize: textSize, isHeld: isHeld) { send() }
        #endif
    }

    private var controls: some View {
        HStack(spacing: 2) {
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
        if isTurnRunning && text.isEmpty {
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
        !isHeld && !isSending && !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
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
        isSending = true
        failure = nil
        Task {
            defer { isSending = false }
            do {
                if stoppingTurn { try await link.stopTurn(follower) }
                try await link.send(prompt, byPerson: byPerson, applying: changes, to: follower)
                held.removeAll { changes.contains($0) }
                if text.trimmingCharacters(in: .whitespacesAndNewlines) == prompt { text = "" }
            } catch let error as ProtocolError where error.code == ProtocolError.loginRequired {
                // The bar offers the login, and the prompt stays here to send again.
                return
            } catch {
                failure = FailureText.describe(error)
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
