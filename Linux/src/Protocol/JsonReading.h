#pragma once

#include <QByteArray>
#include <QDateTime>
#include <QJsonValue>
#include <QStringList>

// Reads the protocol's own kinds of values out of its JSON (spec §1).
namespace JsonReading {

// An RFC 3339 time, with or without fractional seconds, or an invalid one.
[[nodiscard]] QDateTime time(const QJsonValue& value);
[[nodiscard]] QStringList strings(const QJsonValue& value);
// A SHA-256 hash in base64, or empty for anything else.
[[nodiscard]] QByteArray keyHash(const QJsonValue& value);

} // namespace JsonReading
