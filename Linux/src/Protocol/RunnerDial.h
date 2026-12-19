#pragma once

#include "Protocol/AddressRace.h"

#include <QElapsedTimer>
#include <QObject>
#include <QSslSocket>
#include <QTimer>

#include <memory>
#include <vector>

// Dials every address of a runner at once over TLS, and keeps the one AddressRace chooses.
class RunnerDial : public QObject {
    Q_OBJECT

public:
    RunnerDial(const QList<RunnerAddress>& addresses, QByteArray pin);

    void start();

    // The socket to use, once `finished`, or null when no address answered with the pinned key.
    [[nodiscard]] std::unique_ptr<QSslSocket> takeWinner();
    // An address answered with another key, and was closed before anything was sent.
    [[nodiscard]] bool foundWrongKey() const { return m_foundWrongKey; }

signals:
    void finished();

private:
    void encrypted(qsizetype address);
    void failed(qsizetype address);
    void afterChange();

    QList<RunnerAddress> m_addresses;
    QByteArray m_pin;
    AddressRace m_race;
    std::vector<std::unique_ptr<QSslSocket>> m_sockets;
    // How much longer the local network gets to answer once Tailscale has.
    QTimer m_directWait;
    QTimer m_timeout;
    QElapsedTimer m_elapsed;
    bool m_foundWrongKey = false;
    bool m_isFinished = false;
};
