import SwiftUI
import TrestleKit

/// A runner's settings: where it listens, whether other runners may drive it, when it closes idle
/// sessions, and the space attachments take (spec §6 and §11).
struct RunnerSettingsSection: View {
    let link: RunnerLink
    @State private var addresses = ""
    @State private var port = 4485
    @State private var closeAfterMinutes = 10
    @State private var usage: AttachmentUsage?
    @State private var clearBefore = Calendar.current.date(byAdding: .month, value: -1, to: .now) ?? .now
    @State private var isConfirmingAllowRunners = false
    @State private var failure: String?

    var body: some View {
        Section("Network") {
            TextField("Listen addresses", text: $addresses, prompt: Text("None: only this computer"))
                .onSubmit(saveNetwork)
            Text("IP addresses to serve paired devices on, separated by commas, such as this computer's Tailscale address, or all.")
                .font(.callout)
                .foregroundStyle(.secondary)
            TextField("Port", value: $port, format: .number.grouping(.never))
                .onSubmit(saveNetwork)
            HStack {
                Spacer()
                Button("Apply", action: saveNetwork).disabled(!networkChanged)
            }
        }
        Section("Sessions") {
            Toggle("Let other runners drive this runner's sessions", isOn: Binding(
                get: { link.settings?.allowRunners ?? false },
                set: { allow in
                    if allow { isConfirmingAllowRunners = true } else { save { $0.allowRunners = false } }
                }
            ))
            Stepper(value: $closeAfterMinutes, in: 1...1440) {
                LabeledContent("Close idle sessions after", value: "\(closeAfterMinutes) min")
            }
            .onChange(of: closeAfterMinutes) { _, minutes in
                guard minutes * 60 != link.settings?.closeIdleSessionsAfter else { return }
                save { $0.closeIdleSessionsAfter = minutes * 60 }
            }
        }
        Section("Attachments") {
            LabeledContent("Saved files", value: usage.map {
                "\($0.files) using \($0.bytes.formatted(.byteCount(style: .file)))"
            } ?? "…")
            HStack {
                DatePicker("Clear files saved before", selection: $clearBefore, displayedComponents: .date)
                Button("Clear", role: .destructive, action: clear)
            }
        }
        .task(id: link.settings) { load() }
        .confirmationDialog("Let other runners drive \(link.name)?", isPresented: $isConfirmingAllowRunners) {
            Button("Allow") { save { $0.allowRunners = true } }
        } message: {
            Text("""
                A runner you pair this way can start and prompt sessions here for any program running as you on its computer, \
                such as an agent's session there. It can't answer permission requests.
                """)
        }
        if let failure {
            Text(failure).foregroundStyle(.red)
        }
    }

    private var networkChanged: Bool {
        parsedAddresses != link.settings?.listenAddresses || port != link.settings?.listenPort
    }

    private var parsedAddresses: [String] {
        addresses.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
    }

    private func load() {
        guard let settings = link.settings else { return }
        addresses = settings.listenAddresses.joined(separator: ", ")
        port = settings.listenPort
        closeAfterMinutes = max(1, settings.closeIdleSessionsAfter / 60)
        Task { usage = try? await link.connection?.attachmentUsage() }
    }

    private func saveNetwork() {
        save {
            $0.listenAddresses = parsedAddresses
            $0.listenPort = port
        }
    }

    private func save(_ change: (inout RunnerSettings) -> Void) {
        guard var settings = link.settings else { return }
        change(&settings)
        failure = nil
        Task {
            do {
                try await link.update(settings)
            } catch {
                failure = FailureText.describe(error)
                load()
            }
        }
    }

    private func clear() {
        Task {
            do {
                usage = try await link.connection?.clearAttachments(before: clearBefore)
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }
}
