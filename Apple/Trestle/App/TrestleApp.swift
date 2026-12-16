import SwiftUI

@main
struct TrestleApp: App {
    @State private var runners = RunnersStore()
    @State private var tabs = SessionTabs()
    @State private var downloads = FileDownloads()
    @State private var notices = NoticesStore()
    #if os(macOS)
    @State private var palette = CommandPalettePresenter()
    @State private var updater = AppUpdater()
    @State private var alerts = SessionAlerts()
    #endif

    var body: some Scene {
        #if os(macOS)
        Window("Trestle", id: SessionTabs.dashboard) { dashboard }
            .commands {
                DashboardMenus(tabs: tabs)
                TabMenus(tabs: tabs)
                CommandPaletteMenu(palette: palette, runners: runners, tabs: tabs)
                SettingsMenu()
                UpdateMenu(updater: updater)
                TranscriptWidthMenu()
                TranscriptTextSizeMenu()
            }
        #else
        WindowGroup { dashboard }
        #endif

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
            #if os(macOS)
            .modifier(StartsSessionAlerts(alerts: alerts))
            #endif
            .environment(runners)
            .environment(tabs)
            .environment(downloads)
            .environment(notices)
            #if os(macOS)
            .environment(updater)
            #endif
            .task { runners.start() }
        }

        #if os(macOS)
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

    private var dashboard: some View {
        DashboardView()
            #if os(macOS)
            .onAppear(perform: MoveToApplications.offerIfNeeded)
            .modifier(OpensFirstRunAtLaunch())
            .modifier(AsksAboutRunnerLeftBehind())
            .modifier(StartsSessionAlerts(alerts: alerts))
            #endif
            .environment(runners)
            .environment(tabs)
            .environment(notices)
            #if os(macOS)
            .environment(updater)
            #endif
            .task {
                runners.start()
                PreloadedTranscriptPage.preload()
            }
    }
}
