import Foundation

/// What a device keeps to sign in to a runner it paired with.
public struct PairedRunner: Codable, Sendable, Equatable {
    public var name: String
    public var addresses: [String]
    /// SHA-256 of the runner's public key, which every connection is pinned to.
    public let pin: Data
    public let deviceId: String

    public init(name: String, addresses: [String], pin: Data, deviceId: String) {
        self.name = name
        self.addresses = addresses
        self.pin = pin
        self.deviceId = deviceId
    }
}

/// The device a pairing makes, as the runner records it.
public struct NewDevice: Sendable {
    public var name: String
    /// `app` for the apps.
    public var kind: String
    public var platform: String

    public init(name: String, kind: String = "app", platform: String) {
        self.name = name
        self.kind = kind
        self.platform = platform
    }
}

extension RunnerConnection {
    /// How long before a token expires the connection signs in again, and how often it pings, since
    /// the runner closes a TLS connection it hasn't heard from in 90 seconds (spec §4 and §13).
    static let renewBefore: Duration = .seconds(5 * 60)
    static let pingEvery: Duration = .seconds(30)

    /// Pairs as a new device with the runner a pairing code names, then signs in. The connection is
    /// pinned to the code's key before anything is sent.
    public static func pair(
        code: PairingCode,
        device: NewDevice,
        key: any DeviceSigner,
        presenceKey: (any DeviceSigner)?,
        hello: ClientHello
    ) async throws -> (PairedRunner, RunnerConnection) {
        guard let pin = code.pin else { throw ConnectionError.malformed }
        let connection = try await open(try await NetworkTransport.network(addresses: code.addresses, pin: pin), hello: hello)
        do {
            struct Params: Encodable {
                let token: String
                let device: [String: String]
                let publicKey: String
                let presenceKey: String?
            }
            struct Answer: Decodable { let deviceId: String; let runner: RunnerIdentity }
            let answer = try await connection.call("pairing/pair", Params(
                token: code.token,
                device: ["name": device.name, "kind": device.kind, "platform": device.platform],
                publicKey: key.publicKey.base64EncodedString(),
                presenceKey: presenceKey?.publicKey.base64EncodedString()
            ), as: Answer.self)
            let paired = PairedRunner(name: answer.runner.name, addresses: code.addresses, pin: pin, deviceId: answer.deviceId)
            try await connection.signIn(paired, key: key, app: hello.app)
            return (paired, connection)
        } catch {
            await connection.close()
            throw error
        }
    }

    /// Connects to a runner this device paired with and signs in.
    public static func connect(to runner: PairedRunner, key: any DeviceSigner, hello: ClientHello) async throws -> RunnerConnection {
        let connection = try await open(try await NetworkTransport.network(addresses: runner.addresses, pin: runner.pin), hello: hello)
        do {
            try await connection.signIn(runner, key: key, app: hello.app)
            return connection
        } catch {
            await connection.close()
            throw error
        }
    }

    /// Signs in with a challenge, reporting `app` as the build this device runs, then keeps the
    /// connection alive and signed in for as long as it's open.
    func signIn(_ runner: PairedRunner, key: any DeviceSigner, app: AppBuild? = nil) async throws {
        let expires = try await signInOnce(runner, key: key, app: app)
        let keepAlive = Task { [weak self] in
            var renewAt = ContinuousClock.now + .seconds(expires.timeIntervalSinceNow) - Self.renewBefore
            while !Task.isCancelled {
                try? await Task.sleep(for: Self.pingEvery)
                guard let self, await !self.isClosed else { return }
                if ContinuousClock.now >= renewAt {
                    // When this fails, the runner closes the connection once the token expires, with
                    // connection/closing saying so.
                    if let next = try? await self.signInOnce(runner, key: key, app: app) {
                        renewAt = ContinuousClock.now + .seconds(next.timeIntervalSinceNow) - Self.renewBefore
                    }
                } else {
                    _ = try? await self.call("ping")
                }
            }
        }
        signedIn(keepAlive: keepAlive)
    }

    private func signInOnce(_ runner: PairedRunner, key: any DeviceSigner, app: AppBuild?) async throws -> Date {
        let challenge = try await challenge(deviceId: runner.deviceId, purpose: "signIn")
        let signature = try await key.sign(SignedStatement.signIn(keyHash: runner.pin, deviceId: runner.deviceId, nonce: challenge.nonce))
        struct Params: Encodable {
            let deviceId: String
            let challengeId: String
            let signature: String
            let app: AppBuild?
        }
        struct Answer: Decodable { let expiresAt: Date; let runner: RunnerIdentity }
        let answer = try await call("auth/signIn", Params(
            deviceId: runner.deviceId, challengeId: challenge.challengeId, signature: signature.base64EncodedString(), app: app
        ), as: Answer.self)
        signedIn(as: answer.runner)
        return answer.expiresAt
    }

    /// Proof that a person is at this device, for opening a pairing window on a runner reached over
    /// TLS (spec §5). `presenceKey` asks for Face ID, Touch ID, or the password before it signs.
    public func presenceProof(_ runner: PairedRunner, presenceKey: any DeviceSigner) async throws -> Presence {
        let challenge = try await challenge(deviceId: runner.deviceId, purpose: "presence")
        let statement = SignedStatement.presence(
            keyHash: runner.pin, deviceId: runner.deviceId, nonce: challenge.nonce, method: "pairing/open"
        )
        let signature = try await presenceKey.sign(statement)
        return .deviceKey(challengeId: challenge.challengeId, signature: signature.base64EncodedString())
    }

    private func challenge(deviceId: String, purpose: String) async throws -> (challengeId: String, nonce: String) {
        struct Answer: Decodable { let challengeId: String; let nonce: String }
        let answer = try await call("auth/challenge", ["deviceId": deviceId, "purpose": purpose], as: Answer.self)
        return (answer.challengeId, answer.nonce)
    }
}
