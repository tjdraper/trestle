#pragma once

#include "Protocol/Line.h"

#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// What a person is told about one of a runner's lines: whether its harness is there, and whether
// it's logged in.
class LineRow {
    Q_GADGET
    QML_VALUE_TYPE(lineRow)

    Q_PROPERTY(QString lineId READ lineId)
    Q_PROPERTY(QString name READ name)
    Q_PROPERTY(bool isRunning READ isRunning)
    Q_PROPERTY(bool isCrashed READ isCrashed)
    Q_PROPERTY(bool isHarnessMissing READ isHarnessMissing)
    Q_PROPERTY(bool isHarnessTooOld READ isHarnessTooOld)
    Q_PROPERTY(QString summary READ summary)
    Q_PROPERTY(QString harnessVersion READ harnessVersion)
    Q_PROPERTY(QString harnessMinimum READ harnessMinimum)
    Q_PROPERTY(QString loginShell READ loginShell)
    Q_PROPERTY(bool loginShellFailed READ loginShellFailed)
    Q_PROPERTY(bool needsLogin READ needsLogin)
    Q_PROPERTY(bool needsAttention READ needsAttention)
    Q_PROPERTY(bool canUpdateHarness READ canUpdateHarness)
    Q_PROPERTY(bool isUpdatingHarness READ isUpdatingHarness)
    Q_PROPERTY(QString updateText READ updateText)
    Q_PROPERTY(QString updateFailure READ updateFailure)

public:
    LineRow() = default;
    LineRow(Line line, bool isUpdating, QString updateFailure);

    [[nodiscard]] const Line& line() const { return m_line; }
    [[nodiscard]] QString lineId() const { return m_line.lineId; }
    [[nodiscard]] QString name() const { return m_line.name; }
    [[nodiscard]] bool isRunning() const { return m_line.state == Line::State::Running; }
    [[nodiscard]] bool isCrashed() const { return m_line.state == Line::State::Crashed; }
    [[nodiscard]] bool isHarnessMissing() const { return m_line.state == Line::State::HarnessMissing; }
    [[nodiscard]] bool isHarnessTooOld() const { return m_line.state == Line::State::HarnessTooOld; }
    [[nodiscard]] QString summary() const;
    [[nodiscard]] QString harnessVersion() const { return m_line.harness.version; }
    [[nodiscard]] QString harnessMinimum() const { return m_line.harness.minimum; }
    [[nodiscard]] QString loginShell() const { return m_line.harness.loginShell; }
    [[nodiscard]] bool loginShellFailed() const { return m_line.harness.loginShellFailed; }
    // A login problem, and not one a login wouldn't fix, such as a missing harness.
    [[nodiscard]] bool needsLogin() const;
    [[nodiscard]] bool needsAttention() const;
    // A newer harness, or one too old to run, that the runner can update with the harness's own
    // updater.
    [[nodiscard]] bool canUpdateHarness() const;
    [[nodiscard]] bool isUpdatingHarness() const { return m_isUpdating; }
    [[nodiscard]] QString updateText() const;
    [[nodiscard]] QString updateFailure() const { return m_updateFailure; }

    bool operator==(const LineRow&) const = default;

private:
    Line m_line;
    bool m_isUpdating = false;
    QString m_updateFailure;
};
