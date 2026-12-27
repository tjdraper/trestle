import SwiftUI
import TrestleKit

/// Every action the dashboard takes on sessions and projects, for the Session menu and the list's
/// context menu alike (§11 of the plan).
@MainActor
struct SessionCommands {
    let model: DashboardModel
    /// The sessions the actions apply to: the list's selection, or the row a context menu is on.
    let items: [SessionItem]
    /// The project the sidebar points at, for adding it to the favorites.
    let project: (link: RunnerLink, project: Project)?
    let tabs: SessionTabs
    let openWindow: OpenWindowAction

    init(model: DashboardModel, links: [RunnerLink], ids: Set<String>, tabs: SessionTabs, openWindow: OpenWindowAction) {
        self.model = model
        items = model.items(withIDs: ids, in: links)
        project = model.place.project.flatMap { place in
            links.first { $0.id == place.runnerID }.flatMap { link in link.sessions.project(place.projectId).map { (link, $0) } }
        }
        self.tabs = tabs
        self.openWindow = openWindow
    }

    /// Opens each session in a tab, at the matching message when it came from a search.
    func open() {
        for item in items { tabs.open(model.reference(for: item), with: openWindow) }
    }

    /// An imported session is only read, so it keeps the title it came with.
    var canRename: Bool { items.count == 1 && items[0].summary.importedFrom == nil }

    func rename() {
        model.renamingSessionID = items.first?.id
    }

    /// Pins them all unless they're all pinned already.
    var pins: Bool { items.contains { !$0.summary.pinned } }

    /// Marks them all unread unless they're all unread already.
    var marksUnread: Bool { items.contains { $0.status != .unread } }

    var archives: Bool { items.contains { !$0.isArchived } }

    func pin() {
        let (items, pins) = (items, pins)
        model.perform { try await SessionOrganizer.pin(items, pins) }
    }

    func markRead() {
        let (items, read) = (items, !marksUnread)
        model.perform { try await SessionOrganizer.markRead(items, read) }
    }

    func archive() {
        let (items, archives) = (items, archives)
        model.perform { try await SessionOrganizer.archive(items, archives) }
    }

    /// How to continue each session in a terminal, one to a line.
    var resumeCommands: String? {
        let commands = items.compactMap(\.resumeCommand)
        return commands.isEmpty ? nil : commands.joined(separator: "\n")
    }

    /// Each session's link (spec §17), one to a line.
    var sessionLinks: String? {
        let links = items.compactMap { item in
            item.link.pin.flatMap { SessionLink(pin: $0, sessionId: item.summary.sessionId) }?.text
        }
        return links.isEmpty ? nil : links.joined(separator: "\n")
    }

    /// Asks a person to confirm first, since deleting a session deletes it in its harness.
    func delete() {
        model.deleting = items
    }

    var favorites: Bool { project?.project.favorite != true }

    func favorite() {
        guard let (link, project) = project else { return }
        let favorites = favorites
        model.perform { try await SessionOrganizer.favorite(project, on: link, favorites) }
    }
}

/// The session commands as buttons with their shortcuts. Every shortcut uses ⌘, so typing never
/// triggers one, and they're off while a text field has the cursor, where ⌘⌫ deletes text.
struct SessionMenuButtons: View {
    let commands: SessionCommands?
    var isEditingText = false

    var body: some View {
        let items = isEditingText ? [] : commands?.items ?? []
        Button(items.count > 1 ? "Open \(items.count) Sessions" : "Open") { commands?.open() }
            .keyboardShortcut("o")
            .disabled(items.isEmpty)
        Button("Rename") { commands?.rename() }
            .keyboardShortcut("r", modifiers: [.command, .shift])
            .disabled(items.isEmpty || commands?.canRename != true)
        Divider()
        Button(commands?.pins == false ? "Unpin" : "Pin") { commands?.pin() }
            .keyboardShortcut("p", modifiers: [.command, .shift])
            .disabled(items.isEmpty)
        Button(commands?.marksUnread == false ? "Mark as Read" : "Mark as Unread") { commands?.markRead() }
            .keyboardShortcut("u", modifiers: [.command, .shift])
            .disabled(items.isEmpty)
        Button(commands?.archives == false ? "Unarchive" : "Archive") { commands?.archive() }
            .keyboardShortcut("a", modifiers: [.command, .shift])
            .disabled(items.isEmpty)
        Divider()
        Button(items.count > 1 ? "Copy Resume Commands" : "Copy Resume Command") {
            if let resume = commands?.resumeCommands { Clipboard.copy(resume) }
        }
        .keyboardShortcut("c", modifiers: [.command, .shift])
        .disabled(items.isEmpty || commands?.resumeCommands == nil)
        Button(items.count > 1 ? "Copy Links" : "Copy Link") {
            if let links = commands?.sessionLinks { Clipboard.copy(links) }
        }
        .keyboardShortcut("c", modifiers: [.command, .option])
        .disabled(items.isEmpty || commands?.sessionLinks == nil)
        Divider()
        Button(items.count > 1 ? "Delete \(items.count) Sessions…" : "Delete…") { commands?.delete() }
            .keyboardShortcut(.delete)
            .disabled(items.isEmpty)
    }
}

/// Adding the project the sidebar points at to the favorites, or taking it out.
struct FavoriteProjectButton: View {
    let commands: SessionCommands?
    /// The menu bar names the project, since the menu is about sessions.
    var title = "Project"

    var body: some View {
        let favorites = commands?.favorites ?? true
        Button(favorites ? "Add \(title) to Favorites" : "Remove \(title) from Favorites") { commands?.favorite() }
            .keyboardShortcut("d")
            .disabled(commands?.project == nil)
    }
}

extension FocusedValues {
    /// The dashboard's commands, while its window is the key window.
    @Entry var sessionCommands: SessionCommands?
    /// Whether a text field in the dashboard has the cursor.
    @Entry var isEditingDashboardText: Bool?
    /// The key window's session or draft, which a new session starts like.
    @Entry var newSessionSource: NewSessionSource?
}

/// The menu bar's commands for the dashboard: New Session, Search, and the Session menu.
struct DashboardMenus: Commands {
    /// The Mac's. Each iPad window has its own, which is the key window's while it's in front.
    let tabs: SessionTabs?
    #if os(iOS)
    @FocusedValue(\.windowTabs) private var windowTabs
    #endif
    @FocusedValue(\.sessionCommands) private var commands
    @FocusedValue(\.isEditingDashboardText) private var isEditingText
    @FocusedValue(\.stopTurn) private var stopTurn
    @FocusedValue(\.newSessionSource) private var newSessionSource
    #if os(macOS)
    @FocusedValue(\.toggleDashboardSidebar) private var sidebar
    #endif
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(replacing: .newItem) {
            Button("New Session") {
                if let commands {
                    commands.model.isStartingSession = true
                } else {
                    target?.newSession(at: newSessionSource?.place ?? DraftPlace(), with: openWindow)
                }
            }
            .keyboardShortcut("n")
        }
        CommandGroup(after: .pasteboard) {
            Divider()
            Button("Search") {
                if let commands {
                    commands.model.isSearchFocused = true
                } else {
                    target?.showDashboard(with: openWindow)
                }
            }
            .keyboardShortcut("f")
        }
        #if os(macOS)
        CommandGroup(replacing: .sidebar) {
            Button(sidebar?.isShown == false ? "Show Sidebar" : "Hide Sidebar") { sidebar?.toggle() }
                .keyboardShortcut("s", modifiers: [.command, .control])
                .disabled(sidebar == nil)
        }
        #endif
        CommandMenu("Session") {
            SessionMenuButtons(commands: commands, isEditingText: isEditingText == true)
            Divider()
            FavoriteProjectButton(commands: commands)
            Divider()
            Button("Stop Turn") { stopTurn?.stop() }
                .keyboardShortcut(".")
                .disabled(stopTurn == nil)
        }
    }

    private var target: SessionTabs? {
        #if os(iOS)
        windowTabs ?? tabs
        #else
        tabs
        #endif
    }
}
