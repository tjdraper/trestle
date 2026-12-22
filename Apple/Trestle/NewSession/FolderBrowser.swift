import SwiftUI
import TrestleKit

/// Chooses a folder on a runner's computer (spec §7), as Locus Git Gui's Open over SSH does: the
/// path is typed, the folders in the part typed so far are listed below it, filtered by the last
/// part, and clicking one goes into it. The arrows highlight a row while the path keeps focus, and
/// Return goes into the highlighted one, or chooses the path when none is. It takes the place of the
/// project list it opens from, and Projects goes back to that.
struct FolderBrowser: View {
    let link: RunnerLink
    let startingAt: String?
    let onChoose: (String) -> Void
    let onCancel: () -> Void
    @State private var path = ""
    @State private var selection: TextSelection?
    @State private var home: String?
    @State private var listing: BrowsedFolder?
    @State private var listingFailure: String?
    @State private var choosingFailure: String?
    @State private var isChoosing = false
    /// The row the arrows moved to, by its place in `rows`.
    @State private var highlighted: Int?
    @FocusState private var isPathFocused: Bool

    var body: some View {
        VStack(spacing: 0) {
            ChoiceField(systemImage: "folder") {
                TextField("Path", text: $path, selection: $selection, prompt: Text(verbatim: "~/projects/website"))
                    .font(.body.monospaced())
                    .autocorrectionDisabled()
                    #if os(iOS)
                    .textInputAutocapitalization(.never)
                    #endif
                    .focused($isPathFocused)
                    .onSubmit { if let row = highlightedRow { path = row.path } else { choose() } }
                    .onKeyPress(.downArrow) { move(by: 1) }
                    .onKeyPress(.upArrow) { move(by: -1) }
                    .onKeyPress(.escape) {
                        onCancel()
                        return .handled
                    }
            }
            Divider()
            folders
            Divider()
            if let choosingFailure {
                Text(choosingFailure)
                    .font(.caption)
                    .foregroundStyle(.red)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding([.horizontal, .top], 10)
            }
            HStack(spacing: 8) {
                Button("Projects", systemImage: "chevron.backward", action: onCancel)
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                    .help("Go back to the runner's projects")
                Spacer(minLength: 0)
                Button("Choose", action: choose)
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                    .disabled(isChoosing || path.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 7)
        }
        .task { await start() }
        .task(id: typed.folder) { await list() }
        .onChange(of: path) {
            choosingFailure = nil
            highlighted = nil
        }
    }

    private var folders: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 2) {
                    ForEach(Array(rows.enumerated()), id: \.element.path) { index, row in
                        Button { path = row.path } label: {
                            ChoiceListRow(
                                choice: Choice(id: row.path, title: row.name, systemImage: row.systemImage),
                                isHighlighted: index == highlighted
                            )
                        }
                        .buttonStyle(.plain)
                    }
                    if listing != nil, listingFailure == nil, suggestions.isEmpty {
                        Text(typed.name.isEmpty ? "No folders inside" : "No matching folders")
                            .foregroundStyle(.secondary)
                            .padding(.top, 8)
                    }
                }
                .padding(6)
            }
            .frame(maxHeight: .infinity)
            .onChange(of: highlighted) { _, index in
                if let index, rows.indices.contains(index) { proxy.scrollTo(rows[index].path) }
            }
        }
        .overlay {
            if let listingFailure {
                Text(listingFailure).foregroundStyle(.secondary).multilineTextAlignment(.center).padding()
            }
        }
    }

    private struct Row {
        let name: String
        let systemImage: String
        /// What the path becomes when the row is used.
        let path: String
    }

    private var rows: [Row] {
        let parent = typed.parentFolder(home: home).map { Row(name: "..", systemImage: "arrow.turn.left.up", path: $0) }
        return [parent].compactMap(\.self) + suggestions.map { Row(name: $0, systemImage: "folder", path: typed.folder + $0 + "/") }
    }

    private var highlightedRow: Row? {
        highlighted.flatMap { rows.indices.contains($0) ? rows[$0] : nil }
    }

    /// Moves the highlight, from the top row the first time, and stops at either end.
    private func move(by step: Int) -> KeyPress.Result {
        guard !rows.isEmpty else { return .ignored }
        highlighted = highlighted.map { min(max($0 + step, 0), rows.count - 1) } ?? (step > 0 ? 0 : rows.count - 1)
        return .handled
    }

    private var typed: TypedPath { TypedPath(path) }

    private var suggestions: [String] {
        typed.suggestions(from: listing?.folders.map(\.name) ?? [])
    }

    private func start() async {
        guard let connection = link.connection else { return }
        home = try? await connection.browse().path
        let start = startingAt ?? home
        path = start.map { $0.hasSuffix("/") ? $0 : $0 + "/" } ?? "~/"
        #if os(macOS)
        isPathFocused = true
        // Focusing the field selects all of it, which shows a long path's start rather than its end.
        try? await Task.sleep(for: .milliseconds(50))
        selection = TextSelection(insertionPoint: path.endIndex)
        #endif
    }

    private func list() async {
        guard let connection = link.connection, !typed.folder.isEmpty else { return }
        do {
            listing = try await connection.browse(TypedPath.expanded(typed.folder, home: home))
            listingFailure = nil
        } catch {
            listing = nil
            listingFailure = link.browsingFailure(error)
        }
    }

    /// Chooses the path as typed, once the runner says it's a folder it can read.
    private func choose() {
        guard let connection = link.connection else { return }
        var chosen = TypedPath.expanded(path.trimmingCharacters(in: .whitespaces), home: home)
        if chosen.count > 1, chosen.hasSuffix("/") { chosen.removeLast() }
        isChoosing = true
        Task {
            do {
                onChoose(try await connection.browse(chosen).path)
            } catch {
                choosingFailure = link.browsingFailure(error)
            }
            isChoosing = false
        }
    }
}

extension RunnerLink {
    /// The runner refuses a path only for not being a folder it can read, and says so in terms of the
    /// request rather than of what a person typed.
    func browsingFailure(_ error: any Error) -> String {
        error is ProtocolError ? "\(name) can’t find or open a folder there." : FailureText.describe(error)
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
        let full = Self.expanded(folder, home: home)
        guard full != "/", full.hasPrefix("/") else { return nil }
        let withoutSlash = full.dropLast()
        guard let slash = withoutSlash.lastIndex(of: "/") else { return nil }
        return String(withoutSlash[...slash])
    }

    /// `~` is the runner's home folder, since the runner takes only absolute paths.
    static func expanded(_ path: String, home: String?) -> String {
        guard let home, path == "~" || path.hasPrefix("~/") else { return path }
        return home + path.dropFirst()
    }
}
