#include "Composer/PromptAttachment.h"

#include "Protocol/AttachmentUpload.h"
#include "Runners/FailureText.h"
#include "Session/Transcript/TranscriptImages.h"

#include <QBuffer>
#include <QFile>
#include <QFileInfo>
#include <QImage>
#include <QLocale>
#include <QMimeDatabase>
#include <QPointer>
#include <QQmlEngine>

#include <algorithm>
#include <memory>
#include <utility>

PromptAttachment::PromptAttachment(QString name, QString mimeType, qint64 size, QObject* parent)
    : QObject(parent), m_name(std::move(name)), m_mimeType(std::move(mimeType)), m_size(size) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

PromptAttachment* PromptAttachment::file(const QString& path, QObject* parent) {
    const QFileInfo info(path);
    if (!info.isFile() || !info.isReadable()) {
        return nullptr;
    }
    auto* attachment = new PromptAttachment(info.fileName(), QMimeDatabase().mimeTypeForFile(info).name(), info.size(), parent);
    attachment->m_path = info.absoluteFilePath();
    return attachment;
}

PromptAttachment* PromptAttachment::pasted(const QString& name, const QString& mimeType, const QByteArray& data, QObject* parent) {
    auto* attachment = new PromptAttachment(name, mimeType, data.size(), parent);
    attachment->m_data = data;
    return attachment;
}

namespace {

// An image copied as its own bytes, as Quick Look copies one, which attaches as it is.
QString heldImageType(const QMimeData& data) {
    const QStringList formats = data.formats();
    const auto held = std::ranges::find_if(formats, TranscriptImages::draws);
    return held == formats.end() ? QString() : *held;
}

} // namespace

bool PromptAttachment::canRead(const QMimeData& data) {
    const QList<QUrl> urls = data.urls();
    return (!urls.isEmpty() && urls.constFirst().isLocalFile()) || ((data.hasImage() || !heldImageType(data).isEmpty()) && !data.hasText());
}

QList<PromptAttachment*> PromptAttachment::reading(const QMimeData& data, QObject* parent) {
    QList<PromptAttachment*> attachments;
    for (const QUrl& url : data.urls()) {
        if (PromptAttachment* attachment = url.isLocalFile() ? file(url.toLocalFile(), parent) : nullptr) {
            attachments.append(attachment);
        }
    }
    if (!attachments.isEmpty()) {
        return attachments;
    }
    if (data.hasText()) {
        const QString text = data.text();
        if (text.size() > longPasteLength) {
            attachments.append(pasted(tr("Pasted Text.txt"), QStringLiteral("text/plain"), text.toUtf8(), parent));
        }
    } else if (const QString type = heldImageType(data); !type.isEmpty()) {
        const QString suffix = QMimeDatabase().mimeTypeForName(type).preferredSuffix();
        attachments.append(pasted(tr("Pasted Image.%1").arg(suffix), type, data.data(type), parent));
    } else if (data.hasImage()) {
        QByteArray png;
        QBuffer buffer(&png);
        buffer.open(QIODevice::WriteOnly);
        if (qvariant_cast<QImage>(data.imageData()).save(&buffer, "PNG")) {
            attachments.append(pasted(tr("Pasted Image.png"), QStringLiteral("image/png"), png, parent));
        }
    }
    return attachments;
}

QString PromptAttachment::size() const {
    return QLocale().formattedDataSize(m_size);
}

QUrl PromptAttachment::thumbnail() const {
    if (!m_mimeType.startsWith(u"image/")) {
        return {};
    }
    if (!m_path.isEmpty()) {
        return QUrl::fromLocalFile(m_path);
    }
    constexpr int side = 96;
    QByteArray png;
    QBuffer buffer(&png);
    buffer.open(QIODevice::WriteOnly);
    QImage::fromData(m_data).scaled(side, side, Qt::KeepAspectRatioByExpanding, Qt::SmoothTransformation).save(&buffer, "PNG");
    return {QStringLiteral("data:image/png;base64,") + QString::fromLatin1(png.toBase64())};
}

double PromptAttachment::progress() const {
    return m_size > 0 ? static_cast<double>(m_sent) / static_cast<double>(m_size) : 0;
}

QJsonObject PromptAttachment::promptBlock() const {
    return AttachmentUpload::promptBlock(m_attachmentId, m_name);
}

QCoro::Task<std::optional<Failure>> PromptAttachment::upload(RunnerConnection::Ptr connection, QString sessionId) {
    if (!m_attachmentId.isEmpty()) {
        co_return std::nullopt;
    }
    const QPointer<PromptAttachment> self = this;
    AttachmentUpload::File sending{.name = m_name, .mimeType = m_mimeType, .data = m_data};
    // Mapped, so a large file isn't read into memory, and open until the upload ends.
    const auto source = std::make_shared<QFile>(m_path);
    if (!m_path.isEmpty()) {
        const bool isOpen = source->open(QIODevice::ReadOnly);
        const uchar* mapped = isOpen && source->size() > 0 ? source->map(0, source->size()) : nullptr;
        if (!isOpen || (source->size() > 0 && mapped == nullptr)) {
            m_failure = tr("The file can’t be read anymore.");
            emit changed();
            co_return Failure{.kind = Failure::Kind::Refused, .message = m_failure, .data = {}};
        }
        sending.data = QByteArray::fromRawData(reinterpret_cast<const char*>(mapped), source->size());
    }
    m_failure.clear();
    m_sent = 0;
    m_isUploading = true;
    emit changed();
    const std::function<void(qint64)> progress = [self](qint64 sent) {
        if (!self.isNull()) {
            self->m_sent = sent;
            emit self->changed();
        }
    };
    const Outcome<QString> uploaded = co_await AttachmentUpload::send(connection, sessionId, sending, progress);
    if (!self.isNull()) {
        m_isUploading = false;
        if (uploaded.succeeded()) {
            m_attachmentId = uploaded.value();
        } else {
            m_failure = describeFailure(uploaded.failure());
        }
        emit changed();
    }
    co_return uploaded.succeeded() ? std::nullopt : std::optional(uploaded.failure());
}
