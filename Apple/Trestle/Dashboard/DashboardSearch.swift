import Foundation
import Observation
import TrestleKit

/// Searches every connected runner at once as the query changes, and merges what they find.
@MainActor
@Observable
final class DashboardSearch {
    struct Result: Identifiable {
        let link: RunnerLink
        let hit: SearchHit

        var id: String { SessionItem.id(runnerID: link.id, sessionId: hit.session.sessionId) }

        /// The session as the runner's list has it now, which is newer than the hit's.
        var item: SessionItem {
            SessionItem(link: link, summary: link.sessions.byID[hit.session.sessionId] ?? hit.session)
        }
    }

    private(set) var results: [Result] = []
    private(set) var isSearching = false
    /// True while a runner is still reading sessions into its index, so a result may be missing.
    private(set) var isIndexing = false
    /// Runners that didn't answer, by name.
    private(set) var failedRunners: [String] = []
    private var task: Task<Void, Never>?

    /// Searches again after a pause in typing, replacing any search still running.
    func run(_ query: String, in links: [RunnerLink], filter: @escaping (RunnerLink) -> SessionFilter?) {
        task?.cancel()
        let query = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !query.isEmpty else {
            results = []
            isSearching = false
            isIndexing = false
            failedRunners = []
            return
        }
        isSearching = true
        let targets = links.compactMap { link in link.connection.flatMap { connection in filter(link).map { (link, connection, $0) } } }
        task = Task {
            try? await Task.sleep(for: .milliseconds(200))
            guard !Task.isCancelled else { return }
            var pages: [(link: RunnerLink, page: SearchPage?)] = []
            await withTaskGroup(of: (Int, SearchPage?).self) { group in
                for (index, (_, connection, filter)) in targets.enumerated() {
                    group.addTask { (index, try? await connection.search(query, filter: filter)) }
                }
                var answers: [Int: SearchPage] = [:]
                for await (index, page) in group { answers[index] = page }
                pages = targets.enumerated().map { index, target in (target.0, answers[index]) }
            }
            guard !Task.isCancelled else { return }
            results = Self.merge(pages.compactMap { link, page in page.map { (link, $0.hits) } })
            isIndexing = pages.contains { $0.page?.indexing == true }
            failedRunners = pages.filter { $0.page == nil }.map(\.link.name)
            isSearching = false
        }
    }

    /// Runners rank their own hits, and their ranks don't compare, so the merged list takes each
    /// runner's best, then each one's second best, and so on.
    private static func merge(_ answers: [(RunnerLink, [SearchHit])]) -> [Result] {
        let longest = answers.map(\.1.count).max() ?? 0
        return (0..<longest).flatMap { rank in
            answers.compactMap { link, hits in
                hits.indices.contains(rank) ? Result(link: link, hit: hits[rank]) : nil
            }
        }
    }
}
