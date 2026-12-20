#pragma once

#include "Tabs/SessionTab.h"

#include <QAbstractListModel>
#include <QList>
#include <QPointer>
#include <QSize>
#include <QtQmlIntegration>

// One window: its tabs, in order, which is selected, and its size. macOS tabs windows itself;
// Wayland doesn't let an app group its windows, so each window holds its tabs.
class WindowTabs : public QAbstractListModel {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("SessionTabs makes these")

    Q_PROPERTY(int count READ count NOTIFY countChanged)
    Q_PROPERTY(int currentIndex READ currentIndex NOTIFY currentChanged)
    // Stays on the last tab shown once the window has none left, while it closes, so what the window
    // shows doesn't go blank under it.
    Q_PROPERTY(SessionTab* current READ current NOTIFY currentChanged)
    // How wide its sessions' conversations run, or empty to follow the default in Settings.
    Q_PROPERTY(QString sessionWidth READ sessionWidth WRITE setSessionWidth NOTIFY sessionWidthChanged)
    Q_PROPERTY(QSize size READ size WRITE setSize NOTIFY sizeChanged)

public:
    enum Role : quint16 { TabRole = Qt::UserRole + 1 };

    explicit WindowTabs(QObject* parent = nullptr);

    [[nodiscard]] int rowCount(const QModelIndex& parent = {}) const override;
    [[nodiscard]] QVariant data(const QModelIndex& index, int role) const override;
    [[nodiscard]] QHash<int, QByteArray> roleNames() const override;

    [[nodiscard]] int count() const { return static_cast<int>(m_tabs.size()); }
    [[nodiscard]] int currentIndex() const { return indexOf(m_current); }
    [[nodiscard]] SessionTab* current() const { return m_current; }
    [[nodiscard]] const QList<SessionTab*>& tabs() const { return m_tabs; }
    [[nodiscard]] int indexOf(const SessionTab* tab) const { return static_cast<int>(m_tabs.indexOf(tab)); }
    // Invalid until it's known, when the window takes its own.
    [[nodiscard]] QSize size() const { return m_size; }
    void setSize(QSize size);

    [[nodiscard]] QString sessionWidth() const { return m_sessionWidth; }
    void setSessionWidth(const QString& width);

    // Clamped to the tabs there are.
    void insert(SessionTab* tab, int index);
    // The tab after it is selected in its place, or the one before when it was the last.
    void remove(const SessionTab* tab);
    void move(const SessionTab* tab, int index);
    // Every tab, for a window that has closed. The one it last showed stays its `current`.
    [[nodiscard]] QList<SessionTab*> takeAll();
    void select(const SessionTab* tab) { select(indexOf(tab)); }

    Q_INVOKABLE void select(int index);
    // Wrapping around at either end.
    Q_INVOKABLE void selectNext();
    Q_INVOKABLE void selectPrevious();

signals:
    void countChanged();
    void currentChanged();
    void sizeChanged();
    void sessionWidthChanged();
    // The window should come in front of every other, with the token a later launch was given.
    void forwardRequested(const QString& activationToken);
    void closeRequested();

private:
    QList<SessionTab*> m_tabs;
    QPointer<SessionTab> m_current;
    QSize m_size;
    QString m_sessionWidth;
};
