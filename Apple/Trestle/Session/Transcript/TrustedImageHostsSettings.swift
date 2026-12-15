import SwiftUI

/// The hosts whose Markdown images load in transcripts without asking, kept on this device, each
/// with a button to stop trusting it (§10 of the plan).
struct TrustedImageHostsSettings: View {
    @State private var hosts = TrustedImageHosts.hosts

    var body: some View {
        Form {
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
        .frame(minWidth: 480, minHeight: 320)
        .onReceive(NotificationCenter.default.publisher(for: UserDefaults.didChangeNotification)) { _ in
            hosts = TrustedImageHosts.hosts
        }
    }
}
