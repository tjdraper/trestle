import Foundation
import TrestleKit

/// What a session's tab sends its runner: prompts, answers to what needs a person, and taking a
/// session over from a terminal.
extension RunnerLink {
    /// Sends a prompt, first opening the session in its line when the window followed it read-only.
    func send(_ text: String, to follower: SessionFollower) async throws {
        guard let connection else { throw ConnectionError.closed }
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
        do {
            try await connection.prompt(sessionId: follower.sessionId, text: text)
        } catch let error as ProtocolError {
            follower.promptFailed(error)
            throw error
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
