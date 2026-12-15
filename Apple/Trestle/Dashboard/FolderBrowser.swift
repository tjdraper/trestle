import SwiftUI
import TrestleKit

/// Chooses a folder on a runner's computer (spec §7), as Locus Git Gui's Open over SSH does: the
/// path is typed, the folders in the part typed so far are listed below it, filtered by the last
/// part, and clicking one goes into it.
struct FolderBrowser: View {
    @Environment(\.dismiss) private var dismiss
    let link: RunnerLink
    let startingAt: String?
    let onChoose: (String) -> Void
    @State private var path = ""
    @State private var home: String?
    @State private var listing: BrowsedFolder?
    @State private var listingFailure: String?
    @State private var choosingFailure: String?
    @State private var isChoosing = false
    @FocusState private var isPathFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            TextField("Path", text: $path, prompt: Text(verbatim: "~/projects/website"))
                .textFieldStyle(.roundedBorder)
                .font(.body.monospaced())
                .focused($isPathFocused)
                .onSubmit(choose)
                .padding(.horizontal)
            if let choosingFailure {
                Text(choosingFailure).font(.callout).foregroundStyle(.red).padding(.horizontal)
            }
            List {
                if let parent = typed.parentFolder(home: home) {
                    row(name: "..", systemImage: "arrow.turn.left.up") { path = parent }
                }
                ForEach(suggestions, id: \.self) { name in
                    row(name: name, systemImage: "folder") { path = typed.folder + name + "/" }
                }
                if listing != nil, listingFailure == nil, suggestions.isEmpty {
                    Text(typed.name.isEmpty ? "No folders inside" : "No matching folders").foregroundStyle(.secondary)
                }
            }
            .overlay {
                if let listingFailure {
                    ContentUnavailableView("No Folder Here", systemImage: "folder.badge.questionmark", description: Text(listingFailure))
                }
            }
        }
        .padding(.top, 8)
        .sheetTitle("Choose a Folder on \(link.name)")
        .frame(minWidth: 460, minHeight: 400)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) {
                Button("Choose", action: choose)
                    .disabled(isChoosing || path.trimmingCharacters(in: .whitespaces).isEmpty)
            }
        }
        .task { await start() }
        .task(id: typed.folder) { await list() }
        .onChange(of: path) { choosingFailure = nil }
    }

    private var typed: TypedPath { TypedPath(path) }

    private var suggestions: [String] {
        typed.suggestions(from: listing?.folders.map(\.name) ?? [])
    }

    /// The whole row takes the click, not only its text.
    private func row(name: String, systemImage: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Label(name, systemImage: systemImage)
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(.rect)
        }
        .buttonStyle(.plain)
    }

    private func start() async {
        guard let connection = link.connection else { return }
        home = try? await connection.browse().path
        let start = startingAt ?? home
        path = start.map { $0.hasSuffix("/") ? $0 : $0 + "/" } ?? "~/"
        isPathFocused = true
    }

    private func list() async {
        guard let connection = link.connection, !typed.folder.isEmpty else { return }
        do {
            listing = try await connection.browse(typed.expanded(typed.folder, home: home))
            listingFailure = nil
        } catch {
            listing = nil
            listingFailure = FailureText.describe(error)
        }
    }

    /// Chooses the path as typed, once the runner says it's a folder it can read.
    private func choose() {
        guard let connection = link.connection else { return }
        var chosen = typed.expanded(path.trimmingCharacters(in: .whitespaces), home: home)
        if chosen.count > 1, chosen.hasSuffix("/") { chosen.removeLast() }
        isChoosing = true
        Task {
            do {
                onChoose(try await connection.browse(chosen).path)
                dismiss()
            } catch {
                choosingFailure = FailureText.describe(error)
            }
            isChoosing = false
        }
    }
}

/// A path as it's typed: the folder up to its last `/`, whose folders are listed, and the start of
/// a name in it, which filters them.
struct TypedPath {
    /// Up to and including the last `/`, or empty while nothing has one.
    let folder: String
    let name: String

    init(_ typed: String) {
        if typed == "~" {
            folder = "~/"
            name = ""
        } else if let slash = typed.lastIndex(of: "/") {
            folder = String(typed[...slash])
            name = String(typed[typed.index(after: slash)...])
        } else {
            folder = ""
            name = typed
        }
    }

    /// Names that start with what's typed first, then names that hold it, each in name order.
    /// Hidden folders show only once a `.` is typed.
    func suggestions(from names: [String]) -> [String] {
        let shown = names.filter { name.hasPrefix(".") || !$0.hasPrefix(".") }
        guard !name.isEmpty else { return shown }
        let starting = shown.filter { $0.range(of: name, options: [.caseInsensitive, .diacriticInsensitive, .anchored]) != nil }
        let holding = shown.filter { !starting.contains($0) && $0.localizedStandardContains(name) }
        return starting + holding
    }

    /// The folder above the typed one, once it's typed up to its last `/`.
    func parentFolder(home: String?) -> String? {
        guard name.isEmpty, !folder.isEmpty else { return nil }
        let full = expanded(folder, home: home)
        guard full != "/", full.hasPrefix("/") else { return nil }
        let withoutSlash = full.dropLast()
        guard let slash = withoutSlash.lastIndex(of: "/") else { return nil }
        return String(withoutSlash[...slash])
    }

    /// `~` is the runner's home folder, since the runner takes only absolute paths.
    func expanded(_ path: String, home: String?) -> String {
        guard let home, path == "~" || path.hasPrefix("~/") else { return path }
        return home + path.dropFirst()
    }
}
