import Foundation
import Observation
import os
import TrestleKit

/// Keeps the transcript's page showing what its follower has: the last turn first when a session
/// opens, then what's above it, and after that each change as it comes.
@MainActor
@Observable
final class TranscriptUpdates {
    /// The page doesn't show what it should yet: the session, or the place a person jumped to.
    private(set) var isWaiting = true

    /// Opening a session draws its last turn first, and the rest once that's on screen, since drawing
    /// thousands of events would take most of the 300 ms it has to open in (§10 of the plan).
    private enum Stage {
        case opening
        case awaitingPaint
        case open
    }

    @ObservationIgnored private let follower: SessionFollower
    @ObservationIgnored private let send: (JSONValue) -> Void
    @ObservationIgnored private var stage = Stage.opening
    @ObservationIgnored private var pageIsReady = false
    /// The page has nothing of the session, or an old version of it.
    @ObservationIgnored private var needsWhole = true
    /// Changes since the page was last sent any.
    @ObservationIgnored private var pending: [SessionTranscript.Change] = []
    /// What comes above the last turn, for once that's on screen, and whether more comes before it.
    @ObservationIgnored private var aboveEnd: (events: ArraySlice<JSONValue>, more: Bool)?
    /// Where to show the session next, rather than at its end.
    @ObservationIgnored private var target: SessionTranscript.Target?
    @ObservationIgnored private var sentImages: Set<String> = []
    @ObservationIgnored private var flushScheduled = false
    /// From the tab appearing to the page drawing the session's end, measured once.
    @ObservationIgnored private let interval: OSSignpostIntervalState
    @ObservationIgnored private let start = ContinuousClock.now
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Transcript")
    private static let signposter = OSSignposter(subsystem: AppLog.subsystem, category: "Transcript")
    private static let endFirstLimit = 300
    /// Events per call into the page, so a long session never builds one enormous script.
    private static let batch = 1000
    /// How long the page has to say it painted before the tab stops waiting for it.
    private static let paintWait = Duration.seconds(2)

    init(follower: SessionFollower, target: SessionTranscript.Target?, send: @escaping (JSONValue) -> Void) {
        self.follower = follower
        self.target = target
        self.send = send
        interval = Self.signposter.beginInterval("Open")
        follower.onTranscriptChange = { [weak self] in self?.receive($0) }
        follower.onImage = { [weak self] in self?.sendImage($0, $1) }
    }

    /// The page has loaded, with nothing in it.
    func pageLoaded() {
        pageIsReady = true
        needsWhole = true
        flush()
    }

    /// The page loaded again draws everything at once, since it won't say it painted.
    func pageEnded() {
        pageIsReady = false
        needsWhole = true
        isWaiting = true
        aboveEnd = nil
        finishOpening()
    }

    /// Once the last turn is on screen: what's above it, then whatever arrived meanwhile.
    func painted() {
        guard stage == .awaitingPaint else { return }
        finishOpening()
        let milliseconds = Int((ContinuousClock.now - start) / .milliseconds(1))
        let events = follower.transcript.newest.events.count
        Self.logger.notice("Opened a transcript of \(events) events in \(milliseconds) ms")
        if let (events, more) = aboveEnd {
            aboveEnd = nil
            sendEarlier(events, before: .newest, more: more)
        }
        flush()
    }

    func go(to target: SessionTranscript.Target) {
        self.target = target
        isWaiting = true
        scheduleFlush()
    }

    /// A person went somewhere else before the place they jumped to had loaded.
    func cancelJump() {
        target = nil
        follower.wants.jump = nil
        isWaiting = needsWhole
    }

    func loadingRowIsNear(_ row: SessionWants.LoadingRow?) {
        follower.wants.loadingRow = row
    }

    func imagesAreNear(_ imageIds: [String]) {
        // One sent a moment ago can still be in a list the page posted before it arrived.
        follower.wants.images = imageIds.filter { !sentImages.contains($0) }
    }

    private func receive(_ change: SessionTranscript.Change) {
        switch change {
        case .startedOver:
            // What the page shows stays until the session has arrived again.
            needsWhole = true
            pending = []
            aboveEnd = nil
        case .caughtUp:
            break
        case .jumpFailed:
            target = nil
        case .appended, .earlier, .jumped:
            if !needsWhole { pending.append(change) }
        }
        scheduleFlush()
    }

    private func scheduleFlush() {
        guard !flushScheduled else { return }
        flushScheduled = true
        // About a frame, so a burst of events crosses the bridge in one call.
        DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(8)) { [weak self] in
            self?.flushScheduled = false
            self?.flush()
        }
    }

    private func flush() {
        defer {
            let waits = needsWhole || target != nil
            if isWaiting != waits { isWaiting = waits }
        }
        guard pageIsReady else { return }
        if needsWhole {
            if follower.isCaughtUp, targetHasLoaded() { drawWhole() }
            return
        }
        guard stage != .awaitingPaint else { return }
        sendPending()
        if let target, targetHasLoaded() {
            self.target = nil
            send(Self.scroll(to: target))
        }
    }

    /// Asks the runner for the part of the session with the target when it hasn't loaded.
    private func targetHasLoaded() -> Bool {
        guard let target, !follower.transcript.reaches(target) else { return true }
        follower.wants.jump = target
        return false
    }

    private static func scroll(to target: SessionTranscript.Target) -> JSONValue {
        switch target {
        case .message(let id): .object(["type": .string("scrollTo"), "messageId": .string(id)])
        case .start: .object(["type": .string("scroll"), "to": .string("top")])
        }
    }

    private func drawWhole() {
        needsWhole = false
        pending = []
        sentImages = []
        follower.wants.loadingRow = nil
        follower.wants.images = []
        if target == nil { follower.leaveJump() }
        let newest = follower.transcript.newest
        let drawsEndFirst = stage != .open && target == nil
        let start = drawsEndFirst ? Self.lastTurnStart(in: newest.events) : 0
        aboveEnd = start > 0 ? (newest.events[..<start], newest.earlier != nil) : nil

        send(.object([
            "type": .string("clear"), "more": .bool(start > 0 || newest.earlier != nil),
            "title": .string(follower.transcript.openedTitle ?? ""), "hold": .bool(true),
        ]))
        let jumpedTo = follower.transcript.jumpedTo
        send("events", newest.events[start...], hold: jumpedTo != nil)
        if let jumpedTo {
            sendJump(to: jumpedTo.events, more: jumpedTo.earlier != nil, gap: true)
        } else if let target {
            send(Self.scroll(to: target))
        }
        target = nil
        if stage != .open {
            stage = .awaitingPaint
            send(.object(["type": .string("caughtUp")]))
            stopWaitingForPaint()
        }
    }

    /// Finishes opening when the page hasn't said it painted, so what arrives after isn't held back
    /// for good. The page says so from its next frame, which a hidden window may not draw.
    private func stopWaitingForPaint() {
        Task { [weak self] in
            try? await Task.sleep(for: Self.paintWait)
            guard let self, self.stage == .awaitingPaint else { return }
            Self.logger.notice("The transcript's page didn't say it painted, so the tab stops waiting")
            self.painted()
        }
    }

    private func finishOpening() {
        if stage != .open { Self.signposter.endInterval("Open", interval) }
        stage = .open
    }

    /// Where the last turn starts, at its prompt, or a few hundred events from the end when the
    /// turn is longer than that.
    private static func lastTurnStart(in events: [JSONValue]) -> Int {
        let earliest = max(0, events.count - endFirstLimit)
        func isPrompt(_ index: Int) -> Bool {
            events[index]["params"]?["update"]?["sessionUpdate"] == .string("user_message_chunk")
        }
        guard var start = (earliest ..< events.count).last(where: isPrompt) else { return earliest }
        while start > earliest, isPrompt(start - 1) { start -= 1 }
        return start
    }

    private func sendPending() {
        var appended: [JSONValue] = []
        func sendAppended() {
            if !appended.isEmpty { send("events", appended[...]) }
            appended = []
        }
        for change in pending {
            switch change {
            case .appended(let event):
                appended.append(event)
            case let .earlier(events, place, more):
                sendAppended()
                sendEarlier(events[...], before: place, more: more)
            case let .jumped(events, more, gap):
                sendAppended()
                sendJump(to: events, more: more, gap: gap)
                target = nil
            case .startedOver, .caughtUp, .jumpFailed:
                break
            }
        }
        sendAppended()
        pending = []
    }

    private func sendEarlier(_ events: ArraySlice<JSONValue>, before place: SessionTranscript.Place, more: Bool) {
        send("earlier", events, ["before": .string(place.rawValue), "more": .bool(more)])
    }

    /// Shows a part from further back at the message a person jumped to, or at its start.
    private func sendJump(to events: [JSONValue], more: Bool, gap: Bool) {
        var fields: [String: JSONValue] = ["more": .bool(more), "gap": .bool(gap)]
        if case .message(let id) = target { fields["messageId"] = .string(id) }
        send("part", events[...], fields)
    }

    private func sendImage(_ imageId: String, _ data: Data?) {
        sentImages.insert(imageId)
        var message: [String: JSONValue] = ["type": .string("sessionImageFailed"), "imageId": .string(imageId)]
        if let data {
            message["type"] = .string("sessionImage")
            message["data"] = .string(data.base64EncodedString())
        }
        send(.object(message))
    }

    /// In calls of at most `batch` events, drawn only after the last, so the page never shows part
    /// of them. `hold` leaves them undrawn after that too.
    private func send(_ type: String, _ events: ArraySlice<JSONValue>, _ fields: [String: JSONValue] = [:], hold: Bool = false) {
        var start = events.startIndex
        repeat {
            let end = min(start + Self.batch, events.endIndex)
            var message = fields
            message["type"] = .string(type)
            message["messages"] = .array(Array(events[start ..< end]))
            if hold || end < events.endIndex { message["hold"] = .bool(true) }
            send(.object(message))
            start = end
        } while start < events.endIndex
    }
}
