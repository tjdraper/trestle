#pragma once

#include "Session/Files/FileDownloads.h"

#include <QByteArray>
#include <QCoro/QCoroTask>
#include <QObject>
#include <QVariantMap>
#include <QWindow>
#include <QtQmlIntegration>

// The image Quick Look's window shows, and what a person does with it there. Its bytes are drawn only
// by the window's sandboxed page, never by the app's own image code, since an agent can save an image
// from anywhere. Kept by the app, so another image takes the place of the one showing.
class QuickLook : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(QString name READ name NOTIFY changed)
    // Why Open, Save As, or Copy Image didn't work, until the next image.
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    // Larger than an image in the transcript can be, for a screenshot of a large display.
    static constexpr qint64 limit = 50LL * 1024 * 1024;

    explicit QuickLook(FileDownloads& downloads, QObject* parent = nullptr);

    // Whether a path names an image Quick Look draws, by its name alone, for offering it before the file
    // is read.
    [[nodiscard]] static bool isImagePath(const QString& path);
    // Shows the image unless its bytes aren't a PNG, JPEG, GIF, or WebP, whatever its name says, or
    // it's over the limit. `path` is where it is on this computer, if anywhere.
    [[nodiscard]] bool show(const QByteArray& data, const QString& name, const QString& path = {});
    // Reads an image file on this computer and shows it, or says why it can't.
    [[nodiscard]] std::optional<QString> showFile(const QString& path);

    // For the page to draw what's showing.
    Q_INVOKABLE [[nodiscard]] QString showScript() const;
    Q_INVOKABLE [[nodiscard]] QString appearanceScript(bool dark, const QVariantMap& colors) const;
    // Lets go of the image once its window closes.
    Q_INVOKABLE void clear();
    // Under an app ID of its own, so a window manager's rules for the app's other windows, such as
    // ones that put each back where it last was, leave Quick Look to size and place itself.
    Q_INVOKABLE static void bringForward(QWindow* window);

    Q_INVOKABLE void open();
    Q_INVOKABLE void saveAs(QWindow* window);
    Q_INVOKABLE void copy();

    [[nodiscard]] QString name() const { return m_name; }
    [[nodiscard]] QString mimeType() const { return m_mimeType; }
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void changed();
    // The window comes forward with the image.
    void requested();

private:
    QCoro::Task<> save(QPointer<QWindow> window);
    void fail(const QString& message);

    FileDownloads& m_downloads;
    QByteArray m_data;
    QString m_mimeType;
    QString m_name;
    QString m_path;
    QString m_failure;
};
