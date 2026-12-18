import SwiftUI

/// How sessions show on this device: the conversation's default width, its text size, and the
/// hosts and runners whose images load without asking, each with a button to stop trusting it (§10
/// of the plan).
struct SessionSettings: View {
    @State private var hosts = TrustedImageHosts.hosts
    @State private var runners = TrustedImageRunners.runners
    @AppStorage(TranscriptWidth.defaultKey) private var defaultWidth = TranscriptWidth.standard
    @AppStorage(CodeBlockWrapping.key) private var wrapsCode = false

    /// A phone's screen is narrower than any width there is to choose, so its conversation is always
    /// as wide as the screen.
    private var isPhone: Bool {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .phone
        #else
        false
        #endif
    }

    private var footer: String {
        isPhone
            ? "The text size is the same in every session, and changes from a session's title menu too."
            : """
            Each window can choose its own width from its toolbar, and go back to this one with \
            View › Conversation Width. View › Bigger and Smaller change the text size in every window.
            """
    }

    var body: some View {
        Form {
            Section {
                if !isPhone {
                    LabeledContent("Conversation width: \(defaultWidth.title)") {
                        TranscriptWidthPills(width: $defaultWidth).labelsHidden().fixedSize()
                    }
                }
                LabeledContent("Text size") {
                    TranscriptTextSizeControl()
                }
                Toggle("Wrap lines in code blocks", isOn: $wrapsCode)
            } footer: {
                Text(footer).foregroundStyle(.secondary)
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
            Section {
                if runners.isEmpty {
                    Text("None yet. Choose \u{201C}Always load images from\u{201D} on an image a session saved to add its runner.")
                        .foregroundStyle(.secondary)
                }
                ForEach(runners.sorted { $0.value.localizedStandardCompare($1.value) == .orderedAscending }, id: \.key) { id, name in
                    HStack {
                        Text(name)
                        Spacer()
                        Button("Remove", systemImage: "minus.circle") {
                            TrustedImageRunners.remove(id)
                            runners = TrustedImageRunners.runners
                        }
                        .labelStyle(.iconOnly)
                        .buttonStyle(.borderless)
                        .help("Stop loading images from \(name) without asking")
                    }
                }
            } header: {
                Text("Trusted Runners")
            } footer: {
                Text("""
                Image files that sessions on these runners save load without asking. Images on other runners wait \
                until you choose to load them.
                """)
                    .foregroundStyle(.secondary)
            }
        }
        .formStyle(.grouped)
        .onReceive(NotificationCenter.default.publisher(for: UserDefaults.didChangeNotification)) { _ in
            hosts = TrustedImageHosts.hosts
            runners = TrustedImageRunners.runners
        }
    }
}
