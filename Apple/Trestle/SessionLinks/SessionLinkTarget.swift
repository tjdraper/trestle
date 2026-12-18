import Foundation
import TrestleKit

/// What a runner offers for finding a session link's runner.
struct LinkRunner: Equatable {
    let id: String
    let pin: Data?
    /// Still connecting for the first time, so a runner on this Mac may yet report its key.
    let isConnecting: Bool
}

/// Where a session link leads among this device's runners (spec §17).
enum SessionLinkTarget: Equatable {
    case open(SessionReference)
    /// A runner whose key isn't known yet may still be the one.
    case waiting
    case unknownRunner

    init(_ link: SessionLink, among runners: [LinkRunner]) {
        if let runner = runners.first(where: { $0.pin == link.pin }) {
            self = .open(SessionReference(runnerID: runner.id, sessionId: link.sessionId))
        } else if runners.contains(where: { $0.pin == nil && $0.isConnecting }) {
            self = .waiting
        } else {
            self = .unknownRunner
        }
    }
}

extension LinkRunner {
    @MainActor
    init(_ link: RunnerLink) {
        self.init(id: link.id, pin: link.pin, isConnecting: link.status == .connecting)
    }
}
