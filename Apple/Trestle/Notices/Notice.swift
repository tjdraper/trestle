import Foundation
import TrestleKit

/// Something wrong with a runner or the app that would otherwise go unseen, with what a person can
/// do about it.
struct Notice: Identifiable {
    enum Action {
        case installAppUpdate
        case checkForAppUpdates
        case updateRunner
        case dismissRunnerFailure
        case registerRunner
        case openLoginItems
        case openPrivacySettings
        case openSettings
        /// Opens the runner's page in Settings, where its forms outside any session are answered.
        case answerForms(RunnerLink)
        case reconnect(RunnerLink)
        case recheckLines(RunnerLink)
        case updateHarness(RunnerLink, Line)
        case logIn(RunnerLink, Line)
        case dismissPairingFailures(RunnerLink, PairingFailures)

        var title: String {
            switch self {
            case .installAppUpdate: "Install…"
            case .checkForAppUpdates: "Check for Updates…"
            case .updateRunner: "Update Now"
            case .dismissRunnerFailure, .dismissPairingFailures: "Dismiss"
            case .registerRunner: "Turn On"
            case .openLoginItems: "Open Login Items"
            case .openPrivacySettings: "Open Privacy Settings"
            case .openSettings: "Open Settings…"
            case .answerForms: "Answer…"
            case .reconnect: "Try Again"
            case .recheckLines: "Check Again"
            case .updateHarness: "Update"
            case .logIn: "Log In…"
            }
        }
    }

    /// Stable while the problem lasts, so the notice keeps its place in the list.
    let id: String
    let symbol: String
    let title: String
    let detail: String
    var actions: [Action] = []
    /// Something it started is under way, such as an update.
    var isBusy = false
}
