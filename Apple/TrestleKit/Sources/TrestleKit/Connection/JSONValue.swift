import Foundation

/// Any JSON, for the parts of a message the client passes along without reading, such as a line's
/// ACP capabilities, and for a message's parameters before they're decoded as their type.
public enum JSONValue: Codable, Sendable, Hashable {
    case null
    case bool(Bool)
    case number(Double)
    case string(String)
    case array([Self])
    case object([String: Self])

    public init(from decoder: any Decoder) throws {
        let container = try decoder.singleValueContainer()
        if container.decodeNil() {
            self = .null
        } else if let value = try? container.decode(Bool.self) {
            self = .bool(value)
        } else if let value = try? container.decode(Double.self) {
            self = .number(value)
        } else if let value = try? container.decode(String.self) {
            self = .string(value)
        } else if let value = try? container.decode([Self].self) {
            self = .array(value)
        } else {
            self = .object(try container.decode([String: Self].self))
        }
    }

    /// Parses JSON with `JSONSerialization`, several times faster than `JSONDecoder`, which tries
    /// each kind of value in turn and throws for every one that doesn't fit. A long session's replay
    /// is thousands of messages, so this decides how quickly it opens (§10 of the plan).
    public init(parsing data: Data) throws {
        self.init(serialized: try JSONSerialization.jsonObject(with: data, options: .fragmentsAllowed))
    }

    private init(serialized value: Any) {
        switch value {
        case let number as NSNumber:
            self = CFGetTypeID(number) == CFBooleanGetTypeID() ? .bool(number.boolValue) : .number(number.doubleValue)
        case let string as String: self = .string(string)
        case let array as [Any]: self = .array(array.map(Self.init(serialized:)))
        case let object as [String: Any]: self = .object(object.mapValues(Self.init(serialized:)))
        default: self = .null
        }
    }

    public func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self {
        case .null: try container.encodeNil()
        case .bool(let value): try container.encode(value)
        case .number(let value): try container.encode(value)
        case .string(let value): try container.encode(value)
        case .array(let value): try container.encode(value)
        case .object(let value): try container.encode(value)
        }
    }

    /// The value under `key` when this is an object.
    public subscript(key: String) -> Self? {
        if case .object(let fields) = self { fields[key] } else { nil }
    }

    /// This value decoded as a message's type.
    public func decode<T: Decodable>(as type: T.Type) throws -> T {
        try ProtocolCoding.decoder.decode(type, from: ProtocolCoding.encoder.encode(self))
    }
}

/// How the protocol encodes dates: RFC 3339, which the Go runner writes with fractional seconds
/// when a time has them.
enum ProtocolCoding {
    static let decoder: JSONDecoder = {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { decoder in
            let text = try decoder.singleValueContainer().decode(String.self)
            for style in [whole, fractional] {
                if let date = try? style.parse(text) { return date }
            }
            throw DecodingError.dataCorrupted(.init(codingPath: decoder.codingPath, debugDescription: "Not an RFC 3339 time"))
        }
        return decoder
    }()

    static let encoder: JSONEncoder = {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return encoder
    }()

    private static let whole = Date.ISO8601FormatStyle()
    private static let fractional = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
}
