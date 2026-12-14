#if os(macOS)
import SwiftUI

/// Setting up the runner on this Mac: running it at login, the trestle command, and approving the
/// folders its sessions use.
struct ThisMacSection: View {
    let link: RunnerLink
    @State private var registration = LocalRunnerRegistration()
    @State private var commandLine = CommandLineInstaller()
    @State private var folders = FolderAccessCheck()

    var body: some View {
        Section("This Mac") {
            registrationRow
            LabeledContent {
                if !commandLine.isInstalled {
                    Button("Install…", action: commandLine.install)
                }
            } label: {
                Text("The trestle command")
                Text(commandLine.isInstalled ? "Installed in /usr/local/bin" : "Not on the PATH yet. Installing asks for your password.")
                if let failure = commandLine.failure {
                    Text(failure).foregroundStyle(.red)
                }
            }
            if link.status == .connected {
                foldersRow
            }
        }
        .task { await registration.watch() }
        .onAppear(perform: commandLine.refresh)
        .onChange(of: registration.state == .enabled) { _, enabled in
            if enabled, link.status != .connected { link.reconnect() }
        }
    }

    @ViewBuilder private var registrationRow: some View {
        LabeledContent {
            switch registration.state {
            case .notRegistered: Button("Turn On", action: registration.register)
            case .waitingForApproval: Button("Open Login Items", action: registration.openLoginItems)
            case .checking, .enabled, .missingFromBundle: EmptyView()
            }
        } label: {
            Text("Run the runner at login")
            Text(registrationSummary)
            if let failure = registration.failure {
                Text(failure).foregroundStyle(.red)
            }
        }
    }

    private var registrationSummary: String {
        switch registration.state {
        case .checking: "Checking…"
        case .notRegistered: "Sessions on this Mac need the runner, which keeps them going while Trestle is closed."
        case .waitingForApproval: "Turn Trestle on under Login Items in System Settings."
        case .enabled: "On"
        case .missingFromBundle: "This copy of Trestle is missing its runner. Download it again."
        }
    }

    private var foldersRow: some View {
        LabeledContent {
            Button(folders.isChecking ? "Checking…" : "Check Access") {
                guard let connection = link.connection else { return }
                Task { await folders.check(with: connection) }
            }
            .disabled(folders.isChecking)
        } label: {
            Text("Folders sessions can use")
            Text("macOS asks once for each, naming Trestle. Sessions in a folder it wasn't allowed wait on a prompt nobody sees.")
            ForEach(folders.folders) { folder in
                Label(folder.name, systemImage: folder.symbol)
            }
        }
    }
}

private extension FolderAccessCheck.Folder {
    var symbol: String {
        switch allowed {
        case .some(true): "checkmark.circle"
        case .some(false): "xmark.circle"
        case nil: "circle.dotted"
        }
    }
}
#endif
