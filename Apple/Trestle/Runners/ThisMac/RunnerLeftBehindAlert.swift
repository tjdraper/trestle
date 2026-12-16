#if os(macOS)
import SwiftUI

/// Asks to bring this Mac's runner up to this copy of Trestle, each time the app connects to it.
/// Later leaves it among the notices.
struct AsksAboutRunnerLeftBehind: ViewModifier {
    @Environment(RunnersStore.self) private var runners
    @Environment(NoticesStore.self) private var notices

    func body(content: Content) -> some View {
        let leftBehind = notices.leftBehind
        content
            .task(id: runners.local?.status == .connected) {
                if let local = runners.local, local.status == .connected { await leftBehind.check(local) }
            }
            .alert(
                "Update This Mac’s Runner?",
                isPresented: Binding(get: { leftBehind.asking != nil }, set: { if !$0 { leftBehind.later() } }),
                presenting: leftBehind.asking
            ) { _ in
                Button("Update Now") {
                    if let local = runners.local { leftBehind.updateNow(local) }
                }
                Button("Later", role: .cancel, action: leftBehind.later)
            } message: { versions in
                Text(RunnerLeftBehind.message(for: versions))
            }
    }
}

extension RunnerLeftBehind {
    static func message(for versions: Versions) -> String {
        let finish = "A turn under way finishes first."
        if let otherCopy = versions.otherCopy {
            return "The runner is version \(versions.runnerVersion), from the copy of Trestle at \(otherCopy). "
                + "Updating runs version \(versions.appVersion) from this copy instead. \(finish)"
        }
        return "The runner is version \(versions.runnerVersion), and this copy of Trestle carries version \(versions.appVersion). \(finish)"
    }
}
#endif
