#pragma once

#include <QJsonObject>
#include <QList>
#include <QString>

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

    QString lineId;
    QString name;
    State state = State::Unknown;
    Harness harness;
    Login login = Login::Unknown;

    [[nodiscard]] static std::optional<Line> read(const QJsonObject& json);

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
