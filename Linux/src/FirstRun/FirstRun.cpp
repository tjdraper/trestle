#include "FirstRun/FirstRun.h"

namespace {
const QString finishedKey = QStringLiteral("FirstRunFinished");
}

FirstRun::FirstRun(QSettings& settings, QObject* parent) : QObject(parent), m_settings(settings) {}

bool FirstRun::opensAtLaunch(bool runsLocally, bool hasPaired) {
    if (runsLocally) {
        finish();
        return false;
    }
    return !hasPaired || !m_settings.value(finishedKey, false).toBool();
}

void FirstRun::request() {
    emit requested();
}

void FirstRun::finish() {
    m_settings.setValue(finishedKey, true);
}
