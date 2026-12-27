#include "Session/SessionItem.h"

#include "Protocol/SessionLink.h"

#include <QCoreApplication>

#include <algorithm>

namespace {

QString quoted(const QString& path) {
    return u'\'' + QString(path).replace(u'\'', QStringLiteral("'\\''")) + u'\'';
}

} // namespace

QString SessionItem::location() const {
    const std::optional<Project> project = link->sessions().project(summary.projectId);
    QStringList parts{link->name(), project ? project->name : summary.cwd};
    if (!summary.importedFrom.isEmpty()) {
        parts.append(QCoreApplication::translate("SessionItem", "Imported from %1").arg(summary.importedFrom));
    }
    parts.removeAll(QString());
    return parts.join(QStringLiteral(" · "));
}

QString SessionItem::resumeCommand() const {
    const QString prefix = QStringLiteral("claude:");
    if (summary.lineId != u"claude" || !summary.sessionId.startsWith(prefix) || summary.cwd.isEmpty()) {
        return {};
    }
    return QStringLiteral("cd %1 && claude --resume %2").arg(quoted(summary.cwd), summary.sessionId.mid(prefix.size()));
}

QString SessionItem::sessionLink() const {
    return SessionLink::text(link->pin(), summary.sessionId);
}

QString SessionItem::titleOf(const SessionSummary& summary) {
    const QString title = summary.title.simplified();
    return title.isEmpty() ? QCoreApplication::translate("SessionItem", "Untitled Session") : title;
}

QList<SessionItem> SessionItem::all(const QList<RunnerLink*>& links) {
    QList<SessionItem> items;
    for (RunnerLink* link : links) {
        for (const SessionSummary& summary : link->sessions().byId()) {
            items.append({.link = link->shared_from_this(), .summary = summary});
        }
    }
    std::ranges::sort(items, [](const SessionItem& left, const SessionItem& right) {
        if (left.summary.updatedAt != right.summary.updatedAt) {
            return left.summary.updatedAt > right.summary.updatedAt;
        }
        return left.summary.sessionId < right.summary.sessionId;
    });
    return items;
}
