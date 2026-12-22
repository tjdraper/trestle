#if os(iOS)
import SwiftUI
import UIKit

extension View {
    /// Gives the window the dark mode iOS gives one that isn't full screen, whose backgrounds are
    /// dark gray. Full screen they're pure black, too harsh behind white text. Light mode has no
    /// such difference.
    func graysDarkWindow() -> some View {
        background(WindowElevation())
    }
}

private struct WindowElevation: UIViewRepresentable {
    func makeUIView(context _: Context) -> WindowElevationView { WindowElevationView() }

    func updateUIView(_: WindowElevationView, context _: Context) {
        // The window is all there is to set, once the view is in it.
    }
}

private final class WindowElevationView: UIView {
    override func didMoveToWindow() {
        super.didMoveToWindow()
        window?.traitOverrides.userInterfaceLevel = .elevated
    }
}
#endif
