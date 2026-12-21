import SwiftUI
import TrestleKit

/// The forms the runner's agents ask outside any session, such as an MCP server's login, answered
/// here since no session shows them.
struct LineFormsSection: View {
    let link: RunnerLink

    var body: some View {
        ForEach(link.lineForms.forms, id: \.formId) { request in
            Section("\(lineName(request)) Needs You") {
                FormRequestView(request: request) { action, content in
                    Task { await link.lineForms.answer(request.formId, action: action, content: content, on: link.connection) }
                }
                if let failure = link.lineForms.failures[request.formId] {
                    Text(failure).foregroundStyle(.red)
                }
            }
        }
    }

    private func lineName(_ request: FormRequest) -> String {
        link.lines.first { $0.lineId == request.lineId }?.name ?? request.lineId ?? "An Agent"
    }
}
