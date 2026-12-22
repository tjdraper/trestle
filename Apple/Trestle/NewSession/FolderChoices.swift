import SwiftUI
import TrestleKit

/// The folders a new session can run in: the runner's projects, most recent first, or, once Browse…
/// is chosen, any folder on its computer, in the same place unless `browse` shows them elsewhere.
struct FolderChoices: View {
    let draft: SessionDraft
    var browse: (() -> Void)?
    @Environment(RunnersStore.self) private var runners
    @State private var isBrowsing = false

    var body: some View {
        if isBrowsing, let link {
            FolderBrowser(link: link, startingAt: draft.cwd) { chosen in
                draft.cwd = chosen
                isBrowsing = false
            } onCancel: {
                isBrowsing = false
            }
        } else {
            ChoiceList(
                prompt: "Search Projects",
                choices: Self.choices(projects: link?.sessions.projects ?? [], chosen: draft.cwd),
                selected: draft.cwd,
                emptyText: link?.status == .connected ? "No Projects Yet" : link?.statusSummary ?? "No Runner Chosen"
            ) {
                draft.cwd = $0
            } accessory: {
                Button("Browse…") { if let browse { browse() } else { isBrowsing = true } }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                    .disabled(link?.connection == nil)
                    .help("Choose any folder on \(link?.name ?? "the runner")")
            }
        }
    }

    private var link: RunnerLink? { runners.links.first { $0.id == draft.runnerID } }

    /// The projects, most recent first, after the chosen folder when it isn't one of them yet.
    static func choices(projects: [Project], chosen: String?) -> [Choice] {
        // Projects often share a name, such as several called "scratch", so the path tells them apart.
        let recent = projects.sorted { ($0.updatedAt ?? .distantPast) > ($1.updatedAt ?? .distantPast) }
            .map { Choice(id: $0.path, title: $0.name, detail: $0.path, systemImage: "folder") }
        guard let chosen, !recent.contains(where: { $0.id == chosen }) else { return recent }
        return [Choice(id: chosen, title: (chosen as NSString).lastPathComponent, detail: chosen, systemImage: "folder")] + recent
    }
}
