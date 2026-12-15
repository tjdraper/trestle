import SwiftUI
import TrestleKit

/// A session in its own window, read as plain text, until E3 makes it a tab and E4 draws it in the
/// transcript. A search opens it at the matching message.
struct SessionWindow: View {
    @Environment(RunnersStore.self) private var runners
    let reference: SessionReference
    @State private var follower: SessionFollower?

    var body: some View {
        Group {
            if let follower {
                SessionTranscriptText(follower: follower, scrollTo: reference.messageId)
            } else if link == nil {
                ContentUnavailableView("Runner Not Found", systemImage: "server.rack")
            } else {
                ProgressView()
            }
        }
        .navigationTitle(follower?.summary?.title ?? "Session")
        #if os(macOS)
        .navigationSubtitle(subtitle)
        #endif
        .frame(minWidth: 520, minHeight: 400)
        .task(id: reference) {
            guard let link else { return }
            follower = link.follow(reference.sessionId)
        }
        // The runner counts a session as read while a window follows it.
        .onDisappear {
            link?.unfollow(reference.sessionId)
        }
    }

    private var link: RunnerLink? { runners.links.first { $0.id == reference.runnerID } }

    private var subtitle: String {
        guard let link else { return "" }
        let project = link.sessions.project(follower?.summary?.projectId)?.name
        return [link.name, project].compactMap(\.self).joined(separator: " · ")
    }
}

private struct SessionTranscriptText: View {
    let follower: SessionFollower
    let scrollTo: String?

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 12) {
                    ForEach(follower.messages) { message in
                        VStack(alignment: .leading, spacing: 4) {
                            Text(label(message.role)).font(.caption).foregroundStyle(.secondary)
                            Text(message.text).textSelection(.enabled)
                        }
                        .id(message.messageId ?? message.id)
                    }
                    if let failure = follower.failure {
                        Label(failure, systemImage: "exclamationmark.triangle").foregroundStyle(.red)
                    } else if !follower.isCaughtUp {
                        ProgressView().frame(maxWidth: .infinity)
                    }
                }
                .padding()
            }
            .onChange(of: follower.isCaughtUp) { _, caughtUp in
                guard caughtUp else { return }
                if let scrollTo { proxy.scrollTo(scrollTo, anchor: .top) } else if let last = follower.messages.last {
                    proxy.scrollTo(last.messageId ?? last.id, anchor: .bottom)
                }
            }
        }
        .safeAreaInset(edge: .bottom) {
            HStack {
                if let summary = follower.summary {
                    SessionStatusLabel(status: SessionStatus(summary, state: follower.state))
                }
                Spacer()
            }
            .padding(8)
            .background(.bar)
        }
    }

    private func label(_ role: SessionFollower.Role) -> String {
        switch role {
        case .user: "You"
        case .agent: "Agent"
        case .tool: "Tool"
        }
    }
}
