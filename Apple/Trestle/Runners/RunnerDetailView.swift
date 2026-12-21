import SwiftUI
import TrestleKit

/// One runner: how it's reached, the forms its lines ask outside any session, its lines and their
/// logins, the devices paired with it, and its settings.
struct RunnerDetailView: View {
    @Environment(RunnersStore.self) private var runners
    let link: RunnerLink
    @State private var isForgetting = false

    var body: some View {
        Form {
            if link.status == .connected {
                LineFormsSection(link: link)
            }
            #if os(macOS)
            if link.isLocal {
                ThisMacSection(link: link)
            }
            #endif
            if link.status != .connected {
                ConnectionSection(link: link)
            }
            if link.status == .connected {
                LinesSection(link: link)
                DevicesSection(link: link)
                if link.notifications.isTooOld {
                    Section("iPhone and iPad Notifications") { NotificationsNeedUpdate(link: link) }
                } else {
                    PushKeySection(link: link)
                }
                if link.settings != nil {
                    RunnerSettingsSection(link: link)
                }
            }
            if !link.isLocal {
                Section {
                    Button("Forget This Runner…", role: .destructive) { isForgetting = true }
                }
            }
        }
        .formStyle(.grouped)
        .navigationTitle(link.name)
        #if os(macOS)
        .navigationSubtitle(link.version.map { "Trestle \($0)" } ?? "")
        #endif
        .confirmationDialog("Forget \(link.name)?", isPresented: $isForgetting) {
            Button("Forget", role: .destructive) { Task { await runners.forget(link) } }
        } message: {
            Text("This device stops using \(link.name), and revokes its own access there. Using it again means pairing again.")
        }
    }
}

private struct ConnectionSection: View {
    let link: RunnerLink

    var body: some View {
        Section {
            switch link.status {
            case .connecting:
                Label("Connecting to \(link.name)…", systemImage: "arrow.triangle.2.circlepath")
            case .unreachable:
                LabeledContent {
                    Button("Try Again") { link.reconnect() }
                } label: {
                    Text(link.isLocal ? "The runner on this Mac isn't running." : "\(link.name) isn't answering.")
                    Text("Trestle keeps trying, and connects once it's back.")
                }
            case .refused(let reason):
                Label(reason, systemImage: "exclamationmark.octagon")
                    .foregroundStyle(.red)
            case .incompatible(let runnerIsNewer):
                Label(link.incompatibilityText(runnerIsNewer: runnerIsNewer), systemImage: "exclamationmark.octagon")
                    .foregroundStyle(.red)
            case .connected:
                EmptyView()
            }
        }
    }
}
