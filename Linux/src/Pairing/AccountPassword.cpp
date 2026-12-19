#include "Pairing/AccountPassword.h"

#include <QCoro/QCoroProcess>
#include <QFileInfo>
#include <QProcess>
#include <QStringList>

#include <memory>
#include <pwd.h>
#include <unistd.h>

namespace {

// PAM_MAX_RESP_SIZE.
constexpr qsizetype longestPassword = 512;
// PAM_AUTH_ERR, which the helper exits with for a wrong password.
constexpr int wrongPassword = 7;

QString accountName() {
    const passwd* account = getpwuid(getuid());
    return account == nullptr ? QString() : QString::fromLocal8Bit(account->pw_name);
}

} // namespace

namespace AccountPassword {

QCoro::Task<Check> check(const QString& password) {
    // /usr/sbin on Ubuntu, Debian, and Fedora, and /usr/bin on Arch.
    const QStringList helpers{QStringLiteral("/usr/sbin/unix_chkpwd"), QStringLiteral("/usr/bin/unix_chkpwd"),
                              QStringLiteral("/sbin/unix_chkpwd")};
    for (const QString& helper : helpers) {
        if (QFileInfo::exists(helper)) {
            return checkWith(helper, accountName(), password);
        }
    }
    return checkWith({}, accountName(), password);
}

QCoro::Task<Check> checkWith(QString helper, QString account, QString password) {
    // Looked at first, since QCoro waits its whole timeout for a program that can't start.
    if (!QFileInfo(helper).isExecutable() || account.isEmpty()) {
        co_return Check::Unavailable;
    }
    // It takes the password ending with a NUL byte, as pam_unix sends it.
    const QByteArray input = password.toUtf8() + '\0';
    if (password.isEmpty() || password.contains(QChar(u'\0')) || input.size() > longestPassword) {
        co_return Check::Wrong;
    }
    const auto process = std::make_unique<QProcess>();
    process->setProcessEnvironment(QProcessEnvironment());
    const QStringList arguments{account, QStringLiteral("nonull")};
    const bool isStarted = co_await qCoro(process.get()).start(helper, arguments);
    if (!isStarted) {
        co_return Check::Unavailable;
    }
    process->write(input);
    process->closeWriteChannel();
    if (process->state() != QProcess::NotRunning) {
        co_await qCoro(process.get()).waitForFinished(std::chrono::milliseconds(-1));
    }
    if (process->exitStatus() != QProcess::NormalExit) {
        co_return Check::Unavailable;
    }
    if (process->exitCode() == 0) {
        co_return Check::Right;
    }
    co_return process->exitCode() == wrongPassword ? Check::Wrong : Check::Unavailable;
}

} // namespace AccountPassword
