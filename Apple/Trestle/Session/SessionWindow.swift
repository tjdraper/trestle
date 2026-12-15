import SwiftUI
import TrestleKit

/// A session in its tab: the transcript, the bar for what needs a person, and a field for prompts
/// until E5's composer. A search opens it at the matching message.
struct SessionWindow: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openWindow) private var openWindow
    let reference: SessionReference
    @State private var follower: SessionFollower?
    @State private var bridge: TranscriptBridge?
    @State private var isSeen = false
    /// This window's width, or empty to follow the device's default.
    @SceneStorage("transcriptWidth") private var widthChoice = ""
    @AppStorage(TranscriptWidth.defaultKey) private var defaultWidth = TranscriptWidth.standard

    var body: some View {
        Group {
            if let follower, let bridge, let link {
                VStack(spacing: 0) {
                    TranscriptView(bridge: bridge, width: width)
                        .overlay {
                            if let failure = follower.failure {
                                ContentUnavailableView(failure, systemImage: "exclamationmark.triangle")
                                    .background(.background)
                            }
                        }
                    SessionBar(link: link, follower: follower, width: width)
                    PromptField(link: link, follower: follower, width: width)
                }
                .background(TranscriptScrollKeys(bridge: bridge))
            } else if link == nil {
                ContentUnavailableView("Runner Not Found", systemImage: "server.rack")
            } else {
                ProgressView()
            }
        }
        .navigationTitle(follower?.summary?.title ?? "Session")
        #if os(macOS)
        .navigationSubtitle(subtitle)
        #endif
        .frame(minWidth: 520, minHeight: 400)
        #if os(macOS)
        .background(SessionTabWindow(tabs: tabs, reference: reference, status: status) { isSeen = $0 })
        .toolbar {
            ToolbarItem(placement: .navigation) {
                Button("Show Dashboard", systemImage: "rectangle.stack") { tabs.showDashboard(with: openWindow) }
                    .help("Show the dashboard (⌘0)")
            }
            ToolbarItem(placement: .primaryAction) {
                TranscriptWidthPills(width: Binding(get: { width }, set: { widthChoice = $0.rawValue }))
                    .labelsHidden()
                    .help("How wide the conversation runs in this window")
            }
            ToolbarItem(placement: .primaryAction) {
                TranscriptTextSizeControl()
            }
        }
        #endif
        // The runner counts a session read only while a person can see it.
        .focusedSceneValue(\.transcriptWidth, $widthChoice)
        .onChange(of: isSeen) { _, seen in link?.setReading(reference.sessionId, seen) }
        .onChange(of: follower?.isGone) { _, gone in if gone == true { dismiss() } }
        .task(id: reference) {
            guard let link else { return }
            let follower = link.follow(reference.sessionId)
            bridge = TranscriptBridge(follower: follower, scrollTo: reference.messageId)
            self.follower = follower
            link.setReading(reference.sessionId, isSeen)
        }
        .onDisappear {
            link?.unfollow(reference.sessionId)
        }
    }

    private var link: RunnerLink? { runners.links.first { $0.id == reference.runnerID } }

    private var width: TranscriptWidth { TranscriptWidth(rawValue: widthChoice) ?? defaultWidth }

    private var status: SessionStatus {
        guard let summary = follower?.summary else { return .none }
        return SessionStatus(summary, state: follower?.state)
    }

    private var subtitle: String {
        guard let link else { return "" }
        let project = link.sessions.project(follower?.summary?.projectId)?.name
        return [link.name, project].compactMap(\.self).joined(separator: " · ")
    }
}

/// ⌘↑, ⌘↓, Page Up, and Page Down scroll the transcript wherever the focus is in its window.
private struct TranscriptScrollKeys: View {
    let bridge: TranscriptBridge

    var body: some View {
        ZStack {
            Button("Scroll to Top") { bridge.scroll("top") }.keyboardShortcut(.upArrow, modifiers: .command)
            Button("Scroll to End") { bridge.scroll("end") }.keyboardShortcut(.downArrow, modifiers: .command)
            Button("Page Up") { bridge.scroll("pageUp") }.keyboardShortcut(.pageUp, modifiers: [])
            Button("Page Down") { bridge.scroll("pageDown") }.keyboardShortcut(.pageDown, modifiers: [])
        }
        .opacity(0)
        .accessibilityHidden(true)
    }
}

/// A plain field for prompts, in a box as wide as the conversation, until E5's composer replaces
/// it. A prompt that fails stays in the field to send again.
private struct PromptField: View {
    let link: RunnerLink
    let follower: SessionFollower
    let width: TranscriptWidth
    @AppStorage(TranscriptTextSize.key) private var textSize = TranscriptTextSize.standard
    @State private var text = ""
    @State private var isSending = false
    @State private var failure: String?
    @FocusState private var isFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .bottom) {
                TextField(placeholder, text: $text, axis: .vertical)
                    .textFieldStyle(.plain)
                    .font(.system(size: CGFloat(textSize)))
                    .lineLimit(1 ... 8)
                    .focused($isFocused)
                    .onSubmit(send)
                    .disabled(isHeld)
                Button("Send", systemImage: "arrow.up.circle.fill", action: send)
                    .labelStyle(.iconOnly)
                    .buttonStyle(.borderless)
                    .font(.title2)
                    .disabled(!canSend)
                    .help("Send the prompt (Return)")
            }
            .padding(.leading, 12)
            .padding(.trailing, 6)
            .padding(.vertical, 8)
            .background(TranscriptBackground.color, in: .rect(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(.separator))
            .shadow(color: .black.opacity(0.06), radius: 3, y: 1)
            if let failure {
                Text(failure).font(.callout).foregroundStyle(.red)
            } else if follower.queued > 0 {
                Text(follower.queued == 1 ? "1 prompt waits for the turn to end." : "\(follower.queued) prompts wait for the turn to end.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
        }
        .transcriptColumn(width)
        .padding(.top, 4)
        .padding(.bottom, 14)
        .background(TranscriptBackground.color)
        .onAppear { isFocused = true }
    }

    private var isHeld: Bool { follower.state == .heldByTerminal }

    private var placeholder: String {
        isHeld ? "A terminal has this session open" : "Message the agent"
    }

    private var canSend: Bool {
        !isHeld && !isSending && !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private func send() {
        guard canSend else { return }
        let prompt = text.trimmingCharacters(in: .whitespacesAndNewlines)
        isSending = true
        failure = nil
        Task {
            defer { isSending = false }
            do {
                try await link.send(prompt, to: follower)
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

/// The transcript's own background, so native content below it reads as part of the page.
enum TranscriptBackground {
    static var color: Color {
        #if os(macOS)
        Color(nsColor: .textBackgroundColor)
        #else
        Color(uiColor: .systemBackground)
        #endif
    }
}
