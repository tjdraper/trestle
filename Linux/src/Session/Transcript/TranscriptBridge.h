#pragma once

#include "Protocol/SessionLink.h"
#include "Session/Files/SessionFiles.h"
#include "Session/SessionSettings.h"
#include "Session/Transcript/TranscriptImages.h"
#include "Session/Transcript/TranscriptUpdates.h"
#include "SessionLinks/LinkedSessionCards.h"

#include <QCoro/QCoroTask>
#include <QElapsedTimer>
#include <QJsonObject>
#include <QObject>
#include <QPointer>
#include <QTimer>
#include <QVariantMap>
#include <QtQmlIntegration>

// The app's side of the transcript's bridge (`Transcript/README.md`): it sends the session's
// notifications to the page as they arrive, and acts on what the page posts back. Nothing that answers
// a permission request or a form crosses it (§10 of the plan).
class TranscriptBridge : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A session's tab has one")

    // The page's item, kept here so it outlasts the view that shows it, or null before a view has
    // given it one.
    Q_PROPERTY(QObject* page READ page NOTIFY pageChanged)
    Q_PROPERTY(bool isWaiting READ isWaiting NOTIFY waitingChanged)
    // Whether the end of the session is in view, for the button that jumps to it.
    Q_PROPERTY(bool isAtEnd READ isAtEnd NOTIFY atEndChanged)

public:
    TranscriptBridge(SessionFollower& follower, SessionFiles& files, SessionSettings& settings, RunnersStore& runners,
                     QObject* parent = nullptr);

    [[nodiscard]] QObject* page() const { return m_page; }
    // `wasReady` is whether it said so before this had it, as one loaded ahead has.
    Q_INVOKABLE void takePage(QObject* page, bool wasReady);
    // Its process ended, so it starts over.
    Q_INVOKABLE void pageEnded();
    // A message the page posted, as JSON.
    Q_INVOKABLE void receive(const QString& message);

    // The theme's roles, by name, and the window's width, sent again whenever they change.
    Q_INVOKABLE void setAppearance(bool dark, const QVariantMap& colors, const QString& width);
    // `end`, `top`, `pageUp`, or `pageDown`.
    Q_INVOKABLE void scroll(const QString& destination);

    [[nodiscard]] bool isWaiting() const { return m_updates.isWaiting(); }
    [[nodiscard]] bool isAtEnd() const { return m_isAtEnd; }

signals:
    void pageChanged();
    void waitingChanged();
    void atEndChanged();
    // For the page's item to run.
    void scriptReady(const QString& script);
    // The page has to load again.
    void reloadNeeded();
    void sessionLinkOpened(const SessionLink& link);
    // A person clicked a path, at that point in the page. The file is read only once they choose what
    // to do with it.
    void fileMenuRequested(const QString& path, double x, double y);

private:
    void send(const QJsonObject& message);
    void becomeReady();
    // Names the session's runner to the page, again when it's only known once its link is there.
    void sendRunner();
    void openLink(const QString& link);
    QCoro::Task<> loadImage(QString requestId, QString url);
    QCoro::Task<> loadRunnerImage(QString requestId, QString path);

    SessionFollower& m_follower;
    SessionFiles& m_files;
    SessionSettings& m_settings;
    TranscriptUpdates m_updates;
    TranscriptImages m_images;
    LinkedSessionCards m_cards;
    QPointer<QObject> m_page;
    bool m_isReady = false;
    bool m_isAtEnd = true;
    QJsonObject m_appearance;
    QString m_runnerName;
    // A page that never says it's ready, such as when its process ended before anything could hear of
    // it, would leave the tab blank.
    QTimer m_readyWait;
};
