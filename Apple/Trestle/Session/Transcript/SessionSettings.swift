import SwiftUI

/// How sessions show on this device: the conversation's default width, and the hosts whose
/// Markdown images load without asking, each with a button to stop trusting it (§10 of the plan).
struct SessionSettings: View {
    @State private var hosts = TrustedImageHosts.hosts
    @AppStorage(TranscriptWidth.defaultKey) private var defaultWidth = TranscriptWidth.standard

    var body: some View {
        Form {
            Section {
                LabeledContent("Conversation width: \(defaultWidth.title)") {
                    TranscriptWidthPills(width: $defaultWidth).labelsHidden().fixedSize()
                }
            } footer: {
                Text("Each window can choose its own from its toolbar, and go back to this one with View › Conversation Width.")
                    .foregroundStyle(.secondary)
            }
            Section {
                if hosts.isEmpty {
                    Text("None yet. Choose \u{201C}Always load images from\u{201D} on an image in a session to add its host.")
                        .foregroundStyle(.secondary)
                }
                ForEach(hosts, id: \.self) { host in
                    HStack {
                        Text(host)
                        Spacer()
                        Button("Remove", systemImage: "minus.circle") {
                            TrustedImageHosts.remove(host)
                            hosts = TrustedImageHosts.hosts
                        }
                        .labelStyle(.iconOnly)
                        .buttonStyle(.borderless)
                        .help("Stop loading images from \(host) without asking")
                    }
                }
            } header: {
                Text("Trusted Image Hosts")
            } footer: {
                Text("Images in replies from these hosts load without asking. Images from other hosts wait until you choose to load them.")
                    .foregroundStyle(.secondary)
            }
        }
        .formStyle(.grouped)
        .onReceive(NotificationCenter.default.publisher(for: UserDefaults.didChangeNotification)) { _ in
            hosts = TrustedImageHosts.hosts
        }
    }
}
