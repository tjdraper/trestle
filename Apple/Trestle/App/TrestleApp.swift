import SwiftUI

@main
struct TrestleApp: App {
    @State private var runners = RunnersStore()

    var body: some Scene {
        WindowGroup {
            RunnersWindow()
                .environment(runners)
                .task { runners.start() }
        }
    }
}
