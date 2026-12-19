#include "Theme/HyprlandRounding.h"

#include <QJsonDocument>
#include <QJsonObject>
#include <QStandardPaths>
#include <QTimer>

namespace {
constexpr int queryTimeoutMilliseconds = 1000;
}

HyprlandRounding::HyprlandRounding(QObject* parent) : QObject(parent) {
    const QString signature = qEnvironmentVariable("HYPRLAND_INSTANCE_SIGNATURE");
    if (signature.isEmpty()) {
        return;
    }
    m_hyprctl = QStandardPaths::findExecutable(QStringLiteral("hyprctl"));
    if (m_hyprctl.isEmpty()) {
        return;
    }
    connect(&m_query, &QProcess::finished, this, &HyprlandRounding::finished);

    // Hyprland's event socket says when the config reloads, which is when rounding can change.
    connect(&m_events, &QLocalSocket::readyRead, this, [this] {
        bool reloaded = false;
        while (m_events.canReadLine()) {
            reloaded = m_events.readLine().startsWith("configreloaded>>") || reloaded;
        }
        if (reloaded) {
            refresh();
        }
    });
    m_events.connectToServer(qEnvironmentVariable("XDG_RUNTIME_DIR") + QStringLiteral("/hypr/") + signature +
                             QStringLiteral("/.socket2.sock"));
    refresh();
}

void HyprlandRounding::refresh() {
    if (m_hyprctl.isEmpty() || m_query.state() != QProcess::NotRunning) {
        return;
    }
    m_query.start(m_hyprctl, {QStringLiteral("-j"), QStringLiteral("getoption"), QStringLiteral("decoration:rounding")});
    QTimer::singleShot(queryTimeoutMilliseconds, &m_query, &QProcess::kill);
}

void HyprlandRounding::finished() {
    if (m_query.exitStatus() != QProcess::NormalExit || m_query.exitCode() != 0) {
        return;
    }
    const QJsonValue value = QJsonDocument::fromJson(m_query.readAllStandardOutput()).object().value(QStringLiteral("int"));
    const int radius = value.toInt(-1);
    if (radius >= 0 && radius != m_radius) {
        m_radius = radius;
        emit changed();
    }
}
