#include "Session/Bar/FormAnswers.h"

#include <QJsonArray>
#include <QLocale>
#include <QQmlEngine>
#include <QUrl>

#include <algorithm>
#include <cmath>

FormAnswers::FormAnswers(const QJsonObject& request, QObject* parent) : QObject(parent), m_questions(FormQuestion::all(request)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

QString FormAnswers::message(const QJsonObject& request) {
    QString message = request.value(u"message").toString();
    if (request.value(u"mode").toString() == u"url") {
        return message;
    }
    const QList<FormQuestion> questions = FormQuestion::all(request);
    const bool repeatsIt = std::ranges::find(questions, message, &FormQuestion::text) != questions.end();
    const bool hasTexts = questions.size() > 1 && std::ranges::all_of(questions, [](const FormQuestion& question) {
                              return question.text != question.header && question.text != question.id;
                          });
    return repeatsIt || hasTexts ? QString() : message;
}

QString FormAnswers::openableUrl(const QJsonObject& request) {
    const QString address = request.value(u"url").toString();
    const QUrl url(address);
    return url.isValid() && url.scheme() == u"https" && !url.host().isEmpty() ? address : QString();
}

void FormAnswers::setCard(int card) {
    const int last = static_cast<int>(m_questions.size());
    const int shown = std::clamp(card, 0, last);
    if (shown != m_card) {
        m_card = shown;
        emit cardChanged();
    }
}

bool FormAnswers::isPicked(int question, int choice) const {
    const FormQuestion& asked = m_questions.at(question);
    return m_picks.value(asked.id).contains(asked.choices.at(choice).value);
}

void FormAnswers::pick(int question, int choice) {
    const FormQuestion& asked = m_questions.at(question);
    const QString value = asked.choices.at(choice).value;
    QStringList& picked = m_picks[asked.id];
    if (!asked.isMultiple) {
        picked = {value};
        m_choosesOther.remove(asked.id);
    } else if (picked.removeAll(value) == 0) {
        picked.append(value);
    }
    emit changed();
}

bool FormAnswers::isChoosingOther(int question) const {
    return m_choosesOther.contains(m_questions.at(question).id);
}

void FormAnswers::chooseOther(int question) {
    const FormQuestion& asked = m_questions.at(question);
    if (!asked.isMultiple) {
        m_picks.remove(asked.id);
        m_choosesOther.insert(asked.id);
    } else if (!m_choosesOther.remove(asked.id)) {
        m_choosesOther.insert(asked.id);
    }
    emit changed();
}

QString FormAnswers::otherText(int question) const {
    return m_other.value(m_questions.at(question).id);
}

void FormAnswers::setOtherText(int question, const QString& text) {
    m_other.insert(m_questions.at(question).id, text);
    emit changed();
}

bool FormAnswers::isOn(int question) const {
    return m_values.value(m_questions.at(question).id).toBool();
}

void FormAnswers::setOn(int question, bool isOn) {
    m_values.insert(m_questions.at(question).id, isOn);
    emit changed();
}

QString FormAnswers::typed(int question) const {
    return m_typed.value(m_questions.at(question).id);
}

void FormAnswers::type(int question, const QString& text) {
    const FormQuestion& asked = m_questions.at(question);
    m_typed.insert(asked.id, text);
    if (asked.kind == FormQuestion::Kind::Text) {
        if (text.isEmpty()) {
            m_values.remove(asked.id);
        } else {
            m_values.insert(asked.id, text);
        }
    } else {
        bool isNumber = false;
        const double number = QLocale().toDouble(text, &isNumber);
        if (!isNumber) {
            m_values.remove(asked.id);
        } else if (asked.kind == FormQuestion::Kind::Integer) {
            m_values.insert(asked.id, static_cast<qint64>(std::trunc(number)));
        } else {
            m_values.insert(asked.id, number);
        }
    }
    emit changed();
}

QString FormAnswers::ownAnswer(const FormQuestion& question) const {
    return m_choosesOther.contains(question.id) ? m_other.value(question.id).trimmed() : QString();
}

QString FormAnswers::summary(const FormQuestion& question) const {
    if (question.kind == FormQuestion::Kind::Choice) {
        QStringList answers;
        for (const QString& value : m_picks.value(question.id)) {
            const auto found = std::ranges::find(question.choices, value, &FormChoice::value);
            if (found != question.choices.end()) {
                answers.append(found->title);
            }
        }
        answers.append(ownAnswer(question));
        answers.removeAll(QString());
        return answers.join(QStringLiteral(", "));
    }
    const QJsonValue value = m_values.value(question.id, QJsonValue::Undefined);
    if (value.isBool()) {
        return value.toBool() ? tr("Yes") : tr("No");
    }
    return value.isDouble() ? QLocale().toString(value.toDouble(), 'g', QLocale::FloatingPointShortest) : value.toString();
}

QString FormAnswers::summary(int question) const {
    return summary(m_questions.at(question));
}

bool FormAnswers::needsAnswer(int question) const {
    return m_questions.at(question).needsAnswer();
}

int FormAnswers::unanswered() const {
    return static_cast<int>(
        std::ranges::count_if(m_questions, [this](const FormQuestion& each) { return each.needsAnswer() && summary(each).isEmpty(); }));
}

QJsonObject FormAnswers::content() const {
    QJsonObject content;
    for (const FormQuestion& question : m_questions) {
        if (question.kind != FormQuestion::Kind::Choice) {
            if (m_values.contains(question.id)) {
                content.insert(question.id, m_values.value(question.id));
            }
            continue;
        }
        const QStringList picked = m_picks.value(question.id);
        if (!picked.isEmpty()) {
            content.insert(question.id, question.isMultiple ? QJsonValue(QJsonArray::fromStringList(picked)) : picked.constFirst());
        }
        if (const QString own = ownAnswer(question); !own.isEmpty()) {
            content.insert(question.otherId, own);
        }
    }
    return content;
}
