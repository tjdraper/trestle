import SwiftUI

@main
struct TrestleApp: App {
    @State private var runners = RunnersStore()
    @State private var tabs = SessionTabs()
    #if os(macOS)
    @State private var palette = CommandPalettePresenter()
    #endif

    var body: some Scene {
        #if os(macOS)
        Window("Trestle", id: SessionTabs.dashboard) { dashboard }
            .commands {
                DashboardMenus(tabs: tabs)
                TabMenus(tabs: tabs)
                CommandPaletteMenu(palette: palette, runners: runners, tabs: tabs)
            }
        #else
        WindowGroup { dashboard }
        #endif

        WindowGroup("Session", for: SessionReference.self) { reference in
            if let reference = reference.wrappedValue {
                SessionWindow(reference: reference)
                    .environment(runners)
                    .environment(tabs)
                    .task { runners.start() }
            } else {
                NewSessionTab(tabs: tabs)
                    .environment(runners)
                    .task { runners.start() }
            }
        }

        #if os(macOS)
        // The runners, their pairing, and their settings, as E1 built them, and the hosts images load from.
        Settings {
            TabView {
                Tab("Runners", systemImage: "server.rack") {
                    RunnersWindow()
                        .environment(runners)
                        .task { runners.start() }
                }
                Tab("Images", systemImage: "photo") {
                    TrustedImageHostsSettings()
                }
            }
        }
        #endif
    }

    private var dashboard: some View {
        DashboardView()
            .environment(runners)
            .environment(tabs)
            .task { runners.start() }
    }
}
