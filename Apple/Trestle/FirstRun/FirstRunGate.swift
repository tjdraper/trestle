#if os(macOS)
import SwiftUI

/// Whether the first run opens as the app launches: on a Mac the app has never been set up on, or
/// one with no runner at all. Window › Welcome to Trestle opens it any time.
enum FirstRunGate {
    static let windowID = "welcome"
    private static let finishedKey = "FirstRunFinished"
    /// Checked once a launch, so closing and opening the dashboard again doesn't bring it back.
    private static var checked = false

    static func opensAtLaunch(with runners: RunnersStore) -> Bool {
        guard !checked else { return false }
        checked = true
        runners.start()
        let registration = LocalRunnerRegistration()
        registration.refresh()
        let runsLocally = registration.state == .enabled
        let hasPaired = runners.links.contains { !$0.isLocal }
        // A Mac whose runner already runs, such as one set up in Settings before the first run
        // existed, has nothing to set up.
        if runsLocally { finish() }
        let finished = UserDefaults.standard.bool(forKey: finishedKey)
        return !runsLocally && (!finished || !hasPaired)
    }

    static func finish() {
        UserDefaults.standard.set(true, forKey: finishedKey)
    }
}

/// Opens the first run's window over the dashboard once, as the app launches, when it's needed.
struct OpensFirstRunAtLaunch: ViewModifier {
    @Environment(RunnersStore.self) private var runners
    @Environment(\.openWindow) private var openWindow

    func body(content: Content) -> some View {
        content.onAppear {
            if FirstRunGate.opensAtLaunch(with: runners) { openWindow(id: FirstRunGate.windowID) }
        }
    }
}
#endif
