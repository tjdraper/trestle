#pragma once

#include <QObject>
#include <QString>
#include <QtQmlIntegration>

#include <optional>

// Whether the transcript's pages run in Chromium's whole sandbox. Where a system keeps apps from making
// user namespaces, as Ubuntu 23.10 and later do through AppArmor, Chromium runs a page under its seccomp
// filter alone and says nothing, so this compares a page's user namespace with the app's own. An
// AppArmor profile for the app turns the rest on; the sandbox is never turned off.
class TranscriptSandbox : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(bool isPartial READ isPartial NOTIFY changed)
    Q_PROPERTY(bool isAppImage READ isAppImage CONSTANT)
    Q_PROPERTY(QString profile READ profile CONSTANT)
    Q_PROPERTY(QString profilePath READ profilePath CONSTANT)

public:
    // Tests pass a folder laid out as /proc is, and their own app's paths.
    explicit TranscriptSandbox(QString procRoot = QStringLiteral("/proc"), QString appDir = qEnvironmentVariable("APPDIR"),
                               QString appPath = {}, QObject* parent = nullptr);

    // Called with each page’s process once it has loaded.
    Q_INVOKABLE void check(qint64 pid);

    [[nodiscard]] bool isPartial() const { return m_isPartial; }
    [[nodiscard]] bool isAppImage() const { return !m_appDir.isEmpty(); }
    [[nodiscard]] QString profile() const;
    [[nodiscard]] static QString profilePath() { return QStringLiteral("/etc/apparmor.d/trestle"); }

    // Whether the process has a user namespace of its own, or nothing when /proc won't say.
    [[nodiscard]] static std::optional<bool> hasOwnUserNamespace(const QString& procRoot, qint64 pid);

signals:
    void changed();

private:
    QString m_procRoot;
    QString m_appDir;
    QString m_appPath;
    bool m_isPartial = false;
};
