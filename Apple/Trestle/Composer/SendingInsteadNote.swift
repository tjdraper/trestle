import SwiftUI
import TrestleKit

/// Under the box while the session waits on a permission request or a form: sending a prompt turns
/// them down, so the prompt takes their place.
struct SendingInsteadNote: View {
    static let symbol = "arrow.uturn.forward.circle.fill"
    let text: String

    var body: some View {
        Label {
            Text(text)
        } icon: {
            Image(systemName: Self.symbol).foregroundStyle(.red)
        }
        .font(.callout)
        .padding(.horizontal, 4)
    }

    /// What sending does to what's waiting, or nil when nothing is.
    static func text(for waiting: [SessionFollower.Waiting], canSteer: Bool) -> String? {
        guard !waiting.isEmpty else { return nil }
        let forms = waiting.compactMap { if case .form(let form) = $0 { form } else { nil } }
        let questions = forms.reduce(0) { $0 + FormQuestion.all(in: $1.request).count }
        let turnedDown = switch (forms.count, waiting.count - forms.count) {
        case (_, 0): questions == 1 ? "skips the question" : "skips the questions"
        case (0, 1): "denies this request"
        case (0, _): "denies these requests"
        default: "skips the questions, denies the requests,"
        }
        let goes = canSteer ? "sends your message instead" : "sends your message once the turn ends"
        return "Sending \(turnedDown) and \(goes)."
    }
}
