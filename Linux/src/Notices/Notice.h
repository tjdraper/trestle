#pragma once

#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// One of a notice's buttons.
class NoticeAction {
    Q_GADGET
    QML_VALUE_TYPE(noticeAction)

    Q_PROPERTY(QString title READ title)
    Q_PROPERTY(QString runnerId MEMBER runnerId)

public:
    enum class Kind : quint8 {
        InstallAppUpdate,
        CheckForAppUpdates,
        DismissRunnerFailure,
        TurnOnRunner,
        OpenSettings,
        // Opens the runner's page in Settings, where its forms outside any session are answered.
        AnswerForms,
        Reconnect,
        RecheckLines,
        UpdateHarness,
        LogIn,
        DismissPairingFailures,
        ShowSandboxFix,
        AddToLauncher,
        DeclineLauncher,
    };

    Kind kind = Kind::OpenSettings;
    QString runnerId;
    QString lineId;

    [[nodiscard]] QString title() const;

    bool operator==(const NoticeAction&) const = default;
};

// Something wrong with a runner or the app that would otherwise go unseen, or something the app offers
// once, with what a person can do about it.
class Notice {
    Q_GADGET
    QML_VALUE_TYPE(notice)

    Q_PROPERTY(QString noticeId MEMBER noticeId)
    Q_PROPERTY(QString symbol MEMBER symbol)
    Q_PROPERTY(QString title MEMBER title)
    Q_PROPERTY(QString detail MEMBER detail)
    Q_PROPERTY(QList<NoticeAction> actions MEMBER actions)
    Q_PROPERTY(bool isBusy MEMBER isBusy)

public:
    // Stable while the problem lasts, so the notice keeps its place in the list.
    QString noticeId;
    // A `SymbolIcon` name.
    QString symbol;
    QString title;
    QString detail;
    QList<NoticeAction> actions;
    // Something it started is under way, such as an update.
    bool isBusy = false;

    bool operator==(const Notice&) const = default;
};
