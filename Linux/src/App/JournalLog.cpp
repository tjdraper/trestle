#include "App/JournalLog.h"

#include <QByteArray>
#include <QString>
#include <QtGlobal>
#include <QtLogging>

#include <algorithm>
#include <cstdio>
#include <cstdlib>
#include <iterator>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

namespace {

int journalSocket = -1;
bool alsoStandardError = false;

// The journal's native protocol, so the app needs no libsystemd, and so starts on
// distributions without systemd. https://systemd.io/JOURNAL_NATIVE_PROTOCOL/
void appendField(QByteArray& entry, const QByteArray& name, const QByteArray& value) {
    if (!value.contains('\n')) {
        entry += name + '=' + value + '\n';
        return;
    }
    entry += name + '\n';
    const auto size = static_cast<quint64>(value.size());
    for (unsigned byte = 0; byte < 8; ++byte) {
        entry += static_cast<char>((size >> (byte * 8U)) & 0xffU);
    }
    entry += value + '\n';
}

int priority(QtMsgType type) {
    switch (type) {
    case QtDebugMsg:
        return 7;
    case QtInfoMsg:
        return 6;
    case QtWarningMsg:
        return 4;
    case QtCriticalMsg:
        return 3;
    case QtFatalMsg:
        return 2;
    }
    return 6;
}

bool sendToJournal(QtMsgType type, const QMessageLogContext& context, const QString& message) {
    if (journalSocket < 0) {
        return false;
    }
    QByteArray entry;
    appendField(entry, "MESSAGE", message.toUtf8());
    appendField(entry, "PRIORITY", QByteArray::number(priority(type)));
    appendField(entry, "SYSLOG_IDENTIFIER", "trestle-app");
    if (context.category != nullptr) {
        appendField(entry, "QT_CATEGORY", context.category);
    }
    sockaddr_un address{};
    address.sun_family = AF_UNIX;
    const char path[] = "/run/systemd/journal/socket";
    static_assert(sizeof(path) <= sizeof(address.sun_path));
    std::ranges::copy(path, std::begin(address.sun_path));
    // Entries too large for one datagram would need a memfd; the log never holds output that size.
    return sendto(journalSocket, entry.constData(), entry.size(), MSG_NOSIGNAL, reinterpret_cast<const sockaddr*>(&address),
                  sizeof(address)) >= 0;
}

void handle(QtMsgType type, const QMessageLogContext& context, const QString& message) {
    const bool sent = sendToJournal(type, context, message);
    if (!sent || alsoStandardError) {
        const QByteArray line =
            (context.category != nullptr && qstrcmp(context.category, "default") != 0 ? QByteArray(context.category) + ": "
                                                                                      : QByteArray()) +
            message.toUtf8() + '\n';
        std::fputs(line.constData(), stderr);
    }
    if (type == QtFatalMsg) {
        std::abort();
    }
}

} // namespace

void JournalLog::install() {
    alsoStandardError = qEnvironmentVariableIntValue("QT_FORCE_STDERR_LOGGING") != 0;
    journalSocket = socket(AF_UNIX, SOCK_DGRAM | SOCK_CLOEXEC, 0);
    qInstallMessageHandler(handle);
}
