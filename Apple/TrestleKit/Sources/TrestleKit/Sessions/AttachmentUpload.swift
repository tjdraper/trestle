import CryptoKit
import Foundation

/// A file uploaded to a session, from `attachment/finish` (spec §11).
public struct UploadedAttachment: Decodable, Sendable, Equatable {
    public let attachmentId: String
    public let name: String
    public let mimeType: String
    public let size: Int64

    /// How a prompt names it. The runner replaces it with what the line gets.
    public var promptBlock: PromptBlock {
        .resourceLink(uri: "trestle-attachment:\(attachmentId)", name: name)
    }
}

extension RunnerConnection {
    /// Uploads a file to a session in the chunks the runner asks for, calling `progress` with the
    /// bytes sent after each. A file the runner refuses, such as one too large, throws its
    /// `attachmentRejected` before any of it is sent.
    public func uploadAttachment(
        sessionId: String, name: String, mimeType: String, data: Data,
        progress: (@Sendable (Int) -> Void)? = nil
    ) async throws -> UploadedAttachment {
        struct Start: Encodable {
            let sessionId, name, mimeType: String
            let size: Int
            let sha256: String
        }
        struct Started: Decodable {
            let attachmentId: String
            let chunkSize: Int
        }
        struct Finished: Decodable { let attachment: UploadedAttachment }

        let started = try await call("attachment/start", Start(
            sessionId: sessionId, name: name, mimeType: mimeType, size: data.count,
            sha256: Data(SHA256.hash(data: data)).base64EncodedString()
        ), as: Started.self)
        guard started.chunkSize > 0 else { throw ConnectionError.malformed }
        var sent = 0
        while sent < data.count {
            try Task.checkCancellation()
            let start = data.startIndex + sent
            let chunk = data[start..<min(start + started.chunkSize, data.endIndex)]
            try await call("attachment/append", [
                "attachmentId": .string(started.attachmentId),
                "offset": .number(Double(sent)),
                "data": .string(chunk.base64EncodedString()),
            ] as [String: JSONValue])
            sent += chunk.count
            progress?(sent)
        }
        return try await call("attachment/finish", ["attachmentId": started.attachmentId], as: Finished.self).attachment
    }
}
