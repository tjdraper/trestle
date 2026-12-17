import SwiftUI
import TrestleKit
import UniformTypeIdentifiers

/// The runner's key for Apple's push service, which it needs to notify iPhones and iPads. The app
/// hands the key over and keeps none of it (§15 of the plan).
struct PushKeySection: View {
    let link: RunnerLink
    @State private var isChoosing = false
    @State private var isRemoving = false
    /// A key whose file name doesn't say its ID, until a person types it.
    @State private var unnamedKey: String?
    @State private var keyID = ""
    @State private var failure: String?

    var body: some View {
        Section {
            LabeledContent {
                if unnamedKey == nil {
                    HStack(spacing: buttonSpacing) {
                        if hasKey { Button("Remove…", role: .destructive) { isRemoving = true } }
                        Button(hasKey ? "Replace…" : "Choose…") { isChoosing = true }
                    }
                }
            } label: {
                Text("Apple push key")
                Text(link.notifications.current?.push.keyId ?? "None").foregroundStyle(.secondary)
            }
            if let unnamedKey {
                TextField("Key ID", text: $keyID, prompt: Text("10 letters and digits"))
                    .onSubmit { give(unnamedKey, keyID: keyID) }
                HStack {
                    Button("Cancel", role: .cancel) { self.unnamedKey = nil }
                    Spacer()
                    Button("Use Key") { give(unnamedKey, keyID: keyID) }.disabled(keyID.isEmpty)
                }
            }
            if let settings = link.settings, let warns = settings.buildExpiryWarnings {
                Toggle(isOn: Binding(get: { warns }, set: { warn in
                    var changed = settings
                    changed.buildExpiryWarnings = warn
                    attempt { try await link.update(changed) }
                })) {
                    Text("Warn before TestFlight builds expire")
                    Text("With several runners, one sending these is enough.").foregroundStyle(.secondary)
                }
            }
            if let failure {
                Text(failure).foregroundStyle(.red)
            }
        } header: {
            Text("iPhone and iPad Notifications")
        } footer: {
            Text("""
            \(link.name) notifies iPhones and iPads with a key from your Apple Developer account, a .p8 file made under \
            Certificates, Identifiers & Profiles › Keys. \(link.name) keeps its own copy and never sends it back.
            """)
            .foregroundStyle(.secondary)
        }
        .fileImporter(isPresented: $isChoosing, allowedContentTypes: [UTType(filenameExtension: "p8") ?? .data]) { chosen in
            read(chosen)
        }
        .confirmationDialog("Remove \(link.name)’s push key?", isPresented: $isRemoving) {
            Button("Remove", role: .destructive) {
                attempt { try await link.notifications.removeKey(on: link.connection) }
            }
        } message: {
            Text("\(link.name) stops notifying iPhones and iPads until it has a key again.")
        }
        #if os(iOS)
        // A row with several buttons of the default style runs them all wherever it's tapped.
        .buttonStyle(.borderless)
        #endif
    }

    private var buttonSpacing: CGFloat {
        #if os(iOS)
        20
        #else
        8
        #endif
    }

    private var hasKey: Bool { link.notifications.current?.push.keyId != nil }

    private func read(_ chosen: Result<URL, any Error>) {
        failure = nil
        do {
            let url = try chosen.get()
            let isScoped = url.startAccessingSecurityScopedResource()
            defer { if isScoped { url.stopAccessingSecurityScopedResource() } }
            let key = try String(contentsOf: url, encoding: .utf8)
            // Apple names the file AuthKey_<key ID>.p8. Swift's \b sees no word end before ".p8".
            if let match = url.lastPathComponent.firstMatch(of: /^AuthKey_([A-Z0-9]{10})(?![A-Za-z0-9])/) {
                give(key, keyID: String(match.output.1))
            } else {
                keyID = ""
                unnamedKey = key
            }
        } catch {
            failure = FailureText.describe(error)
        }
    }

    private func give(_ key: String, keyID: String) {
        attempt {
            let id = keyID.trimmingCharacters(in: .whitespaces).uppercased()
            try await link.notifications.setKey(key, keyId: id, on: link.connection)
            unnamedKey = nil
        }
    }

    private func attempt(_ action: @escaping () async throws -> Void) {
        failure = nil
        Task {
            do {
                try await action()
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }
}
