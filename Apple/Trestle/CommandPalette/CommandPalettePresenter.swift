#if os(macOS)
import AppKit
import SwiftUI
import TrestleKit

/// The command palette: every menu command that's enabled for the window in front, the open tabs,
/// and, once something is typed, every session on every runner.
final class CommandPalettePresenter {
    static let commandTitle = "Command Palette…"
    private static let historyKey = "CommandPaletteHistory"
    /// Below the window's toolbar, so the palette doesn't cover its title.
    private static let gapBelowToolbar: CGFloat = 12

    private var history = SearchPickHistory(defaults: .standard, key: historyKey)
    private let panel = CommandPalettePanel()
    /// Nil while the palette is closed.
    private var session: CommandPaletteSession?
    /// The window the palette was opened over, which its commands act on.
    private weak var sourceWindow: NSWindow?

    init() {
        panel.onKeyCommand = { [weak self] command in self?.perform(command) ?? false }
        // Focus has already gone to wherever the person clicked or switched to, so it stays there.
        panel.onResignKey = { [weak self] in self?.dismiss(restoringFocus: false) }
    }

    /// Opening it again while it's open closes it.
    func toggle(runners: RunnersStore, tabs: SessionTabs, openWindow: OpenWindowAction) {
        guard session == nil else {
            dismiss(restoringFocus: true)
            return
        }
        sourceWindow = NSApp.keyWindow
        // Read while the window in front still has focus, since the menus validate against it.
        // The tabs first, since they're few and more often wanted than the app menu's commands.
        let entries = Self.openTabs()
            + MenuBarCommandReader.read(excluding: Self.commandTitle)
            + Self.sessions(in: runners, besides: tabs) { tabs.open($0, with: openWindow) }
        let session = CommandPaletteSession(entries: entries, history: history)
        self.session = session
        panel.setRootView(CommandPaletteView(
            session: session,
            choose: { [weak self] index in self?.choose(at: index) },
            heightChanged: { [weak self] height in self?.panel.setContentHeight(height) }
        ))
        place()
        sourceWindow?.addChildWindow(panel, ordered: .above)
        panel.makeKeyAndOrderFront(nil)
    }

    /// Every tab in every window, the ones behind others included.
    private static func openTabs() -> [CommandPaletteEntry] {
        var seen: Set<ObjectIdentifier> = []
        var entries: [CommandPaletteEntry] = []
        for window in NSApp.orderedWindows where window.tabbingIdentifier == SessionTabs.tabbingIdentifier {
            for tab in window.tabGroup?.windows ?? [window] where seen.insert(ObjectIdentifier(tab)).inserted {
                entries.append(CommandPaletteEntry(
                    item: CommandPaletteItem(
                        id: "Tab › " + tab.title, title: tab.title, detail: "Tab", shortcut: nil, isListedBeforeTyping: true
                    ),
                    perform: { [weak tab] in tab?.makeKeyAndOrderFront(nil) }
                ))
            }
        }
        return entries
    }

    /// Sessions not already in a tab, the most recent first, leaving out archived ones.
    private static func sessions(
        in runners: RunnersStore, besides tabs: SessionTabs, open: @escaping (SessionReference) -> Void
    ) -> [CommandPaletteEntry] {
        runners.links
            .flatMap { link in link.sessions.byID.values.map { SessionItem(link: link, summary: $0) } }
            .filter { !$0.isArchived && tabs.windows[$0.reference.tabKey]?.window == nil }
            .sorted { ($0.summary.updatedAt ?? .distantPast, $1.id) > ($1.summary.updatedAt ?? .distantPast, $0.id) }
            .map { item in
                let reference = item.reference
                let place = [item.link.name, item.project?.name].compactMap(\.self).joined(separator: " · ")
                return CommandPaletteEntry(
                    item: CommandPaletteItem(id: item.id, title: item.title, detail: place, shortcut: nil, isListedBeforeTyping: false),
                    perform: { open(reference) }
                )
            }
    }

    private func choose(at index: Int) {
        session?.select(index)
        chooseSelection()
    }

    private func chooseSelection() {
        guard let session, let entry = session.selectedEntry else { return }
        history.record(term: FuzzyMatcher.fold(session.query), item: entry.item.id, at: .now)
        history.save(to: .standard, key: Self.historyKey)
        dismiss(restoringFocus: true)
        entry.perform()
    }

    private func perform(_ command: CommandPalettePanel.KeyCommand) -> Bool {
        guard let session else { return false }
        switch command {
        case .moveUp: session.moveSelection(by: -1)
        case .moveDown: session.moveSelection(by: 1)
        case .choose: chooseSelection()
        case .close: dismiss(restoringFocus: true)
        }
        return true
    }

    /// A command chosen acts on the window the palette was opened over, so that window has focus
    /// again before it runs.
    private func dismiss(restoringFocus: Bool) {
        guard session != nil else { return }
        session = nil
        let source = sourceWindow
        source?.removeChildWindow(panel)
        panel.orderOut(nil)
        if restoringFocus, let source, source.isVisible {
            source.makeKey()
        }
    }

    /// Centered near the top of the window it's over, like a sheet, or of the screen with no window.
    private func place() {
        let size = NSSize(width: CommandPaletteView.width, height: panel.frame.height)
        let top: CGFloat
        let midX: CGFloat
        if let window = sourceWindow {
            top = window.convertToScreen(window.contentLayoutRect).maxY - Self.gapBelowToolbar
            midX = window.frame.midX
        } else if let screen = NSScreen.main {
            top = screen.visibleFrame.maxY - screen.visibleFrame.height * 0.2
            midX = screen.visibleFrame.midX
        } else {
            return
        }
        panel.setFrame(NSRect(x: midX - size.width / 2, y: top - size.height, width: size.width, height: size.height), display: false)
    }
}

/// View › Command Palette….
struct CommandPaletteMenu: Commands {
    let palette: CommandPalettePresenter
    let runners: RunnersStore
    let tabs: SessionTabs
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(after: .toolbar) {
            Button(CommandPalettePresenter.commandTitle) {
                palette.toggle(runners: runners, tabs: tabs, openWindow: openWindow)
            }
            .keyboardShortcut("p")
        }
    }
}
#endif
