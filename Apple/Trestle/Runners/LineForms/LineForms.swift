import Foundation
import Observation
import os
import TrestleKit

/// The forms outside any session one runner's lines are waiting on, such as an MCP server's login,
/// oldest first (spec §10). No session shows them, so they're answered from the runner's page in
/// Settings, and only by a person's own choice there.
@MainActor
@Observable
final class LineForms {
    private(set) var forms: [FormRequest] = []
    /// Why answering a form failed, by its ID.
    private(set) var failures: [String: String] = [:]
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Runners")

    /// Takes the runner's own list on connecting, which drops any answered while this device was
    /// away. A runner older than the list sends forms only as they're asked, so those are kept.
    func load(from connection: RunnerConnection) async {
        do {
            replace(with: try await connection.lineForms())
        } catch {
            // The connection dropped, or the runner is older than the list.
        }
    }

    func replace(with listed: [FormRequest]) {
        let ids = Set(listed.map(\.formId))
        for gone in forms where !ids.contains(gone.formId) { settle(gone.formId) }
        forms = listed
    }

    func receive(_ notification: RunnerNotification) {
        switch notification {
        case .formRequested(let request) where request.lineId != nil:
            guard !forms.contains(where: { $0.formId == request.formId }) else { return }
            forms.append(request)
            Self.logger.info("A line asked a form outside any session")
        case .formResolved(let resolution) where resolution.lineId != nil:
            remove(resolution.formId)
        default:
            break
        }
    }

    /// Only for a choice a person made in the app's own interface (spec §5).
    func answer(_ formId: String, action: String, content: [String: JSONValue]?, on connection: RunnerConnection?) async {
        failures[formId] = nil
        do {
            guard let connection else { throw ConnectionError.closed }
            try await connection.answerForm(formId, action: action, content: content)
            remove(formId)
        } catch let error as ProtocolError where error.code == ProtocolError.alreadyAnswered || error.code == ProtocolError.notFound {
            remove(formId)
        } catch {
            failures[formId] = FailureText.describe(error)
        }
    }

    private func remove(_ formId: String) {
        guard forms.contains(where: { $0.formId == formId }) else { return }
        forms.removeAll { $0.formId == formId }
        settle(formId)
    }

    private func settle(_ formId: String) {
        failures[formId] = nil
        FormAnswers.forget(formId)
    }
}
