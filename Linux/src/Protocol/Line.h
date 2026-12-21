#pragma once

#include "Protocol/SessionOptions.h"

#include <QDateTime>
#include <QJsonObject>
#include <QList>
#include <QString>
#include <QStringList>

#include <optional>

// One of a runner's lines, from `lines/list` and `line/changed` (spec §6).
struct Line {
    enum class State : quint8 { Starting, Running, Restarting, Crashed, HarnessMissing, HarnessTooOld, Unknown };
    // ACP's authentication status. A value this client doesn't know reads as Unknown.
    enum class Login : quint8 { Authenticated, Unauthenticated, NotRequired, Unknown };

    struct Harness {
        QString version;
        QString minimum;
        // While the harness is missing, the login shell whose PATH the runner searched, such as zsh.
        QString loginShell;
        // While the harness is missing, whether that shell couldn't be read.
        bool loginShellFailed = false;
        // The harness's newest release, when it's newer than `version`.
        QString latest;
        // Whether `line/harness/update` can run the harness's own updater on the runner.
        bool updatable = false;

        bool operator==(const Harness&) const = default;
    };

    // The line's usage limits, ACP's own passed through (spec §6). A state or status this client
    // doesn't know reads as neither exhausted nor exceeded, since a line may send a newer one.
    struct Quota {
        struct Meter {
            QString meterId;
            QString label;
            QDateTime resetsAt;
            QString status;

            [[nodiscard]] bool isExceeded() const { return status == u"exceeded"; }
            bool operator==(const Meter&) const = default;
        };
        struct Pool {
            QString poolId;
            QString label;
            QString state;
            QList<Meter> meters;

            [[nodiscard]] bool isExhausted() const { return state == u"exhausted"; }
            bool operator==(const Pool&) const = default;
        };

        QList<Pool> pools;

        [[nodiscard]] static Quota read(const QJsonObject& json);
        bool operator==(const Quota&) const = default;
    };

    QString lineId;
    QString name;
    State state = State::Unknown;
    Harness harness;
    Quota quota;
    Login login = Login::Unknown;
    // Signed in with a subscription, whose session cost the harness still works out at API prices,
    // which isn't what the subscription pays.
    bool isSubscription = false;
    // A person's prompt during a turn goes into it, which the harness reads at its next step, instead
    // of waiting for the turn to end (spec §9).
    bool canSteer = false;
    Oversight oversight;
    // Slash commands, without the `/`, that change settings, so a prompt starting with one needs a
    // person (spec §5).
    QStringList settingsCommands;
    // What the line last offered a session, for showing before one is open in it.
    SessionOptions offeredOptions;
    QList<SessionCommand> offeredCommands;

    [[nodiscard]] static std::optional<Line> read(const QJsonObject& json);

    // Whether the runner needs a person to send this prompt, by its first text.
    [[nodiscard]] bool needsPersonToSend(const QString& prompt) const;

    bool operator==(const Line&) const = default;
};

// What a line's login command asks, from `line/login/prompt` (spec §6).
struct LoginPrompt {
    QString loginId;
    QString text;
    // A link to offer to open in the browser, when the command printed one.
    QString url;
    bool expectsInput = false;

    [[nodiscard]] static std::optional<LoginPrompt> read(const QJsonObject& json);
};

// How a line's login ended, from `line/login/finished`.
struct LoginFinished {
    enum class Result : quint8 { Succeeded, Failed, Cancelled };

    QString loginId;
    Result result = Result::Failed;
    // The runner's words for a person, when it failed.
    QString message;

    [[nodiscard]] static std::optional<LoginFinished> read(const QJsonObject& json);
};
