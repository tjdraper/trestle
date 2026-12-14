import SwiftUI
import TrestleKit

/// What needs you, pins, folders, and each runner with its projects. Sessions dragged onto a
/// folder move there.
struct DashboardSidebar: View {
    @Environment(RunnersStore.self) private var runners
    @Bindable var model: DashboardModel
    let items: (Set<String>) -> [SessionItem]
    @State private var newFolderName: String?
    @State private var renamingFolder: (old: String, new: String)?
    @State private var deletingFolder: String?

    var body: some View {
        List(selection: Binding<SidebarPlace?>(get: { model.place }, set: { model.place = $0 ?? .all })) {
            Section {
                Label("All Sessions", systemImage: "tray.full").tag(SidebarPlace.all)
                Label("Needs You", systemImage: "bell")
                    .badge(needsYouCount)
                    .tag(SidebarPlace.needsYou)
                Label("Pinned", systemImage: "pin").tag(SidebarPlace.pinned)
            }
            Section {
                ForEach(folderNames, id: \.self) { name in
                    Label(name, systemImage: "folder")
                        .tag(SidebarPlace.folder(name))
                        .dropDestination(for: String.self) { ids, _ in
                            model.perform { try await SessionOrganizer.move(items(Set(ids)), toFolderNamed: name) }
                            return true
                        }
                        .contextMenu {
                            Button("Rename Folder…") { renamingFolder = (name, name) }
                            Button("Delete Folder…", role: .destructive) { deletingFolder = name }
                        }
                }
            } header: {
                HStack {
                    Text("Folders")
                    Spacer()
                    Button("New Folder", systemImage: "plus") { newFolderName = "" }
                        .labelStyle(.iconOnly)
                        .buttonStyle(.borderless)
                        .help("New Folder")
                }
            }
            Section("Runners") {
                ForEach(runners.links) { link in
                    RunnerSidebarItem(link: link)
                }
            }
        }
        .navigationSplitViewColumnWidth(min: 200, ideal: 240)
        .alert("New Folder", isPresented: isPresent($newFolderName)) {
            TextField("Name", text: Binding($newFolderName) ?? .constant(""))
            Button("Create") { createFolder() }
            Button("Cancel", role: .cancel) { newFolderName = nil }
        }
        .alert("Rename Folder", isPresented: Binding(get: { renamingFolder != nil }, set: { if !$0 { renamingFolder = nil } })) {
            TextField("Name", text: Binding(get: { renamingFolder?.new ?? "" }, set: { renamingFolder?.new = $0 }))
            Button("Rename") { renameFolder() }
            Button("Cancel", role: .cancel) { renamingFolder = nil }
        }
        .confirmationDialog(
            "Delete the folder “\(deletingFolder ?? "")”?", isPresented: isPresent($deletingFolder), titleVisibility: .visible
        ) {
            Button("Delete Folder", role: .destructive) {
                guard let name = deletingFolder else { return }
                if model.place == .folder(name) { model.place = .all }
                model.perform { try await SessionOrganizer.deleteFolder(name, on: runners.links) }
            }
        } message: {
            Text("Its sessions stay, outside any folder, on every runner.")
        }
    }

    private var needsYouCount: Int {
        runners.links.reduce(0) { count, link in
            count + link.sessions.byID.values.count { model.needsYou(SessionItem(link: link, summary: $0)) }
        }
    }

    /// Each folder name once, whichever runners have it.
    private var folderNames: [String] {
        var names: [String] = []
        for folder in runners.links.flatMap(\.sessions.folders)
        where !names.contains(where: { $0.localizedCaseInsensitiveCompare(folder.name) == .orderedSame }) {
            names.append(folder.name)
        }
        return names.sorted { $0.localizedStandardCompare($1) == .orderedAscending }
    }

    private func createFolder() {
        let name = newFolderName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard !name.isEmpty else { return }
        model.perform { try await SessionOrganizer.makeFolder(named: name, on: runners.links) }
    }

    private func renameFolder() {
        guard let renaming = renamingFolder else { return }
        let name = renaming.new.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty, name != renaming.old else { return }
        if model.place == .folder(renaming.old) { model.place = .folder(name) }
        model.perform { try await SessionOrganizer.renameFolder(renaming.old, to: name, on: runners.links) }
    }

    private func isPresent(_ value: Binding<String?>) -> Binding<Bool> {
        Binding(get: { value.wrappedValue != nil }, set: { if !$0 { value.wrappedValue = nil } })
    }
}

/// A runner, its connection's state, and its projects, most recently used first.
private struct RunnerSidebarItem: View {
    let link: RunnerLink
    @State private var isExpanded = true
    #if os(macOS)
    @Environment(\.openSettings) private var openSettings
    #endif

    var body: some View {
        DisclosureGroup(isExpanded: $isExpanded) {
            ForEach(projects) { project in
                Label(project.name, systemImage: "folder")
                    .badge(count(in: project))
                    .help(project.path)
                    .tag(SidebarPlace.project(runnerID: link.id, projectId: project.projectId))
            }
        } label: {
            HStack {
                Label(link.name, systemImage: link.isLocal ? "desktopcomputer" : "server.rack")
                Spacer()
                if link.status != .connected {
                    RunnerStatusDot(status: link.status)
                        .help(link.statusSummary)
                }
            }
            .tag(SidebarPlace.runner(link.id))
            #if os(macOS)
            .contextMenu {
                Button("Runner Settings…") { openSettings() }
            }
            #endif
        }
    }

    private var projects: [Project] {
        link.sessions.projects.sorted { ($0.updatedAt ?? .distantPast) > ($1.updatedAt ?? .distantPast) }
    }

    private func count(in project: Project) -> Int {
        link.sessions.byID.values.count { $0.projectId == project.projectId }
    }
}
