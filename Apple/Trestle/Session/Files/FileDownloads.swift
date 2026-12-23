import Foundation
import Observation
import os
import TrestleKit

/// Files read from a session's runner for a person, with their progress, and the reasons any
/// couldn't be read. Kept by the app rather than a window, so a download keeps going when its tab
/// closes.
@MainActor
@Observable
final class FileDownloads {
    private(set) var downloads: [FileDownload] = []
    @ObservationIgnored private var tasks: [UUID: Task<Void, Never>] = [:]
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Files")
    /// How long a downloaded file stays, long enough for the app it opened in to be done with it.
    private nonisolated static let keptFor: TimeInterval = 24 * 60 * 60

    nonisolated static let folder = URL.cachesDirectory
        .appending(path: Bundle.main.bundleIdentifier ?? "Trestle")
        .appending(path: "Downloads")

    init() {
        Task.detached(priority: .utility) { Self.clearOld() }
    }

    func downloads(of sessionId: String) -> [FileDownload] {
        downloads.filter { $0.sessionId == sessionId }
    }

    /// Reads the file at `path` from the runner into the downloads folder, and calls `finished` with
    /// where it is once all of it has arrived.
    func download(
        _ path: String, sessionId: String, from connection: RunnerConnection,
        finished: @escaping @MainActor (URL) -> Void
    ) {
        let download = FileDownload(sessionId: sessionId, name: (path as NSString).lastPathComponent)
        downloads.append(download)
        let id = download.id
        tasks[id] = Task { [weak self] in
            do {
                let file = try await connection.startReading(sessionId: sessionId, path: path)
                self?.update(id) {
                    $0.name = file.name
                    $0.size = file.size
                }
                let destination = try Self.newLocation(for: file.name)
                let started = ContinuousClock.now
                try await connection.read(file, to: destination) { read in
                    Task { @MainActor in self?.update(id) { $0.received = read } }
                }
                Self.markAsDownloaded(destination)
                let seconds = (ContinuousClock.now - started) / .seconds(1)
                Self.logger.info(
                    "Downloaded \(file.size, privacy: .public) bytes in \(seconds, format: .fixed(precision: 1), privacy: .public) s"
                )
                self?.remove(id)
                finished(destination)
            } catch is CancellationError {
                self?.remove(id)
            } catch {
                Self.logger.info("A download failed")
                self?.update(id) { $0.state = .failed(FailureText.describe(error, readingFileAt: path)) }
            }
            self?.tasks[id] = nil
        }
    }

    /// Shows why a file couldn't be used, as a download that failed.
    func fail(_ name: String, sessionId: String, message: String) {
        var download = FileDownload(sessionId: sessionId, name: name)
        download.state = .failed(message)
        downloads.append(download)
    }

    func cancel(_ id: UUID) {
        tasks[id]?.cancel()
        remove(id)
    }

    private func update(_ id: UUID, _ change: (inout FileDownload) -> Void) {
        guard let index = downloads.firstIndex(where: { $0.id == id }) else { return }
        change(&downloads[index])
    }

    private func remove(_ id: UUID) {
        downloads.removeAll { $0.id == id }
    }

    /// A folder of its own for each file, so two files of the same name never collide.
    private nonisolated static func newLocation(for name: String) throws -> URL {
        let folder = folder.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let safe = name.replacingOccurrences(of: "/", with: "-").replacingOccurrences(of: ":", with: "-")
        return folder.appending(path: safe.hasPrefix(".") || safe.isEmpty ? "file\(safe)" : safe)
    }

    /// Marks the file as downloaded, so Gatekeeper checks it before it runs, as it does a file from a
    /// browser, since anything on another computer could have written it.
    private nonisolated static func markAsDownloaded(_ url: URL) {
        #if os(macOS)
        var url = url
        var values = URLResourceValues()
        values.quarantineProperties = [
            kLSQuarantineAgentNameKey as String: "Trestle",
            kLSQuarantineTypeKey as String: kLSQuarantineTypeOtherDownload as String,
        ]
        try? url.setResourceValues(values)
        #endif
    }

    private nonisolated static func clearOld() {
        let fileManager = FileManager.default
        guard let folders = try? fileManager.contentsOfDirectory(
            at: folder, includingPropertiesForKeys: [.creationDateKey], options: .skipsHiddenFiles
        ) else { return }
        let cutoff = Date.now.addingTimeInterval(-keptFor)
        for folder in folders {
            let created = (try? folder.resourceValues(forKeys: [.creationDateKey]))?.creationDate ?? .distantPast
            if created < cutoff { try? fileManager.removeItem(at: folder) }
        }
    }
}

/// One file being read from a runner, or one that couldn't be used, and why.
struct FileDownload: Identifiable {
    enum State: Equatable {
        case running
        case failed(String)
    }

    let id = UUID()
    let sessionId: String
    var name: String
    var size: Int64?
    var received: Int64 = 0
    var state = State.running

    var fractionDone: Double? {
        guard let size, size > 0 else { return nil }
        return Double(received) / Double(size)
    }
}
