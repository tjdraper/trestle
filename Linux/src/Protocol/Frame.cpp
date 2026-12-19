#include "Protocol/Frame.h"

#include <QtEndian>

namespace {
constexpr qsizetype lengthSize = 4;
}

namespace Frame {

std::optional<QByteArray> encode(const QByteArray& body) {
    if (body.isEmpty() || body.size() > maxMessageSize) {
        return std::nullopt;
    }
    QByteArray framed(lengthSize, Qt::Uninitialized);
    qToBigEndian(static_cast<quint32>(body.size()), framed.data());
    framed.append(body);
    return framed;
}

std::optional<QList<QByteArray>> Reader::append(const QByteArray& bytes) {
    m_buffer.append(bytes);
    QList<QByteArray> messages;
    qsizetype start = 0;
    while (m_buffer.size() - start >= lengthSize) {
        const auto size = static_cast<qsizetype>(qFromBigEndian<quint32>(m_buffer.constData() + start));
        if (size == 0 || size > maxMessageSize) {
            return std::nullopt;
        }
        if (m_buffer.size() - start - lengthSize < size) {
            break;
        }
        messages.append(m_buffer.sliced(start + lengthSize, size));
        start += lengthSize + size;
    }
    m_buffer.remove(0, start);
    return messages;
}

} // namespace Frame
