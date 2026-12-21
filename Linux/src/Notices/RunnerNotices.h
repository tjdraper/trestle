#pragma once

#include "Notices/Notice.h"
#include "Protocol/SessionSummary.h"

#include <QDateTime>
#include <QList>
#include <QString>

class LineRow;
class RunnerLink;

// What's wrong with one runner: reaching it, forms its lines ask outside any session, its lines and
// their harnesses, the folders its sessions can't open, and pairing attempts that failed there.
class RunnerNotices {
public:
    // `dismissedPairingFailure` is the latest failed pairing attempt a person already dismissed.
    RunnerNotices(RunnerLink& link, QDateTime dismissedPairingFailure, QDateTime now);

    [[nodiscard]] QList<Notice> all() const;

    // "at 3:00 PM" today, or "on Monday at 3:00 PM".
    [[nodiscard]] static QString when(const QDateTime& time, const QDateTime& now);

private:
    [[nodiscard]] Notice unreachable() const;
    [[nodiscard]] QList<Notice> formNotices() const;
    [[nodiscard]] QList<Notice> lineNotices(const LineRow& row) const;
    [[nodiscard]] Notice harnessUpdate(const LineRow& row, const QString& noticeId, const QString& title) const;
    [[nodiscard]] QList<Notice> quotaNotices(const LineRow& row, const QString& noticeId) const;
    [[nodiscard]] QList<Notice> folderNotices() const;
    [[nodiscard]] QList<Notice> pairingNotices() const;
    [[nodiscard]] bool isMac() const;
    [[nodiscard]] NoticeAction action(NoticeAction::Kind kind, const QString& lineId = {}) const;

    [[nodiscard]] static QString names(const QList<Project>& projects);

    RunnerLink& m_link;
    QDateTime m_dismissedPairingFailure;
    QDateTime m_now;
};
