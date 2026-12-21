#pragma once

#include "Session/Bar/FormQuestion.h"

#include <QHash>
#include <QJsonObject>
#include <QJsonValue>
#include <QObject>
#include <QSet>
#include <QStringList>
#include <QtQmlIntegration>

// What a person has answered so far in one form, and which card they're on. Its session's tab keeps it
// until the form is answered, so switching tabs or moving one loses nothing.
class FormAnswers : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A session's bar makes these")

    Q_PROPERTY(QList<FormQuestion> questions READ questions CONSTANT)
    // The card showing, where one past the last question is the summary.
    Q_PROPERTY(int card READ card WRITE setCard NOTIFY cardChanged)
    // How many questions still need an answer.
    Q_PROPERTY(int unanswered READ unanswered NOTIFY changed)

public:
    explicit FormAnswers(const QJsonObject& request, QObject* parent = nullptr);

    // A form's own message, unless its questions already say it. `request` is ACP's `elicitation/create`.
    [[nodiscard]] static QString message(const QJsonObject& request);
    // A URL form's whole address, or empty when it isn't one to open.
    [[nodiscard]] static QString openableUrl(const QJsonObject& request);

    [[nodiscard]] const QList<FormQuestion>& questions() const { return m_questions; }
    [[nodiscard]] int card() const { return m_card; }
    void setCard(int card);
    [[nodiscard]] int unanswered() const;

    // Each takes the number of a question, and of one of its choices.
    Q_INVOKABLE [[nodiscard]] bool isPicked(int question, int choice) const;
    // A single choice takes the place of any other, and one of several goes on or off.
    Q_INVOKABLE void pick(int question, int choice);
    Q_INVOKABLE [[nodiscard]] bool isChoosingOther(int question) const;
    // Chooses an answer of the person's own, which takes the place of a single choice and joins several.
    Q_INVOKABLE void chooseOther(int question);
    Q_INVOKABLE [[nodiscard]] QString otherText(int question) const;
    Q_INVOKABLE void setOtherText(int question, const QString& text);
    Q_INVOKABLE [[nodiscard]] bool isOn(int question) const;
    Q_INVOKABLE void setOn(int question, bool isOn);
    // A text's or number's answer, as it's typed.
    Q_INVOKABLE [[nodiscard]] QString typed(int question) const;
    Q_INVOKABLE void type(int question, const QString& text);
    // The answer in words, for the summary, or empty before there is one.
    Q_INVOKABLE [[nodiscard]] QString summary(int question) const;
    Q_INVOKABLE [[nodiscard]] bool needsAnswer(int question) const;

    // The form's content for ACP's `accept`, by field key.
    [[nodiscard]] QJsonObject content() const;

signals:
    void changed();
    void cardChanged();

private:
    [[nodiscard]] QString ownAnswer(const FormQuestion& question) const;
    [[nodiscard]] QString summary(const FormQuestion& question) const;

    QList<FormQuestion> m_questions;
    int m_card = 0;
    // By the question's key.
    QHash<QString, QStringList> m_picks;
    QSet<QString> m_choosesOther;
    // Kept while it isn't chosen, in case it's chosen again.
    QHash<QString, QString> m_other;
    QHash<QString, QString> m_typed;
    QHash<QString, QJsonValue> m_values;
};
