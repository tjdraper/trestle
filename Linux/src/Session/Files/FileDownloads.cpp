#include "Session/Files/FileDownloads.h"

#include "Protocol/FileReading.h"
#include "Runners/FailureText.h"

#include <QDateTime>
#include <QDir>
#include <QElapsedTimer>
#include <QFile>
#include <QLocale>
#include <QLoggingCategory>
#include <QPointer>
#include <QUuid>

#include <algorithm>
#include <memory>
#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcFiles, "trestle.files")

// A name from a runner, made safe for one file in the downloads folder.
QString safeName(const QString& name) {
    QString safe = name;
    safe.replace(u'/', u'-').remove(QChar(u'\0'));
    return safe.isEmpty() || safe.startsWith(u'.') ? QStringLiteral("file") + safe : safe;
}

// Readable only by the user, and never executable.
bool openForWriting(QFile& file) {
    return file.open(QIODevice::WriteOnly | QIODevice::NewOnly, QFile::ReadOwner | QFile::WriteOwner);
}

} // namespace

QString FileDownload::amount() const {
    const QLocale locale;
    return size < 0 ? QString() : FileDownloads::tr("%1 of %2").arg(locale.formattedDataSize(received), locale.formattedDataSize(size));
}

FileDownloads::FileDownloads(QString folder, QObject* parent) : QObject(parent), m_folder(std::move(folder)) {
    clearOld();
}

QList<FileDownload> FileDownloads::of(const QString& sessionId) const {
    QList<FileDownload> found = m_downloads;
    found.removeIf([&sessionId](const FileDownload& download) { return download.sessionId != sessionId; });
    return found;
}

FileDownload* FileDownloads::find(int id) {
    const auto found = std::ranges::find(m_downloads, id, &FileDownload::id);
    return found == m_downloads.end() ? nullptr : &*found;
}

void FileDownloads::remove(int id) {
    m_downloads.removeIf([id](const FileDownload& download) { return download.id == id; });
    emit changed();
}

void FileDownloads::cancel(int id) {
    remove(id);
}

void FileDownloads::fail(const QString& name, const QString& sessionId, const QString& message) {
    m_downloads.append({.id = ++m_lastId, .sessionId = sessionId, .name = name, .failure = message});
    emit changed();
}

QCoro::Task<std::optional<QString>> FileDownloads::download(QString path, QString sessionId, RunnerConnection::Ptr connection) {
    const QPointer<FileDownloads> self = this;
    const int id = ++m_lastId;
    m_downloads.append({.id = id, .sessionId = sessionId, .name = path.section(u'/', -1), .failure = {}});
    emit changed();
    QElapsedTimer took;
    took.start();
    const auto failed = [self, id](const QString& message) {
        if (FileDownload* download = self.isNull() ? nullptr : self->find(id)) {
            qCInfo(lcFiles) << "A download failed";
            download->failure = message;
            emit self->changed();
        }
    };
    const Outcome<FileReading::RunnerFile> started = co_await FileReading::start(connection, sessionId, path);
    if (self.isNull() || find(id) == nullptr) {
        co_return std::nullopt;
    }
    if (!started.succeeded()) {
        failed(describeFileFailure(started.failure(), path));
        co_return std::nullopt;
    }
    const FileReading::RunnerFile& reading = started.value();
    find(id)->name = reading.name;
    find(id)->size = reading.size;
    emit changed();
    const QString location = newLocation(reading.name);
    const auto file = std::make_shared<QFile>(location);
    if (location.isEmpty() || !openForWriting(*file)) {
        failed(tr("The file couldn’t be saved on this computer."));
        co_return std::nullopt;
    }
    const std::function<bool(const QByteArray&)> receive = [self, id, file](const QByteArray& chunk) {
        FileDownload* download = self.isNull() ? nullptr : self->find(id);
        if (download == nullptr || file->write(chunk) != chunk.size()) {
            return false;
        }
        download->received += chunk.size();
        emit self->changed();
        return true;
    };
    const std::optional<Failure> failure = co_await FileReading::read(connection, reading, receive);
    const bool isWritten = file->flush();
    file->close();
    if (failure || !isWritten || self.isNull() || find(id) == nullptr) {
        file->remove();
        failed(failure ? describeFailure(*failure) : tr("The file couldn’t be saved on this computer."));
        co_return std::nullopt;
    }
    qCInfo(lcFiles) << "Downloaded" << reading.size << "bytes in" << took.elapsed() << "ms";
    remove(id);
    co_return location;
}

QString FileDownloads::keep(const QString& name, const QByteArray& data) {
    const QString location = newLocation(name);
    QFile file(location);
    return !location.isEmpty() && openForWriting(file) && file.write(data) == data.size() && file.flush() ? location : QString();
}

QString FileDownloads::newLocation(const QString& name) const {
    const QString folder = m_folder + u'/' + QUuid::createUuid().toString(QUuid::WithoutBraces);
    if (!QDir().mkpath(folder, QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner)) {
        return {};
    }
    return folder + u'/' + safeName(name);
}

void FileDownloads::clearOld() const {
    const QDateTime cutoff = QDateTime::currentDateTimeUtc().addDays(-1);
    const QFileInfoList folders = QDir(m_folder).entryInfoList(QDir::Dirs | QDir::NoDotAndDotDot);
    for (const QFileInfo& folder : folders) {
        if (folder.lastModified() < cutoff) {
            QDir(folder.absoluteFilePath()).removeRecursively();
        }
    }
}
