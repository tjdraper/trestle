#include "Session/Transcript/TranscriptBridge.h"

#include "Session/Transcript/TranscriptAppearance.h"

#include <QClipboard>
#include <QDesktopServices>
#include <QGuiApplication>
#include <QJsonArray>
#include <QJsonDocument>
#include <QLoggingCategory>
#include <QQmlEngine>
#include <QUrl>

#include <chrono>

using namespace std::chrono_literals;

namespace {

Q_LOGGING_CATEGORY(lcTranscript, "trestle.transcript")

SessionWants::LoadingRow loadingRowNamed(const QString& place) {
    if (place == u"top") {
        return SessionWants::LoadingRow::Top;
    }
    return place == u"gap" ? SessionWants::LoadingRow::Gap : SessionWants::LoadingRow::None;
}

} // namespace

TranscriptBridge::TranscriptBridge(SessionFollower& follower, SessionFiles& files, SessionSettings& settings, RunnersStore& runners,
                                   QObject* parent)
    : QObject(parent), m_follower(follower), m_files(files), m_settings(settings), m_updates(follower), m_cards(runners) {
    connect(&m_updates, &TranscriptUpdates::send, this, &TranscriptBridge::send);
    connect(&m_updates, &TranscriptUpdates::waitingChanged, this, &TranscriptBridge::waitingChanged);
    connect(&m_cards, &LinkedSessionCards::send, this, &TranscriptBridge::send);
    connect(&follower, &SessionFollower::changed, this, [this] {
        if (m_isReady && m_follower.link() != nullptr && m_follower.link()->name() != m_runnerName) {
            sendRunner();
        }
    });
    // A search opened the session, in a new tab or one that was open already.
    const auto jump = [this] {
        const QString messageId = m_follower.takeJump();
        if (!messageId.isEmpty()) {
            m_updates.goTo({messageId});
        }
    };
    connect(&follower, &SessionFollower::jumpRequested, this, jump);
    jump();
    // Loading takes about 200 ms.
    m_readyWait.setInterval(4s);
    connect(&m_readyWait, &QTimer::timeout, this, [this] {
        qCWarning(lcTranscript) << "The transcript's page never said it was ready, so it loads again";
        emit reloadNeeded();
    });
}

void TranscriptBridge::takePage(QObject* page, bool wasReady) {
    QQmlEngine::setObjectOwnership(page, QQmlEngine::CppOwnership);
    page->setParent(this);
    m_page = page;
    m_updates.pageTaken();
    emit pageChanged();
    if (wasReady) {
        becomeReady();
    } else {
        m_readyWait.start();
    }
}

void TranscriptBridge::pageEnded() {
    qCWarning(lcTranscript) << "The transcript's process ended, so it loads again";
    m_isReady = false;
    m_updates.pageEnded();
    m_readyWait.start();
    emit reloadNeeded();
}

void TranscriptBridge::becomeReady() {
    m_isReady = true;
    m_readyWait.stop();
    if (!m_appearance.isEmpty()) {
        send(m_appearance);
    }
    send({{QStringLiteral("type"), QStringLiteral("trustedImageHosts")},
          {QStringLiteral("hosts"), QJsonArray::fromStringList(m_settings.trustedHosts())}});
    sendRunner();
    m_updates.pageLoaded();
}

void TranscriptBridge::sendRunner() {
    m_runnerName = m_follower.link() == nullptr ? QString() : m_follower.link()->name();
    send({{QStringLiteral("type"), QStringLiteral("runner")},
          {QStringLiteral("name"), m_runnerName},
          {QStringLiteral("imagesTrusted"), m_settings.trustsRunner(m_follower.reference().runnerId)}});
}

void TranscriptBridge::setAppearance(bool dark, const QVariantMap& colors, const QString& width) {
    const QJsonObject message = TranscriptAppearance::message(dark, colors, width, m_settings);
    if (message == m_appearance) {
        return;
    }
    m_appearance = message;
    if (m_isReady) {
        send(message);
    }
}

void TranscriptBridge::scroll(const QString& destination) {
    if (destination == u"top") {
        m_updates.goTo({});
        return;
    }
    if (destination == u"end") {
        m_updates.cancelJump();
    }
    send({{QStringLiteral("type"), QStringLiteral("scroll")}, {QStringLiteral("to"), destination}});
}

void TranscriptBridge::send(const QJsonObject& message) {
    if (m_isReady) {
        emit scriptReady(QStringLiteral("window.trestle.receive(") +
                         QString::fromUtf8(QJsonDocument(message).toJson(QJsonDocument::Compact)) + u')');
    }
}

void TranscriptBridge::receive(const QString& message) {
    const QJsonObject posted = QJsonDocument::fromJson(message.toUtf8()).object();
    const QString type = posted.value(u"type").toString();
    const auto text = [&posted](QStringView key) { return posted.value(key).toString(); };
    if (type == u"ready") {
        becomeReady();
    } else if (type == u"copy") {
        QGuiApplication::clipboard()->setText(text(u"text"));
    } else if (type == u"painted") {
        m_updates.painted();
    } else if (type == u"scrolled") {
        m_isAtEnd = posted.value(u"atEnd").toBool(true);
        emit atEndChanged();
    } else if (type == u"loadingNear") {
        m_updates.loadingRowIsNear(loadingRowNamed(text(u"place")));
    } else if (type == u"imagesNear") {
        QStringList imageIds;
        for (const auto& imageId : posted.value(u"imageIds").toArray()) {
            imageIds.append(imageId.toString());
        }
        m_updates.imagesAreNear(imageIds);
    } else if (type == u"openLink") {
        openLink(text(u"url"));
    } else if (type == u"watchSessionLink") {
        m_cards.watch(text(u"url"));
    } else if (type == u"trustImageHost") {
        m_settings.trustHost(text(u"host"));
    } else if (type == u"loadImage") {
        loadImage(text(u"requestId"), text(u"url"));
    } else if (type == u"trustRunnerImages") {
        m_settings.trustRunner(m_follower.reference().runnerId, m_follower.link() == nullptr ? QString() : m_follower.link()->name());
    } else if (type == u"loadRunnerImage") {
        loadRunnerImage(text(u"requestId"), text(u"path"));
    } else if (type == u"previewImage") {
        m_files.previewImage(QByteArray::fromBase64(text(u"data").toLatin1()), text(u"mimeType"), text(u"name"));
    } else if (type == u"fileMenu") {
        emit fileMenuRequested(text(u"path"), posted.value(u"x").toDouble(), posted.value(u"y").toDouble());
    }
}

// A session link goes to this app's own tabs, rather than to whatever the desktop would open it with.
void TranscriptBridge::openLink(const QString& link) {
    if (const std::optional<SessionLink> session = SessionLink::read(link)) {
        emit sessionLinkOpened(*session);
        return;
    }
    const QUrl url(link);
    static const QStringList schemes{QStringLiteral("http"), QStringLiteral("https"), QStringLiteral("mailto")};
    if (url.isValid() && schemes.contains(url.scheme())) {
        QDesktopServices::openUrl(url);
    }
}

QCoro::Task<> TranscriptBridge::loadImage(QString requestId, QString url) {
    const QPointer<TranscriptBridge> self = this;
    const QJsonObject answer = co_await m_images.load(requestId, url);
    if (!self.isNull()) {
        send(answer);
    }
}

QCoro::Task<> TranscriptBridge::loadRunnerImage(QString requestId, QString path) {
    const QPointer<TranscriptBridge> self = this;
    const QJsonObject answer = co_await m_files.loadImage(requestId, path);
    if (!self.isNull()) {
        send(answer);
    }
}
