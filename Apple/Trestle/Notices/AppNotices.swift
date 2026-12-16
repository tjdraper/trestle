import Foundation

/// What's wrong with this copy of Trestle, or with the runner it carries on this Mac: an update
/// waiting, a runner left behind by one, and a runner that isn't set to run at login.
struct AppNotices {
    #if os(macOS)
    let updater: AppUpdater
    let leftBehind: RunnerLeftBehind
    let registration: LocalRunnerRegistration
    let local: RunnerLink?

    var all: [Notice] {
        var notices: [Notice] = []
        if let version = updater.waitingVersion {
            notices.append(Notice(
                id: "app/update/\(version)", symbol: "arrow.down.circle", title: "Trestle \(version) is available",
                detail: "Installing it restarts Trestle, and this Mac’s runner once the turns under way finish.",
                actions: [.installAppUpdate]
            ))
        }
        notices += runnerUpdateNotices
        if isRegistrationMissing {
            notices.append(registrationNotice)
        }
        return notices
    }

    /// Whether this Mac's runner isn't running because it isn't registered or approved. A runner
    /// running some other way, such as the installed one a Debug build reaches, is fine.
    var isRegistrationMissing: Bool {
        [.notRegistered, .waitingForApproval].contains(registration.state) && local?.status != .connected
    }

    private var registrationNotice: Notice {
        if registration.state == .waitingForApproval {
            return Notice(
                id: "app/registration/approval", symbol: "power", title: "Trestle is turned off in Login Items",
                detail: "This Mac’s runner can’t run until Trestle is turned on under Login Items in System Settings.",
                actions: [.openLoginItems]
            )
        }
        return Notice(
            id: "app/registration/missing", symbol: "power", title: "This Mac’s runner isn’t set to run at login",
            detail: "Sessions on this Mac need it, and it keeps them going while Trestle is closed.",
            actions: [.registerRunner]
        )
    }

    private var runnerUpdateNotices: [Notice] {
        switch leftBehind.progress {
        case .restarting(let turns):
            return [Notice(
                id: "app/runner/restarting", symbol: "arrow.clockwise", title: "Restarting this Mac’s runner",
                detail: turns == 0 ? "It restarts into this copy’s version in a moment."
                    : "It restarts into this copy’s version once the turns under way finish, for up to 10 minutes.",
                isBusy: true
            )]
        case .waitingForTurns:
            return [Notice(
                id: "app/runner/waiting", symbol: "arrow.clockwise", title: "Moving this Mac’s runner to this copy of Trestle",
                detail: "It moves once the turns under way finish, for up to 10 minutes.", isBusy: true
            )]
        case .failed(let reason):
            return [Notice(
                id: "app/runner/failed", symbol: "exclamationmark.triangle", title: "This Mac’s runner didn’t update",
                detail: reason, actions: [.dismissRunnerFailure]
            )]
        case .idle:
            guard let versions = leftBehind.postponed else { return [] }
            return [Notice(
                id: "app/runner/behind", symbol: "arrow.triangle.2.circlepath", title: "This Mac’s runner is out of date",
                detail: RunnerLeftBehind.message(for: versions), actions: [.updateRunner]
            )]
        }
    }
    #else
    var all: [Notice] { [] }
    #endif
}
