import Foundation
import TrestleKit

/// What's wrong with one runner: reaching it, forms its lines ask outside any session, its lines
/// and their harnesses, the folders its sessions can't open, and pairing attempts that failed there.
struct RunnerNotices {
    let link: RunnerLink
    /// The latest failed pairing attempt the person already dismissed.
    let dismissedPairingFailure: Date?
    let now: Date

    var all: [Notice] {
        switch link.status {
        case .connecting:
            []
        case .unreachable:
            [unreachable]
        case .refused(let reason):
            [Notice(
                id: "\(link.id)/refused", symbol: "exclamationmark.lock", title: "\(link.name) needs pairing again",
                detail: reason, actions: [.openSettings]
            )]
        case .incompatible(let runnerIsNewer):
            [Notice(
                id: "\(link.id)/incompatible", symbol: "exclamationmark.octagon",
                title: runnerIsNewer ? "Trestle needs updating" : "\(link.name)’s runner needs updating",
                detail: link.incompatibilityText(runnerIsNewer: runnerIsNewer),
                actions: runnerIsNewer ? [.checkForAppUpdates] : []
            )]
        case .connected:
            formNotices + link.lines.flatMap(lineNotices) + folderNotices + pairingNotices
        }
    }

    private var unreachable: Notice {
        Notice(
            id: "\(link.id)/unreachable", symbol: "bolt.horizontal.circle",
            title: link.isLocal ? "This Mac’s runner isn’t running" : "\(link.name) isn’t answering",
            detail: "Trestle keeps trying, and connects once it’s back.",
            actions: [.reconnect(link)]
        )
    }

    private var formNotices: [Notice] {
        link.lineForms.forms.map { form in
            let lineName = link.lines.first { $0.lineId == form.lineId }?.name ?? "An agent"
            return Notice(
                id: "\(link.id)/form/\(form.formId)", symbol: "questionmark.bubble", title: "\(lineName) on \(link.name) needs you",
                detail: "It asks outside any session, such as for an MCP server’s login.", actions: [.answerForms(link)]
            )
        }
    }

    private func lineNotices(_ line: Line) -> [Notice] {
        let id = "\(link.id)/\(line.lineId)"
        var notices: [Notice] = []
        switch line.status {
        case .harnessMissing where line.harness?.loginShellFailed == true:
            notices.append(Notice(
                id: "\(id)/prompt", symbol: "hand.raised",
                title: "\(link.name)’s runner is waiting on a macOS prompt",
                detail: "Until someone answers it, such as for access to iCloud Drive or other folders, the runner can’t "
                    + "read the PATH its login shell sets up, so it can’t find \(line.name). Look for the prompt on "
                    + "\(link.name), or allow Trestle in System Settings under Privacy & Security.",
                actions: link.isLocal ? [.openPrivacySettings, .recheckLines(link)] : [.recheckLines(link)]
            ))
        case .harnessMissing:
            notices.append(Notice(
                id: "\(id)/missing", symbol: "questionmark.app", title: "\(line.name) isn’t on \(link.name)",
                detail: line.summary, actions: [.recheckLines(link)]
            ))
        case .harnessTooOld:
            notices.append(harnessUpdate(line, id: "\(id)/tooOld", title: "\(line.name) on \(link.name) is too old"))
        case .crashed:
            notices.append(Notice(
                id: "\(id)/crashed", symbol: "exclamationmark.triangle", title: "\(line.name) on \(link.name) keeps crashing",
                detail: "The runner stopped restarting it. Restarting the runner starts it again."
            ))
        case .running:
            if line.login?.status == .unauthenticated {
                notices.append(Notice(
                    id: "\(id)/login", symbol: "person.crop.circle.badge.exclamationmark",
                    title: "\(line.name) on \(link.name) isn’t logged in",
                    detail: "Sessions there can’t start until someone logs in.", actions: [.logIn(link, line)]
                ))
            }
            if let latest = line.harness?.latest {
                notices.append(harnessUpdate(line, id: "\(id)/update", title: "\(line.name) \(latest) is available on \(link.name)"))
            }
            notices += quotaNotices(line, id: id)
        case .starting, .restarting, .unknown:
            break
        }
        return notices
    }

    private func harnessUpdate(_ line: Line, id: String, title: String) -> Notice {
        let updates = link.harnessUpdates
        let detail = if updates.isRunning(line) {
            "Updating…"
        } else if let failure = updates.failure(line) {
            failure
        } else if line.status == .harnessTooOld {
            line.summary
        } else {
            "\(link.name) has \(line.harness?.version ?? "an older version"). Updating runs \(line.name)’s own updater there."
        }
        return Notice(
            id: id, symbol: "arrow.down.circle", title: title, detail: detail,
            actions: line.harness?.updatable == true ? [.updateHarness(link, line)] : [],
            isBusy: updates.isRunning(line)
        )
    }

    /// Each limit the harness reached, until it resets. The line reports a limit again only when
    /// something changes, so one whose reset time passed is left out here.
    private func quotaNotices(_ line: Line, id: String) -> [Notice] {
        (line.quota?.pools ?? []).filter(\.isExhausted).compactMap { pool in
            let exceeded = pool.meters.filter(\.isExceeded)
            let resets = exceeded.compactMap(\.resetsAt).max()
            if let resets, resets <= now { return nil }
            let limit = exceeded.first?.label ?? pool.label ?? "usage limit"
            let detail = resets.map { "Sessions there can’t continue until it resets \(Self.when($0, from: now))." }
                ?? "Sessions there can’t continue until it resets."
            return Notice(
                id: "\(id)/quota/\(pool.poolId)", symbol: "gauge.with.dots.needle.100percent",
                title: "\(line.name) on \(link.name) reached its \(limit.lowercasedFirstWord)", detail: detail
            )
        }
    }

    private var folderNotices: [Notice] {
        let projects = link.sessions.projects
        var notices: [Notice] = []
        let waiting = projects.filter { $0.folderAccess == .waiting }
        if !waiting.isEmpty {
            notices.append(Notice(
                id: "\(link.id)/folders/waiting", symbol: "hand.raised",
                title: "macOS is asking on \(link.name) whether Trestle can open a folder",
                detail: "Sessions in \(Self.names(waiting)) wait until someone answers the prompt on \(link.name).",
                actions: link.isLocal ? [.openPrivacySettings] : []
            ))
        }
        let denied = projects.filter { $0.folderAccess == .denied }
        if !denied.isEmpty {
            notices.append(Notice(
                id: "\(link.id)/folders/denied", symbol: "folder.badge.minus",
                title: "Sessions on \(link.name) can’t use \(denied.count == 1 ? denied[0].name : "\(denied.count) projects")",
                detail: "macOS doesn’t let Trestle open \(Self.names(denied)). Allow it in System Settings under "
                    + "Privacy & Security, in Files and Folders or Full Disk Access.",
                actions: link.isLocal ? [.openPrivacySettings] : []
            ))
        }
        return notices
    }

    private var pairingNotices: [Notice] {
        // The runner doesn't say when its last failure ages out of the day it counts.
        guard let failures = link.runnerStatus?.pairingFailures, now.timeIntervalSince(failures.latest) < 24 * 60 * 60,
              dismissedPairingFailure.map({ $0 < failures.latest }) ?? true
        else { return [] }
        let attempts = failures.count == 1 ? "A pairing attempt" : "\(failures.count) pairing attempts"
        return [Notice(
            id: "\(link.id)/pairing", symbol: "exclamationmark.shield",
            title: "\(attempts) on \(link.name) failed",
            detail: "In the last day, the latest \(Self.when(failures.latest, from: now)). A pairing code works once, for "
                + "about 5 minutes, so an old code tried again fails. If it wasn’t you, check the devices paired with \(link.name).",
            actions: [.openSettings, .dismissPairingFailures(link, failures)]
        )]
    }

    private static func names(_ projects: [Project]) -> String {
        let shown = projects.prefix(3).map(\.name)
        let rest = projects.count - shown.count
        return (rest > 0 ? shown + ["\(rest) more"] : shown).formatted(.list(type: .and))
    }

    private static func when(_ date: Date, from now: Date) -> String {
        let time = date.formatted(date: .omitted, time: .shortened)
        if Calendar.current.isDate(date, inSameDayAs: now) { return "at \(time)" }
        return "on \(date.formatted(.dateTime.weekday(.wide))) at \(time)"
    }
}

private extension String {
    /// "Weekly limit" reads as "weekly limit" mid-sentence.
    var lowercasedFirstWord: String {
        guard let first else { return self }
        return first.lowercased() + dropFirst()
    }
}
