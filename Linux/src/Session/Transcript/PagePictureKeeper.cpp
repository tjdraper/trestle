#include "Session/Transcript/PagePictureKeeper.h"

#include <QEvent>
#include <QSignalBlocker>

void PagePictureKeeper::setView(QQuickItem* view) {
    if (view == m_view) {
        return;
    }
    if (m_view != nullptr) {
        disconnect(m_view, nullptr, this, nullptr);
    }
    m_view = view;
    if (m_view != nullptr) {
        connect(m_view, &QQuickItem::windowChanged, this, &PagePictureKeeper::watch);
    }
    watch(m_view == nullptr ? nullptr : m_view->window());
    emit viewChanged();
}

void PagePictureKeeper::watch(QQuickWindow* window) {
    if (m_window != nullptr) {
        m_window->removeEventFilter(this);
    }
    m_window = window;
    if (m_window != nullptr) {
        m_window->installEventFilter(this);
    }
}

bool PagePictureKeeper::eventFilter(QObject* watched, QEvent* event) {
    if (watched != m_window || event->type() != QEvent::Expose || m_window->isExposed() || !m_window->isVisible()) {
        return QObject::eventFilter(watched, event);
    }
    // While handling this, the window emits sceneGraphAboutToStop, which is what the page frees its
    // picture on. A window that's closing isn't visible anymore, and has to emit it, or the picture leaks.
    const QSignalBlocker blocker(watched);
    watched->event(event);
    return true;
}
