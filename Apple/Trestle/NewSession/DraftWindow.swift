import SwiftUI
import TrestleKit

/// A new session in a tab of its own: the runner, the agent, and the folder in the middle of the
/// empty transcript, and the composer below them. The first send starts the session, and the tab
/// turns into the session's tab in place, keeping its window and position.
struct DraftWindow: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Binding var reference: SessionReference?
    @State private var draft: SessionDraft?
    /// The prompt an iPhone or iPad window keeps for this new session, so it outlasts the screen.
    var keptPrompt: PromptDraft?
    @State private var ownPrompt = PromptDraft()
    @State private var openedFromApp = false
    @AppStorage(TranscriptWidth.defaultKey) private var width = TranscriptWidth.standard

    private var prompt: PromptDraft { keptPrompt ?? ownPrompt }

    var body: some View {
        Group {
            if let draft {
                #if os(iOS)
                if UIDevice.current.userInterfaceIdiom == .phone {
                    phoneLayout(draft)
                } else {
                    stack(draft)
                }
                #else
                stack(draft)
                #endif
            } else {
                Color.clear
            }
        }
        .background(TranscriptBackground.color)
        .takesDroppedFiles(attachingTo: Bindable(prompt).attachments, editor: prompt.editor)
        .navigationTitle("New Session")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackgroundVisibility(.visible, for: .navigationBar)
        // Inside the keyboard avoidance, which finds the room above the keyboard the limit comes from.
        .limitsComposerHeight()
        .avoidsOnlyDockedKeyboard()
        .quickSwitcher()
        #endif
        .focusedSceneValueInFront(\.newSessionPlace, draft.map { DraftPlace(runnerID: $0.runnerID, path: $0.cwd) })
        #if os(macOS)
        .frame(minWidth: 520, minHeight: 400)
        .background(DraftTabWindow(tabs: tabs, joinsFront: openedFromApp))
        #endif
        .onAppear {
            guard draft == nil else { return }
            let place = tabs.takeDraftPlace()
            openedFromApp = place != nil
            let draft = SessionDraft(place)
            draft.pickDefaults(in: draftRunners)
            self.draft = draft
        }
        .onChange(of: draftRunners) { _, runners in
            draft?.pickDefaults(in: runners)
        }
        .onChange(of: draft?.reference) { _, started in
            if let started { reference = started }
        }
    }

    private func stack(_ draft: SessionDraft) -> some View {
        VStack(spacing: 0) {
            DraftPlacePickers(draft: draft)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            if let link = connectedLink(draft) {
                Composer(link: link, target: .draft(draft), width: width, prompt: prompt)
            }
        }
    }

    #if os(iOS)
    /// The composer a session on iPhone has, as a pill until it's tapped.
    private func phoneLayout(_ draft: SessionDraft) -> some View {
        PhoneFloatingFoot { covered in
            DraftPlacePickers(draft: draft)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .padding(.bottom, covered)
        } foot: {
            if let link = connectedLink(draft) {
                PhoneComposer(
                    link: link, target: .draft(draft), prompt: prompt
                )
            }
        }
    }
    #endif

    private var draftRunners: [DraftRunner] { runners.links.map(DraftRunner.init) }

    private func connectedLink(_ draft: SessionDraft) -> RunnerLink? {
        runners.links.first { $0.id == draft.runnerID && $0.status == .connected }
    }
}

/// The runner, the agent when the runner has more than one, and the folder, as menus. The folder
/// menu's Other Folder… shows the folder browser in place, below it.
private struct DraftPlacePickers: View {
    @Environment(RunnersStore.self) private var runners
    @Bindable var draft: SessionDraft
    @State private var isBrowsing = false

    var body: some View {
        VStack(spacing: 14) {
            #if os(macOS)
            // An iPad's toolbar says so already.
            Text("New Session").font(.title2.weight(.semibold))
            #endif
            Grid(alignment: .leading, horizontalSpacing: 10, verticalSpacing: 10) {
                GridRow {
                    Text("Runner").foregroundStyle(.secondary).gridColumnAlignment(.trailing)
                    runnerPicker
                }
                if let lines = link?.lines, lines.count > 1 {
                    GridRow {
                        Text("Agent").foregroundStyle(.secondary)
                        Picker("Agent", selection: $draft.lineId) {
                            ForEach(lines) { line in
                                Text(line.status == .running && !line.needsLogin ? line.name : "\(line.name) (\(line.summary))")
                                    .tag(Optional(line.lineId))
                                    .disabled(line.status != .running || line.needsLogin)
                            }
                        }
                        .labelsHidden()
                    }
                }
                GridRow {
                    Text("Folder").foregroundStyle(.secondary)
                    #if os(macOS)
                    folderMenu
                    #else
                    folderButton
                    #endif
                }
            }
            .frame(maxWidth: 380)
            // With one agent there's nothing to choose, but a problem with it still shows.
            if let line = link?.lines.first, link?.lines.count == 1, line.status != .running || line.needsLogin {
                Text("\(line.name): \(line.summary)").font(.callout).foregroundStyle(.secondary)
            }
            #if os(macOS)
            if isBrowsing, let link {
                FolderBrowser(link: link, startingAt: draft.cwd) { chosen in
                    draft.cwd = chosen
                    isBrowsing = false
                } onCancel: {
                    isBrowsing = false
                }
                .frame(width: 460, height: 300)
            }
            #endif
        }
        .padding()
        #if os(iOS)
        .sheet(isPresented: $isBrowsing) {
            if let link {
                FolderPickerSheet(link: link) { draft.cwd = $0 }
            }
        }
        #endif
        .onChange(of: draft.runnerID) {
            isBrowsing = false
            draft.runnerChanged(in: runners.links.map(DraftRunner.init))
        }
    }

    private var link: RunnerLink? { runners.links.first { $0.id == draft.runnerID } }

    private var projects: [Project] {
        (link?.sessions.projects ?? []).sorted { ($0.updatedAt ?? .distantPast) > ($1.updatedAt ?? .distantPast) }
    }

    private var runnerPicker: some View {
        let picker = Picker("Runner", selection: $draft.runnerID) {
            ForEach(runners.links) { link in
                Text(link.status == .connected ? link.name : "\(link.name) (\(link.statusSummary))")
                    .tag(link.id)
                    .disabled(link.status != .connected)
            }
        }
        .labelsHidden()
        #if os(macOS)
        return picker
        #else
        return Menu {
            picker.pickerStyle(.inline)
        } label: {
            MenuLabel(text: link?.name ?? "Choose a Runner")
        }
        .buttonStyle(.bordered)
        #endif
    }

    #if os(iOS)
    private var folderButton: some View {
        Button { isBrowsing = true } label: {
            MenuLabel(text: draft.cwd.map { ($0 as NSString).lastPathComponent } ?? "Choose a Folder")
        }
        .buttonStyle(.bordered)
        .disabled(link?.connection == nil)
    }
    #endif

    private var folderMenu: some View {
        Menu {
            ForEach(projects) { project in
                // Projects often share a name, such as several called "scratch", so the path tells them apart.
                Button { draft.cwd = project.path } label: {
                    Text(project.name)
                    Text(project.path)
                }
            }
            if !projects.isEmpty { Divider() }
            Button("Other Folder…") { isBrowsing = true }
                .disabled(link?.connection == nil)
        } label: {
            Text(draft.cwd.map { ($0 as NSString).lastPathComponent } ?? "Choose a Folder")
        }
        .help(draft.cwd ?? "Choose the folder the session runs in")
    }
}

#if os(iOS)
/// A choice's current value, with the arrows that say a tap changes it.
private struct MenuLabel: View {
    let text: String

    var body: some View {
        HStack(spacing: 4) {
            Text(text)
            Image(systemName: "chevron.up.chevron.down").font(.caption2.weight(.semibold))
        }
    }
}
#endif

#if os(macOS)
/// Makes a draft's window one of the session tabs, and puts one opened from the app beside the
/// tabs in front. One opened from the tab bar's + is among them already.
private struct DraftTabWindow: NSViewRepresentable {
    let tabs: SessionTabs
    let joinsFront: Bool

    func makeNSView(context _: Context) -> DraftTabWindowView { DraftTabWindowView(tabs: tabs) }

    func updateNSView(_ view: DraftTabWindowView, context _: Context) {
        view.joinsFront = joinsFront
    }

    final class DraftTabWindowView: NSView {
        private let tabs: SessionTabs
        var joinsFront = false

        init(tabs: SessionTabs) {
            self.tabs = tabs
            super.init(frame: .zero)
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) { fatalError("not used") }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard let window else { return }
            window.tabbingIdentifier = SessionTabs.tabbingIdentifier
            // Once SwiftUI has put the window on screen, since a tab joins a window that's showing.
            DispatchQueue.main.async { [weak self, weak window] in
                guard let self, let window, joinsFront else { return }
                tabs.addDraftToTabs(window)
            }
        }
    }
}
#endif
