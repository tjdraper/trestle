import Foundation

/// The windows following each session a runner link follows, and the ones a person reads it in,
/// since iPadOS can show one session in several windows.
struct SessionViewers {
    private var following: [String: Set<UUID>] = [:]
    private var reading: [String: Set<UUID>] = [:]

    mutating func add(_ viewer: UUID, to sessionId: String) {
        following[sessionId, default: []].insert(viewer)
    }

    /// Returns true once no window follows the session.
    mutating func remove(_ viewer: UUID, from sessionId: String) -> Bool {
        following[sessionId]?.remove(viewer)
        guard following[sessionId]?.isEmpty != false else { return false }
        following[sessionId] = nil
        reading[sessionId] = nil
        return true
    }

    /// Returns whether a person reads the session in any window.
    mutating func set(_ viewer: UUID, reading isReading: Bool, _ sessionId: String) -> Bool {
        if isReading {
            reading[sessionId, default: []].insert(viewer)
        } else {
            reading[sessionId]?.remove(viewer)
        }
        return reading[sessionId]?.isEmpty == false
    }
}
