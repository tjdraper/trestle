#include "Shared/PortalFileChooser.h"

#include <QCoro/QCoroDBusPendingCall>
#include <QCoro/QCoroSignal>
#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusObjectPath>
#include <QGuiApplication>
#include <QLoggingCategory>
#include <QRandomGenerator>
#include <QUrl>
#include <QVariantMap>
#include <QWindow>

namespace {

Q_LOGGING_CATEGORY(lcPortal, "trestle.portal")

const QString portalService = QStringLiteral("org.freedesktop.portal.Desktop");
const QString portalPath = QStringLiteral("/org/freedesktop/portal/desktop");
const QString fileChooserInterface = QStringLiteral("org.freedesktop.portal.FileChooser");
const QString requestInterface = QStringLiteral("org.freedesktop.portal.Request");

// Hears the request's Response signal, which arrives once the user has chosen or cancelled.
class ResponseReceiver : public QObject {
    Q_OBJECT

public:
    bool hasResponse = false;
    uint response = 2;
    QVariantMap results;

public slots:
    void receive(uint code, const QVariantMap& values) {
        hasResponse = true;
        response = code;
        results = values;
        emit received();
    }

signals:
    void received();
};

// Lets the portal put the chooser over the window. Wayland needs the window exported through
// xdg-foreign for that, which Qt doesn't offer, so there the chooser opens on its own.
QString windowIdentifier(QWindow* window) {
    if (window == nullptr || QGuiApplication::platformName() != QStringLiteral("xcb")) {
        return {};
    }
    return QStringLiteral("x11:") + QString::number(window->winId(), 16);
}

void listen(QDBusConnection& bus, const QString& handle, ResponseReceiver* receiver, bool connect) {
    if (connect) {
        bus.connect(portalService, handle, requestInterface, QStringLiteral("Response"), receiver, SLOT(receive(uint, QVariantMap)));
    } else {
        bus.disconnect(portalService, handle, requestInterface, QStringLiteral("Response"), receiver, SLOT(receive(uint, QVariantMap)));
    }
}

// Asks the portal with `method`, OpenFile or SaveFile, and waits for the user's answer.
QCoro::Task<QStringList> ask(QString method, QString title, QVariantMap options, QWindow* parent) {
    QDBusConnection bus = QDBusConnection::sessionBus();
    // Listened for before asking, as the Request interface recommends, so the response can't
    // arrive first.
    const QString token = QStringLiteral("trestle%1").arg(QRandomGenerator::global()->generate());
    const QString sender = bus.baseService().mid(1).replace(u'.', u'_');
    QString handle = QStringLiteral("/org/freedesktop/portal/desktop/request/%1/%2").arg(sender, token);
    ResponseReceiver receiver;
    listen(bus, handle, &receiver, true);

    options.insert(QStringLiteral("handle_token"), token);
    options.insert(QStringLiteral("modal"), true);
    QDBusMessage call = QDBusMessage::createMethodCall(portalService, portalPath, fileChooserInterface, method);
    call << windowIdentifier(parent) << title << options;
    const QDBusMessage reply = co_await bus.asyncCall(call);
    if (reply.type() == QDBusMessage::ErrorMessage) {
        qCWarning(lcPortal) << "The desktop portal has no file chooser:" << reply.errorName();
        listen(bus, handle, &receiver, false);
        co_return {};
    }
    // Portals before 0.9 choose the handle themselves.
    const QString returned = reply.arguments().value(0).value<QDBusObjectPath>().path();
    if (!returned.isEmpty() && returned != handle) {
        listen(bus, handle, &receiver, false);
        handle = returned;
        listen(bus, handle, &receiver, true);
    }
    if (!receiver.hasResponse) {
        co_await qCoro(&receiver, &ResponseReceiver::received);
    }
    listen(bus, handle, &receiver, false);
    if (receiver.response != 0) {
        co_return {};
    }
    QStringList paths;
    for (const QString& uri : receiver.results.value(QStringLiteral("uris")).toStringList()) {
        const QUrl url(uri);
        if (url.isLocalFile()) {
            paths.append(url.toLocalFile());
        }
    }
    co_return paths;
}

void addCommonOptions(QVariantMap& options, const QString& acceptLabel, const QString& currentFolder) {
    if (!acceptLabel.isEmpty()) {
        options.insert(QStringLiteral("accept_label"), acceptLabel);
    }
    if (!currentFolder.isEmpty()) {
        QByteArray folder = currentFolder.toUtf8();
        folder.append('\0');
        options.insert(QStringLiteral("current_folder"), folder);
    }
}

} // namespace

namespace PortalFileChooser {

QCoro::Task<QStringList> open(Request request, QWindow* parent) {
    QVariantMap options{
        {QStringLiteral("directory"), request.directory},
        {QStringLiteral("multiple"), request.multiple},
    };
    addCommonOptions(options, request.acceptLabel, request.currentFolder);
    return ask(QStringLiteral("OpenFile"), request.title, options, parent);
}

QCoro::Task<std::optional<QString>> save(SaveRequest request, QWindow* parent) {
    QVariantMap options{{QStringLiteral("current_name"), request.name}};
    addCommonOptions(options, request.acceptLabel, request.currentFolder);
    const QStringList chosen = co_await ask(QStringLiteral("SaveFile"), request.title, options, parent);
    co_return chosen.isEmpty() ? std::nullopt : std::optional(chosen.constFirst());
}

} // namespace PortalFileChooser

#include "PortalFileChooser.moc"
