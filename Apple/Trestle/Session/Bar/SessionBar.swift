import SwiftUI
import TrestleKit

/// The native bar for what needs a person in a session (§10 of the plan): a terminal holding it, a
/// login its line needs, and the permission requests and forms waiting, answered here and never in
/// the transcript.
struct SessionBar: View {
    let link: RunnerLink
    let follower: SessionFollower
    let width: TranscriptWidth
    @State private var index = 0
    @State private var failure: String?

    var body: some View {
        VStack(spacing: 0) {
            if isShown {
                Divider()
                VStack(alignment: .leading, spacing: 8) {
                    content
                    if let failure {
                        Text(failure).font(.callout).foregroundStyle(.red)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.vertical, 12)
                .transcriptColumn(width)
                #if os(iOS)
                // A button on iPad is only its text unless it's given a border, unlike a Mac's.
                .buttonStyle(.bordered)
                #endif
            }
        }
        .background(.bar)
        .onChange(of: follower.waiting.map(\.id)) { old, ids in
            for answered in Set(old).subtracting(ids) { FormAnswers.forget(answered) }
            index = min(index, max(ids.count - 1, 0))
            failure = nil
        }
        .onChange(of: follower.state) { failure = nil }
    }

    private var isShown: Bool {
        follower.state == .heldByTerminal || follower.summary?.importedFrom != nil || loginShown || !follower.waiting.isEmpty
            || follower.answeredElsewhere != nil || failure != nil
    }

    private var loginShown: Bool {
        guard let line else { return false }
        return link.login?.lineName == line.name || needsLogin(line)
    }

    @ViewBuilder
    private var content: some View {
        if follower.state == .heldByTerminal {
            terminal
        } else if let source = follower.summary?.importedFrom {
            Label("Imported from \(source), to read and search. It can’t go on here.", systemImage: "square.and.arrow.down")
                .foregroundStyle(.secondary)
        } else if let line, let login = link.login, login.lineName == line.name {
            LineLoginSteps(link: link, login: login)
                .onChange(of: login.outcome) { _, outcome in
                    if outcome == "succeeded" { follower.loginSucceeded() }
                }
        } else if let line, needsLogin(line) {
            loginNeeded(line)
        } else if !follower.waiting.isEmpty {
            waiting
        } else if let note = follower.answeredElsewhere {
            Label(note, systemImage: "checkmark.circle").foregroundStyle(.secondary)
                .frame(maxWidth: .infinity, alignment: .leading)
                .task(id: note) {
                    try? await Task.sleep(for: .seconds(4))
                    if follower.answeredElsewhere == note { follower.answeredElsewhere = nil }
                }
        }
    }

    private var line: Line? {
        link.lines.first { $0.lineId == follower.summary?.lineId }
    }

    /// Only once the line or a turn says so, since a line that can't report its login says unknown
    /// until a request fails.
    private func needsLogin(_ line: Line) -> Bool {
        line.login?.status == .unauthenticated || follower.turnError?.code == ProtocolError.loginRequired
    }

    private var terminal: some View {
        HStack {
            Label("Open in Terminal on \(link.name). Following without sending.", systemImage: "terminal")
            Spacer()
            if follower.canTakeOver {
                Button("Take Over") {
                    act {
                        do {
                            try await link.takeOver(follower)
                        } catch let error as ProtocolError where error.code == ProtocolError.heldByTerminal {
                            throw TakeOverRefused()
                        }
                    }
                }
                .help("Open the session here, once you've quit Claude in the terminal")
            }
        }
    }

    private func loginNeeded(_ line: Line) -> some View {
        HStack {
            Label("\(line.name) on \(link.name) needs you to log in.", systemImage: "person.crop.circle.badge.exclamationmark")
            Spacer()
            Button("Log In…") { act { try await link.startLogin(line) } }
                .defaultAction()
        }
    }

    private var waiting: some View {
        VStack(alignment: .leading, spacing: 8) {
            if follower.waiting.count > 1 {
                HStack {
                    Text("\(index + 1) of \(follower.waiting.count)").font(.caption).foregroundStyle(.secondary)
                    Button("Previous", systemImage: "chevron.left") { index -= 1 }.disabled(index == 0)
                    Button("Next", systemImage: "chevron.right") { index += 1 }.disabled(index >= follower.waiting.count - 1)
                }
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
            }
            switch follower.waiting[min(index, follower.waiting.count - 1)] {
            case .permission(let request):
                PermissionRequestView(request: request) { optionId in
                    act { try await link.answerPermission(request.permissionId, optionId: optionId, for: follower) }
                }
                .id(request.permissionId)
            case .form(let request):
                FormRequestView(request: request) { action, content in
                    act { try await link.answerForm(request.formId, action: action, content: content, for: follower) }
                }
                .id(request.formId)
            }
        }
    }

    private func act(_ work: @escaping () async throws -> Void) {
        failure = nil
        Task {
            do {
                try await work()
            } catch let error as ProtocolError where error.code == ProtocolError.alreadyAnswered {
                // The resolution has arrived or is on its way, and takes the request out of the bar.
                if case .string(let device) = error.data?["answeredBy"]?["name"] {
                    follower.answeredElsewhere = "Answered on \(device)"
                }
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }
}

private struct TakeOverRefused: LocalizedError {
    var errorDescription: String? {
        "The terminal still has this session open. Quit Claude in the terminal, then take over."
    }
}

extension View {
    /// The button Return presses. The Mac draws it in the accent color for its shortcut alone, and
    /// an iPad needs the style too.
    @ViewBuilder
    func defaultAction() -> some View {
        #if os(iOS)
        keyboardShortcut(.defaultAction).buttonStyle(.borderedProminent)
        #else
        keyboardShortcut(.defaultAction)
        #endif
    }
}
