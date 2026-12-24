import Foundation
import Security

enum TerminalInterfaceError: Error {
    case couldNotStart(Int32)
    case notOurs
}

/// The `trestle` command beside this helper, started in the same terminal with a socket to ask for
/// the app's keys on.
struct TerminalInterface {
    /// The descriptor the TUI finds the socket on, after standard input, output, and error.
    private static let keysDescriptor: Int32 = 3

    let process: pid_t
    let socket: Int32

    init() throws {
        // This helper is Contents/Helpers/Trestle Terminal.app, beside trestle.
        let trestle = Bundle.main.bundleURL.deletingLastPathComponent().appending(path: "trestle").path(percentEncoded: false)
        var ends: [Int32] = [0, 0]
        guard socketpair(AF_UNIX, SOCK_STREAM, 0, &ends) == 0 else { throw TerminalInterfaceError.couldNotStart(errno) }
        socket = ends[0]

        var actions: posix_spawn_file_actions_t?
        posix_spawn_file_actions_init(&actions)
        defer { posix_spawn_file_actions_destroy(&actions) }
        for descriptor in STDIN_FILENO...STDERR_FILENO { posix_spawn_file_actions_addinherit_np(&actions, descriptor) }
        posix_spawn_file_actions_adddup2(&actions, ends[1], Self.keysDescriptor)
        var attributes: posix_spawnattr_t?
        posix_spawnattr_init(&attributes)
        defer { posix_spawnattr_destroy(&attributes) }
        posix_spawnattr_setflags(&attributes, Int16(POSIX_SPAWN_START_SUSPENDED | POSIX_SPAWN_CLOEXEC_DEFAULT))

        setenv("TRESTLE_KEYS_FD", String(Self.keysDescriptor), 1)
        var child: pid_t = 0
        var arguments: [UnsafeMutablePointer<CChar>?] = [strdup("trestle"), nil]
        defer { free(arguments[0]) }
        let result = posix_spawn(&child, trestle, &actions, &attributes, &arguments, environ)
        close(ends[1])
        guard result == 0 else { throw TerminalInterfaceError.couldNotStart(result) }
        process = child

        // Checked while it's suspended, so a program put in its place never runs with the keys.
        guard Self.isOurs(child) else {
            kill(child, SIGKILL)
            throw TerminalInterfaceError.notOurs
        }
        kill(child, SIGCONT)
    }

    /// Waits for it to end, and returns its exit code.
    func exitCode() -> Int32 {
        var status: Int32 = 0
        while waitpid(process, &status, 0) == -1, errno == EINTR { continue }
        let signal = status & 0x7f
        return signal == 0 ? (status >> 8) & 0xff : 128 + signal
    }

    /// Whether a process runs the `trestle` this app's own team signed for it.
    private static func isOurs(_ process: pid_t) -> Bool {
        guard let identifier = Bundle.main.bundleIdentifier, let team = ownTeam() else { return false }
        let command = identifier.replacing(/\.Terminal$/, with: ".trestle")
        var requirement: SecRequirement?
        let text = "anchor apple generic and identifier \"\(command)\" and certificate leaf[subject.OU] = \"\(team)\""
        var code: SecCode?
        guard SecRequirementCreateWithString(text as CFString, [], &requirement) == errSecSuccess,
              SecCodeCopyGuestWithAttributes(nil, [kSecGuestAttributePid: process] as CFDictionary, [], &code) == errSecSuccess,
              let code
        else { return false }
        return SecCodeCheckValidity(code, [], requirement) == errSecSuccess
    }

    private static func ownTeam() -> String? {
        var code: SecCode?
        var file: SecStaticCode?
        var info: CFDictionary?
        guard SecCodeCopySelf([], &code) == errSecSuccess, let code,
              SecCodeCopyStaticCode(code, [], &file) == errSecSuccess, let file,
              SecCodeCopySigningInformation(file, SecCSFlags(rawValue: kSecCSSigningInformation), &info) == errSecSuccess
        else { return nil }
        return (info as? [String: Any])?[kSecCodeInfoTeamIdentifier as String] as? String
    }
}
