import SwiftUI

@main
struct TrestleApp: App {
    @State private var runners = RunnersStore()

    var body: some Scene {
        #if os(macOS)
        Window("Trestle", id: "dashboard") { dashboard }
            .commands { DashboardMenus() }
        #else
        WindowGroup { dashboard }
        #endif

        WindowGroup("Session", for: SessionReference.self) { reference in
            if let reference = reference.wrappedValue {
                SessionWindow(reference: reference)
                    .environment(runners)
                    .task { runners.start() }
            }
        }

        #if os(macOS)
        // The runners, their pairing, and their settings, as E1 built them.
        Settings {
            RunnersWindow()
                .environment(runners)
                .task { runners.start() }
        }
        #endif
    }

    private var dashboard: some View {
        DashboardView()
            .environment(runners)
            .task { runners.start() }
    }
}
