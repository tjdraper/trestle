#include "Protocol/SessionInfo.h"

#include <QJsonArray>

namespace {

// The text of the first suggestion, whose `prompt` is ACP content blocks.
QString firstSuggestion(const QJsonValue& suggestions) {
    QString text;
    for (const auto& value : suggestions.toArray().at(0).toObject().value(u"prompt").toArray()) {
        const QJsonObject block = value.toObject();
        if (block.value(u"type").toString() == u"text") {
            text += block.value(u"text").toString();
        }
    }
    return text.trimmed().isEmpty() ? QString() : text;
}

} // namespace

bool SessionInfo::apply(const QJsonObject& update) {
    const QString kind = update.value(u"sessionUpdate").toString();
    if (kind == u"current_mode_update") {
        if (options.modes && update.value(u"currentModeId").isString()) {
            options.modes->current = update.value(u"currentModeId").toString();
        }
    } else if (kind == u"config_option_update") {
        options.configOptions = SessionOptions::readConfigOptions(update.value(u"configOptions"));
    } else if (kind == u"available_commands_update") {
        commands = SessionCommand::readList(update.value(u"availableCommands"));
    } else if (kind == u"usage_update") {
        usage = ContextUsage::read(update);
    } else if (kind == u"prompt_suggestions_update") {
        suggestion = firstSuggestion(update.value(u"suggestions"));
    } else {
        return false;
    }
    return true;
}
