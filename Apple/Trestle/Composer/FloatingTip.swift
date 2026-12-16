#if os(macOS)
import AppKit
import SwiftUI

/// Shows a tip centered above the view it backs, in a borderless child window. The composer's
/// editor is an AppKit view, which draws over any SwiftUI overlay reaching into it, so the tip
/// needs a window of its own to sit on top.
struct FloatingTip: NSViewRepresentable {
    let text: String?

    func makeNSView(context _: Context) -> TipAnchor { TipAnchor() }

    func updateNSView(_ anchor: TipAnchor, context _: Context) {
        anchor.show(text)
    }

    static func dismantleNSView(_ anchor: TipAnchor, coordinator _: ()) {
        anchor.show(nil)
    }

    final class TipAnchor: NSView {
        private var panel: NSPanel?
        private var shown: String?
        /// Room around the tip for its shadow, which the window would otherwise clip.
        private let margin: CGFloat = 8

        func show(_ text: String?) {
            guard text != shown || (text != nil && panel == nil) else { return }
            if let panel {
                panel.parent?.removeChildWindow(panel)
                panel.orderOut(nil)
            }
            panel = nil
            shown = text
            guard let text, let window else { return }

            let host = NSHostingView(rootView: ContextTip(text: text).fixedSize().padding(margin))
            let size = host.fittingSize
            let anchor = window.convertToScreen(convert(bounds, to: nil))
            let frame = NSRect(
                x: anchor.midX - size.width / 2, y: anchor.maxY + 4 - margin, width: size.width, height: size.height
            )
            let tip = NSPanel(contentRect: frame, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)
            tip.isOpaque = false
            tip.backgroundColor = .clear
            tip.hasShadow = false
            tip.ignoresMouseEvents = true
            tip.contentView = host
            window.addChildWindow(tip, ordered: .above)
            panel = tip
        }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            if window == nil { show(nil) }
        }
    }
}
#endif
