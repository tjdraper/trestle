#if os(macOS)
import Foundation
import Observation
import os
import Sparkle

/// Updates Trestle.app through Sparkle. The runner it carries keeps running the old copy until it's
/// restarted, so the next time the app opens, `RunnerLeftBehind` restarts it without asking.
@MainActor
@Observable
final class AppUpdater {
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Updates")

    @ObservationIgnored private let controller: SPUStandardUpdaterController?
    @ObservationIgnored private let delegate = UpdaterDelegate()
    @ObservationIgnored private var readiness: NSKeyValueObservation?

    private(set) var canCheckForUpdates = false

    var updatesItself: Bool {
        controller != nil
    }

    init() {
        guard Self.isFeedConfigured else {
            controller = nil
            Self.logger.info("This build doesn't update itself")
            return
        }
        let controller = SPUStandardUpdaterController(startingUpdater: true, updaterDelegate: delegate, userDriverDelegate: nil)
        self.controller = controller
        readiness = controller.updater.observe(\.canCheckForUpdates, options: [.initial, .new]) { [weak self] updater, _ in
            // Sparkle changes it on the main thread, so the observer runs there too.
            MainActor.assumeIsolated {
                self?.canCheckForUpdates = updater.canCheckForUpdates
            }
        }
    }

    func checkForUpdates() {
        controller?.checkForUpdates(nil)
    }

    /// Debug builds have their own bundle ID, and a copy built without a feed in
    /// Configuration/Signing.local.xcconfig is left to whoever built it.
    private static var isFeedConfigured: Bool {
        #if DEBUG
        return false
        #else
        let key = Bundle.main.object(forInfoDictionaryKey: "SUPublicEDKey") as? String ?? ""
        let feed = (Bundle.main.object(forInfoDictionaryKey: "SUFeedURL") as? String).flatMap(URL.init(string:))
        return !key.isEmpty && feed?.host()?.isEmpty == false
        #endif
    }
}

private final class UpdaterDelegate: NSObject, SPUUpdaterDelegate {
    /// Once Sparkle replaces the app, whether it relaunches now or installs as the app quits, the
    /// runner launchd runs is the old copy's.
    nonisolated func updater(_: SPUUpdater, willInstallUpdate _: SUAppcastItem) {
        RunnerLeftBehind.restartsAfterRelaunch = true
    }
}
#endif
