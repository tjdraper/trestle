#pragma once

#include <QByteArray>
#include <QList>

#include <optional>

// The protocol's framing: each message is its length as a 4-byte big-endian number, then that many
// bytes of JSON (spec §2).
namespace Frame {

// The largest message on a local or signed-in connection.
inline constexpr qsizetype maxMessageSize = 16LL * 1024 * 1024;

// A message with its length in front, or none for one the other side would refuse.
[[nodiscard]] std::optional<QByteArray> encode(const QByteArray& body);

// Takes bytes as they arrive and hands back each whole message.
class Reader {
public:
    // None once a length is zero or over the limit, which is checked before its body is collected.
    [[nodiscard]] std::optional<QList<QByteArray>> append(const QByteArray& bytes);

private:
    QByteArray m_buffer;
};

} // namespace Frame
