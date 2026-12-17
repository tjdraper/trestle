import SwiftUI
import TrestleKit
import UniformTypeIdentifiers

/// Pairs with a runner on another computer, from the code its pairing window shows.
struct AddRunnerSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(RunnersStore.self) private var runners
    let onPaired: (RunnerLink) -> Void
    @State private var text = ""
    @State private var isPairing = false
    @State private var isChoosingImage = false
    @State private var failure: String?

    var body: some View {
        layout.fileImporter(isPresented: $isChoosingImage, allowedContentTypes: [.image]) { result in
            guard case .success(let url) = result else { return }
            Task {
                let scoped = url.startAccessingSecurityScopedResource()
                defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                if let code = await QRCode.read(from: url) {
                    text = code
                    failure = nil
                } else {
                    failure = "That picture has no QR code Trestle can read."
                }
            }
        }
    }

    @ViewBuilder private var layout: some View {
        #if os(macOS)
        VStack(alignment: .leading, spacing: 16) {
            Text("Add a Runner").font(.title2)
            content
            HStack {
                if isPairing { ProgressView().controlSize(.small) }
                Spacer()
                cancelButton
                pairButton
            }
        }
        .padding(24)
        .frame(width: 480)
        #else
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) { content }
                    .padding(24)
            }
            .navigationTitle("Add a Runner")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { cancelButton }
                ToolbarItem(placement: .confirmationAction) {
                    if isPairing { ProgressView() } else { pairButton }
                }
            }
        }
        #endif
    }

    @ViewBuilder private var content: some View {
        Text("""
            On a device already paired with the runner, or at its computer, open a pairing window: \
            Pair a Device in Trestle, or trestle pair in a terminal. Then paste its code here.
            """)
            .fixedSize(horizontal: false, vertical: true)
        TextField("trestle-pair-1.…", text: $text, axis: .vertical)
            .lineLimit(3...5)
            .font(.body.monospaced())
            .textFieldStyle(.roundedBorder)
            #if os(iOS)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            #endif
        Button("Read a QR Code from a Picture…") { isChoosingImage = true }
        if let failure {
            Text(failure).foregroundStyle(.red).fixedSize(horizontal: false, vertical: true)
        }
    }

    private var cancelButton: some View {
        Button("Cancel", role: .cancel) { dismiss() }
    }

    private var pairButton: some View {
        Button("Pair", action: pair)
            .keyboardShortcut(.defaultAction)
            .disabled(text.isEmpty || isPairing)
    }

    private func pair() {
        guard let code = PairingCode(text) else {
            failure = "That isn't a Trestle pairing code."
            return
        }
        guard code.expiresAt > .now else {
            failure = "That code has expired. Open a new pairing window."
            return
        }
        isPairing = true
        failure = nil
        Task {
            defer { isPairing = false }
            do {
                onPaired(try await runners.pair(code: code))
                dismiss()
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }
}
