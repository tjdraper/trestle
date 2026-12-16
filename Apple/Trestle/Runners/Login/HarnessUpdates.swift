import Foundation
import Observation
import TrestleKit

/// Runs a line's harness updater on its runner, such as `claude update`, when a person chooses to,
/// from Settings or a notice, and remembers which are running and how the last one failed.
@MainActor
@Observable
final class HarnessUpdates {
    private(set) var running: Set<String> = []
    private(set) var failures: [String: String] = [:]

    func isRunning(_ line: Line) -> Bool {
        running.contains(line.lineId)
    }

    func failure(_ line: Line) -> String? {
        failures[line.lineId]
    }

    func update(_ line: Line, on connection: RunnerConnection?) {
        guard let connection, !isRunning(line) else { return }
        failures[line.lineId] = nil
        running.insert(line.lineId)
        Task {
            defer { running.remove(line.lineId) }
            do {
                // The line's new version comes in `line/changed`.
                _ = try await connection.updateHarness(lineId: line.lineId)
            } catch let error as ProtocolError where error.code == ProtocolError.harnessUpdateFailed {
                let output = if case .string(let text)? = error.data?["output"], !text.isEmpty { text } else { error.message }
                failures[line.lineId] = "\(line.name) didn’t update. It said: \(output)"
            } catch {
                failures[line.lineId] = FailureText.describe(error)
            }
        }
    }
}
