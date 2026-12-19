#pragma once

#include <QByteArray>
#include <QString>

// The link that opens a session in the apps, naming its runner by the key hash devices pin
// (spec §17): `trestle://session/<key hash>/<session ID>`.
namespace SessionLink {

// Empty without a key hash or a session to name.
[[nodiscard]] QString text(const QByteArray& pin, const QString& sessionId);

} // namespace SessionLink
