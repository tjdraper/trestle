#pragma once

#include "Protocol/SessionSummary.h"
#include "Runners/RunnerLink.h"

#include <QCoro/QCoroTask>
#include <QList>
#include <QObject>
#include <QTimer>

// Searches every connected runner at once as the query changes, and merges what they find.
class DashboardSearch : public QObject {
    Q_OBJECT

public:
    struct Target {
        RunnerLink::Ptr link;
        SessionFilter filter;
    };

    struct Result {
        RunnerLink::Ptr link;
        SearchHit hit;
    };

    struct Answer {
        RunnerLink::Ptr link;
        QList<SearchHit> hits;
    };

    explicit DashboardSearch(QObject* parent = nullptr);

    // Searches again after a pause in typing, replacing any search still running. An empty query ends
    // searching.
    void run(const QString& query, const QList<Target>& targets);

    [[nodiscard]] const QList<Result>& results() const { return m_results; }
    [[nodiscard]] bool isSearching() const { return m_isSearching; }
    // True while a runner is still reading sessions into its index, so a result may be missing.
    [[nodiscard]] bool isIndexing() const { return m_isIndexing; }
    // Runners that didn't answer, by name.
    [[nodiscard]] const QStringList& failedRunners() const { return m_failedRunners; }

    // Runners rank their own hits, and their ranks don't compare, so this takes each runner's best,
    // then each one's second best, and so on.
    [[nodiscard]] static QList<Result> merge(const QList<Answer>& answers);

signals:
    void changed();

private:
    QCoro::Task<> ask();

    QTimer m_pause;
    QString m_query;
    QList<Target> m_targets;
    // Goes up with every search, so one still waiting for answers ends.
    int m_attempt = 0;
    QList<Result> m_results;
    bool m_isSearching = false;
    bool m_isIndexing = false;
    QStringList m_failedRunners;
};
