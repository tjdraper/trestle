#pragma once

#include "Dashboard/SidebarPlace.h"
#include "Runners/RunnerLink.h"

#include <QObject>
#include <QPointer>
#include <QString>
#include <QtQmlIntegration>

// One row of the dashboard's sidebar: a heading, or a place to point the list at.
class SidebarRow {
    Q_GADGET
    QML_VALUE_TYPE(sidebarRow)

    Q_PROPERTY(QString title MEMBER title)
    Q_PROPERTY(QString symbol MEMBER symbol)
    Q_PROPERTY(QString help MEMBER help)
    Q_PROPERTY(int count MEMBER count)
    Q_PROPERTY(bool isPlace READ isPlace)
    Q_PROPERTY(bool isCaption READ isCaption)
    Q_PROPERTY(bool isRunner READ isRunner)
    Q_PROPERTY(bool isProject READ isProject)
    Q_PROPERTY(bool isFavoriteEntry READ isFavoriteEntry)
    Q_PROPERTY(bool isFavorite MEMBER isFavorite)
    Q_PROPERTY(bool isExpanded MEMBER isExpanded)
    Q_PROPERTY(QString runnerId READ runnerId)
    Q_PROPERTY(RunnerLink* link READ runnerLink)

public:
    enum class Kind : quint8 {
        Heading,
        // A runner's name over its favorites, when there are several runners.
        Caption,
        Place,
    };

    Kind kind = Kind::Heading;
    QString title;
    QString symbol = {};
    QString help = {};
    int count = 0;
    SidebarPlace place = {};
    bool isFavorite = false;
    bool isExpanded = false;
    // For a runner's row.
    QPointer<RunnerLink> link = nullptr;

    [[nodiscard]] bool isPlace() const { return kind == Kind::Place; }
    [[nodiscard]] bool isCaption() const { return kind == Kind::Caption; }
    [[nodiscard]] bool isRunner() const { return isPlace() && place.kind == SidebarPlace::Kind::Runner; }
    [[nodiscard]] bool isProject() const { return isPlace() && place.isProject(); }
    [[nodiscard]] bool isFavoriteEntry() const { return isPlace() && place.kind == SidebarPlace::Kind::Favorite; }
    [[nodiscard]] QString runnerId() const { return place.runnerId; }
    [[nodiscard]] RunnerLink* runnerLink() const { return link; }

    bool operator==(const SidebarRow&) const = default;
};
