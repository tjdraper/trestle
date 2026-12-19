#pragma once

#include <QCoro/QCoroTask>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// The runner as a systemd user service that starts at login, which `trestle runner install` sets up
// (§4 of the plan).
class LocalRunnerService : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(LocalRunnerService::State state READ state NOTIFY changed)
    Q_PROPERTY(bool isInstalling READ isInstalling NOTIFY changed)
    Q_PROPERTY(QString summary READ summary NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    enum class State : quint8 {
        Checking,
        // Not set up to run at login.
        Off,
        // Set up, but not running, such as after it was stopped by hand.
        Stopped,
        On,
        // The user has no systemd to run it.
        NoSystemd,
        // The `trestle` command isn't beside the app or on the PATH.
        MissingCommand,
    };
    Q_ENUM(State)

    // Tests pass stand-ins for both. An empty path is a missing program.
    struct Programs {
        QString systemctl;
        QString trestle;

        [[nodiscard]] static Programs find();
    };

    explicit LocalRunnerService(Programs programs, QObject* parent = nullptr);

    // systemd doesn't announce the change to the app, so this is called when it may have happened,
    // such as when a person comes back to the window.
    Q_INVOKABLE void refresh();
    QCoro::Task<> check();
    // Sets the runner up at login and starts it. Never on its own: a person turns it on.
    Q_INVOKABLE void install();

    [[nodiscard]] State state() const { return m_state; }
    [[nodiscard]] bool isInstalling() const { return m_isInstalling; }
    [[nodiscard]] QString summary() const;
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void changed();
    // A person's install went through, so the runner's socket is about to answer.
    void installed();

private:
    QCoro::Task<> runInstall();

    Programs m_programs;
    State m_state = State::Checking;
    QString m_failure;
    bool m_isInstalling = false;
};
