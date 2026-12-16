import Foundation
import Observation
import TrestleKit

/// What a person has answered so far in one form, and which card they're on. It outlives the bar
/// that shows it, so switching tabs or closing the window loses nothing until the form is answered.
@MainActor
@Observable
final class FormAnswers {
    /// The choices picked for each question, one at most for a question that takes one.
    private(set) var picks: [String: [String]] = [:]
    /// Each question's answer of the person's own, kept while it isn't chosen in case it's chosen again.
    private(set) var other: [String: String] = [:]
    private(set) var choosesOther: Set<String> = []
    /// Answers to fields without choices.
    private(set) var values: [String: JSONValue] = [:]
    /// The card showing, where one past the last question is the summary.
    var card = 0

    private static var byForm: [String: FormAnswers] = [:]

    static func forForm(_ formId: String) -> FormAnswers {
        if let answers = byForm[formId] { return answers }
        let answers = FormAnswers()
        byForm[formId] = answers
        return answers
    }

    /// Once the form is answered, here or anywhere.
    static func forget(_ formId: String) {
        byForm[formId] = nil
    }

    func isPicked(_ choice: FormQuestion.Choice, in question: FormQuestion) -> Bool {
        picks[question.id]?.contains(choice.id) == true
    }

    func pick(_ choice: FormQuestion.Choice, in question: FormQuestion) {
        if question.isMultiple {
            var picked = picks[question.id] ?? []
            if let index = picked.firstIndex(of: choice.id) { picked.remove(at: index) } else { picked.append(choice.id) }
            picks[question.id] = picked
        } else {
            picks[question.id] = [choice.id]
            choosesOther.remove(question.id)
        }
    }

    func isChoosingOther(_ question: FormQuestion) -> Bool {
        choosesOther.contains(question.id)
    }

    /// Chooses the answer of the person's own, which takes the place of a single choice and joins
    /// several.
    func chooseOther(_ question: FormQuestion) {
        if question.isMultiple, choosesOther.contains(question.id) {
            choosesOther.remove(question.id)
            return
        }
        choosesOther.insert(question.id)
        if !question.isMultiple { picks[question.id] = nil }
    }

    func otherText(_ question: FormQuestion) -> String {
        other[question.id] ?? ""
    }

    func setOtherText(_ text: String, for question: FormQuestion) {
        other[question.id] = text
    }

    func value(_ question: FormQuestion) -> JSONValue? {
        values[question.id]
    }

    func setValue(_ value: JSONValue?, for question: FormQuestion) {
        values[question.id] = value
    }

    private func ownAnswer(_ question: FormQuestion) -> String? {
        guard choosesOther.contains(question.id) else { return nil }
        let text = (other[question.id] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        return text.isEmpty ? nil : text
    }

    func isAnswered(_ question: FormQuestion) -> Bool {
        summary(of: question) != nil
    }

    /// The answer in words, for the summary card, or nil before there is one.
    func summary(of question: FormQuestion) -> String? {
        if !question.choices.isEmpty {
            let titles = (picks[question.id] ?? []).compactMap { id in question.choices.first { $0.id == id }?.title }
            let all = titles + [ownAnswer(question)].compactMap(\.self)
            return all.isEmpty ? nil : all.formatted(.list(type: .and))
        }
        return switch values[question.id] {
        case .string(let text) where !text.isEmpty: text
        case .number(let number): number.formatted()
        case .bool(let isOn): isOn ? "Yes" : "No"
        default: nil
        }
    }

    /// The form's content for ACP's `accept`, by field key.
    func content(for questions: [FormQuestion]) -> [String: JSONValue] {
        var content: [String: JSONValue] = [:]
        for question in questions {
            if question.choices.isEmpty {
                content[question.id] = values[question.id]
                continue
            }
            let picked = picks[question.id] ?? []
            if question.isMultiple {
                if !picked.isEmpty { content[question.id] = .array(picked.map(JSONValue.string)) }
            } else if let first = picked.first {
                content[question.id] = .string(first)
            }
            if let otherID = question.otherID, let own = ownAnswer(question) { content[otherID] = .string(own) }
        }
        return content
    }
}
