#pragma once

#include "Session/SessionSettings.h"

#include <QColor>
#include <QJsonObject>
#include <QVariantMap>

// The desktop's fonts and the theme's colors for the transcript's CSS custom properties (§10 of the
// plan). `Transcript/src/transcript.css` lists the properties.
namespace TranscriptAppearance {

// The page's `appearance` message. `colors` has the theme's roles by name, as `Theme` names them, and
// `width` is one of `SessionSettings`' widths.
[[nodiscard]] QJsonObject message(bool dark, const QVariantMap& colors, const QString& width, const SessionSettings& settings);

} // namespace TranscriptAppearance
