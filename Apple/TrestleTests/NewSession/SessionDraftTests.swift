import Testing
@testable import Trestle

/// How a new session's tab chooses its runner and agent, including one restored at launch before
/// any runner has connected.
@MainActor
struct SessionDraftTests {
    @Test func aDraftRestoredBeforeItsRunnerConnectsPicksAnAgentOnceItDoes() {
        // Arrange
        let draft = SessionDraft(nil)
        draft.pickDefaults(in: [runner("local", .connecting)])

        // Act
        draft.pickDefaults(in: [runner("local", .connected, lines: ["claude"])])

        // Assert
        #expect(draft.runnerID == "local")
        #expect(draft.lineId == "claude")
    }

    @Test func aConnectingRunnerKeepsTheDraftWhileAnotherConnectsFirst() {
        // Arrange
        let draft = SessionDraft(nil)

        // Act
        draft.pickDefaults(in: [runner("local", .connecting), runner("studio", .connected, lines: ["claude"])])

        // Assert
        #expect(draft.runnerID == "local")
        #expect(draft.lineId == nil)
    }

    @Test func aDraftMovesToAConnectedRunnerWhenItsOwnIsMissingOrUnreachable() {
        // Arrange
        let onIPad = SessionDraft(nil)
        let unreachable = SessionDraft(nil)

        // Act
        onIPad.pickDefaults(in: [runner("studio", .connected, lines: ["claude"])])
        unreachable.pickDefaults(in: [runner("local", .unreachable), runner("studio", .connected, lines: ["claude"])])

        // Assert
        #expect(onIPad.runnerID == "studio" && onIPad.lineId == "claude")
        #expect(unreachable.runnerID == "studio" && unreachable.lineId == "claude")
    }

    @Test func anAgentAlreadyChosenStays() {
        // Arrange
        let draft = SessionDraft(DraftPlace(runnerID: "local", path: "/tmp/scratch"))
        draft.lineId = "codex"

        // Act
        draft.pickDefaults(in: [runner("local", .connected, lines: ["claude", "codex"])])

        // Assert
        #expect(draft.lineId == "codex")
        #expect(draft.cwd == "/tmp/scratch")
    }

    private enum State { case connecting, connected, unreachable }

    private func runner(_ id: String, _ state: State, lines: [String] = []) -> DraftRunner {
        DraftRunner(id: id, isConnected: state == .connected, isConnecting: state == .connecting, usableLineIds: lines)
    }
}
