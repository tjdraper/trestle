#pragma once

#include "Protocol/SessionOptions.h"

#include <QString>

// Where a new session starts, any of which can be empty: its runner and, from the dashboard, the project
// it points at. From another tab, that tab's agent and its model, effort, and mode too.
struct DraftPlace {
    QString runnerId;
    QString folder;
    QString lineId;
    SessionOptions options;
};
