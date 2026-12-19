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
    @Environment(\.isFrontTab) private var isFrontTab
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.openWindow) private var openWindow
    let reference: SessionReference
    @State private var follower: SessionFollower?
    @State private var bridge: TranscriptBridge?
    @State private var files: SessionFiles?
    @State private var isSeen = false
    /// This window, among others that may show the same session.
    @State private var viewer = UUID()
    /// The window's own on the Mac, and on iPhone and iPad the one the window keeps for the session.
    @State private var prompt = PromptDraft()
    #if os(iOS)
    /// Whether the window is wide enough for the width pills beside the title and the other
    /// controls, which a narrow one squeezes until they can't be read.
    @State private var fitsWidthPills = true
    @Environment(\.horizontalSizeClass) private var sizeClass
    #endif
    /// This window's width, or empty to follow the device's default.
    @SceneStorage("transcriptWidth") private var widthChoice = ""
    @AppStorage(TranscriptWidth.defaultKey) private var defaultWidth = TranscriptWidth.standard

    var body: some View {
        Group {
            if let follower, let bridge, let link {
                Group {
                    #if os(iOS)
                    if UIDevice.current.userInterfaceIdiom == .phone {
                        PhoneSessionLayout(link: link, follower: follower, bridge: bridge, width: width, prompt: prompt)
                    } else {
                        stack(link: link, follower: follower, bridge: bridge)
                    }
                    #else
                    stack(link: link, follower: follower, bridge: bridge)
                    #endif
                }
                .overlay {
                    if let failure = follower.failure {
                        ContentUnavailableView(failure, systemImage: "exclamationmark.triangle")
                            .background(.background)
                    }
                }
                .background(TranscriptScrollKeys(bridge: bridge))
                // Down to the window's edge, below the composer.
                .background(TranscriptBackground.color)
                .takesDroppedFiles(attachingTo: $prompt.attachments, editor: prompt.editor)
            } else if link == nil {
                ContentUnavailableView("Runner Not Found", systemImage: "server.rack")
            } else {
                ProgressView()
            }
        }
        .navigationTitle(follower?.summary?.title ?? "Session")
        .navigationSubtitle(subtitle)
        .quickLookPreview(preview)
        #if os(macOS)
        .frame(minWidth: 520, minHeight: 400)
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
        #else
        .navigationBarTitleDisplayMode(.inline)
        // The transcript is a web page, whose scrolling draws no edge under a bar of glass alone.
        .toolbarBackgroundVisibility(.visible, for: .navigationBar)
        // Inside the keyboard avoidance, which finds the room above the keyboard the limit comes from.
        .limitsComposerHeight()
        .avoidsOnlyDockedKeyboard()
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                WindowStatus(status: status)
            }
            .sharedBackgroundVisibility(.hidden)
            ToolbarItem(placement: .primaryAction) {
                NoticesButton()
            }
            // A compact width is narrower than any width there is to choose, and the quick
            // switcher's menu has the text size.
            if sizeClass != .compact {
                // Each its own pill, as on the Mac, rather than one glass shape around them all.
                ToolbarSpacer(.fixed, placement: .primaryAction)
                ToolbarItem(placement: .primaryAction) {
                    let choice = Binding(get: { width }, set: { widthChoice = $0.rawValue })
                    if fitsWidthPills {
                        // Each segment at its own size, rather than spread across whatever room is left.
                        TranscriptWidthPills(width: choice).labelsHidden().fixedSize()
                    } else {
                        TranscriptWidthChoice(width: choice)
                    }
                }
                ToolbarSpacer(.fixed, placement: .primaryAction)
                ToolbarItem(placement: .primaryAction) {
                    TranscriptTextSizeControl()
                }
            }
        }
        .quickSwitcher()
        .onGeometryChange(for: Bool.self, of: { $0.size.width >= 760 }, action: { fitsWidthPills = $0 })
        // A person reads the tab in front of a window in the foreground. Locking the iPad or
        // switching apps makes the scene inactive first.
        .onChange(of: isFrontTab && scenePhase == .active, initial: true) { _, seen in isSeen = seen }
        #endif
        .focusedSceneValueInFront(\.transcriptWidth, $widthChoice)
        .focusedSceneValueInFront(\.newSessionPlace, DraftPlace(runnerID: reference.runnerID, path: follower?.summary?.cwd))
        // The runner counts a session read only while a person can see it.
        .onChange(of: isSeen) { _, seen in link?.setReading(reference.sessionId, seen, in: viewer) }
        // A search opened the session while its tab was open already.
        .onChange(of: tabs.jumps[reference.tabKey]) { _, messageId in
            if let messageId { bridge?.show(messageId: messageId) }
        }
        .onChange(of: bridge?.isWaiting) { _, waiting in
            if waiting == false { tabs.finishJump(for: reference) }
        }
        .onChange(of: follower?.isGone) { _, gone in
            guard gone == true else { return }
            #if os(macOS)
            dismiss()
            #else
            tabs.window.close(reference)
            #endif
        }
        .task(id: reference) {
            guard let link else { return }
            #if os(macOS)
            let follower = link.follow(reference.sessionId, for: viewer)
            let files = SessionFiles(link: link, follower: follower, downloads: downloads)
            bridge = TranscriptBridge(follower: follower, files: files, runners: runners, scrollTo: tabs.jumps[reference.tabKey])
            self.files = files
            self.follower = follower
            #else
            // The window keeps the session followed while its tab is open, so it comes back as it was.
            let messageId = tabs.jumps[reference.tabKey]
            let screen = tabs.kept.screen(for: reference, at: messageId, on: link, runners: runners, downloads: downloads)
            viewer = screen.viewer
            bridge = screen.bridge
            files = screen.files
            follower = screen.follower
            prompt = tabs.kept.draft(for: reference.tabKey)
            #endif
            link.setReading(reference.sessionId, isSeen, in: viewer)
        }
        .onDisappear {
            #if os(macOS)
            link?.unfollow(reference.sessionId, for: viewer)
            #else
            link?.setReading(reference.sessionId, false, in: viewer)
            #endif
        }
    }

    /// The transcript, then what needs a person, then the composer, one above the other.
    private func stack(link: RunnerLink, follower: SessionFollower, bridge: TranscriptBridge) -> some View {
        VStack(spacing: 0) {
            TranscriptView(bridge: bridge, width: width)
            FileDownloadsBar(downloads: downloads, sessionId: follower.sessionId, width: width)
            SessionBar(link: link, follower: follower, width: width)
            WorkingLine(state: follower.state, work: follower.background, width: width, since: follower.turnStartedAt)
            Composer(
                link: link, target: .session(follower), width: width, prompt: prompt, onSend: { bridge.scroll("end") }
            )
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
                    Image(systemName: name.systemImage).foregroundStyle(status.color)
                }
            case .none:
                EmptyView()
            }
        }
        .help(status.name?.title ?? "")
        .accessibilityElement()
        .accessibilityLabel(status.name?.title ?? "")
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

/// The transcript's own background, so native content below it reads as part of the page.
enum TranscriptBackground {
    static var color: Color {
        #if os(macOS)
        Color(nsColor: .textBackgroundColor)
        #else
        // At the base level always, as the transcript resolves it, since a window that isn't full
        // screen is elevated, which turns the dark background gray behind the composer alone.
        Color(uiColor: UIColor { traits in
            UIColor.systemBackground.resolvedColor(with: traits.modifyingTraits { $0.userInterfaceLevel = .base })
        })
        #endif
    }
}
