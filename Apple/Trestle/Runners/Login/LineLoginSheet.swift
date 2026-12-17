import SwiftUI
import TrestleKit

/// Relays a line's login command running on the runner, in a sheet from the runner's settings.
struct LineLoginSheet: View {
    let link: RunnerLink

    var body: some View {
        if let login = link.login {
            #if os(macOS)
            VStack(alignment: .leading, spacing: 16) {
                Text("Log In to \(login.lineName) on \(login.runnerName)").font(.title2)
                LineLoginSteps(link: link, login: login)
            }
            .padding(24)
            .frame(minWidth: 480)
            #else
            NavigationStack {
                ScrollView {
                    LineLoginSteps(link: link, login: login)
                        .padding(24)
                }
                .navigationTitle("Log In to \(login.lineName) on \(login.runnerName)")
                .navigationBarTitleDisplayMode(.inline)
            }
            #endif
        }
    }
}

/// A login's steps: what the command asks, a link to open, and the code the person pastes back
/// (spec §6). Shown in the sheet and in a session's bar.
struct LineLoginSteps: View {
    @Environment(\.openURL) private var openURL
    let link: RunnerLink
    let login: LineLogin
    @State private var input = ""
    @State private var failure: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if login.prompts.isEmpty, login.outcome == nil {
                ProgressView("Starting the login…")
            }
            ForEach(Array(login.prompts.enumerated()), id: \.offset) { _, prompt in
                VStack(alignment: .leading, spacing: 6) {
                    Text(prompt.text)
                    if let url = prompt.url.flatMap(URL.init(string:)), url.scheme == "https" {
                        // The whole link shows before it opens, since it came from the runner.
                        Text(url.absoluteString)
                            .font(.callout.monospaced())
                            .textSelection(.enabled)
                            .foregroundStyle(.secondary)
                        Button("Open in Browser") { openURL(url) }
                    }
                }
            }
            if login.expectsInput {
                TextField("Code", text: $input)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit(send)
            }
            switch login.outcome {
            case "succeeded": Label("Logged in.", systemImage: "checkmark.circle").foregroundStyle(.green)
            case "failed": Label(login.failure ?? "The login failed.", systemImage: "xmark.octagon").foregroundStyle(.red)
            case "cancelled": Text("The login was cancelled.").foregroundStyle(.secondary)
            default: EmptyView()
            }
            if let failure {
                Text(failure).foregroundStyle(.red)
            }
            HStack {
                Spacer()
                if login.outcome == nil {
                    Button("Cancel", role: .cancel) { link.endLogin() }
                }
                if login.expectsInput {
                    Button("Send", action: send)
                        .keyboardShortcut(.defaultAction)
                        .disabled(input.trimmingCharacters(in: .whitespaces).isEmpty)
                } else if login.outcome != nil {
                    Button("Done") { link.endLogin() }
                        .keyboardShortcut(.defaultAction)
                }
            }
        }
    }

    private func send() {
        let text = input.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        failure = nil
        Task {
            do {
                try await link.sendLoginInput(text)
                input = ""
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }
}
