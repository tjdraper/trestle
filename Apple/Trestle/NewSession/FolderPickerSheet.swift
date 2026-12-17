#if os(iOS)
import SwiftUI
import TrestleKit

/// Where a new session runs, chosen on iPad and iPhone as in Files: the runner's projects, most
/// recent first, then its folders from home, a tap moving into one, or a path pasted in. The Mac
/// types a path with its folders listed below it instead (`FolderBrowser`).
struct FolderPickerSheet: View {
    let link: RunnerLink
    let onChoose: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var folders: [String] = []
    @State private var home: String?
    @State private var typed = ""
    @State private var failure: String?

    var body: some View {
        NavigationStack(path: $folders) {
            List {
                Section {
                    TextField("Path", text: $typed, prompt: Text(verbatim: "~/projects/website"))
                        .font(.body.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .submitLabel(.go)
                        .onSubmit(goToTyped)
                    if let failure {
                        Text(failure).font(.callout).foregroundStyle(.red)
                    }
                }
                if !projects.isEmpty {
                    Section("Projects") {
                        ForEach(projects) { project in
                            Button { choose(project.path) } label: {
                                FolderRow(name: project.name, path: project.path)
                            }
                            .tint(.primary)
                        }
                    }
                }
                Section {
                    NavigationLink(value: home ?? "/") {
                        Label("Browse \(link.name)", systemImage: "folder")
                    }
                    .disabled(home == nil)
                }
            }
            .navigationTitle("Choose a Folder")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: String.self) { path in
                FolderListing(link: link, path: path) { choose($0) }
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel", role: .cancel) { dismiss() }
                }
            }
        }
        .task { home = try? await link.connection?.browse().path }
        .onChange(of: typed) { failure = nil }
    }

    private var projects: [Project] {
        link.sessions.projects.sorted { ($0.updatedAt ?? .distantPast) > ($1.updatedAt ?? .distantPast) }
    }

    /// Opens the folder typed, once the runner says it's one it can read.
    private func goToTyped() {
        guard let connection = link.connection else { return }
        let path = TypedPath.expanded(typed.trimmingCharacters(in: .whitespaces), home: home)
        Task {
            do {
                folders.append(try await connection.browse(path).path)
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }

    private func choose(_ path: String) {
        onChoose(path)
        dismiss()
    }
}

/// A folder's name, with where it is below it on one line, cut short in the middle.
private struct FolderRow: View {
    let name: String
    let path: String

    var body: some View {
        Label {
            VStack(alignment: .leading, spacing: 2) {
                Text(name)
                Text(path).font(.caption).foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
            }
        } icon: {
            Image(systemName: "folder")
        }
    }
}

/// One folder's folders, each a tap into it, with Choose for the folder itself.
private struct FolderListing: View {
    let link: RunnerLink
    let path: String
    let onChoose: (String) -> Void
    @State private var listing: BrowsedFolder?
    @State private var failure: String?

    var body: some View {
        List {
            ForEach(names, id: \.self) { name in
                NavigationLink(value: (path as NSString).appendingPathComponent(name)) {
                    Label(name, systemImage: "folder")
                }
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
            }
        }
        .task(id: path) {
            do {
                listing = try await link.connection?.browse(path)
                failure = listing == nil ? "\(link.name) isn't connected." : nil
            } catch {
                failure = FailureText.describe(error)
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
