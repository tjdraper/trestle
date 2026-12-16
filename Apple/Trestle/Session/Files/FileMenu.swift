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
#endif
