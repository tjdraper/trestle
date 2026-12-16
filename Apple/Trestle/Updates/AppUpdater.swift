#if os(macOS)
import AppKit
import Observation
import os
import Sparkle

/// Updates Trestle.app through Sparkle. The runner it carries keeps running the old copy until it's
/// restarted, so the next time the app opens, `RunnerLeftBehind` restarts it without asking. An
/// update a scheduled check finds waits among the notices, in place of Sparkle's window, until the
/// person asks to see it.
@MainActor
@Observable
final class AppUpdater {
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Updates")

    @ObservationIgnored private let controller: SPUStandardUpdaterController?
    @ObservationIgnored private let delegate = UpdaterDelegate()
    @ObservationIgnored private let reminder = UpdateReminder()
    @ObservationIgnored private var readiness: NSKeyValueObservation?

    private(set) var canCheckForUpdates = false
    /// The version of an update found and not yet installed or skipped.
    private(set) var waitingVersion: String?

    var updatesItself: Bool {
        controller != nil
    }

    init() {
        guard Self.isFeedConfigured else {
            controller = nil
            Self.logger.info("This build doesn't update itself")
            return
        }
        let controller = SPUStandardUpdaterController(startingUpdater: false, updaterDelegate: delegate, userDriverDelegate: reminder)
        self.controller = controller
        reminder.onChange = { [weak self] version in self?.waitingVersion = version }
        delegate.onNoUpdate = { [weak self] in self?.waitingVersion = nil }
        controller.startUpdater()
        readiness = controller.updater.observe(\.canCheckForUpdates, options: [.initial, .new]) { [weak self] updater, _ in
            // Sparkle changes it on the main thread, so the observer runs there too.
            MainActor.assumeIsolated {
                self?.canCheckForUpdates = updater.canCheckForUpdates
            }
        }
    }

    /// Also shows an update that's waiting, in Sparkle's window.
    func checkForUpdates() {
        NSApp.activate()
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
    var onNoUpdate: (@MainActor () -> Void)?

    /// Called once the update was installed or skipped, as well as when there was none.
    nonisolated func updaterDidNotFindUpdate(_: SPUUpdater) {
        // Sparkle calls its delegates on the main thread.
        MainActor.assumeIsolated { onNoUpdate?() }
    }

    nonisolated func updater(
        _: SPUUpdater,
        userDidMake choice: SPUUserUpdateChoice,
        forUpdate _: SUAppcastItem,
        state _: SPUUserUpdateState
    ) {
        guard choice == .skip else { return }
        MainActor.assumeIsolated { onNoUpdate?() }
    }

    /// Once Sparkle replaces the app, whether it relaunches now or installs as the app quits, the
    /// runner launchd runs is the old copy's.
    nonisolated func updater(_: SPUUpdater, willInstallUpdate _: SUAppcastItem) {
        RunnerLeftBehind.restartsAfterRelaunch = true
    }
}

/// Sparkle's gentle reminders, which hand an update a scheduled check found to the app instead of
/// opening a window over whatever the person is doing.
/// https://sparkle-project.org/documentation/gentle-reminders
private final class UpdateReminder: NSObject, SPUStandardUserDriverDelegate {
    var onChange: (@MainActor (String?) -> Void)?

    nonisolated var supportsGentleScheduledUpdateReminders: Bool {
        true
    }

    nonisolated func standardUserDriverShouldHandleShowingScheduledUpdate(_: SUAppcastItem, andInImmediateFocus _: Bool) -> Bool {
        false
    }

    /// Also called for an update the person asked about, which Sparkle shows itself. It stays a
    /// notice until it's installed or skipped, since "Remind Me Later" only closes the window.
    nonisolated func standardUserDriverWillHandleShowingUpdate(
        _: Bool,
        forUpdate update: SUAppcastItem,
        state _: SPUUserUpdateState
    ) {
        let version = update.displayVersionString
        // Sparkle calls its user driver's delegate on the main thread.
        MainActor.assumeIsolated { onChange?(version) }
    }
}
#endif
