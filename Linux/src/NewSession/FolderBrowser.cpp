#include "NewSession/FolderBrowser.h"

#include "NewSession/TypedPath.h"
#include "Runners/FailureText.h"

#include <QCollator>
#include <QCoro/QCoroFuture>
#include <QJsonArray>
#include <QPointer>

#include <algorithm>

void FolderBrowser::setLink(RunnerLink* link) {
    m_link = link == nullptr ? nullptr : link->shared_from_this();
    emit linkChanged();
}

void FolderBrowser::start(const QString& folder) {
    begin(folder);
}

QCoro::Task<> FolderBrowser::begin(QString folder) {
    const QPointer<FolderBrowser> self = this;
    const QString nowhere;
    const RunnerConnection::Answer home = co_await browse(m_link, nowhere);
    if (self.isNull()) {
        co_return;
    }
    if (home.succeeded()) {
        m_home = home.value().value(u"path").toString();
    }
    const QString first = folder.isEmpty() ? m_home : folder;
    setPath(first.endsWith(u'/') ? first : first + u'/');
}

QCoro::Task<RunnerConnection::Answer> FolderBrowser::browse(RunnerLink::Ptr link, QString path) {
    const RunnerConnection::Ptr connection = link ? link->connection() : nullptr;
    if (!connection) {
        co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    }
    QJsonObject params;
    if (!path.isEmpty()) {
        params.insert(u"path", path);
    }
    co_return co_await connection->call(QStringLiteral("files/browse"), params);
}

void FolderBrowser::setPath(const QString& path) {
    if (path == m_path) {
        return;
    }
    m_path = path;
    m_choosingFailure.clear();
    emit pathChanged();
    emit choosingChanged();
    if (TypedPath::read(path).folder == m_listedFolder) {
        emit listed();
    } else {
        list();
    }
}

QCoro::Task<> FolderBrowser::list() {
    const QPointer<FolderBrowser> self = this;
    const QString folder = TypedPath::read(m_path).folder;
    m_listedFolder = folder;
    if (folder.isEmpty()) {
        m_folders.clear();
        m_listingFailure.clear();
        emit listed();
        co_return;
    }
    const QString expanded = TypedPath::expanded(folder, m_home);
    const RunnerConnection::Answer answer = co_await browse(m_link, expanded);
    if (self.isNull() || folder != m_listedFolder) {
        co_return;
    }
    m_folders.clear();
    m_listingFailure = answer.succeeded() ? QString() : describeFailure(answer.failure());
    if (answer.succeeded()) {
        for (const auto& value : answer.value().value(u"folders").toArray()) {
            m_folders.append(value.toObject().value(u"name").toString());
        }
        QCollator collator;
        collator.setNumericMode(true);
        collator.setCaseSensitivity(Qt::CaseInsensitive);
        std::ranges::sort(m_folders, collator);
    }
    emit listed();
}

QStringList FolderBrowser::names() const {
    return TypedPath::read(m_path).suggestions(m_folders);
}

bool FolderBrowser::hasParent() const {
    return !TypedPath::read(m_path).parentFolder(m_home).isEmpty();
}

void FolderBrowser::goInto(const QString& name) {
    setPath(TypedPath::read(m_path).folder + name + u'/');
}

void FolderBrowser::goUp() {
    setPath(TypedPath::read(m_path).parentFolder(m_home));
}

void FolderBrowser::choose() {
    if (!m_isChoosing && !m_path.trimmed().isEmpty()) {
        check();
    }
}

QCoro::Task<> FolderBrowser::check() {
    const QPointer<FolderBrowser> self = this;
    QString folder = TypedPath::expanded(m_path.trimmed(), m_home);
    if (folder.size() > 1 && folder.endsWith(u'/')) {
        folder.chop(1);
    }
    m_isChoosing = true;
    emit choosingChanged();
    const RunnerConnection::Answer answer = co_await browse(m_link, folder);
    if (self.isNull()) {
        co_return;
    }
    m_isChoosing = false;
    m_choosingFailure = answer.succeeded() ? QString() : describeFailure(answer.failure());
    emit choosingChanged();
    if (answer.succeeded()) {
        emit chosen(answer.value().value(u"path").toString());
    }
}
