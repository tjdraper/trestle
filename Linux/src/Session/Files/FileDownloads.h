#pragma once

#include "Protocol/RunnerConnection.h"

#include <QCoro/QCoroTask>
#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

#include <optional>

// One file being read from a runner, or one that couldn't be used, and why.
class FileDownload {
    Q_GADGET
    QML_VALUE_TYPE(fileDownload)

    Q_PROPERTY(int downloadId MEMBER id)
    Q_PROPERTY(QString name MEMBER name)
    // Empty while it's being read.
    Q_PROPERTY(QString failure MEMBER failure)
    // From 0 to 1, or below 0 before its size is known.
    Q_PROPERTY(double fraction READ fraction)
    Q_PROPERTY(QString amount READ amount)

public:
    int id = 0;
    QString sessionId;
    QString name;
    QString failure;
    qint64 size = -1;
    qint64 received = 0;

    [[nodiscard]] double fraction() const { return size > 0 ? static_cast<double>(received) / static_cast<double>(size) : -1; }
    [[nodiscard]] QString amount() const;

    bool operator==(const FileDownload&) const = default;
};

// Files read from a session's runner for a person, with their progress, and the reasons any couldn't
// be read. Kept by the app rather than a tab, so a download keeps going when its tab closes.
class FileDownloads : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

public:
    // `folder` holds the files for a day, long enough for the app each opened in to be done with it.
    explicit FileDownloads(QString folder, QObject* parent = nullptr);

    Q_INVOKABLE [[nodiscard]] QList<FileDownload> of(const QString& sessionId) const;
    Q_INVOKABLE void cancel(int id);

    // Where the file is once all of it has arrived, or none when it couldn't be read or was cancelled.
    [[nodiscard]] QCoro::Task<std::optional<QString>> download(QString path, QString sessionId, RunnerConnection::Ptr connection);
    // Shows why a file couldn't be used, as a download that failed.
    void fail(const QString& name, const QString& sessionId, const QString& message);
    // Writes bytes the app holds to a file another app can open, or empty when that failed.
    [[nodiscard]] QString keep(const QString& name, const QByteArray& data);

signals:
    void changed();

private:
    [[nodiscard]] FileDownload* find(int id);
    void remove(int id);
    // A folder of its own for each file, so two files of the same name never collide. Empty when it
    // can't be made.
    [[nodiscard]] QString newLocation(const QString& name) const;
    void clearOld() const;

    QString m_folder;
    QList<FileDownload> m_downloads;
    int m_lastId = 0;
};
