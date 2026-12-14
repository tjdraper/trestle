import Foundation

/// The protocol's framing: each message is its length as a 4-byte big-endian number, then that many
/// bytes of JSON (spec §2).
public enum Frame {
    /// The largest message on a local or signed-in connection.
    public static let maxMessageSize = 16 << 20

    public enum Failure: Error, Equatable {
        case empty
        case tooLarge(Int)
    }

    /// A message with its length in front, refusing one the other side would refuse.
    public static func encode(_ body: Data) throws(Failure) -> Data {
        guard !body.isEmpty else { throw .empty }
        guard body.count <= maxMessageSize else { throw .tooLarge(body.count) }
        var framed = Data(capacity: 4 + body.count)
        withUnsafeBytes(of: UInt32(body.count).bigEndian) { framed.append(contentsOf: $0) }
        framed.append(body)
        return framed
    }

    /// Takes bytes as they arrive and hands back each whole message. It checks a message's length
    /// before collecting its body, so one over the limit is refused before it's read.
    public struct Reader {
        private var buffer = Data()

        public init() {}

        public mutating func append(_ bytes: Data) throws(Failure) -> [Data] {
            buffer.append(bytes)
            var messages: [Data] = []
            while buffer.count >= 4 {
                let start = buffer.startIndex
                let size = buffer[start..<start + 4].reduce(0) { $0 << 8 | Int($1) }
                guard size > 0 else { throw .empty }
                guard size <= Frame.maxMessageSize else { throw .tooLarge(size) }
                guard buffer.count >= 4 + size else { break }
                messages.append(Data(buffer[start + 4..<start + 4 + size]))
                buffer.removeSubrange(start..<start + 4 + size)
            }
            return messages
        }
    }
}
