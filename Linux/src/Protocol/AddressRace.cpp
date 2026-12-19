#include "Protocol/AddressRace.h"

#include <algorithm>

std::optional<RunnerAddress> RunnerAddress::read(const QString& text) {
    qsizetype colon = text.lastIndexOf(u':');
    QString host;
    if (text.startsWith(u'[')) {
        const qsizetype close = text.indexOf(u']');
        if (close < 0 || text.mid(close + 1, 1) != QStringLiteral(":")) {
            return std::nullopt;
        }
        colon = close + 1;
        host = text.sliced(1, close - 1);
    } else if (colon > 0) {
        host = text.first(colon);
    }
    if (host.isEmpty()) {
        return std::nullopt;
    }
    bool isNumber = false;
    const quint16 port = text.sliced(colon + 1).toUShort(&isNumber);
    if (!isNumber || port == 0) {
        return std::nullopt;
    }
    return RunnerAddress{.host = host, .port = port};
}

bool RunnerAddress::isTailscale() const {
    const QHostAddress address(host);
    return address.isInSubnet(QHostAddress(QStringLiteral("100.64.0.0")), 10) ||
           address.isInSubnet(QHostAddress(QStringLiteral("fd7a:115c:a1e0::")), 48);
}

AddressRace::AddressRace(const QList<RunnerAddress>& addresses) {
    for (const RunnerAddress& address : addresses) {
        m_entrants.append({.isTailscale = address.isTailscale(), .hasAnswered = false});
    }
    endOnceAllAnswered();
}

void AddressRace::connected(qsizetype address) {
    if (m_isOver) {
        return;
    }
    m_entrants[address].hasAnswered = true;
    if (!m_entrants.at(address).isTailscale || !awaitsDirect()) {
        m_winner = address;
        m_isOver = true;
        return;
    }
    if (!m_held) {
        m_held = address;
    }
}

void AddressRace::failed(qsizetype address) {
    if (m_isOver) {
        return;
    }
    m_entrants[address].hasAnswered = true;
    if (!awaitsDirect()) {
        takeHeld();
    }
    endOnceAllAnswered();
}

void AddressRace::waitOver() {
    if (m_isOver) {
        return;
    }
    takeHeld();
    m_isOver = true;
}

bool AddressRace::awaitsDirect() const {
    return std::ranges::any_of(m_entrants, [](const Entrant& entrant) { return !entrant.isTailscale && !entrant.hasAnswered; });
}

void AddressRace::takeHeld() {
    if (m_held) {
        m_winner = m_held;
        m_isOver = true;
    }
}

void AddressRace::endOnceAllAnswered() {
    m_isOver = m_isOver || std::ranges::all_of(m_entrants, &Entrant::hasAnswered);
}
