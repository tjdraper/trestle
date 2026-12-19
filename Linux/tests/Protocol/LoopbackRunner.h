#pragma once

#include "Protocol/Frame.h"

#include <QHash>
#include <QJsonObject>
#include <QList>
#include <QObject>
#include <QSslServer>
#include <QString>

// A runner's TLS side on a loopback port the system chooses, with a key made for the test, so no key
// is kept in the repository. It pairs and signs in as spec §4 and §12 say, checking each signature.
class LoopbackRunner : public QObject {
    Q_OBJECT

public:
    explicit LoopbackRunner(QSsl::SslProtocol protocol = QSsl::TlsV1_3OrLater);

    [[nodiscard]] QString address() const { return QStringLiteral("127.0.0.1:%1").arg(m_server.serverPort()); }
    // SHA-256 of its public key in X9.63 form.
    [[nodiscard]] QByteArray pin() const { return m_pin; }

    // What each device that paired signs with.
    QHash<QString, QByteArray> deviceKeys;
    QHash<QString, QByteArray> presenceKeys;
    // Everything asked, as it came.
    QByteArray received;
    // The methods asked, in order.
    QList<QString> asked;
    QJsonObject pairedDevice;
    // Bytes that arrived after the handshake.
    qint64 bytesReceived = 0;
    bool refusesSignIn = false;

private:
    void accept();
    [[nodiscard]] QJsonObject answer(const QString& method, const QJsonObject& params);

    QSslServer m_server;
    QByteArray m_pin;
    QString m_nonce;
};
