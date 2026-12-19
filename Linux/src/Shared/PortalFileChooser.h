#pragma once

#include <QCoro/QCoroTask>
#include <QString>
#include <QStringList>

#include <optional>

class QWindow;

// The desktop portal's file chooser, drawn by the desktop in its own style, as NSOpenPanel is on
// the Mac. Qt Quick's own dialogs would draw a chooser of their own instead.
namespace PortalFileChooser {

struct Request {
    QString title;
    QString acceptLabel;
    bool directory = false;
    bool multiple = false;
    // Where the chooser starts. The portal is free to ignore it.
    QString currentFolder;
};

struct SaveRequest {
    QString title;
    // The file name offered.
    QString name;
    QString acceptLabel;
    QString currentFolder;
};

// The chosen paths, empty when the user cancelled or there's no portal to ask.
[[nodiscard]] QCoro::Task<QStringList> open(Request request, QWindow* parent);
// Where to save, or none when the user cancelled or there's no portal to ask. The desktop's chooser
// asks before replacing a file that's there.
[[nodiscard]] QCoro::Task<std::optional<QString>> save(SaveRequest request, QWindow* parent);

} // namespace PortalFileChooser
