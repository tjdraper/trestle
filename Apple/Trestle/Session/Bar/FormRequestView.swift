import SwiftUI
import TrestleKit

/// A form in the bar, from ACP's elicitation: its fields drawn natively, or for a URL form the whole
/// URL, opened only when the person chooses to (spec §10).
struct FormRequestView: View {
    @Environment(\.openURL) private var openURL
    let request: FormRequest
    let answer: (_ action: String, _ content: [String: JSONValue]?) -> Void
    @State private var values: [String: JSONValue] = [:]

    private struct Field: Identifiable {
        let id: String
        let title: String
        let type: String
        let choices: [String]
        let required: Bool
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label {
                Text(message).font(.headline)
            } icon: {
                Image(systemName: "questionmark.bubble.fill").foregroundStyle(.orange)
            }
            if isURL, let url {
                Text(url.absoluteString).font(.callout.monospaced()).textSelection(.enabled)
            } else {
                Form {
                    ForEach(fields) { field in
                        control(for: field)
                    }
                }
                .formStyle(.columns)
            }
            HStack {
                Spacer()
                Button("Cancel") { answer("cancel", nil) }
                    .keyboardShortcut(.cancelAction)
                Button("Decline") { answer("decline", nil) }
                if isURL {
                    Button("Open") {
                        if let url { openURL(url) }
                        answer("accept", nil)
                    }
                    .keyboardShortcut(.defaultAction)
                    .disabled(url == nil)
                } else {
                    Button("Submit") { answer("accept", values) }
                        .keyboardShortcut(.defaultAction)
                        .disabled(fields.contains { $0.required && values[$0.id] == nil })
                }
            }
        }
    }

    @ViewBuilder
    private func control(for field: Field) -> some View {
        if !field.choices.isEmpty {
            Picker(field.title, selection: binding(field.id, default: "")) {
                Text("Choose…").tag("")
                ForEach(field.choices, id: \.self) { Text($0).tag($0) }
            }
        } else if field.type == "boolean" {
            Toggle(field.title, isOn: Binding(
                get: { values[field.id] == .bool(true) },
                set: { values[field.id] = .bool($0) }
            ))
        } else if field.type == "number" || field.type == "integer" {
            TextField(field.title, text: Binding(
                get: { if case .number(let number) = values[field.id] { number.formatted() } else { "" } },
                set: { text in
                    let number = Double(text).map { field.type == "integer" ? $0.rounded(.towardZero) : $0 }
                    values[field.id] = number.map(JSONValue.number)
                }
            ))
        } else {
            TextField(field.title, text: binding(field.id, default: ""))
        }
    }

    /// Text and choices, where empty means not answered.
    private func binding(_ id: String, default empty: String) -> Binding<String> {
        Binding(
            get: { if case .string(let text) = values[id] { text } else { empty } },
            set: { values[id] = $0 == empty ? nil : .string($0) }
        )
    }

    private var isURL: Bool { request.request["mode"] == .string("url") }

    private var url: URL? {
        guard case .string(let text) = request.request["url"], let url = URL(string: text), url.scheme == "https" else { return nil }
        return url
    }

    private var message: String {
        if case .string(let message) = request.request["message"] { message } else { "The agent asks for an answer" }
    }

    private var fields: [Field] {
        let schema = request.request["requestedSchema"]
        guard case .object(let properties) = schema?["properties"] else { return [] }
        let required: Set<String> = if case .array(let names) = schema?["required"] {
            Set(names.compactMap { if case .string(let name) = $0 { name } else { nil } })
        } else {
            []
        }
        return properties.keys.sorted().map { id in
            let property = properties[id]
            let title = if case .string(let title) = property?["title"] { title } else { id }
            let type = if case .string(let type) = property?["type"] { type } else { "string" }
            let choices: [String] = if case .array(let values) = property?["enum"] {
                values.compactMap { if case .string(let value) = $0 { value } else { nil } }
            } else {
                []
            }
            return Field(id: id, title: title, type: type, choices: choices, required: required.contains(id))
        }
    }
}
