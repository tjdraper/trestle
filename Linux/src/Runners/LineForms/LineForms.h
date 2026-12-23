#pragma once

#include "Protocol/RunnerConnection.h"
#include "Session/Bar/FormAnswers.h"

#include <QCoro/QCoroTask>
#include <QList>
#include <QObject>
#include <QPointer>
#include <QString>
#include <QtQmlIntegration>

#include <functional>

class LineForms;

// A form outside any session, such as an MCP server's login, which no tab shows (spec §10). It's
// answered from the runner's page in Settings, and only by a person's own click there.
class LineForm : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A runner's line forms make these")

    Q_PROPERTY(QString lineName READ lineName CONSTANT)
    Q_PROPERTY(QString message READ message CONSTANT)
    Q_PROPERTY(bool isUrl READ isUrl CONSTANT)
    // The whole address, or empty when it isn't one to open.
    Q_PROPERTY(QString url READ url CONSTANT)
    Q_PROPERTY(FormAnswers* answers READ answers CONSTANT)
    Q_PROPERTY(QString failure READ failure NOTIFY failureChanged)

public:
    LineForm(LineForms& forms, QString lineName, PersonRequest request);

    [[nodiscard]] QString formId() const { return m_request.requestId; }
    [[nodiscard]] QString lineName() const { return m_lineName; }
    [[nodiscard]] QString message() const { return FormAnswers::message(m_request.request); }
    [[nodiscard]] bool isUrl() const { return m_request.request.value(u"mode").toString() == u"url"; }
    [[nodiscard]] QString url() const { return FormAnswers::openableUrl(m_request.request); }
    [[nodiscard]] FormAnswers* answers() const { return m_answers; }
    [[nodiscard]] QString failure() const { return m_failure; }
    void fail(const QString& failure);

    Q_INVOKABLE void submit();
    Q_INVOKABLE void skip();
    // Opens the page in the browser, and accepts the form.
    Q_INVOKABLE void openUrl();

signals:
    void failureChanged();

private:
    LineForms& m_forms;
    QString m_lineName;
    PersonRequest m_request;
    FormAnswers* m_answers;
    QString m_failure;
};

// The forms outside any session one runner's lines are waiting on, oldest first.
class LineForms : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A runner's link has one")

    Q_PROPERTY(QList<LineForm*> forms READ forms NOTIFY changed)
    Q_PROPERTY(bool hasForms READ hasForms NOTIFY changed)

public:
    using Connection = std::function<RunnerConnection::Ptr()>;
    using LineName = std::function<QString(const QString& lineId)>;

    LineForms(Connection connection, LineName lineName, QObject* parent = nullptr);

    // Takes the runner's own list on connecting, which drops any answered while the app was away. A
    // runner older than the list refuses it, and the forms it sent before are kept.
    void load(const RunnerConnection::Ptr& connection);
    void receive(const RunnerNotification::Any& notification);
    [[nodiscard]] QList<LineForm*> forms() const { return m_forms; }
    [[nodiscard]] bool hasForms() const { return !m_forms.isEmpty(); }

    // Only for a person's own choice in the app (spec §5).
    void answer(LineForm* form, const QString& action, const QJsonObject& content);

signals:
    void changed();
    void asked(const QString& formId, const QString& lineName);
    // Answered, here or elsewhere, or gone from the runner.
    void settled(const QString& formId);

private:
    QCoro::Task<> sendAnswer(QPointer<LineForm> form, QString action, QJsonObject content);
    void replace(const QList<RunnerNotification::LineFormAsked>& listed);
    [[nodiscard]] LineForm* find(const QString& formId) const;
    void remove(const QString& formId);

    Connection m_connection;
    LineName m_lineName;
    QList<LineForm*> m_forms;
};
