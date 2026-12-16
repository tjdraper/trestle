import Foundation

/// One field of a form, as a question on a card of its own: its text, and its choices or the kind
/// of answer it takes.
public struct FormQuestion: Identifiable, Equatable, Sendable {
    public struct Choice: Identifiable, Equatable, Sendable {
        /// The value the form answers with.
        public let id: String
        public let title: String
        public let detail: String?
    }

    public enum Kind: Equatable, Sendable {
        case choice(options: [Choice], multiple: Bool)
        case text
        case number(integer: Bool)
        case toggle
    }

    /// The field's key in the form.
    public let id: String
    /// A word or two naming it, for the steps above the cards.
    public let header: String?
    public let text: String
    public let kind: Kind
    /// The free-text field that goes with a question's choices, for an answer of the person's own.
    public let otherID: String?
    public let isRequired: Bool

    public var choices: [Choice] {
        if case .choice(let options, _) = kind { options } else { [] }
    }

    public var isMultiple: Bool {
        if case .choice(_, true) = kind { true } else { false }
    }

    /// Choices always need an answer, since skipping every question is what Skip is for.
    public var needsAnswer: Bool {
        isRequired || !choices.isEmpty
    }
}

extension FormQuestion {
    /// The questions in a form's `requestedSchema`, in the order of their keys. A field named for a
    /// choice field with `_custom` after it is that question's answer of the person's own, as the
    /// Claude adapter sends each AskUserQuestion question's "Other" box.
    public static func all(in request: JSONValue) -> [Self] {
        let schema = request["requestedSchema"]
        guard case .object(let properties) = schema?["properties"] else { return [] }
        let required: Set<String> = if case .array(let names) = schema?["required"] {
            Set(names.compactMap(\.text))
        } else {
            []
        }
        // Keys like `question_10` sort after `question_9`, since JSON objects keep no order.
        let keys = properties.keys.sorted { $0.localizedStandardCompare($1) == .orderedAscending }
        let others = Set(keys.filter { key in
            guard key.hasSuffix(otherSuffix), let base = properties[String(key.dropLast(otherSuffix.count))] else { return false }
            if case .choice = kind(of: base) { return true }
            return false
        })
        let fields = keys.filter { !others.contains($0) }
        let message = request["message"]?.text
        return fields.map { key in
            let property = properties[key]
            let header = property?["title"]?.text
            let other = key + otherSuffix
            return Self(
                id: key,
                header: header,
                text: property?["description"]?.text ?? (fields.count == 1 ? message : nil) ?? header ?? key,
                kind: kind(of: property),
                otherID: others.contains(other) ? other : nil,
                isRequired: required.contains(key)
            )
        }
    }

    private static let otherSuffix = "_custom"

    private static func kind(of property: JSONValue?) -> Kind {
        if let options = choices(in: property), !options.isEmpty {
            return .choice(options: options, multiple: false)
        }
        if property?["type"]?.text == "array", let options = choices(in: property?["items"]), !options.isEmpty {
            return .choice(options: options, multiple: true)
        }
        return switch property?["type"]?.text {
        case "boolean": .toggle
        case "number": .number(integer: false)
        case "integer": .number(integer: true)
        default: .text
        }
    }

    /// Titled choices from `oneOf` or `anyOf`, or plain ones from `enum`, with the older
    /// `enumNames` titling them when it's there.
    private static func choices(in schema: JSONValue?) -> [Choice]? {
        for key in ["oneOf", "anyOf"] {
            if case .array(let options) = schema?[key] {
                return options.compactMap { option in
                    guard let value = option["const"]?.text else { return nil }
                    return Choice(id: value, title: option["title"]?.text ?? value, detail: option["description"]?.text)
                }
            }
        }
        guard case .array(let values) = schema?["enum"] else { return nil }
        let names: [JSONValue] = if case .array(let names) = schema?["enumNames"] { names } else { [] }
        return values.enumerated().compactMap { index, value in
            guard let value = value.text else { return nil }
            return Choice(id: value, title: index < names.count ? names[index].text ?? value : value, detail: nil)
        }
    }
}

private extension JSONValue {
    var text: String? {
        if case .string(let text) = self { text } else { nil }
    }
}
