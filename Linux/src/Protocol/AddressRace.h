#pragma once

#include <QHostAddress>
#include <QList>
#include <QString>

#include <optional>

// A runner's address, which it gives as `host:port`, with an IPv6 host in brackets.
struct RunnerAddress {
    QString host;
    quint16 port = 0;

    [[nodiscard]] static std::optional<RunnerAddress> read(const QString& text);
    // Tailscale gives out addresses from 100.64.0.0/10 and fd7a:115c:a1e0::/48.
    [[nodiscard]] bool isTailscale() const;
};

// Decides which of a runner's addresses to use, when every one is tried at once: the first that
// connects, except that one through Tailscale waits a moment for the others, since it can go through
// a relay far slower than the local network, and a connection stays on its address for as long as it
// lasts. It's told what each address did, and the caller owns the sockets and the clocks.
class AddressRace {
public:
    explicit AddressRace(const QList<RunnerAddress>& addresses);

    void connected(qsizetype address);
    void failed(qsizetype address);
    // The others have had their wait, or every address has had all the time it gets.
    void waitOver();

    [[nodiscard]] bool isOver() const { return m_isOver; }
    // A Tailscale address has connected, and waits for the others.
    [[nodiscard]] bool isHolding() const { return m_held.has_value() && !m_isOver; }
    [[nodiscard]] std::optional<qsizetype> winner() const { return m_winner; }

private:
    struct Entrant {
        bool isTailscale = false;
        bool hasAnswered = false;
    };

    [[nodiscard]] bool awaitsDirect() const;
    void takeHeld();
    void endOnceAllAnswered();

    QList<Entrant> m_entrants;
    std::optional<qsizetype> m_held;
    std::optional<qsizetype> m_winner;
    bool m_isOver = false;
};
