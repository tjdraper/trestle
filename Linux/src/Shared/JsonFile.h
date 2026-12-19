#pragma once

#include <QJsonObject>
#include <QString>

#include <optional>

// The small JSON files the app keeps on this computer, such as its open windows.
namespace JsonFile {

// None when the file isn't there or isn't a JSON object.
[[nodiscard]] std::optional<QJsonObject> read(const QString& path);

// Written beside the file and moved into place, readable only by the user, with the folder made if
// it isn't there. Logs and carries on when it can't, since the app works without what's kept there.
void write(const QString& path, const QJsonObject& object);

} // namespace JsonFile
