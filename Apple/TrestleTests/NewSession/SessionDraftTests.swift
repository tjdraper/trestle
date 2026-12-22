import Foundation
import Testing
@testable import Trestle
import TrestleKit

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

    @Test func aNewSessionTakesTheModelEffortAndModeOfTheOneItWasOpenedFrom() throws {
        // Arrange
        let source = try options(model: "sonnet", effort: "low", mode: "plan")

        // Act
        let draft = SessionDraft(DraftPlace(runnerID: "local", path: "/tmp/scratch", lineId: "claude", options: source))
        draft.pickDefaults(in: [runner("local", .connected, lines: ["claude"])])

        // Assert
        let shown = draft.options(offeredBy: try line())
        #expect(shown.option("model")?.currentValue == "sonnet")
        #expect(shown.option("thought_level")?.currentValue == "low")
        #expect(shown.option("mode")?.currentValue == "plan")
        #expect(draft.held.map(\.value) == ["sonnet", "low", "plan"])
    }

    @Test func aModeWithLessOversightThanANewSessionsIsLeftBehind() throws {
        // Arrange
        let source = try options(model: "sonnet", effort: "low", mode: "bypassPermissions")
        let draft = SessionDraft(DraftPlace(runnerID: "local", lineId: "claude", options: source))
        let line = try line()
        let mode = try #require(draft.held.last)

        // Act
        let shown = draft.options(offeredBy: line)
        let started = try options(model: "opus", effort: "medium", mode: "auto")

        // Assert
        #expect(shown.option("mode")?.currentValue == "auto")
        #expect(shown.option("model")?.currentValue == "sonnet")
        #expect(!started.takes(mode, oversight: line.oversight))
        #expect(!mode.byPerson)
    }

    @Test func choosingAnotherRunnerLeavesTheOtherSessionsSettingsBehind() throws {
        // Arrange
        let source = try options(model: "sonnet", effort: "low", mode: "plan")
        let draft = SessionDraft(DraftPlace(runnerID: "local", lineId: "claude", options: source))

        // Act
        draft.runnerID = "studio"
        draft.runnerChanged(in: [runner("studio", .connected, lines: ["claude"])])

        // Assert
        #expect(draft.lineId == "claude")
        #expect(draft.held.isEmpty)
        #expect(draft.options(offeredBy: try line()).option("model")?.currentValue == "opus")
    }

    @Test func aModelChosenInTheDraftReplacesTheOneItTookAndStillGoesFirst() throws {
        // Arrange
        let source = try options(model: "sonnet", effort: "low", mode: "plan")
        let draft = SessionDraft(DraftPlace(runnerID: "local", lineId: "claude", options: source))

        // Act
        draft.held.hold(OptionChange(target: .option(configId: "model"), value: "opus", byPerson: false))

        // Assert
        #expect(draft.held.map(\.value) == ["opus", "low", "plan"])
    }

    private func line() throws -> Line {
        let json = """
        {"lineId": "claude", "name": "Claude", "state": "running",
         "oversight": {"modes": \(Self.modes), "configOptions": {"mode": \(Self.modes)}},
         "offered": {"acp": \(Self.acp(model: "opus", effort: "medium", mode: "auto"))}}
        """
        return try JSONDecoder().decode(Line.self, from: Data(json.utf8))
    }

    private func options(model: String, effort: String, mode: String) throws -> SessionOptions {
        let acp = Self.acp(model: model, effort: effort, mode: mode)
        return SessionOptions(acp: try JSONDecoder().decode(JSONValue.self, from: Data(acp.utf8)))
    }

    private static let modes = #"["plan", "default", "acceptEdits", "auto", "bypassPermissions"]"#

    private static func acp(model: String, effort: String, mode: String) -> String {
        let options = [("model", "model", model), ("effort", "thought_level", effort), ("mode", "mode", mode)].map {
            #"{"id": "\#($0)", "name": "\#($0)", "category": "\#($1)", "type": "select", "currentValue": "\#($2)", "options": []}"#
        }
        return #"{"configOptions": [\#(options.joined(separator: ", "))]}"#
    }

    private enum State { case connecting, connected, unreachable }

    private func runner(_ id: String, _ state: State, lines: [String] = []) -> DraftRunner {
        DraftRunner(id: id, isConnected: state == .connected, isConnecting: state == .connecting, usableLineIds: lines)
    }
}
