#pragma once

#include <QColor>
#include <QFont>
#include <QObject>
#include <QQuickTextDocument>
#include <QString>
#include <QTextDocument>
#include <QtQmlIntegration>

// A release's notes, from the update feed, laid out for the update sheet. Only the downloads are
// signed, not the feed, so the notes could have been written by anyone who can change it. HTML in them
// shows as text, and an image gives way to its description, so showing them never loads anything.
class ReleaseNotes : public QObject {
    Q_OBJECT
    QML_ELEMENT

public:
    using QObject::QObject;

    // Has `view` show the Markdown in `notes`.
    Q_INVOKABLE void show(QQuickTextDocument* view, const QString& notes, const QFont& font, const QColor& linkColor);

    static void read(QTextDocument& document, const QString& notes, const QColor& linkColor);

private:
    QTextDocument m_document;
};
