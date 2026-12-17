#if os(iOS)
import SwiftUI
import TrestleKit

/// The permission requests and forms a session waits on, answered from the dashboard without
/// opening it. It follows the session without reading it, so it stays unread, and closes once
/// nothing waits.
struct QuickAnswerSheet: View {
    let item: SessionItem

    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openWindow) private var openWindow
    @State private var follower: SessionFollower?
    @State private var viewer = UUID()
    /// Whether it has shown a request, so the sheet closes only once one is answered, and not while
    /// the session is still replaying.
    @State private var hasShownWaiting = false

    var body: some View {
        NavigationStack {
            content
                .navigationTitle(item.title)
                .navigationSubtitle(item.link.name)
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Close", systemImage: "xmark") { dismiss() }
                    }
                    ToolbarItem(placement: .primaryAction) {
                        Button("Open Session") {
                            dismiss()
                            tabs.open(item.reference, with: openWindow)
                        }
                    }
                }
        }
        .presentationDetents([.medium, .large])
        .task {
            follower = link?.follow(item.summary.sessionId, for: viewer)
        }
        .onDisappear {
            link?.unfollow(item.summary.sessionId, for: viewer)
        }
        .onChange(of: caughtUpWaitingIsEmpty, initial: true) { _, isEmpty in
            if isEmpty == false { hasShownWaiting = true }
            if isEmpty == true, hasShownWaiting { dismiss() }
        }
    }

    @ViewBuilder
    private var content: some View {
        if let follower, let link {
            if let failure = follower.failure {
                ContentUnavailableView(failure, systemImage: "exclamationmark.triangle")
            } else if !follower.isCaughtUp {
                ProgressView()
            } else if follower.waiting.isEmpty {
                ContentUnavailableView("Nothing Waits for You", systemImage: "checkmark.circle")
            } else {
                ScrollView {
                    SessionBar(link: link, follower: follower, width: .standard)
                }
            }
        } else if link == nil {
            ContentUnavailableView("Runner Not Found", systemImage: "server.rack")
        } else {
            ProgressView()
        }
    }

    /// Only once the replay is done, since a request in it can be resolved further on.
    private var caughtUpWaitingIsEmpty: Bool? {
        guard let follower, follower.isCaughtUp else { return nil }
        return follower.waiting.isEmpty
    }

    private var link: RunnerLink? { runners.links.first { $0.id == item.link.id } }
}
#endif
