#if os(iOS)
import SwiftUI
import TrestleKit

/// Where a new session runs, on iPhone, whose screen has room for one list above the composer: the
/// folders, which change most often. The runner and the agent are rows above it, each opening its
/// list in a sheet. While the composer is open there's no room for the list, so the folder is a row
/// too, and tapping it puts the composer away.
struct PhonePlaceChooser: View {
    let draft: SessionDraft
    let isComposing: Bool
    @Environment(RunnersStore.self) private var runners
    @State private var choosing: Place?

    private enum Place: Identifiable {
        case runner, agent, folder
        var id: Self { self }
    }

    var body: some View {
        VStack(spacing: 16) {
            VStack(spacing: 0) {
                row("Runner", value: link?.name, symbol: link?.symbol ?? "server.rack") { choosing = .runner }
                Divider().padding(.leading, 44)
                row("Agent", value: agent?.name, symbol: "terminal", icon: agent?.icon) { choosing = .agent }
                    .disabled(link?.lines.isEmpty != false)
                if isComposing {
                    Divider().padding(.leading, 44)
                    row(
                        "Folder", value: draft.cwd.map { ($0 as NSString).lastPathComponent }, symbol: "folder",
                        action: putKeyboardAway
                    )
                }
            }
            .choiceBorder()
            if isComposing {
                Spacer(minLength: 0)
            } else {
                ChoiceSection(title: "Folder") {
                    // Another runner has other folders, so its list starts over, search and all.
                    FolderChoices(draft: draft) {
                        // Or the search field takes the keyboard back as the sheet closes.
                        putKeyboardAway()
                        choosing = .folder
                    }
                    .id(draft.runnerID)
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .sheet(item: $choosing) { place in
            switch place {
            case .runner:
                ChoiceSheet(title: "Choose a Runner") { RunnerChoices(draft: draft) { choosing = nil } }
            case .agent:
                ChoiceSheet(title: "Choose an Agent") { AgentChoices(draft: draft) { choosing = nil } }
            case .folder:
                if let link { FolderBrowserSheet(link: link) { draft.cwd = $0 } }
            }
        }
        .onChange(of: draft.runnerID) {
            draft.runnerChanged(in: runners.links.map(DraftRunner.init))
        }
    }

    private var link: RunnerLink? { runners.links.first { $0.id == draft.runnerID } }

    private var agent: Line? { link?.lines.first { $0.lineId == draft.lineId } }

    private func putKeyboardAway() {
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
    }

    private func row(
        _ title: String, value: String?, symbol: String, icon: Line.Icon? = nil, action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            HStack(spacing: 10) {
                ChoiceIcon(symbol: symbol, icon: icon)
                Text(title)
                Spacer(minLength: 12)
                Text(value ?? "Choose").foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
                Image(systemName: "chevron.up.chevron.down").font(.caption.weight(.semibold)).foregroundStyle(.tertiary)
            }
            .padding(.horizontal, 14)
            .frame(height: 48)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
    }
}

private struct ChoiceSheet<Content: View>: View {
    let title: String
    @ViewBuilder let content: Content
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            content
                .navigationTitle(title)
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel", role: .cancel) { dismiss() }
                    }
                }
        }
        .presentationDetents([.medium, .large])
    }
}
#endif
