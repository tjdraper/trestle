#include "Session/SessionSending.h"

#include <QCoro/QCoroFuture>

namespace {

Failure closed() {
    return {.kind = Failure::Kind::Closed, .message = {}, .data = {}};
}

SessionSending::Sent ask(QPointer<SessionFollower> follower, QString method, QJsonObject params) {
    if (follower.isNull() || follower->link() == nullptr) {
        co_return closed();
    }
    const RunnerLink::Ptr link = follower->link()->shared_from_this();
    co_return co_await link->ask(method, params);
}

SessionSending::Sent answer(QPointer<SessionFollower> follower, QString requestId, QString method, QJsonObject params) {
    params.insert(u"byPerson", true);
    follower->willAnswer(requestId);
    const std::optional<Failure> failure = co_await ask(follower, method, params);
    if (failure && !follower.isNull()) {
        follower->answerFailed(requestId, *failure);
    }
    // Another device's answer takes the request away, and says so itself.
    co_return failure && failure->isRefusal(ErrorCode::alreadyAnswered) ? std::nullopt : failure;
}

} // namespace

namespace SessionSending {

Sent prompt(QPointer<SessionFollower> follower, Prompt prompt) {
    if (follower.isNull()) {
        co_return closed();
    }
    const QString sessionId = follower->sessionId();
    if (prompt.stopsTurn) {
        const std::optional<Failure> failure = co_await stopTurn(follower);
        if (failure || follower.isNull()) {
            co_return failure.value_or(closed());
        }
    }
    const std::optional<Failure> unopened = co_await follower->openInLine();
    if (unopened || follower.isNull()) {
        co_return unopened.value_or(closed());
    }
    for (const OptionChange& held : std::as_const(prompt.changes)) {
        const std::optional<Failure> failure = co_await change(follower, held);
        if (failure || follower.isNull()) {
            co_return failure.value_or(closed());
        }
    }
    QJsonArray content;
    for (const QPointer<PromptAttachment>& attachment : std::as_const(prompt.attachments)) {
        const RunnerConnection::Ptr connection = follower->link() == nullptr ? nullptr : follower->link()->connection();
        if (attachment.isNull() || !connection) {
            co_return closed();
        }
        const std::optional<Failure> failure = co_await attachment->upload(connection, sessionId);
        if (failure || follower.isNull() || attachment.isNull()) {
            co_return failure.value_or(closed());
        }
        content.append(attachment->promptBlock());
    }
    for (const auto& block : std::as_const(prompt.content)) {
        content.append(block);
    }
    QJsonObject params{
        {QStringLiteral("sessionId"), sessionId}, {QStringLiteral("idempotencyKey"), prompt.key}, {QStringLiteral("prompt"), content}};
    if (prompt.byPerson) {
        params.insert(u"byPerson", true);
    }
    const std::optional<Failure> failure = co_await ask(follower, QStringLiteral("session/prompt"), params);
    if (failure && !follower.isNull()) {
        follower->promptFailed(*failure);
    }
    co_return failure;
}

Sent change(QPointer<SessionFollower> follower, OptionChange change) {
    if (follower.isNull()) {
        co_return closed();
    }
    const bool isMode = change.configId.isEmpty();
    QJsonObject params{{QStringLiteral("sessionId"), follower->sessionId()}};
    if (isMode) {
        params.insert(u"modeId", change.value);
    } else {
        params.insert(u"configId", change.configId);
        params.insert(u"value", change.value);
    }
    if (change.byPerson) {
        params.insert(u"byPerson", true);
    }
    const QString method = isMode ? QStringLiteral("session/setMode") : QStringLiteral("session/setOption");
    const std::optional<Failure> failure = co_await ask(follower, method, params);
    if (!failure && !follower.isNull()) {
        follower->applied(change);
    }
    co_return failure;
}

Sent stopTurn(QPointer<SessionFollower> follower) {
    const QJsonObject params{{QStringLiteral("sessionId"), follower.isNull() ? QString() : follower->sessionId()}};
    co_return co_await ask(follower, QStringLiteral("session/cancel"), params);
}

Sent takeOver(QPointer<SessionFollower> follower) {
    const QJsonObject params{{QStringLiteral("sessionId"), follower.isNull() ? QString() : follower->sessionId()}};
    const std::optional<Failure> failure = co_await ask(follower, QStringLiteral("session/takeOver"), params);
    if (!failure && !follower.isNull()) {
        follower->openedInLine();
    }
    co_return failure;
}

Sent answerPermission(QPointer<SessionFollower> follower, QString permissionId, QString optionId) {
    const QJsonObject outcome{{QStringLiteral("outcome"), QStringLiteral("selected")}, {QStringLiteral("optionId"), optionId}};
    const QJsonObject params{{QStringLiteral("permissionId"), permissionId}, {QStringLiteral("outcome"), outcome}};
    co_return co_await answer(follower, permissionId, QStringLiteral("permission/answer"), params);
}

Sent answerForm(QPointer<SessionFollower> follower, QString formId, QString action, QJsonObject content) {
    QJsonObject response{{QStringLiteral("action"), action}};
    if (!content.isEmpty()) {
        response.insert(u"content", content);
    }
    const QJsonObject params{{QStringLiteral("formId"), formId}, {QStringLiteral("response"), response}};
    co_return co_await answer(follower, formId, QStringLiteral("form/answer"), params);
}

QCoro::Task<> setAside(QPointer<SessionFollower> follower, QList<PersonRequest> waiting) {
    const QString decline = QStringLiteral("decline");
    const QJsonObject nothing;
    for (const PersonRequest& request : std::as_const(waiting)) {
        if (follower.isNull()) {
            co_return;
        }
        if (request.kind == PersonRequest::Kind::Form) {
            co_await answerForm(follower, request.requestId, decline, nothing);
        } else if (const QString deny = request.denyOnceOptionId(); !deny.isEmpty()) {
            co_await answerPermission(follower, request.requestId, deny);
        }
    }
}

} // namespace SessionSending
