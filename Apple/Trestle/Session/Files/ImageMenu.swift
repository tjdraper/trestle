#if os(iOS)
import UIKit

/// The menu a touch held on an image in the transcript shows, from the bytes the transcript holds,
/// so Copy, Save to Photos, and Share hand over the picture itself.
@MainActor
enum ImageMenu {
    /// The menu showing, which its interaction holds only weakly.
    private static var shown: ImageMenuInteraction?

    static func show(_ image: UIImage, in view: UIView, at point: CGPoint) {
        shown?.remove()
        let menu = ImageMenuInteraction(image: image, view: view)
        shown = menu
        menu.present(at: point)
    }

    fileprivate static func dismissed(_ menu: ImageMenuInteraction) {
        if shown === menu { shown = nil }
    }
}

private final class ImageMenuInteraction: NSObject, UIEditMenuInteractionDelegate {
    private let image: UIImage
    private weak var view: UIView?
    private var interaction: UIEditMenuInteraction?
    private var point = CGPoint.zero

    init(image: UIImage, view: UIView) {
        self.image = image
        self.view = view
    }

    func present(at point: CGPoint) {
        guard let view else { return }
        self.point = point
        let interaction = UIEditMenuInteraction(delegate: self)
        view.addInteraction(interaction)
        self.interaction = interaction
        interaction.presentEditMenu(with: UIEditMenuConfiguration(identifier: nil, sourcePoint: point))
    }

    func remove() {
        if let interaction { view?.removeInteraction(interaction) }
        interaction = nil
    }

    func editMenuInteraction(
        _: UIEditMenuInteraction, menuFor _: UIEditMenuConfiguration, suggestedActions _: [UIMenuElement]
    ) -> UIMenu? {
        let image = image
        return UIMenu(children: [
            UIAction(title: "Copy", image: UIImage(systemName: "doc.on.doc")) { _ in UIPasteboard.general.image = image },
            UIAction(title: "Save to Photos", image: UIImage(systemName: "square.and.arrow.down")) { _ in
                UIImageWriteToSavedPhotosAlbum(image, nil, nil, nil)
            },
            UIAction(title: "Share", image: UIImage(systemName: "square.and.arrow.up")) { [weak self] _ in self?.share() },
        ])
    }

    func editMenuInteraction(
        _: UIEditMenuInteraction, willDismissMenuFor _: UIEditMenuConfiguration, animator _: any UIEditMenuInteractionAnimating
    ) {
        // Share still needs this object to present from.
        Task { @MainActor in
            remove()
        }
    }

    private func share() {
        let sheet = UIActivityViewController(activityItems: [image], applicationActivities: nil)
        sheet.popoverPresentationController?.sourceView = view
        sheet.popoverPresentationController?.sourceRect = CGRect(origin: point, size: .zero)
        var presenter = view?.window?.rootViewController
        while let next = presenter?.presentedViewController { presenter = next }
        presenter?.present(sheet, animated: true)
        ImageMenu.dismissed(self)
    }
}
#endif
