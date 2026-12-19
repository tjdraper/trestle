#pragma once

#include "Pairing/DeviceKeyring.h"

// A computer paired with nothing, so a RunnersStore holds only its local link.
class EmptyKeyring : public DeviceKeyring {
public:
    QCoro::Task<Reading> read() override { co_return Reading{.status = Status::Done, .credentials = {}}; }
    QCoro::Task<Status> write(QList<DeviceCredential> /*credentials*/) override { co_return Status::Done; }
};
