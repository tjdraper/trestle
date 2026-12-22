import Foundation
import TrestleKit

/// What a session's tab sends its runner: prompts, answers to what needs a person, and taking a
/// session over from a terminal.
extension RunnerLink {
    /// Sends a prompt, first opening the session in its line when the window followed it read-only,
    /// applying the changes the composer held until then, and uploading its attachments, which go
    /// before the text. `byPerson` is for a prompt a person sent that starts with one of the line's
    /// settings commands.
    func send(
        _ content: [PromptBlock], attachments: [PromptAttachment] = [], byPerson: Bool = false,
        applying held: [OptionChange] = [], to follower: SessionFollower
    ) async throws {
        guard let connection else { throw ConnectionError.closed }
        try await openInLine(follower, on: connection)
        try await apply(held, to: follower)
        for attachment in attachments where attachment.uploaded == nil {
            try await upload(attachment, to: follower, on: connection)
        }
        let content = attachments.compactMap { $0.uploaded?.promptBlock } + content
        do {
            try await connection.prompt(sessionId: follower.sessionId, content: content, byPerson: byPerson)
        } catch let error as ProtocolError {
            follower.promptFailed(error)
            throw error
        }
    }

    private func apply(_ held: [OptionChange], to follower: SessionFollower) async throws {
        let oversight = lines.first { $0.lineId == follower.summary?.lineId }?.oversight
        var hasChanged = false
        for change in held {
            let options = follower.info.options
            guard options.takes(change, oversight: oversight) else { continue }
            // Once the model has changed, the harness may have moved the effort with it, before the
            // follower hears so.
            if change.isInherited, !hasChanged, options.has(change) { continue }
            do {
                try await self.change(change, on: follower)
                hasChanged = true
            } catch is ProtocolError where change.isInherited && !options.isModel(change) {
                // A model chosen since may not have the effort the other session had, and nobody
                // asked for it here, so the prompt goes on without it.
                continue
            }
        }
    }

    /// An upload the runner refuses keeps its reason, for the attachment's chip to show.
    private func upload(_ attachment: PromptAttachment, to follower: SessionFollower, on connection: RunnerConnection) async throws {
        attachment.failure = nil
        attachment.sent = 0
        defer { attachment.sent = nil }
        do {
            attachment.uploaded = try await connection.uploadAttachment(
                sessionId: follower.sessionId, name: attachment.name, mimeType: attachment.mimeType, data: attachment.data()
            ) { sent in
                Task { @MainActor in
                    // Progress can arrive after the upload ended, when it no longer shows.
                    guard attachment.sent != nil, attachment.uploaded == nil else { return }
                    attachment.sent = Int64(sent)
                }
            }
        } catch {
            attachment.failure = FailureText.describe(error)
            throw error
        }
    }

    /// Changes the session's mode or a config option. The session has to be open in its line.
    func change(_ change: OptionChange, on follower: SessionFollower) async throws {
        guard let connection else { throw ConnectionError.closed }
        switch change.target {
        case .mode:
            try await connection.setMode(sessionId: follower.sessionId, modeId: change.value, byPerson: change.byPerson)
        case .option(let configId):
            try await connection.setOption(
                sessionId: follower.sessionId, configId: configId, value: change.value, byPerson: change.byPerson
            )
        }
        follower.changed(change)
    }

    /// Ends the turn under way. Prompts queued behind it stay queued.
    func stopTurn(_ follower: SessionFollower) async throws {
        guard let connection else { throw ConnectionError.closed }
        try await connection.cancel(follower.sessionId)
    }

    private func openInLine(_ follower: SessionFollower, on connection: RunnerConnection) async throws {
        if !follower.isOpenInLine {
            follower.isOpenInLine = true
            if let error = await open(follower, on: connection) {
                // The window keeps following it read-only, so the failure belongs to the prompt.
                follower.failure = nil
                follower.isOpenInLine = false
                if let error = error as? ProtocolError { follower.promptFailed(error) }
                throw error
            }
        }
    }

    /// Takes a session over from a terminal. The runner sends it again from the start.
    func takeOver(_ follower: SessionFollower) async throws {
        guard let connection else { throw ConnectionError.closed }
        try await connection.takeOver(follower.sessionId)
        follower.isOpenInLine = true
    }

    /// Answers a permission request with the option a person chose in the bar.
    func answerPermission(_ permissionId: String, optionId: String, for follower: SessionFollower) async throws {
        guard let connection else { throw ConnectionError.closed }
        follower.willAnswer(permissionId)
        do {
            try await connection.answerPermission(permissionId, optionId: optionId)
        } catch {
            follower.answerFailed(permissionId)
            throw error
        }
    }

    /// Turns down what the session waited on when a person sent a prompt in its place: a form is
    /// declined, so the agent hears its questions were skipped, and a permission request is denied
    /// once. The prompt goes first, so the agent reads it as soon as it moves on. One answered
    /// meanwhile, here or elsewhere, is left as it is.
    func setAside(_ waiting: [SessionFollower.Waiting], for follower: SessionFollower) async {
        for request in waiting {
            switch request {
            case .form(let form):
                try? await answerForm(form.formId, action: "decline", content: nil, for: follower)
            case .permission(let permission):
                guard let deny = permission.denyOnceOptionId else { continue }
                try? await answerPermission(permission.permissionId, optionId: deny, for: follower)
            }
        }
    }

    /// Answers a form with what a person filled in or chose in the bar.
    func answerForm(_ formId: String, action: String, content: [String: JSONValue]?, for follower: SessionFollower) async throws {
        guard let connection else { throw ConnectionError.closed }
        follower.willAnswer(formId)
        do {
            try await connection.answerForm(formId, action: action, content: content)
        } catch {
            follower.answerFailed(formId)
            throw error
        }
    }
}

extension PermissionRequest {
    /// The option that denies just this once, which sending a prompt instead chooses. Never one that
    /// denies from now on, which a person has to choose themselves.
    var denyOnceOptionId: String? {
        guard case .array(let options) = request["options"] else { return nil }
        return options.lazy.compactMap { option -> String? in
            guard option["kind"] == .string("reject_once"), case .string(let id) = option["optionId"] else { return nil }
            return id
        }.first
    }
}
