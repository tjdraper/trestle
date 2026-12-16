import SwiftUI
import TrestleKit

/// A form in the bar, from ACP's elicitation: its questions as cards, or for a URL form the whole
/// URL, opened only when the person chooses to (spec §10).
struct FormRequestView: View {
    @Environment(\.openURL) private var openURL
    let request: FormRequest
    let answer: (_ action: String, _ content: [String: JSONValue]?) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Label {
                VStack(alignment: .leading, spacing: 2) {
                    Text(heading).font(.headline)
                    if let message { Text(message).foregroundStyle(.secondary) }
                }
            } icon: {
                Image(systemName: "questionmark.bubble.fill").foregroundStyle(.orange)
            }
            if isURL {
                urlForm
            } else {
                QuestionCards(
                    questions: questions, answers: FormAnswers.forForm(request.formId),
                    submit: { answer("accept", $0) }, skip: { answer("decline", nil) }
                )
            }
        }
    }

    private var urlForm: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let url {
                Text(url.absoluteString).font(.callout.monospaced()).textSelection(.enabled)
            }
            HStack {
                Spacer()
                Button("Skip") { answer("decline", nil) }
                    .keyboardShortcut(.cancelAction)
                Button("Open") {
                    if let url { openURL(url) }
                    answer("accept", nil)
                }
                .keyboardShortcut(.defaultAction)
                .disabled(url == nil)
            }
        }
    }

    private var questions: [FormQuestion] { FormQuestion.all(in: request.request) }

    private var heading: String {
        if isURL { return "The agent asks you to open a page" }
        return questions.count == 1 ? "The agent has a question" : "The agent has \(questions.count) questions"
    }

    /// The form's own message, unless the questions already say it, as when each carries its own text.
    private var message: String? {
        guard case .string(let message) = request.request["message"], !message.isEmpty else { return nil }
        if isURL { return message }
        let questions = questions
        let saysItAll = questions.contains { $0.text == message }
            || (questions.count > 1 && questions.allSatisfy { $0.text != $0.header && $0.text != $0.id })
        return saysItAll ? nil : message
    }

    private var isURL: Bool { request.request["mode"] == .string("url") }

    private var url: URL? {
        guard case .string(let text) = request.request["url"], let url = URL(string: text), url.scheme == "https" else { return nil }
        return url
    }
}
