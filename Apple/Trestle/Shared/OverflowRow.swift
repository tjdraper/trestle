import SwiftUI

/// A row that scrolls sideways when its content runs past its edges. The side with more fades and
/// has a button to scroll it, for a person whose scroll bars show only while scrolling. The view
/// with the `current` ID is scrolled into view whenever it changes.
struct OverflowRow<Content: View>: View {
    var current: AnyHashable?
    @ViewBuilder let content: Content
    @State private var position = ScrollPosition()
    @State private var geometry = OverflowGeometry()

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView(.horizontal) { content }
                .scrollPosition($position)
                .onScrollGeometryChange(for: OverflowGeometry.self) { scroll in
                    OverflowGeometry(
                        offset: scroll.contentOffset.x, visible: scroll.containerSize.width, content: scroll.contentSize.width,
                        height: scroll.contentSize.height
                    )
                } action: { _, new in geometry = new }
                .mask { fade }
                // Centered on the content, since a scroll bar that always shows adds to the row's height.
                .overlay(alignment: .topLeading) {
                    if geometry.hasMoreBefore {
                        scrollButton("chevron.left", label: "Scroll Back", by: -1).frame(height: geometry.height)
                    }
                }
                .overlay(alignment: .topTrailing) {
                    if geometry.hasMoreAfter {
                        scrollButton("chevron.right", label: "Scroll Forward", by: 1).frame(height: geometry.height)
                    }
                }
                .onChange(of: current) { _, current in
                    guard let current else { return }
                    withAnimation { proxy.scrollTo(current, anchor: .center) }
                }
        }
    }

    // The mask's colors only set its opacity.
    private var fade: some View {
        HStack(spacing: 0) {
            LinearGradient(colors: [.clear, .black], startPoint: .leading, endPoint: .trailing)
                .frame(width: geometry.hasMoreBefore ? OverflowGeometry.fadeWidth : 0)
            Rectangle()
            LinearGradient(colors: [.black, .clear], startPoint: .leading, endPoint: .trailing)
                .frame(width: geometry.hasMoreAfter ? OverflowGeometry.fadeWidth : 0)
        }
    }

    private func scrollButton(_ symbol: String, label: String, by pages: CGFloat) -> some View {
        Button(label, systemImage: symbol) {
            withAnimation { position.scrollTo(x: geometry.offset(turning: pages)) }
        }
        .labelStyle(.iconOnly)
        .buttonStyle(.borderless)
        .font(.callout.weight(.semibold))
        .foregroundStyle(.secondary)
        .frame(width: 24, height: 24)
        .background(.regularMaterial, in: .circle)
        .overlay(Circle().strokeBorder(.separator))
        .help(label)
    }
}

/// Where a row is scrolled to, and how far its content runs past its edges.
private struct OverflowGeometry: Equatable {
    static let fadeWidth: CGFloat = 36
    var offset: CGFloat = 0
    var visible: CGFloat = 0
    var content: CGFloat = 0
    var height: CGFloat = 0

    var hasMoreBefore: Bool { offset > 1 }
    var hasMoreAfter: Bool { offset + visible < content - 1 }

    /// A page is most of the visible width, so what was at the edge stays in view.
    func offset(turning pages: CGFloat) -> CGFloat {
        min(max(offset + pages * visible * 0.8, 0), max(content - visible, 0))
    }
}
