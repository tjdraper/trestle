#include "Updates/AppUpdater.h"

#include "App/RunningCopy.h"
#include "Updates/UpdateSignature.h"

#include <QCoreApplication>
#include <QCoro/QCoroNetworkReply>
#include <QFileInfo>
#include <QHostAddress>
#include <QLoggingCategory>
#include <QNetworkReply>
#include <QPointer>
#include <QProcess>
#include <QTemporaryFile>

#include <chrono>
#include <cstdio>
#include <memory>

namespace {

Q_LOGGING_CATEGORY(lcUpdates, "trestle.updates")

constexpr std::chrono::hours checkInterval{24};

QUrl feedUrl() {
    // For trying a release against a feed served from this computer before publishing it. Every
    // download is still checked against the update key, so another feed can't install anything.
    const QString rehearsal = qEnvironmentVariable("TRESTLE_UPDATES_FEED_URL");
    return {rehearsal.isEmpty() ? QStringLiteral(TRESTLE_UPDATES_FEED) : rehearsal};
}

// HTTPS, or plain HTTP to this computer's loopback address for a rehearsal, as Sparkle allows.
bool isAllowed(const QUrl& url) {
    return url.scheme() == u"https" || (url.scheme() == u"http" && QHostAddress(url.host()).isLoopback());
}

} // namespace

AppUpdater::AppUpdater(RunningCopy& runningCopy, QObject* parent) : QObject(parent), m_runningCopy(runningCopy) {
    m_daily.setInterval(checkInterval);
    connect(&m_daily, &QTimer::timeout, this, [this] { check(false); });
}

QString AppUpdater::appImagePath() {
    return qEnvironmentVariable("APPIMAGE");
}

QString AppUpdater::currentVersion() {
    return QStringLiteral(TRESTLE_VERSION);
}

bool AppUpdater::updatesItself() {
    return !appImagePath().isEmpty() && !QStringLiteral(TRESTLE_UPDATES_FEED).isEmpty() && !UpdateSignature::publicKey().isEmpty();
}

void AppUpdater::start() {
    if (!updatesItself()) {
        qCInfo(lcUpdates) << "This copy doesn't update itself";
        return;
    }
    m_daily.start();
    check(false);
}

void AppUpdater::checkNow() {
    if (!updatesItself()) {
        emit answered(appImagePath().isEmpty() ? tr("This copy of Trestle came from a package, so it updates with your package manager.")
                                               : tr("This copy of Trestle was built without an update feed, so it doesn’t update itself."));
        return;
    }
    if (!m_isChecking) {
        check(true);
    }
}

QCoro::Task<> AppUpdater::check(bool isAskedFor) {
    const QPointer<AppUpdater> self(this);
    m_isChecking = true;
    emit changed();
    const QUrl feed = feedUrl();
    std::optional<QList<Appcast::Item>> items;
    if (isAllowed(feed)) {
        QNetworkRequest request(feed);
        request.setAttribute(QNetworkRequest::CacheLoadControlAttribute, QNetworkRequest::AlwaysNetwork);
        const std::unique_ptr<QNetworkReply> reply(m_network.get(request));
        co_await reply.get();
        if (self.isNull()) {
            co_return;
        }
        if (reply->error() == QNetworkReply::NoError) {
            items = Appcast::parse(reply->readAll(), Appcast::thisArchitecture());
        } else {
            qCWarning(lcUpdates) << "Couldn't read the update feed:" << reply->error();
        }
    }
    m_isChecking = false;
    if (!items) {
        emit changed();
        if (isAskedFor) {
            emit answered(tr("Trestle couldn’t reach its update feed. Check the connection and try again."));
        }
        co_return;
    }
    m_waiting = Appcast::newest(*items, currentVersion());
    if (m_waiting) {
        qCInfo(lcUpdates) << "Found an update";
    }
    emit changed();
    if (isAskedFor && !m_waiting) {
        emit answered(tr("Trestle %1 is the newest version.").arg(currentVersion()));
    }
}

void AppUpdater::install() {
    if (m_waiting && !m_isInstalling) {
        installNow(*m_waiting);
    }
}

QCoro::Task<> AppUpdater::installNow(Appcast::Item item) {
    const QPointer<AppUpdater> self(this);
    m_isInstalling = true;
    m_failure.clear();
    emit changed();
    const std::optional<QString> failure = co_await replaceAppImage(std::move(item));
    if (self.isNull()) {
        co_return;
    }
    if (!failure) {
        restart();
        co_return;
    }
    m_isInstalling = false;
    m_failure = *failure;
    emit changed();
}

QCoro::Task<std::optional<QString>> AppUpdater::replaceAppImage(Appcast::Item item) {
    const QFileInfo target(appImagePath());
    const QString notWritable =
        tr("Trestle can’t replace itself in %1. Move the AppImage to a folder you can change, such as your home folder, "
           "and try again.")
            .arg(target.absolutePath());
    if (!QFileInfo(target.absolutePath()).isWritable()) {
        co_return notWritable;
    }
    if (!isAllowed(item.download)) {
        co_return tr("The update’s download isn’t on a secure connection, so it wasn’t installed.");
    }
    // In the AppImage's own folder, so the rename over it can't cross file systems.
    QTemporaryFile download(target.absolutePath() + QStringLiteral("/.Trestle-XXXXXX.download"));
    if (!download.open()) {
        co_return notWritable;
    }

    const std::unique_ptr<QNetworkReply> reply(m_network.get(QNetworkRequest(item.download)));
    bool written = true;
    const auto writeAvailable = [&] { written = download.write(reply->readAll()) >= 0 && written; };
    connect(reply.get(), &QNetworkReply::readyRead, this, writeAvailable);
    co_await reply.get();
    writeAvailable();
    if (reply->error() != QNetworkReply::NoError || !written || !download.flush() || download.size() != item.length) {
        qCWarning(lcUpdates) << "Couldn't download the update:" << reply->error();
        co_return tr("The update didn’t download. Check the connection and try again.");
    }
    download.close();

    if (!UpdateSignature::fileIsValid(download.fileName(), item.signature, UpdateSignature::publicKey())) {
        qCWarning(lcUpdates) << "Refused an update whose signature doesn't match the update key";
        co_return tr("The update isn’t signed by Trestle’s update key, so it wasn’t installed.");
    }

    download.setPermissions(QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner | QFile::ReadGroup | QFile::ExeGroup | QFile::ReadOther |
                            QFile::ExeOther);
    // Writing over a running AppImage crashes it, so the new one is renamed over the old.
    if (std::rename(QFile::encodeName(download.fileName()).constData(), QFile::encodeName(target.absoluteFilePath()).constData()) != 0) {
        qCWarning(lcUpdates) << "Couldn't replace the AppImage";
        co_return notWritable;
    }
    download.setAutoRemove(false);
    qCInfo(lcUpdates) << "Installed an update";
    co_return std::nullopt;
}

void AppUpdater::restart() {
    m_runningCopy.release();
    // The AppImage's runtime sets these for the copy it starts. Left in place, they'd point the
    // new copy at this one's mount, which goes away as this copy quits.
    QProcessEnvironment environment = QProcessEnvironment::systemEnvironment();
    for (const QString& name : {QStringLiteral("APPIMAGE"), QStringLiteral("APPDIR"), QStringLiteral("ARGV0"), QStringLiteral("OWD")}) {
        environment.remove(name);
    }
    QProcess process;
    process.setProgram(appImagePath());
    process.setProcessEnvironment(environment);
    if (!process.startDetached()) {
        qCWarning(lcUpdates) << "Couldn't start the updated AppImage";
    }
    QCoreApplication::quit();
}
