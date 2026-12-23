#include "Tabs/SessionTabs.h"

#include "Runners/RunnersStore.h"
#include "SessionLinks/SessionLinkTarget.h"
#include "Shared/JsonFile.h"

#include <QCoreApplication>
#include <QKeyEvent>
#include <QLoggingCategory>
#include <QQmlEngine>

#include <algorithm>
#include <chrono>
#include <ranges>
#include <utility>

using namespace std::chrono_literals;

namespace {
Q_LOGGING_CATEGORY(lcTabs, "trestle.tabs")
}

SessionTabs::SessionTabs(const SessionContext& context, QString file, QObject* parent)
    : QAbstractListModel(parent), m_context(context), m_file(std::move(file)) {
    m_save.setSingleShot(true);
    m_save.setInterval(500ms);
    connect(&m_save, &QTimer::timeout, this, &SessionTabs::save);
    connect(this, &SessionTabs::changed, this, [this] { m_save.start(); });
}

int SessionTabs::rowCount(const QModelIndex& parent) const {
    return parent.isValid() ? 0 : static_cast<int>(m_windows.size());
}

QVariant SessionTabs::data(const QModelIndex& index, int role) const {
    if (!index.isValid() || index.row() >= m_windows.size() || role != TabsRole) {
        return {};
    }
    return QVariant::fromValue(m_windows.at(index.row()));
}

QHash<int, QByteArray> SessionTabs::roleNames() const {
    return {{TabsRole, "tabs"}};
}

void SessionTabs::restore() {
    const OpenWindows last = OpenWindows::fromJson(JsonFile::read(m_file).value_or(QJsonObject()));
    for (const OpenWindows::Window& window : last.windows) {
        QList<SessionTab*> tabs;
        for (const OpenWindows::Tab& saved : window.tabs) {
            auto* tab = saved.session ? new SessionTab(m_context, *saved.session, this) : new SessionTab(this);
            watch(tab);
            if (SessionFollower* follower = tab->follower()) {
                // A session that's gone since the last launch stays closed. One deleted while it's
                // open says so instead.
                connect(follower, &SessionFollower::changed, tab, [this, tab, follower] {
                    if (follower->isGone() && !follower->isLoaded()) {
                        closeTab(tab);
                    }
                });
            }
            tabs.append(tab);
        }
        WindowTabs* added = addWindow(tabs, window.size);
        added->setSessionWidth(window.sessionWidth);
        added->select(static_cast<int>(window.selectedTab));
    }
    if (m_windows.isEmpty()) {
        showDashboard();
        return;
    }
    emit front() -> forwardRequested({});
    qCInfo(lcTabs) << "Reopened" << tabs().size() << "tabs in" << m_windows.size() << "windows";
}

OpenWindows SessionTabs::openWindows() const {
    OpenWindows open;
    for (const WindowTabs* window : m_order) {
        OpenWindows::Window saved{.tabs = {}, .selectedTab = 0, .size = window->size(), .sessionWidth = window->sessionWidth()};
        for (const SessionTab* tab : window->tabs()) {
            // A session not started yet isn't kept, since no session holds it.
            if (tab->follower() == nullptr && !tab->isDashboard()) {
                continue;
            }
            if (tab == window->current()) {
                saved.selectedTab = saved.tabs.size();
            }
            saved.tabs.append(tab->isDashboard() ? OpenWindows::Tab{} : OpenWindows::Tab{tab->follower()->reference()});
        }
        if (!saved.tabs.isEmpty()) {
            open.windows.append(saved);
        }
    }
    return open;
}

void SessionTabs::save() {
    m_save.stop();
    // Closing the last window quits, and the next launch brings it back.
    if (!m_isQuitting && !m_windows.isEmpty()) {
        JsonFile::write(m_file, openWindows().toJson());
    }
}

void SessionTabs::quit() {
    save();
    m_isQuitting = true;
    QCoreApplication::quit();
}

void SessionTabs::bringForward(const QString& activationToken) {
    if (m_windows.isEmpty()) {
        showDashboard();
    }
    emit front() -> forwardRequested(activationToken);
}

void SessionTabs::watch(SessionTab* tab) const {
    connect(tab, &SessionTab::becameSession, this, &SessionTabs::changed);
    connect(tab, &SessionTab::sessionLinkOpened, this, &SessionTabs::openLink);
}

// A link only ever opens or brings forward a session's tab, since agent output can carry any link.
void SessionTabs::openLink(const SessionLink& link) {
    if (const std::optional<SessionReference> target = sessionLinkTarget(link, m_context.runners.links())) {
        open(*target);
    } else {
        qCInfo(lcTabs) << "Refused a link for a runner this device doesn't know";
        emit linkRefused();
    }
}

WindowTabs* SessionTabs::addWindow(const QList<SessionTab*>& tabs, QSize size) {
    auto* window = new WindowTabs(this);
    window->setSize(size);
    // Filled before the window is made, since it shows the selected tab from the start.
    for (SessionTab* tab : tabs) {
        window->insert(tab, window->count());
    }
    const int row = static_cast<int>(m_windows.size());
    m_order.append(window);
    beginInsertRows({}, row, row);
    m_windows.append(window);
    endInsertRows();
    for (const auto signal :
         {&WindowTabs::countChanged, &WindowTabs::currentChanged, &WindowTabs::sizeChanged, &WindowTabs::sessionWidthChanged}) {
        connect(window, signal, this, &SessionTabs::changed);
    }
    emit changed();
    return window;
}

void SessionTabs::addToFront(SessionTab* tab, const QString& activationToken) {
    watch(tab);
    WindowTabs* window = front();
    if (window == nullptr) {
        window = addWindow({tab}, {});
    } else {
        // After the last tab rather than the one selected, so several opened at once keep the order
        // they were chosen in.
        window->insert(tab, window->count());
        window->select(tab);
    }
    emit window->forwardRequested(activationToken);
    qCInfo(lcTabs) << "Opened a tab;" << tabs().size() << "open in" << m_windows.size() << "windows";
}

void SessionTabs::open(const SessionReference& reference) {
    openChosen(reference, {});
}

void SessionTabs::openChosen(const SessionReference& reference, const QString& activationToken) {
    if (SessionTab* existing = tab(reference.key())) {
        select(existing, activationToken);
        existing->follower()->show(reference.messageId);
        return;
    }
    addToFront(new SessionTab(m_context, reference, this), activationToken);
}

void SessionTabs::showDashboard() {
    if (SessionTab* dashboard = tab(SessionTab::dashboardKey)) {
        select(dashboard);
        return;
    }
    auto* dashboard = new SessionTab(this);
    addToFront(dashboard);
    front()->move(dashboard, 0);
}

void SessionTabs::newSession(const DraftPlace& place) {
    addToFront(new SessionTab(m_context, place, this));
}

void SessionTabs::newSessionOn(const QString& runnerId) {
    newSession({.runnerId = runnerId, .folder = {}, .lineId = {}, .options = {}});
}

void SessionTabs::select(SessionTab* tab, const QString& activationToken) {
    if (WindowTabs* window = windowOf(tab)) {
        window->select(tab);
        emit window->forwardRequested(activationToken);
    }
}

void SessionTabs::closeTab(SessionTab* tab) {
    QTimer::singleShot(0, this, [this, tab = QPointer(tab)] {
        if (tab != nullptr) {
            closeNow(tab);
        }
    });
}

void SessionTabs::closeNow(SessionTab* tab) {
    WindowTabs* window = windowOf(tab);
    if (window == nullptr) {
        return;
    }
    // The window's last tab closes with it, and the window still shows it while it goes.
    if (window->count() == 1) {
        emit window->closeRequested();
        return;
    }
    take(tab);
    discard(tab);
    qCInfo(lcTabs) << "Closed a tab;" << tabs().size() << "open";
}

void SessionTabs::moveToNewWindow(SessionTab* tab) {
    const WindowTabs* window = windowOf(tab);
    if (window == nullptr || window->count() < 2) {
        return;
    }
    // As big as the window it came from. Wayland puts it where the compositor chooses.
    const QSize size = window->size();
    const QString sessionWidth = window->sessionWidth();
    take(tab);
    WindowTabs* added = addWindow({tab}, size);
    added->setSessionWidth(sessionWidth);
    emit added->forwardRequested({});
}

void SessionTabs::mergeAllWindows(WindowTabs* window) {
    const QList<WindowTabs*> others = m_order;
    for (WindowTabs* other : others) {
        if (other == window) {
            continue;
        }
        const QList<SessionTab*> moving = other->tabs();
        for (SessionTab* tab : moving) {
            take(tab);
            window->insert(tab, window->count());
        }
    }
    emit window->forwardRequested({});
}

void SessionTabs::dropTab(const QString& key, WindowTabs* window, int index) {
    m_droppedTab = DroppedTab{.key = key, .window = window, .index = index};
}

void SessionTabs::dropTabOnWindow(const QString& key, WindowTabs* window) {
    const SessionTab* dropped = tab(key);
    if (dropped == nullptr) {
        return;
    }
    const int index = window->indexOf(dropped);
    dropTab(key, window, index >= 0 ? index : window->count());
}

// Qt ends a drag dropped on nothing the way it ends one cancelled with Escape: Wayland reports the
// drop, and Qt's drag then sends itself an Escape and returns no drop action. A real Escape still
// arrives as a key event, so it's watched for. Qt's drag installs its own filter as the drag starts
// and eats every key, so this one is installed just after, to see them first.
void SessionTabs::tabDragStarted(SessionTab* tab) {
    m_draggedTab = tab;
    m_wasDragCancelled = false;
    QTimer::singleShot(0, this, [this] {
        if (m_draggedTab != nullptr && !m_isWatchingDrag) {
            QCoreApplication::instance()->installEventFilter(this);
            m_isWatchingDrag = true;
        }
    });
}

bool SessionTabs::eventFilter(QObject* watched, QEvent* event) {
    if (event->type() == QEvent::KeyPress && static_cast<QKeyEvent*>(event)->key() == Qt::Key_Escape) {
        m_wasDragCancelled = true;
    }
    return QAbstractListModel::eventFilter(watched, event);
}

void SessionTabs::tabDragFinished(int dropAction) {
    if (std::exchange(m_isWatchingDrag, false)) {
        QCoreApplication::instance()->removeEventFilter(this);
    }
    const QPointer<SessionTab> dragged = std::exchange(m_draggedTab, nullptr);
    const bool isTornOff = !m_droppedTab && !m_wasDragCancelled && dropAction == Qt::IgnoreAction;
    QTimer::singleShot(0, this, [this, dragged, isTornOff] {
        if (isTornOff && dragged != nullptr) {
            moveToNewWindow(dragged);
        } else {
            applyDrop();
        }
    });
}

void SessionTabs::applyDrop() {
    const std::optional<DroppedTab> drop = std::exchange(m_droppedTab, std::nullopt);
    if (!drop || drop->window == nullptr) {
        return;
    }
    SessionTab* dropped = tab(drop->key);
    if (dropped == nullptr) {
        return;
    }
    WindowTabs* window = drop->window;
    if (const int from = window->indexOf(dropped); from >= 0) {
        // The place it was dropped is counted with the tab still where it was.
        window->move(dropped, drop->index > from ? drop->index - 1 : drop->index);
    } else {
        take(dropped);
        window->insert(dropped, drop->index);
    }
    window->select(dropped);
    emit window->forwardRequested({});
}

void SessionTabs::windowActivated(WindowTabs* window) {
    if (m_windows.contains(window) && window != front()) {
        m_order.removeAll(window);
        m_order.append(window);
        emit changed();
    }
}

void SessionTabs::windowClosing(WindowTabs* window) {
    if (m_isQuitting || !m_windows.contains(window)) {
        return;
    }
    if (m_windows.size() == 1) {
        save();
    }
    // The window is still closing, and it shows the tabs until it has.
    QTimer::singleShot(0, this, [this, window = QPointer(window)] {
        if (window != nullptr) {
            removeWindow(window);
        }
    });
}

void SessionTabs::removeWindow(WindowTabs* window) {
    const int row = static_cast<int>(m_windows.indexOf(window));
    if (row < 0) {
        return;
    }
    m_order.removeAll(window);
    // Its pages go before the window they read from does.
    const QList<SessionTab*> tabs = window->takeAll();
    beginRemoveRows({}, row, row);
    m_windows.removeAt(row);
    endRemoveRows();
    for (SessionTab* tab : tabs) {
        discard(tab);
    }
    window->disconnect(this);
    window->deleteLater();
    qCInfo(lcTabs) << "Closed a window;" << m_windows.size() << "open";
    emit changed();
}

// Once the event loop has come round, since QML deletes a view's own views a step after it, and their
// bindings read the tab until then.
void SessionTabs::discard(SessionTab* tab) {
    QTimer::singleShot(0, tab, &QObject::deleteLater);
}

WindowTabs* SessionTabs::windowOf(const SessionTab* tab) const {
    const auto found = std::ranges::find_if(m_windows, [tab](const WindowTabs* window) { return window->indexOf(tab) >= 0; });
    return found == m_windows.end() ? nullptr : *found;
}

void SessionTabs::take(SessionTab* tab) {
    if (WindowTabs* window = windowOf(tab)) {
        window->remove(tab);
        if (window->count() == 0) {
            emit window->closeRequested();
        }
    }
}

QList<SessionTab*> SessionTabs::tabs() const {
    QList<SessionTab*> all;
    for (const WindowTabs* window : std::views::reverse(m_order)) {
        all.append(window->tabs());
    }
    return all;
}

SessionTab* SessionTabs::tab(const QString& key) const {
    const QList<SessionTab*> all = tabs();
    const auto found = std::ranges::find(all, key, &SessionTab::key);
    return found == all.end() ? nullptr : *found;
}
