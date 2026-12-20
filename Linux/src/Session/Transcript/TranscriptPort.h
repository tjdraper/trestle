#pragma once

#include <QObject>
#include <QtQmlIntegration>

// What the transcript's page can reach of the app over its web channel: one way to post a message, and
// nothing else. It answers nothing and holds nothing (§10 of the plan).
class TranscriptPort : public QObject {
    Q_OBJECT
    QML_ELEMENT

public:
    using QObject::QObject;

public slots:
    // A message from the page, as JSON (`Transcript/README.md`).
    void post(const QString& message) { emit posted(message); }

signals:
    void posted(const QString& message);
};
