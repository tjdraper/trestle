#include "LongSession.h"
#include "Session/Files/FileDownloads.h"
#include "Session/Transcript/TranscriptBridge.h"
#include "Session/Transcript/TranscriptPort.h"
#include "Session/Transcript/TranscriptSource.h"

#include <QBuffer>
#include <QFile>
#include <QImage>
#include <QJSValue>
#include <QQmlComponent>
#include <QQmlEngine>
#include <QQuickItem>
#include <QQuickWindow>
#include <QSettings>
#include <QTemporaryDir>
#include <QtWebEngineQuick>

// The transcript's own page in Qt WebEngine, with its sandbox on, as a tab shows it. The app's QML can't
// be loaded without the app, so this makes the same view around the same objects.
namespace {

struct Shown {
    explicit Shown(const QUrl& address = {}) {
        component.loadUrl(QUrl::fromLocalFile(QStringLiteral(PAGE_FILES "/TranscriptPageHost.qml")));
        page.reset(qobject_cast<QQuickItem*>(component.create()));
        if (page) {
            page->setProperty("address", address);
        }
    }

    [[nodiscard]] bool load() {
        if (!page) {
            qWarning() << component.errorString();
            return false;
        }
        page->setParentItem(window.contentItem());
        page->setProperty("source", QVariant::fromValue(&source));
        page->setProperty("port", QVariant::fromValue(&port));
        window.resize(600, 400);
        window.show();
        QObject::connect(&port, &TranscriptPort::posted, &port, [this](const QString& message) { posted.append(message); });
        QMetaObject::invokeMethod(page.get(), "start");
        return QTest::qWaitFor([this] { return !posted.isEmpty(); }, 20000);
    }
    void run(const QString& script) const { QMetaObject::invokeMethod(page.get(), "run", Q_ARG(QVariant, script)); }
    [[nodiscard]] QString ask(const QString& script) {
        const QString name = QString::number(++asked);
        QMetaObject::invokeMethod(page.get(), "ask", Q_ARG(QVariant, name), Q_ARG(QVariant, script));
        const auto answer = [this, name] { return page->property("results").value<QJSValue>().property(name); };
        return QTest::qWaitFor([&answer] { return !answer().isUndefined(); }) ? answer().toString() : QString();
    }
    [[nodiscard]] bool becomes(const QString& script, const QString& expected) {
        return QTest::qWaitFor([&] { return ask(script) == expected; });
    }

    QQmlEngine engine;
    TranscriptSource source;
    TranscriptPort port;
    QStringList posted;
    int asked = 0;
    QQuickWindow window;
    QQmlComponent component{&engine};
    std::unique_ptr<QQuickItem> page;
};

} // namespace

class TranscriptPageTests : public QObject {
    Q_OBJECT

private slots:
    void aSessionIsDrawnInThePage() {
        // Arrange
        Shown shown;
        QVERIFY(shown.load());
        LongSession session;
        QVERIFY(session.open());
        const QTemporaryDir folder;
        QSettings store(folder.filePath(QStringLiteral("settings.conf")), QSettings::IniFormat);
        SessionSettings settings(store);
        FileDownloads downloads(folder.filePath(QStringLiteral("downloads")));
        QuickLook quickLook(downloads);
        SessionFiles files(*session.follower, downloads, quickLook);
        TranscriptBridge bridge(*session.follower, files, settings, *session.runners);
        connect(&bridge, &TranscriptBridge::scriptReady, &bridge, [&shown](const QString& script) { shown.run(script); });
        connect(&shown.port, &TranscriptPort::posted, &bridge, &TranscriptBridge::receive);
        QJsonObject hostile = LongSession::params(101);
        QJsonObject update = hostile.value(u"update").toObject();
        update.insert(u"content",
                      QJsonObject{{QStringLiteral("type"), QStringLiteral("text")},
                                  {QStringLiteral("text"), QStringLiteral("<script>window.ran = true</script> hello **there**")}});
        hostile.insert(u"update", update);

        // Act
        bridge.takePage(new QObject, true);
        session.runner.notify(QStringLiteral("session/event"), hostile);

        // Assert
        QVERIFY(shown.becomes(QStringLiteral("document.querySelector('strong')?.textContent"), QStringLiteral("there")));
        QCOMPARE(shown.ask(QStringLiteral("String(window.ran)")), QStringLiteral("undefined"));
        QTRY_VERIFY(!bridge.isWaiting());
        // Nothing a page posts answers a request, sends a prompt, or changes a mode.
        const qsizetype before = session.runner.asked.size() - session.pieces().size();
        for (const char* type : {"answerPermission", "permission/answer", "form/answer", "session/prompt", "session/setMode"}) {
            shown.run(QStringLiteral("trestleHost.post(JSON.stringify({type: '%1', optionId: 'allow'}))").arg(QLatin1String(type)));
        }
        QCOMPARE(shown.ask(QStringLiteral("1")), QStringLiteral("1"));
        QCOMPARE(session.runner.asked.size() - session.pieces().size(), before);
    }

    void thePageLoadsNothingAndGoesNowhere_data() {
        QTest::addColumn<QUrl>("address");
        QTest::newRow("transcript") << TranscriptSource::url();
        QTest::newRow("Quick Look") << TranscriptSource::quickLookUrl();
    }

    void thePageLoadsNothingAndGoesNowhere() {
        // Arrange
        QFETCH(QUrl, address);
        Shown shown(address);
        QVERIFY(shown.load());

        // Act
        QFile script(QStringLiteral(PAGE_FILES "/hostile.js"));
        QVERIFY(script.open(QIODevice::ReadOnly));
        shown.run(QString::fromUtf8(script.readAll()));

        // Assert
        for (const char* name : {"fetch", "file", "image", "data", "eval"}) {
            QVERIFY2(shown.becomes(QStringLiteral("window.seen.%1").arg(QLatin1String(name)), QStringLiteral("refused")), name);
        }
        QCOMPARE(shown.ask(QStringLiteral("String(window.seen.inline)")), QStringLiteral("undefined"));
        QCOMPARE(shown.ask(QStringLiteral("location.href")), address.toString());
        QCOMPARE(shown.page->property("navigations").toStringList(), QStringList({QStringLiteral("https://example.com/elsewhere")}));
    }

    void quickLookDrawsOnlyAnImage() {
        // Arrange
        Shown shown(TranscriptSource::quickLookUrl());
        QVERIFY(shown.load());
        QByteArray png;
        QBuffer buffer(&png);
        buffer.open(QIODevice::WriteOnly);
        QImage(40, 30, QImage::Format_RGB32).save(&buffer, "PNG");
        const QByteArray svg = R"(<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>)";
        const auto show = [&shown](const QByteArray& data, const QString& type) {
            shown.run(QStringLiteral("quickLook.receive({type: 'show', data: '%1', mimeType: '%2'})")
                          .arg(QString::fromLatin1(data.toBase64()), type));
        };

        // Act
        show(svg, QStringLiteral("image/png"));
        QTRY_VERIFY(shown.posted.contains(QStringLiteral(R"({"type":"failed"})")));
        show(png, QStringLiteral("image/png"));

        // Assert
        QTRY_VERIFY(shown.posted.contains(QStringLiteral(R"({"type":"shown","width":40,"height":30})")));
        QCOMPARE(shown.ask(QStringLiteral("document.querySelectorAll('img').length")), QStringLiteral("1"));
    }

    void thePageReachesOnlyTheOnePort() {
        // Arrange
        Shown shown;
        QVERIFY(shown.load());

        // Act
        const QString objects = QStringLiteral(
            "window.names = ''; new QWebChannel(qt.webChannelTransport, channel => window.names = Object.keys(channel.objects).join())");
        shown.run(objects);

        // Assert
        QVERIFY(shown.becomes(QStringLiteral("window.names"), QStringLiteral("port")));
    }
};

int main(int argc, char* argv[]) {
    TranscriptSource::registerScheme();
    QtWebEngineQuick::initialize();
    QGuiApplication app(argc, argv);
    TranscriptPageTests tests;
    return QTest::qExec(&tests, argc, argv);
}

#include "TranscriptPageTests.moc"
