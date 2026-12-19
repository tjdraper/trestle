#include "Runners/Login/LineLogin.h"

#include <QUrl>

#include <utility>

namespace {

// Only a web page is offered to open, since the link came from the runner.
QString webLink(const QString& text) {
    const QUrl url(text, QUrl::StrictMode);
    return url.isValid() && url.scheme() == u"https" && !url.host().isEmpty() ? url.toString(QUrl::FullyEncoded) : QString();
}

} // namespace

LineLogin::LineLogin(const QString& lineName, const QString& runnerName, QObject* parent)
    : QObject(parent), m_title(tr("Log In to %1 on %2").arg(lineName, runnerName)) {}

void LineLogin::begin(const QString& loginId) {
    m_loginId = loginId;
    const QList<LoginPrompt> prompts = std::exchange(m_earlyPrompts, {});
    const QList<LoginFinished> ends = std::exchange(m_earlyEnds, {});
    for (const LoginPrompt& prompt : prompts) {
        receive(prompt);
    }
    for (const LoginFinished& end : ends) {
        finish(end);
    }
}

void LineLogin::receive(const LoginPrompt& prompt) {
    if (m_loginId.isEmpty()) {
        m_earlyPrompts.append(prompt);
        return;
    }
    if (prompt.loginId != m_loginId) {
        return;
    }
    m_steps.append({.text = prompt.text, .url = webLink(prompt.url)});
    m_expectsInput = prompt.expectsInput;
    m_failure.clear();
    emit changed();
}

void LineLogin::finish(const LoginFinished& finished) {
    if (m_loginId.isEmpty()) {
        m_earlyEnds.append(finished);
        return;
    }
    if (finished.loginId != m_loginId) {
        return;
    }
    switch (finished.result) {
    case LoginFinished::Result::Succeeded:
        m_state = State::Succeeded;
        break;
    case LoginFinished::Result::Cancelled:
        m_state = State::Cancelled;
        break;
    case LoginFinished::Result::Failed:
        m_state = State::Failed;
        m_failure = finished.message.isEmpty() ? tr("The login failed.") : finished.message;
        break;
    }
    emit changed();
}

void LineLogin::fail(const QString& failure) {
    m_failure = failure;
    emit changed();
}
