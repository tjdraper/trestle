import Testing
@testable import Trestle

/// Opening a session at the message a search matched.
@MainActor
struct SessionTabsTests {
    private let found = SessionReference(runnerID: "studio", sessionId: "claude:1", messageId: "m_1")

    @Test func aMessageWaitsForItsSessionsTabWhetherOrNotItsOpenAlready() {
        let tabs = SessionTabs.forTesting

        let opened = tabs.keepJump(of: found)

        // The tab is the same one as for the session opened without a search, so it comes forward.
        #expect(opened == SessionReference(runnerID: "studio", sessionId: "claude:1"))
        #expect(tabs.jumps[opened.tabKey] == "m_1")
    }

    @Test func comingBackToATabDoesntGoToTheMessageAgain() {
        let tabs = SessionTabs.forTesting
        let opened = tabs.keepJump(of: found)

        tabs.finishJump(for: opened)
        _ = tabs.keepJump(of: opened)

        #expect(tabs.jumps.isEmpty)
    }
}

private extension SessionTabs {
    static var forTesting: SessionTabs {
        #if os(macOS)
        SessionTabs()
        #else
        SessionTabs(window: WindowTabs())
        #endif
    }
}
