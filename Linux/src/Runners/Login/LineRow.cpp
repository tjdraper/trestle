#include "Runners/Login/LineRow.h"

#include <QCoreApplication>
#include <QStringList>

#include <utility>

namespace {

QString text(const char* source) {
    return QCoreApplication::translate("LineRow", source);
}

} // namespace

LineRow::LineRow(Line line, bool isUpdating, QString updateFailure)
    : m_line(std::move(line)), m_isUpdating(isUpdating), m_updateFailure(std::move(updateFailure)) {}

QString LineRow::summary() const {
    const Line::Harness& harness = m_line.harness;
    switch (m_line.state) {
    case Line::State::Starting:
        return text("Starting…");
    case Line::State::Restarting:
        return text("Restarting after a crash…");
    case Line::State::Crashed:
        return text("Crashed, and keeps crashing");
    case Line::State::HarnessMissing:
        // The runner searches the login shell's PATH, which a terminal running another shell may
        // not share, so the harness may well be installed.
        if (harness.loginShellFailed) {
            return text("Couldn’t read the login shell’s PATH. On a Mac, look for a prompt asking to allow Trestle access.");
        }
        if (!harness.loginShell.isEmpty()) {
            return text("Its harness wasn’t found on the PATH %1 sets up at login").arg(harness.loginShell);
        }
        return text("Its harness wasn’t found on this runner");
    case Line::State::HarnessTooOld:
        return text("Needs version %1 or later, and has %2")
            .arg(harness.minimum.isEmpty() ? QStringLiteral("?") : harness.minimum,
                 harness.version.isEmpty() ? text("an older one") : harness.version);
    case Line::State::Running:
    case Line::State::Unknown:
        break;
    }
    QStringList parts;
    if (!harness.version.isEmpty()) {
        parts.append(text("Version %1").arg(harness.version));
    }
    switch (m_line.login) {
    case Line::Login::Authenticated:
        parts.append(text("Logged in"));
        break;
    case Line::Login::Unauthenticated:
        parts.append(text("Not logged in"));
        break;
    case Line::Login::NotRequired:
        parts.append(text("No login needed"));
        break;
    case Line::Login::Unknown:
        parts.append(text("Login not checked yet"));
        break;
    }
    return parts.join(QStringLiteral(" · "));
}

bool LineRow::needsLogin() const {
    return isRunning() && (m_line.login == Line::Login::Unauthenticated || m_line.login == Line::Login::Unknown);
}

bool LineRow::needsAttention() const {
    return needsLogin() || isCrashed() || isHarnessMissing() || isHarnessTooOld();
}

bool LineRow::canUpdateHarness() const {
    return m_line.harness.updatable && (!m_line.harness.latest.isEmpty() || isHarnessTooOld());
}

QString LineRow::updateText() const {
    if (m_line.harness.latest.isEmpty()) {
        return m_isUpdating ? text("Updating…") : QString();
    }
    return (m_isUpdating ? text("Updating to %1…") : text("Update available: %1")).arg(m_line.harness.latest);
}
