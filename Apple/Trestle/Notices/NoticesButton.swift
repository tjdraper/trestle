import SwiftUI
import TrestleKit

/// The toolbar's notices: a button showing how many there are, opening them in a panel, and doing
/// what each notice's buttons offer.
struct NoticesButton: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(NoticesStore.self) private var store
    @Environment(\.openWindow) private var openWindow
    @Environment(\.openURL) private var openURL
    #if os(macOS)
    @Environment(AppUpdater.self) private var updater
    #endif
    #if os(iOS)
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.horizontalSizeClass) private var sizeClass
    #endif
    @State private var isShown = false
    /// The runner a login started here runs on, shown in a sheet over this window.
    @State private var loginLink: RunnerLink?
    @State private var failure: String?

    var body: some View {
        // Limits pass their reset time without the runner saying so.
        TimelineView(.everyMinute) { context in
            let notices = store.notices(runners: runners, app: app, now: context.date)
            Button {
                isShown.toggle()
            } label: {
                HStack(spacing: 3) {
                    Image(systemName: notices.isEmpty ? "bell" : "bell.badge")
                    if !notices.isEmpty {
                        Text(notices.count, format: .number)
                            .monospacedDigit()
                    }
                }
                // A toolbar sizes a lone button for an icon, which would clip the count.
                .fixedSize()
                .accessibilityLabel(notices.isEmpty ? "Notices" : "\(notices.count) Notices")
            }
            .help(notices.isEmpty ? "Nothing needs attention" : "What needs attention across your runners")
            .popover(isPresented: shown(asSheet: false), arrowEdge: .bottom) {
                NoticesView(notices: notices, failure: failure, perform: perform)
            }
        }
        .task { store.start() }
        #if os(iOS)
        // A plain sheet at a compact width, rather than the popover iOS turns into a sheet that grows
        // out of the button. That one crashes when the button is drawn again as it opens, as a
        // working session's toolbar often is.
        .sheet(isPresented: shown(asSheet: true)) {
            TimelineView(.everyMinute) { context in
                NoticesView(notices: store.notices(runners: runners, app: app, now: context.date), failure: failure, perform: perform)
            }
        }
        #endif
        // On a view of its own, since one view presents only one sheet at a time.
        .background {
            Color.clear.sheet(isPresented: Binding(get: { loginLink?.login != nil }, set: { if !$0 { endLogin() } })) {
                if let loginLink { LineLoginSheet(link: loginLink) }
            }
        }
    }

    private func shown(asSheet: Bool) -> Binding<Bool> {
        #if os(iOS)
        let presentsAsSheet = sizeClass == .compact
        #else
        let presentsAsSheet = false
        #endif
        return Binding(get: { isShown && presentsAsSheet == asSheet }, set: { isShown = $0 })
    }

    private var app: AppNotices {
        #if os(macOS)
        AppNotices(updater: updater, leftBehind: store.leftBehind, registration: store.registration, local: runners.local)
        #else
        AppNotices()
        #endif
    }

    private func perform(_ action: Notice.Action) {
        failure = nil
        switch action {
        case .reconnect(let link): link.reconnect()
        case .recheckLines(let link): Task { await link.recheckLines() }
        case .updateHarness(let link, let line): link.harnessUpdates.update(line, on: link.connection)
        case .logIn(let link, let line): logIn(line, on: link)
        case .dismissPairingFailures(let link, let failures): store.dismissPairingFailures(on: link, through: failures)
        case .answerForms(let link):
            runners.settingsRunnerID = link.id
            perform(.openSettings)
        case .openSettings:
            isShown = false
            #if os(macOS)
            openWindow(id: RunnersWindow.id)
            #else
            tabs.isShowingSettings = true
            #endif
        default:
            performOnThisMac(action)
        }
    }

    private func performOnThisMac(_ action: Notice.Action) {
        #if os(macOS)
        switch action {
        case .installAppUpdate, .checkForAppUpdates:
            isShown = false
            updater.checkForUpdates()
        case .updateRunner:
            if let local = runners.local { store.leftBehind.updateNow(local) }
        case .dismissRunnerFailure: store.leftBehind.dismissFailure()
        case .registerRunner:
            store.registration.register()
            failure = store.registration.failure
            runners.local?.reconnect()
        case .openLoginItems: store.registration.openLoginItems()
        case .openPrivacySettings:
            if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_FilesAndFolders") { openURL(url) }
        default: break
        }
        #endif
    }

    private func logIn(_ line: Line, on link: RunnerLink) {
        isShown = false
        loginLink = link
        Task {
            do {
                try await link.startLogin(line)
            } catch {
                link.endLogin()
                loginLink = nil
                failure = FailureText.describe(error)
            }
        }
    }

    private func endLogin() {
        loginLink?.endLogin()
        loginLink = nil
    }
}
