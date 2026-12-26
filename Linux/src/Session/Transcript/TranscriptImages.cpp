#include "Session/Transcript/TranscriptImages.h"

#include <QCoreApplication>
#include <QCoro/QCoroNetworkReply>
#include <QNetworkReply>
#include <QNetworkRequest>
#include <QSslConfiguration>

#include <memory>

namespace {

QString text(const char* source) {
    return QCoreApplication::translate("TranscriptImages", source);
}

} // namespace

bool TranscriptImages::draws(const QString& mimeType) {
    static const QStringList types{QStringLiteral("image/png"), QStringLiteral("image/jpeg"), QStringLiteral("image/gif"),
                                   QStringLiteral("image/webp")};
    return types.contains(mimeType);
}

bool TranscriptImages::allows(const QUrl& address, const QUrl& origin) {
    return address.isValid() && address.scheme() == u"https" && !address.host().isEmpty() && address.host() == origin.host();
}

QJsonObject TranscriptImages::loaded(const QString& requestId, const QByteArray& data, const QString& mimeType) {
    return {{QStringLiteral("type"), QStringLiteral("imageLoaded")},
            {QStringLiteral("requestId"), requestId},
            {QStringLiteral("data"), QString::fromLatin1(data.toBase64())},
            {QStringLiteral("mimeType"), mimeType}};
}

QJsonObject TranscriptImages::failed(const QString& requestId, const QString& message) {
    return {{QStringLiteral("type"), QStringLiteral("imageFailed")},
            {QStringLiteral("requestId"), requestId},
            {QStringLiteral("message"), message}};
}

QString TranscriptImages::tooLarge() {
    return text("The image is larger than 50 MB.");
}

QString TranscriptImages::notAnImage() {
    return text("That isn’t a PNG, JPEG, GIF, or WebP image.");
}

QCoro::Task<QJsonObject> TranscriptImages::load(QString requestId, QString address) {
    const QUrl url(address);
    if (!allows(url, url)) {
        co_return failed(requestId, text("Only images over HTTPS are loaded."));
    }
    QNetworkRequest request(url);
    // Each redirect is allowed or refused below, since one elsewhere could carry data out to a host the
    // person didn't choose.
    request.setAttribute(QNetworkRequest::RedirectPolicyAttribute, QNetworkRequest::UserVerifiedRedirectPolicy);
    request.setAttribute(QNetworkRequest::CookieLoadControlAttribute, QNetworkRequest::Manual);
    request.setAttribute(QNetworkRequest::CookieSaveControlAttribute, QNetworkRequest::Manual);
    request.setTransferTimeout();
    const std::unique_ptr<QNetworkReply, QScopedPointerDeleteLater> reply(m_network.get(request));
    QNetworkReply* fetching = reply.get();
    QObject::connect(fetching, &QNetworkReply::redirected, fetching, [fetching, url](const QUrl& redirected) {
        if (allows(redirected, url)) {
            emit fetching->redirectAllowed();
        } else {
            fetching->abort();
        }
    });
    QObject::connect(fetching, &QNetworkReply::downloadProgress, fetching, [fetching](qint64 received, qint64 total) {
        if (received > limit || total > limit) {
            fetching->setProperty("isTooLarge", true);
            fetching->abort();
        }
    });
    co_await qCoro(fetching).waitForFinished();
    if (fetching->property("isTooLarge").toBool()) {
        co_return failed(requestId, tooLarge());
    }
    if (fetching->error() != QNetworkReply::NoError) {
        co_return failed(requestId, text("The image couldn’t be loaded."));
    }
    const QString mimeType = fetching->header(QNetworkRequest::ContentTypeHeader).toString().section(u';', 0, 0).trimmed().toLower();
    if (!draws(mimeType)) {
        co_return failed(requestId, notAnImage());
    }
    co_return loaded(requestId, fetching->readAll(), mimeType);
}
