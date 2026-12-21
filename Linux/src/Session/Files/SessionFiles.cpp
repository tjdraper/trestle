#include "Session/Files/SessionFiles.h"

#include "Protocol/FileReading.h"
#include "Runners/FailureText.h"
#include "Session/Files/ShowInFiles.h"
#include "Session/Transcript/TranscriptImages.h"
#include "Shared/PortalFileChooser.h"

#include <QClipboard>
#include <QDesktopServices>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QGuiApplication>
#include <QMimeDatabase>
#include <QUrl>

#include <memory>

SessionFiles::SessionFiles(SessionFollower& follower, FileDownloads& downloads, QuickLook& quickLook, QObject* parent)
    : QObject(parent), m_follower(follower), m_downloads(downloads), m_quickLook(quickLook) {}

bool SessionFiles::isOnThisComputer() const {
    return m_follower.link() != nullptr && m_follower.link()->isLocal();
}

QString SessionFiles::resolve(const QString& path) const {
    const QString folder = m_follower.folder();
    return path.startsWith(u'/') || folder.isEmpty() ? path : QDir::cleanPath(folder + u'/' + path);
}

void SessionFiles::fail(const QString& path, const QString& message) {
    m_downloads.fail(path.section(u'/', -1), m_follower.sessionId(), message);
}

void SessionFiles::quickLook(const QString& path) {
    if (QuickLook::isImagePath(path)) {
        fetchAndLook(resolve(path));
    }
}

void SessionFiles::open(const QString& path) {
    fetchAndOpen(resolve(path));
}

void SessionFiles::saveAs(const QString& path, QWindow* window) {
    fetchAndSave(resolve(path), window);
}

void SessionFiles::showInFiles(const QString& path) {
    const QString resolved = resolve(path);
    if (!QFileInfo::exists(resolved)) {
        fail(resolved, tr("There’s no file at this path."));
        return;
    }
    ShowInFiles::show(resolved);
}

void SessionFiles::copyPath(const QString& path) const {
    QGuiApplication::clipboard()->setText(resolve(path));
}

QCoro::Task<std::optional<QString>> SessionFiles::fetch(QString path) {
    const RunnerLink* link = m_follower.link();
    if (isOnThisComputer()) {
        if (!QFileInfo::exists(path)) {
            fail(path, tr("There’s no file at this path."));
            co_return std::nullopt;
        }
        co_return path;
    }
    const RunnerConnection::Ptr connection = link == nullptr ? nullptr : link->connection();
    if (!connection) {
        fail(path, tr("%1 isn’t connected.").arg(link == nullptr ? tr("The runner") : link->name()));
        co_return std::nullopt;
    }
    const QString sessionId = m_follower.sessionId();
    co_return co_await m_downloads.download(path, sessionId, connection);
}

QCoro::Task<> SessionFiles::fetchAndLook(QString path) {
    const QPointer<SessionFiles> self = this;
    const std::optional<QString> file = co_await fetch(path);
    if (!file || self.isNull()) {
        co_return;
    }
    if (const std::optional<QString> failure = m_quickLook.showFile(*file)) {
        fail(path, *failure);
    }
}

QCoro::Task<> SessionFiles::fetchAndOpen(QString path) {
    const std::optional<QString> file = co_await fetch(path);
    if (file) {
        QDesktopServices::openUrl(QUrl::fromLocalFile(*file));
    }
}

QCoro::Task<> SessionFiles::fetchAndSave(QString path, QPointer<QWindow> window) {
    const QPointer<SessionFiles> self = this;
    if (isOnThisComputer() && QFileInfo(path).isDir()) {
        fail(path, tr("This is a folder, not a file."));
        co_return;
    }
    const PortalFileChooser::SaveRequest request{
        .title = tr("Save As"), .name = path.section(u'/', -1), .acceptLabel = tr("Save"), .currentFolder = {}};
    const std::optional<QString> destination = co_await PortalFileChooser::save(request, window);
    if (!destination || self.isNull()) {
        co_return;
    }
    const bool isHere = isOnThisComputer();
    const std::optional<QString> file = co_await fetch(path);
    if (!file || self.isNull() || QFileInfo(*file) == QFileInfo(*destination)) {
        co_return;
    }
    // The chooser asked before replacing it.
    QFile::remove(*destination);
    // A file on this computer stays where the agent left it.
    if (!(isHere ? QFile::copy(*file, *destination) : QFile::rename(*file, *destination))) {
        fail(*destination, tr("The file couldn’t be saved there."));
    }
}

void SessionFiles::previewImage(const QByteArray& data, const QString& name) {
    if (!m_quickLook.show(data, name)) {
        fail(name, TranscriptImages::notAnImage());
    }
}

QCoro::Task<QJsonObject> SessionFiles::loadImage(QString requestId, QString path) {
    const QString resolved = resolve(path);
    if (isOnThisComputer()) {
        const QFileInfo info(resolved);
        if (!info.isFile()) {
            co_return TranscriptImages::failed(requestId, tr("There’s no file at this path."));
        }
        const QString mimeType = QMimeDatabase().mimeTypeForFile(info).name();
        if (!TranscriptImages::draws(mimeType)) {
            co_return TranscriptImages::failed(requestId, TranscriptImages::notAnImage());
        }
        if (info.size() > TranscriptImages::limit) {
            co_return TranscriptImages::failed(requestId, TranscriptImages::tooLarge());
        }
        QFile file(resolved);
        if (!file.open(QIODevice::ReadOnly)) {
            co_return TranscriptImages::failed(requestId, tr("The file can’t be read."));
        }
        co_return TranscriptImages::loaded(requestId, file.readAll(), mimeType);
    }
    const RunnerConnection::Ptr connection = m_follower.link() == nullptr ? nullptr : m_follower.link()->connection();
    if (!connection) {
        co_return TranscriptImages::failed(requestId, tr("The runner isn’t connected."));
    }
    const QString sessionId = m_follower.sessionId();
    const Outcome<FileReading::RunnerFile> started = co_await FileReading::start(connection, sessionId, resolved);
    if (!started.succeeded()) {
        co_return TranscriptImages::failed(requestId, describeFailure(started.failure()));
    }
    const FileReading::RunnerFile& file = started.value();
    if (!TranscriptImages::draws(file.mimeType)) {
        co_return TranscriptImages::failed(requestId, TranscriptImages::notAnImage());
    }
    if (file.size > TranscriptImages::limit) {
        co_return TranscriptImages::failed(requestId, TranscriptImages::tooLarge());
    }
    const auto data = std::make_shared<QByteArray>();
    const std::function<bool(const QByteArray&)> receive = [data](const QByteArray& chunk) {
        data->append(chunk);
        return true;
    };
    const std::optional<Failure> failure = co_await FileReading::read(connection, file, receive);
    co_return failure ? TranscriptImages::failed(requestId, describeFailure(*failure))
                      : TranscriptImages::loaded(requestId, *data, file.mimeType);
}
