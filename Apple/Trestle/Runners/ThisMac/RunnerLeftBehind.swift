#if os(macOS)
import Foundation
import Observation
import os
import TrestleKit

/// Notices when launchd runs a runner older than the one this copy of Trestle.app carries, or one
/// registered from another copy, as after replacing the app by hand, and brings the runner up to
/// this copy. After a Sparkle update it does so without asking, since the person chose to update.
@MainActor
@Observable
final class RunnerLeftBehind {
    struct Versions: Equatable {
        let runnerVersion: String
        let appVersion: String
        /// The copy of Trestle.app the runner was registered from, when it isn't this one.
        let otherCopy: String?
    }

    enum Progress: Equatable {
        case idle
        /// The runner is finishing the turns under way before it restarts.
        case restarting(turnsRunning: Int)
        /// Waiting for the turns under way before registering this copy's runner.
        case waitingForTurns
        case failed(String)
    }

    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Registration")
    private nonisolated static let restartKey = "RestartRunnerAfterUpdate"
    /// How long registering this copy's runner waits for turns, as the runner itself waits when
    /// it restarts.
    private static let turnLimit = Duration.seconds(600)

    /// Set just before Sparkle installs an update.
    nonisolated static var restartsAfterRelaunch: Bool {
        get { UserDefaults.standard.bool(forKey: restartKey) }
        set { UserDefaults.standard.set(newValue, forKey: restartKey) }
    }

    /// What to ask the person about, while they haven't answered.
    private(set) var asking: Versions?
    /// What the person chose to update later, which waits among the notices.
    private(set) var postponed: Versions?
    private(set) var progress = Progress.idle
    private var answered: Versions?

    /// Compares the runner `link` reaches with the one this app carries, once it's connected.
    func check(_ link: RunnerLink) async {
        #if DEBUG
        // A Debug copy reaches the installed runner, which it never takes over.
        return
        #else
        guard link.isLocal, let connection = link.connection,
              let status = try? await connection.status(), let versions = Self.behind(status) else {
            Self.restartsAfterRelaunch = false
            postponed = nil
            if case .restarting = progress { progress = .idle }
            return
        }
        Self.logger.info("This Mac's runner is behind this copy of Trestle: otherCopy=\(versions.otherCopy != nil, privacy: .public)")
        if Self.restartsAfterRelaunch {
            Self.restartsAfterRelaunch = false
            await bringUp(link, versions)
        } else if versions != answered {
            asking = versions
        } else if progress == .idle {
            postponed = versions
        }
        #endif
    }

    func updateNow(_ link: RunnerLink) {
        guard let versions = asking ?? postponed else { return }
        asking = nil
        postponed = nil
        answered = versions
        Task { await bringUp(link, versions) }
    }

    func later() {
        guard let versions = asking else { return }
        answered = versions
        postponed = versions
        asking = nil
    }

    func dismissFailure() {
        if case .failed = progress { progress = .idle }
    }

    private func bringUp(_ link: RunnerLink, _ versions: Versions) async {
        if versions.otherCopy == nil {
            await restart(link)
        } else {
            await registerThisCopy(link)
        }
    }

    private func restart(_ link: RunnerLink) async {
        guard let connection = link.connection else { return }
        do {
            let turns = try await connection.restartRunner()
            progress = .restarting(turnsRunning: turns)
            Self.logger.info("Restarting this Mac's runner into this copy's build: turns=\(turns, privacy: .public)")
        } catch let error as ProtocolError where error.code == ProtocolError.methodNotFound {
            // A runner from before runner/restart can only be restarted by launchd, which stops it
            // at once, cutting short any turn under way.
            Self.logger.info("This Mac's runner predates runner/restart, so launchd restarts it")
            if !Self.kickstart() {
                progress = .failed("The runner didn't restart. Quit and reopen Trestle to try again.")
            }
        } catch {
            Self.logger.error("Restarting this Mac's runner failed: \(String(describing: type(of: error)), privacy: .public)")
            progress = .failed("The runner didn't restart. Quit and reopen Trestle to try again.")
        }
    }

    /// launchd keeps a LaunchAgent's path, so the runner is registered again from this copy, once
    /// no turn is under way, since unregistering stops it at once.
    private func registerThisCopy(_ link: RunnerLink) async {
        progress = .waitingForTurns
        let clock = ContinuousClock()
        let deadline = clock.now + Self.turnLimit
        while clock.now < deadline, link.sessions.byID.values.contains(where: \.isInTurn) {
            try? await Task.sleep(for: .seconds(2))
        }
        let registration = LocalRunnerRegistration()
        await registration.unregister()
        registration.register()
        progress = registration.failure.map(Progress.failed) ?? .idle
        link.reconnect()
    }

    /// Restarts this copy's LaunchAgent, which needs no password since it's the user's own.
    private static func kickstart() -> Bool {
        guard let bundleID = Bundle.main.bundleIdentifier else { return false }
        let launchctl = Process()
        launchctl.executableURL = URL(filePath: "/bin/launchctl")
        launchctl.arguments = ["kickstart", "-k", "gui/\(getuid())/\(bundleID).runner"]
        do {
            try launchctl.run()
            launchctl.waitUntilExit()
            return launchctl.terminationStatus == 0
        } catch {
            return false
        }
    }

    /// What differs between the runner `status` describes and this copy, or nil when nothing does
    /// or the runner isn't carried by an app.
    static func behind(_ status: RunnerStatus, bundle: Bundle = .main) -> Versions? {
        // A runner from before runner/status named its build and app was still carried by
        // Trestle.app, unless it was built from source, whose version is "dev".
        let unnamedApp = status.build == nil && status.version != "dev" ? bundle.bundlePath : nil
        guard let runnerApp = status.app ?? unnamedApp else { return nil }
        let thisCopy = bundle.bundleURL.resolvingSymlinksInPath().standardizedFileURL.path(percentEncoded: false)
        let runnerCopy = URL(filePath: runnerApp).resolvingSymlinksInPath().standardizedFileURL.path(percentEncoded: false)
        let appBuild = bundle.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? ""
        let appVersion = bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? appBuild
        let otherCopy = runnerCopy.trimmingSuffix("/") == thisCopy.trimmingSuffix("/") ? nil : runnerApp
        let older = status.build.map { BuildNumber.isOlder($0, than: appBuild) } ?? true
        guard otherCopy != nil || older else { return nil }
        return Versions(runnerVersion: status.version ?? status.build ?? "unknown", appVersion: appVersion, otherCopy: otherCopy)
    }
}

/// Builds such as 2026.0.1, compared number by number.
enum BuildNumber {
    static func isOlder(_ build: String, than other: String) -> Bool {
        let lhs = build.split(separator: ".").map { Int($0) ?? 0 }
        let rhs = other.split(separator: ".").map { Int($0) ?? 0 }
        for index in 0..<max(lhs.count, rhs.count) {
            let left = index < lhs.count ? lhs[index] : 0
            let right = index < rhs.count ? rhs[index] : 0
            if left != right { return left < right }
        }
        return false
    }
}

private extension SessionSummary {
    var isInTurn: Bool {
        status == .running || status == .waitingOnPerson
    }
}

private extension String {
    func trimmingSuffix(_ suffix: String) -> String {
        hasSuffix(suffix) ? String(dropLast(suffix.count)) : self
    }
}
#endif
