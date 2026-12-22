import TrestleKit

/// Where a new session starts: its runner and, from the dashboard, the project it points at. From
/// another session, that session's agent and its model, effort, and mode too.
struct DraftPlace {
    var runnerID: String?
    var path: String?
    var lineId: String?
    var options: SessionOptions?
}

@MainActor
extension DraftPlace {
    /// A new session like one that's open, with what its composer shows, such as a model chosen there
    /// and not sent yet.
    init(like reference: SessionReference, follower: SessionFollower?, prompt: PromptDraft, in runners: RunnersStore) {
        let link = runners.links.first { $0.id == reference.runnerID }
        let summary = follower?.summary ?? link?.sessions.byID[reference.sessionId]
        let line = link?.lines.first { $0.lineId == summary?.lineId }
        let own = follower?.info.options ?? SessionOptions()
        self.init(
            runnerID: reference.runnerID, path: summary?.cwd, lineId: summary?.lineId,
            options: (own.isEmpty ? line?.offered?.options ?? own : own).applying(prompt.held)
        )
    }

    init(like draft: SessionDraft, in runners: RunnersStore) {
        let line = runners.links.first { $0.id == draft.runnerID }?.lines.first { $0.lineId == draft.lineId }
        self.init(runnerID: draft.runnerID, path: draft.cwd, lineId: draft.lineId, options: draft.options(offeredBy: line))
    }
}

/// The tab a new session from the menu bar is like. Its place is worked out only when it's asked for,
/// since what that reads changes as the session runs.
@MainActor
struct NewSessionSource {
    enum Tab {
        case session(SessionReference, SessionFollower?, PromptDraft)
        case draft(SessionDraft)
    }

    let tab: Tab
    let runners: RunnersStore

    var place: DraftPlace {
        switch tab {
        case let .session(reference, follower, prompt):
            DraftPlace(like: reference, follower: follower, prompt: prompt, in: runners)
        case .draft(let draft):
            DraftPlace(like: draft, in: runners)
        }
    }
}

#if os(iOS)
extension SessionTabs {
    /// Like the session in front, for the tab bar's + and the quick switcher.
    func newSessionPlace(in runners: RunnersStore) -> DraftPlace {
        guard let reference = window.front.session else { return DraftPlace() }
        return DraftPlace(
            like: reference, follower: kept.follower(for: reference), prompt: kept.draft(for: reference.tabKey), in: runners
        )
    }
}
#endif
