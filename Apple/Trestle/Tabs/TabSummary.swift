#if os(iOS)
import Foundation
import TrestleKit

/// What the tab bar and the quick switcher say about a tab: its title and its session's status.
extension RunnersStore {
    func title(of tab: WindowTabs.Tab) -> String {
        switch tab {
        case .dashboard: "Dashboard"
        case .draft: "New Session"
        case .session(let reference):
            summary(of: reference).flatMap { $0.title?.trimmingCharacters(in: .whitespacesAndNewlines) }
                .flatMap { $0.isEmpty ? nil : $0 } ?? "Untitled Session"
        }
    }

    func summary(of reference: SessionReference) -> SessionSummary? {
        links.first { $0.id == reference.runnerID }?.sessions.byID[reference.sessionId]
    }

    func status(of tab: WindowTabs.Tab) -> SessionStatus {
        guard let reference = tab.session, let summary = summary(of: reference) else { return .none }
        return SessionStatus(summary)
    }
}
#endif
