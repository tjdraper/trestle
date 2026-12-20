#include "Protocol/FileReading.h"

#include <QCoro/QCoroFuture>

namespace {

Failure malformed() {
    return {.kind = Failure::Kind::Malformed, .message = {}, .data = {}};
}

} // namespace

namespace FileReading {

QCoro::Task<Outcome<RunnerFile>> start(RunnerConnection::Ptr connection, QString sessionId, QString path) {
    const QJsonObject params{{QStringLiteral("sessionId"), sessionId}, {QStringLiteral("path"), path}};
    const RunnerConnection::Answer answer = co_await connection->call(QStringLiteral("files/read"), params);
    if (!answer.succeeded()) {
        co_return answer.failure();
    }
    const RunnerFile file{.readId = answer.value().value(u"readId").toString(),
                          .name = answer.value().value(u"name").toString(),
                          .mimeType = answer.value().value(u"mimeType").toString(),
                          .size = answer.value().value(u"size").toInteger(-1)};
    if (file.readId.isEmpty() || file.size < 0) {
        co_return malformed();
    }
    co_return file;
}

QCoro::Task<std::optional<Failure>> read(RunnerConnection::Ptr connection, RunnerFile file,
                                         std::function<bool(const QByteArray&)> receive) {
    for (qint64 offset = 0; offset < file.size;) {
        const QJsonObject params{{QStringLiteral("readId"), file.readId}, {QStringLiteral("offset"), offset}};
        const RunnerConnection::Answer answer = co_await connection->call(QStringLiteral("files/readChunk"), params);
        if (!answer.succeeded()) {
            co_return answer.failure();
        }
        const QByteArray chunk = QByteArray::fromBase64(answer.value().value(u"data").toString().toLatin1());
        if (chunk.isEmpty() || offset + chunk.size() > file.size) {
            co_return malformed();
        }
        offset += chunk.size();
        if (!receive(chunk)) {
            co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
        }
    }
    co_return std::nullopt;
}

} // namespace FileReading
