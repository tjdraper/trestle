import SwiftUI
import TrestleKit

/// Opens a pairing window on a runner and shows its code, as a QR code and as text to copy, until
/// a device pairs or the window expires (spec §12).
struct PairDeviceSheet: View {
    @Environment(\.dismiss) private var dismiss
    let link: RunnerLink
    @State private var forRunner = false
    @State private var window: PairingWindow?
    @State private var isOpening = false
    @State private var failure: String?

    var body: some View {
        #if os(macOS)
        VStack(alignment: .leading, spacing: 16) {
            Text("Pair a Device with \(link.name)").font(.title2)
            content
            HStack {
                Spacer()
                closeButton
                if window == nil { openButton }
            }
        }
        .padding(24)
        .frame(width: 460)
        .onDisappear(perform: close)
        #else
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) { content }
                    .padding(24)
            }
            .navigationTitle("Pair a Device with \(link.name)")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { closeButton }
                if window == nil {
                    ToolbarItem(placement: .confirmationAction) { openButton }
                }
            }
        }
        .onDisappear(perform: close)
        #endif
    }

    @ViewBuilder private var content: some View {
        if let paired = pairedDevice {
            Label("\(paired.name) paired with \(link.name).", systemImage: "checkmark.circle")
                .foregroundStyle(.green)
        } else if let window {
            openWindow(window)
        } else {
            Text("""
                A paired device can run commands on \(link.name) through its sessions, as SSH can. \
                Opening a pairing window asks you to confirm you're here.
                """)
                .fixedSize(horizontal: false, vertical: true)
            if link.settings?.allowRunners == true {
                Toggle("Pair another runner, so programs on it can drive this one's sessions", isOn: $forRunner)
            }
        }
        if let failure {
            Text(failure).foregroundStyle(.red).fixedSize(horizontal: false, vertical: true)
        }
    }

    private var closeButton: some View {
        Button(window == nil || pairedDevice != nil ? "Close" : "Cancel", role: .cancel) { dismiss() }
    }

    private var openButton: some View {
        Button("Open Pairing Window", action: open)
            .keyboardShortcut(.defaultAction)
            .disabled(isOpening)
    }

    private var pairedDevice: Device? {
        guard let window, let paired = link.pairedDevice, paired.pairingId == window.pairingId else { return nil }
        return paired.device
    }

    @ViewBuilder
    private func openWindow(_ window: PairingWindow) -> some View {
        Text("On the other device, scan this code or paste the text below.")
        QRCodeView(text: window.code)
            .frame(maxWidth: 260)
            .frame(maxWidth: .infinity)
        HStack {
            Text(window.code)
                .font(.caption.monospaced())
                .lineLimit(2)
                .truncationMode(.middle)
                .textSelection(.enabled)
            Button("Copy", systemImage: "doc.on.doc") { Clipboard.copy(window.code) }
                .labelStyle(.iconOnly)
        }
        TimelineView(.periodic(from: .now, by: 1)) { context in
            let left = window.expiresAt.timeIntervalSince(context.date)
            Text(left > 0 ? "Expires in \(Duration.seconds(left.rounded()).formatted(.time(pattern: .minuteSecond)))" : "Expired")
                .foregroundStyle(.secondary)
        }
    }

    private func open() {
        guard let connection = link.connection else { return }
        isOpening = true
        failure = nil
        Task {
            defer { isOpening = false }
            do {
                window = try await connection.openPairingWindow(presence: try await presence(on: connection), forRunner: forRunner)
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }

    /// On this Mac's runner, the runner asks for Touch ID or the password itself. Elsewhere, this
    /// device's presence key asks before it signs.
    private func presence(on connection: RunnerConnection) async throws -> Presence {
        switch link.kind {
        case .local: .runner
        case .paired(let credential): try await connection.presenceProof(credential.runner, presenceKey: try credential.presenceKey)
        }
    }

    private func close() {
        guard let window, pairedDevice == nil, window.expiresAt > .now, let connection = link.connection else { return }
        Task { try? await connection.closePairingWindow(window.pairingId) }
    }
}

enum Clipboard {
    static func copy(_ text: String) {
        #if os(macOS)
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        #else
        UIPasteboard.general.string = text
        #endif
    }
}
