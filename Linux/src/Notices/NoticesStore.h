#pragma once

#include "Notices/AppNotices.h"
#include "Notices/Notice.h"
#include "Runners/RunnerLink.h"

#include <QDateTime>
#include <QHash>
#include <QList>
#include <QObject>
#include <QSettings>
#include <QString>
#include <QTimer>
#include <QtQmlIntegration>

#include <functional>

class LauncherEntry;
class LocalRunnerService;
class RunnerLeftBehind;
class RunnersStore;

// The notices across every runner and the app, the latest first, for the notices button in each
// window's tab bar. A single session's news, such as a permission request, belongs to the dashboard
// and the tabs instead.
class NoticesStore : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(QList<Notice> notices READ notices NOTIFY changed)

public:
    // What the window a notice's button was pressed in shows next.
    enum class Shows : quint8 { Nothing, UpdateSheet, LoginSheet, Settings, SandboxSheet };
    Q_ENUM(Shows)

    using Clock = std::function<QDateTime()>;

    // `appUpdatesItself` leaves out the buttons that check for an update, which a copy installed by a
    // package manager can't do. Tests pass their own clock.
    NoticesStore(RunnersStore& runners, LocalRunnerService& service, RunnerLeftBehind& leftBehind, LauncherEntry& launcher,
                 QSettings& settings, bool appUpdatesItself, Clock clock = &QDateTime::currentDateTimeUtc, QObject* parent = nullptr);

    [[nodiscard]] QList<Notice> notices() const { return m_notices; }
    void setAppUpdate(const AppUpdate& update);
    void setSandboxPartial(bool isPartial);

    // Does what a notice's button offers, or what it can of it, and says what the window shows.
    Q_INVOKABLE NoticesStore::Shows perform(const NoticeAction& action);
    [[nodiscard]] Q_INVOKABLE RunnerLink* link(const QString& runnerId) const;

    // Gathers the notices now, rather than once the event loop next turns.
    void refresh();

signals:
    void changed();

private:
    void follow();
    void refreshSoon();
    void dismissPairingFailures(const RunnerLink& link);

    RunnersStore& m_runners;
    LocalRunnerService& m_service;
    RunnerLeftBehind& m_leftBehind;
    LauncherEntry& m_launcher;
    QSettings& m_settings;
    bool m_appUpdatesItself;
    Clock m_clock;
    AppUpdate m_appUpdate;
    bool m_isSandboxPartial = false;
    QHash<QString, QDateTime> m_dismissedPairingFailures;
    // When each notice first showed, for ordering, kept only while it shows.
    QHash<QString, QDateTime> m_firstSeen;
    QList<Notice> m_notices;
    // Limits pass their reset time, and failed pairing attempts age out, without the runner saying so.
    QTimer m_everyMinute;
    bool m_isRefreshing = false;
};
