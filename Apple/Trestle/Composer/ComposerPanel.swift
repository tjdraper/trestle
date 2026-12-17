import SwiftUI

/// The iPhone's panel, to the composer in it.
struct ComposerPanel {
    /// Whether the panel fills the screen, so the text takes what everything else in it leaves.
    let isExpanded: Bool
    /// Puts the composer back to a pill, as sending and putting the keyboard away do.
    let close: () -> Void
    /// A swipe down the panel, which follows the finger, and where it ended and was heading.
    let swiped: (CGFloat) -> Void
    let swipeEnded: (_ distance: CGFloat, _ predicted: CGFloat) -> Void
}

extension View {
    /// Puts the panel away with a swipe down this part of it. The text has none, since a swipe there
    /// scrolls it.
    @ViewBuilder
    func swipesDown(_ panel: ComposerPanel?) -> some View {
        if let panel {
            contentShape(.rect)
                .simultaneousGesture(
                    // On the screen rather than in the panel, which moves with the finger.
                    DragGesture(minimumDistance: 12, coordinateSpace: .global)
                        .onChanged { panel.swiped($0.translation.height) }
                        .onEnded { panel.swipeEnded($0.translation.height, $0.predictedEndTranslation.height) }
                )
        } else {
            self
        }
    }
}

extension View {
    /// Takes the height everything beside it leaves, which is laid out first, so nothing it's given
    /// can push the panel past its room.
    func fillsComposer(_ fills: Bool, atLeast least: CGFloat? = nil) -> some View {
        frame(minHeight: fills ? least : nil, maxHeight: fills ? .infinity : nil, alignment: .top)
            .layoutPriority(fills ? -1 : 0)
    }

    /// The prompt's own rounded box, which the iPhone's panel draws in its place.
    @ViewBuilder
    func composerBox(isShown: Bool) -> some View {
        if isShown {
            background(TranscriptBackground.color, in: .rect(cornerRadius: 12))
                .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(.separator))
                .shadow(color: .black.opacity(0.06), radius: 3, y: 1)
        } else {
            self
        }
    }

    /// In line with the transcript under it, or the panel's own width.
    @ViewBuilder
    func composerColumn(_ width: TranscriptWidth, isInPanel: Bool) -> some View {
        if isInPanel {
            padding(.horizontal, 4).padding(.bottom, 6).frame(maxWidth: .infinity)
        } else {
            transcriptColumn(width)
                .padding(.top, 4)
                .padding(.bottom, 10)
                .background(TranscriptBackground.color)
        }
    }
}
