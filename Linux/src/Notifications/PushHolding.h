#pragma once

#include <QObject>
#include <QSettings>
#include <QtQmlIntegration>

// Whether the runners hold back pushes to the person's iPhone and iPad: while this computer is in
// use, unless they turned that off here, as for a computer that agents drive and nobody works at.
class PushHolding : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(bool isOn READ isOn WRITE setOn NOTIFY isOnChanged)

public:
    explicit PushHolding(QSettings& settings, QObject* parent = nullptr);

    [[nodiscard]] bool isOn() const;
    void setOn(bool isOn);
    void setInUse(bool isInUse);

signals:
    void isOnChanged();
    void changed(bool isHolding);

private:
    void update();

    QSettings& m_settings;
    bool m_isInUse = false;
    bool m_isHolding = false;
};
