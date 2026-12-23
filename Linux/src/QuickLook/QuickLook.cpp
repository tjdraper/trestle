#include "QuickLook/QuickLook.h"

#include "Runners/FailureText.h"
#include "Session/Transcript/TranscriptImages.h"
#include "Shared/PortalFileChooser.h"

#include <QClipboard>
#include <QColor>
#include <QDesktopServices>
#include <QFile>
#include <QFileInfo>
#include <QFont>
#include <QGuiApplication>
#include <QJsonDocument>
#include <QJsonObject>
#include <QMimeData>
#include <QMimeDatabase>
#include <QSaveFile>
#include <QUrl>

namespace {

// A name with the suffix its type has, since an image the transcript drew has none of its own.
QString nameFor(const QString& name, const QMimeType& type) {
    const QFileInfo last(name.section(u'/', -1));
    if (type.suffixes().contains(last.suffix().toLower())) {
        return last.fileName();
    }
    const QString base = last.completeBaseName();
    return (base.isEmpty() ? QuickLook::tr("Image") : base) + u'.' + type.preferredSuffix();
}

QString script(const QJsonObject& message) {
    return QStringLiteral("quickLook.receive(%1)").arg(QString::fromUtf8(QJsonDocument(message).toJson(QJsonDocument::Compact)));
}

QString css(const QColor& color) {
    return QStringLiteral("rgb(%1, %2, %3)").arg(color.red()).arg(color.green()).arg(color.blue());
}

} // namespace

QuickLook::QuickLook(FileDownloads& downloads, QObject* parent) : QObject(parent), m_downloads(downloads) {}

bool QuickLook::isImagePath(const QString& path) {
    static const QStringList suffixes{QStringLiteral("png"), QStringLiteral("jpg"), QStringLiteral("jpeg"), QStringLiteral("gif"),
                                      QStringLiteral("webp")};
    return suffixes.contains(QFileInfo(path).suffix().toLower());
}

bool QuickLook::show(const QByteArray& data, const QString& name, const QString& path) {
    // By its bytes alone, so a file named like an image is still refused when it isn't one.
    const QMimeType type = QMimeDatabase().mimeTypeForData(data);
    if (!TranscriptImages::draws(type.name()) || data.size() > limit) {
        return false;
    }
    m_data = data;
    m_mimeType = type.name();
    m_name = nameFor(name, type);
    m_path = path;
    m_failure.clear();
    emit changed();
    emit requested();
    return true;
}

std::optional<QString> QuickLook::showFile(const QString& path) {
    const QFileInfo info(path);
    if (!info.isFile()) {
        return describeMissingFile(path);
    }
    if (info.size() > limit) {
        return tr("The image is larger than 50 MB.");
    }
    QFile file(path);
    if (!file.open(QIODevice::ReadOnly)) {
        return tr("The file can’t be read.");
    }
    if (!show(file.readAll(), info.fileName(), path)) {
        return TranscriptImages::notAnImage();
    }
    return std::nullopt;
}

QString QuickLook::showScript() const {
    return script({{QStringLiteral("type"), QStringLiteral("show")},
                   {QStringLiteral("data"), QString::fromLatin1(m_data.toBase64())},
                   {QStringLiteral("mimeType"), m_mimeType}});
}

QString QuickLook::appearanceScript(bool dark, const QVariantMap& colors) const {
    const auto role = [&colors](const char* name) { return css(colors.value(QLatin1String(name)).value<QColor>()); };
    const QJsonObject properties{
        {QStringLiteral("--font-body"),
         QString(u'"' + QGuiApplication::font().family().remove(u'"').remove(u'\\') + QStringLiteral("\", sans-serif"))},
        {QStringLiteral("--background"), role("window")},
        {QStringLiteral("--text-secondary"), role("secondaryText")},
    };
    return script({{QStringLiteral("type"), QStringLiteral("appearance")},
                   {QStringLiteral("colorScheme"), dark ? QStringLiteral("dark") : QStringLiteral("light")},
                   {QStringLiteral("properties"), properties}});
}

void QuickLook::bringForward(QWindow* window) {
    // Qt has no app ID for one window, and gives each window the app's desktop file name as it's shown.
    const QString appName = QGuiApplication::desktopFileName();
    QGuiApplication::setDesktopFileName(QStringLiteral("trestle-quick-look"));
    window->show();
    QGuiApplication::setDesktopFileName(appName);
    window->raise();
    window->requestActivate();
}

void QuickLook::clear() {
    m_data.clear();
    m_path.clear();
}

void QuickLook::fail(const QString& message) {
    m_failure = message;
    emit changed();
}

void QuickLook::open() {
    const QString file = !m_path.isEmpty() && QFileInfo::exists(m_path) ? m_path : m_downloads.keep(m_name, m_data);
    if (file.isEmpty() || !QDesktopServices::openUrl(QUrl::fromLocalFile(file))) {
        fail(tr("The image couldn’t be opened."));
    }
}

void QuickLook::saveAs(QWindow* window) {
    save(window);
}

QCoro::Task<> QuickLook::save(QPointer<QWindow> window) {
    const QPointer<QuickLook> self = this;
    const QByteArray data = m_data;
    const PortalFileChooser::SaveRequest request{.title = tr("Save As"), .name = m_name, .acceptLabel = tr("Save"), .currentFolder = {}};
    const std::optional<QString> destination = co_await PortalFileChooser::save(request, window);
    if (!destination || self.isNull()) {
        co_return;
    }
    QSaveFile file(*destination);
    if (!file.open(QIODevice::WriteOnly) || file.write(data) != data.size() || !file.commit()) {
        fail(tr("The image couldn’t be saved there."));
    }
}

// As its own bytes, under its own type, so nothing decodes it on the way.
void QuickLook::copy() {
    auto* copied = new QMimeData;
    copied->setData(m_mimeType, m_data);
    QGuiApplication::clipboard()->setMimeData(copied);
}
