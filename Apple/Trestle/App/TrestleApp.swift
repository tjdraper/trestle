import SwiftUI

/// Starts Trestle, or, when the unit tests host themselves in the app, an app with no windows, so a
/// test run neither opens the person's windows nor connects to their runners.
@main
enum TrestleMain {
    static func main() {
        if ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil {
            TestHostApp.main()
        } else {
            TrestleApp.main()
        }
    }
}

private struct TestHostApp: App {
    var body: some Scene {
        #if os(macOS)
        Settings { EmptyView() }
        #else
        WindowGroup { Color.clear }
        #endif
    }
}

struct TrestleApp: App {
    @Environment(\.scenePhase) private var scenePhase
    @State private var runners = RunnersStore()
    @State private var downloads = FileDownloads()
    @State private var notices = NoticesStore()
    #if os(macOS)
    @State private var tabs = SessionTabs()
    @State private var palette = CommandPalettePresenter()
    @State private var updater = AppUpdater()
    @State private var alerts = SessionAlerts()
    @NSApplicationDelegateAdaptor private var delegate: AppDelegate
    #else
    @UIApplicationDelegateAdaptor private var push: PushNotifications
    #endif

    var body: some Scene {
        #if os(macOS)
        Window("Trestle", id: SessionTabs.dashboard) { dashboard }
            .commands {
                DashboardMenus(tabs: tabs)
                TabMenus(tabs: tabs)
                CommandPaletteMenu(palette: palette, runners: runners, tabs: tabs)
                AboutMenu()
                SettingsMenu()
                UpdateMenu(updater: updater)
                TranscriptWidthMenu()
                TranscriptTextSizeMenu()
            }
        #else
        WindowGroup(for: WindowTabs.self) { $tabs in
            TabbedWindow(value: $tabs)
                .environment(runners)
                .environment(downloads)
                .environment(notices)
                .environment(push)
                .task {
                    runners.start()
                    push.start(runners: runners)
                    PreloadedTranscriptPage.preload()
                }
        }
        .commands {
            DashboardMenus(tabs: nil)
            TabMenus()
            TranscriptTextSizeMenu()
        }
        .onChange(of: scenePhase) { old, new in
            if old == .background, new != .background { runners.cameBack() }
        }
        #endif

        #if os(macOS)
        // A window without a session is a draft, which becomes the session's window once its first
        // prompt starts it.
        WindowGroup("Session", id: SessionTabs.session, for: SessionReference.self) { reference in
            Group {
                if let value = reference.wrappedValue {
                    SessionWindow(reference: value)
                } else {
                    DraftWindow(reference: reference)
                }
            }
            .modifier(StartsSessionAlerts(alerts: alerts))
            .modifier(StartsSessionLinks(links: delegate.links))
            .environment(runners)
            .environment(tabs)
            .environment(downloads)
            .environment(notices)
            .environment(updater)
            .task { runners.start() }
        }

        // The runners, their pairing, and their settings, as E1 built them, and how sessions show
        // on this device. A window rather than a Settings scene, whose preference toolbar pushes the split
        // view's buttons below a centered title, whatever toolbar style it's given.
        Window("Settings", id: RunnersWindow.id) {
            RunnersWindow()
                .environment(runners)
                .task { runners.start() }
        }

        // A window of its own, over the dashboard, so the dashboard stays usable behind it.
        Window("Welcome to Trestle", id: FirstRunGate.windowID) {
            FirstRunView()
                .environment(runners)
                .environment(tabs)
                .task { runners.start() }
        }
        .restorationBehavior(.disabled)
        .windowResizability(.contentMinSize)
        #endif
    }

    #if os(macOS)
    private var dashboard: some View {
        DashboardView()
            .onAppear(perform: MoveToApplications.offerIfNeeded)
            .modifier(OpensFirstRunAtLaunch())
            .modifier(AsksAboutRunnerLeftBehind())
            .modifier(StartsSessionAlerts(alerts: alerts))
            .modifier(StartsSessionLinks(links: delegate.links))
            .environment(runners)
            .environment(tabs)
            .environment(notices)
            .environment(updater)
            .task {
                runners.start()
                PreloadedTranscriptPage.preload()
            }
    }
    #endif
}
