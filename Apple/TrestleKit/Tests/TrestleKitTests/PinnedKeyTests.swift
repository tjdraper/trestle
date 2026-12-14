import CryptoKit
import Foundation
import Network
import Security
import Testing
@testable import TrestleKit

/// A TLS server on a loopback port the system chooses, with a key made for the test, so no key is
/// kept in the repository.
private final class LoopbackTLSServer {
    let listener: NWListener
    /// SHA-256 of the server's public key in X9.63 form, as openssl computes it.
    let keyHash: Data
    var address: String { "127.0.0.1:\(listener.port?.rawValue ?? 0)" }

    init() async throws {
        let folder = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: folder) }
        let key = folder.appending(path: "key.pem").path(percentEncoded: false)
        let cert = folder.appending(path: "cert.pem").path(percentEncoded: false)
        let p12 = folder.appending(path: "id.p12").path(percentEncoded: false)
        let publicKey = folder.appending(path: "public.der").path(percentEncoded: false)
        try Self.openssl(["ecparam", "-name", "prime256v1", "-genkey", "-noout", "-out", key])
        try Self.openssl(["req", "-new", "-x509", "-key", key, "-subj", "/CN=Trestle runner", "-days", "1", "-out", cert])
        try Self.openssl(["pkcs12", "-export", "-inkey", key, "-in", cert, "-passout", "pass:test", "-out", p12])
        try Self.openssl(["ec", "-in", key, "-pubout", "-outform", "DER", "-out", publicKey])
        // A P-256 public key's DER ends with its 65-byte X9.63 form.
        keyHash = Data(SHA256.hash(data: try Data(contentsOf: URL(filePath: publicKey)).suffix(65)))

        var items: CFArray?
        let status = SecPKCS12Import(try Data(contentsOf: URL(filePath: p12)) as CFData, [
            kSecImportExportPassphrase: "test", kSecImportToMemoryOnly: true,
        ] as CFDictionary, &items)
        guard status == errSecSuccess,
              let identity = (items as? [[String: Any]])?.first?[kSecImportItemIdentity as String],
              let secIdentity = sec_identity_create(identity as! SecIdentity) // swiftlint:disable:this force_cast
        else { throw CocoaError(.fileReadCorruptFile) }

        let tls = NWProtocolTLS.Options()
        sec_protocol_options_set_local_identity(tls.securityProtocolOptions, secIdentity)
        sec_protocol_options_set_min_tls_protocol_version(tls.securityProtocolOptions, .TLSv13)
        let parameters = NWParameters(tls: tls)
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        listener = try NWListener(using: parameters)
        listener.newConnectionHandler = { $0.start(queue: .global()) }
        await withCheckedContinuation { ready in
            listener.stateUpdateHandler = { if case .ready = $0 { ready.resume() } }
            listener.start(queue: .global())
        }
    }

    deinit { listener.cancel() }

    private static func openssl(_ arguments: [String]) throws {
        let process = Process()
        process.executableURL = URL(filePath: "/usr/bin/openssl")
        process.arguments = arguments
        // With anything missing from its arguments, openssl asks on its standard input.
        process.standardInput = FileHandle.nullDevice
        process.standardError = FileHandle.nullDevice
        try process.run()
        process.waitUntilExit()
        guard process.terminationStatus == 0 else { throw CocoaError(.executableLoad) }
    }
}

struct PinnedKeyTests {
    @Test func aRunnerWithThePairedKeyConnects() async throws {
        // Arrange
        let server = try await LoopbackTLSServer()

        // Act
        let transport = try await NetworkTransport.network(addresses: [server.address], pin: server.keyHash)

        // Assert
        transport.close()
    }

    @Test func aRunnerWithAnotherKeyIsRefusedBeforeAnythingIsSent() async throws {
        // Arrange
        let server = try await LoopbackTLSServer()
        var otherPin = server.keyHash
        otherPin[0] ^= 1

        // Act, Assert
        await #expect(throws: ConnectionError.wrongKey) {
            _ = try await NetworkTransport.network(addresses: [server.address], pin: otherPin)
        }
    }

    @Test func noAnsweringAddressIsUnreachable() async throws {
        // Arrange: a port nothing listens on, since the server that had it has stopped.
        let address = try await LoopbackTLSServer().address

        // Act, Assert
        await #expect(throws: ConnectionError.unreachable) {
            _ = try await NetworkTransport.network(addresses: [address], pin: Data(repeating: 0, count: 32))
        }
    }
}
