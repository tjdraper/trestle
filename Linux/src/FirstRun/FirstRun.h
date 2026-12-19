#pragma once

#include <QObject>
#include <QSettings>
#include <QtQmlIntegration>

// Whether the first run opens as the app launches, and whether the person has finished it.
class FirstRun : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

public:
    explicit FirstRun(QSettings& settings, QObject* parent = nullptr);

    // On a computer the app has never been set up on, and on any launch where it has no runner at
    // all. A computer whose runner already runs has nothing to set up, so it counts as finished.
    [[nodiscard]] bool opensAtLaunch(bool runsLocally, bool hasPaired);

    // Opens it whenever a person asks, and after `opensAtLaunch`.
    Q_INVOKABLE void request();
    Q_INVOKABLE void finish();

signals:
    void requested();

private:
    QSettings& m_settings;
};
