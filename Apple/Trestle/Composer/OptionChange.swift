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

    /// Whether the line offers anything for the pickers.
    var isEmpty: Bool { modes == nil && configOptions.isEmpty }
}
