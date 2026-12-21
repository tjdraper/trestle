#include "App/RunningCopy.h"

#include <QDir>
#include <QFile>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLocalSocket>
#include <QLoggingCategory>
#include <QStandardPaths>
#include <QThread>

#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcApp, "trestle.app")

constexpr int connectAttempts = 10;
constexpr int waitMilliseconds = 500;

QString socketPath(const QString& directory) {
    return directory + QStringLiteral("/running-copy");
}

} // namespace

RunningCopy::RunningCopy(QString directory, QObject* parent)
    : QObject(parent), m_directory(std::move(directory)), m_lock(m_directory + QStringLiteral("/running-copy.lock")) {
    // Only a dead process's lock is stale; a running copy holds it for as long as it runs.
    m_lock.setStaleLockTime(0);
    connect(&m_server, &QLocalServer::newConnection, this, &RunningCopy::receive);
}

QString RunningCopy::defaultDirectory() {
    QString runtime = qEnvironmentVariable("XDG_RUNTIME_DIR");
    if (runtime.isEmpty()) {
        runtime = QStandardPaths::writableLocation(QStandardPaths::RuntimeLocation);
    }
    return runtime + QStringLiteral("/trestle-app");
}

QString RunningCopy::activationToken() {
    QString token = qEnvironmentVariable("XDG_ACTIVATION_TOKEN");
    if (token.isEmpty()) {
        token = qEnvironmentVariable("DESKTOP_STARTUP_ID");
    }
    return token;
}

bool RunningCopy::claim() {
    if (!QDir().mkpath(m_directory) || !QFile::setPermissions(m_directory, QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner)) {
        qCWarning(lcApp) << "Couldn't make the running copy's folder, so this copy runs on its own";
        return true;
    }
    if (!m_lock.tryLock(0)) {
        return false;
    }
    QLocalServer::removeServer(socketPath(m_directory));
    m_server.setSocketOptions(QLocalServer::UserAccessOption);
    if (!m_server.listen(socketPath(m_directory))) {
        qCWarning(lcApp) << "Couldn't listen for later launches:" << m_server.serverError();
    }
    return true;
}

void RunningCopy::release() {
    m_server.close();
    m_lock.unlock();
}

bool RunningCopy::handOff(const QString& activationToken) const {
    const QJsonObject message{{QStringLiteral("activationToken"), activationToken}};
    QLocalSocket socket;
    // The running copy takes the lock a moment before it listens, so a launch in that moment retries.
    for (int attempt = 0; attempt < connectAttempts; ++attempt) {
        socket.connectToServer(socketPath(m_directory));
        if (socket.waitForConnected(waitMilliseconds)) {
            break;
        }
        QThread::msleep(waitMilliseconds / 5);
    }
    if (socket.state() != QLocalSocket::ConnectedState) {
        return false;
    }
    socket.write(QJsonDocument(message).toJson(QJsonDocument::Compact) + '\n');
    if (!socket.waitForBytesWritten(waitMilliseconds)) {
        return false;
    }
    while (!socket.canReadLine()) {
        if (!socket.waitForReadyRead(waitMilliseconds * 4)) {
            return false;
        }
    }
    return socket.readLine().trimmed() == "ok";
}

void RunningCopy::receive() {
    while (QLocalSocket* socket = m_server.nextPendingConnection()) {
        connect(socket, &QLocalSocket::disconnected, socket, &QObject::deleteLater);
        connect(socket, &QLocalSocket::readyRead, this, [this, socket] {
            if (!socket->canReadLine()) {
                return;
            }
            const QJsonObject message = QJsonDocument::fromJson(socket->readLine()).object();
            socket->write("ok\n");
            socket->flush();
            socket->disconnectFromServer();
            qCInfo(lcApp) << "Another launch brought this copy forward";
            emit launched(message.value(QStringLiteral("activationToken")).toString());
        });
    }
}
