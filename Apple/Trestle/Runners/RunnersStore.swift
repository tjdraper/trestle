import CryptoKit
import Foundation
import Observation
import os
import TrestleKit

/// Every runner the app uses, connected at once: the one on this Mac, and each runner this device
/// paired with, whose credentials live in the keychain.
@MainActor
@Observable
final class RunnersStore {
    private(set) var links: [RunnerLink] = []
    private(set) var loadFailure: String?
    /// The runner the settings show next, such as one whose Runner Settings a person chose.
    var settingsRunnerID: String?
    private let keychain = DeviceKeychain()
    #if os(macOS)
    private let computerUse = ComputerUse()
    #endif
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Runners")

    var local: RunnerLink? { links.first(where: \.isLocal) }

    func start() {
        guard links.isEmpty else { return }
        #if os(macOS)
        links.append(RunnerLink(local: ThisDevice.name))
        #endif
        do {
            let credentials = try keychain.all()
            for credential in credentials.sorted(by: { $0.runner.name.localizedStandardCompare($1.runner.name) == .orderedAscending }) {
                links.append(RunnerLink(paired: credential))
            }
        } catch {
            loadFailure = "The runners this device paired with couldn't be read from the keychain."
            Self.logger.error("Reading device credentials failed")
        }
        for link in links { link.start() }
        #if os(macOS)
        computerUse.start { [weak self] isAtComputer in
            for link in self?.links ?? [] { link.setAtComputer(isAtComputer) }
        }
        #endif
    }

    /// The app is back from the background, where its connections may have been closed.
    func cameBack() {
        for link in links { link.checkAfterBackground() }
    }

    /// Pairs with the runner a code names, keeping the new device keys in the Secure Enclave, and
    /// starts following it with the connection pairing signed in.
    func pair(code: PairingCode) async throws -> RunnerLink {
        let keys = try DeviceCredential.makeKeys()
        let (runner, connection) = try await RunnerConnection.pair(
            code: code,
            device: ThisDevice.newDevice,
            key: SecureEnclaveSigner(key: keys.key),
            presenceKey: SecureEnclaveSigner(key: keys.presenceKey),
            hello: ThisDevice.hello
        )
        let credential = DeviceCredential(
            runner: runner, keyData: keys.key.dataRepresentation, presenceKeyData: keys.presenceKey.dataRepresentation
        )
        try keychain.save(credential)
        Self.logger.info("Paired with a runner")

        // Pairing again with a runner, such as after its key changed, replaces it.
        if let old = links.first(where: { $0.id == credential.id.base64EncodedString() || $0.matches(name: runner.name) && !$0.isLocal }) {
            old.stop()
            if case .paired(let oldCredential) = old.kind, oldCredential.id != credential.id { try? keychain.delete(oldCredential) }
            links.removeAll { $0 === old }
        }
        let link = RunnerLink(paired: credential)
        links.append(link)
        #if os(macOS)
        link.setAtComputer(computerUse.isReported)
        #endif
        link.start(adopting: connection)
        return link
    }

    /// Forgets a paired runner, after revoking this device there when it's reachable, so the runner
    /// doesn't keep listing a device that's gone.
    func forget(_ link: RunnerLink) async {
        guard case .paired(let credential) = link.kind else { return }
        if let current = link.devices.first(where: { $0.current == true }) {
            try? await link.revoke(current)
        }
        link.stop()
        try? keychain.delete(credential)
        links.removeAll { $0 === link }
    }
}

extension RunnerLink {
    func matches(name other: String) -> Bool {
        name.caseInsensitiveCompare(other) == .orderedSame
    }
}
