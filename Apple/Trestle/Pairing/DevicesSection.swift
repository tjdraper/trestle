import SwiftUI
import TrestleKit

/// The devices paired with a runner, each of which can be revoked at once, and pairing another.
struct DevicesSection: View {
    let link: RunnerLink
    @State private var revoking: Device?
    @State private var isPairing = false
    @State private var failure: String?

    var body: some View {
        Section {
            if link.devices.isEmpty {
                Text("No devices have paired with this runner.").foregroundStyle(.secondary)
            }
            ForEach(link.devices) { device in
                LabeledContent {
                    if device.current != true {
                        Button("Revoke…", role: .destructive) { revoking = device }
                    }
                } label: {
                    Text(device.current == true ? "\(device.name) (this device)" : device.name)
                    if let expiry = device.expiry {
                        Text("\(device.summary)\n\(Text(expiry.text).foregroundStyle(expiry.style))").foregroundStyle(.secondary)
                    } else {
                        Text(device.summary).foregroundStyle(.secondary)
                    }
                }
            }
            if let failure {
                Text(failure).foregroundStyle(.red)
            }
        } header: {
            HStack {
                Text("Paired Devices")
                Spacer()
                Button("Pair a Device…") { isPairing = true }
            }
        }
        .sheet(isPresented: $isPairing) {
            PairDeviceSheet(link: link)
        }
        .confirmationDialog(
            "Revoke \(revoking?.name ?? "")?",
            isPresented: Binding(get: { revoking != nil }, set: { if !$0 { revoking = nil } })
        ) {
            Button("Revoke", role: .destructive) {
                guard let device = revoking else { return }
                Task {
                    do {
                        try await link.revoke(device)
                    } catch {
                        failure = FailureText.describe(error)
                    }
                }
            }
        } message: {
            Text("It's disconnected at once, and can't use \(link.name) again until it pairs again.")
        }
    }
}

extension Device {
    var summary: String {
        let kind = switch kind {
        case "app": "App"
        case "cli": "Command line"
        case "runner": "Runner"
        default: kind
        }
        let seen = lastSeenAt.map { "last seen \($0.formatted(.relative(presentation: .named)))" }
        return [platform.map { "\(kind) on \($0)" } ?? kind, seen].compactMap(\.self).joined(separator: ", ")
    }

    /// The build it last signed in with and when that stops opening, for one that does: in orange
    /// within the two weeks warnings are sent in, and in red once it has.
    var expiry: (text: String, style: AnyShapeStyle)? {
        guard let app, let expiresAt = app.expiresAt else { return nil }
        let build = "Trestle \(app.version) (\(app.build))"
        if expiresAt <= .now { return ("\(build) has expired", AnyShapeStyle(.red)) }
        let isSoon = expiresAt.timeIntervalSinceNow <= 14 * 24 * 60 * 60
        let text = "\(build) expires \(expiresAt.formatted(date: .abbreviated, time: .omitted))"
        return (text, isSoon ? AnyShapeStyle(.orange) : AnyShapeStyle(.secondary))
    }
}
