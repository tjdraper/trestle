#if os(macOS)
import Foundation
import Observation
import os
import ServiceManagement

/// The runner this app carries, registered with launchd as a LaunchAgent so it runs as the user,
/// at login, in their login session, where it can read Claude's login from the Keychain (§4 of the
/// plan).
@MainActor
@Observable
final class LocalRunnerRegistration {
    enum State {
        case checking
        case notRegistered
        /// Registered, and waiting for the person to turn it on in System Settings, under Login Items.
        case waitingForApproval
        case enabled
        /// The plist isn't in the bundle, which only a broken build causes.
        case missingFromBundle
    }

    /// Scripts/bundle-runner.sh writes it into the bundle at build time.
    private static let plistName = "trestle-runner.plist"
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Registration")

    private let service = SMAppService.agent(plistName: plistName)
    private(set) var state = State.checking
    private(set) var failure: String?

    /// SMAppService doesn't announce changes, and approval happens in System Settings, so this
    /// polls while it's watched.
    func watch() async {
        while !Task.isCancelled {
            refresh()
            try? await Task.sleep(for: .seconds(2))
        }
    }

    func refresh() {
        state = switch service.status {
        case .notRegistered: .notRegistered
        case .requiresApproval: .waitingForApproval
        case .enabled: .enabled
        // SMAppService also reports an agent that was never registered as not found.
        case .notFound: Self.isInBundle ? .notRegistered : .missingFromBundle
        @unknown default: .missingFromBundle
        }
    }

    func register() {
        failure = nil
        do {
            try service.register()
            Self.logger.info("Registered the runner")
        } catch {
            // Registering reports an error while it waits for approval.
            if service.status != .requiresApproval {
                Self.logger.error("Registering the runner failed: \(error.localizedDescription, privacy: .public)")
                failure = error.localizedDescription
            }
        }
        refresh()
        if state == .waitingForApproval {
            SMAppService.openSystemSettingsLoginItems()
        }
    }

    func unregister() async {
        failure = nil
        do {
            try await service.unregister()
            Self.logger.info("Unregistered the runner")
        } catch {
            Self.logger.error("Unregistering the runner failed: \(error.localizedDescription, privacy: .public)")
            failure = error.localizedDescription
        }
        refresh()
    }

    func openLoginItems() {
        SMAppService.openSystemSettingsLoginItems()
    }

    private static var isInBundle: Bool {
        FileManager.default.fileExists(atPath: Bundle.main.bundleURL
            .appending(path: "Contents/Library/LaunchAgents/\(plistName)").path(percentEncoded: false))
    }
}
#endif
