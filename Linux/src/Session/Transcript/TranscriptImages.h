#pragma once

#include <QByteArray>
#include <QCoro/QCoroTask>
#include <QJsonObject>
#include <QNetworkAccessManager>
#include <QString>
#include <QUrl>

// Fetches a Markdown image a person chose to load, or one from a host they trust: over HTTPS only,
// following no redirect to another host, and never by the web view (§10 of the plan).
class TranscriptImages {
public:
    // The largest image that's drawn, well past a screenshot of a large screen.
    static constexpr qint64 limit = 50LL * 1024 * 1024;

    [[nodiscard]] static bool draws(const QString& mimeType);
    // Whether an image at `address` may be fetched, for one first asked for at `origin`.
    [[nodiscard]] static bool allows(const QUrl& address, const QUrl& origin);

    // The page's `imageLoaded` or `imageFailed` message for a request.
    [[nodiscard]] static QJsonObject loaded(const QString& requestId, const QByteArray& data, const QString& mimeType);
    [[nodiscard]] static QJsonObject failed(const QString& requestId, const QString& message);
    [[nodiscard]] static QString tooLarge();
    [[nodiscard]] static QString notAnImage();

    // Ready to send to the page.
    [[nodiscard]] QCoro::Task<QJsonObject> load(QString requestId, QString address);

private:
    QNetworkAccessManager m_network;
};
