#include "Session/Bar/FormQuestion.h"

#include <QJsonArray>
#include <QSet>

#include <algorithm>
#include <utility>

namespace {

const QString otherSuffix = QStringLiteral("_custom");

// Titled choices from `oneOf` or `anyOf`, or plain ones from `enum`, with the older `enumNames` titling
// them when it's there.
QList<FormChoice> choicesIn(const QJsonObject& schema) {
    QList<FormChoice> choices;
    for (const QString& key : {QStringLiteral("oneOf"), QStringLiteral("anyOf")}) {
        for (const auto& value : schema.value(key).toArray()) {
            const QJsonObject option = value.toObject();
            if (option.value(u"const").isString()) {
                const QString answer = option.value(u"const").toString();
                choices.append(
                    {.value = answer, .title = option.value(u"title").toString(answer), .detail = option.value(u"description").toString()});
            }
        }
        if (!choices.isEmpty()) {
            return choices;
        }
    }
    const QJsonArray names = schema.value(u"enumNames").toArray();
    const QJsonArray values = schema.value(u"enum").toArray();
    for (qsizetype index = 0; index < values.size(); ++index) {
        if (values.at(index).isString()) {
            const QString answer = values.at(index).toString();
            choices.append({.value = answer, .title = names.at(index).toString(answer), .detail = {}});
        }
    }
    return choices;
}

// `question_2` before `question_10`, since JSON objects keep no order. By hand, since QCollator compares
// numbers only in some locales.
bool comesBefore(const QString& left, const QString& right) {
    const auto split = [](const QString& key) {
        qsizetype digits = key.size();
        while (digits > 0 && key.at(digits - 1).isDigit()) {
            --digits;
        }
        return std::pair(key.first(digits), key.sliced(digits).toULongLong());
    };
    const auto first = split(left);
    const auto second = split(right);
    return first == second ? left < right : first < second;
}

void readKind(const QJsonObject& property, FormQuestion& question) {
    const QString type = property.value(u"type").toString();
    question.choices = choicesIn(property);
    if (question.choices.isEmpty() && type == u"array") {
        question.choices = choicesIn(property.value(u"items").toObject());
        question.isMultiple = !question.choices.isEmpty();
    }
    if (!question.choices.isEmpty()) {
        question.kind = FormQuestion::Kind::Choice;
    } else if (type == u"boolean") {
        question.kind = FormQuestion::Kind::Toggle;
    } else if (type == u"number") {
        question.kind = FormQuestion::Kind::Number;
    } else if (type == u"integer") {
        question.kind = FormQuestion::Kind::Integer;
    }
}

} // namespace

QList<FormQuestion> FormQuestion::all(const QJsonObject& request) {
    const QJsonObject schema = request.value(u"requestedSchema").toObject();
    const QJsonObject properties = schema.value(u"properties").toObject();
    QSet<QString> required;
    for (const auto& name : schema.value(u"required").toArray()) {
        required.insert(name.toString());
    }
    QStringList keys = properties.keys();
    std::ranges::sort(keys, comesBefore);
    QList<FormQuestion> questions;
    QSet<QString> others;
    for (const QString& key : std::as_const(keys)) {
        const QJsonObject property = properties.value(key).toObject();
        FormQuestion question{.id = key,
                              .header = property.value(u"title").toString(),
                              .text = property.value(u"description").toString(),
                              .choices = {},
                              .otherId = {},
                              .isRequired = required.contains(key)};
        readKind(property, question);
        if (question.kind == Kind::Choice && properties.contains(key + otherSuffix)) {
            question.otherId = key + otherSuffix;
            others.insert(question.otherId);
        }
        questions.append(question);
    }
    questions.removeIf([&others](const FormQuestion& question) { return others.contains(question.id); });
    for (FormQuestion& question : questions) {
        if (question.text.isEmpty() && questions.size() == 1) {
            question.text = request.value(u"message").toString();
        }
        if (question.text.isEmpty()) {
            question.text = question.header.isEmpty() ? question.id : question.header;
        }
    }
    return questions;
}
