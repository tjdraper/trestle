#include "Notifications/ComputerUse.h"

#include <QGuiApplication>
#include <QLoggingCategory>

#include <algorithm>
#include <chrono>
#include <cstring>
#include <ext-idle-notify-v1-client-protocol.h>
#include <wayland-client.h>

namespace {

Q_LOGGING_CATEGORY(lcNotifications, "trestle.notifications")

using namespace std::chrono_literals;

constexpr std::chrono::milliseconds unusedAfter = 2min;

} // namespace

struct ComputerUse::Listeners {
    static void idled(void* data, ext_idle_notification_v1* /*notification*/) { static_cast<ComputerUse*>(data)->setInUse(false); }
    static void resumed(void* data, ext_idle_notification_v1* /*notification*/) { static_cast<ComputerUse*>(data)->setInUse(true); }

    static void announced(void* data, wl_registry* registry, uint32_t name, const char* interface, uint32_t version) {
        if (std::strcmp(interface, ext_idle_notifier_v1_interface.name) != 0) {
            return;
        }
        const uint32_t bound = std::min(version, static_cast<uint32_t>(ext_idle_notifier_v1_interface.version));
        static_cast<ComputerUse*>(data)->watch(
            static_cast<ext_idle_notifier_v1*>(wl_registry_bind(registry, name, &ext_idle_notifier_v1_interface, bound)));
    }
    static void withdrawn(void* /*data*/, wl_registry* /*registry*/, uint32_t /*name*/) {}

    static constexpr ext_idle_notification_v1_listener notification{.idled = idled, .resumed = resumed};
    static constexpr wl_registry_listener registry{.global = announced, .global_remove = withdrawn};
};

ComputerUse::ComputerUse(QObject* parent) : QObject(parent) {}

ComputerUse::~ComputerUse() {
    if (m_notification != nullptr) {
        ext_idle_notification_v1_destroy(m_notification);
    }
    if (m_registry != nullptr) {
        wl_registry_destroy(m_registry);
    }
}

void ComputerUse::start() {
    const auto* wayland = qGuiApp->nativeInterface<QNativeInterface::QWaylandApplication>();
    if (wayland == nullptr || m_registry != nullptr) {
        return;
    }
    m_registry = wl_display_get_registry(wayland->display());
    wl_registry_add_listener(m_registry, &Listeners::registry, this);
}

void ComputerUse::watch(ext_idle_notifier_v1* notifier) {
    const auto* wayland = qGuiApp->nativeInterface<QNativeInterface::QWaylandApplication>();
    if (wl_seat* seat = wayland->seat(); seat != nullptr && m_notification == nullptr) {
        constexpr auto timeout = static_cast<uint32_t>(unusedAfter.count());
        // The older request also counts a playing video as use, which goes on after the person leaves.
        m_notification = ext_idle_notifier_v1_get_version(notifier) >= EXT_IDLE_NOTIFIER_V1_GET_INPUT_IDLE_NOTIFICATION_SINCE_VERSION
                             ? ext_idle_notifier_v1_get_input_idle_notification(notifier, timeout, seat)
                             : ext_idle_notifier_v1_get_idle_notification(notifier, timeout, seat);
        ext_idle_notification_v1_add_listener(m_notification, &Listeners::notification, this);
        // The compositor only says when this stops being so.
        setInUse(true);
    }
    ext_idle_notifier_v1_destroy(notifier);
}

void ComputerUse::setInUse(bool isInUse) {
    if (isInUse != m_isInUse) {
        m_isInUse = isInUse;
        qCInfo(lcNotifications) << "This computer is" << (isInUse ? "in use" : "not in use");
        emit changed(isInUse);
    }
}
