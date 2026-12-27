#pragma once

#include "Dashboard/DashboardModel.h"
#include "Dashboard/SessionOrganizer.h"

#include <QObject>
#include <QtQmlIntegration>

#include <functional>

// Every action the dashboard takes on its selected sessions, and on the project the sidebar points
// at, for the Session menu and the context menus alike (§11 of the plan).
class SessionCommands : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(int count READ count NOTIFY changed)
    Q_PROPERTY(bool pins READ pins NOTIFY changed)
    Q_PROPERTY(bool marksUnread READ marksUnread NOTIFY changed)
    Q_PROPERTY(bool archives READ archives NOTIFY changed)
    Q_PROPERTY(bool canRename READ canRename NOTIFY changed)
    Q_PROPERTY(bool canCopyResume READ canCopyResume NOTIFY changed)
    Q_PROPERTY(bool canCopyLinks READ canCopyLinks NOTIFY changed)
    Q_PROPERTY(bool hasProject READ hasProject NOTIFY changed)
    Q_PROPERTY(bool favorites READ favorites NOTIFY changed)

public:
    using Copy = std::function<void(const QString&)>;

    // `copy` puts text on the clipboard.
    SessionCommands(DashboardModel& model, Copy copy, QObject* parent = nullptr);

    [[nodiscard]] int count() const { return static_cast<int>(m_items.size()); }
    // Pins them all unless they're all pinned already, and so on for the others.
    [[nodiscard]] bool pins() const;
    [[nodiscard]] bool marksUnread() const;
    [[nodiscard]] bool archives() const;
    // An imported session is only read, so it keeps the title it came with.
    [[nodiscard]] bool canRename() const { return m_items.size() == 1 && m_items.constFirst().summary.importedFrom.isEmpty(); }
    [[nodiscard]] bool canCopyResume() const { return !resumeCommands().isEmpty(); }
    [[nodiscard]] bool canCopyLinks() const { return !sessionLinks().isEmpty(); }
    [[nodiscard]] bool hasProject() const { return project(m_model.sidebar()->place()).has_value(); }
    [[nodiscard]] bool favorites() const;

    // Each in a tab, at the matching message when it came from a search.
    Q_INVOKABLE void open();
    // Edits the title in place in the list.
    Q_INVOKABLE void rename();
    // An empty or unchanged title keeps the old one.
    Q_INVOKABLE void endRenaming(const QString& title);
    Q_INVOKABLE void cancelRenaming();
    Q_INVOKABLE void pin();
    Q_INVOKABLE void markRead();
    Q_INVOKABLE void archive();
    Q_INVOKABLE void copyResume() const;
    Q_INVOKABLE void copyLinks() const;
    // Asks a person first, with `deletionAsked`, since it deletes them in their harness too.
    Q_INVOKABLE void askToDelete();
    Q_INVOKABLE void confirmDeletion();
    Q_INVOKABLE void favorite();
    // The project in the sidebar's row at `key`, for its context menu.
    Q_INVOKABLE void favoriteRow(const QString& key);
    // The favorite at `key` was dropped on the sidebar's row at `destination`.
    Q_INVOKABLE void moveFavorite(const QString& key, int destination);

signals:
    void changed();
    void openRequested(const SessionReference& reference);
    void deletionAsked(const QString& question, const QString& warning);
    void failed(const QString& reason);

private:
    struct PlacedProject {
        RunnerLink::Ptr link;
        Project project;
    };

    void update();
    [[nodiscard]] std::optional<PlacedProject> project(const SidebarPlace& place) const;
    void favorite(const SidebarPlace& place);
    [[nodiscard]] QString resumeCommands() const;
    [[nodiscard]] QString sessionLinks() const;
    [[nodiscard]] RunnerLink::Ptr link(const QString& runnerId) const;

    DashboardModel& m_model;
    Copy m_copy;
    SessionOrganizer m_organizer;
    QList<SessionItem> m_items;
    // What a person was asked about, which the selection can change under.
    QList<SessionItem> m_deleting;
};
