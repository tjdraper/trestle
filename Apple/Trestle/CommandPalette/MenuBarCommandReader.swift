#if os(macOS)
import AppKit

/// The menu bar's commands as they stand for the window in front, which is what makes every menu
/// item a palette command without a second list to keep. Read before the palette takes focus, since
/// the menus validate against whatever window has it. From Locus Git Gui's palette.
enum MenuBarCommandReader {
    /// Only what's enabled and shown, titled as the menu would title it now, such as Hide Sidebar
    /// rather than Show Sidebar. Submenus, the Services menu, and the Window menu's list of windows
    /// are left out, and so is the palette's own command.
    static func read(excluding excluded: String) -> [CommandPaletteEntry] {
        guard let menuBar = NSApp.mainMenu else { return [] }
        var entries: [CommandPaletteEntry] = []
        for menuTitle in menuBar.items {
            guard let menu = menuTitle.submenu, menu !== NSApp.servicesMenu else { continue }
            menu.update()
            for item in menu.items where isOffered(item) && item.title != excluded {
                let menuName = menu.title, title = item.title
                entries.append(CommandPaletteEntry(
                    item: CommandPaletteItem(
                        id: menuName + " › " + title,
                        title: title,
                        detail: menuName,
                        shortcut: shortcut(of: item),
                        isListedBeforeTyping: true
                    ),
                    perform: { perform(title, inMenu: menuName) }
                ))
            }
        }
        return entries
    }

    private static func isOffered(_ item: NSMenuItem) -> Bool {
        !item.isSeparatorItem && !item.isHidden && item.isEnabled && item.action != nil && !item.hasSubmenu
            && !item.title.isEmpty && !(item.target is NSWindow)
    }

    /// As if chosen from the menu. Found again by its title, since SwiftUI rebuilds its menu items
    /// as focus moves, and checked again first, since the palette was open for a while.
    private static func perform(_ title: String, inMenu menuName: String) {
        guard let menu = NSApp.mainMenu?.items.first(where: { $0.submenu?.title == menuName })?.submenu else { return }
        menu.update()
        guard let index = menu.items.firstIndex(where: { $0.title == title && isOffered($0) }) else { return }
        menu.performActionForItem(at: index)
    }

    /// In the order and with the glyphs the menu bar draws them, such as ⌃⌘S.
    private static func shortcut(of item: NSMenuItem) -> String? {
        let key = item.keyEquivalent
        guard !key.isEmpty else { return nil }
        var modifiers = item.keyEquivalentModifierMask
        // An uppercase key equivalent carries Shift itself.
        if key != key.lowercased() { modifiers.insert(.shift) }
        let glyphs: [(NSEvent.ModifierFlags, String)] = [(.control, "⌃"), (.option, "⌥"), (.shift, "⇧"), (.command, "⌘")]
        let names = ["\r": "↩", "\u{8}": "⌫", "\u{7F}": "⌫", "\t": "⇥", " ": "Space", "\u{1B}": "⎋",
                     "\u{F700}": "↑", "\u{F701}": "↓", "\u{F702}": "←", "\u{F703}": "→"]
        return glyphs.filter { modifiers.contains($0.0) }.map(\.1).joined() + (names[key] ?? key.uppercased())
    }
}
#endif
