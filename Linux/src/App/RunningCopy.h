#pragma once

#include <QLocalServer>
#include <QLockFile>
#include <QObject>
#include <QString>

// The one running copy of the app. A Linux program starts again with each launch,
// so a later launch asks the copy already running to come forward, and exits.
class RunningCopy : public QObject {
    Q_OBJECT

public:
    // `directory` holds the socket and its lock, and is made readable only by the user.
    explicit RunningCopy(QString directory, QObject* parent = nullptr);

    static QString defaultDirectory();
    // What the launcher gave this launch, which on Wayland is all that lets the running copy bring its
    // window forward. Read before Qt starts, since its X11 plugin takes it out of the environment.
    static QString activationToken();

    // Makes this process the running copy, or returns false when another copy already is.
    bool claim();
    // Hands a launch to the copy that holds the claim. Needs no QCoreApplication.
    [[nodiscard]] bool handOff(const QString& activationToken) const;
    // Gives the claim up, so a copy started to replace this one, such as after an update, keeps
    // its launch rather than handing it here.
    void release();

signals:
    void launched(const QString& activationToken);

private:
    void receive();

    QString m_directory;
    QLockFile m_lock;
    QLocalServer m_server;
};
