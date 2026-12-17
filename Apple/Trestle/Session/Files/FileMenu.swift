#if os(macOS)
import AppKit

/// The menu a path in the transcript shows when a person clicks it. Nothing is read from the runner
/// until they pick an item.
@MainActor
enum FileMenu {
    static func show(for path: String, files: SessionFiles, in view: NSView, at point: NSPoint) {
        let menu = NSMenu()
        menu.autoenablesItems = false
        let title = NSMenuItem(title: (path as NSString).lastPathComponent, action: nil, keyEquivalent: "")
        title.isEnabled = false
        menu.addItem(title)
        menu.addItem(.separator())
        menu.addItem(MenuAction.item("Quick Look") { files.perform(.quickLook, on: path) })
        menu.addItem(MenuAction.item("Open") { files.perform(.open, on: path) })
        menu.addItem(MenuAction.item("Save As…") { saveAs(path, files: files, window: view.window) })
        if files.isOnThisMac {
            menu.addItem(MenuAction.item("Show in Finder") { files.perform(.showInFinder, on: path) })
        }
        menu.addItem(.separator())
        menu.addItem(MenuAction.item("Copy Path") {
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(files.resolve(path), forType: .string)
        })
        menu.popUp(positioning: nil, at: point, in: view)
    }

    private static func saveAs(_ path: String, files: SessionFiles, window: NSWindow?) {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = (path as NSString).lastPathComponent
        panel.canCreateDirectories = true
        let save = { (response: NSApplication.ModalResponse) in
            guard response == .OK, let url = panel.url else { return }
            files.perform(.saveAs(url), on: path)
        }
        if let window {
            panel.beginSheetModal(for: window, completionHandler: save)
        } else {
            panel.begin(completionHandler: save)
        }
    }
}

/// Runs a menu item's closure, since `NSMenuItem` takes only a target and a selector. The item
/// keeps it as its represented object, since it holds its target only weakly.
private final class MenuAction: NSObject {
    private let handler: () -> Void

    init(_ handler: @escaping () -> Void) {
        self.handler = handler
    }

    @objc func run() {
        handler()
    }

    static func item(_ title: String, _ handler: @escaping () -> Void) -> NSMenuItem {
        let action = MenuAction(handler)
        let item = NSMenuItem(title: title, action: #selector(run), keyEquivalent: "")
        item.target = action
        item.representedObject = action
        return item
    }
}
#else
import UIKit

/// The menu a path in the transcript shows when a person taps it, as an edit menu at the path.
/// Nothing is read from the runner until they pick an item.
@MainActor
enum FileMenu {
    /// The menu showing, which its interaction holds only weakly.
    private static var shown: FileMenuInteraction?

    static func show(for path: String, files: SessionFiles, in view: UIView, at point: CGPoint) {
        shown?.remove()
        let menu = FileMenuInteraction(path: path, files: files, view: view)
        shown = menu
        menu.present(at: point)
    }

    fileprivate static func dismissed(_ menu: FileMenuInteraction) {
        if shown === menu { shown = nil }
    }
}

private final class FileMenuInteraction: NSObject, UIEditMenuInteractionDelegate {
    private let path: String
    private let files: SessionFiles
    private weak var view: UIView?
    private var interaction: UIEditMenuInteraction?
    private var point = CGPoint.zero

    init(path: String, files: SessionFiles, view: UIView) {
        self.path = path
        self.files = files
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
        let (path, files) = (path, files)
        return UIMenu(children: [
            UIAction(title: "Quick Look") { _ in files.perform(.quickLook, on: path) },
            UIAction(title: "Save to Files") { [weak self] _ in
                files.perform(.handOver { url in self?.saveToFiles(url) }, on: path)
            },
            UIAction(title: "Share") { [weak self] _ in
                files.perform(.handOver { url in self?.share(url) }, on: path)
            },
            UIAction(title: "Copy Path") { _ in UIPasteboard.general.string = files.resolve(path) },
        ])
    }

    func editMenuInteraction(
        _: UIEditMenuInteraction, willDismissMenuFor _: UIEditMenuConfiguration, animator _: any UIEditMenuInteractionAnimating
    ) {
        // A chosen item may still need this object to present from, once its file has downloaded.
        Task { @MainActor in
            remove()
        }
    }

    private func saveToFiles(_ url: URL) {
        present(UIDocumentPickerViewController(forExporting: [url], asCopy: true))
        FileMenu.dismissed(self)
    }

    private func share(_ url: URL) {
        let sheet = UIActivityViewController(activityItems: [url], applicationActivities: nil)
        sheet.popoverPresentationController?.sourceView = view
        sheet.popoverPresentationController?.sourceRect = CGRect(origin: point, size: .zero)
        present(sheet)
        FileMenu.dismissed(self)
    }

    private func present(_ controller: UIViewController) {
        var presenter = view?.window?.rootViewController
        while let next = presenter?.presentedViewController { presenter = next }
        presenter?.present(controller, animated: true)
    }
}
#endif
