import SwiftUI
import TrestleKit

/// Where a new session runs: its runner, agent, and folder, each a list that's always there, in line
/// with the composer below. Side by side where there's room, and otherwise the folders under the
/// other two.
struct PlaceChooser: View {
    let draft: SessionDraft
    let width: TranscriptWidth
    @Environment(RunnersStore.self) private var runners
    @State private var size = CGSize.zero

    var body: some View {
        ScrollView {
            VStack(spacing: 16) {
                #if os(macOS)
                // The window's title says so too, as an iPad's does, so a short window does without.
                if size.height >= 400 {
                    Text("New Session").font(.title2.weight(.semibold))
                }
                #endif
                if size != .zero {
                    lists
                }
            }
            .frame(maxWidth: Self.widest)
            .transcriptColumn(width)
            .padding(.vertical, 16)
            .frame(minHeight: size.height)
        }
        .scrollBounceBehavior(.basedOnSize)
        // Kept as state, since a GeometryReader around the scroll view left its content laid out for
        // the size an iPad first gave it.
        .onGeometryChange(for: CGSize.self, of: \.size, action: { size = $0 })
        .onChange(of: draft.runnerID) {
            draft.runnerChanged(in: runners.links.map(DraftRunner.init))
        }
    }

    /// Past this, a row's text and its checkmark are too far apart to read as one.
    private static let widest: CGFloat = 1100
    private static let spacing: CGFloat = 12

    @ViewBuilder
    private var lists: some View {
        let column = min(size.width - 40, width.points ?? Self.widest)
        if column >= 580 {
            let height = min(max(size.height - 110, 180), 280)
            let side = min(column * 0.27, 240)
            HStack(spacing: Self.spacing) {
                runnerList(height: height).frame(width: side)
                agentList(height: height).frame(width: side)
                folderList(height: height)
            }
        } else {
            let upper: CGFloat = size.height >= 400 ? 140 : 100
            VStack(spacing: Self.spacing) {
                HStack(spacing: Self.spacing) {
                    runnerList(height: upper)
                    agentList(height: upper)
                }
                folderList(height: min(max(size.height - 290, 180), 280))
            }
        }
    }

    private func runnerList(height: CGFloat) -> some View {
        ChoiceSection(title: "Runner", height: height) {
            RunnerChoices(draft: draft)
        }
    }

    private func agentList(height: CGFloat) -> some View {
        ChoiceSection(title: "Agent", height: height) {
            AgentChoices(draft: draft)
        }
    }

    private func folderList(height: CGFloat) -> some View {
        ChoiceSection(title: "Folder", height: height) {
            // Another runner has other folders, so its list starts over, search and all.
            FolderChoices(draft: draft).id(draft.runnerID)
        }
    }
}

struct ChoiceSection<Content: View>: View {
    let title: String
    /// Nil to fill the room there is.
    var height: CGFloat?
    @ViewBuilder let content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title).font(.callout.weight(.semibold)).foregroundStyle(.secondary).padding(.leading, 4)
            content
                .frame(height: height)
                .choiceBorder()
        }
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(title)
    }
}

extension View {
    func choiceBorder() -> some View {
        clipShape(.rect(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(.separator))
    }
}

extension RunnerLink {
    var symbol: String { isLocal ? "desktopcomputer" : "server.rack" }
}

struct RunnerChoices: View {
    let draft: SessionDraft
    var onChoose: (() -> Void)?
    @Environment(RunnersStore.self) private var runners

    var body: some View {
        ChoiceList(prompt: "Search Runners", choices: choices, selected: draft.runnerID, emptyText: "No Runners") {
            draft.runnerID = $0
            onChoose?()
        }
    }

    private var choices: [Choice] {
        runners.links.map { link in
            let isConnected = link.status == .connected
            return Choice(
                id: link.id, title: link.name, detail: isConnected ? nil : link.statusSummary,
                systemImage: link.symbol, isEnabled: isConnected
            )
        }
    }
}

struct AgentChoices: View {
    let draft: SessionDraft
    var onChoose: (() -> Void)?
    @Environment(RunnersStore.self) private var runners

    private var link: RunnerLink? { runners.links.first { $0.id == draft.runnerID } }

    var body: some View {
        ChoiceList(
            prompt: "Search Agents", choices: choices, selected: draft.lineId,
            emptyText: link?.status == .connected ? "No Agents" : link?.statusSummary ?? "No Runner Chosen"
        ) {
            draft.lineId = $0
            onChoose?()
        }
    }

    private var choices: [Choice] {
        (link?.lines ?? []).map { line in
            let isUsable = line.status == .running && !line.needsLogin
            return Choice(
                id: line.lineId, title: line.name, detail: isUsable ? nil : line.summary, systemImage: "terminal",
                icon: line.icon, isEnabled: isUsable
            )
        }
    }
}
