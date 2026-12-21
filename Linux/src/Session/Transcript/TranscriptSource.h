#pragma once

#include <QObject>
#include <QQuickWebEngineProfile>
#include <QString>
#include <QUrl>
#include <QWebEngineUrlRequestInterceptor>
#include <QWebEngineUrlSchemeHandler>
#include <QtQmlIntegration>

// Where the transcript's page and Quick Look's come from: the bundle's own files, under a scheme of its
// own, so each page's `default-src 'self'` covers its own files and nothing else (§10 of the plan).
class TranscriptSource : public QObject {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(QUrl url READ url CONSTANT)
    Q_PROPERTY(QUrl quickLookUrl READ quickLookUrl CONSTANT)
    // Gives the page `window.trestleHost` before its own script runs.
    Q_PROPERTY(QString hostScript READ hostScript CONSTANT)

public:
    explicit TranscriptSource(QObject* parent = nullptr);

    // Before the app object is made, as Qt WebEngine needs.
    static void registerScheme();

    [[nodiscard]] static QUrl url();
    [[nodiscard]] static QUrl quickLookUrl();
    [[nodiscard]] static QString hostScript();
    // Serves the bundle to a profile, and blocks everything else it would load.
    Q_INVOKABLE void install(QQuickWebEngineProfile* profile);

private:
    // Serves each page's three files from the transcript's bundle, and nothing else.
    class Files : public QWebEngineUrlSchemeHandler {
    public:
        using QWebEngineUrlSchemeHandler::QWebEngineUrlSchemeHandler;
        void requestStarted(QWebEngineUrlRequestJob* job) override;
    };

    // Blocks every load but the pages' and the images they draw from bytes they hold, as a second
    // guard behind the content security policy.
    class Guard : public QWebEngineUrlRequestInterceptor {
    public:
        using QWebEngineUrlRequestInterceptor::QWebEngineUrlRequestInterceptor;
        void interceptRequest(QWebEngineUrlRequestInfo& info) override;
    };

    Files m_files;
    Guard m_guard;
};
