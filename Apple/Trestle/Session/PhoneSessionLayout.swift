#if os(iOS)
import SwiftUI
import TrestleKit

/// A session on iPhone: the transcript the whole height of the screen, with the bars and the
/// composer floating over its foot, and the transcript's end kept clear of them.
struct PhoneSessionLayout: View {
    let link: RunnerLink
    let follower: SessionFollower
    let bridge: TranscriptBridge
    let width: TranscriptWidth
    @Bindable var prompt: PromptDraft
    @Environment(FileDownloads.self) private var downloads
    @State private var footHeight: CGFloat = 0

    var body: some View {
        ZStack(alignment: .bottom) {
            TranscriptView(bridge: bridge, width: width, bottomInset: footHeight)
            VStack(spacing: 0) {
                FileDownloadsBar(downloads: downloads, sessionId: follower.sessionId, width: width)
                SessionBar(link: link, follower: follower, width: width)
                WorkingLine(state: follower.state, width: width, since: follower.turnStartedAt)
                    // Over the transcript's text, which would show through it.
                    .background(TranscriptBackground.color.opacity(0.92))
                PhoneComposer(link: link, follower: follower, text: $prompt.text, attachments: $prompt.attachments)
            }
            .onGeometryChange(for: CGFloat.self, of: \.size.height) { footHeight = $0 }
        }
    }
}
#endif
