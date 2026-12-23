#pragma once

#include <QByteArray>
#include <QString>

#include <optional>

// The text of a `.desktop` file, as the Desktop Entry Specification quotes it
// (https://specifications.freedesktop.org/desktop-entry-spec/latest/).
namespace DesktopEntry {

// `carried` with its command replaced by `appImage`, marked as written for it.
[[nodiscard]] QByteArray forAppImage(const QByteArray& carried, const QString& appImage);

// The AppImage an entry was written for, or nothing when Trestle didn't write it.
[[nodiscard]] std::optional<QString> appImage(const QByteArray& entry);

} // namespace DesktopEntry
