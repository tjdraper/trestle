#pragma once

#include "Session/Bar/FormAnswers.h"
#include "Session/SessionFollower.h"
#include "Session/SessionSending.h"

#include <QCoro/QCoroTask>
#include <QHash>
#include <QObject>
#include <QStringList>
#include <QTimer>
#include <QtQmlIntegration>

// One way to answer a permission request. Its name is the agent's words.
class PermissionOption {
    Q_GADGET
    QML_VALUE_TYPE(permissionOption)

    Q_PROPERTY(QString optionId MEMBER id)
    Q_PROPERTY(QString name MEMBER name)
    // The one Return chooses, the first that allows.
    Q_PROPERTY(bool isDefault MEMBER isDefault)
    // The one Escape chooses, the first that rejects.
    Q_PROPERTY(bool isCancel MEMBER isCancel)

public:
    QString id;
    QString name;
    bool isDefault = false;
    bool isCancel = false;

    bool operator==(const PermissionOption&) const = default;
};

// What needs a person in a session (§10 of the plan): a terminal holding it, a login its line needs, and
// the permission requests and forms waiting, answered here and never in the transcript.
class SessionBar : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A session's tab has one")

    Q_PROPERTY(SessionBar::Shows shows READ shows NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)
    Q_PROPERTY(QString runnerName READ runnerName NOTIFY changed)
    Q_PROPERTY(QString lineName READ lineName NOTIFY changed)
    Q_PROPERTY(RunnerLink* link READ link NOTIFY changed)
    Q_PROPERTY(QString importedFrom READ importedFrom NOTIFY changed)
    Q_PROPERTY(bool canTakeOver READ canTakeOver NOTIFY changed)
    Q_PROPERTY(QString note READ note NOTIFY changed)

    // The request showing, among `count` waiting.
    Q_PROPERTY(int index READ index WRITE setIndex NOTIFY requestChanged)
    Q_PROPERTY(int count READ count NOTIFY requestChanged)
    // The agent's words for a permission request's tool call, with its kind.
    Q_PROPERTY(QString title READ title NOTIFY requestChanged)
    // The tool's input as the agent sent it, such as the command to run.
    Q_PROPERTY(QString input READ input NOTIFY requestChanged)
    Q_PROPERTY(QStringList paths READ paths NOTIFY requestChanged)
    Q_PROPERTY(QList<PermissionOption> options READ options NOTIFY requestChanged)
    // A form's own message, unless its questions already say it.
    Q_PROPERTY(QString message READ message NOTIFY requestChanged)
    Q_PROPERTY(FormAnswers* answers READ answers NOTIFY requestChanged)
    // A URL form's whole address, or empty when it isn't one to open.
    Q_PROPERTY(QString url READ url NOTIFY requestChanged)

public:
    enum class Shows : quint8 { Nothing, Terminal, Login, LoginNeeded, Permission, Form, UrlForm, AnsweredElsewhere, Imported };
    Q_ENUM(Shows)

    explicit SessionBar(SessionFollower& follower, QObject* parent = nullptr);

    [[nodiscard]] Shows shows() const;
    [[nodiscard]] QString failure() const { return m_failure; }
    [[nodiscard]] QString runnerName() const;
    [[nodiscard]] QString lineName() const;
    // Where an imported session came from, such as Amp, or empty for a line's.
    [[nodiscard]] QString importedFrom() const;
    [[nodiscard]] RunnerLink* link() const { return m_follower.link(); }
    [[nodiscard]] bool canTakeOver() const { return m_follower.canTakeOver(); }
    [[nodiscard]] QString note() const { return m_follower.answeredElsewhere(); }

    [[nodiscard]] int index() const { return m_index; }
    void setIndex(int index);
    [[nodiscard]] int count() const { return static_cast<int>(m_shown.size()); }
    [[nodiscard]] QString title() const;
    [[nodiscard]] QString input() const;
    [[nodiscard]] QStringList paths() const;
    [[nodiscard]] QList<PermissionOption> options() const;
    [[nodiscard]] QString message() const;
    [[nodiscard]] FormAnswers* answers();
    [[nodiscard]] QString url() const;

    // Only for a person's own click or key press in the bar (spec §5).
    Q_INVOKABLE void answerPermission(const QString& optionId);
    Q_INVOKABLE void submitForm();
    Q_INVOKABLE void skipForm();
    // Opens a URL form's page in the browser, and accepts the form.
    Q_INVOKABLE void openUrl();
    Q_INVOKABLE void takeOver();
    Q_INVOKABLE void logIn();

signals:
    void changed();
    void requestChanged();

private:
    void update();
    [[nodiscard]] const PersonRequest* request() const;
    [[nodiscard]] QJsonObject toolCall() const;
    // A login running for the session's line.
    [[nodiscard]] bool isLoggingIn() const;
    QCoro::Task<> act(SessionSending::Sent sending);
    QCoro::Task<> askToTakeOver();

    SessionFollower& m_follower;
    QPointer<RunnerLink> m_watched;
    QPointer<LineLogin> m_login;
    QList<PersonRequest> m_shown;
    int m_index = 0;
    QHash<QString, FormAnswers*> m_answers;
    QString m_failure;
    SessionState m_state = SessionState::Unknown;
    QTimer m_noteEnds;
};
