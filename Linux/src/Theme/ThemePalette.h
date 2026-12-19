#pragma once

#include <QColor>
#include <QString>

// The roles every view colors itself with. Each stands for one of the Mac app's
// semantic colors, so a view ported from the Mac picks the role its color maps to:
//
//   windowBackgroundColor           window       (toolbar, sidebar and other chrome)
//   textBackgroundColor,
//   controlBackgroundColor          content      (lists, diffs, text)
//   labelColor                      text
//   secondaryLabelColor             secondaryText
//   tertiaryLabelColor,
//   placeholderTextColor            tertiaryText
//   separatorColor                  separator
//   unemphasizedSelected…Color      selection
//   quaternarySystemFill            fill
//   controlAccentColor, .tint,
//   keyboardFocusIndicatorColor     accent
//   alternateSelectedControl…Color  accentText   (text on the accent)
//   systemRed, Green, Yellow,
//   Orange, Blue, Purple            red, green, yellow, orange, blue, purple
struct ThemePalette {
    bool dark = false;
    QColor window;
    QColor content;
    QColor text;
    QColor secondaryText;
    QColor tertiaryText;
    QColor separator;
    QColor selection;
    QColor fill;
    QColor accent;
    QColor red;
    QColor green;
    QColor yellow;
    QColor orange;
    QColor blue;
    QColor purple;

    // Black or white, whichever reads on the accent.
    [[nodiscard]] QColor accentText() const;

    // Used where the desktop gives no colors of its own.
    static ThemePalette neutral(bool dark);
    // An Omarchy theme's colors.toml. A key the file doesn't set keeps the neutral palette's color.
    static ThemePalette fromOmarchyColors(const QString& toml);

    bool operator==(const ThemePalette&) const = default;
};
