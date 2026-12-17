import SwiftUI
import TrestleKit

/// A permission request in the bar: the tool call in full, and a button per option. The title and
/// the options' names are the agent's words (spec §10), so the command and paths show beside them.
struct PermissionRequestView: View {
    let request: PermissionRequest
    let answer: (String) -> Void

    private struct Option: Identifiable {
        let id: String
        let name: String
        let kind: String
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label {
                VStack(alignment: .leading, spacing: 2) {
                    Text("The agent asks permission").font(.headline)
                    Text(title).foregroundStyle(.secondary)
                }
            } icon: {
                Image(systemName: "hand.raised.fill").foregroundStyle(.orange)
            }
            if let input {
                ScrollView {
                    Text(input)
                        .font(.callout.monospaced())
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .frame(maxHeight: 120)
                .fixedSize(horizontal: false, vertical: true)
            }
            ForEach(paths, id: \.self) { path in
                Text(path).font(.callout.monospaced()).textSelection(.enabled)
            }
            // Stacked when they don't fit beside each other, as on a phone, whose options can be
            // long, such as one that allows a command from now on.
            ViewThatFits(in: .horizontal) {
                HStack {
                    Spacer()
                    buttons
                }
                VStack(alignment: .trailing) {
                    buttons
                }
                .frame(maxWidth: .infinity, alignment: .trailing)
            }
        }
    }

    private var buttons: some View {
        ForEach(options) { option in
            button(for: option)
        }
    }

    @ViewBuilder
    private func button(for option: Option) -> some View {
        let button = Button(option.name) { answer(option.id) }
        if option.id == options.first(where: { $0.kind.hasPrefix("allow") })?.id {
            button.defaultAction()
        } else if option.id == options.first(where: { $0.kind.hasPrefix("reject") })?.id {
            button.keyboardShortcut(.cancelAction)
        } else {
            button
        }
    }

    private var toolCall: JSONValue? { request.request["toolCall"] }

    private var title: String {
        var parts: [String] = []
        if case .string(let title) = toolCall?["title"] { parts.append(title) }
        if case .string(let kind) = toolCall?["kind"] { parts.append("(\(kind))") }
        return parts.joined(separator: " ")
    }

    /// The tool's input as the agent sent it, such as the command to run.
    private var input: String? {
        guard let raw = toolCall?["rawInput"], raw != .null else { return nil }
        if case .string(let command) = raw["command"] { return command }
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
        return (try? encoder.encode(raw)).flatMap { String(data: $0, encoding: .utf8) }
    }

    private var paths: [String] {
        guard case .array(let locations) = toolCall?["locations"] else { return [] }
        return locations.compactMap { if case .string(let path) = $0["path"] { path } else { nil } }
    }

    private var options: [Option] {
        guard case .array(let options) = request.request["options"] else { return [] }
        return options.compactMap { option in
            guard case .string(let id) = option["optionId"], case .string(let name) = option["name"] else { return nil }
            let kind = if case .string(let kind) = option["kind"] { kind } else { "" }
            return Option(id: id, name: name, kind: kind)
        }
    }
}
