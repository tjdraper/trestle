#if os(macOS)
import SwiftUI

struct UpdateMenu: Commands {
    let updater: AppUpdater

    var body: some Commands {
        CommandGroup(after: .appInfo) {
            if updater.updatesItself {
                Button("Check for Updates…", action: updater.checkForUpdates)
                    .disabled(!updater.canCheckForUpdates)
            }
        }
    }
}
#endif
