#include "Notifications/PushHolding.h"

namespace {
const QString isOnKey = QStringLiteral("Notifications/holdsPushesWhileInUse");
}

PushHolding::PushHolding(QSettings& settings, QObject* parent) : QObject(parent), m_settings(settings) {}

bool PushHolding::isOn() const {
    return m_settings.value(isOnKey, true).toBool();
}

void PushHolding::setOn(bool isOn) {
    if (isOn != this->isOn()) {
        m_settings.setValue(isOnKey, isOn);
        emit isOnChanged();
        update();
    }
}

void PushHolding::setInUse(bool isInUse) {
    m_isInUse = isInUse;
    update();
}

void PushHolding::update() {
    const bool isHolding = m_isInUse && isOn();
    if (isHolding != m_isHolding) {
        m_isHolding = isHolding;
        emit changed(isHolding);
    }
}
