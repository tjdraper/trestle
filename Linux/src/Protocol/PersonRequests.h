#pragma once

#include <QJsonObject>
#include <QString>

#include <optional>

// A line asking a person to allow a tool call or to fill in a form (spec §10).
struct PersonRequest {
    enum class Kind : quint8 { Permission, Form };

    Kind kind = Kind::Permission;
    // The runner's `permissionId` or `formId`.
    QString requestId;
    // ACP's `session/request_permission` or `elicitation/create` parameters without `sessionId`.
    QJsonObject request;

    bool operator==(const PersonRequest&) const = default;

    // The option of a permission request that denies just this once, or empty. Never one that denies
    // from now on, which a person has to choose themselves.
    [[nodiscard]] QString denyOnceOptionId() const;
    [[nodiscard]] QString optionName(const QString& optionId) const;
};

// How one was answered, here or on another device.
struct PersonAnswer {
    QString requestId;
    // The permission option chosen, or empty for a form or a request that was cancelled.
    QString optionId;
    // The device that answered, or empty when it was cancelled.
    QString answeredBy;
};
