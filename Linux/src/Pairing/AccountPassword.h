#pragma once

#include <QCoro/QCoroTask>
#include <QString>

// Checks the password of the account the app runs as, with PAM's `unix_chkpwd`, as the runner does
// (§17 of the plan). It's setuid so it can read the shadow file, and checks only its own user's.
namespace AccountPassword {

enum class Check : quint8 { Right, Wrong, Unavailable };

[[nodiscard]] QCoro::Task<Check> check(const QString& password);
// Tests pass a stand-in for the helper.
[[nodiscard]] QCoro::Task<Check> checkWith(QString helper, QString account, QString password);

} // namespace AccountPassword
