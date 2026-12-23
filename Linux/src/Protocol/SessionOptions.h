#pragma once

#include <QHash>
#include <QJsonObject>
#include <QList>
#include <QString>
#include <QStringList>

#include <optional>

// One value a mode or a config option can take.
struct OptionChoice {
    QString value;
    QString name;
    QString description;

    bool operator==(const OptionChoice&) const = default;
};

// ACP's `SessionModeState`: the modes a line offers a session, and the one it's in.
struct SessionModes {
    QString current;
    QList<OptionChoice> available;

    bool operator==(const SessionModes&) const = default;
};

// ACP's `SessionConfigOption` of type `select`, such as the Claude adapter's model and effort.
// Grouped choices come flattened, in order.
struct ConfigOption {
    QString id;
    QString name;
    // ACP's category, such as `mode`, `model`, or `thought_level`.
    QString category;
    QString current;
    QList<OptionChoice> choices;

    // None for an option of a type this client can't show.
    [[nodiscard]] static std::optional<ConfigOption> read(const QJsonObject& json);

    bool operator==(const ConfigOption&) const = default;
};

// A change to a session's mode or one of its config options that a person chose.
struct OptionChange {
    // Empty for ACP's own modes, which a line uses when it offers no config option for them.
    QString configId;
    QString value;
    // The person confirmed it, since it lowers oversight (spec §5).
    bool byPerson = false;
    // Taken from the session a new one was opened from, rather than chosen for this one.
    bool isInherited = false;

    // Holds a change in place of an earlier one of the same option, keeping the model before what
    // depends on it.
    static void hold(QList<OptionChange>& held, const OptionChange& change);

    bool operator==(const OptionChange&) const = default;
};

struct Oversight;

// A session's modes and config options, from ACP's answer to opening it, which `session/open` passes
// through as `acp`, and from a line's `offered`.
struct SessionOptions {
    std::optional<SessionModes> modes;
    QList<ConfigOption> configOptions;

    // What it can of ACP's answer, leaving out any option it doesn't understand.
    [[nodiscard]] static SessionOptions read(const QJsonObject& acp);
    [[nodiscard]] static QList<ConfigOption> readConfigOptions(const QJsonValue& value);

    // The config option in `category`, or null.
    [[nodiscard]] const ConfigOption* option(const QString& category) const;
    // As they'll be once the changes apply.
    [[nodiscard]] SessionOptions applying(const QList<OptionChange>& changes) const;
    [[nodiscard]] bool isEmpty() const { return !modes && configOptions.isEmpty(); }

    // The changes that give a new session this one's model, effort, and mode. The model comes first,
    // since the efforts there are to choose from depend on it.
    [[nodiscard]] QList<OptionChange> inheritedChanges() const;
    // With the other's model and effort, whose efforts are its own model's.
    [[nodiscard]] SessionOptions takingModelAndEffort(const SessionOptions& other) const;
    // Whether to make a change to a session with these options. A person confirms lowering a session's
    // oversight for that session alone, so one opened from it starts without that.
    [[nodiscard]] bool takes(const OptionChange& change, const Oversight& oversight) const;
    [[nodiscard]] bool has(const OptionChange& change) const { return currentFor(change) == change.value; }
    [[nodiscard]] bool isModel(const OptionChange& change) const;

    bool operator==(const SessionOptions&) const = default;

private:
    // The value of what the change changes, or empty when these don't have it.
    [[nodiscard]] QString currentFor(const OptionChange& change) const;
};

// A slash command a session offers, from ACP's `available_commands_update`.
struct SessionCommand {
    QString name;
    QString description;
    // What to type after it, or empty.
    QString hint;

    [[nodiscard]] static QList<SessionCommand> readList(const QJsonValue& value);

    bool operator==(const SessionCommand&) const = default;
};

// How full a session's context window is, from ACP's `usage_update`.
struct ContextUsage {
    struct Cost {
        double amount = 0;
        QString currency;

        bool operator==(const Cost&) const = default;
    };

    qint64 used = 0;
    qint64 size = 0;
    std::optional<Cost> cost;

    [[nodiscard]] static std::optional<ContextUsage> read(const QJsonObject& json);

    bool operator==(const ContextUsage&) const = default;
};

// The manifest's order of a line's modes and of each config option that changes oversight, from most
// oversight to least (spec §5). The runner refuses a change down this order without a person, so the
// app asks first.
struct Oversight {
    QStringList modes;
    QHash<QString, QStringList> configOptions;

    [[nodiscard]] static Oversight read(const QJsonObject& json);

    // Whether the change lowers oversight from `current`. An option the manifest doesn't name never
    // does.
    [[nodiscard]] bool isLoweredBy(const OptionChange& change, const QString& current) const;

    bool operator==(const Oversight&) const = default;
};
