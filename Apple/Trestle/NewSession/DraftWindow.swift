import SwiftUI
import TrestleKit

/// A new session in a tab of its own: the runner, the agent, and the folder in the middle of the
/// empty transcript, and the composer below them. The first send starts the session, and the tab
/// turns into the session's tab in place, keeping its window and position.
struct DraftWindow: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Binding var reference: SessionReference?
    @State private var draft: SessionDraft?
    /// The prompt an iPhone or iPad window keeps for this new session, so it outlasts the screen.
    var keptPrompt: PromptDraft?
    @State private var ownPrompt = PromptDraft()
    @State private var openedFromApp = false
    /// The key a session's window keeps its width under, so the width chosen here stays as the tab
    /// becomes the session's.
    @SceneStorage("transcriptWidth") private var widthChoice = ""
    @AppStorage(TranscriptWidth.defaultKey) private var defaultWidth = TranscriptWidth.standard

    private var width: TranscriptWidth { TranscriptWidth(rawValue: widthChoice) ?? defaultWidth }

    private var prompt: PromptDraft { keptPrompt ?? ownPrompt }

    var body: some View {
        Group {
            if let draft {
                #if os(iOS)
                if UIDevice.current.userInterfaceIdiom == .phone {
                    phoneLayout(draft)
                } else {
                    stack(draft)
                }
                #else
                stack(draft)
                #endif
            } else {
                Color.clear
            }
        }
        .background(TranscriptBackground.color)
        .takesDroppedFiles(attachingTo: Bindable(prompt).attachments, editor: prompt.editor)
        .navigationTitle("New Session")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackgroundVisibility(.visible, for: .navigationBar)
        // Inside the keyboard avoidance, which finds the room above the keyboard the limit comes from.
        .limitsComposerHeight()
        .avoidsOnlyDockedKeyboard()
        .quickSwitcher()
        #endif
        .newSessionsStart(like: draft.map { NewSessionSource(tab: .draft($0), runners: runners) }, in: tabs)
        #if os(macOS)
        .frame(minWidth: 520, minHeight: 400)
        .background(DraftTabWindow(tabs: tabs, joinsFront: openedFromApp))
        #endif
        .sessionToolbar(widthChoice: $widthChoice)
        .onAppear {
            guard draft == nil else { return }
            let place = tabs.takeDraftPlace()
            openedFromApp = place != nil
            #if os(macOS)
            let draft = SessionDraft(place ?? tabs.tabBarSource()?.place)
            #else
            let draft = SessionDraft(place)
            #endif
            draft.pickDefaults(in: draftRunners)
            self.draft = draft
        }
        .onChange(of: draftRunners) { _, runners in
            draft?.pickDefaults(in: runners)
        }
        .onChange(of: draft?.reference) { _, started in
            if let started { reference = started }
        }
    }

    private func stack(_ draft: SessionDraft) -> some View {
        VStack(spacing: 0) {
            PlaceChooser(draft: draft, width: width)
            if let link = connectedLink(draft) {
                Composer(link: link, target: .draft(draft), width: width, prompt: prompt)
            }
        }
    }

    #if os(iOS)
    /// Taller than the composer is as a pill, and shorter than it is open.
    private static let composerPillLimit: CGFloat = 110

    /// The composer a session on iPhone has, as a pill until it's tapped.
    private func phoneLayout(_ draft: SessionDraft) -> some View {
        PhoneFloatingFoot { covered in
            PhonePlaceChooser(draft: draft, isComposing: covered > Self.composerPillLimit)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .padding(.bottom, covered)
        } foot: {
            if let link = connectedLink(draft) {
                PhoneComposer(
                    link: link, target: .draft(draft), prompt: prompt
                )
            }
        }
    }
    #endif

    private var draftRunners: [DraftRunner] { runners.links.map(DraftRunner.init) }

    private func connectedLink(_ draft: SessionDraft) -> RunnerLink? {
        runners.links.first { $0.id == draft.runnerID && $0.status == .connected }
    }
}

#if os(macOS)
/// Makes a draft's window one of the session tabs, and puts one opened from the app beside the
/// tabs in front. One opened from the tab bar's + is among them already.
private struct DraftTabWindow: NSViewRepresentable {
    let tabs: SessionTabs
    let joinsFront: Bool

    func makeNSView(context _: Context) -> DraftTabWindowView { DraftTabWindowView(tabs: tabs) }

    func updateNSView(_ view: DraftTabWindowView, context _: Context) {
        view.joinsFront = joinsFront
    }

    final class DraftTabWindowView: NSView {
        private let tabs: SessionTabs
        var joinsFront = false

        init(tabs: SessionTabs) {
            self.tabs = tabs
            super.init(frame: .zero)
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) { fatalError("not used") }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard let window else { return }
            window.tabbingIdentifier = SessionTabs.tabbingIdentifier
            // Once SwiftUI has put the window on screen, since a tab joins a window that's showing.
            DispatchQueue.main.async { [weak self, weak window] in
                guard let self, let window, joinsFront else { return }
                tabs.addDraftToTabs(window)
            }
        }
    }
}
#endif
