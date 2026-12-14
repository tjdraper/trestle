#if os(macOS)
import Foundation
import Observation
import os

/// Puts the `trestle` command this app carries on the PATH, as a link in /usr/local/bin, which
/// macOS puts on every shell's PATH. Writing there needs an administrator, so macOS asks for the
/// password.
@MainActor
@Observable
final class CommandLineInstaller {
    static let linkPath = "/usr/local/bin/trestle"
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "CommandLine")

    private(set) var isInstalled = false
    private(set) var failure: String?

    var target: String {
        Bundle.main.bundleURL.appending(path: "Contents/Helpers/trestle").path(percentEncoded: false)
    }

    func refresh() {
        isInstalled = (try? FileManager.default.destinationOfSymbolicLink(atPath: Self.linkPath)) == target
    }

    func install() {
        failure = nil
        let script = "mkdir -p /usr/local/bin && ln -sfn \(Self.shellQuoted(target)) \(Self.shellQuoted(Self.linkPath))"
        let escaped = script.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "\"", with: "\\\"")
        let source = "do shell script \"\(escaped)\" with administrator privileges"
        var error: NSDictionary?
        NSAppleScript(source: source)?.executeAndReturnError(&error)
        if let error, (error[NSAppleScript.errorNumber] as? Int) != -128 {
            failure = error[NSAppleScript.errorMessage] as? String ?? "The trestle command couldn't be installed."
            Self.logger.error("Installing the trestle command failed")
        }
        refresh()
    }

    private static func shellQuoted(_ text: String) -> String {
        "'" + text.replacingOccurrences(of: "'", with: "'\\''") + "'"
    }
}
#endif
