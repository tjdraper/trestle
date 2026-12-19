#pragma once

#include <QByteArray>
#include <QDateTime>
#include <QString>
#include <QStringList>

#include <optional>

// What a pairing code carries to a new device: where the runner is, the key to pin, and a one-time
// token (spec §12). It's `trestle-pair-1.` and then base64url, without padding, of a JSON object.
struct PairingCode {
    QString name;
    // Each `host:port`.
    QStringList addresses;
    // SHA-256 of the runner's public key.
    QByteArray pin;
    QString token;
    QDateTime expiresAt;

    // Reads a code as it was pasted or scanned, or none for text that isn't one.
    [[nodiscard]] static std::optional<PairingCode> read(const QString& text);
};
