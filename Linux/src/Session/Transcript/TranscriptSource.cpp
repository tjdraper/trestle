#include "Session/Transcript/TranscriptSource.h"

#include <QBuffer>
#include <QFile>
#include <QHash>
#include <QLoggingCategory>
#include <QWebEngineUrlRequestJob>
#include <QWebEngineUrlScheme>

namespace {

Q_LOGGING_CATEGORY(lcTranscript, "trestle.transcript")

const QString scheme = QStringLiteral("trestle-transcript");
const QString host = QStringLiteral("bundle");
// Quick Look's page is an origin of its own, apart from every transcript's.
const QString quickLookHost = QStringLiteral("quick-look");

} // namespace

TranscriptSource::TranscriptSource(QObject* parent) : QObject(parent) {}

void TranscriptSource::registerScheme() {
    QWebEngineUrlScheme bundle(scheme.toLatin1());
    bundle.setSyntax(QWebEngineUrlScheme::Syntax::Host);
    bundle.setFlags(QWebEngineUrlScheme::SecureScheme);
    QWebEngineUrlScheme::registerScheme(bundle);
}

QUrl TranscriptSource::url() {
    return {scheme + QStringLiteral("://") + host + QStringLiteral("/index.html")};
}

QUrl TranscriptSource::quickLookUrl() {
    return {scheme + QStringLiteral("://") + quickLookHost + QStringLiteral("/index.html")};
}

QString TranscriptSource::hostScript() {
    QFile channel(QStringLiteral(":/qtwebchannel/qwebchannel.js"));
    if (!channel.open(QIODevice::ReadOnly)) {
        qCCritical(lcTranscript) << "Qt's web channel script is missing";
        return {};
    }
    // The channel answers a moment after the page's script runs, so what's posted before then waits.
    return QString::fromUtf8(channel.readAll()) + QStringLiteral(R"js(
(() => {
    const waiting = [];
    let port;
    window.trestleHost = {
        post(message) {
            if (port) {
                port.post(message);
            } else {
                waiting.push(message);
            }
        },
    };
    new QWebChannel(qt.webChannelTransport, (channel) => {
        port = channel.objects.port;
        waiting.splice(0).forEach((message) => port.post(message));
    });
})();
)js");
}

void TranscriptSource::install(QQuickWebEngineProfile* profile) {
    profile->installUrlSchemeHandler(scheme.toLatin1(), &m_files);
    profile->setUrlRequestInterceptor(&m_guard);
}

void TranscriptSource::Files::requestStarted(QWebEngineUrlRequestJob* job) {
    struct Served {
        QString file;
        QByteArray type;
    };
    static const QHash<QString, QHash<QString, Served>> hosts{
        {host,
         {{QStringLiteral("/index.html"), {QStringLiteral("index.html"), "text/html"}},
          {QStringLiteral("/transcript.js"), {QStringLiteral("transcript.js"), "text/javascript"}},
          {QStringLiteral("/transcript.css"), {QStringLiteral("transcript.css"), "text/css"}}}},
        {quickLookHost,
         {{QStringLiteral("/index.html"), {QStringLiteral("quickLook.html"), "text/html"}},
          {QStringLiteral("/quickLook.js"), {QStringLiteral("quickLook.js"), "text/javascript"}},
          {QStringLiteral("/quickLook.css"), {QStringLiteral("quickLook.css"), "text/css"}}}},
    };
    const QUrl url = job->requestUrl();
    const Served served = hosts.value(url.host()).value(url.path());
    QFile file(QStringLiteral(":/transcript/") + served.file);
    if (served.type.isEmpty() || !file.open(QIODevice::ReadOnly)) {
        job->fail(QWebEngineUrlRequestJob::UrlNotFound);
        return;
    }
    auto* body = new QBuffer(job);
    body->setData(file.readAll());
    body->open(QIODevice::ReadOnly);
    job->setAdditionalResponseHeaders({{"Content-Security-Policy", "default-src 'self'; img-src blob:"}});
    job->reply(served.type + "; charset=utf-8", body);
}

void TranscriptSource::Guard::interceptRequest(QWebEngineUrlRequestInfo& info) {
    const QUrl url = info.requestUrl();
    const auto isOurs = [&url](const QString& each) {
        const bool isPage = url.scheme() == scheme && url.host() == each;
        const bool isHeldImage = url.toString().startsWith(QStringLiteral("blob:") + scheme + QStringLiteral("://") + each + u'/');
        return isPage || isHeldImage;
    };
    info.block(!isOurs(host) && !isOurs(quickLookHost));
}
