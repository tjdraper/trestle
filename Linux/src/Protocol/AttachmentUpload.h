#pragma once

#include "Protocol/RunnerConnection.h"

#include <QByteArray>
#include <QCoro/QCoroTask>
#include <QString>

#include <functional>

// Uploading a file to a session, in the chunks the runner asks for (spec §11).
namespace AttachmentUpload {

struct File {
    QString name;
    QString mimeType;
    QByteArray data;
};

// The runner's ID for the file. `progress` gets the bytes sent after each chunk. A file the runner
// refuses, such as one too large, fails before any of it is sent.
[[nodiscard]] QCoro::Task<Outcome<QString>> send(RunnerConnection::Ptr connection, QString sessionId, File file,
                                                 std::function<void(qint64)> progress);

// How a prompt names an uploaded file. The runner replaces it with what the line gets.
[[nodiscard]] QJsonObject promptBlock(const QString& attachmentId, const QString& name);

} // namespace AttachmentUpload
