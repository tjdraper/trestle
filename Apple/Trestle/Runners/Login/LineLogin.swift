import Foundation
import Observation
import TrestleKit

/// A line's login command running on a runner, as the person following it sees it (spec §6).
@MainActor
@Observable
final class LineLogin {
    let lineName: String
    let runnerName: String
    var loginId: String? {
        didSet {
            prompts = early.filter { $0.loginId == loginId }
            outcome = earlyEnd.first { $0.loginId == loginId }?.outcome
            early = []
            earlyEnd = []
        }
    }

    private(set) var prompts: [LoginPrompt] = []
    /// What arrived before `line/login/start` answered with the login's ID, since the runner may
    /// send the first prompt before the answer reaches the app.
    private var early: [LoginPrompt] = []
    private var earlyEnd: [LoginFinished] = []
    /// `succeeded`, `failed`, or `cancelled`, once it's over.
    private(set) var outcome: String?
    private(set) var failure: String?

    init(lineName: String, runnerName: String) {
        self.lineName = lineName
        self.runnerName = runnerName
    }

    var expectsInput: Bool { outcome == nil && prompts.last?.expectsInput == true }

    func receive(_ prompt: LoginPrompt) {
        guard loginId != nil else { return early.append(prompt) }
        guard prompt.loginId == loginId else { return }
        prompts.append(prompt)
    }

    func finish(_ finished: LoginFinished) {
        guard loginId != nil else { return earlyEnd.append(finished) }
        guard finished.loginId == loginId else { return }
        outcome = finished.outcome
        failure = finished.error?.message
    }
}
