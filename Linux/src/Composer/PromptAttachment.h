#pragma once

#include "Protocol/RunnerConnection.h"

#include <QByteArray>
#include <QCoro/QCoroTask>
#include <QJsonObject>
#include <QList>
#include <QMimeData>
#include <QObject>
#include <QUrl>
#include <QtQmlIntegration>

#include <optional>

// A file or image waiting in the box to go with the next prompt. It uploads when the prompt is sent,
// since a draft has no session to upload to before then, and keeps what the runner answered, so sending
// again after a failed prompt doesn't upload it twice.
class PromptAttachment : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The composer makes these")

    Q_PROPERTY(QString name READ name CONSTANT)
    // Its size in words.
    Q_PROPERTY(QString size READ size CONSTANT)
    // For an image, something to draw it from, and otherwise empty.
    Q_PROPERTY(QUrl thumbnail READ thumbnail CONSTANT)
    Q_PROPERTY(bool isUploading READ isUploading NOTIFY changed)
    // From 0 to 1.
    Q_PROPERTY(double progress READ progress NOTIFY changed)
    // Why the runner refused it, such as a file too large.
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    // Text pasted longer than this attaches as a file rather than going into the box, where it would
    // bury the prompt. The runner still gives the agent its text (spec §11).
    static constexpr qsizetype longPasteLength = 10000;

    // None for a folder, or a file that can't be read.
    [[nodiscard]] static PromptAttachment* file(const QString& path, QObject* parent);
    [[nodiscard]] static PromptAttachment* pasted(const QString& name, const QString& mimeType, const QByteArray& data, QObject* parent);
    // What's copied or dropped: its files, or else its image, or text long enough to attach. Empty for
    // anything else, which pastes as text.
    [[nodiscard]] static QList<PromptAttachment*> reading(const QMimeData& data, QObject* parent);
    [[nodiscard]] static bool canRead(const QMimeData& data);

    [[nodiscard]] QString name() const { return m_name; }
    [[nodiscard]] QString mimeType() const { return m_mimeType; }
    [[nodiscard]] QString size() const;
    [[nodiscard]] QUrl thumbnail() const;
    // The file itself, or empty for one that was pasted.
    [[nodiscard]] QString path() const { return m_path; }
    [[nodiscard]] QByteArray data() const { return m_data; }
    [[nodiscard]] bool isUploading() const { return m_isUploading; }
    [[nodiscard]] double progress() const;
    [[nodiscard]] QString failure() const { return m_failure; }

    // Uploads it, unless the runner has it already.
    [[nodiscard]] QCoro::Task<std::optional<Failure>> upload(RunnerConnection::Ptr connection, QString sessionId);
    // How the prompt names it, once it's uploaded.
    [[nodiscard]] QJsonObject promptBlock() const;

signals:
    void changed();

private:
    PromptAttachment(QString name, QString mimeType, qint64 size, QObject* parent);

    QString m_name;
    QString m_mimeType;
    qint64 m_size = 0;
    QString m_path;
    QByteArray m_data;
    bool m_isUploading = false;
    qint64 m_sent = 0;
    QString m_attachmentId;
    QString m_failure;
};
