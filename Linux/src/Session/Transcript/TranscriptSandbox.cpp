#include "Session/Transcript/TranscriptSandbox.h"

#include <QCoreApplication>
#include <QFileInfo>
#include <QLoggingCategory>

#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcTranscript, "trestle.transcript")

QString userNamespace(const QString& procRoot, const QString& process) {
    return QFileInfo(procRoot + u'/' + process + QStringLiteral("/ns/user")).readSymLink();
}

// The random letters an AppImage's runtime ends its mount folder's name with, such as the
// `piGMMN` of /tmp/.mount_TrestlpiGMMN.
constexpr qsizetype mountSuffixLength = 6;

} // namespace

TranscriptSandbox::TranscriptSandbox(QString procRoot, QString appDir, QString appPath, QObject* parent)
    : QObject(parent), m_procRoot(std::move(procRoot)), m_appDir(std::move(appDir)), m_appPath(std::move(appPath)) {
    if (m_appPath.isEmpty() && QCoreApplication::instance() != nullptr) {
        m_appPath = QCoreApplication::applicationFilePath();
    }
}

std::optional<bool> TranscriptSandbox::hasOwnUserNamespace(const QString& procRoot, qint64 pid) {
    const QString own = userNamespace(procRoot, QStringLiteral("self"));
    const QString page = userNamespace(procRoot, QString::number(pid));
    if (own.isEmpty() || page.isEmpty()) {
        return std::nullopt;
    }
    return own != page;
}

void TranscriptSandbox::check(qint64 pid) {
    if (pid <= 0 || m_isPartial) {
        return;
    }
    const std::optional<bool> isWhole = hasOwnUserNamespace(m_procRoot, pid);
    if (isWhole == true) {
        // `bin/check-appimage` waits for this line.
        qCInfo(lcTranscript) << "A transcript page loaded in the whole sandbox";
    } else if (isWhole == false) {
        qCWarning(lcTranscript) << "A transcript page runs without its namespace sandbox, under its seccomp filter alone";
        m_isPartial = true;
        emit changed();
    }
}

QString TranscriptSandbox::profile() const {
    QString path = m_appPath;
    // An AppImage runs from a folder whose name changes with each launch.
    if (isAppImage() && m_appPath.startsWith(m_appDir + u'/') && m_appDir.size() > mountSuffixLength) {
        path = m_appDir.chopped(mountSuffixLength) + u'*' + m_appPath.mid(m_appDir.size());
    }
    return QStringLiteral("abi <abi/4.0>,\n"
                          "include <tunables/global>\n"
                          "\n"
                          "profile trestle \"%1\" flags=(unconfined) {\n"
                          "  userns,\n"
                          "\n"
                          "  include if exists <local/trestle>\n"
                          "}\n")
        .arg(path);
}
