import SwiftUI

/// Every runner the app uses, with the chosen one's lines, devices, and settings.
struct RunnersWindow: View {
    @Environment(RunnersStore.self) private var runners
    @State private var selection: RunnerLink.ID?
    @State private var isAddingRunner = false

    var body: some View {
        NavigationSplitView {
            List(runners.links, selection: $selection) { link in
                RunnerRow(link: link)
            }
            .navigationTitle("Runners")
            .navigationSplitViewColumnWidth(min: 200, ideal: 240)
            .toolbar {
                Button("Add Runner", systemImage: "plus") { isAddingRunner = true }
                    .help("Pair with a runner on another computer")
            }
            .safeAreaInset(edge: .bottom) {
                if let failure = runners.loadFailure {
                    Text(failure).font(.callout).foregroundStyle(.secondary).padding()
                }
            }
        } detail: {
            if let link = runners.links.first(where: { $0.id == selection }) {
                RunnerDetailView(link: link)
            } else {
                ContentUnavailableView("No Runner Selected", systemImage: "server.rack")
            }
        }
        .frame(minWidth: 720, minHeight: 480)
        .sheet(isPresented: $isAddingRunner) {
            AddRunnerSheet { selection = $0.id }
        }
        .onAppear { selection = selection ?? runners.links.first?.id }
        .onChange(of: runners.links.map(\.id)) { _, ids in
            if selection.map(ids.contains) != true { selection = ids.first }
        }
    }
}

private struct RunnerRow: View {
    let link: RunnerLink

    var body: some View {
        HStack {
            RunnerStatusDot(status: link.status)
            VStack(alignment: .leading) {
                Text(link.name)
                Text(link.isLocal ? "This Mac" : link.statusSummary)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }
}

struct RunnerStatusDot: View {
    let status: RunnerLink.Status

    var body: some View {
        Circle()
            .fill(color)
            .frame(width: 8, height: 8)
            .accessibilityLabel(label)
    }

    private var color: Color {
        switch status {
        case .connected: .green
        case .connecting: .yellow
        case .unreachable: .gray
        case .refused: .red
        }
    }

    private var label: String {
        switch status {
        case .connected: "Connected"
        case .connecting: "Connecting"
        case .unreachable: "Not reachable"
        case .refused: "Refused"
        }
    }
}

extension RunnerLink {
    var statusSummary: String {
        switch status {
        case .connected: "Connected"
        case .connecting: "Connecting…"
        case .unreachable: "Not reachable"
        case .refused: "Needs pairing again"
        }
    }
}
