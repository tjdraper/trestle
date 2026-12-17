import Observation

/// What a person has typed and attached in a composer and not sent yet. Held by its tab, and on
/// iPhone and iPad by the window, so it outlasts the composer's screen.
@MainActor
@Observable
final class PromptDraft {
    var text = ""
    var attachments: [PromptAttachment] = []
}
