#include "Runners/LineForms/LineForms.h"

#include "Runners/FailureText.h"

#include <QCoro/QCoroFuture>
#include <QDesktopServices>
#include <QJsonArray>
#include <QLoggingCategory>
#include <QQmlEngine>
#include <QUrl>

#include <algorithm>
#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcLineForms, "trestle.lineforms")

} // namespace

LineForm::LineForm(LineForms& forms, QString lineName, PersonRequest request)
    : QObject(&forms), m_forms(forms), m_lineName(std::move(lineName)), m_request(std::move(request)),
      m_answers(new FormAnswers(m_request.request, this)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

void LineForm::fail(const QString& failure) {
    m_failure = failure;
    emit failureChanged();
}

void LineForm::submit() {
    if (!isUrl() && m_answers->unanswered() == 0) {
        m_forms.answer(this, QStringLiteral("accept"), m_answers->content());
    }
}

void LineForm::skip() {
    m_forms.answer(this, QStringLiteral("decline"), {});
}

void LineForm::openUrl() {
    if (isUrl() && !url().isEmpty()) {
        QDesktopServices::openUrl(QUrl(url()));
        m_forms.answer(this, QStringLiteral("accept"), {});
    }
}

LineForms::LineForms(Connection connection, LineName lineName, QObject* parent)
    : QObject(parent), m_connection(std::move(connection)), m_lineName(std::move(lineName)) {}

void LineForms::load(const RunnerConnection::Ptr& connection) {
    connection->call(QStringLiteral("lineForms/list"), {}, [this](const RunnerConnection::Answer& answer) {
        if (!answer.succeeded() || !answer.value().value(u"forms").isArray()) {
            return;
        }
        QList<RunnerNotification::LineFormAsked> listed;
        for (const auto& value : answer.value().value(u"forms").toArray()) {
            if (const auto form = RunnerNotification::LineFormAsked::read(value.toObject())) {
                listed.append(*form);
            }
        }
        replace(listed);
    });
}

void LineForms::replace(const QList<RunnerNotification::LineFormAsked>& listed) {
    const QList<LineForm*> before = std::exchange(m_forms, {});
    for (const RunnerNotification::LineFormAsked& each : listed) {
        // One that's still waiting keeps the answers a person has begun.
        const auto known = std::ranges::find(before, each.request.requestId, &LineForm::formId);
        m_forms.append(known != before.end() ? *known : new LineForm(*this, m_lineName(each.lineId), each.request));
    }
    if (m_forms == before) {
        return;
    }
    emit changed();
    for (LineForm* form : before) {
        if (!m_forms.contains(form)) {
            form->deleteLater();
            emit settled(form->formId());
        }
    }
}

LineForm* LineForms::find(const QString& formId) const {
    const auto found = std::ranges::find(m_forms, formId, &LineForm::formId);
    return found == m_forms.end() ? nullptr : *found;
}

void LineForms::receive(const RunnerNotification::Any& notification) {
    if (const auto* asked = std::get_if<RunnerNotification::LineFormAsked>(&notification)) {
        if (find(asked->request.requestId) != nullptr) {
            return;
        }
        auto* form = new LineForm(*this, m_lineName(asked->lineId), asked->request);
        m_forms.append(form);
        qCInfo(lcLineForms) << "A line asked a form outside any session," << (form->isUrl() ? "a page to open" : "questions");
        emit changed();
        emit this->asked(form->formId(), form->lineName());
    } else if (const auto* resolved = std::get_if<RunnerNotification::LineFormResolved>(&notification)) {
        remove(resolved->formId);
    }
}

void LineForms::answer(LineForm* form, const QString& action, const QJsonObject& content) {
    form->fail({});
    sendAnswer(form, action, content);
}

QCoro::Task<> LineForms::sendAnswer(QPointer<LineForm> form, QString action, QJsonObject content) {
    const QPointer<LineForms> self = this;
    const RunnerConnection::Ptr connection = m_connection();
    if (!connection) {
        form->fail(describeFailure(Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}}));
        co_return;
    }
    const QString formId = form->formId();
    QJsonObject response{{QStringLiteral("action"), action}};
    if (!content.isEmpty()) {
        response.insert(u"content", content);
    }
    const QJsonObject params{
        {QStringLiteral("formId"), formId}, {QStringLiteral("response"), response}, {QStringLiteral("byPerson"), true}};
    const RunnerConnection::Answer answer = co_await connection->call(QStringLiteral("form/answer"), params);
    if (self.isNull()) {
        co_return;
    }
    const bool isGone =
        !answer.succeeded() && (answer.failure().isRefusal(ErrorCode::notFound) || answer.failure().isRefusal(ErrorCode::alreadyAnswered));
    if (answer.succeeded() || isGone) {
        remove(formId);
    } else if (!form.isNull()) {
        form->fail(describeFailure(answer.failure()));
    }
}

void LineForms::remove(const QString& formId) {
    LineForm* form = find(formId);
    if (form == nullptr) {
        return;
    }
    m_forms.removeOne(form);
    form->deleteLater();
    emit changed();
    emit settled(formId);
}
