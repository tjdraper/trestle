#pragma once

#include "Runners/RunnerLink.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QStringList>
#include <QtQmlIntegration>

// Chooses a folder on a runner's computer (spec §7): the path is typed, and the folders in the part
// typed so far are listed below it, filtered by the last part.
class FolderBrowser : public QObject {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(RunnerLink* link READ link WRITE setLink NOTIFY linkChanged REQUIRED)
    Q_PROPERTY(QString path READ path WRITE setPath NOTIFY pathChanged)
    Q_PROPERTY(QStringList names READ names NOTIFY listed)
    Q_PROPERTY(bool hasParent READ hasParent NOTIFY listed)
    Q_PROPERTY(QString listingFailure READ listingFailure NOTIFY listed)
    Q_PROPERTY(QString choosingFailure READ choosingFailure NOTIFY choosingChanged)
    Q_PROPERTY(bool isChoosing READ isChoosing NOTIFY choosingChanged)

public:
    using QObject::QObject;

    [[nodiscard]] RunnerLink* link() const { return m_link.get(); }
    void setLink(RunnerLink* link);
    [[nodiscard]] QString path() const { return m_path; }
    void setPath(const QString& path);
    // The folders the list offers.
    [[nodiscard]] QStringList names() const;
    [[nodiscard]] bool hasParent() const;
    [[nodiscard]] QString listingFailure() const { return m_listingFailure; }
    [[nodiscard]] QString choosingFailure() const { return m_choosingFailure; }
    [[nodiscard]] bool isChoosing() const { return m_isChoosing; }

    // Starts in this folder, or the runner's home folder when it's empty.
    Q_INVOKABLE void start(const QString& folder);
    Q_INVOKABLE void goInto(const QString& name);
    Q_INVOKABLE void goUp();
    // Chooses the path as typed, once the runner says it's a folder it can read.
    Q_INVOKABLE void choose();

signals:
    void linkChanged();
    void pathChanged();
    void listed();
    void choosingChanged();
    void chosen(const QString& folder);

private:
    QCoro::Task<> begin(QString folder);
    QCoro::Task<> list();
    QCoro::Task<> check();
    // Where the folder is, and the names of the folders in it.
    [[nodiscard]] static QCoro::Task<RunnerConnection::Answer> browse(RunnerLink::Ptr link, QString path);

    RunnerLink::Ptr m_link;
    QString m_path;
    QString m_home;
    // The folder `m_folders` are in, as typed.
    QString m_listedFolder;
    QStringList m_folders;
    QString m_listingFailure;
    QString m_choosingFailure;
    bool m_isChoosing = false;
};
