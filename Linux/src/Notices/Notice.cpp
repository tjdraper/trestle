#include "Notices/Notice.h"

#include <QCoreApplication>

QString NoticeAction::title() const {
    const auto text = [](const char* source) { return QCoreApplication::translate("NoticeAction", source); };
    switch (kind) {
    case Kind::InstallAppUpdate:
        return text("Install…");
    case Kind::CheckForAppUpdates:
        return text("Check for Updates…");
    case Kind::DismissRunnerFailure:
    case Kind::DismissPairingFailures:
        return text("Dismiss");
    case Kind::TurnOnRunner:
        return text("Turn On");
    case Kind::OpenSettings:
        return text("Open Settings…");
    case Kind::AnswerForms:
        return text("Answer…");
    case Kind::Reconnect:
        return text("Try Again");
    case Kind::RecheckLines:
        return text("Check Again");
    case Kind::UpdateHarness:
        return text("Update");
    case Kind::LogIn:
        return text("Log In…");
    case Kind::ShowSandboxFix:
        return text("Show How…");
    case Kind::AddToLauncher:
        return text("Add");
    case Kind::DeclineLauncher:
        return text("Not Now");
    }
    return {};
}
