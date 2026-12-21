#pragma once

#include "QuickLook/QuickLook.h"
#include "Session/Files/FileDownloads.h"
#include "Session/SessionFollower.h"

#include <QCoro/QCoroTask>
#include <QJsonObject>
#include <QObject>
#include <QWindow>
#include <QtQmlIntegration>

// What a person does with a file a session names: look at it, open, save, or show it, and draw an image
// it saved.
// A file on this computer's runner is used where it is. One on another computer's runner is read with
// `files/read` first, only once a person chooses to (spec §7).
class SessionFiles : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A session's tab has one")

public:
    SessionFiles(SessionFollower& follower, FileDownloads& downloads, QuickLook& quickLook, QObject* parent = nullptr);

    // Only for an image Quick Look draws.
    Q_INVOKABLE void quickLook(const QString& path);
    Q_INVOKABLE [[nodiscard]] bool isImage(const QString& path) const { return QuickLook::isImagePath(path); }

    // In the app the desktop opens such files with.
    Q_INVOKABLE void open(const QString& path);
    Q_INVOKABLE void saveAs(const QString& path, QWindow* window);
    // Only for a file on this computer.
    Q_INVOKABLE void showInFiles(const QString& path);
    Q_INVOKABLE void copyPath(const QString& path) const;
    // The absolute path on the runner, since an agent names files relative to the session's folder.
    Q_INVOKABLE [[nodiscard]] QString resolve(const QString& path) const;
    Q_INVOKABLE [[nodiscard]] bool isOnThisComputer() const;

    // Shows an image the transcript drew in Quick Look, from the bytes it holds.
    void previewImage(const QByteArray& data, const QString& name);
    // The page's `imageLoaded` or `imageFailed` message for an image file a person chose to load.
    [[nodiscard]] QCoro::Task<QJsonObject> loadImage(QString requestId, QString path);

private:
    QCoro::Task<> fetchAndLook(QString path);
    QCoro::Task<> fetchAndOpen(QString path);
    QCoro::Task<> fetchAndSave(QString path, QPointer<QWindow> window);
    // The file on this computer, downloaded when it isn't here. None once it has said why it can't be.
    [[nodiscard]] QCoro::Task<std::optional<QString>> fetch(QString path);
    void fail(const QString& path, const QString& message);

    SessionFollower& m_follower;
    FileDownloads& m_downloads;
    QuickLook& m_quickLook;
};
