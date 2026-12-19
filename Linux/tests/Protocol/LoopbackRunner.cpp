#include "LoopbackRunner.h"

#include "Signatures.h"

#include <QCryptographicHash>
#include <QJsonArray>
#include <QJsonDocument>
#include <QSslCertificate>
#include <QSslConfiguration>
#include <QSslKey>
#include <QSslSocket>

#include <memory>
#include <openssl/evp.h>
#include <openssl/x509.h>

namespace {

constexpr int p256PointSize = 65;
constexpr long secondsPerDay = 86400;

QJsonObject result(const QJsonObject& value) {
    return {{QStringLiteral("result"), value}};
}

QJsonObject error(int code, const QString& message) {
    return {{QStringLiteral("error"), QJsonObject{{QStringLiteral("code"), code}, {QStringLiteral("message"), message}}}};
}

} // namespace

LoopbackRunner::LoopbackRunner(QSsl::SslProtocol protocol) {
    const std::unique_ptr<EVP_PKEY, decltype(&EVP_PKEY_free)> key(EVP_EC_gen("P-256"), &EVP_PKEY_free);
    const std::unique_ptr<X509, decltype(&X509_free)> certificate(X509_new(), &X509_free);
    ASN1_INTEGER_set(X509_get_serialNumber(certificate.get()), 1);
    X509_gmtime_adj(X509_getm_notBefore(certificate.get()), 0);
    X509_gmtime_adj(X509_getm_notAfter(certificate.get()), secondsPerDay);
    X509_set_pubkey(certificate.get(), key.get());
    X509_sign(certificate.get(), key.get(), EVP_sha256());

    QByteArray certificateDer(i2d_X509(certificate.get(), nullptr), Qt::Uninitialized);
    auto* certificateOut = reinterpret_cast<unsigned char*>(certificateDer.data());
    i2d_X509(certificate.get(), &certificateOut);
    QByteArray keyDer(i2d_PrivateKey(key.get(), nullptr), Qt::Uninitialized);
    auto* keyOut = reinterpret_cast<unsigned char*>(keyDer.data());
    i2d_PrivateKey(key.get(), &keyOut);
    QByteArray publicDer(i2d_PUBKEY(key.get(), nullptr), Qt::Uninitialized);
    auto* publicOut = reinterpret_cast<unsigned char*>(publicDer.data());
    i2d_PUBKEY(key.get(), &publicOut);
    m_pin = QCryptographicHash::hash(publicDer.last(p256PointSize), QCryptographicHash::Sha256);

    QSslConfiguration configuration = QSslConfiguration::defaultConfiguration();
    configuration.setProtocol(protocol);
    configuration.setPeerVerifyMode(QSslSocket::VerifyNone);
    configuration.setLocalCertificate(QSslCertificate(certificateDer, QSsl::Der));
    configuration.setPrivateKey(QSslKey(keyDer, QSsl::Ec, QSsl::Der));
    m_server.setSslConfiguration(configuration);
    connect(&m_server, &QSslServer::pendingConnectionAvailable, this, &LoopbackRunner::accept);
    m_server.listen(QHostAddress::LocalHost);
}

void LoopbackRunner::accept() {
    while (QTcpSocket* socket = m_server.nextPendingConnection()) {
        const auto reader = std::make_shared<Frame::Reader>();
        connect(socket, &QTcpSocket::disconnected, socket, &QObject::deleteLater);
        const auto read = [this, socket, reader] {
            const QByteArray bytes = socket->readAll();
            bytesReceived += bytes.size();
            received.append(bytes);
            for (const QByteArray& body : reader->append(bytes).value_or(QList<QByteArray>())) {
                const QJsonObject request = QJsonDocument::fromJson(body).object();
                const QString method = request.value(u"method").toString();
                asked.append(method);
                QJsonObject reply = answer(method, request.value(u"params").toObject());
                reply.insert(u"jsonrpc", QStringLiteral("2.0"));
                reply.insert(u"id", request.value(u"id"));
                socket->write(Frame::encode(QJsonDocument(reply).toJson(QJsonDocument::Compact)).value_or(QByteArray()));
            }
        };
        connect(socket, &QTcpSocket::readyRead, this, read);
        read();
    }
}

QJsonObject LoopbackRunner::answer(const QString& method, const QJsonObject& params) {
    if (method == u"hello") {
        return result({{QStringLiteral("protocolVersion"), 1}, {QStringLiteral("signedIn"), false}});
    }
    if (method == u"pairing/pair") {
        if (params.value(u"token").toString() != u"good") {
            return error(1005, QStringLiteral("No pairing window is open, or the code was used."));
        }
        pairedDevice = params.value(u"device").toObject();
        const QString deviceId = QStringLiteral("d_%1").arg(deviceKeys.size() + 1);
        deviceKeys.insert(deviceId, QByteArray::fromBase64(params.value(u"publicKey").toString().toLatin1()));
        presenceKeys.insert(deviceId, QByteArray::fromBase64(params.value(u"presenceKey").toString().toLatin1()));
        return result({{QStringLiteral("deviceId"), deviceId},
                       {QStringLiteral("runner"), QJsonObject{{QStringLiteral("name"), QStringLiteral("Ivy")}}}});
    }
    if (method == u"auth/challenge") {
        m_nonce = QStringLiteral("nonce%1").arg(asked.size());
        return result({{QStringLiteral("challengeId"), QStringLiteral("c_1")}, {QStringLiteral("nonce"), m_nonce}});
    }
    if (method == u"auth/signIn") {
        const QString deviceId = params.value(u"deviceId").toString();
        const QByteArray statement = "trestle-sign-in-v1\n" + m_pin.toBase64() + '\n' + deviceId.toUtf8() + '\n' + m_nonce.toUtf8();
        const QByteArray signature = QByteArray::fromBase64(params.value(u"signature").toString().toLatin1());
        if (refusesSignIn || !isSignedBy(deviceKeys.value(deviceId), statement, signature)) {
            return error(1002, QStringLiteral("Signing in failed."));
        }
        return result({{QStringLiteral("token"), QStringLiteral("t")},
                       {QStringLiteral("expiresAt"), QDateTime::currentDateTimeUtc().addSecs(3600).toString(Qt::ISODate)},
                       {QStringLiteral("runner"),
                        QJsonObject{{QStringLiteral("name"), QStringLiteral("Ivy")}, {QStringLiteral("version"), QStringLiteral("1.0")}}}});
    }
    if (method == u"pairing/open") {
        const QJsonObject presence = params.value(u"presence").toObject();
        const QString deviceId = QStringLiteral("d_%1").arg(presenceKeys.size());
        const QByteArray statement =
            "trestle-presence-v1\n" + m_pin.toBase64() + '\n' + deviceId.toUtf8() + '\n' + m_nonce.toUtf8() + "\npairing/open";
        const QByteArray signature = QByteArray::fromBase64(presence.value(u"signature").toString().toLatin1());
        if (!params.value(u"byPerson").toBool() || !isSignedBy(presenceKeys.value(deviceId), statement, signature)) {
            return error(1004, QStringLiteral("Nobody confirmed it."));
        }
        return result({{QStringLiteral("pairingId"), QStringLiteral("pw_1")},
                       {QStringLiteral("code"), QStringLiteral("trestle-pair-1.abc")},
                       {QStringLiteral("expiresAt"), QDateTime::currentDateTimeUtc().addSecs(300).toString(Qt::ISODate)}});
    }
    if (method == u"lines/list") {
        return result({{QStringLiteral("lines"), QJsonArray()}});
    }
    if (method == u"devices/list") {
        return result({{QStringLiteral("devices"), QJsonArray()}});
    }
    if (method == u"settings/get") {
        return result({{QStringLiteral("settings"), QJsonObject{{QStringLiteral("allowRunners"), false},
                                                                {QStringLiteral("closeIdleSessionsAfter"), 600},
                                                                {QStringLiteral("listenAddresses"), QJsonArray()},
                                                                {QStringLiteral("listenPort"), 4485}}}});
    }
    return result({});
}
