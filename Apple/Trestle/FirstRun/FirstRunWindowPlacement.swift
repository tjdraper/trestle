#if os(macOS)
import AppKit
import SwiftUI

/// Places the first run's window: as tall as its content, so every step shows without scrolling,
/// up to the height of the screen, and in the middle of the active display each time it opens.
/// SwiftUI sizes a window to its content only as it opens, and places it where it last was.
struct FirstRunWindowPlacement: NSViewRepresentable {
    let contentHeight: CGFloat

    final class Coordinator {
        var hasCentered = false
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context _: Context) -> NSView { NSView() }

    func updateNSView(_ view: NSView, context: Context) {
        let height = contentHeight
        let coordinator = context.coordinator
        // The window is attached only after the view first updates.
        DispatchQueue.main.async { [weak view] in
            guard let window = view?.window, height > 0 else { return }
            window.tabbingMode = .disallowed
            if coordinator.hasCentered {
                Self.fit(window, toContentHeight: height)
            } else {
                coordinator.hasCentered = true
                Self.center(window, contentHeight: height)
            }
        }
    }

    /// The display with the window the person was using, or else the one under the pointer.
    private static func activeScreen(besides window: NSWindow) -> NSScreen? {
        if let key = NSApp.orderedWindows.first(where: { $0 !== window && $0.isVisible && $0.screen != nil }) {
            return key.screen
        }
        let pointer = NSEvent.mouseLocation
        return NSScreen.screens.first { $0.frame.contains(pointer) } ?? NSScreen.main
    }

    private static func center(_ window: NSWindow, contentHeight: CGFloat) {
        guard let visible = activeScreen(besides: window)?.visibleFrame else { return }
        let height = frameHeight(of: window, forContentHeight: contentHeight, within: visible)
        let width = min(window.frame.width, visible.width)
        let frame = NSRect(x: visible.midX - width / 2, y: visible.midY - height / 2, width: width, height: height)
        window.setFrame(frame, display: true, animate: false)
    }

    private static func fit(_ window: NSWindow, toContentHeight height: CGFloat) {
        guard let visible = (window.screen ?? NSScreen.main)?.visibleFrame else { return }
        let old = window.frame
        let wanted = frameHeight(of: window, forContentHeight: height, within: visible)
        guard abs(wanted - old.height) > 1 else { return }
        // Grows downward from where the title bar is, moving up only as far as the screen needs.
        var frame = NSRect(x: old.minX, y: old.maxY - wanted, width: old.width, height: wanted)
        if frame.minY < visible.minY { frame.origin.y = visible.minY }
        window.setFrame(frame, display: true, animate: false)
    }

    /// The content runs under the title bar, so the bar's height comes on top of the content's.
    private static func frameHeight(of window: NSWindow, forContentHeight height: CGFloat, within visible: NSRect) -> CGFloat {
        let titleBar = window.frame.height - window.contentLayoutRect.height
        return min(height + titleBar, visible.height)
    }
}
#endif
