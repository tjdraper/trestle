#include "Fixture.h"

#include <QDir>
#include <QFile>
#include <QJsonArray>
#include <QJsonDocument>

Fixture Fixture::load(const QString& name) {
    QFile file(QDir(QStringLiteral(FIXTURES)).filePath(name));
    Fixture fixture;
    if (!file.open(QIODevice::ReadOnly)) {
        return fixture;
    }
    for (const auto& value : QJsonDocument::fromJson(file.readAll()).object().value(u"exchange").toArray()) {
        const QJsonObject step = value.toObject();
        fixture.exchange.append({.connection = step.value(u"connection").toString(),
                                 .isFromRunner = step.value(u"from").toString() == u"runner",
                                 .message = step.value(u"message").toObject()});
    }
    return fixture;
}

QStringList Fixture::names() {
    return QDir(QStringLiteral(FIXTURES)).entryList({QStringLiteral("*.json")}, QDir::Files, QDir::Name);
}

FixtureTransport::FixtureTransport(const Fixture& fixture, const QString& connection) {
    for (const Fixture::Step& step : fixture.exchange) {
        if (step.connection == connection) {
            m_steps.append(step);
        }
    }
}

void FixtureTransport::send(const QByteArray& message) {
    const QJsonObject request = QJsonDocument::fromJson(message).object();
    sent.append(request);
    if (m_steps.isEmpty() || m_steps.constFirst().isFromRunner ||
        m_steps.constFirst().message.value(u"method") != request.value(u"method")) {
        mismatch = request.value(u"method").toString();
        close();
        return;
    }
    const QJsonValue scripted = m_steps.takeFirst().message.value(u"id");
    QList<QByteArray> answers;
    while (!m_steps.isEmpty() && m_steps.constFirst().isFromRunner) {
        QJsonObject answer = m_steps.takeFirst().message;
        if (!answer.contains(u"method") && answer.value(u"id") == scripted) {
            answer.insert(u"id", request.value(u"id"));
        }
        answers.append(QJsonDocument(answer).toJson(QJsonDocument::Compact));
    }
    // From the event loop, as a socket's would come.
    QMetaObject::invokeMethod(this, [this, answers] { emit received(answers); }, Qt::QueuedConnection);
}

void FixtureTransport::close() {
    if (!m_isClosed) {
        m_isClosed = true;
        emit closed();
    }
}
