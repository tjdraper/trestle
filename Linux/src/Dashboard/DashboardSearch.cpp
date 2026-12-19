#include "Dashboard/DashboardSearch.h"

#include <QCoro/QCoroFuture>
#include <QPointer>

#include <algorithm>
#include <chrono>

using namespace std::chrono_literals;

DashboardSearch::DashboardSearch(QObject* parent) : QObject(parent) {
    m_pause.setSingleShot(true);
    m_pause.setInterval(200ms);
    connect(&m_pause, &QTimer::timeout, this, [this] { ask(); });
}

void DashboardSearch::run(const QString& query, const QList<Target>& targets) {
    ++m_attempt;
    m_query = query.trimmed();
    m_targets = targets;
    m_isSearching = !m_query.isEmpty();
    if (m_isSearching) {
        m_pause.start();
    } else {
        m_pause.stop();
        m_results.clear();
        m_isIndexing = false;
        m_failedRunners.clear();
    }
    emit changed();
}

QCoro::Task<> DashboardSearch::ask() {
    const QPointer<DashboardSearch> self = this;
    const int attempt = m_attempt;
    const QList<Target> targets = m_targets;
    QList<QFuture<RunnerConnection::Answer>> asked;
    QStringList failed;
    QList<RunnerLink::Ptr> links;
    for (const Target& target : targets) {
        const RunnerConnection::Ptr connection = target.link->connection();
        if (!connection) {
            continue;
        }
        QJsonObject params = target.filter.params();
        params.insert(u"query", m_query);
        asked.append(connection->call(QStringLiteral("sessions/search"), params));
        links.append(target.link);
    }
    QList<Answer> answers;
    bool isIndexing = false;
    for (qsizetype index = 0; index < asked.size(); ++index) {
        const RunnerConnection::Answer answer = co_await asked.at(index);
        if (self.isNull() || attempt != m_attempt) {
            co_return;
        }
        if (!answer.succeeded()) {
            failed.append(links.at(index)->name());
            continue;
        }
        const SearchPage page = SearchPage::read(answer.value());
        isIndexing = isIndexing || page.indexing;
        answers.append({.link = links.at(index), .hits = page.hits});
    }
    m_results = merge(answers);
    m_isIndexing = isIndexing;
    m_failedRunners = failed;
    m_isSearching = false;
    emit changed();
}

QList<DashboardSearch::Result> DashboardSearch::merge(const QList<Answer>& answers) {
    qsizetype longest = 0;
    for (const Answer& answer : answers) {
        longest = std::max(longest, answer.hits.size());
    }
    QList<Result> merged;
    for (qsizetype rank = 0; rank < longest; ++rank) {
        for (const Answer& answer : answers) {
            if (rank < answer.hits.size()) {
                merged.append({.link = answer.link, .hit = answer.hits.at(rank)});
            }
        }
    }
    return merged;
}
