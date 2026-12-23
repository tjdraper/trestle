#pragma once

#include <QObject>

struct ext_idle_notification_v1;
struct ext_idle_notifier_v1;
struct wl_registry;

// Whether someone is using this computer, in any app, which the runners are told so they hold back
// pushes to the person's iPhone and iPad. The compositor says when the keyboard and pointer have gone
// unused, and nothing else about them. On X11, or under a compositor without `ext-idle-notify-v1`,
// such as GNOME's, nobody counts as using it.
class ComputerUse : public QObject {
    Q_OBJECT

public:
    explicit ComputerUse(QObject* parent = nullptr);
    ~ComputerUse() override;
    Q_DISABLE_COPY_MOVE(ComputerUse)

    // Starts asking the compositor, which answers from the event loop.
    void start();

    [[nodiscard]] bool isInUse() const { return m_isInUse; }

signals:
    void changed(bool isInUse);

private:
    // The compositor's callbacks, kept out of this header with Wayland's own.
    struct Listeners;

    void watch(ext_idle_notifier_v1* notifier);
    void setInUse(bool isInUse);

    wl_registry* m_registry = nullptr;
    ext_idle_notification_v1* m_notification = nullptr;
    bool m_isInUse = false;
};
