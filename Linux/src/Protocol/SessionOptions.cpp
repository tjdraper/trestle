#include "Protocol/SessionOptions.h"

#include "Protocol/JsonReading.h"

#include <QJsonArray>

#include <algorithm>

namespace {

const QString modelCategory = QStringLiteral("model");
const QString effortCategory = QStringLiteral("thought_level");
const QString modeCategory = QStringLiteral("mode");

std::optional<OptionChoice> readChoice(const QJsonObject& json, const QString& valueKey) {
    const QJsonValue value = json.value(valueKey);
    const QJsonValue name = json.value(u"name");
    if (!value.isString() || !name.isString()) {
        return std::nullopt;
    }
    return OptionChoice{.value = value.toString(), .name = name.toString(), .description = json.value(u"description").toString()};
}

// The runner's ranking: a value the order doesn't list ranks below them all, and a current value it
// doesn't know ranks first, so moving from it needs a person unless to the most oversight.
bool lowers(const QStringList& order, const QString& current, const QString& next) {
    const qsizetype listed = order.indexOf(next);
    const qsizetype rank = listed < 0 ? order.size() : listed;
    return rank > std::max<qsizetype>(order.indexOf(current), 0);
}

} // namespace

std::optional<ConfigOption> ConfigOption::read(const QJsonObject& json) {
    const QString valueKey = QStringLiteral("value");
    ConfigOption option{.id = json.value(u"id").toString(),
                        .name = json.value(u"name").toString(),
                        .category = json.value(u"category").toString(),
                        .current = json.value(u"currentValue").toString(),
                        .choices = {}};
    if (json.value(u"type").toString() != u"select" || option.id.isEmpty() || !json.value(u"currentValue").isString()) {
        return std::nullopt;
    }
    for (const auto& value : json.value(u"options").toArray()) {
        const QJsonObject entry = value.toObject();
        if (const auto choice = readChoice(entry, valueKey)) {
            option.choices.append(*choice);
            continue;
        }
        for (const auto& grouped : entry.value(u"options").toArray()) {
            if (const auto choice = readChoice(grouped.toObject(), valueKey)) {
                option.choices.append(*choice);
            }
        }
    }
    return option;
}

QList<ConfigOption> SessionOptions::readConfigOptions(const QJsonValue& value) {
    QList<ConfigOption> options;
    for (const auto& each : value.toArray()) {
        if (const auto option = ConfigOption::read(each.toObject())) {
            options.append(*option);
        }
    }
    return options;
}

SessionOptions SessionOptions::read(const QJsonObject& acp) {
    SessionOptions options{.modes = std::nullopt, .configOptions = readConfigOptions(acp.value(u"configOptions"))};
    const QJsonObject modes = acp.value(u"modes").toObject();
    if (modes.value(u"currentModeId").isString()) {
        SessionModes read{.current = modes.value(u"currentModeId").toString(), .available = {}};
        for (const auto& each : modes.value(u"availableModes").toArray()) {
            if (const auto mode = readChoice(each.toObject(), QStringLiteral("id"))) {
                read.available.append(*mode);
            }
        }
        options.modes = read;
    }
    return options;
}

const ConfigOption* SessionOptions::option(const QString& category) const {
    const auto found = std::ranges::find(configOptions, category, &ConfigOption::category);
    return found == configOptions.end() ? nullptr : &*found;
}

SessionOptions SessionOptions::applying(const QList<OptionChange>& changes) const {
    SessionOptions options = *this;
    for (const OptionChange& change : changes) {
        if (change.configId.isEmpty()) {
            if (options.modes) {
                options.modes->current = change.value;
            }
            continue;
        }
        const auto changed = std::ranges::find(options.configOptions, change.configId, &ConfigOption::id);
        if (changed == options.configOptions.end()) {
            continue;
        }
        changed->current = change.value;
        if (changed->category == u"mode" && options.modes) {
            options.modes->current = change.value;
        }
    }
    return options;
}

QList<OptionChange> SessionOptions::inheritedChanges() const {
    QList<OptionChange> changes;
    for (const QString& category : {modelCategory, effortCategory, modeCategory}) {
        if (const ConfigOption* found = option(category)) {
            changes.append({.configId = found->id, .value = found->current, .byPerson = false, .isInherited = true});
        }
    }
    if (option(modeCategory) == nullptr && modes) {
        changes.append({.configId = {}, .value = modes->current, .byPerson = false, .isInherited = true});
    }
    return changes;
}

SessionOptions SessionOptions::takingModelAndEffort(const SessionOptions& other) const {
    SessionOptions options = *this;
    for (const QString& category : {modelCategory, effortCategory}) {
        options.configOptions.removeIf([&category](const ConfigOption& each) { return each.category == category; });
        if (const ConfigOption* taken = other.option(category)) {
            options.configOptions.append(*taken);
        }
    }
    return options;
}

QString SessionOptions::currentFor(const OptionChange& change) const {
    if (change.configId.isEmpty()) {
        return modes ? modes->current : QString();
    }
    const auto found = std::ranges::find(configOptions, change.configId, &ConfigOption::id);
    return found == configOptions.end() ? QString() : found->current;
}

bool SessionOptions::takes(const OptionChange& change, const Oversight& oversight) const {
    return !change.isInherited || !oversight.isLoweredBy(change, currentFor(change));
}

bool SessionOptions::isModel(const OptionChange& change) const {
    const ConfigOption* model = option(modelCategory);
    return model != nullptr && model->id == change.configId;
}

void OptionChange::hold(QList<OptionChange>& held, const OptionChange& change) {
    const auto earlier = std::ranges::find(held, change.configId, &OptionChange::configId);
    if (earlier == held.end()) {
        held.append(change);
    } else {
        *earlier = change;
    }
}

QList<SessionCommand> SessionCommand::readList(const QJsonValue& value) {
    QList<SessionCommand> commands;
    for (const auto& each : value.toArray()) {
        const QJsonObject json = each.toObject();
        const QString name = json.value(u"name").toString();
        if (!name.isEmpty()) {
            commands.append({.name = name,
                             .description = json.value(u"description").toString(),
                             .hint = json.value(u"input").toObject().value(u"hint").toString()});
        }
    }
    return commands;
}

std::optional<ContextUsage> ContextUsage::read(const QJsonObject& json) {
    if (!json.value(u"used").isDouble() || !json.value(u"size").isDouble()) {
        return std::nullopt;
    }
    ContextUsage usage{.used = json.value(u"used").toInteger(), .size = json.value(u"size").toInteger(), .cost = std::nullopt};
    const QJsonObject cost = json.value(u"cost").toObject();
    if (cost.value(u"amount").isDouble() && cost.value(u"currency").isString()) {
        usage.cost = Cost{.amount = cost.value(u"amount").toDouble(), .currency = cost.value(u"currency").toString()};
    }
    return usage;
}

Oversight Oversight::read(const QJsonObject& json) {
    Oversight oversight{.modes = JsonReading::strings(json.value(u"modes")), .configOptions = {}};
    const QJsonObject options = json.value(u"configOptions").toObject();
    for (auto option = options.begin(); option != options.end(); ++option) {
        oversight.configOptions.insert(option.key(), JsonReading::strings(option.value()));
    }
    return oversight;
}

bool Oversight::isLoweredBy(const OptionChange& change, const QString& current) const {
    if (change.configId.isEmpty()) {
        return lowers(modes, current, change.value);
    }
    const auto order = configOptions.constFind(change.configId);
    return order != configOptions.constEnd() && lowers(*order, current, change.value);
}
