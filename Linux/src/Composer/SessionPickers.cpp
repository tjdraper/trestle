#include "Composer/SessionPickers.h"

#include <QCoreApplication>

#include <algorithm>

namespace {

QList<OptionMenuChoice> choicesOf(const QList<OptionChoice>& offered) {
    QList<OptionMenuChoice> choices;
    for (const OptionChoice& choice : offered) {
        choices.append({.value = choice.value, .name = choice.name, .description = choice.description});
    }
    return choices;
}

} // namespace

OptionMenu OptionMenu::option(const SessionOptions& options, const QString& category) {
    const ConfigOption* option = options.option(category);
    if (option == nullptr) {
        return {};
    }
    return {.title = option->name, .configId = option->id, .current = option->current, .choices = choicesOf(option->choices)};
}

OptionMenu OptionMenu::mode(const SessionOptions& options) {
    OptionMenu configured = option(options, QStringLiteral("mode"));
    if (configured.isOffered() || !options.modes) {
        return configured;
    }
    return {.title = QCoreApplication::translate("OptionMenu", "Mode"),
            .configId = {},
            .current = options.modes->current,
            .choices = choicesOf(options.modes->available)};
}

QString OptionMenu::nameOf(const QString& value) const {
    const auto found = std::ranges::find(choices, value, &OptionMenuChoice::value);
    return found == choices.end() ? value : found->name;
}

QString OptionMenu::warning(const QString& value) const {
    const auto found = std::ranges::find(choices, value, &OptionMenuChoice::value);
    const QString what = found == choices.end() || found->description.isEmpty() ? QString() : found->description + QStringLiteral(". ");
    return what +
           QCoreApplication::translate("OptionMenu", "This %1 lets the agent do more without asking you first.").arg(title.toLower());
}
