import SwiftUI

/// Every runner the app uses, with the chosen one's lines, devices, and settings, and this
/// device's own settings below them.
struct RunnersWindow: View {
    static let id = "settings"
    @Environment(RunnersStore.self) private var runners
    #if os(iOS)
    @Environment(\.dismiss) private var dismiss
    @Environment(\.horizontalSizeClass) private var sizeClass
    #endif
    @State private var selection: Page?

    private enum Page: Hashable {
        case runner(RunnerLink.ID)
        case sessions
        case notifications
    }
    @State private var isAddingRunner = false

    var body: some View {
        NavigationSplitView {
            List(selection: $selection) {
                ForEach(runners.links) { link in
                    RunnerRow(link: link).tag(Page.runner(link.id))
                }
                Section("This Device") {
                    Label("Sessions", systemImage: "text.bubble").tag(Page.sessions)
                    Label("Notifications", systemImage: "bell.badge").tag(Page.notifications)
                }
            }
            .navigationTitle("Runners")
            .navigationSplitViewColumnWidth(min: 200, ideal: 240)
            .toolbar {
                #if os(iOS)
                // At a compact width the runners' list comes first, without the detail's Done.
                if sizeClass == .compact {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Done") { dismiss() }
                    }
                }
                #endif
                ToolbarItem {
                    Button("Add Runner", systemImage: "plus") { isAddingRunner = true }
                        .help("Pair with a runner on another computer")
                }
            }
            .safeAreaInset(edge: .bottom) {
                if let failure = runners.loadFailure {
                    Text(failure).font(.callout).foregroundStyle(.secondary).padding()
                }
            }
        } detail: {
            Group {
                if selection == .sessions {
                    SessionSettings()
                        .navigationTitle("Sessions")
                } else if selection == .notifications {
                    NotificationSettings()
                        .navigationTitle("Notifications")
                } else if case .runner(let id) = selection, let link = runners.links.first(where: { $0.id == id }) {
                    RunnerDetailView(link: link)
                } else {
                    ContentUnavailableView("No Runner Selected", systemImage: "server.rack")
                }
            }
            #if os(iOS)
            // On a column, since iPadOS shows no toolbar put on the split view as a whole. A sheet
            // on iPad, where the Mac has a window.
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                }
            }
            #endif
        }
        #if os(macOS)
        .frame(minWidth: 720, minHeight: 480)
        #endif
        .sheet(isPresented: $isAddingRunner) {
            AddRunnerSheet { selection = .runner($0.id) }
        }
        .onAppear {
            if !showsListFirst { selection = selection ?? runners.links.first.map { .runner($0.id) } }
            showRequestedRunner()
        }
        .onChange(of: runners.settingsRunnerID) { showRequestedRunner() }
        .onChange(of: runners.links.map(\.id)) { _, ids in
            if case .runner(let id) = selection, ids.contains(id) { return }
            if selection != .sessions, selection != .notifications { selection = showsListFirst ? nil : ids.first.map(Page.runner) }
        }
    }

    /// At a compact width, such as on iPhone, choosing a runner shows it in place of the list, so
    /// none is chosen to begin with.
    private var showsListFirst: Bool {
        #if os(iOS)
        sizeClass == .compact
        #else
        false
        #endif
    }

    private func showRequestedRunner() {
        guard let id = runners.settingsRunnerID else { return }
        runners.settingsRunnerID = nil
        selection = .runner(id)
    }
}

#if os(macOS)
/// The app menu's Settings item, opening the runners' window, since the app has no Settings scene.
struct SettingsMenu: Commands {
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(replacing: .appSettings) {
            Button("Settings…") { openWindow(id: RunnersWindow.id) }
                .keyboardShortcut(",")
        }
    }
}
#endif

private struct RunnerRow: View {
    let link: RunnerLink

    var body: some View {
        HStack {
            RunnerStatusDot(status: link.status)
            VStack(alignment: .leading) {
                Text(link.name)
                Text(link.isLocal ? "This Mac" : link.statusSummary)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }
}

struct RunnerStatusDot: View {
    let status: RunnerLink.Status

    var body: some View {
        Circle()
            .fill(color)
            .frame(width: 8, height: 8)
            .accessibilityLabel(label)
    }

    private var color: Color {
        switch status {
        case .connected: .green
        case .connecting: .yellow
        case .unreachable: .gray
        case .refused, .incompatible: .red
        }
    }

    private var label: String {
        switch status {
        case .connected: "Connected"
        case .connecting: "Connecting"
        case .unreachable: "Not reachable"
        case .refused: "Refused"
        case .incompatible: "Needs updating"
        }
    }
}

extension RunnerLink {
    func incompatibilityText(runnerIsNewer: Bool) -> String {
        runnerIsNewer
            ? "\(name)’s runner is newer than this copy of Trestle works with. Update Trestle here."
            : "\(name)’s runner is older than this copy of Trestle works with. Update Trestle on \(name)."
    }

    var statusSummary: String {
        switch status {
        case .connected: "Connected"
        case .connecting: "Connecting…"
        case .unreachable: "Not reachable"
        case .refused: "Needs pairing again"
        case .incompatible: "Needs updating"
        }
    }
}
