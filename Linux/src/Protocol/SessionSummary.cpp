#include "Protocol/SessionSummary.h"

#include "Protocol/JsonReading.h"

#include <QHash>
#include <QJsonArray>

namespace {

SessionState stateNamed(const QString& name) {
    static const QHash<QString, SessionState> states{
        {QStringLiteral("closed"), SessionState::Closed},
        {QStringLiteral("idle"), SessionState::Idle},
        {QStringLiteral("running"), SessionState::Running},
        {QStringLiteral("waitingOnPerson"), SessionState::WaitingOnPerson},
        {QStringLiteral("heldByTerminal"), SessionState::HeldByTerminal},
    };
    return states.value(name, SessionState::Unknown);
}

Project::Access accessNamed(const QString& name) {
    if (name == u"denied") {
        return Project::Access::Denied;
    }
    return name == u"waiting" ? Project::Access::Waiting : Project::Access::Readable;
}

} // namespace

SessionState readSessionState(const QJsonValue& value) {
    return stateNamed(value.toString());
}

QList<BackgroundWork> BackgroundWork::readList(const QJsonValue& value) {
    QList<BackgroundWork> work;
    for (const auto& each : value.toArray()) {
        const QJsonObject json = each.toObject();
        work.append({.name = json.value(u"name").toString(), .taskType = json.value(u"taskType").toString()});
    }
    return work;
}

std::optional<SessionSummary> SessionSummary::read(const QJsonObject& json) {
    const QJsonValue error = json.value(u"error");
    SessionSummary summary{
        .sessionId = json.value(u"sessionId").toString(),
        .lineId = json.value(u"lineId").toString(),
        .projectId = json.value(u"projectId").toString(),
        .cwd = json.value(u"cwd").toString(),
        .title = json.value(u"title").toString(),
        .updatedAt = JsonReading::time(json.value(u"updatedAt")),
        .state = stateNamed(json.value(u"state").toString()),
        .turnStartedAt = JsonReading::time(json.value(u"turnStartedAt")),
        .background = BackgroundWork::readList(json.value(u"background")),
        .stopReason = json.value(u"stopReason").toString(),
        .errorCode = error.isObject() ? std::optional(error.toObject().value(u"code").toInt()) : std::nullopt,
        .pinned = json.value(u"pinned").toBool(),
        .unread = json.value(u"unread").toBool(),
        .archived = json.value(u"archived").toBool(),
        .importedFrom = json.value(u"importedFrom").toString(),
    };
    if (summary.sessionId.isEmpty() || summary.lineId.isEmpty()) {
        return std::nullopt;
    }
    return summary;
}

std::optional<Project> Project::read(const QJsonObject& json) {
    Project project{
        .projectId = json.value(u"projectId").toString(),
        .path = json.value(u"path").toString(),
        .name = json.value(u"name").toString(),
        .updatedAt = JsonReading::time(json.value(u"updatedAt")),
        .favorite = json.value(u"favorite").toBool(),
        .access = accessNamed(json.value(u"access").toString()),
    };
    if (project.projectId.isEmpty() || project.path.isEmpty()) {
        return std::nullopt;
    }
    return project;
}

QList<Project> Project::readList(const QJsonObject& json) {
    QList<Project> projects;
    for (const auto& value : json.value(u"projects").toArray()) {
        if (const std::optional<Project> project = read(value.toObject())) {
            projects.append(*project);
        }
    }
    return projects;
}

std::optional<SearchHit> SearchHit::read(const QJsonObject& json) {
    const std::optional<SessionSummary> session = SessionSummary::read(json.value(u"session").toObject());
    if (!session) {
        return std::nullopt;
    }
    SearchHit hit{.session = *session, .messageId = json.value(u"messageId").toString(), .snippet = {}};
    for (const auto& value : json.value(u"snippet").toArray()) {
        const QJsonObject part = value.toObject();
        hit.snippet.append({.text = part.value(u"text").toString(), .match = part.value(u"match").toBool()});
    }
    return hit;
}

SearchPage SearchPage::read(const QJsonObject& json) {
    SearchPage page{.hits = {}, .indexing = json.value(u"indexing").toBool()};
    for (const auto& value : json.value(u"hits").toArray()) {
        if (const std::optional<SearchHit> hit = SearchHit::read(value.toObject())) {
            page.hits.append(*hit);
        }
    }
    return page;
}

QJsonObject SessionFilter::params() const {
    QJsonObject params;
    if (!projectId.isEmpty()) {
        params.insert(u"projectId", projectId);
    }
    if (!lineId.isEmpty()) {
        params.insert(u"lineId", lineId);
    }
    if (since.isValid()) {
        params.insert(u"since", since.toUTC().toString(Qt::ISODate));
    }
    if (until.isValid()) {
        params.insert(u"until", until.toUTC().toString(Qt::ISODate));
    }
    return params;
}
