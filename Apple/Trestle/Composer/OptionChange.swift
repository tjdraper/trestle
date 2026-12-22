import TrestleKit

/// A change to a session's mode or one of its config options that a person chose in the composer.
/// It applies at once when the session is open in its line, and otherwise waits for the first send
/// to open it.
struct OptionChange: Equatable {
    enum Target: Equatable {
        /// ACP's own modes, for a line that offers no config option for them.
        case mode
        case option(configId: String)
    }

    let target: Target
    let value: String
    /// The person confirmed it, since it lowers oversight (spec §5).
    let byPerson: Bool
    /// Taken from the session a new one was opened from, rather than chosen for this one.
    var isInherited = false
}

extension SessionOptions {
    /// The options as they'll be once the changes apply, for the pickers to show.
    func applying(_ changes: [OptionChange]) -> SessionOptions {
        var options = self
        for change in changes {
            switch change.target {
            case .mode:
                options.modes?.currentModeId = change.value
            case .option(let configId):
                guard let index = options.configOptions.firstIndex(where: { $0.id == configId }) else { continue }
                options.configOptions[index].currentValue = change.value
                if options.configOptions[index].category == "mode" { options.modes?.currentModeId = change.value }
            }
        }
        return options
    }

    /// The changes that give a new session this one's model, effort, and mode. The model comes first,
    /// since the efforts there are to choose from depend on it.
    var inheritedChanges: [OptionChange] {
        var changes = ["model", "thought_level", "mode"].compactMap { option($0) }.map {
            OptionChange(target: .option(configId: $0.id), value: $0.currentValue, byPerson: false, isInherited: true)
        }
        if option("mode") == nil, let modes {
            changes.append(OptionChange(target: .mode, value: modes.currentModeId, byPerson: false, isInherited: true))
        }
        return changes
    }

    /// Whether to make a change to a session with these options. A person confirms lowering a
    /// session's oversight for that session alone, so one opened from it starts without that.
    func takes(_ change: OptionChange, oversight: Oversight?) -> Bool {
        guard change.isInherited else { return true }
        return switch change.target {
        case .mode: oversight?.lowersMode(from: modes?.currentModeId, to: change.value) != true
        case .option(let configId):
            oversight?.lowersOption(configId, from: currentValue(of: configId), to: change.value) != true
        }
    }

    func has(_ change: OptionChange) -> Bool {
        switch change.target {
        case .mode: modes?.currentModeId == change.value
        case .option(let configId): currentValue(of: configId) == change.value
        }
    }

    func isModel(_ change: OptionChange) -> Bool {
        guard let model = option("model") else { return false }
        return change.target == .option(configId: model.id)
    }

    mutating func takeModelAndEffort(from other: SessionOptions) {
        let categories = ["model", "thought_level"]
        configOptions.removeAll { categories.contains($0.category ?? "") }
        configOptions += categories.compactMap { other.option($0) }
    }

    private func currentValue(of configId: String) -> String? {
        configOptions.first { $0.id == configId }?.currentValue
    }

    /// Whether the line offers anything for the pickers.
    var isEmpty: Bool { modes == nil && configOptions.isEmpty }
}

extension [OptionChange] {
    /// Holds a change in place of an earlier one of the same option, keeping the model before what
    /// depends on it.
    mutating func hold(_ change: OptionChange) {
        if let index = firstIndex(where: { $0.target == change.target }) {
            self[index] = change
        } else {
            append(change)
        }
    }
}
