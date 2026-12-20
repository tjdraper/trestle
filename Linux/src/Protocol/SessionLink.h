#pragma once

#include <QByteArray>
#include <QString>

#include <optional>

// The link that opens a session in the apps, naming its runner by the key hash devices pin
// (spec §17): `trestle://session/<key hash>/<session ID>`. A link only ever opens a session, so
// nothing else in it is read.
struct SessionLink {
    // SHA-256 of the runner's public key.
    QByteArray pin;
    QString sessionId;

    // Empty without a key hash or a session to name.
    [[nodiscard]] static QString text(const QByteArray& pin, const QString& sessionId);
    // None for one that isn't a session link. A query and a fragment are ignored.
    [[nodiscard]] static std::optional<SessionLink> read(const QString& link);

    bool operator==(const SessionLink&) const = default;
};
