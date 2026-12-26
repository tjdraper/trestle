import Foundation
import TrestleKit

/// What this device has of a session's content: its newest part, which grows at the end as the
/// session goes on and at the start as earlier pieces load, and at most one part further back that a
/// person jumped to. Each event is `{method, params}`, as the runner sent it.
struct SessionTranscript {
    struct Part {
        var events: [JSONValue] = []
        /// Where to ask for the events before it, or nil when it starts the session.
        var earlier: String?
    }

    enum Place: String {
        case newest, jumpedTo
    }

    enum Target: Equatable {
        case message(String)
        case start
    }

    /// What the page has to do to show the same.
    enum Change {
        case startedOver
        case caughtUp
        case appended(JSONValue)
        /// `more` is whether something is still missing before the events.
        case earlier([JSONValue], before: Place, more: Bool)
        /// `gap` is whether something is missing between the events and the newest part.
        case jumped([JSONValue], more: Bool, gap: Bool)
        case jumpFailed
    }

    private(set) var newest = Part()
    private(set) var jumpedTo: Part?
    /// Changes when an answer asked for before no longer fits.
    private(set) var arrangement = UUID()

    /// The session's title when it was opened, so the harness sending it again isn't news.
    let openedTitle: String?

    init(earlier: String? = nil, openedTitle: String? = nil) {
        self.openedTitle = openedTitle
        newest.earlier = earlier
    }

    mutating func append(_ event: JSONValue) {
        newest.events.append(event)
    }

    mutating func prepend(_ piece: SessionPiece, before place: Place) -> Change {
        switch place {
        case .jumpedTo:
            jumpedTo?.events.insert(contentsOf: piece.events, at: 0)
            jumpedTo?.earlier = piece.earlier
        case .newest:
            newest.events.insert(contentsOf: piece.events, at: 0)
            newest.earlier = piece.earlier
            if piece.earlier == nil, let jumpedTo {
                newest.events.insert(contentsOf: jumpedTo.events, at: 0)
                newest.earlier = jumpedTo.earlier
                self.jumpedTo = nil
            }
        }
        return .earlier(piece.events, before: place, more: piece.earlier != nil)
    }

    /// Takes a part from further back in place of any jumped to before.
    mutating func jump(to piece: SessionPiece) -> Change {
        arrangement = UUID()
        if piece.reachesBefore {
            jumpedTo = nil
            newest.events.insert(contentsOf: piece.events, at: 0)
            newest.earlier = piece.earlier
        } else {
            jumpedTo = Part(events: piece.events, earlier: piece.earlier)
        }
        return .jumped(piece.events, more: piece.earlier != nil, gap: !piece.reachesBefore)
    }

    mutating func leaveJump() {
        guard jumpedTo != nil else { return }
        arrangement = UUID()
        jumpedTo = nil
    }

    /// Whether the target has loaded, or never will since everything has.
    func reaches(_ target: Target) -> Bool {
        if newest.earlier == nil { return true }
        switch target {
        case .start:
            return jumpedTo.map { $0.earlier == nil } ?? false
        case .message(let id):
            let id = JSONValue.string(id)
            return [jumpedTo, newest].compactMap(\.self).contains { part in
                part.events.contains { $0["params"]?["update"]?["messageId"] == id }
            }
        }
    }

    /// What to ask the runner for to have what's before `place`, with the gap above the newest part
    /// ending at the part jumped to.
    func request(before place: Place) -> (before: String, after: String?)? {
        switch place {
        case .jumpedTo:
            return jumpedTo?.earlier.map { ($0, nil) }
        case .newest:
            guard let earlier = newest.earlier else { return nil }
            var after: String?
            if case .string(let position) = jumpedTo?.events.last?["params"]?["position"] { after = position }
            return (earlier, after)
        }
    }
}

/// What the transcript needs next from the runner, the most urgent first.
struct SessionWants: Equatable {
    enum LoadingRow: String {
        case top, gap
    }

    /// Where a person jumped to that hasn't loaded.
    var jump: SessionTranscript.Target?
    /// The loading row near the screen.
    var loadingRow: LoadingRow?
    /// The images about to show, the nearest first.
    var images: [String] = []
}
