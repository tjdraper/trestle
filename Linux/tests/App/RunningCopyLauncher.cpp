// Plays a later launch of the app: given the running copy's folder, it tries to claim
// it and, when another process holds it, hands its activation token over.
// Exits 0 after a hand-off, 2 when it became the running copy, and 1 when the hand-off failed.

#include "App/RunningCopy.h"

#include <QCoreApplication>

int main(int argc, char* argv[]) {
    const QCoreApplication app(argc, argv);
    const QStringList arguments = QCoreApplication::arguments();
    RunningCopy runningCopy(arguments.value(1));
    if (runningCopy.claim()) {
        return 2;
    }
    return runningCopy.handOff(RunningCopy::activationToken()) ? 0 : 1;
}
