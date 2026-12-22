#if os(iOS)
import SwiftUI
import TrestleKit

/// Any folder on a runner's computer, chosen on iPhone as in Files: its folders from home, a tap
/// moving into one, or a path typed or pasted in at the top. The Mac and iPad type a path with its
/// folders listed below it instead (`FolderBrowser`).
struct FolderBrowserSheet: View {
    let link: RunnerLink
    let onChoose: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var folders: [String] = []
    @State private var home: String?
    @State private var failure: String?

    var body: some View {
        NavigationStack(path: $folders) {
            Group {
                if let home {
                    listing(home)
                } else if let failure {
                    ContentUnavailableView("Can’t List Folders", systemImage: "folder.badge.questionmark", description: Text(failure))
                } else {
                    ProgressView()
                }
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel", role: .cancel) { dismiss() }
                }
            }
            .navigationDestination(for: String.self, destination: listing)
        }
        .task {
            do {
                home = try await link.connection?.browse().path
                if home == nil { failure = "\(link.name) isn’t connected." }
            } catch {
                failure = link.browsingFailure(error)
            }
        }
    }

    private func listing(_ path: String) -> some View {
        FolderListing(link: link, path: path, home: home) { folders.append($0) } onChoose: { chosen in
            onChoose(chosen)
            dismiss()
        }
    }
}

/// One folder's folders, each a tap into it, with Choose for the folder itself.
private struct FolderListing: View {
    let link: RunnerLink
    let path: String
    let home: String?
    let onOpen: (String) -> Void
    let onChoose: (String) -> Void
    @State private var typed: String
    @State private var typedFailure: String?
    @State private var listing: BrowsedFolder?
    @State private var failure: String?

    init(link: RunnerLink, path: String, home: String?, onOpen: @escaping (String) -> Void, onChoose: @escaping (String) -> Void) {
        self.link = link
        self.path = path
        self.home = home
        self.onOpen = onOpen
        self.onChoose = onChoose
        _typed = State(initialValue: path)
    }

    var body: some View {
        List {
            Section {
                ForEach(names, id: \.self) { name in
                    NavigationLink(value: (path as NSString).appendingPathComponent(name)) {
                        Label(name, systemImage: "folder")
                    }
                }
            } header: {
                pathField.textCase(nil).padding(.bottom, 8)
            }
        }
        .overlay {
            if let failure {
                ContentUnavailableView("No Folder Here", systemImage: "folder.badge.questionmark", description: Text(failure))
            } else if listing == nil {
                ProgressView()
            } else if names.isEmpty {
                ContentUnavailableView("No Folders Inside", systemImage: "folder")
            }
        }
        .navigationTitle(path == "/" ? "/" : (path as NSString).lastPathComponent)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button("Choose") { onChoose(path) }
                    .buttonStyle(.borderedProminent)
                    .disabled(listing == nil)
            }
        }
        .onChange(of: typed) { typedFailure = nil }
        .task(id: path) {
            do {
                listing = try await link.connection?.browse(path)
                failure = listing == nil ? "\(link.name) isn’t connected." : nil
            } catch {
                failure = link.browsingFailure(error)
            }
        }
    }

    private var pathField: some View {
        VStack(alignment: .leading, spacing: 6) {
            TextField("Path", text: $typed, prompt: Text(verbatim: "~/projects/website"))
                .accessibilityLabel("Path")
                .font(.callout.monospaced())
                .foregroundStyle(Color.primary)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .submitLabel(.go)
                .onSubmit(openTyped)
                .padding(.horizontal, 14)
                .frame(height: 44)
                .background(.fill.tertiary, in: .rect(cornerRadius: 12))
            if let typedFailure {
                Text(typedFailure).font(.callout).foregroundStyle(.red)
            }
        }
        .listRowInsets(EdgeInsets())
    }

    /// Opens the folder typed, once the runner says it's one it can read.
    private func openTyped() {
        guard let connection = link.connection else { return }
        let wanted = TypedPath.expanded(typed.trimmingCharacters(in: .whitespaces), home: home)
        Task {
            do {
                let found = try await connection.browse(wanted).path
                if found != path { onOpen(found) }
            } catch {
                typedFailure = link.browsingFailure(error)
            }
        }
    }

    /// Hidden folders stay out of the way, as in Files.
    private var names: [String] {
        (listing?.folders.map(\.name) ?? []).filter { !$0.hasPrefix(".") }
            .sorted { $0.localizedStandardCompare($1) == .orderedAscending }
    }
}
#endif
