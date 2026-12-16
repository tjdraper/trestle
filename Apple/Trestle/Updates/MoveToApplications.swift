#if os(macOS)
import AppKit
import os

/// Offers to move Trestle into Applications when it's opened from anywhere else, such as Downloads
/// or a disk image, where Sparkle can't replace it and macOS may run it from a read-only copy.
enum MoveToApplications {
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Updates")
    private static let declinedKey = "DeclinedMoveToApplications"

    static func offerIfNeeded() {
        #if !DEBUG
        let here = Bundle.main.bundleURL.resolvingSymlinksInPath()
        guard !isInApplications(here), !UserDefaults.standard.bool(forKey: declinedKey) else { return }

        let alert = NSAlert()
        alert.messageText = "Move Trestle to the Applications folder?"
        alert.informativeText = "Trestle updates itself, and runs its runner, from the Applications folder."
        alert.addButton(withTitle: "Move to Applications")
        alert.addButton(withTitle: "Don’t Move")
        alert.showsSuppressionButton = true
        alert.suppressionButton?.title = "Don’t ask again"
        let answer = alert.runModal()
        if alert.suppressionButton?.state == .on { UserDefaults.standard.set(true, forKey: declinedKey) }
        guard answer == .alertFirstButtonReturn else { return }
        do {
            try move(here)
        } catch {
            logger.error("Moving to Applications failed: \(String(describing: type(of: error)), privacy: .public)")
            NSAlert(error: error).runModal()
        }
        #endif
    }

    private static func isInApplications(_ url: URL) -> Bool {
        let folders = FileManager.default.urls(for: .applicationDirectory, in: [.localDomainMask, .userDomainMask])
        return folders.contains { url.deletingLastPathComponent().standardizedFileURL == $0.standardizedFileURL }
    }

    /// Copies this copy in, replacing any Trestle already there, opens it, and quits. A copy macOS
    /// runs from a read-only location, as it does for a downloaded app it hasn't moved, is left where
    /// it is, since its real location isn't known.
    private static func move(_ here: URL) throws {
        let destination = URL(filePath: "/Applications").appending(path: here.lastPathComponent)
        let files = FileManager.default
        if files.fileExists(atPath: destination.path(percentEncoded: false)) {
            try files.trashItem(at: destination, resultingItemURL: nil)
        }
        try files.copyItem(at: here, to: destination)
        if files.isDeletableFile(atPath: here.path(percentEncoded: false)) {
            try? files.trashItem(at: here, resultingItemURL: nil)
        }
        logger.info("Moved to Applications")

        let configuration = NSWorkspace.OpenConfiguration()
        configuration.createsNewApplicationInstance = true
        NSWorkspace.shared.openApplication(at: destination, configuration: configuration) { _, _ in
            DispatchQueue.main.async { NSApp.terminate(nil) }
        }
    }
}
#endif
