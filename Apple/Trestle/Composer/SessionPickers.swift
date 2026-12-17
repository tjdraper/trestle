import SwiftUI
import TrestleKit

/// The session's mode, model, and effort as compact menus showing their current values. Choosing
/// a mode or value with less oversight, by the manifest's order, asks first (spec §5).
struct SessionPickers: View {
    enum Part {
        case mode, modelAndEffort
    }

    let part: Part
    let options: SessionOptions
    let oversight: Oversight?
    let choose: (OptionChange) -> Void
    @State private var confirming: Confirmation?

    var body: some View {
        Group {
            switch part {
            case .mode:
                if let mode = Self.mode(in: options) {
                    OptionMenu(title: "Mode", choices: mode.choices, current: mode.current) { pick($0, in: mode) }
                }
            case .modelAndEffort:
                ForEach(["model", "thought_level"], id: \.self) { category in
                    if let option = options.option(category) {
                        let menu = MenuOption(option)
                        OptionMenu(title: option.name, choices: menu.choices, current: menu.current) { pick($0, in: menu) }
                    }
                }
            }
        }
        .alert(confirming?.title ?? "", isPresented: Binding(get: { confirming != nil }, set: { if !$0 { confirming = nil } }),
               presenting: confirming) { confirmation in
            Button(confirmation.action) { choose(confirmation.change) }
            Button("Cancel", role: .cancel) { confirming = nil }
        } message: { confirmation in
            Text(confirmation.message)
        }
    }

    private func pick(_ value: String, in menu: MenuOption) {
        guard value != menu.current else { return }
        let lowers = switch menu.target {
        case .mode: oversight?.lowersMode(from: menu.current, to: value) ?? false
        case .option(let configId): oversight?.lowersOption(configId, from: menu.current, to: value) ?? false
        }
        let change = OptionChange(target: menu.target, value: value, byPerson: lowers)
        guard lowers, let choice = menu.choices.first(where: { $0.value == value }) else {
            choose(change)
            return
        }
        confirming = Confirmation(change: change, choice: choice, optionName: menu.name)
    }

    /// The mode comes from the config option in the `mode` category when the line offers one, which
    /// the Claude adapter does, and otherwise from ACP's modes.
    private static func mode(in options: SessionOptions) -> MenuOption? {
        if let option = options.option("mode") { return MenuOption(option) }
        guard let modes = options.modes else { return nil }
        return MenuOption(
            target: .mode, name: "Mode", current: modes.currentModeId,
            choices: modes.availableModes.map { MenuChoice(value: $0.id, name: $0.name, description: $0.description) }
        )
    }

    private struct Confirmation {
        let change: OptionChange
        let choice: MenuChoice
        let optionName: String

        var title: String { "Switch to \(choice.name)?" }
        var action: String { "Switch to \(choice.name)" }

        var message: String {
            let what = choice.description.map { "\($0). " } ?? ""
            return "\(what)This \(optionName.lowercased()) lets the agent do more without asking you first."
        }
    }
}

struct MenuChoice: Identifiable, Equatable {
    let value: String
    let name: String
    let description: String?

    var id: String { value }
}

private struct MenuOption {
    let target: OptionChange.Target
    let name: String
    let current: String
    let choices: [MenuChoice]

    init(target: OptionChange.Target, name: String, current: String, choices: [MenuChoice]) {
        self.target = target
        self.name = name
        self.current = current
        self.choices = choices
    }

    init(_ option: ConfigOption) {
        self.init(
            target: .option(configId: option.id), name: option.name, current: option.currentValue,
            choices: option.options.map { MenuChoice(value: $0.value, name: $0.name, description: $0.description) }
        )
    }
}

/// A menu button showing the current choice, with the choices and a checkmark on the current one.
private struct OptionMenu: View {
    let title: String
    let choices: [MenuChoice]
    let current: String
    let choose: @MainActor (String) -> Void

    private var currentName: String { choices.first { $0.value == current }?.name ?? current }

    var body: some View {
        Menu {
            Picker(title, selection: Binding(get: { current }, set: choose)) {
                ForEach(choices) { choice in
                    VStack {
                        Text(choice.name)
                        if let description = choice.description { Text(description) }
                    }
                    .tag(choice.value)
                }
            }
            .pickerStyle(.inline)
            .labelsHidden()
        } label: {
            #if os(macOS)
            Text(currentName)
            #else
            // A touch screen gives no hover to say it's a menu, so it says so itself.
            HStack(spacing: 4) {
                Text(currentName)
                Image(systemName: "chevron.up.chevron.down").font(.caption2.weight(.semibold))
            }
            #endif
        }
        .menuStyle(.button)
        #if os(macOS)
        .buttonStyle(.borderless)
        .foregroundStyle(.secondary)
        #else
        .buttonStyle(.bordered)
        .buttonBorderShape(.capsule)
        .tint(.secondary)
        #endif
        .fixedSize()
        .help(title)
    }
}
