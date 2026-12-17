import Foundation

/// An iPad window's tabs and the one in front: the dashboard first, as on the Mac, then sessions and
/// new sessions in the order they were opened. It's the window's value, so iPadOS restores each
/// window with its tabs after the app is quit.
struct WindowTabs: Codable, Hashable {
    enum Tab: Codable, Hashable {
        case dashboard
        case session(SessionReference)
        /// A new session, which becomes the session's tab once its first prompt starts it. Its own
        /// ID, since a window can have several.
        case draft(UUID)
    }

    /// Tells windows apart, so a window never takes the place of another holding the same tabs.
    var id = UUID()
    /// In the bar's order, with the dashboard first.
    private(set) var tabs: [Tab] = [.dashboard]
    var front = Tab.dashboard

    /// A session that has a tab already comes forward, wherever a search opened it.
    mutating func open(_ reference: SessionReference) {
        if let open = tabs.first(where: { $0.session?.tabKey == reference.tabKey }) {
            front = open
            return
        }
        let tab = Tab.session(reference)
        tabs.append(tab)
        front = tab
    }

    mutating func openDraft() {
        let tab = Tab.draft(UUID())
        tabs.append(tab)
        front = tab
    }

    /// A draft's first prompt started its session, which takes the draft's place.
    mutating func started(_ draft: UUID, as reference: SessionReference) {
        guard let index = tabs.firstIndex(of: .draft(draft)) else { return }
        let tab = Tab.session(reference)
        let wasFront = front == tabs[index]
        tabs[index] = tab
        if wasFront { front = tab }
    }

    /// The tab after it comes forward, or the one before when it was last, as in Safari. The
    /// dashboard stays.
    mutating func close(_ tab: Tab) {
        guard tab != .dashboard, let index = tabs.firstIndex(of: tab) else { return }
        tabs.remove(at: index)
        if front == tab { front = tabs[min(index, tabs.count - 1)] }
    }

    /// A session's tab, wherever a search opened it.
    mutating func close(_ reference: SessionReference) {
        if let tab = tabs.first(where: { $0.session?.tabKey == reference.tabKey }) { close(tab) }
    }

    mutating func closeAll(except tab: Tab) {
        guard tabs.contains(tab) else { return }
        tabs.removeAll { $0 != .dashboard && $0 != tab }
        front = tab
    }

    /// Puts a tab where another one is, which moves that one along to make room. The dashboard
    /// stays first.
    mutating func move(_ tab: Tab, to other: Tab) {
        guard tab != other, tab != .dashboard, other != .dashboard,
              let from = tabs.firstIndex(of: tab), let target = tabs.firstIndex(of: other)
        else { return }
        tabs.remove(at: from)
        tabs.insert(tab, at: target)
    }

    /// For ⌘1 to ⌘8, counting the dashboard as the first.
    mutating func select(at index: Int) {
        if tabs.indices.contains(index) { front = tabs[index] }
    }

    /// The next tab, or the one before, wrapping around at either end.
    mutating func selectNeighbor(_ step: Int) {
        guard let index = tabs.firstIndex(of: front) else { return }
        front = tabs[(index + step + tabs.count) % tabs.count]
    }
}

extension WindowTabs.Tab {
    var session: SessionReference? {
        if case .session(let reference) = self { reference } else { nil }
    }
}
