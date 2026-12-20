#pragma once

#include "Protocol/SessionOptions.h"

#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// One value in a picker's menu.
class OptionMenuChoice {
    Q_GADGET
    QML_VALUE_TYPE(optionMenuChoice)

    Q_PROPERTY(QString value MEMBER value)
    Q_PROPERTY(QString name MEMBER name)
    Q_PROPERTY(QString description MEMBER description)

public:
    QString value;
    QString name;
    QString description;

    bool operator==(const OptionMenuChoice&) const = default;
};

// The session's mode, model, or effort, as a menu showing its current value.
class OptionMenu {
    Q_GADGET
    QML_VALUE_TYPE(optionMenu)

    Q_PROPERTY(QString title MEMBER title)
    Q_PROPERTY(QString configId MEMBER configId)
    Q_PROPERTY(QString current MEMBER current)
    Q_PROPERTY(QString currentName READ currentName)
    Q_PROPERTY(QList<OptionMenuChoice> choices MEMBER choices)
    // False when the line offers nothing to choose.
    Q_PROPERTY(bool isOffered READ isOffered)

public:
    QString title;
    // Empty for ACP's own modes.
    QString configId;
    QString current;
    QList<OptionMenuChoice> choices;

    // From the config option in the `mode` category when the line offers one, which the Claude adapter
    // does, and otherwise from ACP's modes.
    [[nodiscard]] static OptionMenu mode(const SessionOptions& options);
    [[nodiscard]] static OptionMenu option(const SessionOptions& options, const QString& category);

    [[nodiscard]] bool isOffered() const { return !choices.isEmpty(); }
    [[nodiscard]] QString currentName() const { return nameOf(current); }
    [[nodiscard]] QString nameOf(const QString& value) const;
    // What to ask a person before choosing a value with less oversight.
    [[nodiscard]] QString warning(const QString& value) const;

    bool operator==(const OptionMenu&) const = default;
};
