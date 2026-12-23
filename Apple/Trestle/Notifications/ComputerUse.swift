#if os(macOS)
import AppKit
import os

/// Whether someone is using this Mac, in any app, which the runners are told so they hold back pushes
/// to the person's iPhone and iPad. It reads how long the keyboard and mouse have gone unused, and
/// nothing else about them.
@MainActor
final class ComputerUse {
    /// The setting that turns this off, for a Mac that agents drive and nobody works at.
    nonisolated static let holdsPushesKey = "holdsPushesWhileInUse"

    /// What the runners are told.
    private(set) var isReported = false
    private var task: Task<Void, Never>?
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Notifications")

    /// Calls `changed` with each change to what the runners are told, the first as soon as someone is
    /// found using it.
    func start(_ changed: @escaping @MainActor (Bool) -> Void) {
        guard task == nil else { return }
        // Asked again and again, since macOS says when the Mac was last used only when asked, and
        // following the events themselves would need the person's permission.
        task = Task { [weak self] in
            while !Task.isCancelled {
                self?.check(changed)
                try? await Task.sleep(for: .seconds(15), tolerance: .seconds(5))
            }
        }
    }

    private func check(_ changed: (Bool) -> Void) {
        let session = CGSessionCopyCurrentDictionary() as? [String: Any]
        let isInUse = Self.isInUse(
            unusedFor: Self.unusedFor,
            isLocked: session?["CGSSessionScreenIsLocked"] as? Bool ?? false,
            isOnScreen: session?[kCGSessionOnConsoleKey as String] as? Bool ?? false
        )
        let now = isInUse && Self.holdsPushes(in: .standard)
        guard now != isReported else { return }
        isReported = now
        Self.logger.info("Whether this Mac is reported in use changed: \(now, privacy: .public)")
        changed(now)
    }

    /// On until someone turns it off.
    nonisolated static func holdsPushes(in defaults: UserDefaults) -> Bool {
        defaults.object(forKey: holdsPushesKey) as? Bool ?? true
    }

    /// `isOnScreen` is false while another account has the screen.
    nonisolated static func isInUse(unusedFor: TimeInterval, isLocked: Bool, isOnScreen: Bool) -> Bool {
        isOnScreen && !isLocked && unusedFor < 120
    }

    private static var unusedFor: TimeInterval {
        // `kCGAnyInputEventType`, which Swift has no name for.
        guard let any = CGEventType(rawValue: ~0) else { return .infinity }
        return CGEventSource.secondsSinceLastEventType(.hidSystemState, eventType: any)
    }
}
#endif
