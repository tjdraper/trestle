import Foundation
import Observation
import TrestleKit

/// What one window shows of a session it follows: its summary and state, the runner's notifications
/// for the transcript to draw, and the permission requests and forms waiting on a person.
@MainActor
@Observable
final class SessionFollower {
    let sessionId: String
    private(set) var summary: SessionSummary?
    private(set) var state = SessionState.unknown
    /// When the turn under way started, as the runner keeps it for every device.
    private(set) var turnStartedAt: Date?
    private(set) var isCaughtUp = false
    /// The position of the last event it has, to follow again from after reconnecting.
    private(set) var lastPosition: String?
    var failure: String?
    /// Deleted, or gone since the window last showed it, so the window closes.
    var isGone = false
    /// Whether a person looks at the session, as its window last said.
    var reads = false
    /// Whether the runner counts this connection as reading it, once it follows the session.
    var runnerReads: Bool?
    /// Whether the runner has it open in its line for this follower, which sending needs. Until
    /// then it's followed read-only, so a terminal can still resume it.
    var isOpenInLine = false

    /// While a terminal holds it: the terminal's turn has ended, so taking over may work.
    private(set) var canTakeOver = false
    /// How many prompts wait for the turn to end.
    private(set) var queued = 0
    /// What the agent started that goes on after its turn and will wake it.
    private(set) var background: [BackgroundWork] = []
    /// Why the last turn failed, such as a login the line needs.
    private(set) var turnError: ProtocolError?
    /// The session's modes, options, commands, context, and suggested prompt, for the prompt box.
    private(set) var info = SessionInfo()

    enum Waiting: Identifiable, Equatable {
        case permission(PermissionRequest)
        case form(FormRequest)

        var id: String {
            switch self {
            case .permission(let request): request.permissionId
            case .form(let request): request.formId
            }
        }
    }

    /// Permission requests and forms waiting on a person, oldest first.
    private(set) var waiting: [Waiting] = []
    /// Requests this device answered, so their resolution isn't reported as another device's.
    private var answering: Set<String> = []
    /// Another device answered a request the bar showed, for the bar to say so.
    var answeredElsewhere: String?

    /// What this device has of the session's content.
    @ObservationIgnored private(set) var transcript = SessionTranscript()
    /// Called after `transcript` changes, for the page to draw it at its next frame.
    @ObservationIgnored var onTranscriptChange: ((SessionTranscript.Change) -> Void)?

    /// What the transcript needs next from the runner, for `SessionPieceLoader`.
    @ObservationIgnored var wants = SessionWants() {
        didSet { if wants != oldValue { onWant?() } }
    }
    @ObservationIgnored var onWant: (() -> Void)?
    /// An image's bytes, or nil for one the runner no longer has.
    @ObservationIgnored var onImage: ((_ imageId: String, _ data: Data?) -> Void)?
    /// The runner refused a piece, as it does once it's sending the session again, so nothing more is
    /// asked for until it does.
    @ObservationIgnored private(set) var refusedPieces = false

    init(sessionId: String) {
        self.sessionId = sessionId
    }

    /// Starts again from what opening the session answered, since its content follows from the start.
    func begin(_ opened: OpenedSession) {
        summary = opened.session
        state = opened.session.status
        turnStartedAt = opened.session.turnStartedAt
        background = opened.session.background ?? []
        if opened.replay == "full" {
            info = SessionInfo(opened: opened)
            lastPosition = nil
            waiting = []
            for standing in opened.standing ?? [] { receiveStanding(standing.notification) }
            transcript = SessionTranscript(earlier: opened.earlier, openedTitle: opened.session.title)
            wants = SessionWants()
            onTranscriptChange?(.startedOver)
        } else if opened.acp != nil {
            // Opening a followed session in its line resumes after what the window has, and its
            // options are the line's answer.
            info.options = SessionOptions(acp: opened.acp)
        }
        refusedPieces = false
        isCaughtUp = false
    }

    func receive(_ notification: RunnerNotification) {
        switch notification {
        case .sessionEvent(let event):
            lastPosition = event.position
            learn(from: event)
            draw("session/event", params: event.params)
        case .sessionCaughtUp:
            isCaughtUp = true
            onTranscriptChange?(.caughtUp)
        case .sessionState(let change):
            state = change.status
            turnStartedAt = change.turnStartedAt
            canTakeOver = change.canTakeOver == true
            queued = change.queued ?? 0
            background = change.background ?? []
            if change.error != nil || change.stopReason != nil { turnError = change.error }
            if change.deleted == true { isGone = true }
        case .sessionOpened(let opened), .sessionReset(let opened):
            begin(opened)
        case let .sessionsChanged(changed, removed):
            if let mine = changed.first(where: { $0.sessionId == sessionId }) { summary = mine }
            if removed.contains(sessionId) { isGone = true }
        default:
            receivePersonRequest(notification)
        }
    }

    /// What came before the part the runner sent. It's drawn with its piece, and its position says
    /// nothing about how far this device has got.
    private func receiveStanding(_ notification: RunnerNotification) {
        switch notification {
        case .sessionEvent(let event): learn(from: event)
        case .permissionRequested(let request): waiting.append(.permission(request))
        case .formRequested(let request): waiting.append(.form(request))
        default: break
        }
    }

    /// Assigns `info` only when the event changes it, since a replay is thousands of events and
    /// each assignment would wake the views that read it.
    private func learn(from event: SessionEvent) {
        var updated = info
        updated.apply(event)
        if updated != info { info = updated }
    }

    private func receivePersonRequest(_ notification: RunnerNotification) {
        switch notification {
        case .permissionRequested(let request):
            lastPosition = request.position ?? lastPosition
            if !waiting.contains(where: { $0.id == request.permissionId }) { waiting.append(.permission(request)) }
            draw("permission/requested", request)
        case .permissionResolved(let resolution):
            lastPosition = resolution.position ?? lastPosition
            resolve(resolution)
            draw("permission/resolved", resolution)
        case .formRequested(let request):
            lastPosition = request.position ?? lastPosition
            if !waiting.contains(where: { $0.id == request.formId }) { waiting.append(.form(request)) }
            draw("form/requested", request)
        case .formResolved(let resolution):
            lastPosition = resolution.position ?? lastPosition
            let shown = waiting.contains { $0.id == resolution.formId }
            waiting.removeAll { $0.id == resolution.formId }
            if shown, isCaughtUp, answering.remove(resolution.formId) == nil, let device = resolution.answeredBy?.name {
                answeredElsewhere = "Answered on \(device)"
            }
            draw("form/resolved", resolution)
        default:
            break
        }
    }

    /// Before answering, so the answer's resolution isn't reported as another device's.
    func willAnswer(_ id: String) {
        answering.insert(id)
    }

    /// The answer failed, so the request stays in the bar.
    func answerFailed(_ id: String) {
        answering.remove(id)
    }

    /// A change the line accepted. The Claude adapter sends no `config_option_update` for a model
    /// or effort it changed on request, so the follower applies the change itself.
    func changed(_ change: OptionChange) {
        info.options = info.options.applying([change])
    }

    /// A prompt failed, such as because the line needs a login.
    func promptFailed(_ error: ProtocolError) {
        turnError = error
    }

    func loginSucceeded() {
        if turnError?.code == ProtocolError.loginRequired { turnError = nil }
    }

    private func resolve(_ resolution: PermissionResolution) {
        guard case .permission(let shown) = waiting.first(where: { $0.id == resolution.permissionId }) else { return }
        waiting.removeAll { $0.id == resolution.permissionId }
        // A request cancelled with its turn, or answered here, just leaves the bar.
        guard isCaughtUp, answering.remove(resolution.permissionId) == nil, let device = resolution.answeredBy?.name else { return }
        let optionId = resolution.outcome?["optionId"]
        let option = shown.request["options"].flatMap { options -> String? in
            guard case .array(let options) = options else { return nil }
            for option in options where option["optionId"] == optionId {
                if case .string(let name) = option["name"] { return name }
            }
            return nil
        }
        answeredElsewhere = ["Answered on \(device)", option].compactMap(\.self).joined(separator: ": ")
    }

    private func draw(_ method: String, _ params: some Encodable) {
        guard let params = try? JSONValue(encoding: params) else { return }
        draw(method, params: params)
    }

    private func draw(_ method: String, params: JSONValue) {
        let event = JSONValue.object(["method": .string(method), "params": params])
        transcript.append(event)
        onTranscriptChange?(.appended(event))
    }
}

/// What `SessionPieceLoader` fetched.
extension SessionFollower {
    func receive(_ piece: SessionPiece, for place: SessionTranscript.Place) {
        let change = transcript.prepend(piece, before: place)
        // A piece already on its way can hold what a person jumped to, and the runner, asked for what's
        // before that piece, would say there's no such message.
        if let jump = wants.jump, transcript.reaches(jump) { wants.jump = nil }
        onTranscriptChange?(change)
    }

    func receiveJump(_ piece: SessionPiece) {
        wants.jump = nil
        onTranscriptChange?(transcript.jump(to: piece))
    }

    /// The runner has no such message before what this device has.
    func jumpFailed() {
        wants.jump = nil
        onTranscriptChange?(.jumpFailed)
    }

    func piecesRefused() {
        refusedPieces = true
        if wants.jump != nil { jumpFailed() }
    }

    func receiveImage(_ imageId: String, _ data: Data?) {
        wants.images.removeAll { $0 == imageId }
        onImage?(imageId, data)
    }

    /// Goes back to the session's end alone, for a page drawn from the start.
    func leaveJump() {
        transcript.leaveJump()
    }
}

extension JSONValue {
    /// A value of one of the protocol's types, as JSON, to pass along as the runner sent it.
    init(encoding value: some Encodable) throws {
        self = try JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode(value))
    }
}
