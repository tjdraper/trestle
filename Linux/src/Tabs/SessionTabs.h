#pragma once

#include "Session/SessionContext.h"
#include "Tabs/OpenWindows.h"
#include "Tabs/WindowTabs.h"

#include <QAbstractListModel>
#include <QList>
#include <QPointer>
#include <QTimer>
#include <QtQmlIntegration>

#include <optional>

// The app's windows and their tabs. The dashboard is one tab, and each session another: opening one
// that's open brings its tab forward instead of opening a second. Tabs move between windows from the
// Window menu and by dragging them. Main.qml makes a window for each of its rows.
class SessionTabs : public QAbstractListModel {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(int windowCount READ windowCount NOTIFY changed)

public:
    enum Role : quint16 { TabsRole = Qt::UserRole + 1 };

    // `file` keeps the open windows between launches.
    SessionTabs(const SessionContext& context, QString file, QObject* parent = nullptr);

    [[nodiscard]] int rowCount(const QModelIndex& parent = {}) const override;
    [[nodiscard]] QVariant data(const QModelIndex& index, int role) const override;
    [[nodiscard]] QHash<int, QByteArray> roleNames() const override;

    // Brings back the windows from last time, or opens the dashboard when there were none.
    void restore();
    // Keeps the open windows for the next launch, then quits.
    Q_INVOKABLE void quit();
    // Brings the app forward, as a later launch asks.
    void bringForward(const QString& activationToken);

    // In a tab after the last of the window in front.
    void open(const SessionReference& reference);
    // One a person chose outside the app, such as in a notification, with the token that lets its
    // window come forward.
    void openChosen(const SessionReference& reference, const QString& activationToken);
    Q_INVOKABLE void showDashboard();
    void newSession(const DraftPlace& place);
    // On this runner, with its folder still to choose.
    Q_INVOKABLE void newSessionOn(const QString& runnerId);

    // Once what asked for it has been handled, since a tab's close button goes with the tab.
    Q_INVOKABLE void closeTab(SessionTab* tab);
    Q_INVOKABLE void moveToNewWindow(SessionTab* tab);
    // Every other window's tabs after `window`'s, in the order the windows were last in front.
    Q_INVOKABLE void mergeAllWindows(WindowTabs* window);
    // A tab dropped on a tab bar, at `index` among that window's tabs. Moved once its drag has
    // finished, since the tab being dragged can't go while the drag is running from it.
    Q_INVOKABLE void dropTab(const QString& key, WindowTabs* window, int index);
    // A tab dropped anywhere else in a window: after another window's tabs, and where it was in its
    // own.
    Q_INVOKABLE void dropTabOnWindow(const QString& key, WindowTabs* window);
    Q_INVOKABLE void tabDragStarted(SessionTab* tab);
    // A drag that ends on no window, without Escape, moves the tab to a window of its own.
    Q_INVOKABLE void tabDragFinished(int dropAction);

    Q_INVOKABLE void windowActivated(WindowTabs* window);
    Q_INVOKABLE void windowClosing(WindowTabs* window);

    // Watches for Escape while a tab is dragged.
    bool eventFilter(QObject* watched, QEvent* event) override;

    [[nodiscard]] const QList<WindowTabs*>& windows() const { return m_windows; }
    [[nodiscard]] int windowCount() const { return static_cast<int>(m_windows.size()); }
    // The window last in front, or null with none open.
    [[nodiscard]] WindowTabs* front() const { return m_windows.isEmpty() ? nullptr : m_order.constLast(); }
    // Every tab, the window in front's first.
    [[nodiscard]] QList<SessionTab*> tabs() const;
    [[nodiscard]] SessionTab* tab(const QString& key) const;
    void select(SessionTab* tab, const QString& activationToken = {});

signals:
    // A tab or a window opened, closed, or moved, or a tab was selected.
    void changed();
    // A person followed a link to a session on a runner this device hasn't paired with.
    void linkRefused();

private:
    struct DroppedTab {
        QString key;
        QPointer<WindowTabs> window;
        int index = 0;
    };

    [[nodiscard]] OpenWindows openWindows() const;
    void save();
    WindowTabs* addWindow(const QList<SessionTab*>& tabs, QSize size);
    void removeWindow(WindowTabs* window);
    void watch(SessionTab* tab) const;
    void openLink(const SessionLink& link);
    void addToFront(SessionTab* tab, const QString& activationToken = {});
    void closeNow(SessionTab* tab);
    static void discard(SessionTab* tab);
    [[nodiscard]] WindowTabs* windowOf(const SessionTab* tab) const;
    // Takes it from the window it's in, closing that window when it was its last.
    void take(SessionTab* tab);
    void applyDrop();

    SessionContext m_context;
    QString m_file;
    QList<WindowTabs*> m_windows;
    // In the order they were last in front, the one in front last.
    QList<WindowTabs*> m_order;
    QTimer m_save;
    std::optional<DroppedTab> m_droppedTab;
    // The tab being dragged, and whether Escape was pressed during its drag.
    QPointer<SessionTab> m_draggedTab;
    bool m_isWatchingDrag = false;
    bool m_wasDragCancelled = false;
    // While the app quits, which isn't the person closing its windows.
    bool m_isQuitting = false;
};
