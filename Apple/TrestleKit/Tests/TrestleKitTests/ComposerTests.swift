import Foundation
import Testing
@testable import TrestleKit

/// What the composer sends and reads: a line's offers and oversight, file search, prompts with
/// content blocks, cancelling, modes and options, and uploads (spec §5, §6, §7, §9, and §11).
struct ComposerTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    @Test func aLineCarriesWhatItOfferedAndItsOversightAndAProjectsFilesAreSearched() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("01-session-listed-and-opened.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        try await connection.call("health")
        try await connection.call("runner/status")

        // Act
        let line = try #require(try await connection.lines().first)
        for method in [
            "projects/list", "files/browse", "projects/add", "sessions/list", "sessions/search", "sessionFolders/save",
            "sessionFolders/list", "session/organize", "session/open", "session/unfollow", "sessionFolders/delete",
            "projects/remove", "ping",
        ] {
            try await connection.call(method)
        }
        let files = try await connection.searchFiles(in: "/Users/example/Scratch/notes-app", matching: "notmd")

        // Assert
        #expect(transport.mismatch == nil)
        let options = try #require(line.offered?.options)
        #expect(options.modes?.currentModeId == "default")
        #expect(options.option("model")?.options.map(\.value) == ["default", "opus"])
        #expect(line.offered?.commands?.first?.input?.hint == "PR number")
        #expect(line.needsPerson(toSend: "  /mcp reconnect"))
        #expect(!line.needsPerson(toSend: "/review 12"))
        #expect(!line.needsPerson(toSend: "mcp"))
        #expect(line.oversight?.lowersMode(from: "default", to: "bypassPermissions") == true)
        #expect(files == [ProjectFile(path: "notes.md", folder: false), ProjectFile(path: "docs/notes/format.md", folder: false)])
        #expect(transport.sent.last?["params"] == .object([
            "path": .string("/Users/example/Scratch/notes-app"), "query": .string("notmd"),
        ]))
    }

    @Test func raisingOversightAndChangingTheModelClaimNoPerson() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("02-streamed-reply-with-tool-calls.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let opened = try await connection.newSession(lineId: "claude", cwd: "/Users/example/Scratch/todo-cli")
        let id = opened.session.sessionId
        try await connection.prompt(sessionId: id, content: [.text("Add a --version flag and run the tests.")])
        _ = try? await connection.prompt(sessionId: id, content: [.text("Also update the README.")])
        try await connection.setTitle(sessionId: id, title: "Version flag")

        // Act
        try await connection.setMode(sessionId: id, modeId: "plan")
        try await connection.setOption(sessionId: id, configId: "model", value: "opus")

        // Assert
        #expect(transport.mismatch == nil)
        let options = SessionOptions(acp: opened.acp)
        #expect(options.modes?.availableModes.map(\.id) == ["plan", "default", "acceptEdits", "bypassPermissions"])
        #expect(options.option("model")?.currentValue == "sonnet")
        #expect(transport.sent[2]["params"]?["prompt"] == .array([
            .object(["type": .string("text"), "text": .string("Add a --version flag and run the tests.")]),
        ]))
        #expect(transport.sent[2]["params"]?["byPerson"] == nil)
        #expect(transport.sent[5]["params"] == .object(["sessionId": .string(id), "modeId": .string("plan")]))
        #expect(transport.sent[6]["params"] == .object([
            "sessionId": .string(id), "configId": .string("model"), "value": .string("opus"),
        ]))
    }

    @Test func aPersonsChoicesSayItAndCancellingNeedsNone() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("04-refused-answer-from-non-interactive-client.json"), connection: "cli")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let id = "claude:8a1b3c5d-0000-4000-8000-000000000002"
        _ = try await connection.openSession(id, after: "s9:29")
        _ = try? await connection.answerPermission("pr_6", optionId: "allow")

        // Act
        let modeRefusal = await #expect(throws: ProtocolError.self) {
            try await connection.setMode(sessionId: id, modeId: "bypassPermissions", byPerson: true)
        }
        _ = try? await connection.call("pairing/open")
        try await connection.cancel(id)
        let promptRefusal = await #expect(throws: ProtocolError.self) {
            try await connection.prompt(sessionId: id, content: [.text("/plugin install example-plugin")], byPerson: true)
        }

        // Assert
        #expect(transport.mismatch == nil)
        #expect(modeRefusal?.code == ProtocolError.needsPerson)
        #expect(promptRefusal?.code == ProtocolError.needsPerson)
        #expect(transport.sent[3]["params"]?["byPerson"] == .bool(true))
        #expect(transport.sent[5]["params"] == .object(["sessionId": .string(id)]))
        #expect(transport.sent[6]["params"]?["byPerson"] == .bool(true))
    }

    @Test func anUploadIsSentInTheRunnersChunksAndNamedInThePrompt() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("10-attachment.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let id = "claude:4f9d2c1e-0000-4000-8000-000000000001"
        _ = try await connection.openSession(id, after: "s12:2")
        let csv = Data("month,total\nJan,12\nFeb,15\n".utf8)
        let progress = Progress()

        // Act
        let refusal = await #expect(throws: ProtocolError.self) {
            _ = try await connection.uploadAttachment(
                sessionId: id, name: "recording.mov", mimeType: "video/quicktime", data: Data(count: 4)
            )
        }
        let uploaded = try await connection.uploadAttachment(sessionId: id, name: "sales.csv", mimeType: "text/csv", data: csv) {
            progress.completedUnitCount = Int64($0)
        }
        let queued = try await connection.prompt(
            sessionId: id, content: [.text("Which month sold more?"), uploaded.promptBlock], idempotencyKey: "k_a5"
        )

        // Assert
        #expect(transport.mismatch == nil)
        #expect(refusal?.code == ProtocolError.attachmentRejected)
        #expect(refusal?.data?["reason"] == .string("tooLarge"))
        // Only the refused start went out for the refused file.
        #expect(transport.sent[2]["method"] == .string("attachment/start"))
        #expect(transport.sent[3]["params"]?["sha256"] == .string("RIDlViER3pKi4ZPBwjSc1Qxft7Mx2BtfXuAsF2O8tlQ="))
        #expect(transport.sent[3]["params"]?["size"] == .number(26))
        #expect(transport.sent[4]["params"]?["data"] == .string("bW9udGgsdG90YWwKSmFuLDEyCg=="))
        #expect(transport.sent[5]["params"]?["offset"] == .number(19))
        #expect(transport.sent[5]["params"]?["data"] == .string("RmViLDE1Cg=="))
        #expect(progress.completedUnitCount == 26)
        #expect(uploaded.attachmentId == "a_5")
        #expect(transport.sent[7]["params"]?["prompt"] == .array([
            .object(["type": .string("text"), "text": .string("Which month sold more?")]),
            .object(["type": .string("resource_link"), "uri": .string("trestle-attachment:a_5"), "name": .string("sales.csv")]),
        ]))
        #expect(!queued)
    }

    @Test func aSessionsInfoFollowsItsEvents() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("02-streamed-reply-with-tool-calls.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let opened = try await connection.newSession(lineId: "claude", cwd: "/Users/example/Scratch/todo-cli")
        var info = SessionInfo(opened: opened)
        let id = opened.session.sessionId
        func event(_ update: JSONValue, subagent: String? = nil) -> SessionEvent {
            SessionEvent(sessionId: id, position: "s9:99", update: update, subagent: subagent)
        }
        let commands: JSONValue = .object([
            "sessionUpdate": .string("available_commands_update"),
            "availableCommands": .array([.object([
                "name": .string("review"), "description": .string("Review a pull request"),
                "input": .object(["hint": .string("PR number")]),
            ])]),
        ])
        func suggestions(_ texts: [String]) -> JSONValue {
            .object([
                "sessionUpdate": .string("prompt_suggestions_update"),
                "suggestions": .array(texts.map { .object(["prompt": .array([.object(["type": .string("text"), "text": .string($0)])])]) }),
            ])
        }

        // Act
        try await connection.prompt(sessionId: id, content: [.text("Add a --version flag and run the tests.")])
        _ = try? await connection.prompt(sessionId: id, content: [.text("Also update the README.")])
        try await connection.setTitle(sessionId: id, title: "Version flag")
        try await connection.setMode(sessionId: id, modeId: "plan")
        try await connection.setOption(sessionId: id, configId: "model", value: "opus")
        var notifications = connection.notifications.makeAsyncIterator()
        while let notification = await notifications.next() {
            if case .sessionEvent(let event) = notification { info.apply(event) }
            if case .sessionEvent(let event) = notification, event.kind == "config_option_update" { break }
        }
        info.apply(event(commands))
        info.apply(event(.object(["sessionUpdate": .string("current_mode_update"), "currentModeId": .string("auto")]), subagent: "sub_1"))
        info.apply(event(suggestions(["Run the tests again"])))
        let suggested = info.suggestion
        info.apply(event(suggestions([])))

        // Assert
        #expect(transport.mismatch == nil)
        #expect(info.options.modes?.currentModeId == "plan")
        #expect(info.options.option("model")?.currentValue == "opus")
        #expect(info.usage == ContextUsage(used: 18200, size: 200_000, cost: .init(amount: 0.031, currency: "USD")))
        #expect(info.commands.map(\.name) == ["review"])
        #expect(suggested == "Run the tests again")
        #expect(info.suggestion == nil)
    }

    @Test func oversightRanksAsTheRunnerDoes() {
        // Arrange
        let oversight = Oversight(modes: ["plan", "default", "auto"], configOptions: ["mode": ["plan", "default", "auto"]])

        // Act
        let cases = [
            oversight.lowersMode(from: "default", to: "auto"),
            oversight.lowersMode(from: "auto", to: "default"),
            oversight.lowersMode(from: "default", to: "brandNew"),
            oversight.lowersMode(from: "mystery", to: "plan"),
            oversight.lowersMode(from: "mystery", to: "default"),
            oversight.lowersOption("mode", from: "plan", to: "default"),
            oversight.lowersOption("model", from: "sonnet", to: "opus"),
        ]

        // Assert
        #expect(cases == [true, false, true, false, true, true, false])
    }
}
