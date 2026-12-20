#pragma once

#include <QJsonObject>
#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// One answer a form's question offers.
class FormChoice {
    Q_GADGET
    QML_VALUE_TYPE(formChoice)

    Q_PROPERTY(QString value MEMBER value)
    Q_PROPERTY(QString title MEMBER title)
    Q_PROPERTY(QString detail MEMBER detail)

public:
    // What the form answers with.
    QString value;
    QString title;
    QString detail;

    bool operator==(const FormChoice&) const = default;
};

// One field of a form, as a question on a card of its own: its text, and its choices or the kind of
// answer it takes.
class FormQuestion {
    Q_GADGET
    QML_VALUE_TYPE(formQuestion)

    Q_PROPERTY(QString questionId MEMBER id)
    Q_PROPERTY(QString header MEMBER header)
    Q_PROPERTY(QString text MEMBER text)
    Q_PROPERTY(bool isText READ isText)
    Q_PROPERTY(bool isNumber READ isNumber)
    Q_PROPERTY(bool isToggle READ isToggle)
    Q_PROPERTY(QList<FormChoice> choices MEMBER choices)
    Q_PROPERTY(bool isMultiple MEMBER isMultiple)
    Q_PROPERTY(bool takesOther READ takesOther)

public:
    enum class Kind : quint8 { Choice, Text, Number, Integer, Toggle };

    // The field's key in the form.
    QString id;
    // A word or two naming it, for the steps above the cards, or empty.
    QString header;
    QString text;
    Kind kind = Kind::Text;
    QList<FormChoice> choices;
    bool isMultiple = false;
    // The free-text field that goes with a question's choices, for an answer of the person's own, or
    // empty.
    QString otherId;
    bool isRequired = false;

    [[nodiscard]] bool isText() const { return kind == Kind::Text; }
    [[nodiscard]] bool isNumber() const { return kind == Kind::Number || kind == Kind::Integer; }
    [[nodiscard]] bool isToggle() const { return kind == Kind::Toggle; }
    [[nodiscard]] bool takesOther() const { return !otherId.isEmpty(); }
    // Choices always need an answer, since skipping every question is what Skip is for.
    [[nodiscard]] bool needsAnswer() const { return isRequired || kind == Kind::Choice; }

    // The questions in a form's `requestedSchema`, in the order of their keys. A field named for a
    // choice field with `_custom` after it is that question's answer of the person's own, as the Claude
    // adapter sends each AskUserQuestion question's "Other" box.
    [[nodiscard]] static QList<FormQuestion> all(const QJsonObject& request);

    bool operator==(const FormQuestion&) const = default;
};
