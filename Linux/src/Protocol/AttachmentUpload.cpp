#include "Protocol/AttachmentUpload.h"

#include <QCoro/QCoroFuture>
#include <QCryptographicHash>

namespace AttachmentUpload {

QCoro::Task<Outcome<QString>> send(RunnerConnection::Ptr connection, QString sessionId, File file, std::function<void(qint64)> progress) {
    const QByteArray hash = QCryptographicHash::hash(file.data, QCryptographicHash::Sha256);
    const QJsonObject start{{QStringLiteral("sessionId"), sessionId},
                            {QStringLiteral("name"), file.name},
                            {QStringLiteral("mimeType"), file.mimeType},
                            {QStringLiteral("size"), file.data.size()},
                            {QStringLiteral("sha256"), QString::fromLatin1(hash.toBase64())}};
    const RunnerConnection::Answer started = co_await connection->call(QStringLiteral("attachment/start"), start);
    if (!started.succeeded()) {
        co_return started.failure();
    }
    const QString attachmentId = started.value().value(u"attachmentId").toString();
    const qint64 chunkSize = started.value().value(u"chunkSize").toInteger();
    if (attachmentId.isEmpty() || chunkSize <= 0) {
        co_return Failure{.kind = Failure::Kind::Malformed, .message = {}, .data = {}};
    }
    for (qint64 sent = 0; sent < file.data.size();) {
        const QByteArray chunk = file.data.mid(sent, chunkSize);
        const QJsonObject append{{QStringLiteral("attachmentId"), attachmentId},
                                 {QStringLiteral("offset"), sent},
                                 {QStringLiteral("data"), QString::fromLatin1(chunk.toBase64())}};
        const RunnerConnection::Answer appended = co_await connection->call(QStringLiteral("attachment/append"), append);
        if (!appended.succeeded()) {
            co_return appended.failure();
        }
        sent += chunk.size();
        progress(sent);
    }
    const QJsonObject finish{{QStringLiteral("attachmentId"), attachmentId}};
    const RunnerConnection::Answer finished = co_await connection->call(QStringLiteral("attachment/finish"), finish);
    if (!finished.succeeded()) {
        co_return finished.failure();
    }
    co_return attachmentId;
}

QJsonObject promptBlock(const QString& attachmentId, const QString& name) {
    return {{QStringLiteral("type"), QStringLiteral("resource_link")},
            {QStringLiteral("uri"), QString(QStringLiteral("trestle-attachment:") + attachmentId)},
            {QStringLiteral("name"), name}};
}

} // namespace AttachmentUpload
