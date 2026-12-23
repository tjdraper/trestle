import SwiftUI
import TrestleKit
import UserNotifications

/// Which notifications this device gets from each of its runners (§12 of the plan).
struct NotificationSettings: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.openURL) private var openURL
    @State private var isDenied = false
    #if os(macOS)
    @AppStorage(ComputerUse.holdsPushesKey) private var holdsPushes = true
    #endif

    var body: some View {
        Form {
            if isDenied {
                Section {
                    LabeledContent {
                        Button("Open Settings") { openSystemSettings() }
                    } label: {
                        Text("Notifications are turned off for Trestle.")
                        Text("None of the ones below show until they're allowed.")
                    }
                }
            }
            ForEach(runners.links) { link in
                RunnerNotificationsSection(link: link)
            }
            Section {
                EmptyView()
            } footer: {
                Text(footer).foregroundStyle(.secondary)
            }
            #if os(macOS)
            Section {
                Toggle("Hold back their notifications while this Mac is in use", isOn: $holdsPushes)
            } header: {
                Text("iPhone and iPad")
            } footer: {
                Text("""
                A session that finishes notifies them once you’ve stepped away, and one that needs you after 30 seconds. \
                Turn this off on a Mac that agents drive and nobody works at.
                """)
                .foregroundStyle(.secondary)
            }
            #endif
        }
        .formStyle(.grouped)
        .task(id: scenePhase) {
            isDenied = await UNUserNotificationCenter.current().notificationSettings().authorizationStatus == .denied
        }
    }

    private var footer: String {
        #if os(macOS)
        "These are for this Mac alone, and show while Trestle is open. Each device has its own."
        #else
        """
        These are for this device alone. They come through Apple’s push service, which is sent the session’s title and \
        the runner’s name, and nothing else from the session.
        """
        #endif
    }

    private func openSystemSettings() {
        #if os(macOS)
        let address = "x-apple.systempreferences:com.apple.Notifications-Settings.extension"
        #else
        let address = UIApplication.openNotificationSettingsURLString
        #endif
        if let url = URL(string: address) { openURL(url) }
    }
}

/// In place of a runner's notifications when it's older than they are.
struct NotificationsNeedUpdate: View {
    let link: RunnerLink

    var body: some View {
        Text("Update Trestle on \(link.name) to set up its notifications.").foregroundStyle(.secondary)
    }
}

private struct RunnerNotificationsSection: View {
    let link: RunnerLink
    @State private var outcome: String?

    var body: some View {
        Section(link.name) {
            if link.status != .connected {
                Text("\(link.name) isn’t connected.").foregroundStyle(.secondary)
            } else if link.notifications.isTooOld {
                NotificationsNeedUpdate(link: link)
            } else if let current = link.notifications.current {
                Toggle("When a session needs you", isOn: choice(\.needsYou))
                Toggle("When a session finishes", isOn: choice(\.finished))
                #if os(iOS)
                // A runner older than the warnings has no setting for them.
                if link.settings?.buildExpiryWarnings != nil {
                    Toggle("When a TestFlight build is about to expire", isOn: choice(\.buildExpiry))
                }
                if current.push.keyId == nil {
                    Text("\(link.name) can’t send notifications yet. Give it a push key in its own settings.")
                        .foregroundStyle(.secondary)
                } else {
                    Button("Send a Test Notification", action: sendTest)
                }
                #endif
            } else {
                ProgressView()
            }
            if let outcome {
                Text(outcome).foregroundStyle(.secondary)
            }
        }
        // Another device may have given the runner its key since this one connected.
        .task {
            if let connection = link.connection { await link.notifications.load(from: connection) }
        }
    }

    private func choice(_ kind: WritableKeyPath<NotificationChoices, Bool>) -> Binding<Bool> {
        Binding(
            get: { link.notifications.choices[keyPath: kind] },
            set: { isOn in
                var choices = link.notifications.choices
                choices[keyPath: kind] = isOn
                attempt { try await link.notifications.choose(choices, on: link.connection) }
            }
        )
    }

    private func sendTest() {
        attempt(success: "Sent. It shows in a moment.") {
            guard let connection = link.connection else { throw ConnectionError.closed }
            try await connection.testNotification()
        }
    }

    private func attempt(success: String? = nil, _ action: @escaping () async throws -> Void) {
        outcome = nil
        Task {
            do {
                try await action()
                outcome = success
            } catch {
                outcome = FailureText.describe(error)
            }
        }
    }
}
