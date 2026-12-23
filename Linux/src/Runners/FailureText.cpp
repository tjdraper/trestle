#include "Runners/FailureText.h"

#include <QCoreApplication>
#include <QJsonObject>

QString describeFailure(const Failure& failure) {
    const auto text = [](const char* source) { return QCoreApplication::translate("FailureText", source); };
    switch (failure.kind) {
    case Failure::Kind::Refused:
        // The runner writes its messages for a person.
        return failure.message.isEmpty() ? text("The runner refused, and didn’t say why.") : failure.message;
    case Failure::Kind::WrongKey:
        return text("The runner answered with a key other than the one in the code, so Trestle didn’t connect.");
    case Failure::Kind::Unreachable:
        return text("None of the runner’s addresses answered.");
    case Failure::Kind::UnsupportedVersion:
        return text("This runner speaks a version of Trestle this app doesn’t. Update both to the same version.");
    case Failure::Kind::Closed:
    case Failure::Kind::Malformed:
        return text("The connection to the runner closed.");
    case Failure::Kind::DeviceKey:
        return text("This computer couldn’t make a key to sign in with.");
    case Failure::Kind::Password:
        return text("That isn’t your account password.");
    case Failure::Kind::PasswordCheck:
        return text("Your account password couldn’t be checked. Trestle needs PAM’s unix_chkpwd for that.");
    case Failure::Kind::Keyring:
        return text("The pairing couldn’t be kept in your keyring. Unlock it, or install one such as GNOME Keyring, and pair again.");
    }
    return {};
}

QString describeFileFailure(const Failure& failure, const QString& path) {
    const bool isMissing =
        failure.isRefusal(ErrorCode::fileUnreadable) && failure.data.toObject().value(u"reason").toString() == u"missing";
    return isMissing ? describeMissingFile(path) : describeFailure(failure);
}

QString describeMissingFile(const QString& path) {
    return QCoreApplication::translate("FailureText", "There’s no file at this path: %1").arg(path);
}
