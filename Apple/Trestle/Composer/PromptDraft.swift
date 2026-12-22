import Observation

/// What a person has typed and attached in a composer and not sent yet. Held by its tab, and on
/// iPhone and iPad by the window, so it outlasts the composer's screen.
@MainActor
@Observable
final class PromptDraft {
    /// Set on every keystroke without comparing it to what it replaces, as `@Observable` would,
    /// since comparing a long prompt character by character made typing in it crawl.
    var text: String {
        get {
            access(keyPath: \.text)
            return storedText
        }
        set {
            withMutation(keyPath: \.text) { storedText = newValue }
        }
    }

    @ObservationIgnored private var storedText = ""
    var attachments: [PromptAttachment] = []
    /// The mode, model, and effort chosen for a session that isn't open in its line, which the next
    /// send applies.
    var held: [OptionChange] = []
    /// The composer's editor, so a path dropped anywhere on the tab goes in where the person is typing.
    let editor = EditorProxy()
}
