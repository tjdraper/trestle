import SwiftUI
import TrestleKit

/// The runner's lines, shown as agents, whether each one's harness is there, and whether it's logged in.
struct LinesSection: View {
    let link: RunnerLink
    @State private var failure: String?
    @State private var updating: Set<String> = []

    var body: some View {
        Section("Agents") {
            if link.lines.isEmpty {
                Text("This runner has no agents.").foregroundStyle(.secondary)
            }
            ForEach(link.lines) { line in
                LabeledContent {
                    if updating.contains(line.lineId) {
                        ProgressView().controlSize(.small)
                    } else if line.canUpdateHarness {
                        Button("Update") { update(line) }
                    } else if line.needsLogin {
                        Button("Log In…") { start(line) }
                    }
                } label: {
                    HStack {
                        LineIcon(icon: line.icon)
                        VStack(alignment: .leading) {
                            Text(line.name)
                            Text(line.summary)
                                .foregroundStyle(line.needsAttention ? Color.orange : Color.secondary)
                            if let latest = line.harness?.latest {
                                Text(updating.contains(line.lineId) ? "Updating to \(latest)…" : "Update available: \(latest)")
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                }
            }
            if let failure {
                Text(failure).foregroundStyle(.red)
            }
        }
        .sheet(isPresented: Binding(get: { link.login != nil }, set: { if !$0 { link.endLogin() } })) {
            LineLoginSheet(link: link)
        }
    }

    /// Runs the harness's own updater on the runner, which answers once it's done.
    private func update(_ line: Line) {
        guard let connection = link.connection else { return }
        failure = nil
        updating.insert(line.lineId)
        Task {
            defer { updating.remove(line.lineId) }
            do {
                _ = try await connection.updateHarness(lineId: line.lineId)
            } catch let error as ProtocolError where error.code == ProtocolError.harnessUpdateFailed {
                let output = if case .string(let text)? = error.data?["output"], !text.isEmpty { text } else { error.message }
                failure = "\(line.name) didn't update. It said: \(output)"
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }

    private func start(_ line: Line) {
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

private struct LineIcon: View {
    let icon: Line.Icon?

    var body: some View {
        Group {
            if let icon, icon.mimeType != "image/svg+xml",
               let data = Data(base64Encoded: icon.data), let image = PlatformImage(data: data) {
                Image(platformImage: image).resizable().scaledToFit()
            } else {
                Image(systemName: "terminal")
            }
        }
        .frame(width: 20, height: 20)
    }
}

extension Line {
    /// A login problem, or nothing at all when the harness is missing, too old, or crashed, which a
    /// login wouldn't fix.
    var needsLogin: Bool {
        status == .running && (login?.status == .unauthenticated || login?.status == .unknown)
    }

    /// A newer harness, or one too old to run, that the runner can update with the harness's own updater.
    var canUpdateHarness: Bool {
        harness?.updatable == true && (harness?.latest != nil || status == .harnessTooOld)
    }

    var needsAttention: Bool {
        needsLogin || [.crashed, .harnessMissing, .harnessTooOld].contains(status)
    }

    var summary: String {
        switch status {
        case .starting: return "Starting…"
        case .restarting: return "Restarting after a crash…"
        case .crashed: return "Crashed, and keeps crashing"
        case .harnessMissing:
            // The runner searches the login shell's PATH, which a terminal running another shell
            // may not share, so the harness may well be installed.
            if harness?.loginShellFailed == true {
                return "Couldn't read the login shell's PATH. On a Mac, look for a prompt asking to allow Trestle access."
            }
            if let shell = harness?.loginShell {
                return "Its harness wasn't found on the PATH \(shell) sets up at login"
            }
            return "Its harness wasn't found on this runner"
        case .harnessTooOld:
            return "Needs version \(harness?.minimum ?? "?") or later, and has \(harness?.version ?? "an older one")"
        case .running, .unknown:
            let version = harness?.version.map { "Version \($0)" }
            let login = switch login?.status {
            case .authenticated: "Logged in"
            case .unauthenticated: "Not logged in"
            case .notRequired: "No login needed"
            case .unknown, nil: "Login not checked yet"
            }
            return [version, login].compactMap(\.self).joined(separator: " · ")
        }
    }
}
