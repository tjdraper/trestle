import SwiftUI
import TrestleKit

/// Starts a session: on which runner, with which line, in which folder, and its first prompt. A
/// harness keeps a session only once it has a prompt, so the first one is sent with it.
struct NewSessionSheet: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(\.dismiss) private var dismiss
    let onStarted: (SessionReference) -> Void
    @State private var runnerID: String
    @State private var lineId: String?
    @State private var cwd: String?
    @State private var prompt = ""
    @State private var isBrowsing = false
    @State private var isStarting = false
    @State private var failure: String?

    init(runnerID: String?, projectPath: String?, onStarted: @escaping (SessionReference) -> Void) {
        self.onStarted = onStarted
        _runnerID = State(initialValue: runnerID ?? "local")
        _cwd = State(initialValue: projectPath)
    }

    var body: some View {
        Form {
            Picker("Runner", selection: $runnerID) {
                ForEach(runners.links) { link in
                    Text(link.status == .connected ? link.name : "\(link.name) (\(link.statusSummary))")
                        .tag(link.id)
                        .disabled(link.status != .connected)
                }
            }
            // With one agent there's nothing to choose, but a problem with it still shows.
            if let lines = link?.lines, lines.count > 1 {
                Picker("Agent", selection: $lineId) {
                    ForEach(lines) { line in
                        Text(line.status == .running && !line.needsLogin ? line.name : "\(line.name) (\(line.summary))")
                            .tag(Optional(line.lineId))
                            .disabled(line.status != .running || line.needsLogin)
                    }
                }
            } else if let line = link?.lines.first, line.status != .running || line.needsLogin {
                LabeledContent(line.name, value: line.summary)
            }
            LabeledContent("Folder") {
                HStack {
                    Picker("Folder", selection: $cwd) {
                        if cwd == nil { Text("Choose a Folder").tag(String?.none) }
                        ForEach(projects) { project in
                            Text(project.name).tag(Optional(project.path))
                        }
                        if let cwd, !projects.contains(where: { $0.path == cwd }) {
                            Text(cwd).tag(Optional(cwd))
                        }
                    }
                    .labelsHidden()
                    Button("Choose…") { isBrowsing = true }
                        .disabled(link?.connection == nil)
                }
            }
            if let cwd {
                Text(cwd).font(.caption.monospaced()).foregroundStyle(.secondary).textSelection(.enabled)
            }
            Section("Prompt") {
                TextEditor(text: $prompt)
                    .font(.body)
                    .frame(minHeight: 100)
            }
            if let failure {
                Text(failure).foregroundStyle(.red)
            }
        }
        .formStyle(.grouped)
        .sheetTitle("New Session")
        .frame(minWidth: 480, minHeight: 420)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) {
                Button("Start") { start() }
                    .disabled(!canStart)
            }
        }
        .sheet(isPresented: $isBrowsing) {
            if let link {
                FolderBrowser(link: link, startingAt: cwd) { cwd = $0 }
            }
        }
        .onAppear(perform: pickDefaults)
        .onChange(of: runnerID) {
            lineId = nil
            cwd = nil
            pickDefaults()
        }
    }

    private var link: RunnerLink? { runners.links.first { $0.id == runnerID } }

    private var projects: [Project] {
        (link?.sessions.projects ?? []).sorted { ($0.updatedAt ?? .distantPast) > ($1.updatedAt ?? .distantPast) }
    }

    private var canStart: Bool {
        !isStarting && link?.connection != nil && lineId != nil && cwd != nil
            && !prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private func pickDefaults() {
        if link?.status != .connected, let connected = runners.links.first(where: { $0.status == .connected }) {
            runnerID = connected.id
        }
        lineId = lineId ?? link?.lines.first { $0.status == .running && !$0.needsLogin }?.lineId
    }

    private func start() {
        guard let link, let lineId, let cwd else { return }
        isStarting = true
        failure = nil
        Task {
            do {
                let sessionId = try await link.startSession(lineId: lineId, cwd: cwd, prompt: prompt)
                onStarted(SessionReference(runnerID: link.id, sessionId: sessionId))
                dismiss()
            } catch {
                failure = FailureText.describe(error)
            }
            isStarting = false
        }
    }
}

/// The folders on a runner's computer, for choosing where a session runs (spec §7).
private struct FolderBrowser: View {
    @Environment(\.dismiss) private var dismiss
    let link: RunnerLink
    let startingAt: String?
    let onChoose: (String) -> Void
    @State private var folder: BrowsedFolder?
    @State private var failure: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Button("Enclosing Folder", systemImage: "chevron.up") { if let parent = folder?.parent { load(parent) } }
                    .labelStyle(.iconOnly)
                    .disabled(folder?.parent == nil)
                Text(folder?.path ?? "Loading…")
                    .font(.callout.monospaced())
                    .lineLimit(1)
                    .truncationMode(.head)
            }
            .padding()
            List(folder?.folders ?? [], id: \.path) { entry in
                Button {
                    load(entry.path)
                } label: {
                    Label(entry.name, systemImage: "folder")
                }
                .buttonStyle(.plain)
            }
            .overlay {
                if let failure {
                    ContentUnavailableView("Can’t Read This Folder", systemImage: "folder.badge.questionmark", description: Text(failure))
                } else if folder?.folders.isEmpty == true {
                    ContentUnavailableView("No Folders Inside", systemImage: "folder")
                }
            }
        }
        .sheetTitle("Choose a Folder on \(link.name)")
        .frame(minWidth: 460, minHeight: 400)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) {
                Button("Choose") {
                    if let path = folder?.path { onChoose(path) }
                    dismiss()
                }
                .disabled(folder == nil)
            }
        }
        .task { load(startingAt) }
    }

    private func load(_ path: String?) {
        Task {
            do {
                guard let connection = link.connection else { throw ConnectionError.closed }
                folder = try await connection.browse(path)
                failure = nil
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }
}
