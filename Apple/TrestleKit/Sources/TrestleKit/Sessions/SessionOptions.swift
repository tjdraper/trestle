import Foundation

/// ACP's `SessionModeState`: the modes a line offers a session, and the one it's in.
public struct SessionModes: Codable, Sendable, Equatable {
    public struct Mode: Codable, Sendable, Equatable, Identifiable {
        public let id: String
        public let name: String
        public let description: String?
    }

    public var currentModeId: String
    public let availableModes: [Mode]
}

/// ACP's `SessionConfigOption` of type `select`, such as the Claude adapter's model and effort.
/// Grouped choices come flattened, in order.
public struct ConfigOption: Decodable, Sendable, Equatable, Identifiable {
    public struct Choice: Decodable, Sendable, Equatable, Identifiable {
        public let value: String
        public let name: String
        public let description: String?

        public var id: String { value }
    }

    public let id: String
    public let name: String
    public let description: String?
    /// ACP's category, such as `mode`, `model`, or `thought_level`.
    public let category: String?
    public var currentValue: String
    public let options: [Choice]

    private enum Keys: String, CodingKey { case id, name, description, category, type, currentValue, options }

    private struct Group: Decodable {
        let options: [Choice]
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: Keys.self)
        guard try container.decode(String.self, forKey: .type) == "select" else {
            throw DecodingError.dataCorruptedError(forKey: .type, in: container, debugDescription: "Not a select option")
        }
        id = try container.decode(String.self, forKey: .id)
        name = try container.decode(String.self, forKey: .name)
        description = try container.decodeIfPresent(String.self, forKey: .description)
        category = try container.decodeIfPresent(String.self, forKey: .category)
        currentValue = try container.decode(String.self, forKey: .currentValue)
        if let choices = try? container.decode([Choice].self, forKey: .options) {
            options = choices
        } else {
            options = try container.decode([Group].self, forKey: .options).flatMap(\.options)
        }
    }
}

/// A slash command a session offers, from ACP's `available_commands_update`.
public struct SessionCommand: Codable, Sendable, Equatable, Identifiable {
    public struct Input: Codable, Sendable, Equatable {
        /// What to type after the command, shown before anything is typed.
        public let hint: String?
    }

    public let name: String
    public let description: String
    public let input: Input?

    public var id: String { name }
}

/// How full a session's context window is, from ACP's `usage_update`.
public struct ContextUsage: Decodable, Sendable, Equatable {
    public struct Cost: Decodable, Sendable, Equatable {
        public let amount: Double
        public let currency: String
    }

    public let used: Int
    public let size: Int
    public let cost: Cost?
}

/// A session's modes and config options, from ACP's answer to opening it, which `session/open`
/// passes through as `acp`, and from a line's `offered`.
public struct SessionOptions: Sendable, Equatable {
    public var modes: SessionModes?
    public var configOptions: [ConfigOption]

    public init(modes: SessionModes? = nil, configOptions: [ConfigOption] = []) {
        self.modes = modes
        self.configOptions = configOptions
    }

    /// Reads what it can of ACP's answer, leaving out any option it doesn't understand, such as one
    /// of a type other than `select`.
    public init(acp: JSONValue?) {
        self.init(modes: try? acp?["modes"]?.decode(as: SessionModes.self), configOptions: Self.configOptions(acp?["configOptions"]))
    }

    /// The options of a `config_option_update`, or of ACP's answer, skipping any this client can't show.
    public static func configOptions(_ value: JSONValue?) -> [ConfigOption] {
        guard case .array(let options) = value else { return [] }
        return options.compactMap { try? $0.decode(as: ConfigOption.self) }
    }

    /// The config option in `category`, such as `model` or `thought_level`.
    public func option(_ category: String) -> ConfigOption? {
        configOptions.first { $0.category == category }
    }
}

/// What a line last offered a session, for showing before one is open in it (spec §6).
public struct LineOffers: Codable, Sendable, Equatable {
    /// ACP's answer to the line's last `session/new`, or `session/load` before one.
    public let acp: JSONValue?
    public let commands: [SessionCommand]?

    public var options: SessionOptions { SessionOptions(acp: acp) }
}

/// The manifest's order of a line's modes and of each config option that changes oversight, from
/// most oversight to least (spec §5). The runner refuses a change down this order without a person,
/// so a client asks first.
public struct Oversight: Codable, Sendable, Equatable {
    public let modes: [String]
    public let configOptions: [String: [String]]?

    public init(modes: [String], configOptions: [String: [String]]? = nil) {
        self.modes = modes
        self.configOptions = configOptions
    }

    /// Whether switching the mode from `current` to `next` lowers oversight.
    public func lowersMode(from current: String?, to next: String) -> Bool {
        Self.lowers(modes, from: current, to: next)
    }

    /// Whether setting a config option from `current` to `next` lowers oversight. An option the
    /// manifest doesn't name never does.
    public func lowersOption(_ configId: String, from current: String?, to next: String) -> Bool {
        guard let order = configOptions?[configId] else { return false }
        return Self.lowers(order, from: current, to: next)
    }

    /// The runner's ranking: a value the order doesn't list ranks below them all, and a current value
    /// it doesn't know ranks first, so moving from it needs a person unless to the most oversight.
    private static func lowers(_ order: [String], from current: String?, to next: String) -> Bool {
        let rank = order.firstIndex(of: next) ?? order.count
        let currentRank = current.flatMap { order.firstIndex(of: $0) } ?? 0
        return rank > currentRank
    }
}
