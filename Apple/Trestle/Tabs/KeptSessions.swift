#if os(iOS)
import Foundation
import Observation
import UIKit

/// What a window keeps of each open session apart from its screen, so leaving the session and
/// coming back finds it as it was: the unsent prompt, and the followed transcript with its web view
/// and where it was scrolled to. An iPhone makes a session's screen again each time it's pushed, and
/// keeps the transcripts of only the last few, since each holds a web view following its session.
/// Prompts are kept for every open session.
@MainActor
final class KeptSessions {
    final class Screen {
        let link: RunnerLink
        let viewer = UUID()
        let follower: SessionFollower
        let files: SessionFiles
        let bridge: TranscriptBridge

        init(reference: SessionReference, messageId: String?, link: RunnerLink, runners: RunnersStore, downloads: FileDownloads) {
            self.link = link
            follower = link.follow(reference.sessionId, for: viewer)
            files = SessionFiles(link: link, follower: follower, downloads: downloads)
            bridge = TranscriptBridge(follower: follower, files: files, runners: runners, scrollTo: messageId)
        }

        func release() {
            link.unfollow(follower.sessionId, for: viewer)
        }
    }

    private var screens: [String: Screen] = [:]
    /// Most recently shown first.
    private var recent: [String] = []
    private var drafts: [String: PromptDraft] = [:]
    /// An iPad keeps every tab's screen alive behind the one in front, so it keeps them all.
    private let screensKept = UIDevice.current.userInterfaceIdiom == .phone ? 4 : Int.max

    /// The session's screen, at a message when a search just opened it there.
    func screen(
        for reference: SessionReference, at messageId: String?, on link: RunnerLink, runners: RunnersStore, downloads: FileDownloads
    ) -> Screen {
        let key = reference.tabKey
        recent.removeAll { $0 == key }
        recent.insert(key, at: 0)
        if let screen = screens[key], screen.link === link {
            if let messageId { screen.bridge.show(messageId: messageId) }
            return screen
        }
        screens[key]?.release()
        let screen = Screen(reference: reference, messageId: messageId, link: link, runners: runners, downloads: downloads)
        screens[key] = screen
        for old in recent.dropFirst(screensKept) {
            screens.removeValue(forKey: old)?.release()
        }
        recent = Array(recent.prefix(screensKept))
        return screen
    }

    func follower(for reference: SessionReference) -> SessionFollower? { screens[reference.tabKey]?.follower }

    func draft(for key: String) -> PromptDraft {
        if let draft = drafts[key] { return draft }
        let draft = PromptDraft()
        drafts[key] = draft
        return draft
    }

    /// Lets go of the sessions whose tabs closed, which stops following them.
    func keep(only open: [WindowTabs.Tab]) {
        let keys = Set(open.compactMap(\.keptKey))
        for (key, screen) in screens where !keys.contains(key) {
            screen.release()
            screens[key] = nil
        }
        recent.removeAll { !keys.contains($0) }
        drafts = drafts.filter { keys.contains($0.key) }
    }
}

extension WindowTabs.Tab {
    /// A session's or a new session's key among what the window keeps.
    var keptKey: String? {
        switch self {
        case .dashboard: nil
        case .session(let reference): reference.tabKey
        case .draft(let id): "draft " + id.uuidString
        }
    }
}
#endif
