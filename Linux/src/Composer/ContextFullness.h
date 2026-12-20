#pragma once

#include "Protocol/SessionOptions.h"

#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// How full the session's context window is, for the composer's ring and what it opens.
class ContextFullness {
    Q_GADGET
    QML_VALUE_TYPE(contextFullness)

    // False until the session has said.
    Q_PROPERTY(bool isKnown MEMBER isKnown)
    Q_PROPERTY(double fraction MEMBER fraction)
    Q_PROPERTY(QString percent READ percent)
    // Such as “52K / 200K · 26%”.
    Q_PROPERTY(QString amount MEMBER amount)
    // Empty on a subscription, whose cost the harness works out at API prices, which isn't what the
    // subscription pays.
    Q_PROPERTY(QString cost MEMBER cost)

public:
    bool isKnown = false;
    double fraction = 0;
    QString amount;
    QString cost;

    ContextFullness() = default;
    ContextFullness(const ContextUsage& usage, bool showsCost);

    [[nodiscard]] QString percent() const;

    bool operator==(const ContextFullness&) const = default;
};
