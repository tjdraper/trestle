#if os(macOS)
import SwiftUI
import TrestleKit

/// Claude Code on this Mac's runner, from its line's state (§5 of the plan): installed, new
/// enough, and logged in, with what fixes whichever isn't.
struct ClaudeCodeStep: View {
    static let installPage = URL(string: "https://code.claude.com/docs/en/setup")

    let number: Int
    let link: RunnerLink?
    /// Whether the runner step before it is done, without which there's nothing to check.
    let isReachable: Bool
    @Environment(\.openURL) private var openURL
    @State private var failure: String?

    var body: some View {
        FirstRunStep(number: number, title: "Claude Code", progress: progress) {
            if isReachable {
                details
            } else {
                Text("Trestle runs your installed Claude Code, with your own login and settings.")
                    .foregroundStyle(.secondary)
            }
        }
        .task(id: needsRecheck) {
            // The runner checks again each time its lines are listed, so installing or updating
            // Claude Code shows here without a click.
            while needsRecheck, !Task.isCancelled {
                try? await Task.sleep(for: .seconds(5))
                await link?.recheckLines()
            }
        }
    }

    static func isReady(_ link: RunnerLink?) -> Bool {
        guard let line = line(of: link) else { return false }
        return line.status == .running && !line.needsLogin
    }

    /// The Claude line, or the runner's first line should it ship without one.
    private static func line(of link: RunnerLink?) -> Line? {
        guard let link, link.status == .connected else { return nil }
        return link.lines.first { $0.lineId == "claude" } ?? link.lines.first
    }

    private var line: Line? { Self.line(of: link) }

    private var progress: FirstRunProgress {
        guard isReachable else { return .waiting }
        return Self.isReady(link) ? .done : .current
    }

    private var needsRecheck: Bool {
        isReachable && [.harnessMissing, .harnessTooOld].contains(line?.status)
    }

    @ViewBuilder private var details: some View {
        if let line, let link {
            switch line.status {
            case .harnessMissing:
                missing(line)
            case .harnessTooOld:
                Text("""
                    Trestle needs Claude Code \(line.harness?.minimum ?? "") or later, and this Mac has \
                    \(line.harness?.version ?? "an older one"). Run claude update in a terminal.
                    """)
                checkAgain
            case .running where line.needsLogin:
                loggedOut(line, on: link)
            case .running:
                Text(line.summary).foregroundStyle(.secondary)
            case .crashed:
                Text("Claude Code's agent keeps crashing on this Mac. Trestle tries again when a session starts.")
                    .foregroundStyle(.orange)
            case .starting, .restarting, .unknown:
                ProgressView("Checking Claude Code…").controlSize(.small)
            }
        } else {
            ProgressView("Checking Claude Code…").controlSize(.small)
        }
        if let failure {
            Text(failure).foregroundStyle(.red)
        }
    }

    /// The runner looks on the PATH the login shell sets up without a terminal, so a harness it
    /// can't find may still be installed, and a shell that couldn't be read is usually waiting on
    /// a macOS privacy prompt for iCloud Drive or a folder its config reads.
    @ViewBuilder private func missing(_ line: Line) -> some View {
        if line.harness?.loginShellFailed == true {
            Text("""
                The runner couldn't read your login shell's PATH. macOS may be asking whether Trestle \
                can use iCloud Drive, or files in a folder your shell's settings read. Look for that \
                prompt and allow it, and Trestle checks again.
                """)
            checkAgain
        } else {
            if let shell = line.harness?.loginShell {
                Text("""
                    Claude Code wasn't found on the PATH \(shell) sets up at login, or where its installer \
                    puts it. Install it, or add its folder to \(shell)'s PATH in a file \(shell) reads at login.
                    """)
            } else {
                Text("Claude Code wasn't found on this Mac. Install it, and Trestle checks again.")
            }
            HStack {
                if let page = Self.installPage {
                    Button("Install Claude Code…") { openURL(page) }
                }
                checkAgain
            }
        }
    }

    @ViewBuilder private func loggedOut(_ line: Line, on link: RunnerLink) -> some View {
        if let login = link.login {
            LineLoginSteps(link: link, login: login)
        } else {
            Text("Log in to Claude Code, and sessions on this Mac use that login.")
            Button("Log In…") {
                failure = nil
                Task {
                    do {
                        try await link.startLogin(line)
                    } catch {
                        failure = FailureText.describe(error)
                        link.endLogin()
                    }
                }
            }
        }
    }

    private var checkAgain: some View {
        Button("Check Again") {
            Task { await link?.recheckLines() }
        }
    }
}
#endif
