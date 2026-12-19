#pragma once

#include "Protocol/Line.h"

#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// One thing a login command said: its words, and a link to open when it gave one.
struct LoginStep {
    Q_GADGET
    QML_VALUE_TYPE(loginStep)
    Q_PROPERTY(QString text MEMBER text)
    Q_PROPERTY(QString url MEMBER url)

public:
    QString text;
    QString url;

    bool operator==(const LoginStep&) const = default;
};

// A line's login command running on a runner, as the person following it sees it (spec §6).
class LineLogin : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A runner link makes one for each login")

    Q_PROPERTY(QString title READ title CONSTANT)
    Q_PROPERTY(QList<LoginStep> steps READ steps NOTIFY changed)
    Q_PROPERTY(bool expectsInput READ expectsInput NOTIFY changed)
    Q_PROPERTY(LineLogin::State state READ state NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    enum class State : quint8 { Running, Succeeded, Failed, Cancelled };
    Q_ENUM(State)

    LineLogin(const QString& lineName, const QString& runnerName, QObject* parent = nullptr);

    // From the answer to `line/login/start`. What arrived before it counts from here, since the
    // runner may send the first prompt before the answer.
    void begin(const QString& loginId);
    void receive(const LoginPrompt& prompt);
    void finish(const LoginFinished& finished);
    // Input a person sent couldn't be passed on.
    void fail(const QString& failure);

    [[nodiscard]] QString loginId() const { return m_loginId; }
    [[nodiscard]] QString title() const { return m_title; }
    [[nodiscard]] QList<LoginStep> steps() const { return m_steps; }
    [[nodiscard]] bool expectsInput() const { return m_state == State::Running && m_expectsInput; }
    [[nodiscard]] State state() const { return m_state; }
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void changed();

private:
    QString m_title;
    QString m_loginId;
    QList<LoginPrompt> m_earlyPrompts;
    QList<LoginFinished> m_earlyEnds;
    QList<LoginStep> m_steps;
    QString m_failure;
    State m_state = State::Running;
    bool m_expectsInput = false;
};
