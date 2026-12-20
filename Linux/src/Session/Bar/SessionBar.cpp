#include "Session/Bar/SessionBar.h"

#include "Runners/FailureText.h"

#include <QDesktopServices>
#include <QJsonArray>
#include <QJsonDocument>
#include <QUrl>

#include <algorithm>
#include <chrono>

using namespace std::chrono_literals;

SessionBar::SessionBar(SessionFollower& follower, QObject* parent) : QObject(parent), m_follower(follower) {
    m_noteEnds.setSingleShot(true);
    m_noteEnds.setInterval(4s);
    connect(&m_noteEnds, &QTimer::timeout, &m_follower, &SessionFollower::forgetAnswer);
    connect(&m_follower, &SessionFollower::changed, this, &SessionBar::update);
    update();
}

void SessionBar::update() {
    if (m_follower.link() != m_watched) {
        if (m_watched != nullptr) {
            m_watched->disconnect(this);
        }
        m_watched = m_follower.link();
        if (m_watched != nullptr) {
            connect(m_watched, &RunnerLink::loginChanged, this, &SessionBar::update);
        }
    }
    LineLogin* login = isLoggingIn() ? m_watched->login() : nullptr;
    if (login != nullptr && login != m_login) {
        m_login = login;
        connect(login, &LineLogin::changed, this, [this, login] {
            if (login->state() == LineLogin::State::Succeeded) {
                m_follower.loginSucceeded();
            }
        });
    }
    if (m_follower.waiting() != m_shown) {
        m_shown = m_follower.waiting();
        m_index = std::clamp(m_index, 0, std::max(0, count() - 1));
        m_failure.clear();
        for (const QString& formId : m_answers.keys()) {
            if (std::ranges::find(m_shown, formId, &PersonRequest::requestId) == m_shown.end()) {
                m_answers.take(formId)->deleteLater();
            }
        }
        emit requestChanged();
    }
    if (m_follower.state() != m_state) {
        m_state = m_follower.state();
        m_failure.clear();
    }
    if (!note().isEmpty() && !m_noteEnds.isActive()) {
        m_noteEnds.start();
    }
    emit changed();
}

bool SessionBar::isLoggingIn() const {
    const RunnerLink* runner = m_follower.link();
    const std::optional<Line> line = m_follower.line();
    return runner != nullptr && line && runner->login() != nullptr && runner->loginLineId() == line->lineId;
}

SessionBar::Shows SessionBar::shows() const {
    if (m_follower.state() == SessionState::HeldByTerminal) {
        return Shows::Terminal;
    }
    if (isLoggingIn()) {
        return Shows::Login;
    }
    // Only once the line or a turn says so, since a line that can't report its login says unknown until
    // a request fails.
    const std::optional<Line> line = m_follower.line();
    if (line && (line->login == Line::Login::Unauthenticated || m_follower.needsLogin())) {
        return Shows::LoginNeeded;
    }
    if (const PersonRequest* showing = request()) {
        if (showing->kind == PersonRequest::Kind::Permission) {
            return Shows::Permission;
        }
        return showing->request.value(u"mode").toString() == u"url" ? Shows::UrlForm : Shows::Form;
    }
    return note().isEmpty() ? Shows::Nothing : Shows::AnsweredElsewhere;
}

QString SessionBar::runnerName() const {
    return m_follower.link() == nullptr ? QString() : m_follower.link()->name();
}

QString SessionBar::lineName() const {
    return m_follower.line().value_or(Line()).name;
}

void SessionBar::setIndex(int index) {
    if (index != m_index && index >= 0 && index < count()) {
        m_index = index;
        m_failure.clear();
        emit requestChanged();
        emit changed();
    }
}

const PersonRequest* SessionBar::request() const {
    return m_index < m_shown.size() ? &m_shown.at(m_index) : nullptr;
}

QJsonObject SessionBar::toolCall() const {
    return request() == nullptr ? QJsonObject() : request()->request.value(u"toolCall").toObject();
}

QString SessionBar::title() const {
    const QString kind = toolCall().value(u"kind").toString();
    const QString title = toolCall().value(u"title").toString();
    return kind.isEmpty() ? title : QStringLiteral("%1 (%2)").arg(title, kind).trimmed();
}

QString SessionBar::input() const {
    const QJsonValue raw = toolCall().value(u"rawInput");
    if (raw.isUndefined() || raw.isNull()) {
        return {};
    }
    const QJsonObject fields = raw.toObject();
    if (fields.value(u"command").isString()) {
        return fields.value(u"command").toString();
    }
    if (raw.isString()) {
        return raw.toString();
    }
    const QJsonDocument document = raw.isArray() ? QJsonDocument(raw.toArray()) : QJsonDocument(fields);
    return QString::fromUtf8(document.toJson()).trimmed();
}

QStringList SessionBar::paths() const {
    QStringList paths;
    for (const auto& location : toolCall().value(u"locations").toArray()) {
        paths.append(location.toObject().value(u"path").toString());
    }
    paths.removeAll(QString());
    return paths;
}

QList<PermissionOption> SessionBar::options() const {
    QList<PermissionOption> options;
    if (request() == nullptr) {
        return options;
    }
    bool hasDefault = false;
    bool hasCancel = false;
    for (const auto& value : request()->request.value(u"options").toArray()) {
        const QJsonObject offered = value.toObject();
        const QString kind = offered.value(u"kind").toString();
        PermissionOption option{.id = offered.value(u"optionId").toString(), .name = offered.value(u"name").toString()};
        if (option.id.isEmpty()) {
            continue;
        }
        option.isDefault = !hasDefault && kind.startsWith(u"allow");
        option.isCancel = !hasCancel && kind.startsWith(u"reject");
        hasDefault = hasDefault || option.isDefault;
        hasCancel = hasCancel || option.isCancel;
        options.append(option);
    }
    return options;
}

QString SessionBar::message() const {
    if (request() == nullptr || request()->kind != PersonRequest::Kind::Form) {
        return {};
    }
    QString message = request()->request.value(u"message").toString();
    if (request()->request.value(u"mode").toString() == u"url") {
        return message;
    }
    const QList<FormQuestion> questions = FormQuestion::all(request()->request);
    const bool repeatsIt = std::ranges::find(questions, message, &FormQuestion::text) != questions.end();
    const bool hasTexts = questions.size() > 1 && std::ranges::all_of(questions, [](const FormQuestion& question) {
                              return question.text != question.header && question.text != question.id;
                          });
    return repeatsIt || hasTexts ? QString() : message;
}

FormAnswers* SessionBar::answers() {
    if (request() == nullptr || request()->kind != PersonRequest::Kind::Form) {
        return nullptr;
    }
    FormAnswers*& answers = m_answers[request()->requestId];
    if (answers == nullptr) {
        answers = new FormAnswers(request()->request, this);
    }
    return answers;
}

QString SessionBar::url() const {
    const QString address = request() == nullptr ? QString() : request()->request.value(u"url").toString();
    const QUrl url(address);
    return url.isValid() && url.scheme() == u"https" && !url.host().isEmpty() ? address : QString();
}

void SessionBar::answerPermission(const QString& optionId) {
    if (shows() == Shows::Permission) {
        act(SessionSending::answerPermission(&m_follower, request()->requestId, optionId));
    }
}

void SessionBar::submitForm() {
    if (shows() == Shows::Form && answers()->unanswered() == 0) {
        act(SessionSending::answerForm(&m_follower, request()->requestId, QStringLiteral("accept"), answers()->content()));
    }
}

void SessionBar::skipForm() {
    if (shows() == Shows::Form || shows() == Shows::UrlForm) {
        act(SessionSending::answerForm(&m_follower, request()->requestId, QStringLiteral("decline"), {}));
    }
}

void SessionBar::openUrl() {
    if (shows() == Shows::UrlForm && !url().isEmpty()) {
        QDesktopServices::openUrl(QUrl(url()));
        act(SessionSending::answerForm(&m_follower, request()->requestId, QStringLiteral("accept"), {}));
    }
}

QCoro::Task<> SessionBar::act(SessionSending::Sent sending) {
    const QPointer<SessionBar> self = this;
    m_failure.clear();
    emit changed();
    const std::optional<Failure> failure = co_await sending;
    if (failure && !self.isNull()) {
        m_failure = describeFailure(*failure);
        emit changed();
    }
}

void SessionBar::takeOver() {
    if (shows() == Shows::Terminal) {
        askToTakeOver();
    }
}

QCoro::Task<> SessionBar::askToTakeOver() {
    const QPointer<SessionBar> self = this;
    m_failure.clear();
    emit changed();
    const std::optional<Failure> failure = co_await SessionSending::takeOver(&m_follower);
    if (failure && !self.isNull()) {
        m_failure = failure->isRefusal(ErrorCode::heldByTerminal)
                        ? tr("The terminal still has this session open. Quit Claude in the terminal, then take over.")
                        : describeFailure(*failure);
        emit changed();
    }
}

void SessionBar::logIn() {
    if (const std::optional<Line> line = m_follower.line(); line && m_follower.link() != nullptr) {
        m_follower.link()->startLogin(line->lineId);
    }
}
