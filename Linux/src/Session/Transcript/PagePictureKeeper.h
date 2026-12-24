#pragma once

#include <QObject>
#include <QPointer>
#include <QQuickItem>
#include <QQuickWindow>
#include <QtQmlIntegration>

// Keeps a web page's picture while its window is out of sight, such as behind another window or on
// another workspace. Qt WebEngine frees the picture then, but the window goes on drawing it once it
// shows again, as solid black until the page next changes.
class PagePictureKeeper : public QObject {
    Q_OBJECT
    QML_ELEMENT

    // The WebEngineView.
    Q_PROPERTY(QQuickItem* view READ view WRITE setView NOTIFY viewChanged)

public:
    using QObject::QObject;

    [[nodiscard]] QQuickItem* view() const { return m_view; }
    void setView(QQuickItem* view);

    bool eventFilter(QObject* watched, QEvent* event) override;

signals:
    void viewChanged();

private:
    void watch(QQuickWindow* window);

    QPointer<QQuickItem> m_view;
    QPointer<QQuickWindow> m_window;
};
