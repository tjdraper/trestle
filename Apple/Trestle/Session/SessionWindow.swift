import QuickLook
import SwiftUI
import TrestleKit

/// A session in its tab: the transcript, the bar for what needs a person, and the composer. A
/// search opens it at the matching message.
struct SessionWindow: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(FileDownloads.self) private var downloads
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openWindow) private var openWindow
    let reference: SessionReference
    @State private var follower: SessionFollower?
    @State private var bridge: TranscriptBridge?
    @State private var files: SessionFiles?
    @State private var isSeen = false
    @State private var attachments: [PromptAttachment] = []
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
                    FileDownloadsBar(downloads: downloads, sessionId: follower.sessionId, width: width)
                    SessionBar(link: link, follower: follower, width: width)
                    Composer(link: link, target: .session(follower), width: width, attachments: $attachments)
                }
                .background(TranscriptScrollKeys(bridge: bridge))
                .attachesDroppedFiles(to: $attachments)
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
        .quickLookPreview(preview)
        #if os(macOS)
        .background(SessionTabWindow(tabs: tabs, reference: reference, status: status) { isSeen = $0 })
        .toolbar {
            ToolbarItem(placement: .navigation) {
                Button("Show Dashboard", systemImage: "rectangle.stack") { tabs.showDashboard(with: openWindow) }
                    .help("Show the dashboard (⌘0)")
            }
            ToolbarItem(placement: .primaryAction) {
                WindowStatus(status: status)
            }
            .sharedBackgroundVisibility(.hidden)
            ToolbarItem(placement: .primaryAction) {
                NoticesButton()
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
        .focusedSceneValue(\.transcriptWidth, $widthChoice)
        .focusedSceneValue(\.newSessionPlace, DraftPlace(runnerID: reference.runnerID, path: follower?.summary?.cwd))
        // The runner counts a session read only while a person can see it.
        .onChange(of: isSeen) { _, seen in link?.setReading(reference.sessionId, seen) }
        .onChange(of: follower?.isGone) { _, gone in if gone == true { dismiss() } }
        .task(id: reference) {
            guard let link else { return }
            let follower = link.follow(reference.sessionId)
            let files = SessionFiles(link: link, follower: follower, downloads: downloads)
            bridge = TranscriptBridge(follower: follower, files: files, scrollTo: reference.messageId)
            self.files = files
            self.follower = follower
            link.setReading(reference.sessionId, isSeen)
        }
        .onDisappear {
            link?.unfollow(reference.sessionId)
        }
    }

    private var link: RunnerLink? { runners.links.first { $0.id == reference.runnerID } }

    private var preview: Binding<URL?> {
        Binding(get: { files?.preview }, set: { files?.preview = $0 })
    }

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

#if os(macOS)
/// The session's status as a symbol, since the tab that shows it is hidden when the window has
/// only one.
private struct WindowStatus: View {
    let status: SessionStatus

    var body: some View {
        Group {
            switch status {
            case .working:
                ProgressView().controlSize(.small)
            case .needsYou, .inTerminal, .problem, .unread:
                if let name = status.name {
                    Image(systemName: name.systemImage).foregroundStyle(color)
                }
            case .none:
                EmptyView()
            }
        }
        .help(status.name?.title ?? "")
        .accessibilityElement()
        .accessibilityLabel(status.name?.title ?? "")
    }

    private var color: Color {
        switch status {
        case .needsYou: .orange
        case .problem: .red
        case .unread: .accentColor
        default: .secondary
        }
    }
}
#endif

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
