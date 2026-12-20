#include "Protocol/PersonRequests.h"

#include <QJsonArray>

QString PersonRequest::denyOnceOptionId() const {
    for (const auto& value : request.value(u"options").toArray()) {
        const QJsonObject option = value.toObject();
        if (option.value(u"kind").toString() == u"reject_once") {
            return option.value(u"optionId").toString();
        }
    }
    return {};
}

QString PersonRequest::optionName(const QString& optionId) const {
    for (const auto& value : request.value(u"options").toArray()) {
        const QJsonObject option = value.toObject();
        if (!optionId.isEmpty() && option.value(u"optionId").toString() == optionId) {
            return option.value(u"name").toString();
        }
    }
    return {};
}
