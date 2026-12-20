#pragma once

#include "Protocol/RunnerConnection.h"

#include <QByteArray>
#include <QCoro/QCoroTask>
#include <QString>

#include <functional>

// Reading a file on a runner's computer, such as one a session's agent wrote, which the app does only
// when a person chooses to (spec §7).
namespace FileReading {

struct RunnerFile {
    QString readId;
    QString name;
    QString mimeType;
    qint64 size = 0;
};

// Starts reading the file at `path`, an absolute path there. One that can't be read fails with the
// runner's reason.
[[nodiscard]] QCoro::Task<Outcome<RunnerFile>> start(RunnerConnection::Ptr connection, QString sessionId, QString path);

// Reads all of it, in order. `receive` gets each chunk, and answers false to stop there, which fails
// with `Closed`.
[[nodiscard]] QCoro::Task<std::optional<Failure>> read(RunnerConnection::Ptr connection, RunnerFile file,
                                                       std::function<bool(const QByteArray&)> receive);

} // namespace FileReading
