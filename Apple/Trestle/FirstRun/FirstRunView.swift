#if os(macOS)
import SwiftUI

/// Walks a new person from opening Trestle to their first session, in a window of its own over
/// the dashboard: the runner, Claude Code, the extras, and a draft tab. Each step shows its live
/// state, so a Mac that's set up already only has the last step left.
struct FirstRunView: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.openWindow) private var openWindow
    @Environment(\.dismissWindow) private var dismissWindow
    @State private var registration = LocalRunnerRegistration()
    @State private var commandLine = CommandLineInstaller()
    /// Whether the person chose to follow sessions on another computer's runner instead of this
    /// Mac's, which leaves this Mac's runner off until it's turned on in Settings.
    @State private var usesOtherRunner = false
    @State private var isPairing = false
    @State private var contentHeight: CGFloat = 0

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                header
                runnerStep
                if usesOtherRunner {
                    pairingStep(number: 2)
                    startStep(number: 3)
                } else {
                    ClaudeCodeStep(number: 2, link: local, isReachable: runnerIsReady)
                    extrasStep
                    startStep(number: 4)
                }
                HStack {
                    Spacer()
                    Button(sessionRunner == nil ? "Set Up Later" : "Done", action: finish)
                        .controlSize(.large)
                        .help("Close this window. Settings has these settings, and Window › Welcome to Trestle brings it back.")
                }
            }
            .padding(32)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { contentHeight = $0 }
        }
        .frame(minWidth: 600, idealWidth: 680, minHeight: 300)
        .background(FirstRunWindowPlacement(contentHeight: contentHeight))
        .navigationTitle("Welcome to Trestle")
        .task { await registration.watch() }
        .onAppear(perform: commandLine.refresh)
        .onChange(of: registration.state == .enabled) { _, enabled in
            if enabled, let local, local.status != .connected { local.reconnect() }
        }
        .sheet(isPresented: $isPairing) {
            AddRunnerSheet { _ in
                // The steps show the new runner from the store, with nothing to select.
            }
        }
    }

    private var local: RunnerLink? { runners.local }
    private var pairedLinks: [RunnerLink] { runners.links.filter { !$0.isLocal } }

    private var runnerIsReady: Bool {
        registration.state == .enabled && local?.status == .connected
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Welcome to Trestle").font(.largeTitle.weight(.semibold))
            Text("""
                Trestle runs your Claude Code sessions in the background, on this Mac and your other \
                computers, and you follow them from here or from your phone.
                """)
                .font(.title3)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.bottom, 12)
    }

    private var runnerStep: some View {
        FirstRunStep(number: 1, title: "Run the runner at login", progress: runnerProgress) {
            if usesOtherRunner {
                Text("Skipped. Sessions run on another computer's runner. Turn this Mac's on later in Settings › This Mac.")
                    .foregroundStyle(.secondary)
                Button("Use This Mac's Runner Instead") { usesOtherRunner = false }
            } else {
                runnerDetails
            }
        }
    }

    private var runnerProgress: FirstRunProgress {
        if usesOtherRunner { return .skipped }
        return runnerIsReady ? .done : .current
    }

    @ViewBuilder private var runnerDetails: some View {
        switch registration.state {
        case .checking:
            ProgressView().controlSize(.small)
        case .notRegistered:
            Text("The runner keeps sessions going in the background, even while Trestle is closed, and starts when you log in.")
            HStack {
                Button("Turn On", action: registration.register)
                    .buttonStyle(.borderedProminent)
                Button("Skip, and Use Another Computer's Runner") { usesOtherRunner = true }
            }
        case .waitingForApproval:
            Text("macOS needs you to allow it: turn Trestle on under Login Items in System Settings, and come back here.")
            Button("Open Login Items", action: registration.openLoginItems)
        case .enabled:
            if local?.status == .connected {
                Text("On, and Trestle is connected to it.").foregroundStyle(.secondary)
            } else {
                ProgressView("Connecting to the runner…").controlSize(.small)
            }
        case .missingFromBundle:
            Text("This copy of Trestle is missing its runner. Download it again.").foregroundStyle(.red)
        }
        if let failure = registration.failure {
            Text(failure).foregroundStyle(.red)
        }
    }

    private var extrasStep: some View {
        FirstRunStep(number: 3, title: "Optional extras", progress: runnerIsReady ? .current : .waiting) {
            ExtraRow(
                title: "The trestle command",
                detail: "Start and follow sessions from a terminal. Installing asks for your password.",
                failure: commandLine.failure
            ) {
                if commandLine.isInstalled {
                    Text("Installed").foregroundStyle(.secondary)
                } else {
                    Button("Install…", action: commandLine.install)
                }
            }
            ExtraRow(
                title: "A runner on another computer",
                detail: pairedSummary ?? "Follow sessions on another computer too, such as a server."
            ) {
                Button(pairedLinks.isEmpty ? "Pair…" : "Pair Another…") { isPairing = true }
            }
        }
    }

    private var pairedSummary: String? {
        guard !pairedLinks.isEmpty else { return nil }
        return "Paired with " + pairedLinks.map(\.name).formatted(.list(type: .and)) + "."
    }

    private func pairingStep(number: Int) -> some View {
        FirstRunStep(number: number, title: "Pair with a runner", progress: pairedLinks.isEmpty ? .current : .done) {
            Text("""
                On a computer whose runner is on, open a pairing window: Pair a Device in Trestle's \
                settings there, or trestle pair in its terminal. Then paste its code here.
                """)
            if let pairedSummary {
                Text(pairedSummary).foregroundStyle(.secondary)
            }
            if pairedLinks.isEmpty {
                Button("Pair…") { isPairing = true }.buttonStyle(.borderedProminent)
            } else {
                Button("Pair Another…") { isPairing = true }
            }
        }
    }

    private var sessionRunner: RunnerLink? {
        if usesOtherRunner {
            return pairedLinks.first { $0.status == .connected } ?? pairedLinks.first
        }
        return runnerIsReady && ClaudeCodeStep.isReady(local) ? local : nil
    }

    private func startStep(number: Int) -> some View {
        FirstRunStep(number: number, title: "Start a session", progress: sessionRunner == nil ? .waiting : .current) {
            Text("A new tab opens, where you choose a folder and write your first prompt.")
            Button("Start a Session", action: startSession)
                .buttonStyle(.borderedProminent)
        }
    }

    private func startSession() {
        guard let link = sessionRunner else { return }
        tabs.newSession(at: DraftPlace(runnerID: link.id), with: openWindow)
        finish()
    }

    private func finish() {
        FirstRunGate.finish()
        dismissWindow(id: FirstRunGate.windowID)
    }
}

/// One optional extra: what it is, on the left, and its button, kept whole on the right.
private struct ExtraRow<Action: View>: View {
    let title: String
    let detail: String
    var failure: String?
    @ViewBuilder let action: Action

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                Text(detail).font(.callout).foregroundStyle(.secondary)
                if let failure {
                    Text(failure).font(.callout).foregroundStyle(.red)
                }
            }
            Spacer(minLength: 0)
            action.fixedSize()
        }
    }
}
#endif
