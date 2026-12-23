#include "Launcher/LauncherEntry.h"

#include "Launcher/DesktopEntry.h"

#include <QCoreApplication>
#include <QDir>
#include <QDirIterator>
#include <QFile>
#include <QFileInfo>
#include <QLoggingCategory>
#include <QSaveFile>
#include <QStandardPaths>

#include <algorithm>
#include <fcntl.h>
#include <sys/stat.h>
#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcLauncher, "trestle.launcher")

const QString answeredKey = QStringLiteral("AnsweredLauncherOffer");
// The windows' app IDs match these names, so they stay as they are.
const QString appEntry = QStringLiteral("trestle.desktop");
const QString quickLookEntry = QStringLiteral("trestle-quick-look.desktop");
const QString entriesFolder = QStringLiteral("/applications/");
const QString iconsFolder = QStringLiteral("/icons/hicolor");

std::optional<QByteArray> contents(const QString& path) {
    QFile file(path);
    return file.open(QIODevice::ReadOnly) ? std::optional(file.readAll()) : std::nullopt;
}

// Whether the file holds `bytes` now. Leaves one that already does alone, so nothing watching it wakes.
bool put(const QByteArray& bytes, const QString& path) {
    if (contents(path) == bytes) {
        return true;
    }
    if (!QDir().mkpath(QFileInfo(path).absolutePath())) {
        return false;
    }
    QSaveFile file(path);
    return file.open(QIODevice::WriteOnly) && file.write(bytes) == bytes.size() && file.commit();
}

// A link that leads nowhere is still something there.
bool isThere(const QString& path) {
    const QFileInfo file(path);
    return file.exists() || file.isSymLink();
}

} // namespace

LauncherEntry::Places LauncherEntry::Places::find() {
    Places places{.appImage = qEnvironmentVariable("APPIMAGE"),
                  .carried = QDir::cleanPath(QCoreApplication::applicationDirPath() + QStringLiteral("/../share")),
                  .userData = QStandardPaths::writableLocation(QStandardPaths::GenericDataLocation),
                  .systemData = QStandardPaths::standardLocations(QStandardPaths::GenericDataLocation)};
    places.systemData.removeAll(places.userData);
    places.systemData.removeAll(places.carried);
    return places;
}

LauncherEntry::LauncherEntry(Places places, QSettings& settings, QObject* parent)
    : QObject(parent), m_places(std::move(places)), m_settings(settings), m_state(look()) {}

bool LauncherEntry::isOffered() const {
    return canAdd() && !m_settings.value(answeredKey).toBool();
}

LauncherEntry::State LauncherEntry::look() const {
    // A copy from a package can have another AppImage's path in its environment, such as when it's
    // started from a terminal that is one, but the package's entry is in the system's folders.
    if (m_places.appImage.isEmpty() || !QFileInfo::exists(m_places.carried + entriesFolder + appEntry)) {
        return State::Unavailable;
    }
    const QString own = added(appEntry);
    if (isThere(own)) {
        return DesktopEntry::appImage(contents(own).value_or(QByteArray())) ? State::Added : State::Unavailable;
    }
    const bool isElsewhere =
        std::ranges::any_of(m_places.systemData, [](const QString& folder) { return isThere(folder + entriesFolder + appEntry); });
    return isElsewhere ? State::Unavailable : State::Absent;
}

void LauncherEntry::refresh() {
    const State state = look();
    if (state != m_state) {
        m_state = state;
        emit changed();
    }
}

void LauncherEntry::keepCurrent() {
    refresh();
    if (!isAdded()) {
        return;
    }
    const std::optional<QString> named = DesktopEntry::appImage(contents(added(appEntry)).value_or(QByteArray()));
    // Another AppImage that's still there keeps its entry, so trying a second one doesn't take it.
    if (!named || (*named != m_places.appImage && QFileInfo::exists(*named))) {
        return;
    }
    if (!write()) {
        qCWarning(lcLauncher) << "Couldn't bring the launcher's entry up to date";
    } else if (*named != m_places.appImage) {
        qCInfo(lcLauncher) << "Pointed the launcher's entry at this AppImage, since the one it named is gone";
    }
}

bool LauncherEntry::add() {
    m_state = look();
    if (m_state == State::Unavailable) {
        settle(tr("Something else already added Trestle to the launcher, so its entry was left as it is."));
        return false;
    }
    if (!write()) {
        qCWarning(lcLauncher) << "Couldn't add the launcher's entry";
        // What it did write would otherwise stay behind with nothing to remove it.
        static_cast<void>(erase());
        settle(tr("Trestle couldn’t write to %1.").arg(m_places.userData));
        return false;
    }
    qCInfo(lcLauncher) << "Added Trestle to the launcher";
    m_settings.setValue(answeredKey, true);
    settle({});
    return true;
}

bool LauncherEntry::remove() {
    // Something else's entry may have taken its place since, and that one uses the icons.
    if (look() != State::Added) {
        settle({});
        return true;
    }
    const bool isErased = erase();
    if (isErased) {
        qCInfo(lcLauncher) << "Removed Trestle from the launcher";
    } else {
        qCWarning(lcLauncher) << "Couldn't remove the launcher's entry";
    }
    settle(isErased ? QString() : tr("Trestle couldn’t remove its entry from %1.").arg(m_places.userData));
    return isErased;
}

void LauncherEntry::decline() {
    m_settings.setValue(answeredKey, true);
    settle({});
}

QString LauncherEntry::added(const QString& entry) const {
    return m_places.userData + entriesFolder + entry;
}

QStringList LauncherEntry::carriedIcons() const {
    QStringList icons;
    const QDir theme(m_places.carried + iconsFolder);
    QDirIterator files(theme.path(), {QStringLiteral("trestle.png"), QStringLiteral("trestle.svg")}, QDir::Files,
                       QDirIterator::Subdirectories);
    while (files.hasNext()) {
        icons.append(theme.relativeFilePath(files.next()));
    }
    return icons;
}

bool LauncherEntry::write() const {
    const bool hasIcons = std::ranges::all_of(carriedIcons(), [this](const QString& icon) {
        const std::optional<QByteArray> bytes = contents(m_places.carried + iconsFolder + u'/' + icon);
        return bytes && put(*bytes, m_places.userData + iconsFolder + u'/' + icon);
    });
    touchIconTheme();
    // The app's own last, so the launcher shows it once everything it needs is there.
    return hasIcons && writeEntry(quickLookEntry) && writeEntry(appEntry);
}

bool LauncherEntry::writeEntry(const QString& entry) const {
    const QString path = added(entry);
    if (isThere(path) && !DesktopEntry::appImage(contents(path).value_or(QByteArray()))) {
        return true;
    }
    const std::optional<QByteArray> carried = contents(m_places.carried + entriesFolder + entry);
    return carried && put(DesktopEntry::forAppImage(*carried, m_places.appImage), path);
}

bool LauncherEntry::erase() const {
    for (const QString& entry : {appEntry, quickLookEntry}) {
        const QString path = added(entry);
        if (DesktopEntry::appImage(contents(path).value_or(QByteArray())) && !QFile::remove(path)) {
            return false;
        }
    }
    for (const QString& icon : carriedIcons()) {
        QFile::remove(m_places.userData + iconsFolder + u'/' + icon);
    }
    touchIconTheme();
    return true;
}

void LauncherEntry::touchIconTheme() const {
    utimensat(AT_FDCWD, QFile::encodeName(m_places.userData + iconsFolder).constData(), nullptr, 0);
}

void LauncherEntry::settle(const QString& failure) {
    m_failure = failure;
    m_state = look();
    emit changed();
}
