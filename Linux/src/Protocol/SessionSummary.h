#pragma once

#include <QDateTime>
#include <QJsonObject>
#include <QList>
#include <QString>

#include <optional>

// A session's state (spec §9). A value this client doesn't know reads as Unknown.
enum class SessionState : quint8 { Closed, Idle, Running, WaitingOnPerson, HeldByTerminal, Unknown };

// Something an agent started that goes on after its turn and will wake it (spec §9, States).
struct BackgroundWork {
    QString name;
    // The harness's own, such as `shell`, and `turn` while the agent works on a turn it started itself.
    QString taskType;

    [[nodiscard]] bool isOwnTurn() const { return taskType == u"turn"; }
    [[nodiscard]] static QList<BackgroundWork> readList(const QJsonValue& value);

    bool operator==(const BackgroundWork&) const = default;
};

[[nodiscard]] SessionState readSessionState(const QJsonValue& value);

// A session as lists show it, from `sessions/list`, `sessions/changed`, and search (spec §8).
struct SessionSummary {
    QString sessionId;
    QString lineId;
    QString projectId;
    QString cwd;
    // The harness's title, or empty before the harness gives it one.
    QString title;
    QDateTime updatedAt;
    SessionState state = SessionState::Unknown;
    // When the turn under way started, by the runner's clock.
    QDateTime turnStartedAt;
    QList<BackgroundWork> background;
    // How its last turn ended, when it has ended one since the runner opened it.
    QString stopReason;
    // The code its last turn failed with instead, when it did.
    std::optional<int> errorCode;
    bool pinned = false;
    // Its last turn ended after a person last read it, or a person marked it unread.
    bool unread = false;
    // A person archived it, and nothing has happened in it since.
    bool archived = false;
    // Where an imported session came from, for a person, such as Amp, or empty for a line's session.
    QString importedFrom;

    [[nodiscard]] static std::optional<SessionSummary> read(const QJsonObject& json);

    bool operator==(const SessionSummary&) const = default;
};

// A folder on a runner where sessions run (spec §7).
struct Project {
    // Whether the runner can list the folder. A value this client doesn't know reads as readable.
    enum class Access : quint8 {
        Readable,
        // The runner lacks permission.
        Denied,
        // Listing hasn't finished, which on a Mac means a privacy prompt nobody has answered.
        Waiting,
    };

    QString projectId;
    QString path;
    QString name;
    QDateTime updatedAt;
    // One of the runner's favorites, which `projects/list` gives first, in their order.
    bool favorite = false;
    Access access = Access::Readable;

    [[nodiscard]] static std::optional<Project> read(const QJsonObject& json);
    // The `projects` of an answer or a notification, without any that can't be read.
    [[nodiscard]] static QList<Project> readList(const QJsonObject& json);

    bool operator==(const Project&) const = default;
};

// One session that matched a search, at its best matching message (spec §8).
struct SearchHit {
    struct Part {
        QString text;
        bool match = false;

        bool operator==(const Part&) const = default;
    };

    SessionSummary session;
    // ACP's ID of the matching message, to open the session at, or empty when the line gave it none.
    QString messageId;
    QList<Part> snippet;

    [[nodiscard]] static std::optional<SearchHit> read(const QJsonObject& json);
};

// The answer to `sessions/search`.
struct SearchPage {
    QList<SearchHit> hits;
    // True while the runner is still reading sessions into its index, so one that changed a moment
    // ago may be missing.
    bool indexing = false;

    [[nodiscard]] static SearchPage read(const QJsonObject& json);
};

// What `sessions/search` narrows by. An empty field isn't sent.
struct SessionFilter {
    QString projectId;
    QString lineId;
    // The earliest `updatedAt`, inclusive, and the latest, exclusive.
    QDateTime since;
    QDateTime until;

    [[nodiscard]] QJsonObject params() const;
};
