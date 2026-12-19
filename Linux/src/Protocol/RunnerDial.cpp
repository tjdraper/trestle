#include "Protocol/RunnerDial.h"

#include "Protocol/PinnedKey.h"

#include <QLoggingCategory>

#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcConnection, "trestle.connection")

constexpr int directWaitMilliseconds = 1000;
constexpr int timeoutMilliseconds = 10000;

} // namespace

RunnerDial::RunnerDial(const QList<RunnerAddress>& addresses, QByteArray pin)
    : m_addresses(addresses), m_pin(std::move(pin)), m_race(addresses) {
    for (QTimer* timer : {&m_directWait, &m_timeout}) {
        timer->setSingleShot(true);
        connect(timer, &QTimer::timeout, this, [this] {
            m_race.waitOver();
            afterChange();
        });
    }
}

void RunnerDial::start() {
    m_elapsed.start();
    m_timeout.start(timeoutMilliseconds);
    for (qsizetype address = 0; address < m_addresses.size(); ++address) {
        auto socket = std::make_unique<QSslSocket>();
        socket->setSslConfiguration(PinnedKey::tlsConfiguration());
        connect(socket.get(), &QSslSocket::encrypted, this, [this, address] { encrypted(address); });
        connect(socket.get(), &QSslSocket::errorOccurred, this, [this, address] { failed(address); });
        m_sockets.push_back(std::move(socket));
    }
    for (qsizetype address = 0; address < m_addresses.size(); ++address) {
        const RunnerAddress& dialed = m_addresses.at(address);
        m_sockets.at(address)->connectToHostEncrypted(dialed.host, dialed.port);
    }
    afterChange();
}

std::unique_ptr<QSslSocket> RunnerDial::takeWinner() {
    const std::optional<qsizetype> winner = m_race.winner();
    if (!winner) {
        return nullptr;
    }
    m_sockets.at(*winner)->disconnect(this);
    return std::move(m_sockets.at(*winner));
}

void RunnerDial::encrypted(qsizetype address) {
    QSslSocket& socket = *m_sockets.at(address);
    // Checked before the race hears of it, so no other code ever holds a socket to another key.
    if (!PinnedKey::matches(socket.peerCertificate(), m_pin)) {
        m_foundWrongKey = true;
        socket.disconnect(this);
        socket.abort();
        failed(address);
        return;
    }
    m_race.connected(address);
    afterChange();
}

void RunnerDial::failed(qsizetype address) {
    m_race.failed(address);
    afterChange();
}

void RunnerDial::afterChange() {
    if (m_isFinished) {
        return;
    }
    if (!m_race.isOver()) {
        if (m_race.isHolding() && !m_directWait.isActive()) {
            m_directWait.start(directWaitMilliseconds);
        }
        return;
    }
    m_isFinished = true;
    m_directWait.stop();
    m_timeout.stop();
    const std::optional<qsizetype> winner = m_race.winner();
    for (qsizetype address = 0; std::cmp_less(address, m_sockets.size()); ++address) {
        if (address != winner) {
            m_sockets.at(address)->disconnect(this);
            m_sockets.at(address)->abort();
        }
    }
    if (winner) {
        qCInfo(lcConnection) << "Connected over" << (m_addresses.at(*winner).isTailscale() ? "tailscale" : "direct") << "after"
                             << m_elapsed.elapsed() << "ms, having tried" << m_addresses.size() << "addresses";
    } else {
        qCInfo(lcConnection) << "None of" << m_addresses.size() << "addresses answered after" << m_elapsed.elapsed() << "ms"
                             << (m_foundWrongKey ? "with the pinned key" : "");
    }
    // From the event loop, since this can be inside a socket's own signal, and whoever hears it
    // deletes the sockets.
    QMetaObject::invokeMethod(this, &RunnerDial::finished, Qt::QueuedConnection);
}
