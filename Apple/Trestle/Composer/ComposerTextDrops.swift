#if os(iOS)
import UIKit

/// The composer's drops: text from another app, at the drop point, and nothing that's a file.
final class ComposerTextDrops: NSObject, UIDropInteractionDelegate {
    weak var textView: UITextView?

    func dropInteraction(_: UIDropInteraction, canHandle session: UIDropSession) -> Bool {
        session.canLoadObjects(ofClass: NSString.self) && !session.items.contains { Self.isFile($0.itemProvider) }
    }

    func dropInteraction(_: UIDropInteraction, sessionDidUpdate session: UIDropSession) -> UIDropProposal {
        if let textView, let position = textView.closestPosition(to: session.location(in: textView)) {
            textView.selectedTextRange = textView.textRange(from: position, to: position)
        }
        return UIDropProposal(operation: .copy)
    }

    func dropInteraction(_: UIDropInteraction, performDrop session: UIDropSession) {
        _ = session.loadObjects(ofClass: NSString.self) { [weak self] strings in
            let text = strings.compactMap { $0 as? String }.joined(separator: " ")
            guard !text.isEmpty else { return }
            self?.textView?.insertText(text)
        }
    }

    /// A file from Files or another app carries a name, or can be opened where it is, which text
    /// dragged out of a document doesn't.
    private static func isFile(_ provider: NSItemProvider) -> Bool {
        provider.suggestedName != nil || !provider.registeredTypeIdentifiers(fileOptions: [.openInPlace]).isEmpty
    }
}
extension ComposerTextView {
    /// Takes text dragged in from another app, and lets a file through to the session's drop
    /// target. UITextView's own drop handling takes a file that reads as text, such as Markdown or
    /// an image's name, into the box, and refuses one that doesn't, which then reaches nothing.
    func takeOnlyTextDrops() {
        if let builtIn = textDropInteraction { removeInteraction(builtIn) }
        textDrops.textView = self
        addInteraction(UIDropInteraction(delegate: textDrops))
    }
}
#endif
